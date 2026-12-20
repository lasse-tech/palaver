// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/lasse-tech/palaver/server/internal/store"
)

// Key material sizes (docs/e2ee.md).
const (
	saltLen          = 16
	publicKeyLen     = 32 // raw X25519
	verifierLen      = 32
	recoveryCodes    = 5
	maxWrappedKeyLen = 512
	maxSealedKeyLen  = 256
)

// keysRequest is a client's key material at registration.
type keysRequest struct {
	Salt              []byte          `json:"salt"`
	PublicKey         []byte          `json:"public_key"`
	WrappedPrivateKey []byte          `json:"wrapped_private_key"`
	Recovery          []recoveryEntry `json:"recovery"`
}

// recoveryEntry is one backup key as a client sends it.
type recoveryEntry struct {
	Verifier          []byte `json:"verifier"`
	WrappedPrivateKey []byte `json:"wrapped_private_key"`
}

// keys validates the request and returns what the store keeps.
func (k keysRequest) keys() (store.Keys, bool) {
	if len(k.Salt) != saltLen || len(k.PublicKey) != publicKeyLen || !wrappedOK(k.WrappedPrivateKey) {
		return store.Keys{}, false
	}
	codes, ok := recoveryCodeSet(k.Recovery)
	if !ok {
		return store.Keys{}, false
	}
	return store.Keys{Salt: k.Salt, PublicKey: k.PublicKey, WrappedPrivateKey: k.WrappedPrivateKey, Recovery: codes}, true
}

// recoveryCodeSet validates exactly recoveryCodes backup keys; verifiers
// stored as SHA-256.
func recoveryCodeSet(entries []recoveryEntry) ([]store.RecoveryCode, bool) {
	if len(entries) != recoveryCodes {
		return nil, false
	}
	out := make([]store.RecoveryCode, 0, len(entries))
	for _, r := range entries {
		if len(r.Verifier) != verifierLen || !wrappedOK(r.WrappedPrivateKey) {
			return nil, false
		}
		h := sha256.Sum256(r.Verifier)
		out = append(out, store.RecoveryCode{VerifierHash: h[:], WrappedPrivateKey: r.WrappedPrivateKey})
	}
	return out, true
}

func wrappedOK(b []byte) bool {
	return len(b) > 0 && len(b) <= maxWrappedKeyLen
}

// fakeBytes derives n stable, secret-dependent bytes for an unknown username.
func (s *Server) fakeBytes(r *http.Request, purpose, username string, n int) ([]byte, error) {
	secret, err := s.store.Secret(r.Context(), "fake_salt")
	if err != nil {
		return nil, err
	}
	var out []byte
	for i := 0; len(out) < n; i++ {
		m := hmac.New(sha256.New, secret)
		m.Write([]byte(purpose + "|" + strings.ToLower(username) + "|" + strconv.Itoa(i)))
		out = m.Sum(out)
	}
	return out[:n], nil
}

// handleLoginParams returns the account's scrypt salt, or a fake stable one
// for an unknown username.
func (s *Server) handleLoginParams(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
	}
	if !decode(w, r, &req) {
		return
	}
	// Trims stray spaces (#123).
	req.Username = strings.TrimSpace(req.Username)
	salt, err := s.store.LoginSalt(r.Context(), req.Username)
	if errors.Is(err, store.ErrNotFound) {
		salt, err = s.fakeBytes(r, "salt", req.Username, saltLen)
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Salt []byte `json:"salt"`
	}{salt})
}

// handleMyKeys returns the caller's public key and wrapped private key.
func (s *Server) handleMyKeys(w http.ResponseWriter, r *http.Request) {
	pub, wrapped, err := s.store.UserKeys(r.Context(), caller(r.Context()).user.ID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		PublicKey         []byte `json:"public_key"`
		WrappedPrivateKey []byte `json:"wrapped_private_key"`
	}{pub, wrapped})
}

// fakeWrappedLen: wrapped X25519 PKCS#8 key (12-byte nonce, 48-byte key,
// 16-byte tag).
const fakeWrappedLen = 12 + 48 + 16

