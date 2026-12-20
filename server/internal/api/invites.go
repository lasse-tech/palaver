// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/lasse-tech/palaver/server/internal/auth"
	"github.com/lasse-tech/palaver/server/internal/store"
)

// Invite limits.
const (
	maxInviteUses     = 100
	maxInviteLifetime = 30 * 24 * time.Hour
)

func (s *Server) handleCreateInvite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Role       string `json:"role"`
		MaxUses    int    `json:"max_uses"`
		ValidHours int    `json:"valid_hours"`
		// Bot: accounts made with it are bots.
		Bot bool `json:"bot"`
	}
	if !decode(w, r, &req) {
		return
	}
	lifetime := time.Duration(req.ValidHours) * time.Hour
	if req.MaxUses < 1 || req.MaxUses > maxInviteUses || lifetime <= 0 || lifetime > maxInviteLifetime {
		writeError(w, http.StatusBadRequest, "invalid_invite_limits")
		return
	}
	var roleID int64
	var err error
	if req.Role == "" {
		roleID, err = s.store.DefaultRoleID(r.Context())
	} else {
		roleID, err = s.store.RoleID(r.Context(), req.Role)
	}
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusBadRequest, "unknown_role")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}

	code, hash := auth.NewToken()
	expiresAt := time.Now().Add(lifetime)
	creator := caller(r.Context()).user.ID
	if err := s.store.CreateInvite(r.Context(), hash, roleID, &creator, req.MaxUses, expiresAt, req.Bot); err != nil {
		internalError(w, r, err)
		return
	}
	// Code not logged.
	s.audit(r, auditInviteCreated, target(store.AuditRole, roleID, ""),
		detail("max_uses", req.MaxUses), detail("valid_hours", req.ValidHours), detail("bot", req.Bot))
	writeJSON(w, http.StatusCreated, struct {
		Code      string    `json:"code"`
		ExpiresAt time.Time `json:"expires_at"`
	}{code, expiresAt})
}

// inviteEntry is an open invite for the admins' list; never the code.
type inviteEntry struct {
	ID        int64       `json:"id"`
	Role      roleRef     `json:"role"`
	Bot       bool        `json:"bot"`
	Creator   *creatorRef `json:"created_by"`
	Uses      int         `json:"uses"`
	MaxUses   int         `json:"max_uses"`
	ExpiresAt time.Time   `json:"expires_at"`
	CreatedAt time.Time   `json:"created_at"`
}

type roleRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// creatorRef names who made an invite; nil: the command line.
type creatorRef struct {
	ID          int64  `json:"id"`
	DisplayName string `json:"display_name"`
}

func creatorOf(id *int64, name string) *creatorRef {
	if id == nil {
		return nil
	}
	return &creatorRef{ID: *id, DisplayName: name}
}

// handleInvites lists the usable invites.
func (s *Server) handleInvites(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.Invites(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	out := make([]inviteEntry, 0, len(list))
	for _, v := range list {
		out = append(out, inviteEntry{
			ID: v.ID, Role: roleRef{ID: v.RoleID, Name: v.RoleName}, Bot: v.Bot,
			Creator: creatorOf(v.CreatorID, v.CreatorName), Uses: v.Uses, MaxUses: v.MaxUses,
			ExpiresAt: v.ExpiresAt, CreatedAt: v.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// handleRevokeInvite deletes an invite.
func (s *Server) handleRevokeInvite(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	v, err := s.store.DeleteInvite(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	s.audit(r, auditInviteRevoked, target(store.AuditRole, v.RoleID, v.RoleName), detail("bot", v.Bot))
	w.WriteHeader(http.StatusNoContent)
}
