// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/lasse-tech/palaver/server/internal/store"
)

// Message of the day limits.
const (
	maxMotdRunes      = 2000
	maxMotdCiphertext = 16 << 10
)

// handleGetMotd returns the channel's message of the day, or null.
func (s *Server) handleGetMotd(w http.ResponseWriter, r *http.Request) {
	c, ok := s.chatChannel(w, r)
	if !ok {
		return
	}
	m, err := s.store.ChannelMotd(r.Context(), c.ID)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusOK, nil)
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

// handleSetMotd sets the channel's message of the day (admins): plain text in
// the landing channel, ciphertext and key version elsewhere.
func (s *Server) handleSetMotd(w http.ResponseWriter, r *http.Request) {
	c, ok := s.chatChannel(w, r)
	if !ok {
		return
	}
	// No message of the day in direct messages.
	if c.Direct {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	var req struct {
		Text       string `json:"text"`
		KeyVersion int    `json:"key_version"`
		Body       []byte `json:"body"`
		RequireAck bool   `json:"require_ack"`
		// Dismiss, Tone: empty for older clients (require_ack, brass).
		Dismiss string `json:"dismiss"`
		Tone    string `json:"tone"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Dismiss == "" {
		req.Dismiss = "auto"
		if req.RequireAck {
			req.Dismiss = "ack"
		}
	}
	if req.Tone == "" {
		req.Tone = "brass"
	}
	if !slices.Contains(store.MotdDismiss, req.Dismiss) || !slices.Contains(store.MotdTones, req.Tone) {
		writeError(w, http.StatusBadRequest, "invalid_motd")
		return
	}
	var version *int
	var body []byte
	if c.Landing {
		text := strings.TrimSpace(req.Text)
		if n := utf8.RuneCountInString(text); n == 0 || n > maxMotdRunes || req.Body != nil {
			writeError(w, http.StatusBadRequest, "invalid_motd")
			return
		}
		body = []byte(text)
	} else {
		if req.Text != "" || req.KeyVersion < 1 || len(req.Body) == 0 || len(req.Body) > maxMotdCiphertext {
			writeError(w, http.StatusBadRequest, "invalid_motd")
			return
		}
		version, body = &req.KeyVersion, req.Body
	}
	m, err := s.store.SetMotd(r.Context(), c.ID, caller(r.Context()).user.ID, version, body, req.Dismiss, req.Tone)
	switch {
	case errors.Is(err, store.ErrUnknownVersion):
		writeError(w, http.StatusBadRequest, "invalid_motd")
	case errors.Is(err, store.ErrStaleVersion):
		writeError(w, http.StatusConflict, "key_version_stale")
	case err != nil:
		internalError(w, r, err)
	default:
		s.audit(r, auditMotdSet, inChannel(c), detail("dismiss", req.Dismiss), detail("tone", req.Tone))
		s.events.Publish(Event{Type: EventChannels}, s.seeing(c))
		writeJSON(w, http.StatusOK, m)
	}
}

// handleClearMotd removes the channel's message of the day (admins).
func (s *Server) handleClearMotd(w http.ResponseWriter, r *http.Request) {
	c, ok := s.chatChannel(w, r)
	if !ok {
		return
	}
	err := s.store.ClearMotd(r.Context(), c.ID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found")
	case err != nil:
		internalError(w, r, err)
	default:
		s.audit(r, auditMotdCleared, inChannel(c))
		s.events.Publish(Event{Type: EventChannels}, s.seeing(c))
		w.WriteHeader(http.StatusNoContent)
	}
}

// handleMotdSeen records that the caller has seen a revision.
func (s *Server) handleMotdSeen(w http.ResponseWriter, r *http.Request) {
	c, ok := s.chatChannel(w, r)
	if !ok {
		return
	}
	var req struct {
		Rev int64 `json:"rev"`
	}
	if !decode(w, r, &req) {
		return
	}
	if err := s.store.MarkMotdSeen(r.Context(), caller(r.Context()).user.ID, c.ID, req.Rev); err != nil {
		internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
