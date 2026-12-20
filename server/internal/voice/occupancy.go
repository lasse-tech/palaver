// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package voice

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/livekit/protocol/auth"
	"github.com/livekit/protocol/livekit"
	"github.com/twitchtv/twirp"

	"github.com/lasse-tech/palaver/server/internal/perm"
)

// occupancyTTL: reuse of a LiveKit answer; occupancyBackoff: pause after a failure.
const (
	occupancyTTL     = 2 * time.Second
	occupancyBackoff = 5 * time.Second
	// occupancyTimeout bounds one pass over LiveKit (a request per room).
	occupancyTimeout = 8 * time.Second
)

// Participant is someone in a voice channel, as LiveKit reports it.
type Participant struct {
	Who
	// Muted: no unmuted microphone track.
	Muted bool
	// Sharing: publishes a screen.
	Sharing bool
	// Camera: an unmuted camera track.
	Camera bool
	// Publish: perm.Speak, perm.ScreenShare and perm.Camera as LiveKit allows now.
	Publish perm.Set
	// Hears: LiveKit lets them receive the others.
	Hears bool
}

// occupancy is one cached LiveKit answer.
type occupancy struct {
	rooms map[int64][]Participant
	err   error
	at    time.Time
	// stale: forget was called while LiveKit was being asked.
	stale bool
}

func (o *occupancy) fresh() bool {
	if o == nil || o.stale {
		return false
	}
	ttl := occupancyTTL
	if o.err != nil {
		ttl = occupancyBackoff
	}
	return time.Since(o.at) < ttl
}

// Occupancy returns the participants by voice channel ID. One caller asks
// LiveKit at a time; others wait for that answer or their context.
func (i *Issuer) Occupancy(ctx context.Context) (map[int64][]Participant, error) {
	for {
		i.mu.Lock()
		if i.cached.fresh() {
			o := i.cached
			i.mu.Unlock()
			return o.rooms, o.err
		}
		if wait := i.asking; wait != nil {
			i.mu.Unlock()
			select {
			case <-wait:
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		done := make(chan struct{})
		i.asking = done
		i.mu.Unlock()

		// Detached from the caller: shared by waiters.
		fetchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), occupancyTimeout)
		rooms, err := i.fetchOccupancy(fetchCtx)
		cancel()

		i.mu.Lock()
		i.noteReachable(err)
		o := &occupancy{rooms: rooms, err: err, at: time.Now()}
		if i.forgotten {
			o.stale, i.forgotten = true, false
		}
		i.cached, i.asking = o, nil
		close(done)
		i.mu.Unlock()
		return rooms, err
	}
}

// noteReachable logs once per change between LiveKit reachable and not; the caller holds i.mu.
func (i *Issuer) noteReachable(err error) {
	switch {
	case err != nil && !i.down:
		i.down = true
		slog.Warn("LiveKit unreachable, voice channels show nobody until it answers again", "err", err)
	case err == nil && i.down:
		i.down = false
		slog.Info("LiveKit reachable again")
	}
}

// Ping lists LiveKit rooms once, bypassing the cache.
func (i *Issuer) Ping(ctx context.Context) error {
	_, err := i.fetchOccupancy(ctx)
	return err
}

// fetchOccupancy asks LiveKit for the rooms and their participants.
func (i *Issuer) fetchOccupancy(ctx context.Context) (map[int64][]Participant, error) {
	listCtx, err := i.withToken(ctx, &auth.VideoGrant{RoomList: true})
	if err != nil {
		return nil, err
	}
	rooms, err := i.rooms.ListRooms(listCtx, &livekit.ListRoomsRequest{})
	if err != nil {
		return nil, fmt.Errorf("list LiveKit rooms: %w", err)
	}

	out := map[int64][]Participant{}
	for _, room := range rooms.GetRooms() {
		channelID, ok := i.channelOf(room.GetName())
		if !ok || room.GetNumParticipants() == 0 {
			continue
		}
		roomCtx, err := i.withToken(ctx, &auth.VideoGrant{RoomAdmin: true, Room: room.GetName()})
		if err != nil {
			return nil, err
		}
		res, err := i.rooms.ListParticipants(roomCtx, &livekit.ListParticipantsRequest{Room: room.GetName()})
		if err != nil {
			return nil, fmt.Errorf("list participants of %s: %w", room.GetName(), err)
		}
		for _, p := range res.GetParticipants() {
			who, ok := parseIdentity(p.GetIdentity())
			if !ok || p.GetState() == livekit.ParticipantInfo_DISCONNECTED {
				continue
			}
			out[channelID] = append(out[channelID], participant(who, p))
		}
	}
	return out, nil
}

func participant(who Who, info *livekit.ParticipantInfo) Participant {
	p := Participant{Who: who, Muted: true, Publish: granted(info.GetPermission()),
		Hears: info.GetPermission().GetCanSubscribe()}
	for _, t := range info.GetTracks() {
		if t.GetSource() == livekit.TrackSource_MICROPHONE && !t.GetMuted() {
			p.Muted = false
		}
		if t.GetSource() == livekit.TrackSource_SCREEN_SHARE {
			p.Sharing = true
		}
		if t.GetSource() == livekit.TrackSource_CAMERA && !t.GetMuted() {
			p.Camera = true
		}
	}
	return p
}

// granted maps a LiveKit permission to publish flags; empty source list: all.
// Any audio source counts as perm.Speak, so the watcher trims it without.
func granted(p *livekit.ParticipantPermission) perm.Set {
	if !p.GetCanPublish() {
		return 0
	}
	sources := p.GetCanPublishSources()
	var out perm.Set
	if len(sources) == 0 || slices.Contains(sources, livekit.TrackSource_MICROPHONE) ||
		slices.Contains(sources, livekit.TrackSource_SCREEN_SHARE_AUDIO) {
		out |= perm.Speak
	}
	if len(sources) == 0 || slices.Contains(sources, livekit.TrackSource_SCREEN_SHARE) {
		out |= perm.ScreenShare
	}
	if len(sources) == 0 || slices.Contains(sources, livekit.TrackSource_CAMERA) {
		out |= perm.Camera
	}
	return out
}

// withToken adds a short-lived server API token with grant to ctx.
func (i *Issuer) withToken(ctx context.Context, grant *auth.VideoGrant) (context.Context, error) {
	jwt, err := auth.NewAccessToken(i.cfg.APIKey, i.cfg.APISecret).
		SetVideoGrant(grant).
		SetValidFor(time.Minute).
		ToJWT()
	if err != nil {
		return nil, fmt.Errorf("sign LiveKit API token: %w", err)
	}
	h := http.Header{}
	h.Set("Authorization", "Bearer "+jwt)
	ctx, err = twirp.WithHTTPRequestHeaders(ctx, h)
	if err != nil {
		return nil, fmt.Errorf("LiveKit API headers: %w", err)
	}
	return ctx, nil
}

// apiURL returns the LiveKit server API base URL: configured, else URL with ws(s) → http(s).
func apiURL(cfg Config) string {
	if cfg.APIURL != "" {
		return cfg.APIURL
	}
	u := cfg.URL
	if rest, ok := strings.CutPrefix(u, "wss://"); ok {
		return "https://" + rest
	}
	if rest, ok := strings.CutPrefix(u, "ws://"); ok {
		return "http://" + rest
	}
	return u
}
