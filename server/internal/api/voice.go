// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/lasse-tech/palaver/server/internal/perm"
	"github.com/lasse-tech/palaver/server/internal/store"
	"github.com/lasse-tech/palaver/server/internal/voice"
)

// muteKey is a server mute: one member or guest in one voice channel.
type muteKey struct {
	channelID int64
	who       voice.Who
}

// serverMutes are the members muted by a moderator, in memory; each mute holds
// in the channel where it was set only and is kept across rejoins there until
// lifted.
type serverMutes struct {
	mu    sync.Mutex
	users map[muteKey]bool
}

func (m *serverMutes) set(channelID int64, who voice.Who, muted bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if muted {
		m.users[muteKey{channelID, who}] = true
	} else {
		delete(m.users, muteKey{channelID, who})
	}
}

func (m *serverMutes) has(channelID int64, who voice.Who) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.users[muteKey{channelID, who}]
}

// clearUser lifts all of a member's mutes.
func (m *serverMutes) clearUser(userID int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k := range m.users {
		if k.who == voice.Member(userID) {
			delete(m.users, k)
		}
	}
}

// pullValidity: how long a member moved into a full channel may join it.
const pullValidity = time.Minute

// pulledIn are members moved into a voice channel by someone in it; they may
// join beyond its user limit until the time given, once.
type pulledIn struct {
	mu    sync.Mutex
	until map[muteKey]time.Time
}

func (p *pulledIn) add(channelID int64, who voice.Who) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	for k, t := range p.until {
		if now.After(t) {
			delete(p.until, k)
		}
	}
	p.until[muteKey{channelID, who}] = now.Add(pullValidity)
}

// take reports whether who was pulled into the channel and still may join; uses it up.
func (p *pulledIn) take(channelID int64, who voice.Who) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	k := muteKey{channelID, who}
	t, ok := p.until[k]
	delete(p.until, k)
	return ok && time.Now().Before(t)
}

// voiceFull reports whether a limited channel has no room for who (already in it: room).
func (s *Server) voiceFull(ctx context.Context, c store.Channel, who voice.Who) (bool, error) {
	if c.UserLimit <= 0 {
		return false, nil
	}
	occupancy, err := s.voice.Occupancy(ctx)
	if err != nil {
		return false, err
	}
	in := occupancy[c.ID]
	if slices.ContainsFunc(in, func(p voice.Participant) bool { return p.Who == who }) {
		return false, nil
	}
	return len(in) >= c.UserLimit, nil
}

// voiceRights is what a participant may do in a voice channel: publish per
// channel permissions unless server-muted, and hear others. AFK channel: no
// publishing, no hearing, for everyone.
func (s *Server) voiceRights(who voice.Who, channelID int64, perms perm.Set, afk store.AFK) voice.Rights {
	if isAFK(afk, channelID) {
		return voice.Rights{}
	}
	if s.mutes.has(channelID, who) && perms&perm.Admin == 0 {
		perms &^= perm.Speak
	}
	return voice.Rights{Perms: perms, Hear: true}
}

// isAFK reports whether a channel is the AFK channel.
func isAFK(afk store.AFK, channelID int64) bool {
	return afk.ChannelID != nil && *afk.ChannelID == channelID
}

// afkDenied are the permission names the AFK channel never grants (voiceRights).
var afkDenied = []string{perm.Names[perm.Speak], perm.Names[perm.ScreenShare], perm.Names[perm.Camera]}

// withoutAFK drops afkDenied from a permission list.
func withoutAFK(names []string) []string {
	return slices.DeleteFunc(names, func(n string) bool { return slices.Contains(afkDenied, n) })
}

