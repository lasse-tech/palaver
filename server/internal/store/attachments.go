// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Errors of attachments.
var (
	// ErrTooManyUploads: MaxPendingUploads unclaimed uploads reached.
	ErrTooManyUploads = errors.New("too many pending uploads")
	// ErrInvalidAttachment: not the author's unclaimed upload in the channel.
	ErrInvalidAttachment = errors.New("invalid attachment")
	// ErrMemberQuota: the file does not fit into AttachmentQuota.Member.
	ErrMemberQuota = errors.New("member's attachment quota exceeded")
	// ErrServerQuota: the file does not fit into AttachmentQuota.Server.
	ErrServerQuota = errors.New("server's attachment quota exceeded")
)

// MaxPendingUploads is the per-user limit of unclaimed uploads.
const MaxPendingUploads = 20

// AttachmentQuota caps the bytes of all stored files, posters included.
type AttachmentQuota struct {
	Member, Server int64
}

// attachmentLock serializes reserveAttachment (pg_advisory_xact_lock).
const attachmentLock = 0x70616c61747461 // "palatta"

// attachmentBytes is the stored size of one row of attachments.
const attachmentBytes = `size + coalesce(octet_length(poster), 0)`

// reserveAttachment checks that uploader may store size more bytes. It holds
// attachmentLock until tx ends, so parallel uploads cannot overrun the quota.
func reserveAttachment(ctx context.Context, tx pgx.Tx, uploader, size int64, q AttachmentQuota) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, int64(attachmentLock)); err != nil {
		return fmt.Errorf("lock attachments: %w", err)
	}
	var pending, member, server int64
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE uploader_id = $1 AND message_id IS NULL),
		       coalesce(sum(`+attachmentBytes+`) FILTER (WHERE uploader_id = $1), 0)::bigint,
		       coalesce(sum(`+attachmentBytes+`), 0)::bigint
		FROM attachments`, uploader).Scan(&pending, &member, &server); err != nil {
		return fmt.Errorf("sum attachments: %w", err)
	}
	switch {
	case pending >= MaxPendingUploads:
		return ErrTooManyUploads
	case member+size > q.Member:
		return ErrMemberQuota
	case server+size > q.Server:
		return ErrServerQuota
	}
	return nil
}

// AttachmentUsage returns the bytes of all stored files, posters included.
func (s *Store) AttachmentUsage(ctx context.Context) (int64, error) {
	var n int64
	if err := s.pool.QueryRow(ctx, `SELECT coalesce(sum(`+attachmentBytes+`), 0)::bigint FROM attachments`).
		Scan(&n); err != nil {
		return 0, fmt.Errorf("sum attachments: %w", err)
	}
	return n, nil
}

// Attachment is a message's file without content; stored unencrypted
// (docs/e2ee.md).
type Attachment struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Type   string `json:"type"`
	Size   int64  `json:"size"`
	Width  *int   `json:"width,omitempty"`
	Height *int   `json:"height,omitempty"`
	// Poster: video has a still picture (AttachmentPoster).
	Poster bool `json:"poster,omitempty"`
}

// NewAttachment is an upload to store.
type NewAttachment struct {
	ChannelID, UploaderID int64
	Name, Kind, Type      string
	Width, Height         *int
	Data                  []byte
}

// AddAttachment stores an uploaded file that no message carries yet.
// ErrTooManyUploads if the uploader has MaxPendingUploads waiting,
// ErrMemberQuota or ErrServerQuota if it does not fit into q.
func (s *Store) AddAttachment(ctx context.Context, a NewAttachment, q AttachmentQuota) (Attachment, error) {
	out := Attachment{Name: a.Name, Kind: a.Kind, Type: a.Type, Size: int64(len(a.Data)),
		Width: a.Width, Height: a.Height}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := reserveAttachment(ctx, tx, a.UploaderID, out.Size, q); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
			INSERT INTO attachments (channel_id, uploader_id, name, kind, type, size, width, height, data)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			RETURNING id`,
			a.ChannelID, a.UploaderID, a.Name, a.Kind, a.Type, len(a.Data), a.Width, a.Height, a.Data).Scan(&out.ID)
	})
	if err != nil {
		return Attachment{}, fmt.Errorf("store attachment: %w", err)
	}
	return out, nil
}

