// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/lasse-tech/palaver/server/internal/perm"
	"github.com/lasse-tech/palaver/server/internal/store"
)

const maxChannelNameLen = 64

func validChannelName(name string) (string, bool) {
	name = strings.TrimSpace(name)
	n := utf8.RuneCountInString(name)
	return name, n > 0 && n <= maxChannelNameLen && plainLine(name)
}

// channelAccess holds the caller's permissions per channel (perm.Set.InChannel).
type channelAccess struct {
	p         principal
	overrides map[int64]perm.Set
}

// access loads the caller's channel overrides.
func (s *Server) access(ctx context.Context, p principal) (channelAccess, error) {
	if p.user.Pending {
		return channelAccess{p: p}, nil
	}
	overrides, err := s.store.ChannelPermissions(ctx, p.user.ID, p.perms)
	if err != nil {
		return channelAccess{}, err
	}
	return channelAccess{p: p, overrides: overrides}, nil
}

// in returns the caller's permissions in c: none for pending accounts;
// direct messages per store.ChannelPermissions.
func (a channelAccess) in(c store.Channel) perm.Set {
	if a.p.user.Pending {
		return 0
	}
	cp, ok := a.overrides[c.ID]
	switch {
	case ok:
		return cp
	case c.Direct:
		return 0
	default:
		return a.p.perms
	}
}

// memberView returns an admin's plain-member view (store.MemberView);
// ok is false for non-admins.
func (s *Server) memberView(ctx context.Context, p principal) (a channelAccess, ok bool, err error) {
	if p.user.Pending || p.perms&perm.Admin == 0 {
		return channelAccess{}, false, nil
	}
	base, overrides, err := s.store.MemberView(ctx, p.user.ID)
	if err != nil {
		return channelAccess{}, false, err
	}
	return channelAccess{p: principal{user: p.user, perms: base}, overrides: overrides}, true, nil
}

// canSee reports whether the caller may see c (pending accounts: landing
// channel only).
func (a channelAccess) canSee(c store.Channel) bool {
	if a.p.user.Pending {
		return c.Landing
	}
	return a.in(c).Has(perm.ViewChannel)
}

// memberPerms returns what another member may do in c; nothing for pending
// or banned accounts (store.UserPermissions).
func (s *Server) memberPerms(ctx context.Context, userID int64, c store.Channel) (perm.Set, error) {
	base, err := s.store.UserPermissions(ctx, userID)
	if err != nil {
		return 0, err
	}
	a, err := s.access(ctx, principal{user: store.User{ID: userID}, perms: base})
	if err != nil {
		return 0, err
	}
	return a.in(c), nil
}

// channelPerms returns the caller's permissions in c and visibility;
// writes the error response on failure.
func (s *Server) channelPerms(w http.ResponseWriter, r *http.Request, c store.Channel) (perm.Set, bool, bool) {
	a, err := s.access(r.Context(), caller(r.Context()))
	if err != nil {
		internalError(w, r, err)
		return 0, false, false
	}
	return a.in(c), a.canSee(c), true
}

// require answers 403 and returns false unless the caller holds need in c.
func (s *Server) require(w http.ResponseWriter, r *http.Request, c store.Channel, need perm.Set) bool {
	perms, _, ok := s.channelPerms(w, r, c)
	if !ok {
		return false
	}
	if !perms.Has(need) {
		writeError(w, http.StatusForbidden, "forbidden")
		return false
	}
	return true
}

