// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"errors"
	"net/http"
	"strconv"
	"unicode"
	"unicode/utf8"

	"github.com/lasse-tech/palaver/server/internal/perm"
	"github.com/lasse-tech/palaver/server/internal/store"
)

// Reaction limits: emoji bytes, ciphertext bytes.
const (
	maxEmojiBytes    = 64
	maxReactionBytes = 512
)

// validEmoji accepts a short run of visible characters.
func validEmoji(e string) bool {
	if e == "" || len(e) > maxEmojiBytes || !utf8.ValidString(e) {
		return false
	}
	for _, r := range e {
		if unicode.IsSpace(r) || unicode.IsControl(r) || unicode.IsLetter(r) || unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// pathID reads a numeric path value.
func pathID(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found")
		return 0, false
	}
	return id, true
}

// handleAddReaction adds the caller's reaction to a message: the emoji in the
// landing channel, encrypted elsewhere.
func (s *Server) handleAddReaction(w http.ResponseWriter, r *http.Request) {
	c, ok := s.chatChannel(w, r)
	if !ok || !s.require(w, r, c, perm.SendMessages) {
		return
	}
	mid, ok := pathID(w, r, "mid")
	if !ok {
		return
	}
	var req struct {
		Emoji      string `json:"emoji"`
		KeyVersion int    `json:"key_version"`
		Body       []byte `json:"body"`
	}
	if !decode(w, r, &req) {
		return
	}
	var version *int
	var body []byte
	if c.Landing {
		if !validEmoji(req.Emoji) || req.Body != nil {
			writeError(w, http.StatusBadRequest, "invalid_reaction")
			return
		}
		body = []byte(req.Emoji)
	} else {
		if req.Emoji != "" || req.KeyVersion < 1 || len(req.Body) == 0 || len(req.Body) > maxReactionBytes {
			writeError(w, http.StatusBadRequest, "invalid_reaction")
			return
		}
		version, body = &req.KeyVersion, req.Body
	}
	reaction, err := s.store.AddReaction(r.Context(), c.ID, mid, caller(r.Context()).user.ID, version, body)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found")
	case errors.Is(err, store.ErrUnknownVersion):
		writeError(w, http.StatusBadRequest, "invalid_reaction")
	case errors.Is(err, store.ErrStaleVersion):
		writeError(w, http.StatusConflict, "key_version_stale")
	case errors.Is(err, store.ErrTooManyReactions):
		writeError(w, http.StatusConflict, "too_many_reactions")
	case errors.Is(err, store.ErrReactionExists):
		writeError(w, http.StatusConflict, "reaction_exists")
	case err != nil:
		internalError(w, r, err)
	default:
		s.events.Publish(Event{Type: EventMessages, ChannelID: c.ID}, s.seeing(c))
		writeJSON(w, http.StatusCreated, reaction)
	}
}

// handleRemoveReaction removes one of the caller's reactions.
func (s *Server) handleRemoveReaction(w http.ResponseWriter, r *http.Request) {
	c, ok := s.chatChannel(w, r)
	if !ok {
		return
	}
	mid, ok := pathID(w, r, "mid")
	if !ok {
		return
	}
	rid, ok := pathID(w, r, "rid")
	if !ok {
		return
	}
	err := s.store.RemoveReaction(r.Context(), c.ID, mid, rid, caller(r.Context()).user.ID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found")
	case err != nil:
		internalError(w, r, err)
	default:
		s.events.Publish(Event{Type: EventMessages, ChannelID: c.ID}, s.seeing(c))
		w.WriteHeader(http.StatusNoContent)
	}
}
