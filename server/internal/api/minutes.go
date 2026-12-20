// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/lasse-tech/palaver/server/internal/perm"
	"github.com/lasse-tech/palaver/server/internal/store"
)

// Minutes in a voice channel (#120): encrypted Yjs updates (docs/e2ee.md),
// stored and pushed to the channel's viewers. Start and write: speak; end:
// starter or moderate.

const (
	// maxMinutesUpdate caps one encrypted update.
	maxMinutesUpdate = 1 << 20
	// maxMinutesInline: larger updates are sent without body; clients fetch them.
	maxMinutesInline = 16 << 10
	// minutesPage: updates per GET.
	minutesPage = 1000
	// maxMinutesAwareness caps a cursor report; awarenessEvery: minimum interval
	// per connection (relayAwareness).
	maxMinutesAwareness = 2 << 10
	awarenessEvery      = 50 * time.Millisecond
)

// minutesChannel loads an encrypted voice channel the caller may see from
// the path, with the caller's permissions in it.
func (s *Server) minutesChannel(w http.ResponseWriter, r *http.Request) (store.Channel, perm.Set, bool) {
	c, ok := s.encryptedChannel(w, r)
	if !ok {
		return store.Channel{}, 0, false
	}
	if c.Kind != store.KindVoice {
		writeError(w, http.StatusNotFound, "not_found")
		return store.Channel{}, 0, false
	}
	perms, _, ok := s.channelPerms(w, r, c)
	return c, perms, ok
}

// minutesBody reads an encrypted update from the raw request body and its
// key version from ?key_version=.
func minutesBody(w http.ResponseWriter, r *http.Request) (int, []byte, bool) {
	version, err := strconv.Atoi(r.URL.Query().Get("key_version"))
	if err != nil || version < 1 {
		writeError(w, http.StatusBadRequest, "invalid_minutes")
		return 0, nil, false
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxMinutesUpdate))
	if _, tooBig := errors.AsType[*http.MaxBytesError](err); tooBig {
		writeError(w, http.StatusRequestEntityTooLarge, "minutes_update_too_large")
		return 0, nil, false
	}
	if err != nil || len(body) == 0 {
		writeError(w, http.StatusBadRequest, "invalid_minutes")
		return 0, nil, false
	}
	return version, body, true
}

// minutesError answers a store error of the minutes.
func minutesError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "minutes_not_found")
	case errors.Is(err, store.ErrMinutesRunning):
		writeError(w, http.StatusConflict, "minutes_running")
	case errors.Is(err, store.ErrMinutesFull):
		writeError(w, http.StatusRequestEntityTooLarge, "minutes_full")
	case errors.Is(err, store.ErrUnknownVersion):
		writeError(w, http.StatusBadRequest, "invalid_minutes")
	case errors.Is(err, store.ErrStaleVersion):
		writeError(w, http.StatusConflict, "key_version_stale")
	default:
		internalError(w, r, err)
	}
}

