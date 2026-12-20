// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// BanUser bans an admitted account and ends its sessions. ErrLastAdmin if
// no admin would be left.
func (s *Store) BanUser(ctx context.Context, userID int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockAdmins(ctx, tx); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			UPDATE users SET banned_at = now() WHERE id = $1 AND approved_at IS NOT NULL AND banned_at IS NULL`,
			userID)
		if err != nil {
			return fmt.Errorf("ban user: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, userID); err != nil {
			return fmt.Errorf("end sessions: %w", err)
		}
		if err := dropOrphanInvites(ctx, tx); err != nil {
			return err
		}
		return ensureAdmin(ctx, tx)
	})
}

// DeleteOwnAccount removes the caller's account in any state with its
// sessions, keys, roles, reactions and read markers. deleteMessages: messages
// become tombstones as in DeleteMessage; otherwise they stay without author.
// Returns the channels whose messages changed. ErrLastAdmin if no admin would
// be left.
func (s *Store) DeleteOwnAccount(ctx context.Context, userID int64, deleteMessages bool) ([]int64, error) {
	var channels []int64
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockAdmins(ctx, tx); err != nil {
			return err
		}
		reacted, err := reactionChannels(ctx, tx, userID)
		if err != nil {
			return err
		}
		if !deleteMessages {
			if err := lockMessageRevs(ctx, tx, reacted...); err != nil {
				return err
			}
		}
		if deleteMessages {
			touched, err := tx.Query(ctx, `SELECT DISTINCT channel_id FROM messages WHERE author_id = $1 AND deleted_at IS NULL`, userID)
			if err != nil {
				return fmt.Errorf("look up channels: %w", err)
			}
			touchedIDs, err := pgx.CollectRows(touched, pgx.RowTo[int64])
			if err != nil {
				return fmt.Errorf("look up channels: %w", err)
			}
			// All revision locks at once, in order.
			if err := lockMessageRevs(ctx, tx, append(touchedIDs, reacted...)...); err != nil {
				return err
			}
			rows, err := tx.Query(ctx, `
				UPDATE messages SET body = ''::bytea, key_version = NULL, preview = NULL, deleted_at = now(),
					rev = nextval('message_rev')
				WHERE author_id = $1 AND deleted_at IS NULL
				RETURNING channel_id`, userID)
			if err != nil {
				return fmt.Errorf("delete messages: %w", err)
			}
			ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
			if err != nil {
				return fmt.Errorf("delete messages: %w", err)
			}
			channels = uniqueIDs(ids)
			if _, err := tx.Exec(ctx, `
				DELETE FROM message_reactions
				WHERE message_id IN (SELECT id FROM messages WHERE author_id = $1)`, userID); err != nil {
				return fmt.Errorf("delete reactions: %w", err)
			}
			if _, err := tx.Exec(ctx, `
				DELETE FROM attachments
				WHERE message_id IN (SELECT id FROM messages WHERE author_id = $1)`, userID); err != nil {
				return fmt.Errorf("delete attachments: %w", err)
			}
		}
		// Unclaimed uploads: always deleted.
		if _, err := tx.Exec(ctx, `DELETE FROM attachments WHERE uploader_id = $1 AND message_id IS NULL`,
			userID); err != nil {
			return fmt.Errorf("delete uploads: %w", err)
		}
		if err := dropReactions(ctx, tx, userID); err != nil {
			return err
		}
		channels = uniqueIDs(append(channels, reacted...))
		tag, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
		if err != nil {
			return fmt.Errorf("delete user: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return ensureAdmin(ctx, tx)
	})
	return channels, err
}

// uniqueIDs drops repeated IDs, keeping the first order.
func uniqueIDs(ids []int64) []int64 {
	seen := make(map[int64]bool, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// ActiveUsers returns the given accounts that are admitted and not banned.
func (s *Store) ActiveUsers(ctx context.Context, ids []int64) (map[int64]bool, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id FROM users WHERE id = ANY($1) AND approved_at IS NOT NULL AND banned_at IS NULL`, ids)
	if err != nil {
		return nil, fmt.Errorf("list active users: %w", err)
	}
	active, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, fmt.Errorf("list active users: %w", err)
	}
	out := make(map[int64]bool, len(active))
	for _, id := range active {
		out[id] = true
	}
	return out, nil
}

// UnbanUser lifts a ban.
func (s *Store) UnbanUser(ctx context.Context, userID int64) error {
	tag, err := s.pool.Exec(ctx, `UPDATE users SET banned_at = NULL WHERE id = $1 AND banned_at IS NOT NULL`, userID)
	if err != nil {
		return fmt.Errorf("unban user: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// BannedUsers lists banned accounts by display name.
func (s *Store) BannedUsers(ctx context.Context) ([]User, error) {
	return s.users(ctx, `u.banned_at IS NOT NULL ORDER BY lower(u.display_name), u.id`)
}

// DeleteUser removes an admitted account with its sessions, keys, roles and
// read markers; messages stay without author. ErrLastAdmin if no admin would
// be left.
func (s *Store) DeleteUser(ctx context.Context, userID int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockAdmins(ctx, tx); err != nil {
			return err
		}
		// Unclaimed uploads would lose their uploader and wait for the sweep.
		if _, err := tx.Exec(ctx, `DELETE FROM attachments WHERE uploader_id = $1 AND message_id IS NULL`,
			userID); err != nil {
			return fmt.Errorf("delete uploads: %w", err)
		}
		reacted, err := reactionChannels(ctx, tx, userID)
		if err != nil {
			return err
		}
		if err := lockMessageRevs(ctx, tx, reacted...); err != nil {
			return err
		}
		if err := dropReactions(ctx, tx, userID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1 AND approved_at IS NOT NULL`, userID)
		if err != nil {
			return fmt.Errorf("delete user: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return ensureAdmin(ctx, tx)
	})
}

// reactionChannels returns the channels holding an account's reactions.
func reactionChannels(ctx context.Context, tx pgx.Tx, userID int64) ([]int64, error) {
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT m.channel_id FROM message_reactions x JOIN messages m ON m.id = x.message_id
		WHERE x.user_id = $1`, userID)
	if err != nil {
		return nil, fmt.Errorf("find reactions: %w", err)
	}
	channels, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, fmt.Errorf("find reactions: %w", err)
	}
	return channels, nil
}

// dropReactions deletes an account's reactions and bumps the revision of each
// message they were on, so clients that poll by revision see them go. The
// caller holds the revision locks of reactionChannels.
func dropReactions(ctx context.Context, tx pgx.Tx, userID int64) error {
	if _, err := tx.Exec(ctx, `
		WITH gone AS (DELETE FROM message_reactions WHERE user_id = $1 RETURNING message_id)
		UPDATE messages SET rev = nextval('message_rev') WHERE id IN (SELECT message_id FROM gone)`,
		userID); err != nil {
		return fmt.Errorf("delete reactions: %w", err)
	}
	return nil
}
