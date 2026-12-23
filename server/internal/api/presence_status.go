// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/lasse-tech/palaver/server/internal/store"
)

// handleSetPresence records the caller's status (heartbeat).
func (s *Server) handleSetPresence(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Status string `json:"status"`
		// Idle: seconds without input (desktop app).
		Idle *int `json:"idle"`
		// Activity: game being played (desktop app); empty: none.
		Activity string `json:"activity"`
	}
	if !decode(w, r, &req) {
		return
	}
	if !validStatus(req.Status) || (req.Idle != nil && *req.Idle < 0) {
		writeError(w, http.StatusBadRequest, "invalid_status")
		return
	}
	activity, ok := validActivity(req.Activity)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_activity")
		return
	}
	p := caller(r.Context())
	s.setPresence(p.user, p.token, req.Status, req.Idle, activity)
	w.WriteHeader(http.StatusNoContent)
}

func validStatus(status string) bool {
	switch status {
	case statusOnline, statusIdle, statusDND, statusInvisible, statusOffline:
		return true
	default:
		return false
	}
}

// validActivity trims a game name: one line, at most maxStatusTextLen
// characters, no control characters; bidi controls are dropped.
func validActivity(activity string) (string, bool) {
	activity = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, activity))
	ok := utf8.RuneCountInString(activity) <= maxStatusTextLen && !strings.ContainsFunc(activity, unicode.IsControl)
	return activity, ok
}

// setPresence records a session's report and raises EventMembers on any status
// or activity change; not for pending accounts.
func (s *Server) setPresence(u store.User, token, status string, idle *int, activity string) {
	changed := s.presence.set(u.ID, sessionKey(token), status)
	if s.presence.setActivity(u.ID, sessionKey(token), activity) {
		changed = true
	}
	// No idle time: earlier report cleared.
	seconds := -1
	if idle != nil && *idle >= 0 {
		seconds = *idle
	}
	s.presence.reportIdle(u.ID, sessionKey(token), seconds)
	if changed && !u.Pending {
		s.members.raise()
	}
}

// handleSetStatusText sets the caller's status line; empty clears it.
// The request may say when the line clears itself (expires_at, within
// maxStatusTextAge); a bot's line never does.
func (s *Server) handleSetStatusText(w http.ResponseWriter, r *http.Request) {
	req, ok := statusText(w, r)
	if !ok {
		return
	}
	if req.ExpiresAt != nil {
		if at := *req.ExpiresAt; !at.After(time.Now()) || at.After(time.Now().Add(maxStatusTextAge)) {
			writeError(w, http.StatusBadRequest, "invalid_status_text_expiry")
			return
		}
	}
	u := caller(r.Context()).user
	if err := s.store.SetStatusText(r.Context(), u.ID, req.StatusText, req.ExpiresAt); err != nil {
		internalError(w, r, err)
		return
	}
	u.StatusText = req.StatusText
	u.StatusTextExpiresAt = nil
	if req.StatusText != "" {
		u.StatusTextExpiresAt = req.ExpiresAt
	}
	s.profileChanged(u)
	writeJSON(w, http.StatusOK, u)
}

// maxStatusTextAge: the longest a status line may be set to clear after (the
// profile offers a week); a little more for clocks that differ.
const maxStatusTextAge = 8 * 24 * time.Hour

// handleSetBotStatusText sets a bot account's status line.
func (s *Server) handleSetBotStatusText(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	req, ok := statusText(w, r)
	if !ok {
		return
	}
	text := req.StatusText
	u, err := s.store.SetBotStatusText(r.Context(), id, text)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	s.audit(r, auditBotStatusSet, target(store.AuditUser, id, u.DisplayName), detail("status_text", text))
	s.profileChanged(u)
	writeJSON(w, http.StatusOK, u)
}

// maxTitleLen: characters of a title next to a name.
const maxTitleLen = 32

// handleSetHideTitle hides or shows the caller's own title.
func (s *Server) handleSetHideTitle(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Hide bool `json:"hide"`
	}
	if !decode(w, r, &req) {
		return
	}
	u, err := s.store.SetHideTitle(r.Context(), caller(r.Context()).user.ID, req.Hide)
	if err != nil {
		internalError(w, r, err)
		return
	}
	s.profileChanged(u)
	writeJSON(w, http.StatusOK, u)
}

// handleSetTitle gives a member a title (admins); "" clears it.
func (s *Server) handleSetTitle(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req struct {
		Title string `json:"title"`
	}
	if !decode(w, r, &req) {
		return
	}
	title := strings.TrimSpace(req.Title)
	if utf8.RuneCountInString(title) > maxTitleLen || !plainLine(title) {
		writeError(w, http.StatusBadRequest, "invalid_title")
		return
	}
	u, err := s.store.SetTitle(r.Context(), id, title)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	s.audit(r, auditUserTitle, target(store.AuditUser, id, u.DisplayName), detail("title", title))
	s.profileChanged(u)
	writeJSON(w, http.StatusOK, u)
}

// statusTextRequest sets a status line; ExpiresAt: when it clears itself.
type statusTextRequest struct {
	StatusText string     `json:"status_text"`
	ExpiresAt  *time.Time `json:"expires_at"`
}

// statusText reads a status line: trimmed, one line, at most
// maxStatusTextLen characters (plainLine); "" clears it.
func statusText(w http.ResponseWriter, r *http.Request) (statusTextRequest, bool) {
	var req statusTextRequest
	if !decode(w, r, &req) {
		return req, false
	}
	req.StatusText = strings.TrimSpace(req.StatusText)
	if utf8.RuneCountInString(req.StatusText) > maxStatusTextLen || !plainLine(req.StatusText) {
		writeError(w, http.StatusBadRequest, "invalid_status_text")
		return req, false
	}
	return req, true
}

// handleSetDisplayName renames the caller: 1 to maxDisplayNameLen characters,
// unique like at sign-up.
func (s *Server) handleSetDisplayName(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DisplayName string `json:"display_name"`
	}
	if !decode(w, r, &req) {
		return
	}
	name, ok := displayName(req.DisplayName)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_display_name")
		return
	}
	old := caller(r.Context()).user
	var u store.User
	err := s.nameFree(r.Context(), name, old.ID)
	if err == nil {
		u, err = s.store.SetDisplayName(r.Context(), old.ID, name)
	}
	if errors.Is(err, store.ErrDisplayNameTaken) {
		writeError(w, http.StatusConflict, "display_name_taken")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	if u.DisplayName != old.DisplayName {
		s.audit(r, auditDisplayNameChanged, target(store.AuditUser, u.ID, u.DisplayName), detail("previous", old.DisplayName))
		s.profileChanged(u)
	}
	writeJSON(w, http.StatusOK, u)
}