func (s *Server) handleListChannels(w http.ResponseWriter, r *http.Request) {
	p := caller(r.Context())
	a, err := s.access(r.Context(), p)
	if err != nil {
		internalError(w, r, err)
		return
	}
	channels, err := s.store.Channels(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	activity, err := s.store.Activity(r.Context(), p.user.ID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	peers, err := s.store.DirectPeers(r.Context(), p.user.ID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	motds, err := s.store.MotdStates(r.Context(), p.user.ID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	private, err := s.store.PrivateChannels(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	member, withMember, err := s.memberView(r.Context(), p)
	if err != nil {
		internalError(w, r, err)
		return
	}
	afk, err := s.store.AFK(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	// Per channel: newest message, read marker, permissions; direct messages:
	// peer (null: removed).
	type listed struct {
		store.Channel
		LastMessageID int64 `json:"last_message_id"`
		LastReadID    int64 `json:"last_read_id"`
		// UnreadCount: others' messages after the read marker, capped at
		// store.MaxUnreadCount.
		UnreadCount int               `json:"unread_count"`
		Permissions []string          `json:"permissions"`
		Peer        *store.DirectPeer `json:"peer,omitempty"`
		// MotdRev: message of the day revision (0: none); MotdSeenRev: newest seen.
		MotdRev     int64 `json:"motd_rev"`
		MotdSeenRev int64 `json:"motd_seen_rev"`
		// Private: hidden from the default role.
		Private bool `json:"private,omitempty"`
		// MemberPermissions: admins only, plain-member view (memberView).
		MemberPermissions *[]string `json:"member_permissions,omitempty"`
	}
	visible := make([]listed, 0, len(channels))
	for _, c := range channels {
		if a.canSee(c) {
			act := activity[c.ID]
			motd := motds[c.ID]
			l := listed{
				Channel: c, LastMessageID: act.LastMessageID, LastReadID: act.LastReadID, UnreadCount: act.Unread,
				Permissions: a.in(c).List(),
				Peer:        peers[c.ID], MotdRev: motd.Rev, MotdSeenRev: motd.SeenRev, Private: private[c.ID],
			}
			if withMember {
				mp := member.in(c).List()
				l.MemberPermissions = &mp
			}
			// AFK channel: no voice rights (voiceRights).
			if isAFK(afk, c.ID) {
				l.Permissions = withoutAFK(l.Permissions)
				if l.MemberPermissions != nil {
					mp := withoutAFK(*l.MemberPermissions)
					l.MemberPermissions = &mp
				}
			}
			visible = append(visible, l)
		}
	}
	writeJSON(w, http.StatusOK, visible)
}

func (s *Server) handleCreateChannel(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind     string `json:"kind"`
		Name     string `json:"name"`
		Position int    `json:"position"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Kind != store.KindText && req.Kind != store.KindVoice {
		writeError(w, http.StatusBadRequest, "invalid_channel_kind")
		return
	}
	name, ok := validChannelName(req.Name)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_channel_name")
		return
	}
	c, err := s.store.CreateChannel(r.Context(), req.Kind, name, req.Position)
	if err != nil {
		internalError(w, r, err)
		return
	}
	s.audit(r, auditChannelCreated, inChannel(c), detail("kind", c.Kind), detail("position", c.Position))
	s.events.Publish(Event{Type: EventChannels}, s.seeing(c))
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) handleUpdateChannel(w http.ResponseWriter, r *http.Request) {
	target, _, ok := s.managedChannel(w, r)
	if !ok {
		return
	}
	var req struct {
		Name     *string `json:"name"`
		Position *int    `json:"position"`
		// UserLimit: voice channels only, 0 to maxUserLimit; 0: none.
		UserLimit *int `json:"user_limit"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Name != nil {
		name, ok := validChannelName(*req.Name)
		if !ok {
			writeError(w, http.StatusBadRequest, "invalid_channel_name")
			return
		}
		req.Name = &name
	}
	if req.UserLimit != nil && (target.Kind != store.KindVoice || *req.UserLimit < 0 || *req.UserLimit > maxUserLimit) {
		writeError(w, http.StatusBadRequest, "invalid_user_limit")
		return
	}
	c, err := s.store.UpdateChannel(r.Context(), target.ID, req.Name, req.Position, req.UserLimit)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	var opts []auditOpt
	if c.Name != target.Name {
		opts = append(opts, detail("name", change(target.Name, c.Name)))
	}
	if c.Position != target.Position {
		opts = append(opts, detail("position", change(target.Position, c.Position)))
	}
	if c.UserLimit != target.UserLimit {
		opts = append(opts, detail("user_limit", change(target.UserLimit, c.UserLimit)))
	}
	if len(opts) > 0 {
		s.audit(r, auditChannelUpdated, append([]auditOpt{inChannel(c)}, opts...)...)
	}
	s.events.Publish(Event{Type: EventChannels}, s.seeing(c))
	writeJSON(w, http.StatusOK, c)
}

// maxUserLimit caps a voice channel's user limit.
const maxUserLimit = 99

// maxReorder caps the IDs of one PUT /api/channels/order.
const maxReorder = 1000

// handleReorderChannels reorders the caller's visible channels of one kind;
// hidden ones keep their places (store.ReorderChannels).
func (s *Server) handleReorderChannels(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind string  `json:"kind"`
		IDs  []int64 `json:"ids"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Kind != store.KindText && req.Kind != store.KindVoice {
		writeError(w, http.StatusBadRequest, "invalid_channel_kind")
		return
	}
	if len(req.IDs) == 0 || len(req.IDs) > maxReorder {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	a, err := s.access(r.Context(), caller(r.Context()))
	if err != nil {
		internalError(w, r, err)
		return
	}
	channels, err := s.store.Channels(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	byID := make(map[int64]store.Channel, len(channels))
	for _, c := range channels {
		byID[c.ID] = c
	}
	names := make([]string, 0, len(req.IDs))
	for _, id := range req.IDs {
		c, ok := byID[id]
		if !ok || !a.canSee(c) {
			writeError(w, http.StatusNotFound, "not_found")
			return
		}
		names = append(names, c.Name)
	}
	err = s.store.ReorderChannels(r.Context(), req.Kind, req.IDs)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	s.audit(r, auditChannelsReordered, targetName(store.AuditServer, ""),
		detail("kind", req.Kind), detail("order", strings.Join(names, ", ")))
	s.events.Publish(Event{Type: EventChannels}, admitted)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleDeleteChannel(w http.ResponseWriter, r *http.Request) {
	c, _, ok := s.managedChannel(w, r)
	if !ok {
		return
	}
	err := s.store.DeleteChannel(r.Context(), c.ID)
	if errors.Is(err, store.ErrLanding) {
		writeError(w, http.StatusConflict, "channel_is_landing")
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	s.audit(r, auditChannelDeleted, inChannel(c), detail("kind", c.Kind))
	s.events.Publish(Event{Type: EventChannels}, admitted)
	w.WriteHeader(http.StatusNoContent)
}