// recoveryParam is one backup key slot; ID is the slot index (0–4), not
// the database ID.
type recoveryParam struct {
	ID                int    `json:"id"`
	WrappedPrivateKey []byte `json:"wrapped_private_key"`
}

// handleRecoveryParams returns the wrapped private keys of an account's
// backup keys; fake stable entries for used keys and unknown accounts.
func (s *Server) handleRecoveryParams(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
	}
	if !decode(w, r, &req) {
		return
	}
	// Trims stray spaces (#123).
	req.Username = strings.TrimSpace(req.Username)
	_, codes, err := s.store.RecoveryCodes(r.Context(), req.Username)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		internalError(w, r, err)
		return
	}
	out := make([]recoveryParam, recoveryCodes)
	for i := range out {
		out[i].ID = i
		if i < len(codes) && !codes[i].Used {
			out[i].WrappedPrivateKey = codes[i].WrappedPrivateKey
			continue
		}
		b, err := s.fakeBytes(r, "recovery"+strconv.Itoa(i), req.Username, fakeWrappedLen)
		if err != nil {
			internalError(w, r, err)
			return
		}
		out[i].WrappedPrivateKey = b
	}
	writeJSON(w, http.StatusOK, struct {
		Codes []recoveryParam `json:"codes"`
	}{out})
}

// handleRecover signs in with a backup key: sets the new login secret and
// re-wrapped private key, uses up the backup key, ends all other sessions
// and starts a new one.
func (s *Server) handleRecover(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username          string `json:"username"`
		CodeID            int64  `json:"code_id"`
		Verifier          []byte `json:"verifier"`
		Salt              []byte `json:"salt"`
		AuthKey           string `json:"auth_key"`
		WrappedPrivateKey []byte `json:"wrapped_private_key"`
	}
	if !decode(w, r, &req) {
		return
	}
	// Trims stray spaces (#123).
	req.Username = strings.TrimSpace(req.Username)
	if len(req.Salt) != saltLen || !wrappedOK(req.WrappedPrivateKey) ||
		!validSecret(req.AuthKey) {
		writeError(w, http.StatusBadRequest, "invalid_keys")
		return
	}
	failures := s.failureKey(r, req.Username)
	try, allowed := s.tryAttempt(w, failures)
	if !allowed {
		return
	}
	defer try.done()
	userID, codes, err := s.store.RecoveryCodes(r.Context(), req.Username)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		internalError(w, r, err)
		return
	}
	// CodeID: slot index from handleRecoveryParams.
	given := sha256.Sum256(req.Verifier)
	var codeID int64
	if req.CodeID >= 0 && req.CodeID < int64(len(codes)) {
		if c := codes[req.CodeID]; !c.Used && subtle.ConstantTimeCompare(c.VerifierHash, given[:]) == 1 {
			codeID = c.ID
		}
	}
	if codeID == 0 {
		try.fail()
		if userID != 0 {
			s.audit(r, auditRecoveryFailed, target(store.AuditUser, userID, ""), detail("reason", "invalid_backup_key"))
		} else {
			s.audit(r, auditRecoveryFailed, detail("reason", "unknown_account"))
		}
		writeError(w, http.StatusForbidden, "invalid_backup_key")
		return
	}
	user, _, err := s.store.Credentials(r.Context(), req.Username)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if user.Banned {
		s.audit(r, auditRecoveryFailed, target(store.AuditUser, userID, user.DisplayName),
			detail("reason", "account_banned"))
		writeError(w, http.StatusForbidden, "account_banned")
		return
	}
	hash, err := s.hashPassword(r.Context(), req.AuthKey)
	if err != nil {
		gateFailed(w, r, err)
		return
	}
	if err := s.store.Recover(r.Context(), userID, codeID, hash, req.Salt, req.WrappedPrivateKey); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusForbidden, "invalid_backup_key")
			return
		}
		internalError(w, r, err)
		return
	}
	// Closes the ended sessions' event connections and calls.
	s.leaveVoice(r.Context(), userID)
	s.audit(r, auditRecovered, actor(user.ID, user.DisplayName), detail("backup_key", req.CodeID))
	s.startSession(w, r, user, http.StatusOK)
}
