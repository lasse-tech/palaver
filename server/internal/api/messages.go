// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/lasse-tech/palaver/server/internal/attach"
	"github.com/lasse-tech/palaver/server/internal/perm"
	"github.com/lasse-tech/palaver/server/internal/store"
)

// Message limits.
const (
	maxMessageRunes = 4000
	// Fits 4000 runes as JSON plus nonce and tag; base64 within the 64 KiB request limit.
	maxCiphertextBytes = 32 << 10
	defaultMessages    = 50
	maxMessages        = 200
)

// handleMessages lists a channel's messages: the newest before ?before=, or
// all changes after revision ?since_rev=.
func (s *Server) handleMessages(w http.ResponseWriter, r *http.Request) {
	c, ok := s.chatChannel(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	limit, err := strconv.Atoi(q.Get("limit"))
	if err != nil || limit <= 0 || limit > maxMessages {
		limit = defaultMessages
	}
	var msgs []store.Message
	if since := q.Get("since_rev"); since != "" {
		rev, perr := strconv.ParseInt(since, 10, 64)
		if perr != nil {
			writeError(w, http.StatusBadRequest, "bad_request")
			return
		}
		msgs, err = s.store.MessagesSince(r.Context(), c.ID, rev, maxMessages)
	} else {
		msgs, err = s.store.Messages(r.Context(), c.ID, before, limit)
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, msgs)
}

// messageRequest is the body of posting or editing a message.
type messageRequest struct {
	Text       string `json:"text"`
	KeyVersion int    `json:"key_version"`
	Body       []byte `json:"body"`
	// ReplyTo: the answered message; ignored on edit.
	ReplyTo *int64 `json:"reply_to"`
	// Preview: first link's preview, landing channel only.
	Preview json.RawMessage `json:"preview"`
	// Attachments: uploads (handleUpload), not encrypted; ignored on edit.
	Attachments []int64 `json:"attachments"`
}

// messageContent reads and checks a message's content: plain text in the
// landing channel, ciphertext and key version elsewhere.
func messageContent(w http.ResponseWriter, r *http.Request, c store.Channel) (messageRequest, *int, []byte, bool) {
	var req messageRequest
	if !decode(w, r, &req) {
		return req, nil, nil, false
	}
	if len(req.Attachments) > attach.MaxFiles {
		writeError(w, http.StatusBadRequest, "invalid_message")
		return req, nil, nil, false
	}
	if c.Landing {
		text := strings.TrimSpace(req.Text)
		preview, ok := validPreview(req.Preview)
		n := utf8.RuneCountInString(text)
		if (n == 0 && len(req.Attachments) == 0) || n > maxMessageRunes || req.Body != nil || !ok {
			writeError(w, http.StatusBadRequest, "invalid_message")
			return req, nil, nil, false
		}
		req.Preview = preview
		return req, nil, []byte(text), true
	}
	if req.Text != "" || req.KeyVersion < 1 || len(req.Body) == 0 || len(req.Body) > maxCiphertextBytes ||
		len(req.Preview) > 0 {
		writeError(w, http.StatusBadRequest, "invalid_message")
		return req, nil, nil, false
	}
	return req, &req.KeyVersion, req.Body, true
}

// handlePostMessage stores a new message.
func (s *Server) handlePostMessage(w http.ResponseWriter, r *http.Request) {
	c, ok := s.chatChannel(w, r)
	if !ok || !s.require(w, r, c, perm.SendMessages) {
		return
	}
	req, version, body, ok := messageContent(w, r, c)
	if !ok {
		return
	}
	// Uploaded with attach_files, claimed only while it still holds.
	if len(req.Attachments) > 0 && !s.require(w, r, c, perm.AttachFiles) {
		return
	}
	m, err := s.store.AddMessage(r.Context(), c.ID, caller(r.Context()).user.ID, version, body, req.Preview,
		req.ReplyTo, req.Attachments)
	switch {
	case errors.Is(err, store.ErrInvalidAttachment):
		writeError(w, http.StatusBadRequest, "invalid_attachment")
	case errors.Is(err, store.ErrUnknownVersion):
		writeError(w, http.StatusBadRequest, "invalid_message")
	case errors.Is(err, store.ErrStaleVersion):
		writeError(w, http.StatusConflict, "key_version_stale")
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusBadRequest, "invalid_reply")
	case err != nil:
		internalError(w, r, err)
	default:
		s.events.Publish(Event{Type: EventMessages, ChannelID: c.ID, Rev: m.Rev}, s.seeing(c))
		writeJSON(w, http.StatusCreated, m)
	}
}

