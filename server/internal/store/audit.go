// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5"
)

// Target types of audit entries.
const (
	AuditUser       = "user"
	AuditRole       = "role"
	AuditMessage    = "message"
	AuditAttachment = "attachment"
	AuditSound      = "sound"
	AuditServer     = "server"
	// AuditGuest: a guest session (#170); no account.
	AuditGuest = "guest"
)

// AuditRecord is an audit log event (docs/audit.md), metadata only. Empty
// actor, target and channel names are filled from the IDs on write.
type AuditRecord struct {
	ActorID    *int64
	ActorName  string
	Action     string
	TargetType string
	TargetID   *int64
	TargetName string
	ChannelID  *int64
	// ChannelName: empty for direct messages ("direct": true in Details).
	ChannelName string
	Details     map[string]any
	// IP: client address; zero Addr: none.
	IP netip.Addr
}

// AuditEntry is an audit log entry as the API shows it.
type AuditEntry struct {
	ID          int64           `json:"id"`
	At          time.Time       `json:"at"`
	ActorID     *int64          `json:"actor_id"`
	ActorName   *string         `json:"actor_name"`
	Action      string          `json:"action"`
	TargetType  *string         `json:"target_type"`
	TargetID    *int64          `json:"target_id"`
	TargetName  *string         `json:"target_name"`
	ChannelID   *int64          `json:"channel_id"`
	ChannelName *string         `json:"channel_name"`
	Details     json.RawMessage `json:"details"`
	IP          *string         `json:"ip"`
}

// AuditFilter selects audit entries: before ID Before (0: newest), at most
// Limit, optional action and actor.
type AuditFilter struct {
	Before  int64
	Limit   int
	Action  string
	ActorID *int64
}

func nullString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// AddAudit writes an entry to the audit log.
func (s *Store) AddAudit(ctx context.Context, rec AuditRecord) error {
	var details []byte
	if len(rec.Details) > 0 {
		var err error
		if details, err = json.Marshal(rec.Details); err != nil {
			return fmt.Errorf("encode audit details: %w", err)
		}
	}
	var ip *string
	if rec.IP.IsValid() {
		a := rec.IP.String()
		ip = &a
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO audit_log (actor_id, actor_name, action, target_type, target_id, target_name,
			channel_id, channel_name, details, ip)
		VALUES ($1::bigint, coalesce($2::text, (SELECT display_name FROM users WHERE id = $1::bigint)),
			$3, $4::text, $5::bigint,
			coalesce($6::text, CASE $4::text
				WHEN 'user' THEN (SELECT display_name FROM users WHERE id = $5::bigint)
				WHEN 'role' THEN (SELECT name FROM roles WHERE id = $5::bigint) END),
			$7::bigint, coalesce($8::text, (SELECT name FROM channels WHERE id = $7::bigint AND NOT direct)),
			$9::jsonb, $10::inet)`,
		rec.ActorID, nullString(rec.ActorName), rec.Action, nullString(rec.TargetType), rec.TargetID,
		nullString(rec.TargetName), rec.ChannelID, nullString(rec.ChannelName), details, ip)
	if err != nil {
		return fmt.Errorf("add audit entry: %w", err)
	}
	return nil
}

// AuditLog lists audit entries newest first (keyset paging by ID).
func (s *Store) AuditLog(ctx context.Context, f AuditFilter) ([]AuditEntry, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, at, actor_id, actor_name, action, target_type, target_id, target_name,
			channel_id, channel_name, details, host(ip)
		FROM audit_log
		WHERE ($1::bigint = 0 OR id < $1::bigint)
			AND ($2::text = '' OR action = $2::text)
			AND ($3::bigint IS NULL OR actor_id = $3::bigint)
		ORDER BY id DESC
		LIMIT $4`, f.Before, f.Action, f.ActorID, f.Limit)
	if err != nil {
		return nil, fmt.Errorf("list audit log: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (AuditEntry, error) {
		var e AuditEntry
		var details []byte
		err := row.Scan(&e.ID, &e.At, &e.ActorID, &e.ActorName, &e.Action, &e.TargetType, &e.TargetID,
			&e.TargetName, &e.ChannelID, &e.ChannelName, &details, &e.IP)
		if details != nil {
			e.Details = details
		}
		return e, err
	})
	if err != nil {
		return nil, fmt.Errorf("list audit log: %w", err)
	}
	return out, nil
}

// DeleteOldAudit removes audit entries older than days and returns their
// count.
func (s *Store) DeleteOldAudit(ctx context.Context, days int) (int64, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM audit_log WHERE at < now() - make_interval(days => $1)`, days)
	if err != nil {
		return 0, fmt.Errorf("prune audit log: %w", err)
	}
	return tag.RowsAffected(), nil
}

// DisplayName returns an account's display name.
func (s *Store) DisplayName(ctx context.Context, userID int64) (string, error) {
	var name string
	err := s.pool.QueryRow(ctx, `SELECT display_name FROM users WHERE id = $1`, userID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("look up display name: %w", err)
	}
	return name, nil
}
