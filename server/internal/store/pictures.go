// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// SetAvatar stores a user's normalized profile picture and returns its new
// version.
func (s *Store) SetAvatar(ctx context.Context, userID int64, image []byte) (int64, error) {
	var version int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO avatars (user_id, image) VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET image = excluded.image, updated_at = clock_timestamp()
		RETURNING (extract(epoch FROM updated_at) * 1000)::bigint`, userID, image).Scan(&version)
	if err != nil {
		return 0, fmt.Errorf("store avatar: %w", err)
	}
	return version, nil
}

// DeleteAvatar removes a user's profile picture; having none is not an error.
func (s *Store) DeleteAvatar(ctx context.Context, userID int64) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM avatars WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("delete avatar: %w", err)
	}
	return nil
}

// Avatar returns a user's profile picture (PNG) and its version.
func (s *Store) Avatar(ctx context.Context, userID int64) ([]byte, int64, error) {
	var image []byte
	var version int64
	err := s.pool.QueryRow(ctx, `
		SELECT image, (extract(epoch FROM updated_at) * 1000)::bigint FROM avatars WHERE user_id = $1`,
		userID).Scan(&image, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, ErrNotFound
	}
	if err != nil {
		return nil, 0, fmt.Errorf("look up avatar: %w", err)
	}
	return image, version, nil
}

// SetServerIcon stores the server's normalized picture and returns its new
// version.
func (s *Store) SetServerIcon(ctx context.Context, image []byte) (int64, error) {
	var version int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO server_icon (image) VALUES ($1)
		ON CONFLICT (singleton) DO UPDATE SET image = excluded.image, updated_at = clock_timestamp()
		RETURNING (extract(epoch FROM updated_at) * 1000)::bigint`, image).Scan(&version)
	if err != nil {
		return 0, fmt.Errorf("store server icon: %w", err)
	}
	return version, nil
}

// DeleteServerIcon removes the server's picture; having none is not an error.
func (s *Store) DeleteServerIcon(ctx context.Context) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM server_icon`); err != nil {
		return fmt.Errorf("delete server icon: %w", err)
	}
	return nil
}

// ServerIcon returns the server's picture (PNG) and its version.
func (s *Store) ServerIcon(ctx context.Context) ([]byte, int64, error) {
	var image []byte
	var version int64
	err := s.pool.QueryRow(ctx, `
		SELECT image, (extract(epoch FROM updated_at) * 1000)::bigint FROM server_icon`).Scan(&image, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, ErrNotFound
	}
	if err != nil {
		return nil, 0, fmt.Errorf("look up server icon: %w", err)
	}
	return image, version, nil
}
