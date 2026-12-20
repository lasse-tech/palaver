// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/lasse-tech/palaver/server/internal/auth"
	"github.com/lasse-tech/palaver/server/internal/store"
)

// Account constraints.
const (
	minUsernameLen    = 3
	maxUsernameLen    = 32
	minPasswordLen    = 8
	maxPasswordLen    = 256
	maxDisplayNameLen = 32
	// maxStatusTextLen: column check, migration 0022.
	maxStatusTextLen = 128
)

var usernamePattern = regexp.MustCompile(fmt.Sprintf(`^[A-Za-z0-9_.-]{%d,%d}$`, minUsernameLen, maxUsernameLen))

// dummyHash: verified for unknown usernames (constant login timing).
var dummyHash = func() string {
	h, err := auth.HashPassword("palaver-dummy-password")
	if err != nil {
		panic(err)
	}
	return h
}()

// validSecret checks the length of a login secret (base64).
// validDisplayName: 1 to maxDisplayNameLen characters, no control or format
// characters (zero width, bidi overrides), which would let "Lars\u200b" pass
// for "Lars".
func validDisplayName(name string) bool {
	n := utf8.RuneCountInString(name)
	return n > 0 && n <= maxDisplayNameLen &&
		!strings.ContainsFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) })
}

func validSecret(secret string) bool {
	n := utf8.RuneCountInString(secret)
	return n >= minPasswordLen && n <= maxPasswordLen
}

type sessionResponse struct {
	Token string     `json:"token"`
	User  store.User `json:"user"`
}

