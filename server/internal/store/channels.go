// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// channelColumns selects a Channel, in the order of its fields.
const channelColumns = `id, kind, name, position, landing, direct, user_limit`

// Channel is a text or voice channel.
type Channel struct {
	ID       int64  `json:"id"`
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Position int    `json:"position"`
	// Landing marks the channel new accounts arrive in.
	Landing bool `json:"landing"`
	// Direct marks a direct-message channel of two members (OpenDirect).
	Direct bool `json:"direct"`
	// UserLimit: most participants a voice channel admits by joining; 0: none.
	UserLimit int `json:"user_limit"`
}

// Channel kinds.
const (
	KindText  = "text"
	KindVoice = "voice"
)

// Channels returns all channels ordered by position, then ID.
func (s *Store) Channels(ctx context.Context) ([]Channel, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+channelColumns+` FROM channels ORDER BY position, id`)
	if err != nil {
		return nil, fmt.Errorf("list channels: %w", err)
	}
	channels, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Channel])
	if err != nil {
		return nil, fmt.Errorf("list channels: %w", err)
	}
	return channels, nil
}

// Channel returns one channel.
func (s *Store) Channel(ctx context.Context, id int64) (Channel, error) {
	var c Channel
	err := s.pool.QueryRow(ctx, `SELECT `+channelColumns+` FROM channels WHERE id = $1`, id).
		Scan(&c.ID, &c.Kind, &c.Name, &c.Position, &c.Landing, &c.Direct, &c.UserLimit)
	if errors.Is(err, pgx.ErrNoRows) {
		return Channel{}, ErrNotFound
	}
	if err != nil {
		return Channel{}, fmt.Errorf("look up channel: %w", err)
	}
	return c, nil
}

// CreateChannel inserts a channel and returns it.
func (s *Store) CreateChannel(ctx context.Context, kind, name string, position int) (Channel, error) {
	var c Channel
	err := s.pool.QueryRow(ctx, `
		INSERT INTO channels (kind, name, position) VALUES ($1, $2, $3)
		RETURNING `+channelColumns, kind, name, position).
		Scan(&c.ID, &c.Kind, &c.Name, &c.Position, &c.Landing, &c.Direct, &c.UserLimit)
	if err != nil {
		return Channel{}, fmt.Errorf("insert channel: %w", err)
	}
	return c, nil
}

// UpdateChannel changes name, position and/or user limit; nil fields stay unchanged.
func (s *Store) UpdateChannel(ctx context.Context, id int64, name *string, position, userLimit *int) (Channel, error) {
	var c Channel
	err := s.pool.QueryRow(ctx, `
		UPDATE channels SET name = coalesce($2, name), position = coalesce($3, position),
		                    user_limit = coalesce($4, user_limit)
		WHERE id = $1 AND NOT direct
		RETURNING `+channelColumns, id, name, position, userLimit).
		Scan(&c.ID, &c.Kind, &c.Name, &c.Position, &c.Landing, &c.Direct, &c.UserLimit)
	if errors.Is(err, pgx.ErrNoRows) {
		return Channel{}, ErrNotFound
	}
	if err != nil {
		return Channel{}, fmt.Errorf("update channel: %w", err)
	}
	return c, nil
}

// ReorderChannels puts the channels ids (of kind, not direct) into the given
// order within the slots they held; other channels keep their places.
// Positions are renumbered 0, 1, 2, …. Unknown IDs: ErrNotFound.
func (s *Store) ReorderChannels(ctx context.Context, kind string, ids []int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT `+channelColumns+` FROM channels ORDER BY position, id FOR UPDATE`)
		if err != nil {
			return fmt.Errorf("lock channels: %w", err)
		}
		all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Channel])
		if err != nil {
			return fmt.Errorf("lock channels: %w", err)
		}
		order, ok := reorder(all, kind, ids)
		if !ok {
			return ErrNotFound
		}
		for i, c := range order {
			if c.Position == i {
				continue
			}
			if _, err := tx.Exec(ctx, `UPDATE channels SET position = $2 WHERE id = $1`, c.ID, i); err != nil {
				return fmt.Errorf("move channel: %w", err)
			}
		}
		return nil
	})
}

// reorder returns all (ordered by position) with the channels ids in the
// slots they held, in the order of ids. False if an ID is unknown, given
// twice, a direct message or not of kind.
func reorder(all []Channel, kind string, ids []int64) ([]Channel, bool) {
	byID := make(map[int64]Channel, len(all))
	for _, c := range all {
		byID[c.ID] = c
	}
	moved := make(map[int64]bool, len(ids))
	for _, id := range ids {
		c, ok := byID[id]
		if !ok || moved[id] || c.Direct || c.Kind != kind {
			return nil, false
		}
		moved[id] = true
	}
	out := make([]Channel, 0, len(all))
	next := 0
	for _, c := range all {
		if moved[c.ID] {
			c = byID[ids[next]]
			next++
		}
		out = append(out, c)
	}
	return out, true
}

// DeleteChannel removes a channel.
func (s *Store) DeleteChannel(ctx context.Context, id int64) error {
	var landing bool
	err := s.pool.QueryRow(ctx, `SELECT landing FROM channels WHERE id = $1`, id).Scan(&landing)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("look up channel: %w", err)
	}
	if landing {
		return ErrLanding
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM channels WHERE id = $1 AND NOT landing AND NOT direct`, id)
	if err != nil {
		return fmt.Errorf("delete channel: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// LandingChannel returns the channel new accounts arrive in.
func (s *Store) LandingChannel(ctx context.Context) (Channel, error) {
	var c Channel
	err := s.pool.QueryRow(ctx, `SELECT `+channelColumns+` FROM channels WHERE landing`).
		Scan(&c.ID, &c.Kind, &c.Name, &c.Position, &c.Landing, &c.Direct, &c.UserLimit)
	if errors.Is(err, pgx.ErrNoRows) {
		return Channel{}, ErrNotFound
	}
	if err != nil {
		return Channel{}, fmt.Errorf("look up landing channel: %w", err)
	}
	return c, nil
}
