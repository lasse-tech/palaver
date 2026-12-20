// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Errors of the end-to-end encryption store.
var (
	ErrKeysExist      = errors.New("keys already set up")
	ErrKeyConflict    = errors.New("channel key version conflict")
	ErrNoChannelKey   = errors.New("caller holds no key for this channel")
	ErrUnknownVersion = errors.New("unknown key version")
	ErrStaleVersion   = errors.New("a newer key version exists")
	// ErrNotEligible: key recipient unknown or not keyEligible.
	ErrNotEligible = errors.New("key recipient may not hold the channel's keys")
)

// Keys are an account's key material (docs/e2ee.md); opaque blobs.
type Keys struct {
	Salt              []byte
	PublicKey         []byte
	WrappedPrivateKey []byte
	Recovery          []RecoveryCode
}

// RecoveryCode is one backup key as the server stores it.
type RecoveryCode struct {
	ID                int64
	VerifierHash      []byte
	WrappedPrivateKey []byte
	Used              bool
}

// LoginSalt returns an account's scrypt salt. ErrNotFound for unknown
// usernames and accounts without keys.
func (s *Store) LoginSalt(ctx context.Context, username string) ([]byte, error) {
	var salt []byte
	err := s.pool.QueryRow(ctx, `
		SELECT kdf_salt FROM users WHERE lower(username) = lower($1) AND kdf_salt IS NOT NULL`, username).Scan(&salt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("look up salt: %w", err)
	}
	return salt, nil
}

// Secret returns a per-install secret.
func (s *Store) Secret(ctx context.Context, name string) ([]byte, error) {
	var v []byte
	if err := s.pool.QueryRow(ctx, `SELECT value FROM server_secrets WHERE name = $1`, name).Scan(&v); err != nil {
		return nil, fmt.Errorf("server secret %s: %w", name, err)
	}
	return v, nil
}

// setKeys stores the key material of a new account.
func setKeys(ctx context.Context, tx pgx.Tx, userID int64, passwordHash string, k Keys) error {
	tag, err := tx.Exec(ctx, `
		UPDATE users SET password_hash = $2, kdf_salt = $3, public_key = $4, wrapped_private_key = $5
		WHERE id = $1 AND kdf_salt IS NULL`,
		userID, passwordHash, k.Salt, k.PublicKey, k.WrappedPrivateKey)
	if err != nil {
		return fmt.Errorf("store keys: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrKeysExist
	}
	for _, c := range k.Recovery {
		if _, err := tx.Exec(ctx, `
			INSERT INTO recovery_codes (user_id, verifier_hash, wrapped_private_key) VALUES ($1, $2, $3)`,
			userID, c.VerifierHash, c.WrappedPrivateKey); err != nil {
			return fmt.Errorf("store backup key: %w", err)
		}
	}
	return nil
}

// UserKeys returns an account's public key and wrapped private key; both
// nil without keys.
func (s *Store) UserKeys(ctx context.Context, userID int64) (publicKey, wrapped []byte, err error) {
	err = s.pool.QueryRow(ctx, `SELECT public_key, wrapped_private_key FROM users WHERE id = $1`, userID).
		Scan(&publicKey, &wrapped)
	if err != nil {
		return nil, nil, fmt.Errorf("look up keys: %w", err)
	}
	return publicKey, wrapped, nil
}

// RecoveryCodes returns all backup keys of an account, used ones included,
// oldest first.
func (s *Store) RecoveryCodes(ctx context.Context, username string) (int64, []RecoveryCode, error) {
	var userID int64
	err := s.pool.QueryRow(ctx, `SELECT id FROM users WHERE lower(username) = lower($1) AND kdf_salt IS NOT NULL`,
		username).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil, ErrNotFound
	}
	if err != nil {
		return 0, nil, fmt.Errorf("look up user: %w", err)
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, verifier_hash, wrapped_private_key, used_at IS NOT NULL FROM recovery_codes
		WHERE user_id = $1 ORDER BY id`, userID)
	if err != nil {
		return 0, nil, fmt.Errorf("list backup keys: %w", err)
	}
	codes, err := pgx.CollectRows(rows, pgx.RowToStructByPos[RecoveryCode])
	if err != nil {
		return 0, nil, fmt.Errorf("list backup keys: %w", err)
	}
	return userID, codes, nil
}

// Recover consumes a backup key, sets the new login hash, salt and wrapped
// private key, and ends all sessions of the account.
func (s *Store) Recover(ctx context.Context, userID, codeID int64, passwordHash string, salt, wrapped []byte) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE recovery_codes SET used_at = now() WHERE id = $1 AND user_id = $2 AND used_at IS NULL`,
			codeID, userID)
		if err != nil {
			return fmt.Errorf("use backup key: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if _, err := tx.Exec(ctx, `
			UPDATE users SET password_hash = $2, kdf_salt = $3, wrapped_private_key = $4 WHERE id = $1`,
			userID, passwordHash, salt, wrapped); err != nil {
			return fmt.Errorf("set new password: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, userID); err != nil {
			return fmt.Errorf("end sessions: %w", err)
		}
		return nil
	})
}
