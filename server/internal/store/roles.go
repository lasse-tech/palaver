// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/lasse-tech/palaver/server/internal/perm"
)

// Errors of roles and moderation.
var (
	ErrRoleNameTaken = errors.New("role name taken")
	ErrDefaultRole   = errors.New("the default role cannot be deleted")
	ErrLastAdmin     = errors.New("the server would have no admin left")
)

// foreignKeyViolation is the PostgreSQL SQLSTATE for foreign_key_violation.
const foreignKeyViolation = "23503"

// Role is a named set of permissions members can hold.
type Role struct {
	ID          int64
	Name        string
	Permissions perm.Set
	Position    int
	// IsDefault: role of new members; not deletable.
	IsDefault bool
	// Title: the role's name shown next to its holders' names.
	Title bool
	// Members: number of admitted, unbanned holders.
	Members int
}

// Override is a channel's allow and deny flags for a role.
type Override struct {
	RoleID int64
	Allow  perm.Set
	Deny   perm.Set
}

// Roles lists all roles, highest position first.
func (s *Store) Roles(ctx context.Context) ([]Role, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT r.id, r.name, r.permissions, r.position, r.is_default, r.title,
		       (SELECT count(*) FROM user_roles ur JOIN users u ON u.id = ur.user_id
		        WHERE ur.role_id = r.id AND u.approved_at IS NOT NULL AND u.banned_at IS NULL)
		FROM roles r ORDER BY r.position DESC, r.id`)
	if err != nil {
		return nil, fmt.Errorf("list roles: %w", err)
	}
	defer rows.Close()
	out := []Role{}
	for rows.Next() {
		var r Role
		if err := rows.Scan(&r.ID, &r.Name, &r.Permissions, &r.Position, &r.IsDefault, &r.Title, &r.Members); err != nil {
			return nil, fmt.Errorf("scan role: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list roles: %w", err)
	}
	return out, nil
}

// DefaultRoleID returns the role new members get.
func (s *Store) DefaultRoleID(ctx context.Context) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `SELECT id FROM roles WHERE is_default`).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("look up default role: %w", err)
	}
	return id, nil
}

// CreateRole adds a role.
func (s *Store) CreateRole(ctx context.Context, name string, permissions perm.Set, position int, title bool) (Role, error) {
	r := Role{Name: name, Permissions: permissions, Position: position, Title: title}
	err := s.pool.QueryRow(ctx, `
		INSERT INTO roles (name, permissions, position, title) VALUES ($1, $2, $3, $4) RETURNING id`,
		name, permissions, position, title).Scan(&r.ID)
	if isPgError(err, uniqueViolation) {
		return Role{}, ErrRoleNameTaken
	}
	if err != nil {
		return Role{}, fmt.Errorf("create role: %w", err)
	}
	return r, nil
}

// UpdateRole changes a role's name, permissions, position or title flag (nil: keep).
// ErrLastAdmin if no admin would be left.
func (s *Store) UpdateRole(ctx context.Context, id int64, name *string, permissions *perm.Set, position *int, title *bool) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockAdmins(ctx, tx); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			UPDATE roles SET name = coalesce($2, name), permissions = coalesce($3, permissions),
			                 position = coalesce($4, position), title = coalesce($5, title)
			WHERE id = $1`, id, name, permissions, position, title)
		if isPgError(err, uniqueViolation) {
			return ErrRoleNameTaken
		}
		if err != nil {
			return fmt.Errorf("update role: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if err := dropOrphanInvites(ctx, tx); err != nil {
			return err
		}
		return ensureAdmin(ctx, tx)
	})
}

// DeleteRole removes a role from the server and its members.
// ErrDefaultRole for the default role, ErrLastAdmin for the last admin role.
func (s *Store) DeleteRole(ctx context.Context, id int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockAdmins(ctx, tx); err != nil {
			return err
		}
		var isDefault bool
		err := tx.QueryRow(ctx, `DELETE FROM roles WHERE id = $1 RETURNING is_default`, id).Scan(&isDefault)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("delete role: %w", err)
		}
		if isDefault {
			return ErrDefaultRole
		}
		if err := dropOrphanInvites(ctx, tx); err != nil {
			return err
		}
		return ensureAdmin(ctx, tx)
	})
}

// SetUserRoles replaces the roles of an admitted account. ErrNotFound for
// unknown role IDs, ErrLastAdmin if no admin would be left.
func (s *Store) SetUserRoles(ctx context.Context, userID int64, roleIDs []int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockAdmins(ctx, tx); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM users WHERE id = $1 AND approved_at IS NOT NULL)`,
			userID).Scan(&exists); err != nil {
			return fmt.Errorf("look up user: %w", err)
		}
		if !exists {
			return ErrNotFound
		}
		if _, err := tx.Exec(ctx, `DELETE FROM user_roles WHERE user_id = $1`, userID); err != nil {
			return fmt.Errorf("clear roles: %w", err)
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO user_roles (user_id, role_id) SELECT $1, id FROM roles WHERE id = ANY($2)`,
			userID, roleIDs)
		if err != nil {
			return fmt.Errorf("assign roles: %w", err)
		}
		if int(tag.RowsAffected()) != countUnique(roleIDs) {
			return ErrNotFound
		}
		if err := dropOrphanInvites(ctx, tx); err != nil {
			return err
		}
		return ensureAdmin(ctx, tx)
	})
}

