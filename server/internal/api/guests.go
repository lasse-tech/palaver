// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/lasse-tech/palaver/server/internal/auth"
	"github.com/lasse-tech/palaver/server/internal/perm"
	"github.com/lasse-tech/palaver/server/internal/store"
	"github.com/lasse-tech/palaver/server/internal/voice"
)

// Guests (#170): voice only, in one channel, without an account. A guest
// session is no session in the sense of authed(): guest tokens only reach the
// /api/guest routes.

// guestPerms is what a guest may do in their channel.
func guestPerms(g store.Guest) perm.Set {
	p := perm.ViewChannel | perm.Connect
	if g.Speak {
		p |= perm.Speak
	}
	if g.ScreenShare {
		p |= perm.ScreenShare
	}
	if g.Camera {
		p |= perm.Camera
	}
	return p
}

// guestActor names a guest as the actor of an audit entry; no account ID.
func guestActor(g store.Guest) auditOpt {
	return func(rec *store.AuditRecord) {
		rec.ActorID, rec.ActorName = nil, g.DisplayName
		detail("guest", true)(rec)
	}
}

type guestKey struct{}

// guestAuthed wraps h so that it only runs for a valid guest session.
func (s *Server) guestAuthed(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || token == "" {
			writeError(w, http.StatusUnauthorized, "unauthenticated")
			return
		}
		g, err := s.store.SessionGuest(r.Context(), auth.HashToken(token))
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusUnauthorized, "unauthenticated")
			return
		}
		if err != nil {
			internalError(w, r, err)
			return
		}
		h(w, r.WithContext(context.WithValue(r.Context(), guestKey{}, g)))
	}
}

func guestOf(ctx context.Context) store.Guest {
	g, _ := ctx.Value(guestKey{}).(store.Guest)
	return g
}

// guestChannel loads a voice channel guests may be invited to: not the AFK
// channel. Answers the error itself.
func (s *Server) guestChannel(w http.ResponseWriter, r *http.Request, id int64) (store.Channel, bool) {
	c, err := s.store.Channel(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusBadRequest, "invalid_channel")
		return c, false
	}
	if err != nil {
		internalError(w, r, err)
		return c, false
	}
	afk, err := s.store.AFK(r.Context())
	if err != nil {
		internalError(w, r, err)
		return c, false
	}
	if c.Kind != store.KindVoice || isAFK(afk, c.ID) {
		writeError(w, http.StatusBadRequest, "invalid_channel")
		return c, false
	}
	return c, true
}

// handleCreateGuestInvite makes a guest invite for a voice channel.
func (s *Server) handleCreateGuestInvite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ChannelID   int64 `json:"channel_id"`
		Speak       bool  `json:"speak"`
		ScreenShare bool  `json:"screen_share"`
		Camera      bool  `json:"camera"`
		MaxUses     int   `json:"max_uses"`
		ValidHours  int   `json:"valid_hours"`
	}
	if !decode(w, r, &req) {
		return
	}
	lifetime := time.Duration(req.ValidHours) * time.Hour
	if req.MaxUses < 1 || req.MaxUses > maxInviteUses || lifetime <= 0 || lifetime > maxInviteLifetime {
		writeError(w, http.StatusBadRequest, "invalid_invite_limits")
		return
	}
	c, ok := s.guestChannel(w, r, req.ChannelID)
	if !ok {
		return
	}
	code, hash := auth.NewToken()
	inv := store.GuestInvite{
		ChannelID: c.ID, Speak: req.Speak, ScreenShare: req.ScreenShare, Camera: req.Camera,
		MaxUses: req.MaxUses, ExpiresAt: time.Now().Add(lifetime),
	}
	creator := caller(r.Context()).user.ID
	if err := s.store.CreateGuestInvite(r.Context(), hash, inv, &creator); err != nil {
		internalError(w, r, err)
		return
	}
	// Code not logged.
	s.audit(r, auditGuestInviteCreated, inChannel(c), detail("max_uses", req.MaxUses), detail("valid_hours", req.ValidHours),
		detail("speak", req.Speak), detail("screen_share", req.ScreenShare), detail("camera", req.Camera))
	writeJSON(w, http.StatusCreated, struct {
		Code      string    `json:"code"`
		ExpiresAt time.Time `json:"expires_at"`
	}{code, inv.ExpiresAt})
}

