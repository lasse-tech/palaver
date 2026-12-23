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

// Register creates a user with keys from an invite, assigns the invite's
// role and bot flag, and consumes one invite use, in one transaction.
func (s *Store) Register(ctx context.Context, inviteHash []byte, username, displayName, passwordHash, privacyURL string, keys Keys) (User, error) {
	var u User
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var roleID int64
		var bot bool
		err := tx.QueryRow(ctx, `
			SELECT i.role_id, i.bot FROM invites i
			WHERE i.code_hash = $1 AND i.uses < i.max_uses AND i.expires_at > now() AND `+inviteAuthority+`
			FOR UPDATE OF i`, inviteHash).Scan(&roleID, &bot)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInviteInvalid
		}
		if err != nil {
			return fmt.Errorf("look up invite: %w", err)
		}

		u, err = insertUser(ctx, tx, username, displayName, passwordHash, privacyURL, true)
		if err != nil {
			return err
		}
		if err := setKeys(ctx, tx, u.ID, passwordHash, keys); err != nil {
			return err
		}
		if bot {
			if _, err := tx.Exec(ctx, `UPDATE users SET bot = true WHERE id = $1`, u.ID); err != nil {
				return fmt.Errorf("mark bot: %w", err)
			}
			u.Bot = true
		}

		if _, err := tx.Exec(ctx, `INSERT INTO user_roles (user_id, role_id) VALUES ($1, $2)`, u.ID, roleID); err != nil {
			return fmt.Errorf("assign role: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE invites SET uses = uses + 1 WHERE code_hash = $1`, inviteHash); err != nil {
			return fmt.Errorf("consume invite: %w", err)
		}
		return nil
	})
	return u, err
}

// MaxPendingAccounts bounds the accounts waiting for an admin: with open
// registration, sign-ups would otherwise reserve names without end.
const MaxPendingAccounts = 50

// RegisterPending creates a user with keys, without invite and role,
// awaiting ApproveUser. ErrTooManyPending beyond MaxPendingAccounts.
func (s *Store) RegisterPending(ctx context.Context, username, displayName, passwordHash, privacyURL string, keys Keys) (User, error) {
	var u User
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// One pending registration at a time, so the count holds.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1, 0)`, pendingLock); err != nil {
			return fmt.Errorf("lock pending accounts: %w", err)
		}
		var waiting int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM users WHERE approved_at IS NULL`).Scan(&waiting); err != nil {
			return fmt.Errorf("count pending accounts: %w", err)
		}
		if waiting >= MaxPendingAccounts {
			return ErrTooManyPending
		}
		var err error
		u, err = insertUser(ctx, tx, username, displayName, passwordHash, privacyURL, false)
		if err != nil {
			return err
		}
		return setKeys(ctx, tx, u.ID, passwordHash, keys)
	})
	return u, err
}

// CheckRegistration pre-checks a registration: ErrInviteInvalid (nil hash:
// no invite), ErrUsernameTaken, ErrDisplayNameTaken.
func (s *Store) CheckRegistration(ctx context.Context, inviteHash []byte, username, displayName string) error {
	var inviteOK, taken, nameTaken bool
	err := s.pool.QueryRow(ctx, `
		SELECT $1::bytea IS NULL OR `+usableInvite+`,
		       EXISTS (SELECT 1 FROM users WHERE lower(username) = lower($2)),
		       EXISTS (SELECT 1 FROM users WHERE lower(display_name) = lower($3))`,
		inviteHash, username, displayName).Scan(&inviteOK, &taken, &nameTaken)
	switch {
	case err != nil:
		return fmt.Errorf("check registration: %w", err)
	case !inviteOK:
		return ErrInviteInvalid
	case taken:
		return ErrUsernameTaken
	case nameTaken:
		return ErrDisplayNameTaken
	}
	return nil
}

// FreeUsername returns the first unused candidate, case ignored;
// ErrNotFound if all are taken.
func (s *Store) FreeUsername(ctx context.Context, candidates []string) (string, error) {
	var name string
	err := s.pool.QueryRow(ctx, `
		SELECT c FROM unnest($1::text[]) WITH ORDINALITY AS t (c, i)
		WHERE NOT EXISTS (SELECT 1 FROM users WHERE lower(username) = lower(c))
		ORDER BY i LIMIT 1`, candidates).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("free username: %w", err)
	}
	return name, nil
}

// insertUser creates the account; privacyURL is the privacy policy accepted
// at sign-up ("": none asked for).
func insertUser(ctx context.Context, q querier, username, displayName, passwordHash, privacyURL string, approved bool) (User, error) {
	var u User
	err := q.QueryRow(ctx, `
		INSERT INTO users AS u (username, display_name, password_hash, approved_at, privacy_accepted_at, privacy_url)
		VALUES ($1, $2, $3, CASE WHEN $4::boolean THEN now() END,
		        CASE WHEN $5::text <> '' THEN now() END, NULLIF($5::text, ''))
		RETURNING `+userColumns,
		username, displayName, passwordHash, approved, privacyURL).Scan(u.fields()...)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == uniqueViolation {
		return User{}, ErrUsernameTaken
	}
	if err != nil {
		return User{}, fmt.Errorf("insert user: %w", err)
	}
	return u, nil
}

// Credentials returns the user and password hash for a username
// (case-insensitive).
func (s *Store) Credentials(ctx context.Context, username string) (User, string, error) {
	var u User
	var hash string
	err := s.pool.QueryRow(ctx, `
		SELECT `+userColumns+`, u.password_hash
		FROM users u
		WHERE lower(u.username) = lower($1)`, username).
		Scan(append(u.fields(), &hash)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, "", ErrNotFound
	}
	if err != nil {
		return User{}, "", fmt.Errorf("look up user: %w", err)
	}
	return u, hash, nil
}

// CountUsers returns the number of accounts, bots and pending included.
func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n); err != nil {
		return 0, fmt.Errorf("count users: %w", err)
	}
	return n, nil
}

// CreateInvite stores a new invite. createdBy nil: command line; bot: accounts
// become bots.
func (s *Store) CreateInvite(ctx context.Context, codeHash []byte, roleID int64, createdBy *int64, maxUses int, expiresAt time.Time, bot bool) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO invites (code_hash, role_id, created_by, max_uses, expires_at, bot)
		VALUES ($1, $2, $3, $4, $5, $6)`, codeHash, roleID, createdBy, maxUses, expiresAt, bot)
	if err != nil {
		return fmt.Errorf("insert invite: %w", err)
	}
	return nil
}