// ownMessage resolves channel and message from the path; the caller must be
// the author or, with moderatorsToo, a moderator. Returns the author (nil:
// removed account).
func (s *Server) ownMessage(w http.ResponseWriter, r *http.Request, moderatorsToo bool) (store.Channel, int64, *int64, bool) {
	c, ok := s.chatChannel(w, r)
	if !ok {
		return store.Channel{}, 0, nil, false
	}
	id, err := strconv.ParseInt(r.PathValue("mid"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found")
		return store.Channel{}, 0, nil, false
	}
	author, err := s.store.MessageAuthorID(r.Context(), c.ID, id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return store.Channel{}, 0, nil, false
	}
	if err != nil {
		internalError(w, r, err)
		return store.Channel{}, 0, nil, false
	}
	perms, _, ok := s.channelPerms(w, r, c)
	if !ok {
		return store.Channel{}, 0, nil, false
	}
	own := author != nil && *author == caller(r.Context()).user.ID
	moderator := moderatorsToo && perms.Has(perm.Moderate)
	if !own && !moderator {
		writeError(w, http.StatusForbidden, "forbidden")
		return store.Channel{}, 0, nil, false
	}
	return c, id, author, true
}

// handleEditMessage replaces the content of one's own message.
func (s *Server) handleEditMessage(w http.ResponseWriter, r *http.Request) {
	c, id, _, ok := s.ownMessage(w, r, false)
	if !ok || !s.require(w, r, c, perm.SendMessages) {
		return
	}
	req, version, body, ok := messageContent(w, r, c)
	if !ok {
		return
	}
	if version != nil {
		v, err := s.store.ChannelKeyVersion(r.Context(), c.ID)
		if err != nil {
			internalError(w, r, err)
			return
		}
		if *version > v || *version < 1 {
			writeError(w, http.StatusBadRequest, "invalid_message")
			return
		}
		if *version < v {
			writeError(w, http.StatusConflict, "key_version_stale")
			return
		}
	}
	m, err := s.store.EditMessage(r.Context(), id, version, body, req.Preview)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	s.events.Publish(Event{Type: EventMessages, ChannelID: c.ID, Rev: m.Rev}, s.seeing(c))
	writeJSON(w, http.StatusOK, m)
}

// handleDeleteMessage removes one's own message; moderators may remove any.
func (s *Server) handleDeleteMessage(w http.ResponseWriter, r *http.Request) {
	c, id, author, ok := s.ownMessage(w, r, true)
	if !ok {
		return
	}
	if err := s.store.DeleteMessage(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found")
			return
		}
		internalError(w, r, err)
		return
	}
	// Author and moderator flag only; no content.
	own := author != nil && *author == caller(r.Context()).user.ID
	opts := []auditOpt{target(store.AuditMessage, id, ""), inChannel(c), detail("own", own)}
	if author != nil {
		opts = append(opts, detail("author_id", *author))
		if !own {
			opts = append(opts, detail("author", s.userName(r, *author)))
		}
	}
	s.audit(r, auditMessageDeleted, opts...)
	s.events.Publish(Event{Type: EventMessages, ChannelID: c.ID}, s.seeing(c))
	w.WriteHeader(http.StatusNoContent)
}

// handleMarkRead records how far the caller has read a channel.
func (s *Server) handleMarkRead(w http.ResponseWriter, r *http.Request) {
	c, ok := s.chatChannel(w, r)
	if !ok {
		return
	}
	var req struct {
		MessageID int64 `json:"message_id"`
	}
	if !decode(w, r, &req) {
		return
	}
	userID := caller(r.Context()).user.ID
	err := s.store.MarkRead(r.Context(), userID, c.ID, req.MessageID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	// Caller's other devices.
	s.events.Publish(Event{Type: EventChannels}, only(userID))
	w.WriteHeader(http.StatusNoContent)
}
