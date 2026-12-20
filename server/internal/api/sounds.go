// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/lasse-tech/palaver/server/internal/sound"
	"github.com/lasse-tech/palaver/server/internal/store"
)

// handleSounds lists the uploaded sounds (event, version, size).
func (s *Server) handleSounds(w http.ResponseWriter, r *http.Request) {
	sounds, err := s.store.Sounds(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, sounds)
}

// soundEvent reads the event from the path; 404 for an unknown one.
func soundEvent(w http.ResponseWriter, r *http.Request) (string, bool) {
	event := r.PathValue("event")
	if !sound.Known(event) {
		writeError(w, http.StatusNotFound, "not_found")
		return "", false
	}
	return event, true
}

// handleSound serves an event's sound as Ogg Opus; the ETag is its version.
func (s *Server) handleSound(w http.ResponseWriter, r *http.Request) {
	event, ok := soundEvent(w, r)
	if !ok {
		return
	}
	data, version, err := s.store.Sound(r.Context(), event)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "audio/ogg; codecs=opus")
	h.Set("Cache-Control", "private, no-cache")
	h.Set("ETag", `"`+strconv.FormatInt(version, 10)+`"`)
	if _, err := w.Write(data); err != nil {
		slog.Warn("write sound", "err", err)
	}
}

// handleSetSound stores an event's sound from the raw request body after
// checking it (docs/sounds.md).
func (s *Server) handleSetSound(w http.ResponseWriter, r *http.Request) {
	event, ok := soundEvent(w, r)
	if !ok {
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, sound.MaxBytes))
	if _, tooBig := errors.AsType[*http.MaxBytesError](err); tooBig {
		writeError(w, http.StatusRequestEntityTooLarge, "sound_too_large")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	switch _, err := sound.Check(data); {
	case errors.Is(err, sound.ErrChannels):
		writeError(w, http.StatusBadRequest, "sound_not_mono")
		return
	case errors.Is(err, sound.ErrTooLong):
		writeError(w, http.StatusBadRequest, "sound_too_long")
		return
	case err != nil:
		writeError(w, http.StatusBadRequest, "invalid_sound")
		return
	}
	version, err := s.store.SetSound(r.Context(), event, data)
	if err != nil {
		internalError(w, r, err)
		return
	}
	s.audit(r, auditSoundSet, targetName(store.AuditSound, event), detail("size", len(data)))
	s.events.Publish(Event{Type: EventSounds}, everyone)
	writeJSON(w, http.StatusOK, store.SoundInfo{Event: event, Version: version, Size: len(data)})
}

// handleDeleteSound removes an event's sound.
func (s *Server) handleDeleteSound(w http.ResponseWriter, r *http.Request) {
	event, ok := soundEvent(w, r)
	if !ok {
		return
	}
	err := s.store.DeleteSound(r.Context(), event)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	s.audit(r, auditSoundRemoved, targetName(store.AuditSound, event))
	s.events.Publish(Event{Type: EventSounds}, everyone)
	w.WriteHeader(http.StatusNoContent)
}
