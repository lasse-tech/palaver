// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Message is a stored text message: Text if plain, KeyVersion and Body if
// encrypted. Author nil: deleted account.
type Message struct {
	ID         int64          `json:"id"`
	Rev        int64          `json:"rev"`
	Author     *MessageAuthor `json:"author"`
	CreatedAt  time.Time      `json:"created_at"`
	EditedAt   *time.Time     `json:"edited_at"`
	Deleted    bool           `json:"deleted"`
	KeyVersion *int           `json:"key_version,omitempty"`
	Text       *string        `json:"text,omitempty"`
	Body       []byte         `json:"body,omitempty"`
	// Preview: client-built JSON link preview, plain messages only.
	Preview json.RawMessage `json:"preview,omitempty"`
	// ReplyTo: the answered message, current state.
	ReplyTo   *QuotedMessage `json:"reply_to,omitempty"`
	Reactions []Reaction     `json:"reactions"`
	// Attachments: unencrypted files of the message.
	Attachments []Attachment `json:"attachments,omitempty"`
}

// QuotedMessage is the quoted part of the message a reply answers.
type QuotedMessage struct {
	ID         int64          `json:"id"`
	Author     *MessageAuthor `json:"author"`
	Deleted    bool           `json:"deleted"`
	KeyVersion *int           `json:"key_version,omitempty"`
	Text       *string        `json:"text,omitempty"`
	Body       []byte         `json:"body,omitempty"`
}

// Reaction is one member's reaction to a message: plain emoji in the
// landing channel, encrypted elsewhere.
type Reaction struct {
	ID         int64   `json:"id"`
	UserID     int64   `json:"user_id"`
	KeyVersion *int    `json:"key_version,omitempty"`
	Emoji      *string `json:"emoji,omitempty"`
	Body       []byte  `json:"body,omitempty"`
}

// MessageAuthor is the author of a message as shown to readers.
type MessageAuthor struct {
	ID            int64  `json:"id"`
	DisplayName   string `json:"display_name"`
	AvatarVersion *int64 `json:"avatar_version"`
}

// messageColumns selects a Message from messages m left-joined to users u,
// and the message it replies to, r, left-joined to its author ru.
var messageColumns = `m.id, m.rev, u.id, u.display_name, ` + avatarVersion + `,
	m.created_at, m.edited_at, m.deleted_at IS NOT NULL, m.key_version, m.body, m.preview,
	r.id, ru.id, ru.display_name, ` + strings.ReplaceAll(avatarVersion, "u.id", "ru.id") + `,
	r.deleted_at IS NOT NULL, r.key_version, r.body`

// messageTables are the tables messageColumns selects from.
const messageTables = `messages m
	LEFT JOIN users u ON u.id = m.author_id
	LEFT JOIN messages r ON r.id = m.reply_to
	LEFT JOIN users ru ON ru.id = r.author_id`

// content returns a message's text or ciphertext: none if deleted, text
// without key version, ciphertext with one.
func content(deleted bool, keyVersion *int, body []byte) (*string, []byte) {
	switch {
	case deleted:
		return nil, nil
	case keyVersion == nil:
		text := string(body)
		return &text, nil
	default:
		return nil, body
	}
}