// SetLastChannel remembers the channel a user had open last.
func (s *Store) SetLastChannel(ctx context.Context, userID, channelID int64) error {
	if _, err := s.pool.Exec(ctx, `UPDATE users SET last_channel_id = $2 WHERE id = $1`, userID, channelID); err != nil {
		return fmt.Errorf("set last channel: %w", err)
	}
	return nil
}

// SetBotStatusText sets a bot account's status line; "" clears it.
// ErrNotFound if there is no such bot.
func (s *Store) SetBotStatusText(ctx context.Context, userID int64, text string) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `
		UPDATE users u SET status_text = $2 WHERE u.id = $1 AND u.bot
		RETURNING `+userColumns, userID, text).Scan(u.fields()...)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, ErrNotFound
	}
	if err != nil {
		return u, fmt.Errorf("set bot status text: %w", err)
	}
	return u, nil
}

// SetHideTitle hides or shows the account's title.
func (s *Store) SetHideTitle(ctx context.Context, userID int64, hide bool) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `
		UPDATE users u SET hide_title = $2 WHERE u.id = $1
		RETURNING `+userColumns, userID, hide).Scan(u.fields()...)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, ErrNotFound
	}
	if err != nil {
		return u, fmt.Errorf("set hide title: %w", err)
	}
	return u, nil
}

// SetTitle sets the title an admin gives an account; "" clears it.
func (s *Store) SetTitle(ctx context.Context, userID int64, title string) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `
		UPDATE users u SET title = $2 WHERE u.id = $1
		RETURNING `+userColumns, userID, title).Scan(u.fields()...)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, ErrNotFound
	}
	if err != nil {
		return u, fmt.Errorf("set title: %w", err)
	}
	return u, nil
}

// SetStatusText sets an account's own status line; "" clears it. expires:
// when it clears itself (ClearExpiredStatusTexts); nil: it stays.
func (s *Store) SetStatusText(ctx context.Context, userID int64, text string, expires *time.Time) error {
	if text == "" {
		expires = nil
	}
	if _, err := s.pool.Exec(ctx, `UPDATE users SET status_text = $2, status_text_expires_at = $3 WHERE id = $1`,
		userID, text, expires); err != nil {
		return fmt.Errorf("set status text: %w", err)
	}
	return nil
}