// handleGetMinutes returns the channel's running minutes, or null.
func (s *Server) handleGetMinutes(w http.ResponseWriter, r *http.Request) {
	c, _, ok := s.minutesChannel(w, r)
	if !ok {
		return
	}
	m, err := s.store.ChannelMinutes(r.Context(), c.ID)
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

// handleStartMinutes starts empty minutes.
func (s *Server) handleStartMinutes(w http.ResponseWriter, r *http.Request) {
	c, perms, ok := s.minutesChannel(w, r)
	if !ok {
		return
	}
	if !perms.Has(perm.Speak) {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	m, err := s.store.StartMinutes(r.Context(), c.ID, caller(r.Context()).user.ID)
	if err != nil {
		minutesError(w, r, err)
		return
	}
	s.audit(r, auditMinutesStarted, inChannel(c))
	s.events.Publish(Event{Type: EventMinutes, ChannelID: c.ID, MinutesID: m.ID}, s.seeing(c))
	writeJSON(w, http.StatusCreated, m)
}

// handleMinutesUpdates returns the updates after ?after= (an update id),
// oldest first, at most minutesPage.
func (s *Server) handleMinutesUpdates(w http.ResponseWriter, r *http.Request) {
	c, _, ok := s.minutesChannel(w, r)
	if !ok {
		return
	}
	mid, ok := pathID(w, r, "mid")
	if !ok {
		return
	}
	after, err := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	if err != nil {
		after = 0
	}
	updates, err := s.store.MinutesUpdates(r.Context(), c.ID, mid, after, minutesPage)
	if err != nil {
		minutesError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, updates)
}

// handleAddMinutesUpdate stores an update and pushes it to the channel's
// viewers.
func (s *Server) handleAddMinutesUpdate(w http.ResponseWriter, r *http.Request) {
	c, perms, ok := s.minutesChannel(w, r)
	if !ok {
		return
	}
	if !perms.Has(perm.Speak) {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	mid, ok := pathID(w, r, "mid")
	if !ok {
		return
	}
	version, body, ok := minutesBody(w, r)
	if !ok {
		return
	}
	u, err := s.store.AddMinutesUpdate(r.Context(), c.ID, mid, caller(r.Context()).user.ID, version, body)
	if err != nil {
		minutesError(w, r, err)
		return
	}
	ev := Event{Type: EventMinutesUpdate, ChannelID: c.ID, MinutesID: mid, Rev: u.ID, Author: u.Author}
	if len(u.Body) <= maxMinutesInline {
		ev.KeyVersion, ev.Body = u.KeyVersion, u.Body
	}
	s.events.Publish(ev, s.seeing(c))
	writeJSON(w, http.StatusCreated, struct {
		ID int64 `json:"id"`
	}{u.ID})
}

// handleCompactMinutes replaces the updates up to ?upto= with one; no event.
func (s *Server) handleCompactMinutes(w http.ResponseWriter, r *http.Request) {
	c, perms, ok := s.minutesChannel(w, r)
	if !ok {
		return
	}
	if !perms.Has(perm.Speak) {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	mid, ok := pathID(w, r, "mid")
	if !ok {
		return
	}
	upto, err := strconv.ParseInt(r.URL.Query().Get("upto"), 10, 64)
	if err != nil || upto < 1 {
		writeError(w, http.StatusBadRequest, "invalid_minutes")
		return
	}
	version, body, ok := minutesBody(w, r)
	if !ok {
		return
	}
	u, err := s.store.CompactMinutes(r.Context(), c.ID, mid, upto, caller(r.Context()).user.ID, version, body)
	if err != nil {
		minutesError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		ID int64 `json:"id"`
	}{u.ID})
}

// handleEndMinutes ends the minutes: starter or moderator.
func (s *Server) handleEndMinutes(w http.ResponseWriter, r *http.Request) {
	c, perms, ok := s.minutesChannel(w, r)
	if !ok {
		return
	}
	mid, ok := pathID(w, r, "mid")
	if !ok {
		return
	}
	m, err := s.store.ChannelMinutes(r.Context(), c.ID)
	if err == nil && m.ID != mid {
		err = store.ErrNotFound
	}
	if err != nil {
		minutesError(w, r, err)
		return
	}
	starter := m.StartedBy != nil && m.StartedBy.ID == caller(r.Context()).user.ID
	if !starter && !perms.Has(perm.Moderate) {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	if err := s.store.EndMinutes(r.Context(), c.ID, mid); err != nil {
		minutesError(w, r, err)
		return
	}
	s.audit(r, auditMinutesEnded, inChannel(c))
	s.events.Publish(Event{Type: EventMinutes, ChannelID: c.ID, MinutesID: mid}, s.seeing(c))
	w.WriteHeader(http.StatusNoContent)
}

// relayAwareness forwards an unstored cursor report from sub to the channel's
// viewers if the sender may write; oversized or too frequent reports are
// dropped.
func (s *Server) relayAwareness(ctx context.Context, sub *subscriber, channelID, minutesID int64, keyVersion int, body []byte) {
	now := time.Now()
	if now.Sub(sub.lastAwareness) < awarenessEvery || len(body) == 0 || len(body) > maxMinutesAwareness || keyVersion < 1 || minutesID < 1 {
		return
	}
	sub.lastAwareness = now
	c, err := s.store.Channel(ctx, channelID)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			slog.WarnContext(ctx, "minutes awareness", "err", err)
		}
		return
	}
	p := sub.principal()
	a := channelAccess{p: p, overrides: p.channels}
	if c.Kind != store.KindVoice || c.Landing || !a.canSee(c) || !a.in(c).Has(perm.Speak) {
		return
	}
	// Only for the running minutes under the current key: no relay of junk.
	if current, err := s.store.MinutesCurrent(ctx, c.ID, minutesID, keyVersion); err != nil || !current {
		if err != nil {
			slog.WarnContext(ctx, "minutes awareness", "err", err)
		}
		return
	}
	s.events.Publish(Event{
		Type: EventMinutesAwareness, ChannelID: c.ID, MinutesID: minutesID, Author: p.user.ID,
		KeyVersion: keyVersion, Body: body,
	}, s.seeing(c))
}

// maxTemplateCiphertext caps a template (name and Markdown, encrypted).
const maxTemplateCiphertext = 48 << 10

// templateChannel loads a visible voice channel whose templates the caller
// may manage (manage_channels).
func (s *Server) templateChannel(w http.ResponseWriter, r *http.Request) (store.Channel, bool) {
	c, _, ok := s.managedChannel(w, r)
	if !ok {
		return store.Channel{}, false
	}
	if c.Kind != store.KindVoice || c.Landing {
		writeError(w, http.StatusNotFound, "not_found")
		return store.Channel{}, false
	}
	return c, true
}

// templateBody reads a template's key version and ciphertext.
func templateBody(w http.ResponseWriter, r *http.Request) (int, []byte, bool) {
	var req struct {
		KeyVersion int    `json:"key_version"`
		Body       []byte `json:"body"`
	}
	if !decode(w, r, &req) {
		return 0, nil, false
	}
	if req.KeyVersion < 1 || len(req.Body) == 0 || len(req.Body) > maxTemplateCiphertext {
		writeError(w, http.StatusBadRequest, "invalid_template")
		return 0, nil, false
	}
	return req.KeyVersion, req.Body, true
}

// templateError answers a store error of a template.
func templateError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrTooManyTemplates):
		writeError(w, http.StatusConflict, "too_many_templates")
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found")
	case errors.Is(err, store.ErrUnknownVersion):
		writeError(w, http.StatusBadRequest, "invalid_template")
	case errors.Is(err, store.ErrStaleVersion):
		writeError(w, http.StatusConflict, "key_version_stale")
	default:
		internalError(w, r, err)
	}
}

