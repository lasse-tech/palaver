// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// GuestInvite admits guests to one voice channel (#170).
type GuestInvite struct {
	ChannelID   int64
	Speak       bool
	ScreenShare bool
	Camera      bool
	MaxUses     int
	ExpiresAt   time.Time
}

// Guest is a guest session: voice only, in one channel, without an account.
type Guest struct {
	ID          int64
	ChannelID   int64
	DisplayName string
	Speak       bool
	ScreenShare bool
	Camera      bool
	ExpiresAt   time.Time
}

const guestColumns = `id, channel_id, display_name, speak, screen_share, camera, expires_at`

func (g *Guest) fields() []any {
	return []any{&g.ID, &g.ChannelID, &g.DisplayName, &g.Speak, &g.ScreenShare, &g.Camera, &g.ExpiresAt}
}

// CreateGuestInvite stores a guest invite by its code hash.
func (s *Store) CreateGuestInvite(ctx context.Context, codeHash []byte, inv GuestInvite, createdBy *int64) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO guest_invites (code_hash, channel_id, speak, screen_share, camera, created_by, max_uses, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		codeHash, inv.ChannelID, inv.Speak, inv.ScreenShare, inv.Camera, createdBy, inv.MaxUses, inv.ExpiresAt)
	if err != nil {
		return fmt.Errorf("insert guest invite: %w", err)
	}
	return nil
}

// AdmitGuest consumes one use of a guest invite and opens a guest session
// with its rights and expiry, in one transaction. ErrInviteInvalid for an
// unknown, expired or used-up code; ErrDisplayNameTaken if a member or an
// active guest has the name, case ignored, or one that lookalike reports.
func (s *Store) AdmitGuest(ctx context.Context, codeHash, tokenHash []byte, displayName string,
	lookalike func(string) bool,
) (Guest, error) {
	var g Guest
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var inv GuestInvite
		var inviteID int64
		err := tx.QueryRow(ctx, `
			SELECT i.id, i.channel_id, i.speak, i.screen_share, i.camera, i.expires_at FROM guest_invites i
			WHERE i.code_hash = $1 AND i.uses < i.max_uses AND i.expires_at > now() AND `+inviteAuthority+`
			FOR UPDATE OF i`, codeHash).Scan(&inviteID, &inv.ChannelID, &inv.Speak, &inv.ScreenShare, &inv.Camera, &inv.ExpiresAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInviteInvalid
		}
		if err != nil {
			return fmt.Errorf("look up guest invite: %w", err)
		}
		var taken bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM users WHERE lower(display_name) = lower($1))
			    OR EXISTS (SELECT 1 FROM guest_sessions WHERE lower(display_name) = lower($1) AND expires_at > now())`,
			displayName).Scan(&taken); err != nil {
			return fmt.Errorf("check guest name: %w", err)
		}
		if taken {
			return ErrDisplayNameTaken
		}
		names, err := displayNames(ctx, tx, 0)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(names, lookalike) {
			return ErrDisplayNameTaken
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO guest_sessions (token_hash, channel_id, display_name, speak, screen_share, camera, expires_at, invite_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			RETURNING `+guestColumns,
			tokenHash, inv.ChannelID, displayName, inv.Speak, inv.ScreenShare, inv.Camera, inv.ExpiresAt, inviteID).Scan(g.fields()...); err != nil {
			return fmt.Errorf("insert guest session: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE guest_invites SET uses = uses + 1 WHERE id = $1`, inviteID); err != nil {
			return fmt.Errorf("consume guest invite: %w", err)
		}
		return nil
	})
	return g, err
}

// SessionGuest returns the guest of a valid guest session; ErrNotFound otherwise.
func (s *Store) SessionGuest(ctx context.Context, tokenHash []byte) (Guest, error) {
	var g Guest
	err := s.pool.QueryRow(ctx, `
		SELECT `+guestColumns+` FROM guest_sessions WHERE token_hash = $1 AND expires_at > now()`,
		tokenHash).Scan(g.fields()...)
	if errors.Is(err, pgx.ErrNoRows) {
		return g, ErrNotFound
	}
	if err != nil {
		return g, fmt.Errorf("look up guest session: %w", err)
	}
	return g, nil
}

// ActiveGuests returns the valid guest sessions among ids.
func (s *Store) ActiveGuests(ctx context.Context, ids []int64) (map[int64]Guest, error) {
	out := map[int64]Guest{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT `+guestColumns+` FROM guest_sessions WHERE id = ANY($1) AND expires_at > now()`, ids)
	if err != nil {
		return nil, fmt.Errorf("list guests: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var g Guest
		if err := rows.Scan(g.fields()...); err != nil {
			return nil, fmt.Errorf("scan guest: %w", err)
		}
		out[g.ID] = g
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list guests: %w", err)
	}
	return out, nil
}

// DeleteGuest ends a guest session; ErrNotFound if there is none.
func (s *Store) DeleteGuest(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM guest_sessions WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete guest session: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// KickGuest ends a guest session and uses up the invite that admitted it, so
// the link admits nobody else; other guests it admitted stay. ErrNotFound if
// there is no such session.
func (s *Store) KickGuest(ctx context.Context, id int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var invite *int64
		err := tx.QueryRow(ctx, `DELETE FROM guest_sessions WHERE id = $1 RETURNING invite_id`, id).Scan(&invite)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("delete guest session: %w", err)
		}
		if invite == nil {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE guest_invites SET uses = max_uses WHERE id = $1`, *invite); err != nil {
			return fmt.Errorf("use up guest invite: %w", err)
		}
		return nil
	})
}

// DeleteExpiredGuests removes expired guest sessions and guest invites and
// returns how many sessions went.
func (s *Store) DeleteExpiredGuests(ctx context.Context) (int64, error) {
	if _, err := s.pool.Exec(ctx, `DELETE FROM guest_invites WHERE expires_at <= now()`); err != nil {
		return 0, fmt.Errorf("delete expired guest invites: %w", err)
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM guest_sessions WHERE expires_at <= now()`)
	if err != nil {
		return 0, fmt.Errorf("delete expired guest sessions: %w", err)
	}
	return tag.RowsAffected(), nil
}