// ClearExpiredStatusTexts clears the status lines whose time is up; whether
// any admitted account's changed.
func (s *Store) ClearExpiredStatusTexts(ctx context.Context) (bool, error) {
	var changed bool
	err := s.pool.QueryRow(ctx, `
		WITH cleared AS (
			UPDATE users SET status_text = '', status_text_expires_at = NULL
			WHERE status_text_expires_at <= now()
			RETURNING approved_at)
		SELECT EXISTS (SELECT 1 FROM cleared WHERE approved_at IS NOT NULL)`).Scan(&changed)
	if err != nil {
		return false, fmt.Errorf("clear expired status texts: %w", err)
	}
	return changed, nil
}

// DisplayNames lists the display names of all other accounts and of current guests.
func (s *Store) DisplayNames(ctx context.Context, except int64) ([]string, error) {
	return displayNames(ctx, s.pool, except)
}

func displayNames(ctx context.Context, q interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}, except int64) ([]string, error) {
	rows, err := q.Query(ctx, `
		SELECT display_name FROM users WHERE id <> $1
		UNION ALL SELECT display_name FROM guest_sessions WHERE expires_at > now()`, except)
	if err != nil {
		return nil, fmt.Errorf("list display names: %w", err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("list display names: %w", err)
	}
	return names, nil
}

// SetDisplayName renames an account; ErrDisplayNameTaken if another account
// has the name, case ignored.
func (s *Store) SetDisplayName(ctx context.Context, userID int64, name string) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `
		UPDATE users u SET display_name = $2
		WHERE u.id = $1 AND NOT EXISTS (SELECT 1 FROM users o WHERE lower(o.display_name) = lower($2) AND o.id <> $1)
		  AND NOT EXISTS (SELECT 1 FROM guest_sessions g WHERE lower(g.display_name) = lower($2) AND g.expires_at > now())
		RETURNING `+userColumns, userID, name).Scan(u.fields()...)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, ErrDisplayNameTaken
	}
	if err != nil {
		return u, fmt.Errorf("set display name: %w", err)
	}
	return u, nil
}

// PendingUsers lists accounts waiting for an admin, oldest first.
func (s *Store) PendingUsers(ctx context.Context) ([]User, error) {
	return s.users(ctx, `u.approved_at IS NULL ORDER BY u.created_at, u.id`)
}

// Members lists all admitted, unbanned accounts by display name.
func (s *Store) Members(ctx context.Context) ([]User, error) {
	return s.users(ctx, `u.approved_at IS NOT NULL AND u.banned_at IS NULL ORDER BY lower(u.display_name), u.id`)
}

// users selects users row u matching a fixed WHERE clause (with ORDER BY);
// where is SQL, so only literals, never request data.
func (s *Store) users(ctx context.Context, where string) ([]User, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+userColumns+` FROM users u WHERE `+where)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()
	users := []User{}
	for rows.Next() {
		var u User
		if err := rows.Scan(u.fields()...); err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	return users, nil
}

// ApproveUser admits a pending account and gives it the role roleID.
func (s *Store) ApproveUser(ctx context.Context, userID, roleID int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE users SET approved_at = now() WHERE id = $1 AND approved_at IS NULL`, userID)
		if err != nil {
			return fmt.Errorf("approve user: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if _, err := tx.Exec(ctx, `INSERT INTO user_roles (user_id, role_id) VALUES ($1, $2)`, userID, roleID); err != nil {
			return fmt.Errorf("assign role: %w", err)
		}
		return nil
	})
}

// DeleteOldPending deletes the accounts still waiting for an admin days after
// signing up and returns their IDs.
func (s *Store) DeleteOldPending(ctx context.Context, days int) ([]int64, error) {
	rows, err := s.pool.Query(ctx, `
		DELETE FROM users WHERE approved_at IS NULL AND created_at < now() - make_interval(days => $1)
		RETURNING id`, days)
	if err != nil {
		return nil, fmt.Errorf("delete old pending accounts: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, fmt.Errorf("delete old pending accounts: %w", err)
	}
	return ids, nil
}

// RejectUser deletes a pending account.
func (s *Store) RejectUser(ctx context.Context, userID int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM users WHERE id = $1 AND approved_at IS NULL`, userID)
	if err != nil {
		return fmt.Errorf("reject user: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
