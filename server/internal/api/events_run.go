// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lasse-tech/palaver/server/internal/voice"
)

// Run sweeps presence, voice occupancy and uploads until ctx ends, then
// closes every connection.
func (s *Server) Run(ctx context.Context) {
	go s.watchVoice(ctx)
	go s.sweepUploads(ctx)
	presenceTick := time.NewTicker(presenceSweep)
	defer presenceTick.Stop()
	statusTick := time.NewTicker(statusTextSweep)
	defer statusTick.Stop()
	for {
		select {
		case <-ctx.Done():
			s.events.closeAll()
			return
		case <-presenceTick.C:
			if s.presence.expire() {
				s.events.Publish(Event{Type: EventMembers}, admitted)
			}
		case <-statusTick.C:
			s.clearExpiredStatusTexts(ctx)
		}
	}
}

// clearExpiredStatusTexts clears the status lines whose time is up and tells
// the members.
func (s *Server) clearExpiredStatusTexts(ctx context.Context) {
	changed, err := s.store.ClearExpiredStatusTexts(ctx)
	if err != nil {
		slog.WarnContext(ctx, "clear expired status texts", "err", err)
		return
	}
	if changed {
		s.events.Publish(Event{Type: EventMembers}, admitted)
	}
}

// Sweep intervals; voiceWatchMax bounds one voice check.
const (
	presenceSweep   = 15 * time.Second
	statusTextSweep = time.Minute
	voiceWatch      = 3 * time.Second
	voiceWatchMax   = 10 * time.Second
)

// watchVoice polls LiveKit occupancy every voiceWatch, applies the rules
// (applyVoice) and publishes changes.
func (s *Server) watchVoice(ctx context.Context) {
	tick := time.NewTicker(voiceWatch)
	defer tick.Stop()
	var last string
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		checkCtx, cancel := context.WithTimeout(ctx, voiceWatchMax)
		occupancy, err := s.voice.Occupancy(checkCtx)
		if err == nil {
			s.applyVoice(checkCtx, occupancy, false)
			if now := voiceFingerprint(occupancy); now != last && s.events.count() > 0 {
				last = now
				s.events.Publish(Event{Type: EventMembers}, admitted)
			}
		}
		cancel()
	}
}

// voiceFingerprint encodes voice occupancy (muted, sharing, camera) as a string.
func voiceFingerprint(occupancy map[int64][]voice.Participant) string {
	var parts []string
	for channelID, participants := range occupancy {
		for _, p := range participants {
			parts = append(parts, strconv.FormatInt(channelID, 10)+":"+p.Identity()+":"+
				strconv.FormatBool(p.Muted)+":"+strconv.FormatBool(p.Sharing)+":"+strconv.FormatBool(p.Camera))
		}
	}
	slices.Sort(parts)
	return strings.Join(parts, ",")
}