// handleMinutesTemplates lists the channel's templates.
func (s *Server) handleMinutesTemplates(w http.ResponseWriter, r *http.Request) {
	c, _, ok := s.minutesChannel(w, r)
	if !ok {
		return
	}
	templates, err := s.store.MinutesTemplates(r.Context(), c.ID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, templates)
}

// handleAddMinutesTemplate stores a new template.
func (s *Server) handleAddMinutesTemplate(w http.ResponseWriter, r *http.Request) {
	c, ok := s.templateChannel(w, r)
	if !ok {
		return
	}
	version, body, ok := templateBody(w, r)
	if !ok {
		return
	}
	t, err := s.store.AddMinutesTemplate(r.Context(), c.ID, caller(r.Context()).user.ID, version, body)
	if err != nil {
		templateError(w, r, err)
		return
	}
	s.events.Publish(Event{Type: EventMinutesTemplates, ChannelID: c.ID}, s.seeing(c))
	s.audit(r, auditTemplateSet, inChannel(c))
	writeJSON(w, http.StatusCreated, t)
}

// handleUpdateMinutesTemplate replaces a template's content.
func (s *Server) handleUpdateMinutesTemplate(w http.ResponseWriter, r *http.Request) {
	c, ok := s.templateChannel(w, r)
	if !ok {
		return
	}
	tid, ok := pathID(w, r, "tid")
	if !ok {
		return
	}
	version, body, ok := templateBody(w, r)
	if !ok {
		return
	}
	if err := s.store.UpdateMinutesTemplate(r.Context(), c.ID, tid, caller(r.Context()).user.ID, version, body); err != nil {
		templateError(w, r, err)
		return
	}
	s.events.Publish(Event{Type: EventMinutesTemplates, ChannelID: c.ID}, s.seeing(c))
	s.audit(r, auditTemplateSet, inChannel(c))
	w.WriteHeader(http.StatusNoContent)
}

// handleDeleteMinutesTemplate removes a template.
func (s *Server) handleDeleteMinutesTemplate(w http.ResponseWriter, r *http.Request) {
	c, ok := s.templateChannel(w, r)
	if !ok {
		return
	}
	tid, ok := pathID(w, r, "tid")
	if !ok {
		return
	}
	if err := s.store.DeleteMinutesTemplate(r.Context(), c.ID, tid); err != nil {
		templateError(w, r, err)
		return
	}
	s.events.Publish(Event{Type: EventMinutesTemplates, ChannelID: c.ID}, s.seeing(c))
	s.audit(r, auditTemplateDeleted, inChannel(c))
	w.WriteHeader(http.StatusNoContent)
}
