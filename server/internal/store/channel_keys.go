// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// SealedKey is a channel key sealed to one member.
type SealedKey struct {
	Version int    `json:"version"`
	Sealed  []byte `json:"sealed"`
	// SealedBy: who sealed it (nil: deleted account); Signature: theirs over
	// the slot (version 3, nil before), checked by the clients.
	SealedBy  *int64 `json:"sealed_by"`
	Signature []byte `json:"signature"`
}

// Slot is a sealed key for one recipient with its sealer's signature (nil:
// a client before version 3).
type Slot struct {
	Sealed    []byte
	Signature []byte
}

// MyChannelKeys returns the sealed keys of a channel meant for a user.
func (s *Store) MyChannelKeys(ctx context.Context, channelID, userID int64) ([]SealedKey, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT version, sealed, created_by, signature FROM channel_keys
		WHERE channel_id = $1 AND user_id = $2 AND sealed IS NOT NULL ORDER BY version`,
		channelID, userID)
	if err != nil {
		return nil, fmt.Errorf("list channel keys: %w", err)
	}
	keys, err := pgx.CollectRows(rows, pgx.RowToStructByPos[SealedKey])
	if err != nil {
		return nil, fmt.Errorf("list channel keys: %w", err)
	}
	return keys, nil
}

// KeyRecipient is a member who may hold a channel's key.
type KeyRecipient struct {
	UserID    int64  `json:"user_id"`
	PublicKey []byte `json:"public_key"`
	// IdentityBinding: the member's signature over their public key (version
	// 3); nil until their client published it.
	IdentityBinding []byte `json:"identity_binding"`
}

// ChannelKeyVersion returns the newest key version of a channel, 0 if none.
func (s *Store) ChannelKeyVersion(ctx context.Context, channelID int64) (int, error) {
	var v int
	err := s.pool.QueryRow(ctx, `SELECT coalesce(max(version), 0) FROM channel_keys WHERE channel_id = $1`,
		channelID).Scan(&v)
	if err != nil {
		return 0, fmt.Errorf("channel key version: %w", err)
	}
	return v, nil
}

// keyEligible returns the channel's viewers (ChannelViewers) that have keys.
// Shared by MissingKeyRecipients, AddChannelKeys and KeyRotationNeeded.
func (s *Store) keyEligible(ctx context.Context, channelID int64) ([]int64, error) {
	viewers, err := s.ChannelViewers(ctx, channelID)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT id FROM users WHERE id = ANY($1) AND public_key IS NOT NULL`,
		slices.Collect(maps.Keys(viewers)))
	if err != nil {
		return nil, fmt.Errorf("list key holders: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, fmt.Errorf("list key holders: %w", err)
	}
	return ids, nil
}

