// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/lasse-tech/palaver/server/internal/store"
)

// userTarget reads the target account of an admin action; not the caller.
func userTarget(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return 0, false
	}
	if id == caller(r.Context()).user.ID {
		writeError(w, http.StatusBadRequest, "cannot_target_self")
		return 0, false
	}
	return id, true
}

// handleBanUser bans a member: sessions end, voice is left, sign-in fails.
func (s *Server) handleBanUser(w http.ResponseWriter, r *http.Request) {
	id, ok := userTarget(w, r)
	if !ok {
		return
	}
	if err := s.store.BanUser(r.Context(), id); err != nil {
		roleError(w, r, err)
		return
	}
	s.leaveVoice(r.Context(), id)
	s.refreshDirectPeers(s.directPeers(r.Context(), id))
	s.audit(r, auditUserBanned, target(store.AuditUser, id, ""))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleUnbanUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := s.store.UnbanUser(r.Context(), id); err != nil {
		roleError(w, r, err)
		return
	}
	s.refreshDirectPeers(s.directPeers(r.Context(), id))
	s.audit(r, auditUserUnbanned, target(store.AuditUser, id, ""))
	// Members and keys again.
	s.events.Publish(Event{Type: EventMembers}, admitted)
	s.events.Publish(Event{Type: EventKeys}, admitted)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleBannedUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.store.BannedUsers(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, users)
}

// handleDeleteUser removes a member's account; their messages stay.
func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	id, ok := userTarget(w, r)
	if !ok {
		return
	}
	name := s.userName(r, id)
	peers := s.directPeers(r.Context(), id) // gone with the account
	if err := s.store.DeleteUser(r.Context(), id); err != nil {
		roleError(w, r, err)
		return
	}
	s.leaveVoice(r.Context(), id)
	s.refreshDirectPeers(peers)
	s.audit(r, auditUserDeleted, target(store.AuditUser, id, name))
	w.WriteHeader(http.StatusNoContent)
}

// leaveVoice closes the account's event connections, clears its server mute,
// removes it from voice and publishes members and keys.
func (s *Server) leaveVoice(ctx context.Context, userID int64) {
	s.events.Refresh(userID)
	s.mutes.clearUser(userID)
	if err := s.voice.RemoveEverywhere(ctx, userID); err != nil {
		slog.WarnContext(ctx, "remove from voice", "user", userID, "err", err)
	}
	s.events.Publish(Event{Type: EventMembers}, admitted)
	s.events.Publish(Event{Type: EventKeys}, admitted)
}

// directPeers returns the accounts sharing a direct-message channel with
// userID; a failure is logged and yields none.
func (s *Server) directPeers(ctx context.Context, userID int64) []int64 {
	peers, err := s.store.DirectPeerIDs(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "direct peers", "user", userID, "err", err)
	}
	return peers
}

// refreshDirectPeers reloads the peers' permissions (their send rights in the
// direct channel changed) and has them reload the channel list.
func (s *Server) refreshDirectPeers(peers []int64) {
	for _, id := range peers {
		s.events.Refresh(id)
		s.events.Publish(Event{Type: EventChannels}, only(id))
	}
}
