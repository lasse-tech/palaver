// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/lasse-tech/palaver/server/internal/perm"
	"github.com/lasse-tech/palaver/server/internal/store"
)

const maxRoleNameLen = 32

// roleJSON is a role as the API shows it.
type roleJSON struct {
	ID          int64    `json:"id"`
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"`
	Position    int      `json:"position"`
	IsDefault   bool     `json:"is_default"`
	Members     int      `json:"members"`
	// Title: the name is shown next to holders' names.
	Title bool `json:"title"`
}

func validRoleName(name string) (string, bool) {
	name = strings.TrimSpace(name)
	n := utf8.RuneCountInString(name)
	return name, n > 0 && n <= maxRoleNameLen && plainLine(name)
}

// roleError answers the store errors of role changes.
func roleError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found")
	case errors.Is(err, store.ErrRoleNameTaken):
		writeError(w, http.StatusConflict, "role_name_taken")
	case errors.Is(err, store.ErrDefaultRole):
		writeError(w, http.StatusConflict, "role_is_default")
	case errors.Is(err, store.ErrLastAdmin):
		writeError(w, http.StatusConflict, "last_admin")
	default:
		internalError(w, r, err)
	}
}

func (s *Server) handleRoles(w http.ResponseWriter, r *http.Request) {
	roles, err := s.store.Roles(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	out := make([]roleJSON, 0, len(roles))
	for _, ro := range roles {
		out = append(out, roleJSON{
			ID: ro.ID, Name: ro.Name, Permissions: ro.Permissions.Flags(), Position: ro.Position,
			IsDefault: ro.IsDefault, Members: ro.Members, Title: ro.Title,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateRole(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string   `json:"name"`
		Permissions []string `json:"permissions"`
		Position    int      `json:"position"`
		Title       bool     `json:"title"`
	}
	if !decode(w, r, &req) {
		return
	}
	name, ok := validRoleName(req.Name)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_role_name")
		return
	}
	perms, ok := perm.Parse(req.Permissions)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_permissions")
		return
	}
	ro, err := s.store.CreateRole(r.Context(), name, perms, req.Position, req.Title)
	if err != nil {
		roleError(w, r, err)
		return
	}
	s.audit(r, auditRoleCreated, target(store.AuditRole, ro.ID, ro.Name),
		detail("permissions", ro.Permissions.Flags()), detail("position", ro.Position))
	writeJSON(w, http.StatusCreated, roleJSON{
		ID: ro.ID, Name: ro.Name, Permissions: ro.Permissions.Flags(), Position: ro.Position, Title: ro.Title,
	})
}

func (s *Server) handleUpdateRole(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req struct {
		Name        *string   `json:"name"`
		Permissions *[]string `json:"permissions"`
		Position    *int      `json:"position"`
		Title       *bool     `json:"title"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Name != nil {
		name, ok := validRoleName(*req.Name)
		if !ok {
			writeError(w, http.StatusBadRequest, "invalid_role_name")
			return
		}
		req.Name = &name
	}
	var perms *perm.Set
	if req.Permissions != nil {
		p, ok := perm.Parse(*req.Permissions)
		if !ok {
			writeError(w, http.StatusBadRequest, "invalid_permissions")
			return
		}
		perms = &p
	}
	old, known := s.roles(r)[id]
	if err := s.store.UpdateRole(r.Context(), id, req.Name, perms, req.Position, req.Title); err != nil {
		roleError(w, r, err)
		return
	}
	s.permissionsChanged(r.Context(), s.roleHolders(r.Context(), id))
	// Changed fields only; all given fields if the old role is unknown.
	var opts []auditOpt
	if req.Name != nil && (!known || *req.Name != old.Name) {
		opts = append(opts, detail("name", change(old.Name, *req.Name)))
	}
	if perms != nil && (!known || *perms != old.Permissions) {
		opts = append(opts, detail("permissions", change(old.Permissions.Flags(), perms.Flags())))
	}
	if req.Position != nil && (!known || *req.Position != old.Position) {
		opts = append(opts, detail("position", change(old.Position, *req.Position)))
	}
	if req.Title != nil && (!known || *req.Title != old.Title) {
		opts = append(opts, detail("title", change(old.Title, *req.Title)))
	}
	if len(opts) > 0 {
		s.audit(r, auditRoleUpdated, append([]auditOpt{target(store.AuditRole, id, "")}, opts...)...)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleDeleteRole(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	old := s.roles(r)[id]
	// Holders before deletion.
	affected := s.roleHolders(r.Context(), id)
	if err := s.store.DeleteRole(r.Context(), id); err != nil {
		roleError(w, r, err)
		return
	}
	s.permissionsChanged(r.Context(), affected)
	s.audit(r, auditRoleDeleted, target(store.AuditRole, id, old.Name), detail("members", old.Members))
	w.WriteHeader(http.StatusNoContent)
}

// handleSetUserRoles replaces the roles of a member.
func (s *Server) handleSetUserRoles(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req struct {
		RoleIDs []int64 `json:"role_ids"`
	}
	if !decode(w, r, &req) {
		return
	}
	roles := s.roles(r)
	held, err := s.store.UserRoles(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	if err := s.store.SetUserRoles(r.Context(), id, req.RoleIDs); err != nil {
		roleError(w, r, err)
		return
	}
	s.permissionsChanged(r.Context(), accounts{ids: []int64{id}})
	s.audit(r, auditUserRoles, target(store.AuditUser, id, ""),
		detail("roles", change(roleNames(roles, held[id]), roleNames(roles, req.RoleIDs))))
	w.WriteHeader(http.StatusNoContent)
}

// accounts are the accounts a permission change touches: all, or ids (none: nobody).
type accounts struct {
	all bool
	ids []int64
}

// roleHolders are the accounts holding one of the roles; all for the default
// role or on a read error.
func (s *Server) roleHolders(ctx context.Context, roleIDs ...int64) accounts {
	defaultID, err := s.store.DefaultRoleID(ctx)
	if err != nil {
		slog.WarnContext(ctx, "role holders", "err", err)
		return accounts{all: true}
	}
	if slices.Contains(roleIDs, defaultID) {
		return accounts{all: true}
	}
	held, err := s.store.UserRoles(ctx)
	if err != nil {
		slog.WarnContext(ctx, "role holders", "err", err)
		return accounts{all: true}
	}
	var out accounts
	for user, roles := range held {
		for _, id := range roleIDs {
			if slices.Contains(roles, id) {
				out.ids = append(out.ids, user)
				break
			}
		}
	}
	return out
}

// permissionsChanged reloads permissions of touched accounts, publishes me to
// them and members and keys to all admitted clients, then refreshes voice.
func (s *Server) permissionsChanged(ctx context.Context, touched accounts) {
	if touched.all {
		s.events.RefreshAll()
		s.events.Publish(Event{Type: EventMe}, admitted)
	} else if len(touched.ids) > 0 {
		for _, id := range touched.ids {
			s.events.Refresh(id)
		}
		s.events.Publish(Event{Type: EventMe}, func(p principal) bool { return slices.Contains(touched.ids, p.user.ID) })
	}
	s.events.Publish(Event{Type: EventMembers}, admitted)
	s.events.Publish(Event{Type: EventKeys}, admitted)
	s.refreshVoice(ctx)
}

// refreshVoice applies current permissions to all voice participants:
// disconnects or updates publish rights. Errors are logged only.
func (s *Server) refreshVoice(ctx context.Context) {
	occupancy, err := s.voice.Occupancy(ctx)
	if err != nil {
		// Logged once by voice.Issuer.
		slog.DebugContext(ctx, "refresh voice permissions", "err", err)
		return
	}
	s.applyVoice(ctx, occupancy, true)
}