// AddMessage stores a message.
//   - keyVersion nil: body is plain UTF-8, preview optional JSON
//   - replyTo: undeleted message of the channel, else ErrNotFound
//   - attachments: author's unclaimed uploads in the channel, else ErrInvalidAttachment
func (s *Store) AddMessage(ctx context.Context, channelID, authorID int64, keyVersion *int, body []byte,
	preview json.RawMessage, replyTo *int64, attachments []int64,
) (Message, error) {
	if err := s.checkKeyVersion(ctx, channelID, keyVersion); err != nil {
		return Message{}, err
	}
	if replyTo != nil {
		if _, err := s.MessageAuthorID(ctx, channelID, *replyTo); err != nil {
			return Message{}, err
		}
	}
	var id int64
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockMessageRevs(ctx, tx, channelID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO messages (channel_id, author_id, key_version, body, preview, reply_to)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id`, channelID, authorID, keyVersion, body, nullJSON(preview), replyTo).Scan(&id); err != nil {
			return fmt.Errorf("store message: %w", err)
		}
		return claimAttachments(ctx, tx, channelID, authorID, id, attachments)
	})
	if err != nil {
		return Message{}, err
	}
	return s.message(ctx, id)
}

// checkKeyVersion returns ErrUnknownVersion unless keyVersion is nil or a
// key version of the channel.
func (s *Store) checkKeyVersion(ctx context.Context, channelID int64, keyVersion *int) error {
	if keyVersion == nil {
		return nil
	}
	current, err := s.ChannelKeyVersion(ctx, channelID)
	if err != nil {
		return err
	}
	switch {
	case *keyVersion < 1 || *keyVersion > current:
		return ErrUnknownVersion
	case *keyVersion < current:
		// Older version after rotation.
		return ErrStaleVersion
	}
	return nil
}

// message reads back one message.
func (s *Store) message(ctx context.Context, id int64) (Message, error) {
	msgs, err := s.queryMessages(ctx, `m.id = $1`, id)
	if err != nil || len(msgs) != 1 {
		return Message{}, fmt.Errorf("read back message %d: %w", id, err)
	}
	return msgs[0], nil
}

// queryMessages selects messages m matching a fixed condition (with ORDER
// BY / LIMIT as needed), with their reactions. where is SQL: literals only,
// request data goes into args.
func (s *Store) queryMessages(ctx context.Context, where string, args ...any) ([]Message, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+messageColumns+` FROM `+messageTables+` WHERE `+where, args...)
	if err != nil {
		return nil, fmt.Errorf("list messages: %w", err)
	}
	defer rows.Close()
	out := []Message{}
	byID := map[int64]*Message{}
	for rows.Next() {
		var m Message
		var author, quoted, quotedAuthor struct {
			id     *int64
			name   *string
			avatar *int64
		}
		var body, preview, quotedBody []byte
		var quotedDeleted bool
		var quotedVersion *int
		if err := rows.Scan(&m.ID, &m.Rev, &author.id, &author.name, &author.avatar, &m.CreatedAt, &m.EditedAt,
			&m.Deleted, &m.KeyVersion, &body, &preview,
			&quoted.id, &quotedAuthor.id, &quotedAuthor.name, &quotedAuthor.avatar,
			&quotedDeleted, &quotedVersion, &quotedBody); err != nil {
			return nil, fmt.Errorf("scan message: %w", err)
		}
		if author.id != nil && author.name != nil {
			m.Author = &MessageAuthor{ID: *author.id, DisplayName: *author.name, AvatarVersion: author.avatar}
		}
		m.Text, m.Body = content(m.Deleted, m.KeyVersion, body)
		if !m.Deleted && len(preview) > 0 {
			m.Preview = preview
		}
		if quoted.id != nil && !m.Deleted {
			q := &QuotedMessage{ID: *quoted.id, Deleted: quotedDeleted, KeyVersion: quotedVersion}
			if quotedAuthor.id != nil && quotedAuthor.name != nil {
				q.Author = &MessageAuthor{
					ID: *quotedAuthor.id, DisplayName: *quotedAuthor.name, AvatarVersion: quotedAuthor.avatar,
				}
			}
			q.Text, q.Body = content(quotedDeleted, quotedVersion, quotedBody)
			m.ReplyTo = q
		}
		m.Reactions = []Reaction{}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list messages: %w", err)
	}
	for i := range out {
		byID[out[i].ID] = &out[i]
	}
	if len(byID) == 0 {
		return out, nil
	}
	if err := s.addAttachments(ctx, byID); err != nil {
		return nil, err
	}
	return out, s.addReactions(ctx, byID)
}

// addReactions fills in the reactions of the given messages.
func (s *Store) addReactions(ctx context.Context, byID map[int64]*Message) error {
	ids := make([]int64, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, message_id, user_id, key_version, body FROM message_reactions
		WHERE message_id = ANY($1) ORDER BY id`, ids)
	if err != nil {
		return fmt.Errorf("list reactions: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var r Reaction
		var messageID int64
		var body []byte
		if err := rows.Scan(&r.ID, &messageID, &r.UserID, &r.KeyVersion, &body); err != nil {
			return fmt.Errorf("scan reaction: %w", err)
		}
		r.Emoji, r.Body = content(false, r.KeyVersion, body)
		if m := byID[messageID]; m != nil && !m.Deleted {
			m.Reactions = append(m.Reactions, r)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("list reactions: %w", err)
	}
	return nil
}

// Messages returns up to limit undeleted messages of a channel before
// `before` (0: newest), oldest first.
func (s *Store) Messages(ctx context.Context, channelID, before int64, limit int) ([]Message, error) {
	msgs, err := s.queryMessages(ctx, `m.channel_id = $1 AND ($2 = 0 OR m.id < $2) AND m.deleted_at IS NULL
		ORDER BY m.id DESC LIMIT $3`, channelID, before, limit)
	if err != nil {
		return nil, err
	}
	slices.Reverse(msgs)
	return msgs, nil
}

// MessagesSince returns up to limit messages of a channel changed after
// revision rev, in revision order.
func (s *Store) MessagesSince(ctx context.Context, channelID, rev int64, limit int) ([]Message, error) {
	return s.queryMessages(ctx, `m.channel_id = $1 AND m.rev > $2 ORDER BY m.rev LIMIT $3`, channelID, rev, limit)
}

// MessageAuthorID returns the author of a message in a channel; nil for a
// deleted account. ErrNotFound if there is no such (undeleted) message.
func (s *Store) MessageAuthorID(ctx context.Context, channelID, messageID int64) (*int64, error) {
	var author *int64
	err := s.pool.QueryRow(ctx, `
		SELECT author_id FROM messages WHERE id = $1 AND channel_id = $2 AND deleted_at IS NULL`,
		messageID, channelID).Scan(&author)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("look up message: %w", err)
	}
	return author, nil
}

// lockMessageRevs orders the message revisions of one channel: every write
// that takes a revision holds the channel's advisory lock until its
// transaction ends, so revisions of a channel commit in ascending order and
// "since revision R" cannot skip one. It takes the locks of the channels in
// ascending order.
func lockMessageRevs(ctx context.Context, tx pgx.Tx, channelIDs ...int64) error {
	ids := slices.Clone(channelIDs)
	slices.Sort(ids)
	for _, id := range slices.Compact(ids) {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('message-rev:' || $1::bigint, 0))`, id); err != nil {
			return fmt.Errorf("lock message revisions: %w", err)
		}
	}
	return nil
}

// lockMessageRevsOf is lockMessageRevs for the channel of a message; a missing
// message takes no lock (the write then finds nothing).
func lockMessageRevsOf(ctx context.Context, tx pgx.Tx, messageID int64) error {
	var channelID int64
	err := tx.QueryRow(ctx, `SELECT channel_id FROM messages WHERE id = $1`, messageID).Scan(&channelID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("look up message channel: %w", err)
	}
	return lockMessageRevs(ctx, tx, channelID)
}

// EditMessage replaces a message's content (and link preview) and marks
// it edited.
func (s *Store) EditMessage(ctx context.Context, messageID int64, keyVersion *int, body []byte,
	preview json.RawMessage,
) (Message, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockMessageRevsOf(ctx, tx, messageID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			UPDATE messages SET key_version = $2, body = $3, preview = $4, edited_at = now(), rev = nextval('message_rev')
			WHERE id = $1 AND deleted_at IS NULL`, messageID, keyVersion, body, nullJSON(preview))
		if err != nil {
			return fmt.Errorf("edit message: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
	if err != nil {
		return Message{}, err
	}
	return s.message(ctx, messageID)
}

// DeleteMessage removes a message's content, reactions and files; the row
// stays as a tombstone.
func (s *Store) DeleteMessage(ctx context.Context, messageID int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockMessageRevsOf(ctx, tx, messageID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			UPDATE messages SET body = ''::bytea, key_version = NULL, preview = NULL, deleted_at = now(),
				rev = nextval('message_rev')
			WHERE id = $1 AND deleted_at IS NULL`, messageID)
		if err != nil {
			return fmt.Errorf("delete message: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if _, err := tx.Exec(ctx, `DELETE FROM message_reactions WHERE message_id = $1`, messageID); err != nil {
			return fmt.Errorf("delete reactions: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM attachments WHERE message_id = $1`, messageID); err != nil {
			return fmt.Errorf("delete attachments: %w", err)
		}
		return nil
	})
}

// nullJSON stores an absent JSON value as SQL NULL.
func nullJSON(v json.RawMessage) any {
	if len(v) == 0 {
		return nil
	}
	return string(v)
}
