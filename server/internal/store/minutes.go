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

// Minutes errors.
var (
	// ErrMinutesRunning: the channel has minutes already.
	ErrMinutesRunning = errors.New("minutes already running")
	// ErrMinutesFull: MaxMinutesUpdates or MaxMinutesBytes reached.
	ErrMinutesFull = errors.New("minutes full")
)

// Limits of one set of minutes, over all its stored updates.
const (
	MaxMinutesUpdates = 20000
	MaxMinutesBytes   = 16 << 20
)

// Minutes are the running minutes of a voice channel (#120).
type Minutes struct {
	ID        int64 `json:"id"`
	ChannelID int64 `json:"channel_id"`
	// StartedBy: nil for a deleted account.
	StartedBy *MessageAuthor `json:"started_by"`
	StartedAt time.Time      `json:"started_at"`
}

// MinutesUpdate is one Yjs update, encrypted with the channel key and bound
// to the author (docs/e2ee.md).
type MinutesUpdate struct {
	ID         int64  `json:"id"`
	Author     int64  `json:"author"`
	KeyVersion int    `json:"key_version"`
	Body       []byte `json:"body"`
}

// ChannelMinutes returns a channel's running minutes; ErrNotFound if it has none.
func (s *Store) ChannelMinutes(ctx context.Context, channelID int64) (Minutes, error) {
	var m Minutes
	var authorID *int64
	var name *string
	var avatar *int64
	err := s.pool.QueryRow(ctx, `
		SELECT m.id, m.channel_id, m.started_at, u.id, u.display_name, `+avatarVersion+`
		FROM minutes m LEFT JOIN users u ON u.id = m.started_by
		WHERE m.channel_id = $1`, channelID).
		Scan(&m.ID, &m.ChannelID, &m.StartedAt, &authorID, &name, &avatar)
	if errors.Is(err, pgx.ErrNoRows) {
		return Minutes{}, ErrNotFound
	}
	if err != nil {
		return Minutes{}, fmt.Errorf("read minutes: %w", err)
	}
	if authorID != nil && name != nil {
		m.StartedBy = &MessageAuthor{ID: *authorID, DisplayName: *name, AvatarVersion: avatar}
	}
	return m, nil
}

// StartMinutes starts empty minutes for a channel; ErrMinutesRunning if
// there are some.
func (s *Store) StartMinutes(ctx context.Context, channelID, userID int64) (Minutes, error) {
	_, err := s.pool.Exec(ctx, `INSERT INTO minutes (channel_id, started_by) VALUES ($1, $2)`, channelID, userID)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == uniqueViolation {
		return Minutes{}, ErrMinutesRunning
	}
	if err != nil {
		return Minutes{}, fmt.Errorf("start minutes: %w", err)
	}
	return s.ChannelMinutes(ctx, channelID)
}

