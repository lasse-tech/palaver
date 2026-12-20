// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// SoundInfo is an uploaded sound without data. Version: upload time in
// epoch milliseconds.
type SoundInfo struct {
	Event   string `json:"event"`
	Version int64  `json:"version"`
	Size    int    `json:"size"`
}

// Sounds lists the uploaded sounds.
func (s *Store) Sounds(ctx context.Context) ([]SoundInfo, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT event, (extract(epoch FROM updated_at) * 1000)::bigint, length(data) FROM sounds ORDER BY event`)
	if err != nil {
		return nil, fmt.Errorf("list sounds: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[SoundInfo])
	if err != nil {
		return nil, fmt.Errorf("list sounds: %w", err)
	}
	return out, nil
}

// Sound returns an event's sound and its version; ErrNotFound if none.
func (s *Store) Sound(ctx context.Context, event string) ([]byte, int64, error) {
	var data []byte
	var version int64
	err := s.pool.QueryRow(ctx, `
		SELECT data, (extract(epoch FROM updated_at) * 1000)::bigint FROM sounds WHERE event = $1`, event).
		Scan(&data, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, ErrNotFound
	}
	if err != nil {
		return nil, 0, fmt.Errorf("look up sound: %w", err)
	}
	return data, version, nil
}

// SetSound stores or replaces an event's sound and returns the new
// version.
func (s *Store) SetSound(ctx context.Context, event string, data []byte) (int64, error) {
	var version int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO sounds (event, data) VALUES ($1, $2)
		ON CONFLICT (event) DO UPDATE SET data = excluded.data, updated_at = clock_timestamp()
		RETURNING (extract(epoch FROM updated_at) * 1000)::bigint`, event, data).Scan(&version)
	if err != nil {
		return 0, fmt.Errorf("store sound: %w", err)
	}
	return version, nil
}

// DeleteSound removes an event's sound; ErrNotFound if there is none.
func (s *Store) DeleteSound(ctx context.Context, event string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM sounds WHERE event = $1`, event)
	if err != nil {
		return fmt.Errorf("delete sound: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
