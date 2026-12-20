// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/lasse-tech/palaver/server/internal/perm"
)

// ChannelOverrides lists the overrides of a channel.
func (s *Store) ChannelOverrides(ctx context.Context, channelID int64) ([]Override, error) {
	return channelOverrides(ctx, s.pool, channelID)
}

func channelOverrides(ctx context.Context, q querier, channelID int64) ([]Override, error) {
	rows, err := q.Query(ctx, `
		SELECT role_id, allow, deny FROM channel_overrides WHERE channel_id = $1 ORDER BY role_id`, channelID)
	if err != nil {
		return nil, fmt.Errorf("list overrides: %w", err)
	}
	defer rows.Close()
	out := []Override{}
	for rows.Next() {
		var o Override
		if err := rows.Scan(&o.RoleID, &o.Allow, &o.Deny); err != nil {
			return nil, fmt.Errorf("scan override: %w", err)
		}
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list overrides: %w", err)
	}
	return out, nil
}

// SetChannelOverrides replaces all overrides of a channel: channel flags
// only, allow over deny, empty roles dropped. check sees the current
// overrides under the channel lock and may refuse the change with an error.
// Returns the overrides replaced; ErrNotFound for an unknown or direct
// channel or an unknown role.
func (s *Store) SetChannelOverrides(ctx context.Context, channelID int64, overrides []Override,
	check func(old []Override) error) ([]Override, error) {
	var old []Override
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `SELECT 1 FROM channels WHERE id = $1 AND NOT direct FOR UPDATE`, channelID)
		if err != nil {
			return fmt.Errorf("lock channel: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if old, err = channelOverrides(ctx, tx, channelID); err != nil {
			return err
		}
		if err := check(old); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM channel_overrides WHERE channel_id = $1`, channelID); err != nil {
			return fmt.Errorf("clear overrides: %w", err)
		}
		for _, o := range overrides {
			allow := o.Allow & perm.ChannelFlags
			deny := o.Deny & perm.ChannelFlags &^ allow
			if allow == 0 && deny == 0 {
				continue
			}
			_, err := tx.Exec(ctx, `
				INSERT INTO channel_overrides (channel_id, role_id, allow, deny) VALUES ($1, $2, $3, $4)`,
				channelID, o.RoleID, allow, deny)
			if isPgError(err, foreignKeyViolation) || isPgError(err, uniqueViolation) {
				return ErrNotFound
			}
			if err != nil {
				return fmt.Errorf("store override: %w", err)
			}
		}
		return nil
	})
	return old, err
}

// ChannelPermissions returns a user's permissions per channel from base
// (perm.Set.InChannel); channels without overrides for the user's roles are
// omitted.
func (s *Store) ChannelPermissions(ctx context.Context, userID int64, base perm.Set) (map[int64]perm.Set, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT o.channel_id, bit_or(o.allow), bit_or(o.deny)
		FROM channel_overrides o
		JOIN user_roles ur ON ur.role_id = o.role_id
		JOIN channels c ON c.id = o.channel_id AND NOT c.direct
		WHERE ur.user_id = $1 GROUP BY o.channel_id`, userID)
	if err != nil {
		return nil, fmt.Errorf("list user overrides: %w", err)
	}
	defer rows.Close()
	out := map[int64]perm.Set{}
	for rows.Next() {
		var id int64
		var allow, deny perm.Set
		if err := rows.Scan(&id, &allow, &deny); err != nil {
			return nil, fmt.Errorf("scan user override: %w", err)
		}
		out[id] = base.InChannel(allow, deny)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list user overrides: %w", err)
	}
	// Direct messages: directPerms, roles ignored; missing: invisible.
	if err := s.directPermissions(ctx, userID, base, out); err != nil {
		return nil, err
	}
	return out, nil
}