// MinutesUpdates returns the updates of a channel's minutes after the
// given update id, oldest first, at most limit; ErrNotFound unless
// minutesID are the channel's running minutes.
func (s *Store) MinutesUpdates(ctx context.Context, channelID, minutesID, after int64, limit int) ([]MinutesUpdate, error) {
	if err := runningMinutes(ctx, s.pool, channelID, minutesID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, author_id, key_version, body FROM minutes_updates
		WHERE minutes_id = $1 AND id > $2 ORDER BY id LIMIT $3`, minutesID, after, limit)
	if err != nil {
		return nil, fmt.Errorf("minutes updates: %w", err)
	}
	updates, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (MinutesUpdate, error) {
		var u MinutesUpdate
		err := row.Scan(&u.ID, &u.Author, &u.KeyVersion, &u.Body)
		return u, err
	})
	if err != nil {
		return nil, fmt.Errorf("minutes updates: %w", err)
	}
	return updates, nil
}

// AddMinutesUpdate stores an update; ErrNotFound unless minutesID are the
// channel's running minutes, ErrMinutesFull beyond the limits.
func (s *Store) AddMinutesUpdate(ctx context.Context, channelID, minutesID, authorID int64, keyVersion int, body []byte) (MinutesUpdate, error) {
	if err := s.checkKeyVersion(ctx, channelID, &keyVersion); err != nil {
		return MinutesUpdate{}, err
	}
	var u MinutesUpdate
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockMinutes(ctx, tx, channelID, minutesID); err != nil {
			return err
		}
		if err := checkMinutesRoom(ctx, tx, minutesID, int64(len(body))); err != nil {
			return err
		}
		var err error
		u, err = addMinutesUpdate(ctx, tx, minutesID, authorID, keyVersion, body)
		return err
	})
	return u, err
}

// CompactMinutes replaces the updates up to and including upto with one
// merged update; ErrMinutesFull if the result would exceed the limits.
func (s *Store) CompactMinutes(ctx context.Context, channelID, minutesID, upto, authorID int64, keyVersion int, body []byte) (MinutesUpdate, error) {
	if err := s.checkKeyVersion(ctx, channelID, &keyVersion); err != nil {
		return MinutesUpdate{}, err
	}
	var u MinutesUpdate
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockMinutes(ctx, tx, channelID, minutesID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM minutes_updates WHERE minutes_id = $1 AND id <= $2`, minutesID, upto); err != nil {
			return fmt.Errorf("compact minutes: %w", err)
		}
		if err := checkMinutesRoom(ctx, tx, minutesID, int64(len(body))); err != nil {
			return err
		}
		var err error
		u, err = addMinutesUpdate(ctx, tx, minutesID, authorID, keyVersion, body)
		return err
	})
	return u, err
}

// EndMinutes deletes a channel's running minutes with their updates;
// ErrNotFound unless minutesID are the channel's running minutes.
func (s *Store) EndMinutes(ctx context.Context, channelID, minutesID int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM minutes WHERE id = $1 AND channel_id = $2`, minutesID, channelID)
	if err != nil {
		return fmt.Errorf("end minutes: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// MinutesCurrent reports whether minutesID are the channel's running minutes
// and keyVersion is its newest channel key version (cursor reports).
func (s *Store) MinutesCurrent(ctx context.Context, channelID, minutesID int64, keyVersion int) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM minutes WHERE id = $1 AND channel_id = $2)
		   AND $3 = (SELECT coalesce(max(version), 0) FROM channel_keys WHERE channel_id = $2)`,
		minutesID, channelID, keyVersion).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("check minutes: %w", err)
	}
	return ok, nil
}

