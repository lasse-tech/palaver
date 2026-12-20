// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"crypto/ed25519"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/lasse-tech/palaver/server/internal/store"
)

// encryptedChannel loads a visible, encrypted channel from the path.
func (s *Server) encryptedChannel(w http.ResponseWriter, r *http.Request) (store.Channel, bool) {
	c, ok := s.chatChannel(w, r)
	if !ok {
		return store.Channel{}, false
	}
	if c.Landing {
		writeError(w, http.StatusConflict, "channel_not_encrypted")
		return store.Channel{}, false
	}
	return c, true
}

// chatChannel loads a visible channel from the path for its chat (text,
// direct, voice).
func (s *Server) chatChannel(w http.ResponseWriter, r *http.Request) (store.Channel, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found")
		return store.Channel{}, false
	}
	c, err := s.store.Channel(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return store.Channel{}, false
	}
	if err != nil {
		internalError(w, r, err)
		return store.Channel{}, false
	}
	_, visible, ok := s.channelPerms(w, r, c)
	if !ok {
		return store.Channel{}, false
	}
	if !visible {
		writeError(w, http.StatusNotFound, "not_found")
		return store.Channel{}, false
	}
	return c, true
}

// handleMyChannelKeys returns the channel's keys sealed to the caller.
func (s *Server) handleMyChannelKeys(w http.ResponseWriter, r *http.Request) {
	c, ok := s.encryptedChannel(w, r)
	if !ok {
		return
	}
	keys, err := s.store.MyChannelKeys(r.Context(), c.ID, caller(r.Context()).user.ID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, keys)
}

// handleMissingChannelKeys lists members lacking the channel's newest key,
// or with ?version= a given one; rotate: a new version is needed.
func (s *Server) handleMissingChannelKeys(w http.ResponseWriter, r *http.Request) {
	c, ok := s.encryptedChannel(w, r)
	if !ok {
		return
	}
	version, err := s.store.ChannelKeyVersion(r.Context(), c.ID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	rotate, err := s.store.KeyRotationNeeded(r.Context(), c.ID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	// Version 0 (no key yet): version 1.
	of := max(version, 1)
	if q := r.URL.Query().Get("version"); q != "" {
		v, perr := strconv.Atoi(q)
		if perr != nil || v < 1 || v > version+1 {
			writeError(w, http.StatusBadRequest, "bad_request")
			return
		}
		of = v
	}
	recipients, err := s.store.MissingKeyRecipients(r.Context(), c.ID, of)
	if err != nil {
		internalError(w, r, err)
		return
	}
	supersede, err := s.store.CanSupersede(r.Context(), c.ID, caller(r.Context()).user.ID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Version int  `json:"version"`
		Rotate  bool `json:"rotate"`
		// Supersede: the caller lacks the newest key long enough to create the next version.
		Supersede  bool                 `json:"supersede"`
		Recipients []store.KeyRecipient `json:"recipients"`
	}{version, rotate, supersede, recipients})
}

// handleAddChannelKeys stores channel keys sealed by the caller's client.
func (s *Server) handleAddChannelKeys(w http.ResponseWriter, r *http.Request) {
	c, ok := s.encryptedChannel(w, r)
	if !ok {
		return
	}
	var req struct {
		Version int `json:"version"`
		Keys    []struct {
			UserID int64  `json:"user_id"`
			Sealed []byte `json:"sealed"`
			// Signature: the sealer's over the slot (version 3); absent from older clients.
			Signature []byte `json:"signature"`
		} `json:"keys"`
	}
	if !decode(w, r, &req) {
		return
	}
	// Audit: new key versions only.
	current, err := s.store.ChannelKeyVersion(r.Context(), c.ID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	keys := map[int64]store.Slot{}
	for _, k := range req.Keys {
		if len(k.Sealed) == 0 || len(k.Sealed) > maxSealedKeyLen ||
			(k.Signature != nil && len(k.Signature) != ed25519.SignatureSize) {
			writeError(w, http.StatusBadRequest, "invalid_keys")
			return
		}
		keys[k.UserID] = store.Slot{Sealed: k.Sealed, Signature: k.Signature}
	}
	if req.Version < 1 || len(keys) == 0 {
		writeError(w, http.StatusBadRequest, "invalid_keys")
		return
	}
	err = s.store.AddChannelKeys(r.Context(), c.ID, req.Version, caller(r.Context()).user.ID, keys)
	switch {
	case errors.Is(err, store.ErrKeyConflict):
		writeError(w, http.StatusConflict, "key_version_conflict")
	case errors.Is(err, store.ErrNoChannelKey):
		writeError(w, http.StatusForbidden, "forbidden")
	case errors.Is(err, store.ErrNotEligible):
		writeError(w, http.StatusBadRequest, "invalid_keys")
	case err != nil:
		internalError(w, r, err)
	default:
		if req.Version > current {
			s.audit(r, auditChannelKey, inChannel(c), detail("version", req.Version), detail("members", len(keys)))
		}
		s.events.Publish(Event{Type: EventKeys, ChannelID: c.ID}, s.seeing(c))
		w.WriteHeader(http.StatusNoContent)
	}
}

// handleDropChannelKey removes the caller's key of a version that does not
// open on their device and logs reporter and sealer (docs/e2ee.md, "Limits").
func (s *Server) handleDropChannelKey(w http.ResponseWriter, r *http.Request) {
	c, ok := s.encryptedChannel(w, r)
	if !ok {
		return
	}
	version, err := strconv.Atoi(r.PathValue("version"))
	if err != nil || version < 1 {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	userID := caller(r.Context()).user.ID
	if ok, wait := s.guards.drops.Take(strconv.FormatInt(userID, 10) + "|" + strconv.FormatInt(c.ID, 10)); !ok {
		writeTooMany(w, wait)
		return
	}
	by, err := s.store.DropBrokenChannelKey(r.Context(), c.ID, version, userID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	var writer any = "deleted account"
	sealedBy := detail("sealed_by", nil)
	if by != nil {
		writer = *by
		sealedBy = detail("sealed_by", *by)
	}
	s.audit(r, auditChannelKeyDrop, inChannel(c), detail("version", version), sealedBy)
	slog.WarnContext(r.Context(), "channel key reported as not opening, dropped",
		"channel", c.ID, "version", version, "reported_by", userID, "sealed_by", writer)
	// No ChannelID: clients hand out the missing key.
	s.events.Publish(Event{Type: EventKeys}, s.seeing(c))
	w.WriteHeader(http.StatusNoContent)
}
