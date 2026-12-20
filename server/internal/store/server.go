// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"fmt"
	"time"
)

// ServerStats are server and database figures for the server details view.
type ServerStats struct {
	DatabaseVersion string     `json:"database_version"`
	LastMigration   string     `json:"last_migration"`
	MigratedAt      *time.Time `json:"migrated_at"`
	Users           int64      `json:"users"`
	TextChannels    int64      `json:"text_channels"`
	VoiceChannels   int64      `json:"voice_channels"`
	ActiveSessions  int64      `json:"active_sessions"`
	PendingUsers    int64      `json:"pending_users"`
	IconVersion     *int64     `json:"icon_version"`
}

// Stats collects ServerStats in one query.
func (s *Store) Stats(ctx context.Context) (ServerStats, error) {
	var st ServerStats
	err := s.pool.QueryRow(ctx, `
		SELECT current_setting('server_version'),
		       coalesce((SELECT name FROM schema_migrations ORDER BY name DESC LIMIT 1), ''),
		       (SELECT applied_at FROM schema_migrations ORDER BY name DESC LIMIT 1),
		       (SELECT count(*) FROM users),
		       (SELECT count(*) FROM channels WHERE kind = 'text' AND NOT direct),
		       (SELECT count(*) FROM channels WHERE kind = 'voice'),
		       (SELECT count(*) FROM sessions WHERE expires_at > now()),
		       (SELECT count(*) FROM users WHERE approved_at IS NULL),
		       (SELECT (extract(epoch FROM updated_at) * 1000)::bigint FROM server_icon)`).
		Scan(&st.DatabaseVersion, &st.LastMigration, &st.MigratedAt, &st.Users,
			&st.TextChannels, &st.VoiceChannels, &st.ActiveSessions, &st.PendingUsers, &st.IconVersion)
	if err != nil {
		return ServerStats{}, fmt.Errorf("server stats: %w", err)
	}
	return st, nil
}

// ServerName returns the server's name.
func (s *Store) ServerName(ctx context.Context) (string, error) {
	var name string
	if err := s.pool.QueryRow(ctx, `SELECT name FROM server_profile`).Scan(&name); err != nil {
		return "", fmt.Errorf("server name: %w", err)
	}
	return name, nil
}

// AFK is the idle voice channel (nil: none) and the idle time in minutes
// (15 to 60).
type AFK struct {
	ChannelID *int64 `json:"channel_id"`
	Minutes   int    `json:"minutes"`
}

// AFK returns the server's AFK setting.
func (s *Store) AFK(ctx context.Context) (AFK, error) {
	var a AFK
	if err := s.pool.QueryRow(ctx, `SELECT afk_channel_id, afk_minutes FROM server_profile`).
		Scan(&a.ChannelID, &a.Minutes); err != nil {
		return AFK{}, fmt.Errorf("afk: %w", err)
	}
	return a, nil
}

// SetAFK changes the server's AFK setting; unvalidated.
func (s *Store) SetAFK(ctx context.Context, a AFK) error {
	if _, err := s.pool.Exec(ctx, `UPDATE server_profile SET afk_channel_id = $1, afk_minutes = $2`,
		a.ChannelID, a.Minutes); err != nil {
		return fmt.Errorf("set afk: %w", err)
	}
	return nil
}

// HeaderTemplates are the sidebar head templates; first: default. Stored
// values (migration 0020): never rename.
var HeaderTemplates = []string{"calm", "fibonacci", "seal", "switcher", "watermark"}

// HeaderTemplate returns the server's sidebar head template.
func (s *Store) HeaderTemplate(ctx context.Context) (string, error) {
	var t string
	if err := s.pool.QueryRow(ctx, `SELECT header_template FROM server_profile`).Scan(&t); err != nil {
		return "", fmt.Errorf("header template: %w", err)
	}
	return t, nil
}

// SetHeaderTemplate changes the sidebar head template; unvalidated.
func (s *Store) SetHeaderTemplate(ctx context.Context, t string) error {
	if _, err := s.pool.Exec(ctx, `UPDATE server_profile SET header_template = $1`, t); err != nil {
		return fmt.Errorf("set header template: %w", err)
	}
	return nil
}

// SetServerName changes the server's name.
func (s *Store) SetServerName(ctx context.Context, name string) error {
	if _, err := s.pool.Exec(ctx, `UPDATE server_profile SET name = $1`, name); err != nil {
		return fmt.Errorf("set server name: %w", err)
	}
	return nil
}

// ServerSubtitle returns the line under the server's name; empty: none.
func (s *Store) ServerSubtitle(ctx context.Context) (string, error) {
	var subtitle string
	if err := s.pool.QueryRow(ctx, `SELECT subtitle FROM server_profile`).Scan(&subtitle); err != nil {
		return "", fmt.Errorf("server subtitle: %w", err)
	}
	return subtitle, nil
}

// SetServerSubtitle changes the line under the server's name; unvalidated.
func (s *Store) SetServerSubtitle(ctx context.Context, subtitle string) error {
	if _, err := s.pool.Exec(ctx, `UPDATE server_profile SET subtitle = $1`, subtitle); err != nil {
		return fmt.Errorf("set server subtitle: %w", err)
	}
	return nil
}
