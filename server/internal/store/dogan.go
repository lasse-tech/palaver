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

// DoganLink is this server's link to Dogan (migrations 0023, 0024).
type DoganLink struct {
	Seed     []byte
	URL      string
	ServerID string
	CodeHash []byte
	// Consent is "", "agreed" or "declined" (DoganAgreed, DoganDeclined).
	Consent      string
	ConsentAt    *time.Time
	PublicURL    string
	LeavePending bool
	// Listed: on the public outpost list.
	Listed   bool
	ListedAt *time.Time
	// Share: released counts (migrations 0027, 0028).
	Share DoganShare
}

// DoganShare selects the counts sent to Dogan.
type DoganShare struct {
	Accounts bool `json:"accounts"`
	Online   bool `json:"online"`
	Voice    bool `json:"voice"`
	Streams  bool `json:"streams"`
}

// The owner's decisions about Dogan.
const (
	DoganAgreed   = "agreed"
	DoganDeclined = "declined"
)

// DoganLink returns the link, creating it with seed if there is none.
func (s *Store) DoganLink(ctx context.Context, seed []byte) (DoganLink, error) {
	if _, err := s.pool.Exec(ctx, `INSERT INTO dogan_link (signing_seed) VALUES ($1) ON CONFLICT DO NOTHING`, seed); err != nil {
		return DoganLink{}, fmt.Errorf("create dogan link: %w", err)
	}
	var l DoganLink
	var url, id, consent, public *string
	if err := s.pool.QueryRow(ctx, `SELECT signing_seed, dogan_url, server_id, code_hash, consent, consent_at, public_url, leave_pending,
			listed, listed_at, share_accounts, share_online, share_voice, share_streams
			FROM dogan_link`).
		Scan(&l.Seed, &url, &id, &l.CodeHash, &consent, &l.ConsentAt, &public, &l.LeavePending, &l.Listed, &l.ListedAt,
			&l.Share.Accounts, &l.Share.Online, &l.Share.Voice, &l.Share.Streams); err != nil {
		return DoganLink{}, fmt.Errorf("dogan link: %w", err)
	}
	l.URL, l.ServerID, l.Consent, l.PublicURL = deref(url), deref(id), deref(consent), deref(public)
	return l, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// SetDoganConsent records the owner's decision.
//   - by: owner's account; nil: palaverd.env
//   - text: consent text version
//   - publicURL: client address, kept when agreeing
//   - declining while linked: link marked for leaving (DoganLeft)
func (s *Store) SetDoganConsent(ctx context.Context, agreed bool, by *int64, text int, publicURL string) error {
	consent := DoganDeclined
	if agreed {
		consent = DoganAgreed
	}
	if _, err := s.pool.Exec(ctx, `UPDATE dogan_link SET consent = $1, consent_at = now(), consent_by = $2, consent_text = $3,
			public_url = CASE WHEN $4 <> '' THEN $4 ELSE public_url END,
			leave_pending = leave_pending OR ($1 = 'declined' AND server_id IS NOT NULL),
			listed = listed AND $1 = 'agreed'`,
		consent, by, text, publicURL); err != nil {
		return fmt.Errorf("save dogan consent: %w", err)
	}
	return nil
}

// ErrDoganNotAgreed is returned when listing is asked for without the consent to Dogan.
var ErrDoganNotAgreed = errors.New("dogan not agreed")

// SetDoganListed records the owner's choice about the public outpost list
// (text: listing text version). ErrDoganNotAgreed without consent.
func (s *Store) SetDoganListed(ctx context.Context, listed bool, by int64, text int) error {
	tag, err := s.pool.Exec(ctx, `UPDATE dogan_link SET listed = $1, listed_at = now(), listed_by = $2, listed_text = $3
		WHERE NOT $1 OR consent = 'agreed'`, listed, by, text)
	if err != nil {
		return fmt.Errorf("save dogan listing: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrDoganNotAgreed
	}
	return nil
}

// SetDoganShare records which counts the owner releases.
func (s *Store) SetDoganShare(ctx context.Context, share DoganShare) error {
	if _, err := s.pool.Exec(ctx, `UPDATE dogan_link SET share_online = $1, share_voice = $2, share_streams = $3,
		share_accounts = $4`, share.Online, share.Voice, share.Streams, share.Accounts); err != nil {
		return fmt.Errorf("save dogan share: %w", err)
	}
	return nil
}

// SetDoganRegistration records a registration without a code.
func (s *Store) SetDoganRegistration(ctx context.Context, url, serverID string) error {
	if _, err := s.pool.Exec(ctx, `UPDATE dogan_link SET dogan_url = $1, server_id = $2, enrolled_at = now()`,
		url, serverID); err != nil {
		return fmt.Errorf("save dogan registration: %w", err)
	}
	return nil
}

// DoganLeft records that Dogan deleted this server: link cut, key replaced
// by newSeed.
func (s *Store) DoganLeft(ctx context.Context, newSeed []byte) error {
	if _, err := s.pool.Exec(ctx, `UPDATE dogan_link SET server_id = NULL, dogan_url = NULL, enrolled_at = NULL,
			leave_pending = false, signing_seed = $1`, newSeed); err != nil {
		return fmt.Errorf("save dogan leave: %w", err)
	}
	return nil
}

// DoganForgotten records that Dogan no longer knows this server: link cut,
// key and consent kept.
func (s *Store) DoganForgotten(ctx context.Context) error {
	if _, err := s.pool.Exec(ctx, `UPDATE dogan_link SET server_id = NULL, enrolled_at = NULL`); err != nil {
		return fmt.Errorf("save dogan unlink: %w", err)
	}
	return nil
}

// ServerOwner returns the owner's account ID, storing the oldest admin
// account if none is set; 0 without admins.
func (s *Store) ServerOwner(ctx context.Context) (int64, error) {
	var id *int64
	if err := s.pool.QueryRow(ctx, `SELECT owner_id FROM server_profile`).Scan(&id); err != nil {
		return 0, fmt.Errorf("server owner: %w", err)
	}
	if id != nil {
		return *id, nil
	}
	var owner int64
	err := s.pool.QueryRow(ctx, `UPDATE server_profile SET owner_id = (
			SELECT u.id FROM users u
			JOIN user_roles ur ON ur.user_id = u.id
			JOIN roles r ON r.id = ur.role_id
			WHERE r.permissions & $1 <> 0
			  AND u.approved_at IS NOT NULL AND u.banned_at IS NULL AND NOT u.bot
			ORDER BY u.created_at, u.id LIMIT 1)
		WHERE owner_id IS NULL
		RETURNING COALESCE(owner_id, 0)`, int64(perm.Admin)).Scan(&owner)
	if err != nil {
		return 0, fmt.Errorf("server owner: %w", err)
	}
	return owner, nil
}

// SetServerOwner makes the account with this user name the owner.
func (s *Store) SetServerOwner(ctx context.Context, username string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `UPDATE server_profile SET owner_id = u.id FROM users u WHERE lower(u.username) = lower($1)
		RETURNING u.id`, username).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("set server owner: %w", err)
	}
	return id, nil
}