// runningMinutes returns ErrNotFound unless minutesID are the channel's
// running minutes.
func runningMinutes(ctx context.Context, db querier, channelID, minutesID int64) error {
	var ok bool
	if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM minutes WHERE id = $1 AND channel_id = $2)`,
		minutesID, channelID).Scan(&ok); err != nil {
		return fmt.Errorf("find minutes: %w", err)
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

// lockMinutes locks the running minutes' row until the transaction ends and
// returns ErrNotFound unless minutesID are the channel's running minutes.
// Writers of one document are thereby serialised: the limit check sees every
// earlier update, and update ids (a sequence, taken after the lock) commit in
// ascending order, so a reader that has seen id N has seen every id below N.
func lockMinutes(ctx context.Context, tx pgx.Tx, channelID, minutesID int64) error {
	var id int64
	err := tx.QueryRow(ctx, `SELECT id FROM minutes WHERE id = $1 AND channel_id = $2 FOR UPDATE`,
		minutesID, channelID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("lock minutes: %w", err)
	}
	return nil
}

// checkMinutesRoom returns ErrMinutesFull unless one more update of size
// bytes fits the limits. Call it with the minutes locked.
func checkMinutesRoom(ctx context.Context, tx pgx.Tx, minutesID, size int64) error {
	var count, total int64
	if err := tx.QueryRow(ctx, `
		SELECT count(*), coalesce(sum(length(body)), 0) FROM minutes_updates WHERE minutes_id = $1`,
		minutesID).Scan(&count, &total); err != nil {
		return fmt.Errorf("minutes size: %w", err)
	}
	if count >= MaxMinutesUpdates || total+size > MaxMinutesBytes {
		return ErrMinutesFull
	}
	return nil
}

func addMinutesUpdate(ctx context.Context, tx pgx.Tx, minutesID, authorID int64, keyVersion int, body []byte) (MinutesUpdate, error) {
	u := MinutesUpdate{Author: authorID, KeyVersion: keyVersion, Body: body}
	if err := tx.QueryRow(ctx, `
		INSERT INTO minutes_updates (minutes_id, author_id, key_version, body) VALUES ($1, $2, $3, $4) RETURNING id`,
		minutesID, authorID, keyVersion, body).Scan(&u.ID); err != nil {
		return MinutesUpdate{}, fmt.Errorf("store minutes update: %w", err)
	}
	return u, nil
}

// ErrTooManyTemplates means the channel has MaxMinutesTemplates templates already.
var ErrTooManyTemplates = errors.New("too many minutes templates")

// MaxMinutesTemplates is how many templates a channel may keep.
const MaxMinutesTemplates = 20

// MinutesTemplate is a template for a channel's minutes: name and Markdown,
// encrypted with the channel key and bound to its author (docs/e2ee.md).
type MinutesTemplate struct {
	ID         int64  `json:"id"`
	Author     int64  `json:"author"`
	KeyVersion int    `json:"key_version"`
	Body       []byte `json:"body"`
}

// MinutesTemplates returns a channel's templates, oldest first.
func (s *Store) MinutesTemplates(ctx context.Context, channelID int64) ([]MinutesTemplate, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, author_id, key_version, body FROM minutes_templates WHERE channel_id = $1 ORDER BY id`, channelID)
	if err != nil {
		return nil, fmt.Errorf("minutes templates: %w", err)
	}
	templates, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (MinutesTemplate, error) {
		var t MinutesTemplate
		err := row.Scan(&t.ID, &t.Author, &t.KeyVersion, &t.Body)
		return t, err
	})
	if err != nil {
		return nil, fmt.Errorf("minutes templates: %w", err)
	}
	return templates, nil
}

// AddMinutesTemplate stores a new template; ErrTooManyTemplates beyond the limit.
func (s *Store) AddMinutesTemplate(ctx context.Context, channelID, authorID int64, keyVersion int, body []byte) (MinutesTemplate, error) {
	if err := s.checkKeyVersion(ctx, channelID, &keyVersion); err != nil {
		return MinutesTemplate{}, err
	}
	t := MinutesTemplate{Author: authorID, KeyVersion: keyVersion, Body: body}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM minutes_templates WHERE channel_id = $1`, channelID).Scan(&n); err != nil {
			return fmt.Errorf("count minutes templates: %w", err)
		}
		if n >= MaxMinutesTemplates {
			return ErrTooManyTemplates
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO minutes_templates (channel_id, author_id, key_version, body) VALUES ($1, $2, $3, $4) RETURNING id`,
			channelID, authorID, keyVersion, body).Scan(&t.ID); err != nil {
			return fmt.Errorf("add minutes template: %w", err)
		}
		return nil
	})
	return t, err
}

// UpdateMinutesTemplate replaces a template's content and author;
// ErrNotFound unless it is one of the channel's.
func (s *Store) UpdateMinutesTemplate(ctx context.Context, channelID, templateID, authorID int64, keyVersion int, body []byte) error {
	if err := s.checkKeyVersion(ctx, channelID, &keyVersion); err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE minutes_templates SET author_id = $3, key_version = $4, body = $5, updated_at = now()
		WHERE id = $1 AND channel_id = $2`, templateID, channelID, authorID, keyVersion, body)
	if err != nil {
		return fmt.Errorf("update minutes template: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteMinutesTemplate removes a template; ErrNotFound unless it is one of the channel's.
func (s *Store) DeleteMinutesTemplate(ctx context.Context, channelID, templateID int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM minutes_templates WHERE id = $1 AND channel_id = $2`, templateID, channelID)
	if err != nil {
		return fmt.Errorf("delete minutes template: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