// CopyAttachment copies a file as uploader's unclaimed upload in another
// channel (forwarding); access unchecked. Errors as AddAttachment, and
// ErrNotFound if the file is gone.
func (s *Store) CopyAttachment(ctx context.Context, attachmentID, toChannel, uploader int64, q AttachmentQuota) (Attachment, error) {
	var out Attachment
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var size int64
		if err := tx.QueryRow(ctx, `SELECT `+attachmentBytes+` FROM attachments WHERE id = $1`, attachmentID).
			Scan(&size); err != nil {
			return err
		}
		if err := reserveAttachment(ctx, tx, uploader, size, q); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
			INSERT INTO attachments (channel_id, uploader_id, name, kind, type, size, width, height, data, poster)
			SELECT $2, $3, name, kind, type, size, width, height, data, poster
			FROM attachments WHERE id = $1
			RETURNING id, name, kind, type, size, width, height, poster IS NOT NULL`,
			attachmentID, toChannel, uploader).
			Scan(&out.ID, &out.Name, &out.Kind, &out.Type, &out.Size, &out.Width, &out.Height, &out.Poster)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Attachment{}, ErrNotFound
	}
	if err != nil {
		return Attachment{}, fmt.Errorf("copy attachment: %w", err)
	}
	return out, nil
}

// claimAttachments hands the author's unclaimed uploads in the channel to
// a new message; ErrInvalidAttachment if any id is not such an upload.
func claimAttachments(ctx context.Context, tx pgx.Tx, channelID, authorID, messageID int64, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	tag, err := tx.Exec(ctx, `
		UPDATE attachments SET message_id = $4
		WHERE id = ANY($1) AND channel_id = $2 AND uploader_id = $3 AND message_id IS NULL`,
		uniqueIDs(ids), channelID, authorID, messageID)
	if err != nil {
		return fmt.Errorf("claim attachments: %w", err)
	}
	if tag.RowsAffected() != int64(len(uniqueIDs(ids))) {
		return ErrInvalidAttachment
	}
	return nil
}

// ChannelAttachment returns a channel file of an undeleted message or
// viewer's own unclaimed upload; ErrNotFound otherwise.
func (s *Store) ChannelAttachment(ctx context.Context, channelID, attachmentID, viewer int64) (Attachment, error) {
	var a Attachment
	err := s.pool.QueryRow(ctx, `
		SELECT a.id, a.name, a.kind, a.type, a.size, a.width, a.height, a.poster IS NOT NULL
		FROM attachments a LEFT JOIN messages m ON m.id = a.message_id
		WHERE a.id = $1 AND a.channel_id = $2
		  AND ((m.id IS NOT NULL AND m.deleted_at IS NULL) OR (a.message_id IS NULL AND a.uploader_id = $3))`,
		attachmentID, channelID, viewer).
		Scan(&a.ID, &a.Name, &a.Kind, &a.Type, &a.Size, &a.Width, &a.Height, &a.Poster)
	if errors.Is(err, pgx.ErrNoRows) {
		return Attachment{}, ErrNotFound
	}
	if err != nil {
		return Attachment{}, fmt.Errorf("look up attachment: %w", err)
	}
	return a, nil
}

// SetAttachmentPoster stores the still picture of uploader's unclaimed
// video. ErrNotFound if there is no such upload.
func (s *Store) SetAttachmentPoster(ctx context.Context, channelID, attachmentID, uploader int64, poster []byte) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE attachments SET poster = $4
		WHERE id = $1 AND channel_id = $2 AND uploader_id = $3 AND message_id IS NULL AND kind = 'video'`,
		attachmentID, channelID, uploader, poster)
	if err != nil {
		return fmt.Errorf("store poster: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// AttachmentPoster returns the still picture of a video; ErrNotFound if
// none. Access unchecked.
func (s *Store) AttachmentPoster(ctx context.Context, id int64) ([]byte, error) {
	var poster []byte
	err := s.pool.QueryRow(ctx, `SELECT poster FROM attachments WHERE id = $1 AND poster IS NOT NULL`, id).Scan(&poster)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read poster: %w", err)
	}
	return poster, nil
}

// AttachmentData reads up to n bytes of a file's content from offset off.
func (s *Store) AttachmentData(ctx context.Context, id, off int64, n int) ([]byte, error) {
	var data []byte
	err := s.pool.QueryRow(ctx, `SELECT substring(data FROM $2 FOR $3) FROM attachments WHERE id = $1`,
		id, off+1, n).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read attachment: %w", err)
	}
	return data, nil
}

// SweepUploads deletes uploads that no message claimed within maxAge.
func (s *Store) SweepUploads(ctx context.Context, maxAge time.Duration) (int64, error) {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM attachments WHERE message_id IS NULL AND created_at < now() - make_interval(secs => $1)`,
		maxAge.Seconds())
	if err != nil {
		return 0, fmt.Errorf("sweep uploads: %w", err)
	}
	return tag.RowsAffected(), nil
}

// addAttachments fills in the files of the given (undeleted) messages.
func (s *Store) addAttachments(ctx context.Context, byID map[int64]*Message) error {
	ids := make([]int64, 0, len(byID))
	for id, m := range byID {
		if !m.Deleted {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT message_id, id, name, kind, type, size, width, height, poster IS NOT NULL FROM attachments
		WHERE message_id = ANY($1) ORDER BY id`, ids)
	if err != nil {
		return fmt.Errorf("list attachments: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var a Attachment
		var messageID int64
		if err := rows.Scan(&messageID, &a.ID, &a.Name, &a.Kind, &a.Type, &a.Size, &a.Width, &a.Height, &a.Poster); err != nil {
			return fmt.Errorf("scan attachment: %w", err)
		}
		if m := byID[messageID]; m != nil {
			m.Attachments = append(m.Attachments, a)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("list attachments: %w", err)
	}
	return nil
}