// GrantRole gives an admitted account one more role by name; it keeps its
// other roles. Returns the account's and the role's IDs; ErrNotFound for an
// unknown or not admitted account or an unknown role.
func (s *Store) GrantRole(ctx context.Context, username, role string) (int64, int64, error) {
	var userID, roleID int64
	err := s.pool.QueryRow(ctx, `
		WITH target AS (
			SELECT u.id AS user_id, r.id AS role_id FROM users u, roles r
			WHERE lower(u.username) = lower($1) AND u.approved_at IS NOT NULL AND r.name = $2
		), granted AS (
			INSERT INTO user_roles (user_id, role_id) SELECT user_id, role_id FROM target ON CONFLICT DO NOTHING
		)
		SELECT user_id, role_id FROM target`, username, role).Scan(&userID, &roleID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, ErrNotFound
	}
	if err != nil {
		return 0, 0, fmt.Errorf("grant role: %w", err)
	}
	return userID, roleID, nil
}

// UserRoles returns the role IDs of every account that holds any.
func (s *Store) UserRoles(ctx context.Context) (map[int64][]int64, error) {
	rows, err := s.pool.Query(ctx, `SELECT user_id, role_id FROM user_roles ORDER BY role_id`)
	if err != nil {
		return nil, fmt.Errorf("list user roles: %w", err)
	}
	defer rows.Close()
	out := map[int64][]int64{}
	for rows.Next() {
		var u, r int64
		if err := rows.Scan(&u, &r); err != nil {
			return nil, fmt.Errorf("scan user role: %w", err)
		}
		out[u] = append(out[u], r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list user roles: %w", err)
	}
	return out, nil
}

// RoleTitles maps each account to the name of its highest role shown as a title.
func (s *Store) RoleTitles(ctx context.Context) (map[int64]string, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT DISTINCT ON (ur.user_id) ur.user_id, r.name
		FROM user_roles ur JOIN roles r ON r.id = ur.role_id
		WHERE r.title ORDER BY ur.user_id, r.position DESC, r.id`)
	if err != nil {
		return nil, fmt.Errorf("list role titles: %w", err)
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var u int64
		var name string
		if err := rows.Scan(&u, &name); err != nil {
			return nil, fmt.Errorf("scan role title: %w", err)
		}
		out[u] = name
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list role titles: %w", err)
	}
	return out, nil
}

// UserPermissions returns what an account's roles grant (no overrides);
// none for pending or banned accounts.
func (s *Store) UserPermissions(ctx context.Context, userID int64) (perm.Set, error) {
	var p perm.Set
	err := s.pool.QueryRow(ctx, `
		SELECT coalesce(bit_or(r.permissions), 0)
		FROM user_roles ur
		JOIN roles r ON r.id = ur.role_id
		JOIN users u ON u.id = ur.user_id AND u.approved_at IS NOT NULL AND u.banned_at IS NULL
		WHERE ur.user_id = $1`, userID).Scan(&p)
	if err != nil {
		return 0, fmt.Errorf("user permissions: %w", err)
	}
	return p, nil
}

// adminLock is the two-key advisory lock serializing transactions that end
// in ensureAdmin.
const adminLock = 1

// pendingLock serializes registrations without invite (RegisterPending).
const pendingLock = 2

// lockAdmins takes adminLock until the transaction ends.
func lockAdmins(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1, 0)`, adminLock); err != nil {
		return fmt.Errorf("lock admins: %w", err)
	}
	return nil
}

// ensureAdmin returns ErrLastAdmin unless an admitted, unbanned account
// holds a role with the admin flag.
func ensureAdmin(ctx context.Context, tx pgx.Tx) error {
	var ok bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM users u
		               JOIN user_roles ur ON ur.user_id = u.id
		               JOIN roles r ON r.id = ur.role_id
		               WHERE u.approved_at IS NOT NULL AND u.banned_at IS NULL AND r.permissions & $1 != 0)`,
		int64(perm.Admin)).Scan(&ok); err != nil {
		return fmt.Errorf("check admins: %w", err)
	}
	if !ok {
		return ErrLastAdmin
	}
	return nil
}

func isPgError(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}

func countUnique(ids []int64) int {
	m := make(map[int64]bool, len(ids))
	for _, id := range ids {
		m[id] = true
	}
	return len(m)
}

// RoleID returns the ID of the role with the given name.
func (s *Store) RoleID(ctx context.Context, name string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `SELECT id FROM roles WHERE name = $1`, name).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("look up role: %w", err)
	}
	return id, nil
}