// guestInfo is what a guest client shows.
type guestInfo struct {
	ID          int64     `json:"id"`
	DisplayName string    `json:"display_name"`
	ServerName  string    `json:"server_name"`
	Channel     guestRoom `json:"channel"`
	Speak       bool      `json:"speak"`
	ScreenShare bool      `json:"screen_share"`
	Camera      bool      `json:"camera"`
	ExpiresAt   time.Time `json:"expires_at"`
}

// guestRoom is the guest's voice channel; kind for the client's Channel type.
type guestRoom struct {
	ID   int64  `json:"id"`
	Kind string `json:"kind"`
	Name string `json:"name"`
}

func (s *Server) guestInfo(ctx context.Context, g store.Guest) (guestInfo, error) {
	c, err := s.store.Channel(ctx, g.ChannelID)
	if err != nil {
		return guestInfo{}, err
	}
	name, err := s.store.ServerName(ctx)
	if err != nil {
		return guestInfo{}, err
	}
	return guestInfo{
		ID: g.ID, DisplayName: g.DisplayName, ServerName: name,
		Channel: guestRoom{ID: c.ID, Kind: c.Kind, Name: c.Name},
		Speak:   g.Speak, ScreenShare: g.ScreenShare, Camera: g.Camera, ExpiresAt: g.ExpiresAt,
	}, nil
}

// handleGuestJoin admits a guest by code and name: a guest session.
func (s *Server) handleGuestJoin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code        string `json:"code"`
		DisplayName string `json:"display_name"`
	}
	if !decode(w, r, &req) {
		return
	}
	name := strings.TrimSpace(req.DisplayName)
	if !validDisplayName(name) {
		writeError(w, http.StatusBadRequest, "invalid_display_name")
		return
	}
	if req.Code == "" {
		writeError(w, http.StatusForbidden, "invalid_invite")
		return
	}
	token, hash := auth.NewToken()
	g, err := s.store.AdmitGuest(r.Context(), auth.HashToken(req.Code), hash, name)
	switch {
	case errors.Is(err, store.ErrInviteInvalid):
		writeError(w, http.StatusForbidden, "invalid_invite")
		return
	case errors.Is(err, store.ErrDisplayNameTaken):
		writeError(w, http.StatusConflict, "display_name_taken")
		return
	case err != nil:
		internalError(w, r, err)
		return
	}
	info, err := s.guestInfo(r.Context(), g)
	if err != nil {
		internalError(w, r, err)
		return
	}
	s.audit(r, auditGuestAdmitted, guestActor(g), inChannel(store.Channel{ID: info.Channel.ID, Name: info.Channel.Name}))
	writeJSON(w, http.StatusCreated, struct {
		Token string    `json:"token"`
		Guest guestInfo `json:"guest"`
	}{token, info})
}

