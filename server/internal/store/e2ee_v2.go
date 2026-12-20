// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ErrSigningKeyExists means the account already has another signing key.
var ErrSigningKeyExists = errors.New("signing key already set")

// KeyRotationNeeded reports whether a holder of a channel's current key was
// deleted or is no longer keyEligible.
func (s *Store) KeyRotationNeeded(ctx context.Context, channelID int64) (bool, error) {
	eligible, err := s.keyEligible(ctx, channelID)
	if err != nil {
		return false, err
	}
	var needed bool
	err = s.pool.QueryRow(ctx, `
		SELECT c.key_rotation_needed OR EXISTS (
			SELECT 1 FROM channel_keys k
			WHERE k.channel_id = $1
			  AND k.version = (SELECT max(version) FROM channel_keys WHERE channel_id = $1)
			  AND NOT (k.user_id = ANY($2)))
		FROM channels c WHERE c.id = $1`, channelID, eligible).Scan(&needed)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("check key rotation: %w", err)
	}
	return needed, nil
}

// SetSigningKey stores an account's Ed25519 public key once; set reports a
// new store. Same key again: no-op; another key: ErrSigningKeyExists.
func (s *Store) SetSigningKey(ctx context.Context, userID int64, key []byte) (set bool, err error) {
	// true: stored now; false: same key already set.
	err = s.pool.QueryRow(ctx, `
		WITH updated AS (
			UPDATE users SET signing_key = $2
			WHERE id = $1 AND public_key IS NOT NULL AND signing_key IS NULL
			RETURNING id
		)
		SELECT true FROM updated
		UNION ALL
		SELECT false FROM users WHERE id = $1 AND public_key IS NOT NULL AND signing_key = $2`, userID, key).Scan(&set)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrSigningKeyExists
	}
	if err != nil {
		return false, fmt.Errorf("set signing key: %w", err)
	}
	return set, nil
}

// SigningKey is a member's published Ed25519 public key.
type SigningKey struct {
	UserID     int64  `json:"user_id"`
	SigningKey []byte `json:"signing_key"`
}

// SigningKeys returns the signing keys of all admitted members that have one.
func (s *Store) SigningKeys(ctx context.Context) ([]SigningKey, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, signing_key FROM users
		WHERE approved_at IS NOT NULL AND signing_key IS NOT NULL ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list signing keys: %w", err)
	}
	keys, err := pgx.CollectRows(rows, pgx.RowToStructByPos[SigningKey])
	if err != nil {
		return nil, fmt.Errorf("list signing keys: %w", err)
	}
	return keys, nil
}

// IdentityKeys returns an account's X25519 public key and Ed25519 signing
// key; ErrNotFound unless both are set.
func (s *Store) IdentityKeys(ctx context.Context, userID int64) (publicKey, signingKey []byte, err error) {
	err = s.pool.QueryRow(ctx, `
		SELECT public_key, signing_key FROM users
		WHERE id = $1 AND public_key IS NOT NULL AND signing_key IS NOT NULL`, userID).Scan(&publicKey, &signingKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, fmt.Errorf("look up identity keys: %w", err)
	}
	return publicKey, signingKey, nil
}

// SetIdentityBinding stores an account's signature over its public key once;
// set reports a new store. The same again: no-op; another: ErrSigningKeyExists.
func (s *Store) SetIdentityBinding(ctx context.Context, userID int64, binding []byte) (set bool, err error) {
	err = s.pool.QueryRow(ctx, `
		WITH updated AS (
			UPDATE users SET identity_binding = $2
			WHERE id = $1 AND identity_binding IS NULL
			RETURNING id
		)
		SELECT true FROM updated
		UNION ALL
		SELECT false FROM users WHERE id = $1 AND identity_binding = $2`, userID, binding).Scan(&set)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrSigningKeyExists
	}
	if err != nil {
		return false, fmt.Errorf("set identity binding: %w", err)
	}
	return set, nil
}

// PasswordHash returns an account's login hash.
func (s *Store) PasswordHash(ctx context.Context, userID int64) (string, error) {
	var hash string
	if err := s.pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1`, userID).Scan(&hash); err != nil {
		return "", fmt.Errorf("look up password: %w", err)
	}
	return hash, nil
}

// ChangePassword sets a new login hash, salt and wrapped private key, and
// ends all sessions of the account but the one given.
func (s *Store) ChangePassword(ctx context.Context, userID int64, keepSession []byte, passwordHash string,
	salt, wrapped []byte,
) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE users SET password_hash = $2, kdf_salt = $3, wrapped_private_key = $4
			WHERE id = $1 AND kdf_salt IS NOT NULL`, userID, passwordHash, salt, wrapped)
		if err != nil {
			return fmt.Errorf("change password: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1 AND token_hash != $2`,
			userID, keepSession); err != nil {
			return fmt.Errorf("end other sessions: %w", err)
		}
		return nil
	})
}

// ReplaceRecoveryCodes replaces all backup keys of an account.
func (s *Store) ReplaceRecoveryCodes(ctx context.Context, userID int64, codes []RecoveryCode) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM recovery_codes WHERE user_id = $1`, userID); err != nil {
			return fmt.Errorf("drop backup keys: %w", err)
		}
		for _, c := range codes {
			if _, err := tx.Exec(ctx, `
				INSERT INTO recovery_codes (user_id, verifier_hash, wrapped_private_key) VALUES ($1, $2, $3)`,
				userID, c.VerifierHash, c.WrappedPrivateKey); err != nil {
				return fmt.Errorf("store backup key: %w", err)
			}
		}
		return nil
	})
}
