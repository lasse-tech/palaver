// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"errors"
	"net/http"

	"github.com/lasse-tech/palaver/server/internal/perm"
	"github.com/lasse-tech/palaver/server/internal/store"
)

// handleOpenDirect returns or creates the caller's direct-message channel
// with an admitted, unbanned member or with themselves; not for pending
// accounts or without write permission.
func (s *Server) handleOpenDirect(w http.ResponseWriter, r *http.Request) {
	p := caller(r.Context())
	if p.user.Pending || !p.perms.Has(perm.SendMessages) {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	var req struct {
		UserID int64 `json:"user_id"`
	}
	if !decode(w, r, &req) {
		return
	}
	c, created, err := s.store.OpenDirect(r.Context(), p.user.ID, req.UserID)
	if errors.Is(err, store.ErrNoDirectPeer) {
		writeError(w, http.StatusBadRequest, "invalid_direct_peer")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	if created {
		// Both members reload permissions and channel list.
		members := []int64{p.user.ID}
		if req.UserID != p.user.ID {
			members = append(members, req.UserID)
		}
		for _, id := range members {
			s.events.Refresh(id)
			s.events.Publish(Event{Type: EventChannels}, only(id))
		}
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, c)
}