// handleGuestMe returns the caller's guest session.
func (s *Server) handleGuestMe(w http.ResponseWriter, r *http.Request) {
	info, err := s.guestInfo(r.Context(), guestOf(r.Context()))
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

// handleGuestVoice returns the LiveKit URL and a join token for the guest's channel.
func (s *Server) handleGuestVoice(w http.ResponseWriter, r *http.Request) {
	g := guestOf(r.Context())
	c, ok := s.guestChannel(w, r, g.ChannelID)
	if !ok {
		return
	}
	full, err := s.voiceFull(r.Context(), c, voice.Guest(g.ID))
	if err != nil {
		s.voiceResult(w, r, err)
		return
	}
	if full {
		writeError(w, http.StatusConflict, "voice_full")
		return
	}
	afk, err := s.store.AFK(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	token, err := s.voice.GuestToken(g, s.voiceRights(voice.Guest(g.ID), c.ID, guestPerms(g), afk))
	if err != nil {
		internalError(w, r, err)
		return
	}
	s.audit(r, auditVoiceJoined, guestActor(g), inChannel(c))
	writeJSON(w, http.StatusOK, struct {
		URL   string `json:"url"`
		Token string `json:"token"`
	}{s.voice.URL(), token})
}

// handleGuestLeave ends the caller's guest session and its call.
func (s *Server) handleGuestLeave(w http.ResponseWriter, r *http.Request) {
	g := guestOf(r.Context())
	s.endGuest(r.Context(), g.ChannelID, g.ID)
	w.WriteHeader(http.StatusNoContent)
}

// endGuest deletes a guest session and disconnects the guest; errors are
// logged only (the voice watcher removes a guest without session).
func (s *Server) endGuest(ctx context.Context, channelID, guestID int64) {
	if err := s.store.DeleteGuest(ctx, guestID); err != nil && !errors.Is(err, store.ErrNotFound) {
		slog.WarnContext(ctx, "end guest session", "guest", guestID, "err", err)
	}
	s.mutes.set(channelID, voice.Guest(guestID), false)
	if err := s.voice.Remove(ctx, channelID, voice.Guest(guestID)); err != nil && !errors.Is(err, voice.ErrNotInRoom) {
		slog.WarnContext(ctx, "remove guest from voice", "guest", guestID, "err", err)
	}
}

// guestTarget resolves channel and guest of a moderation request: the caller
// may moderate there and the guest belongs to this channel.
func (s *Server) guestTarget(w http.ResponseWriter, r *http.Request) (store.Channel, store.Guest, bool) {
	c, perms, ok := s.voiceChannel(w, r)
	if !ok {
		return c, store.Guest{}, false
	}
	if !perms.Has(perm.Moderate) {
		writeError(w, http.StatusForbidden, "forbidden")
		return c, store.Guest{}, false
	}
	id, ok := pathID(w, r, "gid")
	if !ok {
		return c, store.Guest{}, false
	}
	guests, err := s.store.ActiveGuests(r.Context(), []int64{id})
	if err != nil {
		internalError(w, r, err)
		return c, store.Guest{}, false
	}
	g, found := guests[id]
	if !found || g.ChannelID != c.ID {
		writeError(w, http.StatusNotFound, "not_in_voice")
		return c, store.Guest{}, false
	}
	return c, g, true
}

// handleMuteGuest sets or lifts a guest's server mute.
func (s *Server) handleMuteGuest(w http.ResponseWriter, r *http.Request) {
	c, g, ok := s.guestTarget(w, r)
	if !ok {
		return
	}
	var req struct {
		Muted bool `json:"muted"`
	}
	if !decode(w, r, &req) {
		return
	}
	afk, err := s.store.AFK(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	who := voice.Guest(g.ID)
	s.mutes.set(c.ID, who, req.Muted)
	err = s.voice.SetPermissions(r.Context(), c.ID, who, s.voiceRights(who, c.ID, guestPerms(g), afk))
	if errors.Is(err, voice.ErrNotInRoom) && !req.Muted {
		err = nil
	}
	if errors.Is(err, voice.ErrNotInRoom) {
		s.mutes.set(c.ID, who, false)
	} else {
		action := auditVoiceUnmute
		if req.Muted {
			action = auditVoiceMuted
		}
		s.audit(r, action, target(store.AuditGuest, g.ID, g.DisplayName), inChannel(c), detail("applied_now", err == nil))
	}
	s.voiceResult(w, r, err)
}

// handleKickGuest disconnects a guest, ends the guest session and uses up
// the invite that admitted it: kicked guests need a new invite.
func (s *Server) handleKickGuest(w http.ResponseWriter, r *http.Request) {
	c, g, ok := s.guestTarget(w, r)
	if !ok {
		return
	}
	if err := s.store.KickGuest(r.Context(), g.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
		internalError(w, r, err)
		return
	}
	s.endGuest(r.Context(), c.ID, g.ID)
	s.audit(r, auditVoiceKicked, target(store.AuditGuest, g.ID, g.DisplayName), inChannel(c))
	s.events.Publish(Event{Type: EventMembers}, admitted)
	w.WriteHeader(http.StatusNoContent)
}

// guestEntry is a guest in a voice channel, for members.
type guestEntry struct {
	ID          int64       `json:"id"`
	DisplayName string      `json:"display_name"`
	Voice       memberVoice `json:"voice"`
}

// handleGuests lists the guests in voice channels the caller can see.
func (s *Server) handleGuests(w http.ResponseWriter, r *http.Request) {
	occupancy, err := s.voice.Occupancy(r.Context())
	if err != nil {
		// Logged once by voice.Issuer.
		slog.DebugContext(r.Context(), "voice occupancy", "err", err)
	}
	var ids []int64
	for _, participants := range occupancy {
		for _, vp := range participants {
			if vp.GuestID != 0 {
				ids = append(ids, vp.GuestID)
			}
		}
	}
	out := []guestEntry{}
	if len(ids) == 0 {
		writeJSON(w, http.StatusOK, out)
		return
	}
	guests, err := s.store.ActiveGuests(r.Context(), ids)
	if err != nil {
		internalError(w, r, err)
		return
	}
	a, err := s.access(r.Context(), caller(r.Context()))
	if err != nil {
		internalError(w, r, err)
		return
	}
	for channelID, participants := range occupancy {
		c, err := s.store.Channel(r.Context(), channelID)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			internalError(w, r, err)
			return
		}
		if !a.canSee(c) {
			continue
		}
		for _, vp := range participants {
			if g, ok := guests[vp.GuestID]; ok && vp.GuestID != 0 && g.ChannelID == channelID {
				out = append(out, guestEntry{ID: g.ID, DisplayName: g.DisplayName, Voice: s.voiceOf(channelID, vp)})
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// guestInviteEntry is an open guest invite for the admins' list; never the code.
type guestInviteEntry struct {
	ID          int64       `json:"id"`
	Channel     guestRoom   `json:"channel"`
	Speak       bool        `json:"speak"`
	ScreenShare bool        `json:"screen_share"`
	Camera      bool        `json:"camera"`
	Creator     *creatorRef `json:"created_by"`
	Uses        int         `json:"uses"`
	MaxUses     int         `json:"max_uses"`
	ExpiresAt   time.Time   `json:"expires_at"`
	CreatedAt   time.Time   `json:"created_at"`
}

// handleGuestInvites lists the usable guest invites.
func (s *Server) handleGuestInvites(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.GuestInvites(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	out := make([]guestInviteEntry, 0, len(list))
	for _, v := range list {
		out = append(out, guestInviteEntry{
			ID: v.ID, Channel: guestRoom{ID: v.ChannelID, Kind: store.KindVoice, Name: v.ChannelName},
			Speak: v.Speak, ScreenShare: v.ScreenShare, Camera: v.Camera, Creator: creatorOf(v.CreatorID, v.CreatorName),
			Uses: v.Uses, MaxUses: v.MaxUses, ExpiresAt: v.ExpiresAt, CreatedAt: v.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// handleRevokeGuestInvite deletes a guest invite and ends the sessions it
// admitted.
func (s *Server) handleRevokeGuestInvite(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	v, guests, err := s.store.DeleteGuestInvite(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	for _, gid := range guests {
		s.endGuest(r.Context(), v.ChannelID, gid)
	}
	s.audit(r, auditGuestInviteRevoked, inChannel(store.Channel{ID: v.ChannelID, Name: v.ChannelName}),
		detail("guests", len(guests)))
	if len(guests) > 0 {
		s.events.Publish(Event{Type: EventMembers}, admitted)
	}
	w.WriteHeader(http.StatusNoContent)
}
