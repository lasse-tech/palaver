// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"errors"
	"net/http"

	"github.com/lasse-tech/palaver/server/internal/perm"
	"github.com/lasse-tech/palaver/server/internal/store"
)

// errForbidden refuses an override change the caller may not make.
var errForbidden = errors.New("forbidden")

// overrideJSON is a channel override as the API shows and takes it.
type overrideJSON struct {
	RoleID int64    `json:"role_id"`
	Allow  []string `json:"allow"`
	Deny   []string `json:"deny"`
}

// managedChannel loads the path's channel for manage_channels: not direct,
// visible to the caller. Returns the caller's permissions there.
func (s *Server) managedChannel(w http.ResponseWriter, r *http.Request) (store.Channel, perm.Set, bool) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return store.Channel{}, 0, false
	}
	c, err := s.store.Channel(r.Context(), id)
	// Direct messages: not found.
	if errors.Is(err, store.ErrNotFound) || (err == nil && c.Direct) {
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
	return c, perms, true
}

func (s *Server) handleChannelOverrides(w http.ResponseWriter, r *http.Request) {
	c, _, ok := s.managedChannel(w, r)
	if !ok {
		return
	}
	overrides, err := s.store.ChannelOverrides(r.Context(), c.ID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	out := make([]overrideJSON, 0, len(overrides))
	for _, o := range overrides {
		out = append(out, overrideJSON{RoleID: o.RoleID, Allow: o.Allow.Flags(), Deny: o.Deny.Flags()})
	}
	writeJSON(w, http.StatusOK, out)
}

// handleSetChannelOverrides replaces all overrides of a channel. Channel flags
// only (perm.ChannelFlags), no flag both allowed and denied; non-admins change
// only flags they hold in the channel.
func (s *Server) handleSetChannelOverrides(w http.ResponseWriter, r *http.Request) {
	c, perms, ok := s.managedChannel(w, r)
	if !ok {
		return
	}
	var req struct {
		Overrides []overrideJSON `json:"overrides"`
	}
	if !decode(w, r, &req) {
		return
	}
	overrides := make([]store.Override, 0, len(req.Overrides))
	for _, o := range req.Overrides {
		allow, okA := perm.Parse(o.Allow)
		deny, okD := perm.Parse(o.Deny)
		if !okA || !okD || (allow|deny)&^perm.ChannelFlags != 0 || allow&deny != 0 {
			writeError(w, http.StatusBadRequest, "invalid_permissions")
			return
		}
		overrides = append(overrides, store.Override{RoleID: o.RoleID, Allow: allow, Deny: deny})
	}
	// Judged against the overrides the write replaces, under the channel lock.
	old, err := s.store.SetChannelOverrides(r.Context(), c.ID, overrides, func(old []store.Override) error {
		if !perms.Has(perm.Admin) && changedFlags(old, overrides)&^perms != 0 {
			return errForbidden
		}
		return nil
	})
	if errors.Is(err, errForbidden) {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	if err != nil {
		roleError(w, r, err)
		return
	}
	s.permissionsChanged(r.Context(), s.roleHolders(r.Context(), changedRoles(old, overrides)...))
	if changedFlags(old, overrides) != 0 {
		roles := s.roles(r)
		s.audit(r, auditChannelOverrides, inChannel(c),
			detail("overrides", change(auditOverrides(roles, old), auditOverrides(roles, overrides))))
	}
	w.WriteHeader(http.StatusNoContent)
}

// changedRoles are the roles whose override differs between old and next.
func changedRoles(old, next []store.Override) []int64 {
	type pair struct{ allow, deny perm.Set }
	was := map[int64]pair{}
	for _, o := range old {
		was[o.RoleID] = pair{o.Allow, o.Deny}
	}
	var out []int64
	for _, o := range next {
		if p, ok := was[o.RoleID]; !ok || p != (pair{o.Allow, o.Deny}) {
			out = append(out, o.RoleID)
		}
		delete(was, o.RoleID)
	}
	for id := range was {
		out = append(out, id)
	}
	return out
}

// changedFlags are the flags whose override changes for any role between
// old and next.
func changedFlags(old, next []store.Override) perm.Set {
	type pair struct{ allow, deny perm.Set }
	byRole := map[int64]pair{}
	for _, o := range old {
		byRole[o.RoleID] = pair{o.Allow, o.Deny}
	}
	var changed perm.Set
	seen := map[int64]bool{}
	for _, o := range next {
		was := byRole[o.RoleID]
		changed |= (was.allow ^ o.Allow) | (was.deny ^ o.Deny)
		seen[o.RoleID] = true
	}
	for role, was := range byRole {
		if !seen[role] {
			changed |= was.allow | was.deny
		}
	}
	return changed
}
