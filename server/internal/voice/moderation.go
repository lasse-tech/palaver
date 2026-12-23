// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package voice

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/livekit/protocol/auth"
	"github.com/livekit/protocol/livekit"
	"github.com/twitchtv/twirp"

	"github.com/lasse-tech/palaver/server/internal/perm"
)

// ErrNotInRoom means the user is not in that voice channel.
var ErrNotInRoom = errors.New("not in the voice channel")

// SetPermissions applies r to a participant already in a voice channel;
// without perm.Speak every audio track (microphone, share sound) is muted.
func (i *Issuer) SetPermissions(ctx context.Context, channelID int64, who Who, r Rights) error {
	room, identity := i.roomName(channelID), who.Identity()
	roomCtx, err := i.withToken(ctx, &auth.VideoGrant{RoomAdmin: true, Room: room})
	if err != nil {
		return err
	}
	sources := publishSources(r.Perms)
	_, err = i.rooms.UpdateParticipant(roomCtx, &livekit.UpdateParticipantRequest{
		Room:     room,
		Identity: identity,
		Permission: &livekit.ParticipantPermission{
			CanSubscribe:      r.Hear,
			CanPublish:        len(sources) > 0,
			CanPublishSources: sources,
		},
	})
	if err != nil {
		return roomError("update participant", err)
	}
	i.forget()
	if r.Perms.Has(perm.Speak) {
		return nil
	}
	// Mutes tracks already published.
	p, err := i.rooms.GetParticipant(roomCtx, &livekit.RoomParticipantIdentity{Room: room, Identity: identity})
	if err != nil {
		return roomError("get participant", err)
	}
	for _, t := range p.GetTracks() {
		if t.GetType() != livekit.TrackType_AUDIO || t.GetMuted() {
			continue
		}
		if _, err := i.rooms.MutePublishedTrack(roomCtx, &livekit.MuteRoomTrackRequest{
			Room: room, Identity: identity, TrackSid: t.GetSid(), Muted: true,
		}); err != nil {
			return roomError("mute track", err)
		}
	}
	i.forget()
	return nil
}

// Remove disconnects a participant from a voice channel and revokes the join
// tokens they hold for it, LiveKit's refreshed ones included, where LiveKit
// runs with token_revocation (livekit.service); it then also answers for
// someone who is not in the room.
func (i *Issuer) Remove(ctx context.Context, channelID int64, who Who) error {
	room := i.roomName(channelID)
	roomCtx, err := i.withToken(ctx, &auth.VideoGrant{RoomAdmin: true, Room: room})
	if err != nil {
		return err
	}
	_, err = i.rooms.RemoveParticipant(roomCtx, &livekit.RoomParticipantIdentity{
		Room: room, Identity: who.Identity(),
		// Seconds, exclusive: tokens issued in this very second count too.
		// Left empty, LiveKit spares the tokens of the last minute.
		RevokeTokenTs: time.Now().Unix() + 1,
	})
	if err != nil {
		return roomError("remove participant", err)
	}
	i.forget()
	return nil
}

// RemoveEverywhere disconnects a user from any voice channel.
func (i *Issuer) RemoveEverywhere(ctx context.Context, userID int64) error {
	occupancy, err := i.Occupancy(ctx)
	if err != nil {
		return err
	}
	for channelID, participants := range occupancy {
		for _, p := range participants {
			if p.Who != Member(userID) {
				continue
			}
			if err := i.Remove(ctx, channelID, p.Who); err != nil && !errors.Is(err, ErrNotInRoom) {
				return err
			}
		}
	}
	return nil
}

// forget drops the cached occupancy, including a fetch in flight.
func (i *Issuer) forget() {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.cached = nil
	if i.asking != nil {
		i.forgotten = true
	}
}

// roomError maps LiveKit's "not found" to ErrNotInRoom.
func roomError(what string, err error) error {
	var te twirp.Error
	if errors.As(err, &te) && te.Code() == twirp.NotFound {
		return ErrNotInRoom
	}
	return fmt.Errorf("LiveKit %s: %w", what, err)
}
