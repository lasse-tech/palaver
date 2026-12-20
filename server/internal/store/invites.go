// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/lasse-tech/palaver/server/internal/perm"
)

// inviteAuthority is the SQL condition that the invite with alias "i" still
// carries its creator's authority: made on the command line (created_by
// NULL) or by an admitted, unbanned account with the admin flag.
var inviteAuthority = strings.ReplaceAll(`(i.created_by IS NULL OR EXISTS (
	SELECT 1 FROM users c
	JOIN user_roles ur ON ur.user_id = c.id
	JOIN roles r ON r.id = ur.role_id
	WHERE c.id = i.created_by AND c.approved_at IS NOT NULL AND c.banned_at IS NULL
	  AND r.permissions & ADMIN != 0))`, "ADMIN", strconv.FormatInt(int64(perm.Admin), 10))

// usableInvite is the SQL condition that the invite with code hash $1 can
// still be redeemed.
var usableInvite = `EXISTS (SELECT 1 FROM invites i
	WHERE i.code_hash = $1 AND i.uses < i.max_uses AND i.expires_at > now() AND ` + inviteAuthority + `)`

// UsableInvite reports whether an invite code (by hash) can still be redeemed.
func (s *Store) UsableInvite(ctx context.Context, codeHash []byte) (bool, error) {
	var ok bool
	if err := s.pool.QueryRow(ctx, `SELECT `+usableInvite, codeHash).Scan(&ok); err != nil {
		return false, fmt.Errorf("check invite: %w", err)
	}
	return ok, nil
}

// dropOrphanInvites deletes the invites and guest invites whose creator lost
// the admin flag (ban, roles, role change); deletion cascades (0036).
func dropOrphanInvites(ctx context.Context, tx pgx.Tx) error {
	for _, table := range []string{"invites", "guest_invites"} {
		if _, err := tx.Exec(ctx, `DELETE FROM `+table+` i WHERE NOT `+inviteAuthority); err != nil {
			return fmt.Errorf("drop %s: %w", table, err)
		}
	}
	return nil
}

// InviteInfo is an open invite, without its code.
type InviteInfo struct {
	ID          int64
	RoleID      int64
	RoleName    string
	Bot         bool
	CreatorID   *int64
	CreatorName string
	Uses        int
	MaxUses     int
	ExpiresAt   time.Time
	CreatedAt   time.Time
}

// Invites lists the usable invites, newest first.
func (s *Store) Invites(ctx context.Context) ([]InviteInfo, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT i.id, i.role_id, r.name, i.bot, i.created_by, coalesce(c.display_name, ''),
		       i.uses, i.max_uses, i.expires_at, i.created_at
		FROM invites i
		JOIN roles r ON r.id = i.role_id
		LEFT JOIN users c ON c.id = i.created_by
		WHERE i.uses < i.max_uses AND i.expires_at > now() AND `+inviteAuthority+`
		ORDER BY i.created_at DESC, i.id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list invites: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (InviteInfo, error) {
		var v InviteInfo
		err := row.Scan(&v.ID, &v.RoleID, &v.RoleName, &v.Bot, &v.CreatorID, &v.CreatorName,
			&v.Uses, &v.MaxUses, &v.ExpiresAt, &v.CreatedAt)
		return v, err
	})
	if err != nil {
		return nil, fmt.Errorf("list invites: %w", err)
	}
	return out, nil
}

// DeleteInvite revokes an invite; ErrNotFound if there is none.
func (s *Store) DeleteInvite(ctx context.Context, id int64) (InviteInfo, error) {
	var v InviteInfo
	err := s.pool.QueryRow(ctx, `
		DELETE FROM invites i USING roles r WHERE i.id = $1 AND r.id = i.role_id
		RETURNING i.id, i.role_id, r.name, i.bot`, id).Scan(&v.ID, &v.RoleID, &v.RoleName, &v.Bot)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, ErrNotFound
	}
	if err != nil {
		return v, fmt.Errorf("delete invite: %w", err)
	}
	return v, nil
}

// GuestInviteInfo is an open guest invite, without its code.
type GuestInviteInfo struct {
	ID          int64
	ChannelID   int64
	ChannelName string
	Speak       bool
	ScreenShare bool
	Camera      bool
	CreatorID   *int64
	CreatorName string
	Uses        int
	MaxUses     int
	ExpiresAt   time.Time
	CreatedAt   time.Time
}

// GuestInvites lists the usable guest invites, newest first.
func (s *Store) GuestInvites(ctx context.Context) ([]GuestInviteInfo, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT i.id, i.channel_id, ch.name, i.speak, i.screen_share, i.camera, i.created_by, coalesce(c.display_name, ''),
		       i.uses, i.max_uses, i.expires_at, i.created_at
		FROM guest_invites i
		JOIN channels ch ON ch.id = i.channel_id
		LEFT JOIN users c ON c.id = i.created_by
		WHERE i.uses < i.max_uses AND i.expires_at > now() AND `+inviteAuthority+`
		ORDER BY i.created_at DESC, i.id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list guest invites: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (GuestInviteInfo, error) {
		var v GuestInviteInfo
		err := row.Scan(&v.ID, &v.ChannelID, &v.ChannelName, &v.Speak, &v.ScreenShare, &v.Camera, &v.CreatorID, &v.CreatorName,
			&v.Uses, &v.MaxUses, &v.ExpiresAt, &v.CreatedAt)
		return v, err
	})
	if err != nil {
		return nil, fmt.Errorf("list guest invites: %w", err)
	}
	return out, nil
}

// DeleteGuestInvite revokes a guest invite and ends the guest sessions it
// admitted (cascade); returns their IDs. ErrNotFound if there is none.
func (s *Store) DeleteGuestInvite(ctx context.Context, id int64) (GuestInviteInfo, []int64, error) {
	var v GuestInviteInfo
	var guests []int64
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id FROM guest_sessions WHERE invite_id = $1`, id)
		if err != nil {
			return fmt.Errorf("list guest sessions: %w", err)
		}
		if guests, err = pgx.CollectRows(rows, pgx.RowTo[int64]); err != nil {
			return fmt.Errorf("list guest sessions: %w", err)
		}
		err = tx.QueryRow(ctx, `
			DELETE FROM guest_invites i USING channels ch WHERE i.id = $1 AND ch.id = i.channel_id
			RETURNING i.id, i.channel_id, ch.name`, id).Scan(&v.ID, &v.ChannelID, &v.ChannelName)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("delete guest invite: %w", err)
		}
		return nil
	})
	return v, guests, err
}