// SetDoganEnrollment records a successful enrollment.
func (s *Store) SetDoganEnrollment(ctx context.Context, url, serverID string, codeHash []byte) error {
	if _, err := s.pool.Exec(ctx, `UPDATE dogan_link SET dogan_url = $1, server_id = $2, code_hash = $3, enrolled_at = now()`,
		url, serverID, codeHash); err != nil {
		return fmt.Errorf("save dogan enrollment: %w", err)
	}
	return nil
}

// DoganFigures are database counts for Dogan's heartbeat; no names or
// content.
type DoganFigures struct {
	Accounts         int64
	AccountsPending  int64
	Messages24h      int64
	AttachmentsBytes int64
	VoiceChannels    int64
	DBSizeBytes      int64
	// SchemaVersion: newest migration number (0023_… → 23).
	SchemaVersion *int64
	// DBLatency: duration of a trivial query.
	DBLatency time.Duration
}

// DoganFigures collects DoganFigures.
func (s *Store) DoganFigures(ctx context.Context) (DoganFigures, error) {
	var f DoganFigures
	start := time.Now()
	var one int
	if err := s.pool.QueryRow(ctx, `SELECT 1`).Scan(&one); err != nil {
		return f, fmt.Errorf("ping: %w", err)
	}
	f.DBLatency = time.Since(start)
	var last string
	err := s.pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM users),
		       (SELECT count(*) FROM users WHERE approved_at IS NULL),
		       (SELECT count(*) FROM messages WHERE created_at > now() - interval '24 hours'),
		       (SELECT coalesce(sum(size), 0) FROM attachments),
		       (SELECT count(*) FROM channels WHERE kind = 'voice'),
		       pg_database_size(current_database()),
		       coalesce((SELECT name FROM schema_migrations ORDER BY name DESC LIMIT 1), '')`).
		Scan(&f.Accounts, &f.AccountsPending, &f.Messages24h, &f.AttachmentsBytes, &f.VoiceChannels, &f.DBSizeBytes, &last)
	if err != nil {
		return f, fmt.Errorf("dogan figures: %w", err)
	}
	if n, err := strconv.ParseInt(strings.SplitN(last, "_", 2)[0], 10, 64); err == nil {
		f.SchemaVersion = &n
	}
	return f, nil
}