// voiceChannel loads a visible voice channel or direct-message channel (1:1
// call) from the path, with the caller's permissions there.
func (s *Server) voiceChannel(w http.ResponseWriter, r *http.Request) (store.Channel, perm.Set, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found")
		return store.Channel{}, 0, false
	}
	c, err := s.store.Channel(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return store.Channel{}, 0, false
	}
	if err != nil {
		internalError(w, r, err)
		return store.Channel{}, 0, false
	}
	perms, visible, ok := s.channelPerms(w, r, c)
	if !ok {
		return store.Channel{}, 0, false
	}
	if !visible {
		writeError(w, http.StatusNotFound, "not_found")
		return store.Channel{}, 0, false
	}
	if c.Kind != store.KindVoice && !c.Direct {
		writeError(w, http.StatusBadRequest, "not_a_voice_channel")
		return store.Channel{}, 0, false
	}
	return c, perms, true
}

// handleJoinVoice returns the LiveKit URL and a join token whose grants match
// the caller's permissions in the channel.
func (s *Server) handleJoinVoice(w http.ResponseWriter, r *http.Request) {
	c, perms, ok := s.voiceChannel(w, r)
	if !ok {
		return
	}
	if !perms.Has(perm.Connect) {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	afk, err := s.store.AFK(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	p := caller(r.Context())
	full, err := s.voiceFull(r.Context(), c, voice.Member(p.user.ID))
	if err != nil {
		s.voiceResult(w, r, err)
		return
	}
	// Full: nobody joins, admins included, unless pulled in by someone there.
	if full && !s.pulled.take(c.ID, voice.Member(p.user.ID)) {
		writeError(w, http.StatusConflict, "voice_full")
		return
	}
	// Resets idle time.
	s.presence.touch(p.user.ID)
	token, err := s.voice.Token(c.ID, p.user, s.voiceRights(voice.Member(p.user.ID), c.ID, perms, afk))
	if err != nil {
		internalError(w, r, err)
		return
	}
	// Joining a ringing 1:1 call answers it.
	if c.Direct {
		if rg, ok := s.rings.answer(c.ID, p.user.ID); ok {
			s.publishCall(rg)
		}
	}
	// Audits the token, not the join.
	s.audit(r, auditVoiceJoined, inChannel(c))
	writeJSON(w, http.StatusOK, struct {
		URL   string `json:"url"`
		Token string `json:"token"`
	}{s.voice.URL(), token})
}

// voiceTarget resolves channel and member of a moderation request: caller may
// moderate there; target is not the caller nor an admin (unless the caller is).
func (s *Server) voiceTarget(w http.ResponseWriter, r *http.Request) (store.Channel, int64, bool) {
	c, perms, ok := s.voiceChannel(w, r)
	if !ok {
		return store.Channel{}, 0, false
	}
	if !perms.Has(perm.Moderate) {
		writeError(w, http.StatusForbidden, "forbidden")
		return store.Channel{}, 0, false
	}
	target, ok := pathID(w, r, "uid")
	if !ok {
		return store.Channel{}, 0, false
	}
	p := caller(r.Context())
	if target == p.user.ID {
		writeError(w, http.StatusBadRequest, "cannot_target_self")
		return store.Channel{}, 0, false
	}
	tp, err := s.store.UserPermissions(r.Context(), target)
	if err != nil {
		internalError(w, r, err)
		return store.Channel{}, 0, false
	}
	if tp.Has(perm.Admin) && !p.perms.Has(perm.Admin) {
		writeError(w, http.StatusForbidden, "forbidden")
		return store.Channel{}, 0, false
	}
	return c, target, true
}

// handleMuteVoice sets or lifts a member's server mute in this channel: only
// members in the channel can be muted; lifting touches this channel's mute only.
func (s *Server) handleMuteVoice(w http.ResponseWriter, r *http.Request) {
	c, uid, ok := s.voiceTarget(w, r)
	if !ok {
		return
	}
	var req struct {
		Muted bool `json:"muted"`
	}
	if !decode(w, r, &req) {
		return
	}
	perms, err := s.memberPerms(r.Context(), uid, c)
	if err != nil {
		internalError(w, r, err)
		return
	}
	afk, err := s.store.AFK(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	who := voice.Member(uid)
	s.mutes.set(c.ID, who, req.Muted)
	err = s.voice.SetPermissions(r.Context(), c.ID, who, s.voiceRights(who, c.ID, perms, afk))
	if errors.Is(err, voice.ErrNotInRoom) {
		if req.Muted {
			// Only someone in this channel can be muted by its moderator.
			s.mutes.set(c.ID, who, false)
		} else {
			// Lifted; nothing to update in the room.
			err = nil
		}
	}
	// Mute kept even if LiveKit failed.
	action := auditVoiceUnmute
	if req.Muted {
		action = auditVoiceMuted
	}
	if !errors.Is(err, voice.ErrNotInRoom) {
		s.audit(r, action, target(store.AuditUser, uid, ""), inChannel(c), detail("applied_now", err == nil))
	}
	s.voiceResult(w, r, err)
}

// voiceResult answers a moderation request (voice_unavailable without
// LiveKit) and publishes members.
func (s *Server) voiceResult(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, voice.ErrNotInRoom):
		writeError(w, http.StatusNotFound, "not_in_voice")
	case err != nil:
		slog.WarnContext(r.Context(), "voice moderation", "err", err)
		writeError(w, http.StatusBadGateway, "voice_unavailable")
	default:
		s.events.Publish(Event{Type: EventMembers}, admitted)
		w.WriteHeader(http.StatusNoContent)
	}
}

// handleKickVoice disconnects a member from a voice channel.
func (s *Server) handleKickVoice(w http.ResponseWriter, r *http.Request) {
	c, uid, ok := s.voiceTarget(w, r)
	if !ok {
		return
	}
	err := s.voice.Remove(r.Context(), c.ID, voice.Member(uid))
	if err == nil {
		s.audit(r, auditVoiceKicked, target(store.AuditUser, uid, ""), inChannel(c))
	}
	s.voiceResult(w, r, err)
}

// handleMoveVoice moves a member to another voice channel: moderate in both,
// target may connect there. The member's client gets voice_move.
func (s *Server) handleMoveVoice(w http.ResponseWriter, r *http.Request) {
	from, uid, ok := s.voiceTarget(w, r)
	if !ok {
		return
	}
	var req struct {
		ChannelID int64 `json:"channel_id"`
	}
	if !decode(w, r, &req) {
		return
	}
	// Moderate binds to the path channel: the member must be in it.
	occupancy, err := s.voice.Occupancy(r.Context())
	if err != nil {
		s.voiceResult(w, r, err)
		return
	}
	if !slices.ContainsFunc(occupancy[from.ID], func(p voice.Participant) bool { return p.Who == voice.Member(uid) }) {
		writeError(w, http.StatusNotFound, "not_in_voice")
		return
	}
	to, err := s.store.Channel(r.Context(), req.ChannelID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && (to.Kind != store.KindVoice || to.ID == from.ID)) {
		writeError(w, http.StatusBadRequest, "invalid_channel")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	perms, visible, ok := s.channelPerms(w, r, to)
	if !ok {
		return
	}
	if !visible || !perms.Has(perm.Moderate) {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	theirs, err := s.memberPerms(r.Context(), uid, to)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if !theirs.Has(perm.ViewChannel) || !theirs.Has(perm.Connect) {
		writeError(w, http.StatusForbidden, "move_target_forbidden")
		return
	}
	// Into a full channel only by someone in it; the member then joins beyond the limit.
	if to.UserLimit > 0 {
		mover := voice.Member(caller(r.Context()).user.ID)
		if !slices.ContainsFunc(occupancy[to.ID], func(p voice.Participant) bool { return p.Who == mover }) &&
			len(occupancy[to.ID]) >= to.UserLimit {
			writeError(w, http.StatusConflict, "voice_full")
			return
		}
		s.pulled.add(to.ID, voice.Member(uid))
	}
	s.audit(r, auditVoiceMoved, target(store.AuditUser, uid, ""), inChannel(from),
		detail("to", to.Name))
	s.events.Publish(Event{Type: EventVoiceMove, ChannelID: to.ID}, only(uid))
	w.WriteHeader(http.StatusNoContent)
}

// voiceTimeout: idle time on all reporting devices before disconnect from voice.
const voiceTimeout = 60 * time.Minute

// applyVoice enforces the rules on all voice participants: disconnects banned,
// removed or pending accounts and those without view_channel or connect, and
// guests whose session ended or belongs to another channel; reduces excess
// publish rights. With all, sets everyone's rights. Run periodically by the
// voice watcher; errors are logged only.
func (s *Server) applyVoice(ctx context.Context, occupancy map[int64][]voice.Participant, all bool) {
	if len(occupancy) == 0 {
		return
	}
	var ids, guestIDs []int64
	for _, participants := range occupancy {
		for _, p := range participants {
			if p.GuestID != 0 {
				guestIDs = append(guestIDs, p.GuestID)
			} else {
				ids = append(ids, p.UserID)
			}
		}
	}
	active, err := s.store.ActiveUsers(ctx, ids)
	if err != nil {
		slog.WarnContext(ctx, "voice rules", "err", err)
		return
	}
	guests, err := s.store.ActiveGuests(ctx, guestIDs)
	if err != nil {
		slog.WarnContext(ctx, "voice rules", "err", err)
		return
	}
	afk, err := s.store.AFK(ctx)
	if err != nil {
		slog.WarnContext(ctx, "voice rules", "err", err)
		return
	}
	for channelID, participants := range occupancy {
		c, err := s.store.Channel(ctx, channelID)
		gone := errors.Is(err, store.ErrNotFound)
		if err != nil && !gone {
			slog.WarnContext(ctx, "voice rules", "err", err)
			continue
		}
		for _, p := range participants {
			// Guests: no presence, so no idle timeout; the session bounds them.
			if p.GuestID == 0 {
				// Disconnect after voiceTimeout without input, AFK channel included.
				if d, ok := s.presence.idleFor(p.UserID); ok && d >= voiceTimeout {
					s.events.Publish(Event{Type: EventVoiceTimeout, ChannelID: channelID}, only(p.UserID))
					if verr := s.voice.Remove(ctx, channelID, p.Who); verr != nil && !errors.Is(verr, voice.ErrNotInRoom) {
						slog.WarnContext(ctx, "voice timeout", "user", p.UserID, "err", verr)
					} else {
						slog.InfoContext(ctx, "voice timeout", "user", p.UserID, "channel", channelID, "idle", d.Round(time.Minute))
					}
					continue
				}
			}
			var perms perm.Set // none: account, guest session or channel gone, or banned
			switch {
			case gone:
			case p.GuestID != 0:
				if g, ok := guests[p.GuestID]; ok && g.ChannelID == channelID {
					perms = guestPerms(g)
				}
			case active[p.UserID]:
				if perms, err = s.memberPerms(ctx, p.UserID, c); err != nil {
					slog.WarnContext(ctx, "voice rules", "user", p.UserID, "err", err)
					continue
				}
			}
			var verr error
			rights := s.voiceRights(p.Who, channelID, perms, afk)
			switch want := voice.Publishable(rights.Perms); {
			case !perms.Has(perm.ViewChannel) || !perms.Has(perm.Connect):
				verr = s.voice.Remove(ctx, channelID, p.Who)
			// Hearing changes with the AFK channel.
			case all || p.Publish&^want != 0 || p.Hears != rights.Hear:
				verr = s.voice.SetPermissions(ctx, channelID, p.Who, rights)
			}
			if verr != nil && !errors.Is(verr, voice.ErrNotInRoom) {
				slog.WarnContext(ctx, "voice rules", "identity", p.Identity(), "err", verr)
			}
		}
	}
}
