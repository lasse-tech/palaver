// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/lasse-tech/palaver/server/internal/perm"
)

// ErrNoDirectPeer means the other account is unknown, pending or banned.
var ErrNoDirectPeer = errors.New("no such direct-message partner")

// DirectPeer is the other member of a direct-message channel (the user
// themselves in their own one).
type DirectPeer struct {
	ID            int64  `json:"id"`
	DisplayName   string `json:"display_name"`
	AvatarVersion *int64 `json:"avatar_version"`
}

// directPerms are a member's permissions in a direct-message channel: read
// always; write and attach if the role grants them and the peer is active;
// calls (connect, speak, camera, screen share as the role grants) with an
// active peer, never in one's own. Never admin.
func directPerms(base perm.Set, peerActive, pair bool) perm.Set {
	p := perm.ViewChannel
	if !peerActive {
		return p
	}
	// Has, not &: an admin's role holds only the admin bit.
	grant := func(flags ...perm.Set) {
		for _, f := range flags {
			if base.Has(f) {
				p |= f
			}
		}
	}
	if base.Has(perm.SendMessages) {
		grant(perm.SendMessages, perm.AttachFiles)
	}
	if pair && base.Has(perm.Connect) {
		grant(perm.Connect, perm.Speak, perm.Camera, perm.ScreenShare)
	}
	return p
}

// DirectPair returns the two members of a direct-message channel (0: removed
// account); ErrNotFound if it is none.
func (s *Store) DirectPair(ctx context.Context, channelID int64) (a, b int64, err error) {
	var pa, pb *int64
	err = s.pool.QueryRow(ctx, `SELECT user_a, user_b FROM direct_channels WHERE channel_id = $1`, channelID).
		Scan(&pa, &pb)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, ErrNotFound
	}
	if err != nil {
		return 0, 0, fmt.Errorf("look up direct channel: %w", err)
	}
	if pa != nil {
		a = *pa
	}
	if pb != nil {
		b = *pb
	}
	return a, b, nil
}

// OpenDirect returns or creates (created) the direct-message channel of two
// accounts, or of one with itself (peerID == userID). ErrNoDirectPeer unless
// the peer is admitted and not banned.
func (s *Store) OpenDirect(ctx context.Context, userID, peerID int64) (c Channel, created bool, err error) {
	var ok bool
	err = s.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM users WHERE id = $1 AND approved_at IS NOT NULL AND banned_at IS NULL)`,
		peerID).Scan(&ok)
	if err != nil {
		return Channel{}, false, fmt.Errorf("look up direct peer: %w", err)
	}
	if !ok {
		return Channel{}, false, ErrNoDirectPeer
	}
	a, b := min(userID, peerID), max(userID, peerID)
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Serializes concurrent opens of the same pair.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('direct:' || $1::bigint || ':' || $2::bigint, 0))`,
			a, b); err != nil {
			return fmt.Errorf("lock direct pair: %w", err)
		}
		err := tx.QueryRow(ctx, `
			SELECT `+prefixed("c", channelColumns)+` FROM direct_channels d JOIN channels c ON c.id = d.channel_id
			WHERE d.user_a = $1 AND d.user_b = $2`, a, b).
			Scan(&c.ID, &c.Kind, &c.Name, &c.Position, &c.Landing, &c.Direct, &c.UserLimit)
		if err == nil {
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("look up direct channel: %w", err)
		}
		// Placeholder name; not shown.
		if err := tx.QueryRow(ctx, `
			INSERT INTO channels (kind, name, direct) VALUES ('text', 'direct', true)
			RETURNING `+channelColumns).
			Scan(&c.ID, &c.Kind, &c.Name, &c.Position, &c.Landing, &c.Direct, &c.UserLimit); err != nil {
			return fmt.Errorf("insert direct channel: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO direct_channels (channel_id, user_a, user_b) VALUES ($1, $2, $3)`,
			c.ID, a, b); err != nil {
			return fmt.Errorf("insert direct members: %w", err)
		}
		created = true
		return nil
	})
	if err != nil {
		return Channel{}, false, err
	}
	return c, created, nil
}

