// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"fmt"
)

// ChannelActivity is a channel's newest message, a user's read marker, and
// the count of others' messages after it (capped at MaxUnreadCount).
type ChannelActivity struct {
	LastMessageID int64
	LastReadID    int64
	Unread        int
}

// MaxUnreadCount caps counting unread messages per channel.
const MaxUnreadCount = 100

// Activity returns ChannelActivity for every channel with messages.
func (s *Store) Activity(ctx context.Context, userID int64) (map[int64]ChannelActivity, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT c.id, m.id, coalesce(r.message_id, 0),
		       (SELECT count(*) FROM (SELECT 1 FROM messages u
		                              WHERE u.channel_id = c.id AND u.id > coalesce(r.message_id, 0)
		                                AND u.deleted_at IS NULL AND u.author_id IS DISTINCT FROM $1
		                              LIMIT $2) n)
		FROM channels c
		CROSS JOIN LATERAL (SELECT id FROM messages
		                    WHERE channel_id = c.id AND deleted_at IS NULL
		                    ORDER BY id DESC LIMIT 1) m
		LEFT JOIN read_markers r ON r.channel_id = c.id AND r.user_id = $1`, userID, MaxUnreadCount)
	if err != nil {
		return nil, fmt.Errorf("channel activity: %w", err)
	}
	defer rows.Close()
	out := map[int64]ChannelActivity{}
	for rows.Next() {
		var id int64
		var a ChannelActivity
		if err := rows.Scan(&id, &a.LastMessageID, &a.LastReadID, &a.Unread); err != nil {
			return nil, fmt.Errorf("scan activity: %w", err)
		}
		out[id] = a
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("channel activity: %w", err)
	}
	return out, nil
}

// MarkRead moves a user's read marker forward only. ErrNotFound if the
// channel has no such message, deleted ones included.
func (s *Store) MarkRead(ctx context.Context, userID, channelID, messageID int64) error {
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO read_markers (user_id, channel_id, message_id)
		SELECT $1, $2, $3 WHERE EXISTS (SELECT 1 FROM messages WHERE id = $3 AND channel_id = $2)
		ON CONFLICT (user_id, channel_id) DO UPDATE SET message_id = greatest(read_markers.message_id, excluded.message_id)`,
		userID, channelID, messageID)
	if err != nil {
		return fmt.Errorf("mark read: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
