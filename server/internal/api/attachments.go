// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/lasse-tech/palaver/server/internal/attach"
	"github.com/lasse-tech/palaver/server/internal/perm"
	"github.com/lasse-tech/palaver/server/internal/store"
)

// Transfer deadlines (beyond the server's 30 s timeouts).
const (
	uploadTimeout   = 10 * time.Minute
	downloadTimeout = 10 * time.Minute
	// uploadMaxAge: how long an upload waits for its message.
	uploadMaxAge = time.Hour
	// maxPixels caps a client-stated pixel size.
	maxPixels = 1 << 14
)

// Attachment storage unless PALAVER_ATTACHMENTS_MEMBER_MB and
// PALAVER_ATTACHMENTS_SERVER_MB are set, in MiB.
const (
	DefaultAttachmentsMemberMB = 1 << 10
	DefaultAttachmentsServerMB = 10 << 10
)

// attachmentQuota is the configured quota, admins included.
func (s *Server) attachmentQuota() store.AttachmentQuota {
	q := s.opts.Attachments
	if q.Member == 0 {
		q.Member = DefaultAttachmentsMemberMB << 20
	}
	if q.Server == 0 {
		q.Server = DefaultAttachmentsServerMB << 20
	}
	return q
}

// uploadFailed answers an error from AddAttachment or CopyAttachment.
func uploadFailed(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrTooManyUploads):
		writeError(w, http.StatusTooManyRequests, "too_many_uploads")
	case errors.Is(err, store.ErrMemberQuota):
		writeError(w, http.StatusConflict, "member_storage_full")
	case errors.Is(err, store.ErrServerQuota):
		slog.WarnContext(r.Context(), "attachment storage full (PALAVER_ATTACHMENTS_SERVER_MB)")
		writeError(w, http.StatusConflict, "server_storage_full")
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found")
	default:
		internalError(w, r, err)
	}
}

// handleUpload stores the raw body as a pending upload for the next
// message. ?name=: file name; ?width=, ?height=: optional pixel size.
func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	c, ok := s.chatChannel(w, r)
	if !ok || !s.require(w, r, c, perm.SendMessages|perm.AttachFiles) {
		return
	}
	if err := http.NewResponseController(w).SetReadDeadline(time.Now().Add(uploadTimeout)); err != nil {
		slog.WarnContext(r.Context(), "extend upload deadline", "err", err)
	}
	leave, err := s.guards.files.Enter(r.Context())
	if err != nil {
		gateFailed(w, r, err)
		return
	}
	defer leave()
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, attach.MaxBytes))
	if _, tooBig := errors.AsType[*http.MaxBytesError](err); tooBig {
		writeError(w, http.StatusRequestEntityTooLarge, "attachment_too_large")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	q := r.URL.Query()
	name := attach.CleanName(q.Get("name"))
	info, err := attach.Check(name, data)
	if err != nil {
		writeError(w, http.StatusBadRequest, "unsupported_attachment")
		return
	}
	a := store.NewAttachment{
		ChannelID: c.ID, UploaderID: caller(r.Context()).user.ID,
		Name: name, Kind: info.Kind, Type: info.Type, Data: data,
	}
	if info.Kind == attach.KindImage || info.Kind == attach.KindVideo {
		a.Width, a.Height = pixels(q.Get("width")), pixels(q.Get("height"))
		if a.Width == nil || a.Height == nil {
			a.Width, a.Height = nil, nil
		}
	}
	stored, err := s.store.AddAttachment(r.Context(), a, s.attachmentQuota())
	if err != nil {
		uploadFailed(w, r, err)
		return
	}
	// Size and kind, never the file or its name.
	s.audit(r, auditUpload, target(store.AuditAttachment, stored.ID, ""), inChannel(c),
		detail("size", stored.Size), detail("kind", stored.Kind), detail("type", stored.Type))
	writeJSON(w, http.StatusCreated, stored)
}