// DirectPeers returns, per direct-message channel of the user, the other
// member (nil if that account was removed).
func (s *Store) DirectPeers(ctx context.Context, userID int64) (map[int64]*DirectPeer, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT d.channel_id, u.id, u.display_name, `+avatarVersion+`
		FROM direct_channels d
		LEFT JOIN users u ON u.id = CASE WHEN d.user_a = $1 THEN d.user_b ELSE d.user_a END
		WHERE $1 IN (d.user_a, d.user_b)`, userID)
	if err != nil {
		return nil, fmt.Errorf("list direct peers: %w", err)
	}
	defer rows.Close()
	out := map[int64]*DirectPeer{}
	for rows.Next() {
		var channelID int64
		var id *int64
		var name *string
		var avatar *int64
		if err := rows.Scan(&channelID, &id, &name, &avatar); err != nil {
			return nil, fmt.Errorf("scan direct peer: %w", err)
		}
		if id != nil && name != nil {
			out[channelID] = &DirectPeer{ID: *id, DisplayName: *name, AvatarVersion: avatar}
		} else {
			out[channelID] = nil
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list direct peers: %w", err)
	}
	return out, nil
}

// directPermissions adds the user's direct-message channels to a
// ChannelPermissions map.
func (s *Store) directPermissions(ctx context.Context, userID int64, base perm.Set, out map[int64]perm.Set) error {
	rows, err := s.pool.Query(ctx, `
		SELECT d.channel_id, coalesce(p.approved_at IS NOT NULL AND p.banned_at IS NULL, false),
		       d.user_a IS DISTINCT FROM d.user_b
		FROM direct_channels d
		LEFT JOIN users p ON p.id = CASE WHEN d.user_a = $1 THEN d.user_b ELSE d.user_a END
		WHERE $1 IN (d.user_a, d.user_b)`, userID)
	if err != nil {
		return fmt.Errorf("list direct channels: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var active, pair bool
		if err := rows.Scan(&id, &active, &pair); err != nil {
			return fmt.Errorf("scan direct channel: %w", err)
		}
		out[id] = directPerms(base, active, pair)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("list direct channels: %w", err)
	}
	return nil
}

// DirectPeerIDs returns the other accounts that have a direct-message channel
// with userID (their send rights depend on userID being active).
func (s *Store) DirectPeerIDs(ctx context.Context, userID int64) ([]int64, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT CASE WHEN user_a = $1 THEN user_b ELSE user_a END FROM direct_channels
		WHERE $1 IN (user_a, user_b) AND user_a IS NOT NULL AND user_b IS NOT NULL AND user_a <> user_b`, userID)
	if err != nil {
		return nil, fmt.Errorf("list direct peers: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, fmt.Errorf("list direct peers: %w", err)
	}
	return ids, nil
}

// directViewers returns the admitted, unbanned members of a direct-message
// channel, and whether it is one.
func (s *Store) directViewers(ctx context.Context, channelID int64) (map[int64]bool, bool, error) {
	var a, b *int64
	err := s.pool.QueryRow(ctx, `SELECT user_a, user_b FROM direct_channels WHERE channel_id = $1`, channelID).
		Scan(&a, &b)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("look up direct channel: %w", err)
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id FROM users WHERE id IN ($1, $2) AND approved_at IS NOT NULL AND banned_at IS NULL`, a, b)
	if err != nil {
		return nil, true, fmt.Errorf("list direct viewers: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, true, fmt.Errorf("list direct viewers: %w", err)
	}
	out := map[int64]bool{}
	for _, id := range ids {
		out[id] = true
	}
	return out, true, nil
}

// prefixed qualifies each of a comma-separated column list with a table alias.
func prefixed(alias, columns string) string {
	cols := strings.Split(columns, ",")
	for i, col := range cols {
		cols[i] = alias + "." + strings.TrimSpace(col)
	}
	return strings.Join(cols, ", ")
}
