// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/lasse-tech/palaver/server/internal/avatar"
	"github.com/lasse-tech/palaver/server/internal/perm"
	"github.com/lasse-tech/palaver/server/internal/store"
)

// readPicture reads and normalizes an uploaded image (avatar.Normalize or
// avatar.NormalizeIcon), rate limited per account and decode-gated; writes
// the error response on failure.
func (s *Server) readPicture(w http.ResponseWriter, r *http.Request, normalize func([]byte) ([]byte, error)) ([]byte, bool) {
	account := strconv.FormatInt(caller(r.Context()).user.ID, 10)
	if ok, wait := s.guards.uploads.Take(account); !ok {
		writeTooMany(w, wait)
		return nil, false
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, avatar.MaxBytes))
	if _, tooBig := errors.AsType[*http.MaxBytesError](err); tooBig {
		writeError(w, http.StatusRequestEntityTooLarge, "image_too_large")
		return nil, false
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request")
		return nil, false
	}

	leave, err := s.guards.pictures.Enter(r.Context())
	if err != nil {
		gateFailed(w, r, err)
		return nil, false
	}
	img, err := normalize(data)
	leave()
	switch {
	case errors.Is(err, avatar.ErrFormat):
		writeError(w, http.StatusBadRequest, "invalid_image")
	case errors.Is(err, avatar.ErrTooSmall):
		writeError(w, http.StatusBadRequest, "image_too_small")
	case errors.Is(err, avatar.ErrIconTooSmall):
		writeError(w, http.StatusBadRequest, "icon_too_small")
	case errors.Is(err, avatar.ErrTooLarge):
		writeError(w, http.StatusBadRequest, "image_dimensions_too_large")
	case err != nil:
		internalError(w, r, err)
	default:
		return img, true
	}
	return nil, false
}

// writePicture sends a stored PNG with its version as ETag.
func writePicture(w http.ResponseWriter, img []byte, version int64) {
	h := w.Header()
	h.Set("Content-Type", "image/png")
	h.Set("Cache-Control", "private, no-cache")
	h.Set("ETag", `"`+strconv.FormatInt(version, 10)+`"`)
	if _, err := w.Write(img); err != nil {
		slog.Warn("write picture", "err", err)
	}
}

// handleSetAvatar normalizes the raw body and returns the updated user.
func (s *Server) handleSetAvatar(w http.ResponseWriter, r *http.Request) {
	img, ok := s.readPicture(w, r, avatar.Normalize)
	if !ok {
		return
	}

	u := caller(r.Context()).user
	version, err := s.store.SetAvatar(r.Context(), u.ID, img)
	if err != nil {
		internalError(w, r, err)
		return
	}
	u.AvatarVersion = &version
	s.profileChanged(u)
	s.audit(r, auditAvatarSet, detail("size", len(img)))
	writeJSON(w, http.StatusOK, u)
}

// handleDeleteAvatar removes the caller's profile picture.
func (s *Server) handleDeleteAvatar(w http.ResponseWriter, r *http.Request) {
	u := caller(r.Context()).user
	if err := s.store.DeleteAvatar(r.Context(), u.ID); err != nil {
		internalError(w, r, err)
		return
	}
	u.AvatarVersion = nil
	s.profileChanged(u)
	s.audit(r, auditAvatarRemoved)
	writeJSON(w, http.StatusOK, u)
}

// profileChanged publishes EventMembers unless u is pending.
func (s *Server) profileChanged(u store.User) {
	if !u.Pending {
		s.events.Publish(Event{Type: EventMembers}, admitted)
	}
}

// handleAvatar serves a user's profile picture as PNG; ETag: avatar version.
func (s *Server) handleAvatar(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	// Pending and banned accounts' pictures: only to themselves and admins (approval and ban lists).
	if p := caller(r.Context()); id != p.user.ID && !p.perms.Has(perm.Admin) {
		active, err := s.store.ActiveUsers(r.Context(), []int64{id})
		if err != nil {
			internalError(w, r, err)
			return
		}
		if !active[id] {
			writeError(w, http.StatusNotFound, "not_found")
			return
		}
	}
	img, version, err := s.store.Avatar(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	writePicture(w, img, version)
}