// MissingKeyRecipients lists the members who may hold the channel's keys
// (keyEligible) but hold no key of the given version.
func (s *Store) MissingKeyRecipients(ctx context.Context, channelID int64, version int) ([]KeyRecipient, error) {
	eligible, err := s.keyEligible(ctx, channelID)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT u.id, u.public_key, u.identity_binding FROM users u
		WHERE u.id = ANY($3)
		  AND NOT EXISTS (SELECT 1 FROM channel_keys k
		                  WHERE k.channel_id = $1 AND k.version = $2 AND k.user_id = u.id AND k.sealed IS NOT NULL)
		ORDER BY u.id`, channelID, version, eligible)
	if err != nil {
		return nil, fmt.Errorf("list key recipients: %w", err)
	}
	recipients, err := pgx.CollectRows(rows, pgx.RowToStructByPos[KeyRecipient])
	if err != nil {
		return nil, fmt.Errorf("list key recipients: %w", err)
	}
	return recipients, nil
}

// SupersedeAfter is how long a member without the newest key waits for
// someone to seal it to them before they may replace it (#171): a creator
// who leaves the others out, or seals them garbage, cannot lock them out.
const SupersedeAfter = 10 * time.Minute

// CanSupersede reports whether a user may create the version after the
// newest without holding it: they hold no usable slot of it (missing or
// dropped) and it is older than SupersedeAfter.
func (s *Store) CanSupersede(ctx context.Context, channelID, userID int64) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, supersedable, channelID, userID, SupersedeAfter).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("check supersede: %w", err)
	}
	return ok, nil
}

// supersedable is CanSupersede's query: $1 channel, $2 user, $3 wait.
const supersedable = `
	WITH newest AS (
		SELECT version, min(created_at) AS since FROM channel_keys
		WHERE channel_id = $1 AND version = (SELECT max(version) FROM channel_keys WHERE channel_id = $1)
		GROUP BY version)
	SELECT coalesce(bool_and(n.since < now() - $3::interval AND NOT EXISTS (
		SELECT 1 FROM channel_keys k
		WHERE k.channel_id = $1 AND k.version = n.version AND k.user_id = $2 AND k.sealed IS NOT NULL)), false)
	FROM newest n`

// AddChannelKeys stores sealed keys of one version.
//   - version 1: any viewer, if the channel has no key yet
//   - existing version: holders of that version only
//   - next version: holders of the current version, or who may supersede
//     it (CanSupersede)
//   - recipients: keyEligible only (ErrNotEligible)
//
// A dropped slot (tombstone) is sealed again in place.
func (s *Store) AddChannelKeys(ctx context.Context, channelID int64, version int, by int64, keys map[int64]Slot) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// One key setup per channel at a time.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, channelID); err != nil {
			return fmt.Errorf("lock channel keys: %w", err)
		}
		// Who may hold keys, read under the lock (a membership change meanwhile still asks for a rotation).
		eligible, err := s.keyEligible(ctx, channelID)
		if err != nil {
			return err
		}
		for userID := range keys {
			if !slices.Contains(eligible, userID) {
				return ErrNotEligible
			}
		}
		var current int
		var holds, holdsCurrent, supersede bool
		err = tx.QueryRow(ctx, `
			SELECT coalesce(max(version), 0),
			       coalesce(bool_or(user_id = $2 AND version = $3 AND sealed IS NOT NULL), false),
			       coalesce(bool_or(user_id = $2 AND sealed IS NOT NULL
			                        AND version = (SELECT max(version) FROM channel_keys WHERE channel_id = $1)), false)
			FROM channel_keys WHERE channel_id = $1`, channelID, by, version).Scan(&current, &holds, &holdsCurrent)
		if err != nil {
			return fmt.Errorf("check channel keys: %w", err)
		}
		if version == current+1 && current > 0 && !holdsCurrent {
			if err := tx.QueryRow(ctx, supersedable, channelID, by, SupersedeAfter).Scan(&supersede); err != nil {
				return fmt.Errorf("check supersede: %w", err)
			}
		}
		switch {
		case current == 0 && version == 1:
			if _, ok := keys[by]; !ok {
				return ErrKeyConflict // creator's own copy missing
			}
		case version >= 1 && version <= current && holds:
		case version >= 1 && version <= current:
			return ErrNoChannelKey
		case version == current+1 && (holdsCurrent || supersede):
			if _, ok := keys[by]; !ok {
				return ErrKeyConflict
			}
			if _, err := tx.Exec(ctx, `UPDATE channels SET key_rotation_needed = false WHERE id = $1`,
				channelID); err != nil {
				return fmt.Errorf("clear rotation: %w", err)
			}
		case version == current+1:
			return ErrNoChannelKey
		default:
			return ErrKeyConflict
		}
		for userID, slot := range keys {
			if _, err := tx.Exec(ctx, `
				INSERT INTO channel_keys (channel_id, version, user_id, sealed, created_by, signature)
				VALUES ($1, $2, $3, $4, $5, $6)
				ON CONFLICT (channel_id, version, user_id) DO UPDATE
				SET sealed = excluded.sealed, created_by = excluded.created_by, signature = excluded.signature,
				    created_at = now(), dropped_at = NULL
				WHERE channel_keys.sealed IS NULL`,
				channelID, version, userID, slot.Sealed, by, slot.Signature); err != nil {
				return fmt.Errorf("store channel key: %w", err)
			}
		}
		return nil
	})
}

// DropBrokenChannelKey empties a user's undecryptable key slot of a channel
// version, sealed by someone else, and returns its sealer (nil: deleted
// account). The row stays as a tombstone: the user still counts as a holder
// of that version for KeyRotationNeeded. Self-sealed slots are kept.
// ErrNotFound if there is no such slot.
func (s *Store) DropBrokenChannelKey(ctx context.Context, channelID int64, version int, userID int64) (*int64, error) {
	var by *int64
	err := s.pool.QueryRow(ctx, `
		UPDATE channel_keys SET sealed = NULL, dropped_at = now()
		WHERE channel_id = $1 AND version = $2 AND user_id = $3 AND sealed IS NOT NULL
		  AND created_by IS DISTINCT FROM $3
		RETURNING created_by`, channelID, version, userID).Scan(&by)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("drop channel key: %w", err)
	}
	return by, nil
}
