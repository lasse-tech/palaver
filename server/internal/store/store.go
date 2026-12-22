// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package store holds all database queries of the app server.
package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Errors returned by Store methods.
var (
	ErrNotFound      = errors.New("not found")
	ErrUsernameTaken = errors.New("username taken")
	// ErrDisplayNameTaken: display name in use, case ignored.
	ErrDisplayNameTaken = errors.New("display name taken")
	ErrInviteInvalid    = errors.New("invite invalid, expired or used up")
	ErrLanding          = errors.New("the landing channel cannot be deleted")
	// ErrTooManyPending: MaxPendingAccounts accounts already wait for an admin.
	ErrTooManyPending = errors.New("too many accounts waiting for approval")
)

// uniqueViolation is the PostgreSQL SQLSTATE for unique_violation.
const uniqueViolation = "23505"

// Store wraps the connection pool.
type Store struct {
	pool *pgxpool.Pool
}

// New returns a Store backed by pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// User is an account as exposed by the API.
type User struct {
	ID          int64     `json:"id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	CreatedAt   time.Time `json:"created_at"`
	// AvatarVersion changes with every new profile picture; nil means none.
	AvatarVersion *int64 `json:"avatar_version"`
	// Pending: registered without invite, awaiting admin approval.
	Pending bool `json:"pending"`
	// LastChannelID: last open text channel; nil: none.
	LastChannelID *int64 `json:"last_channel_id"`
	// Banned: sign-in blocked.
	Banned bool `json:"banned"`
	// StatusText: own status line; empty: none.
	StatusText string `json:"status_text"`
	// StatusTextExpiresAt: when the status line clears itself; nil: it stays.
	StatusTextExpiresAt *time.Time `json:"status_text_expires_at"`
	// Bot: created via bot invite.
	Bot bool `json:"bot"`
	// Title: given by an admin, shown next to the name; empty: none.
	Title string `json:"title"`
	// RoleTitle: name of the highest role shown as a title; empty: none.
	RoleTitle string `json:"role_title"`
	// HideTitle: the account hides its title.
	HideTitle bool `json:"hide_title"`
}

// fields are the scan targets matching userColumns.
func (u *User) fields() []any {
	return []any{&u.ID, &u.Username, &u.DisplayName, &u.CreatedAt, &u.AvatarVersion, &u.Pending, &u.LastChannelID, &u.Banned, &u.StatusText, &u.StatusTextExpiresAt, &u.Bot, &u.Title, &u.RoleTitle, &u.HideTitle}
}

// avatarVersion is the SQL expression for User.AvatarVersion of users row u.
const avatarVersion = `(SELECT (extract(epoch FROM a.updated_at) * 1000)::bigint
		FROM avatars a WHERE a.user_id = u.id)`

// roleTitle is the SQL expression for User.RoleTitle of users row u.
const roleTitle = `coalesce((SELECT r.name FROM user_roles ur JOIN roles r ON r.id = ur.role_id
		WHERE ur.user_id = u.id AND r.title ORDER BY r.position DESC, r.id LIMIT 1), '')`

// userColumns selects a User from users row u, in the order of User.fields.
const userColumns = `u.id, u.username, u.display_name, u.created_at, ` + avatarVersion + `,
		u.approved_at IS NULL, u.last_channel_id, u.banned_at IS NOT NULL, u.status_text, u.status_text_expires_at, u.bot, u.title, ` + roleTitle + `, u.hide_title`

// querier is a pool or a transaction.
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}
