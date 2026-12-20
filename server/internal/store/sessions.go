// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/lasse-tech/palaver/server/internal/perm"
)

// CreateSession stores a new session.
func (s *Store) CreateSession(ctx context.Context, userID int64, tokenHash []byte, expiresAt time.Time) error {
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		tokenHash, userID, expiresAt); err != nil {
		return fmt.Errorf("insert session: %w", err)
	}
	return nil
}

// CreateLinkedSession stores a session minted through a device link, approved
// by the session with parentHash; ErrNotFound once that session has ended
// (logout, password change, recovery, ban, deletion).
func (s *Store) CreateLinkedSession(ctx context.Context, userID int64, tokenHash, parentHash []byte, expiresAt time.Time) error {
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO sessions (token_hash, user_id, expires_at, parent_hash)
		SELECT $1, $2, $3, $4
		WHERE EXISTS (
			SELECT 1 FROM sessions p JOIN users u ON u.id = p.user_id
			WHERE p.token_hash = $4 AND p.user_id = $2 AND p.expires_at > now() AND u.banned_at IS NULL)`,
		tokenHash, userID, expiresAt, parentHash)
	if err != nil {
		return fmt.Errorf("insert linked session: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SessionParent returns the hash of the session that approved the device link
// this session came from; nil for sessions that did not come from a link.
func (s *Store) SessionParent(ctx context.Context, tokenHash []byte) ([]byte, error) {
	var parent []byte
	err := s.pool.QueryRow(ctx, `SELECT parent_hash FROM sessions WHERE token_hash = $1`, tokenHash).Scan(&parent)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("look up session parent: %w", err)
	}
	return parent, nil
}

// SessionUser resolves a valid session to its user, effective permissions and expiry.
func (s *Store) SessionUser(ctx context.Context, tokenHash []byte) (User, perm.Set, time.Time, error) {
	var u User
	var p int64
	var expires time.Time
	err := s.pool.QueryRow(ctx, `
		SELECT `+userColumns+`,
		       coalesce(bit_or(r.permissions), 0), s.expires_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		LEFT JOIN user_roles ur ON ur.user_id = u.id
		LEFT JOIN roles r ON r.id = ur.role_id
		WHERE s.token_hash = $1 AND s.expires_at > now() AND u.banned_at IS NULL
		GROUP BY u.id, s.expires_at`, tokenHash).
		Scan(append(u.fields(), &p, &expires)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, 0, time.Time{}, ErrNotFound
	}
	if err != nil {
		return User{}, 0, time.Time{}, fmt.Errorf("look up session: %w", err)
	}
	return u, perm.Set(p), expires, nil
}

// RenewSession moves a valid session's expiry forward to expiresAt; never backwards, never revives an expired one.
func (s *Store) RenewSession(ctx context.Context, tokenHash []byte, expiresAt time.Time) error {
	if _, err := s.pool.Exec(ctx, `
		UPDATE sessions SET expires_at = $2
		WHERE token_hash = $1 AND expires_at > now() AND expires_at < $2`,
		tokenHash, expiresAt); err != nil {
		return fmt.Errorf("renew session: %w", err)
	}
	return nil
}

// DeleteSession removes a session; deleting an unknown session is not an error.
func (s *Store) DeleteSession(ctx context.Context, tokenHash []byte) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// DeleteExpiredSessions removes all expired sessions and returns their count.
func (s *Store) DeleteExpiredSessions(ctx context.Context) (int64, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at <= now()`)
	if err != nil {
		return 0, fmt.Errorf("delete expired sessions: %w", err)
	}
	return tag.RowsAffected(), nil
}
