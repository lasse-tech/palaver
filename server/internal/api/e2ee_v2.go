// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"crypto/ed25519"
	"errors"
	"net/http"
	"strconv"

	"github.com/lasse-tech/palaver/server/internal/auth"
	"github.com/lasse-tech/palaver/server/internal/store"
)

// signingKeyLen: raw Ed25519 public key size.
const signingKeyLen = 32

// handleSetSigningKey sets the caller's Ed25519 public key once
// (docs/e2ee.md, version 2).
func (s *Server) handleSetSigningKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SigningKey []byte `json:"signing_key"`
	}
	if !decode(w, r, &req) {
		return
	}
	if len(req.SigningKey) != signingKeyLen {
		writeError(w, http.StatusBadRequest, "invalid_keys")
		return
	}
	set, err := s.store.SetSigningKey(r.Context(), caller(r.Context()).user.ID, req.SigningKey)
	switch {
	case errors.Is(err, store.ErrSigningKeyExists):
		writeError(w, http.StatusConflict, "keys_exist")
	case err != nil:
		internalError(w, r, err)
	default:
		// Sent at every start; audited only the first time.
		if set {
			s.audit(r, auditSigningKeySet)
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// identityBindingLabel prefixes what a member signs to vouch for their X25519
// public key (docs/e2ee.md, "Version 3"); never change.
const identityBindingLabel = "palaver/identity-binding/v1|user:"

// identityBindingMessage is the signed data: label, user ID, "|", raw public key.
func identityBindingMessage(userID int64, publicKey []byte) []byte {
	return append([]byte(identityBindingLabel+strconv.FormatInt(userID, 10)+"|"), publicKey...)
}

// handleSetIdentityBinding stores the caller's signature over their public
// key, made with their signing key. palaverd checks it only so that no
// garbage is stored; the clients check it themselves.
func (s *Server) handleSetIdentityBinding(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Binding []byte `json:"identity_binding"`
	}
	if !decode(w, r, &req) {
		return
	}
	userID := caller(r.Context()).user.ID
	publicKey, signingKey, err := s.store.IdentityKeys(r.Context(), userID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusConflict, "keys_missing")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	if len(req.Binding) != ed25519.SignatureSize || len(signingKey) != ed25519.PublicKeySize ||
		!ed25519.Verify(signingKey, identityBindingMessage(userID, publicKey), req.Binding) {
		writeError(w, http.StatusBadRequest, "invalid_keys")
		return
	}
	set, err := s.store.SetIdentityBinding(r.Context(), userID, req.Binding)
	switch {
	case errors.Is(err, store.ErrSigningKeyExists):
		writeError(w, http.StatusConflict, "keys_exist")
	case err != nil:
		internalError(w, r, err)
	default:
		if set {
			s.audit(r, auditIdentityBound)
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// handleSigningKeys lists the members' signing keys.
func (s *Server) handleSigningKeys(w http.ResponseWriter, r *http.Request) {
	keys, err := s.store.SigningKeys(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, keys)
}

// checkCurrentSecret verifies the caller's current login secret with
// sign-in guards; op: audit operation. Writes the response on false.
func (s *Server) checkCurrentSecret(w http.ResponseWriter, r *http.Request, secret, op string) bool {
	p := caller(r.Context())
	user := p.user
	hash := auth.HashToken(p.token)
	parent, err := s.store.SessionParent(r.Context(), hash)
	if err != nil {
		internalError(w, r, err)
		return false
	}
	if parent != nil {
		hash = parent
	}
	failures := sessionFailureKey(hash)
	try, allowed := s.tryAttempt(w, failures)
	if !allowed {
		return false
	}
	defer try.done()
	stored, err := s.store.PasswordHash(r.Context(), user.ID)
	if err != nil {
		internalError(w, r, err)
		return false
	}
	ok, err := s.verifyPassword(r.Context(), secret, stored)
	if err != nil {
		gateFailed(w, r, err)
		return false
	}
	if !ok {
		try.fail()
		s.audit(r, auditPasswordFailed, detail("operation", op))
		writeError(w, http.StatusForbidden, "invalid_credentials")
		return false
	}
	return true
}

// handleChangePassword replaces the login secret and wrapped private key
// after checking the current secret; ends other sessions.
func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CurrentAuthKey    string `json:"current_auth_key"`
		Salt              []byte `json:"salt"`
		AuthKey           string `json:"auth_key"`
		WrappedPrivateKey []byte `json:"wrapped_private_key"`
	}
	if !decode(w, r, &req) {
		return
	}
	if len(req.Salt) != saltLen || !wrappedOK(req.WrappedPrivateKey) ||
		!validSecret(req.AuthKey) {
		writeError(w, http.StatusBadRequest, "invalid_keys")
		return
	}
	if !s.checkCurrentSecret(w, r, req.CurrentAuthKey, "password_change") {
		return
	}
	hash, err := s.hashPassword(r.Context(), req.AuthKey)
	if err != nil {
		gateFailed(w, r, err)
		return
	}
	p := caller(r.Context())
	err = s.store.ChangePassword(r.Context(), p.user.ID, auth.HashToken(p.token), hash, req.Salt, req.WrappedPrivateKey)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusConflict, "keys_missing")
	case err != nil:
		internalError(w, r, err)
	default:
		// Closes the ended sessions' event connections and calls now; LiveKit
		// knows no sessions, so a call on this device ends as well.
		s.leaveVoice(r.Context(), p.user.ID)
		s.audit(r, auditPasswordChanged)
		w.WriteHeader(http.StatusNoContent)
	}
}