// signUp is what a registration asks for, before any key material.
type signUp struct {
	Invite      string `json:"invite"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	// PrivacyAccepted: consent to the privacy policy (Options.PrivacyURL).
	PrivacyAccepted bool `json:"privacy_accepted"`
}

// check validates a registration before hashing and key generation;
// returns the invite hash (nil: none) and the trimmed display name.
func (s *Server) check(w http.ResponseWriter, r *http.Request, req signUp) ([]byte, string, bool) {
	if !usernamePattern.MatchString(req.Username) {
		writeError(w, http.StatusBadRequest, "invalid_username")
		return nil, "", false
	}
	// Display name required.
	displayName := strings.TrimSpace(req.DisplayName)
	if !validDisplayName(displayName) {
		writeError(w, http.StatusBadRequest, "invalid_display_name")
		return nil, "", false
	}
	if s.opts.PrivacyURL != "" && !req.PrivacyAccepted {
		writeError(w, http.StatusBadRequest, "privacy_not_accepted")
		return nil, "", false
	}
	// Invite: admitted at once. None: pending, if OpenRegistration.
	var invite []byte
	if req.Invite != "" {
		invite = auth.HashToken(req.Invite)
	} else if !s.opts.OpenRegistration {
		writeError(w, http.StatusForbidden, "invite_required")
		return nil, "", false
	}
	if err := s.store.CheckRegistration(r.Context(), invite, req.Username, displayName); err != nil {
		registerFailed(w, r, err)
		return nil, "", false
	}
	return invite, displayName, true
}

// handleCheckRegistration validates a registration before the client
// makes keys (#124, #127).
func (s *Server) handleCheckRegistration(w http.ResponseWriter, r *http.Request) {
	var req signUp
	if !decode(w, r, &req) {
		return
	}
	if _, _, ok := s.check(w, r, req); ok {
		w.WriteHeader(http.StatusNoContent)
	}
}

// usernameTries is how many usernames from one display name are tried.
const usernameTries = 50

// handleSuggestUsername proposes a free username for a display name (#126);
// only to who may register (open registration or a usable invite), since the
// answer tells which usernames exist.
func (s *Server) handleSuggestUsername(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DisplayName string `json:"display_name"`
		Invite      string `json:"invite"`
	}
	if !decode(w, r, &req) {
		return
	}
	name := strings.TrimSpace(req.DisplayName)
	if !validDisplayName(name) {
		writeError(w, http.StatusBadRequest, "invalid_display_name")
		return
	}
	if !s.opts.OpenRegistration {
		if req.Invite == "" {
			writeError(w, http.StatusForbidden, "invite_required")
			return
		}
		usable, err := s.store.UsableInvite(r.Context(), auth.HashToken(req.Invite))
		if err != nil {
			internalError(w, r, err)
			return
		}
		if !usable {
			writeError(w, http.StatusForbidden, "invalid_invite")
			return
		}
	}
	username, err := s.store.FreeUsername(r.Context(), usernameCandidates(usernameBase(name), usernameTries))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusConflict, "username_taken")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Username string `json:"username"`
	}{username})
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	// Password: client-derived login secret (docs/e2ee.md).
	var req struct {
		keysRequest
		signUp
		Password string `json:"password"`
	}
	if !decode(w, r, &req) {
		return
	}
	keys, ok := req.keys()
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_keys")
		return
	}
	if !validSecret(req.Password) {
		writeError(w, http.StatusBadRequest, "invalid_password")
		return
	}
	invite, displayName, ok := s.check(w, r, req.signUp)
	if !ok {
		return
	}
	hash, err := s.hashPassword(r.Context(), req.Password)
	if err != nil {
		gateFailed(w, r, err)
		return
	}
	var user store.User
	if invite != nil {
		user, err = s.store.Register(r.Context(), invite, req.Username, displayName, hash, s.opts.PrivacyURL, keys)
	} else {
		user, err = s.store.RegisterPending(r.Context(), req.Username, displayName, hash, s.opts.PrivacyURL, keys)
	}
	if err != nil {
		registerFailed(w, r, err)
		return
	}
	via := "invite"
	if invite == nil {
		via = "open"
	}
	s.audit(r, auditRegistered, actor(user.ID, user.DisplayName), detail("via", via), detail("pending", user.Pending))
	if user.Pending {
		s.events.Publish(Event{Type: EventPending}, admins)
	} else {
		s.events.Publish(Event{Type: EventMembers}, admitted)
		s.events.Publish(Event{Type: EventKeys}, admitted)
	}
	s.startSession(w, r, user, http.StatusCreated)
}

func registerFailed(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrInviteInvalid):
		writeError(w, http.StatusForbidden, "invalid_invite")
	case errors.Is(err, store.ErrUsernameTaken):
		writeError(w, http.StatusConflict, "username_taken")
	case errors.Is(err, store.ErrDisplayNameTaken):
		writeError(w, http.StatusConflict, "display_name_taken")
	case errors.Is(err, store.ErrTooManyPending):
		writeError(w, http.StatusServiceUnavailable, "too_many_pending")
	default:
		internalError(w, r, err)
	}
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decode(w, r, &req) {
		return
	}
	// Trims stray spaces (#123).
	req.Username = strings.TrimSpace(req.Username)
	// No bucket or hash for what no account could have.
	if !usernamePattern.MatchString(req.Username) || !validSecret(req.Password) {
		writeError(w, http.StatusUnauthorized, "invalid_credentials")
		return
	}
	failures := s.failureKey(r, req.Username)
	try, allowed := s.tryAttempt(w, failures)
	if !allowed {
		return
	}
	defer try.done()
	user, hash, err := s.store.Credentials(r.Context(), req.Username)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		internalError(w, r, err)
		return
	}
	known := err == nil
	if !known {
		hash = dummyHash
	}
	ok, err := s.verifyPassword(r.Context(), req.Password, hash)
	if err != nil {
		gateFailed(w, r, err)
		return
	}
	if !known || !ok {
		// Counts unknown names too.
		try.fail()
		// Typed name logged only for existing accounts.
		if known {
			s.audit(r, auditLoginFailed, target(store.AuditUser, user.ID, user.DisplayName),
				detail("reason", "invalid_credentials"))
		} else {
			s.audit(r, auditLoginFailed, detail("reason", "unknown_account"))
		}
		writeError(w, http.StatusUnauthorized, "invalid_credentials")
		return
	}
	// Ban reported only after a correct password.
	if user.Banned {
		s.audit(r, auditLoginFailed, target(store.AuditUser, user.ID, user.DisplayName),
			detail("reason", "account_banned"))
		writeError(w, http.StatusForbidden, "account_banned")
		return
	}
	if s.startSession(w, r, user, http.StatusOK) {
		s.audit(r, auditLogin, actor(user.ID, user.DisplayName))
	}
}

// startSession signs user in and writes the new session; false on
// failure (error written).
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, user store.User, status int) bool {
	token, hash := auth.NewToken()
	if err := s.store.CreateSession(r.Context(), user.ID, hash, time.Now().Add(SessionLifetime)); err != nil {
		internalError(w, r, err)
		return false
	}
	writeJSON(w, status, sessionResponse{Token: token, User: user})
	return true
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	p := caller(r.Context())
	if err := s.store.DeleteSession(r.Context(), auth.HashToken(p.token)); err != nil {
		internalError(w, r, err)
		return
	}
	// Closes this session's event connection.
	s.events.Refresh(p.user.ID)
	// Offline for this session only.
	s.setPresence(p.user, p.token, statusOffline, nil, "")
	s.audit(r, auditLogout)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	p := caller(r.Context())
	// Admins: member permissions too (memberView).
	var memberPerms *[]string
	member, ok, err := s.memberView(r.Context(), p)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if ok {
		mp := member.p.perms.List()
		memberPerms = &mp
	}
	// Owner decides about Dogan (docs/dogan.md).
	owner, err := s.store.ServerOwner(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		User              store.User `json:"user"`
		Permissions       []string   `json:"permissions"`
		MemberPermissions *[]string  `json:"member_permissions,omitempty"`
		ServerOwner       bool       `json:"server_owner,omitempty"`
	}{p.user, p.perms.List(), memberPerms, owner != 0 && owner == p.user.ID})
}

// handleRegistration returns whether an invite is needed, the landing
// channel and the privacy policy to accept (omitted: none).
func (s *Server) handleRegistration(w http.ResponseWriter, r *http.Request) {
	landing, err := s.store.LandingChannel(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Open    bool   `json:"open"`
		Landing string `json:"landing"`
		Privacy string `json:"privacy_url,omitempty"`
		Imprint string `json:"imprint_url,omitempty"`
	}{s.opts.OpenRegistration, landing.Name, s.opts.PrivacyURL, s.opts.ImprintURL})
}

// handleSetLastChannel stores the caller's open text channel.
func (s *Server) handleSetLastChannel(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ChannelID int64 `json:"channel_id"`
	}
	if !decode(w, r, &req) {
		return
	}
	p := caller(r.Context())
	c, err := s.store.Channel(r.Context(), req.ChannelID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	_, visible, ok := s.channelPerms(w, r, c)
	if !ok {
		return
	}
	if !visible {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	if err := s.store.SetLastChannel(r.Context(), p.user.ID, c.ID); err != nil {
		internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handlePendingUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.store.PendingUsers(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, users)
}

// handleApproveUser admits a pending account with the default role.
func (s *Server) handleApproveUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	roleID, err := s.store.DefaultRoleID(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	err = s.store.ApproveUser(r.Context(), id, roleID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	s.events.Refresh(id)
	s.events.Publish(Event{Type: EventMe}, only(id))
	s.events.Publish(Event{Type: EventPending}, admins)
	s.events.Publish(Event{Type: EventMembers}, admitted)
	s.events.Publish(Event{Type: EventKeys}, admitted)
	s.audit(r, auditUserApproved, target(store.AuditUser, id, ""))
	w.WriteHeader(http.StatusNoContent)
}

// DropOldPending deletes the accounts still waiting for an admin days after
// signing up and returns their number.
func (s *Server) DropOldPending(ctx context.Context, days int) (int, error) {
	ids, err := s.store.DeleteOldPending(ctx, days)
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		s.events.Refresh(id)
	}
	if len(ids) > 0 {
		s.events.Publish(Event{Type: EventPending}, admins)
	}
	return len(ids), nil
}

// handleRejectUser deletes a pending account.
func (s *Server) handleRejectUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	name := s.userName(r, id)
	err = s.store.RejectUser(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	s.events.Refresh(id)
	s.events.Publish(Event{Type: EventPending}, admins)
	s.audit(r, auditUserRejected, target(store.AuditUser, id, name))
	w.WriteHeader(http.StatusNoContent)
}
