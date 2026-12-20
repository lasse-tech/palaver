// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// MaxReactionsPerUser is the per-member reaction limit on one message,
// duplicates included.
const MaxReactionsPerUser = 20

// Errors of reactions.
var (
	ErrTooManyReactions = errors.New("too many reactions on this message")
	ErrReactionExists   = errors.New("reaction exists")
)

// AddReaction stores a user's reaction to an undeleted message of the
// channel (keyVersion nil: plain emoji) and bumps the message revision.
func (s *Store) AddReaction(ctx context.Context, channelID, messageID, userID int64, keyVersion *int, body []byte,
) (Reaction, error) {
	if err := s.checkKeyVersion(ctx, channelID, keyVersion); err != nil {
		return Reaction{}, err
	}
	r := Reaction{UserID: userID, KeyVersion: keyVersion}
	r.Emoji, r.Body = content(false, keyVersion, body)
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockMessageRevs(ctx, tx, channelID); err != nil {
			return err
		}
		// Locks the message row.
		tag, err := tx.Exec(ctx, `
			UPDATE messages SET rev = nextval('message_rev')
			WHERE id = $1 AND channel_id = $2 AND deleted_at IS NULL`, messageID, channelID)
		if err != nil {
			return fmt.Errorf("touch message: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		var count int
		if err := tx.QueryRow(ctx, `
			SELECT count(*) FROM message_reactions WHERE message_id = $1 AND user_id = $2`,
			messageID, userID).Scan(&count); err != nil {
			return fmt.Errorf("count reactions: %w", err)
		}
		if count >= MaxReactionsPerUser {
			return ErrTooManyReactions
		}
		err = tx.QueryRow(ctx, `
			INSERT INTO message_reactions (message_id, user_id, key_version, body) VALUES ($1, $2, $3, $4)
			ON CONFLICT DO NOTHING RETURNING id`, messageID, userID, keyVersion, body).Scan(&r.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrReactionExists
		}
		if err != nil {
			return fmt.Errorf("store reaction: %w", err)
		}
		return nil
	})
	if err != nil {
		return Reaction{}, err
	}
	return r, nil
}

// RemoveReaction removes a user's own reaction and bumps the message
// revision. ErrNotFound if there is none.
func (s *Store) RemoveReaction(ctx context.Context, channelID, messageID, reactionID, userID int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockMessageRevs(ctx, tx, channelID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			DELETE FROM message_reactions x USING messages m
			WHERE x.id = $1 AND x.message_id = $2 AND x.user_id = $3 AND m.id = x.message_id AND m.channel_id = $4`,
			reactionID, messageID, userID, channelID)
		if err != nil {
			return fmt.Errorf("remove reaction: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if _, err := tx.Exec(ctx, `UPDATE messages SET rev = nextval('message_rev') WHERE id = $1`, messageID); err != nil {
			return fmt.Errorf("touch message: %w", err)
		}
		return nil
	})
}