// handleReplaceBackupKeys replaces the caller's five backup keys after
// checking the current login secret.
func (s *Server) handleReplaceBackupKeys(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AuthKey  string          `json:"auth_key"`
		Recovery []recoveryEntry `json:"recovery"`
	}
	if !decode(w, r, &req) {
		return
	}
	codes, ok := recoveryCodeSet(req.Recovery)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_keys")
		return
	}
	if !s.checkCurrentSecret(w, r, req.AuthKey, "backup_keys") {
		return
	}
	if err := s.store.ReplaceRecoveryCodes(r.Context(), caller(r.Context()).user.ID, codes); err != nil {
		internalError(w, r, err)
		return
	}
	s.audit(r, auditBackupKeysReplaced)
	w.WriteHeader(http.StatusNoContent)
}

// handleDeleteMe deletes the caller's account after checking the current
// login secret, optionally with their messages; last_admin for the last admin.
func (s *Server) handleDeleteMe(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AuthKey        string `json:"auth_key"`
		DeleteMessages bool   `json:"delete_messages"`
	}
	if !decode(w, r, &req) {
		return
	}
	if !s.checkCurrentSecret(w, r, req.AuthKey, "delete_account") {
		return
	}
	p := caller(r.Context())
	channels, err := s.store.DeleteOwnAccount(r.Context(), p.user.ID, req.DeleteMessages)
	if err != nil {
		roleError(w, r, err)
		return
	}
	s.audit(r, auditAccountDeleted, actorGone, target(store.AuditUser, p.user.ID, p.user.DisplayName),
		detail("delete_messages", req.DeleteMessages), detail("pending", p.user.Pending))
	// Same cleanup as handleDeleteUser.
	s.leaveVoice(r.Context(), p.user.ID)
	s.presence.forget(p.user.ID)
	if p.user.Pending {
		s.events.Publish(Event{Type: EventPending}, admins)
	}
	for _, id := range channels {
		c, err := s.store.Channel(r.Context(), id)
		if err != nil {
			continue
		}
		s.events.Publish(Event{Type: EventMessages, ChannelID: c.ID}, s.seeing(c))
	}
	w.WriteHeader(http.StatusNoContent)
}