// handleCopyAttachment copies a visible file into this channel as the
// caller's pending upload (forwarding).
func (s *Server) handleCopyAttachment(w http.ResponseWriter, r *http.Request) {
	c, ok := s.chatChannel(w, r)
	if !ok || !s.require(w, r, c, perm.SendMessages|perm.AttachFiles) {
		return
	}
	var req struct {
		ChannelID    int64 `json:"channel_id"`
		AttachmentID int64 `json:"attachment_id"`
	}
	if !decode(w, r, &req) {
		return
	}
	from, err := s.store.Channel(r.Context(), req.ChannelID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	_, visible, ok := s.channelPerms(w, r, from)
	if !ok {
		return
	}
	me := caller(r.Context()).user.ID
	if visible {
		_, err = s.store.ChannelAttachment(r.Context(), from.ID, req.AttachmentID, me)
	}
	if !visible || errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	leave, err := s.guards.files.Enter(r.Context())
	if err != nil {
		gateFailed(w, r, err)
		return
	}
	stored, err := s.store.CopyAttachment(r.Context(), req.AttachmentID, c.ID, me, s.attachmentQuota())
	leave()
	if err != nil {
		uploadFailed(w, r, err)
		return
	}
	s.audit(r, auditUpload, target(store.AuditAttachment, stored.ID, ""), inChannel(c),
		detail("size", stored.Size), detail("kind", stored.Kind), detail("type", stored.Type),
		detail("copy_of", req.AttachmentID))
	writeJSON(w, http.StatusCreated, stored)
}

// handleSetPoster stores the still picture of the caller's pending video
// upload (raw JPEG or WebP, attach.CheckPoster).
func (s *Server) handleSetPoster(w http.ResponseWriter, r *http.Request) {
	c, ok := s.chatChannel(w, r)
	if !ok || !s.require(w, r, c, perm.SendMessages|perm.AttachFiles) {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("aid"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, attach.MaxPosterBytes))
	if _, tooBig := errors.AsType[*http.MaxBytesError](err); tooBig {
		writeError(w, http.StatusRequestEntityTooLarge, "request_too_large")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	if _, err := attach.CheckPoster(data); err != nil {
		writeError(w, http.StatusBadRequest, "unsupported_attachment")
		return
	}
	err = s.store.SetAttachmentPoster(r.Context(), c.ID, id, caller(r.Context()).user.ID, data)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handlePoster serves a video's still picture to whoever may fetch the video.
func (s *Server) handlePoster(w http.ResponseWriter, r *http.Request) {
	c, ok := s.chatChannel(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("aid"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	a, err := s.store.ChannelAttachment(r.Context(), c.ID, id, caller(r.Context()).user.ID)
	var poster []byte
	if err == nil {
		poster, err = s.store.AttachmentPoster(r.Context(), a.ID)
	}
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	typ, err := attach.CheckPoster(poster)
	if err != nil {
		internalError(w, r, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", typ)
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("X-Content-Type-Options", "nosniff")
	// Revalidated: losing access to the channel ends access to the cached copy too.
	h.Set("Cache-Control", "private, no-cache")
	if _, err := w.Write(poster); err != nil {
		slog.WarnContext(r.Context(), "write poster", "err", err)
	}
}

// pixels parses a stated pixel size; nil unless it is 1 to maxPixels.
func pixels(v string) *int {
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > maxPixels {
		return nil
	}
	return &n
}

// handleAttachment serves a file with range requests, revalidated caching,
// sandbox CSP and nosniff.
func (s *Server) handleAttachment(w http.ResponseWriter, r *http.Request) {
	c, ok := s.chatChannel(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("aid"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	a, err := s.store.ChannelAttachment(r.Context(), c.ID, id, caller(r.Context()).user.ID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(downloadTimeout)); err != nil {
		slog.WarnContext(r.Context(), "extend download deadline", "err", err)
	}
	h := w.Header()
	h.Set("Content-Type", a.Type)
	h.Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": a.Name}))
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("X-Content-Type-Options", "nosniff")
	// Revalidated (304 by ETag): losing access to the channel, or deleting the message, ends access to the
	// cached copy too.
	h.Set("Cache-Control", "private, no-cache")
	h.Set("ETag", `"a`+strconv.FormatInt(a.ID, 10)+`"`)
	http.ServeContent(w, r, "", time.Time{}, &attachmentReader{ctx: r.Context(), store: s.store, id: a.ID, size: a.Size})
}

// attachmentChunk is how much of a file one database read fetches.
const attachmentChunk = 1 << 20

// attachmentReader reads a stored file in chunks, for http.ServeContent.
type attachmentReader struct {
	ctx      context.Context
	store    *store.Store
	id, size int64
	off      int64
	buf      []byte
	bufOff   int64
}

func (a *attachmentReader) Read(p []byte) (int, error) {
	if a.off >= a.size {
		return 0, io.EOF
	}
	if a.off < a.bufOff || a.off >= a.bufOff+int64(len(a.buf)) {
		data, err := a.store.AttachmentData(a.ctx, a.id, a.off, attachmentChunk)
		if err != nil {
			return 0, err
		}
		if len(data) == 0 {
			return 0, io.ErrUnexpectedEOF
		}
		a.buf, a.bufOff = data, a.off
	}
	n := copy(p, a.buf[a.off-a.bufOff:])
	a.off += int64(n)
	return n, nil
}

func (a *attachmentReader) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += a.off
	case io.SeekEnd:
		offset += a.size
	default:
		return 0, errors.New("seek: invalid whence")
	}
	if offset < 0 {
		return 0, errors.New("seek: negative position")
	}
	a.off = offset
	return offset, nil
}

// sweepUploads deletes unclaimed uploads older than uploadMaxAge, checked
// every ten minutes (so none lives much beyond it).
func (s *Server) sweepUploads(ctx context.Context) {
	tick := time.NewTicker(uploadMaxAge / 6)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if n, err := s.store.SweepUploads(ctx, uploadMaxAge); err != nil {
			slog.WarnContext(ctx, "sweep uploads", "err", err)
		} else if n > 0 {
			slog.InfoContext(ctx, "swept unclaimed uploads", "count", n)
		}
	}
}
