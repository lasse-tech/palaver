// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Motd is a channel's message of the day: plain text in the landing
// channel, ciphertext with its key version everywhere else.
type Motd struct {
	Rev        int64          `json:"rev"`
	Author     *MessageAuthor `json:"author"`
	UpdatedAt  time.Time      `json:"updated_at"`
	KeyVersion *int           `json:"key_version,omitempty"`
	Text       *string        `json:"text,omitempty"`
	Body       []byte         `json:"body,omitempty"`
	// RequireAck: shown until confirmed; otherwise seen once shown. Older clients; Dismiss is exact.
	RequireAck bool `json:"require_ack"`
	// Dismiss: auto (seen once shown), ack (until confirmed), never (always shown).
	Dismiss string `json:"dismiss"`
	// Tone: banner colour brass, live, pulse, or none (plain).
	Tone string `json:"tone"`
}

// Dismiss modes and banner tones of a message of the day.
var (
	MotdDismiss = []string{"auto", "ack", "never"}
	MotdTones   = []string{"brass", "live", "pulse", "none"}
)

// MotdState is, per channel, the current revision of its message of the
// day and the newest one a user has seen (0: none).
type MotdState struct {
	Rev     int64
	SeenRev int64
}

// MotdStates returns the MotdState of every channel with a message of the day.
func (s *Store) MotdStates(ctx context.Context, userID int64) (map[int64]MotdState, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT m.channel_id, m.rev, coalesce(seen.rev, 0)
		FROM channel_motd m
		LEFT JOIN motd_seen seen ON seen.channel_id = m.channel_id AND seen.user_id = $1`, userID)
	if err != nil {
		return nil, fmt.Errorf("motd states: %w", err)
	}
	defer rows.Close()
	out := map[int64]MotdState{}
	for rows.Next() {
		var id int64
		var st MotdState
		if err := rows.Scan(&id, &st.Rev, &st.SeenRev); err != nil {
			return nil, fmt.Errorf("scan motd state: %w", err)
		}
		out[id] = st
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("motd states: %w", err)
	}
	return out, nil
}

// ChannelMotd returns a channel's message of the day; ErrNotFound if it has none.
func (s *Store) ChannelMotd(ctx context.Context, channelID int64) (Motd, error) {
	var m Motd
	var authorID *int64
	var name *string
	var avatar *int64
	var body []byte
	err := s.pool.QueryRow(ctx, `
		SELECT m.rev, u.id, u.display_name, `+avatarVersion+`, m.updated_at, m.key_version, m.body, m.require_ack, m.dismiss, m.tone
		FROM channel_motd m LEFT JOIN users u ON u.id = m.author_id
		WHERE m.channel_id = $1`, channelID).
		Scan(&m.Rev, &authorID, &name, &avatar, &m.UpdatedAt, &m.KeyVersion, &body, &m.RequireAck, &m.Dismiss, &m.Tone)
	if errors.Is(err, pgx.ErrNoRows) {
		return Motd{}, ErrNotFound
	}
	if err != nil {
		return Motd{}, fmt.Errorf("read motd: %w", err)
	}
	if authorID != nil && name != nil {
		m.Author = &MessageAuthor{ID: *authorID, DisplayName: *name, AvatarVersion: avatar}
	}
	m.Text, m.Body = content(false, m.KeyVersion, body)
	return m, nil
}

// SetMotd stores a new revision of a channel's message of the day, marked
// seen for the author.
func (s *Store) SetMotd(ctx context.Context, channelID, authorID int64, keyVersion *int, body []byte,
	dismiss, tone string,
) (Motd, error) {
	if err := s.checkKeyVersion(ctx, channelID, keyVersion); err != nil {
		return Motd{}, err
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var rev int64
		if err := tx.QueryRow(ctx, `
			INSERT INTO channel_motd (channel_id, author_id, key_version, body, require_ack, dismiss, tone)
			VALUES ($1, $2, $3, $4, $5 <> 'auto', $5, $6)
			ON CONFLICT (channel_id) DO UPDATE SET rev = nextval('motd_rev'), author_id = excluded.author_id,
				key_version = excluded.key_version, body = excluded.body, require_ack = excluded.require_ack,
				dismiss = excluded.dismiss, tone = excluded.tone, updated_at = now()
			RETURNING rev`, channelID, authorID, keyVersion, body, dismiss, tone).Scan(&rev); err != nil {
			return fmt.Errorf("store motd: %w", err)
		}
		return markMotdSeen(ctx, tx, authorID, channelID, rev)
	})
	if err != nil {
		return Motd{}, err
	}
	return s.ChannelMotd(ctx, channelID)
}

// ClearMotd removes a channel's message of the day; ErrNotFound if it had none.
func (s *Store) ClearMotd(ctx context.Context, channelID int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM channel_motd WHERE channel_id = $1`, channelID)
	if err != nil {
		return fmt.Errorf("clear motd: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// MarkMotdSeen records that a user has seen a revision; forward only.
func (s *Store) MarkMotdSeen(ctx context.Context, userID, channelID, rev int64) error {
	return markMotdSeen(ctx, s.pool, userID, channelID, rev)
}

// execer is a pool or a transaction.
type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func markMotdSeen(ctx context.Context, db execer, userID, channelID, rev int64) error {
	if _, err := db.Exec(ctx, `
		INSERT INTO motd_seen (user_id, channel_id, rev) VALUES ($1, $2, $3)
		ON CONFLICT (user_id, channel_id) DO UPDATE SET rev = greatest(motd_seen.rev, excluded.rev)`,
		userID, channelID, rev); err != nil {
		return fmt.Errorf("mark motd seen: %w", err)
	}
	return nil
}