// MemberView returns a user's permissions as a plain member: own roles plus
// the default role without the admin bit, globally and per channel (as
// ChannelPermissions). Display only; not used for checks.
func (s *Store) MemberView(ctx context.Context, userID int64) (perm.Set, map[int64]perm.Set, error) {
	const memberRoles = `SELECT role_id FROM user_roles WHERE user_id = $1
		UNION SELECT id FROM roles WHERE is_default`
	var base perm.Set
	if err := s.pool.QueryRow(ctx, `
		SELECT coalesce(bit_or(permissions), 0) FROM roles WHERE id IN (`+memberRoles+`)`, userID).
		Scan(&base); err != nil {
		return 0, nil, fmt.Errorf("member permissions: %w", err)
	}
	base &^= perm.Admin
	rows, err := s.pool.Query(ctx, `
		SELECT o.channel_id, bit_or(o.allow), bit_or(o.deny) FROM channel_overrides o
		JOIN channels c ON c.id = o.channel_id AND NOT c.direct
		WHERE o.role_id IN (`+memberRoles+`) GROUP BY o.channel_id`, userID)
	if err != nil {
		return 0, nil, fmt.Errorf("list member overrides: %w", err)
	}
	defer rows.Close()
	out := map[int64]perm.Set{}
	for rows.Next() {
		var id int64
		var allow, deny perm.Set
		if err := rows.Scan(&id, &allow, &deny); err != nil {
			return 0, nil, fmt.Errorf("scan member override: %w", err)
		}
		out[id] = base.InChannel(allow, deny)
	}
	if err := rows.Err(); err != nil {
		return 0, nil, fmt.Errorf("list member overrides: %w", err)
	}
	if err := s.directPermissions(ctx, userID, base, out); err != nil {
		return 0, nil, err
	}
	return base, out, nil
}

// PrivateChannels returns the channels the default role cannot see
// (view_channel after overrides); direct-message channels excluded.
func (s *Store) PrivateChannels(ctx context.Context) (map[int64]bool, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT c.id, r.permissions, coalesce(o.allow, 0), coalesce(o.deny, 0)
		FROM channels c CROSS JOIN roles r
		LEFT JOIN channel_overrides o ON o.channel_id = c.id AND o.role_id = r.id
		WHERE r.is_default AND NOT c.direct`)
	if err != nil {
		return nil, fmt.Errorf("list private channels: %w", err)
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		var base, allow, deny perm.Set
		if err := rows.Scan(&id, &base, &allow, &deny); err != nil {
			return nil, fmt.Errorf("scan private channel: %w", err)
		}
		if !base.InChannel(allow, deny).Has(perm.ViewChannel) {
			out[id] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list private channels: %w", err)
	}
	return out, nil
}

// ChannelViewers returns the admitted, unbanned accounts that may see a
// channel: view_channel after overrides, admins always, pending never.
// Single source of channel membership, also for channel keys (docs/e2ee.md).
func (s *Store) ChannelViewers(ctx context.Context, channelID int64) (map[int64]bool, error) {
	// Direct message: its two members only.
	if viewers, direct, err := s.directViewers(ctx, channelID); err != nil || direct {
		return viewers, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT u.id, coalesce(bit_or(r.permissions), 0),
		       coalesce(bit_or(o.allow), 0), coalesce(bit_or(o.deny), 0)
		FROM users u
		LEFT JOIN user_roles ur ON ur.user_id = u.id
		LEFT JOIN roles r ON r.id = ur.role_id
		LEFT JOIN channel_overrides o ON o.role_id = ur.role_id AND o.channel_id = $1
		WHERE u.approved_at IS NOT NULL AND u.banned_at IS NULL
		GROUP BY u.id`, channelID)
	if err != nil {
		return nil, fmt.Errorf("list channel viewers: %w", err)
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		var base, allow, deny perm.Set
		if err := rows.Scan(&id, &base, &allow, &deny); err != nil {
			return nil, fmt.Errorf("scan channel viewer: %w", err)
		}
		if base.InChannel(allow, deny).Has(perm.ViewChannel) {
			out[id] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list channel viewers: %w", err)
	}
	return out, nil
}
