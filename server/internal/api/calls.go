// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/lasse-tech/palaver/server/internal/perm"
	"github.com/lasse-tech/palaver/server/internal/store"
)

// 1:1 calls: a call is the LiveKit room of a direct-message channel. The
// caller joins it and rings the peer; joining it as the peer answers.
// Ringing lives in memory only.

// ringFor: how long a call rings unanswered.
const ringFor = 30 * time.Second

// ringing is one call that rings.
type ringing struct {
	ChannelID int64
	Caller    int64
	Callee    int64
	Video     bool
	Started   time.Time
}

// rings are the calls that ring, by channel.
type rings struct {
	mu        sync.Mutex
	byChannel map[int64]*ringing
}

// start rings; false if the channel rings already.
func (r *rings) start(rg *ringing) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.byChannel[rg.ChannelID]; ok {
		return false
	}
	r.byChannel[rg.ChannelID] = rg
	return true
}

// stop ends the ringing of a channel if user takes part in it.
func (r *rings) stop(channelID, user int64) (*ringing, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rg, ok := r.byChannel[channelID]
	if !ok || (rg.Caller != user && rg.Callee != user) {
		return nil, false
	}
	delete(r.byChannel, channelID)
	return rg, true
}

// answer ends the ringing of a channel if user is the callee.
func (r *rings) answer(channelID, user int64) (*ringing, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rg, ok := r.byChannel[channelID]
	if !ok || rg.Callee != user {
		return nil, false
	}
	delete(r.byChannel, channelID)
	return rg, true
}

// expire ends rg if it still rings.
func (r *rings) expire(rg *ringing) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.byChannel[rg.ChannelID] != rg {
		return false
	}
	delete(r.byChannel, rg.ChannelID)
	return true
}

// of lists the calls user takes part in.
func (r *rings) of(user int64) []ringing {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []ringing{}
	for _, rg := range r.byChannel {
		if rg.Caller == user || rg.Callee == user {
			out = append(out, *rg)
		}
	}
	return out
}

// publishCall tells both ends that rg changed.
func (s *Server) publishCall(rg *ringing) {
	s.events.Publish(Event{Type: EventCall, ChannelID: rg.ChannelID}, func(p principal) bool {
		return p.user.ID == rg.Caller || p.user.ID == rg.Callee
	})
}

// callJSON is a ringing call as GET /api/calls shows it.
type callJSON struct {
	ChannelID int64     `json:"channel_id"`
	Caller    int64     `json:"caller_id"`
	Callee    int64     `json:"callee_id"`
	Video     bool      `json:"video"`
	StartedAt time.Time `json:"started_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

// handleCalls lists the ringing calls of the caller, incoming and outgoing.
func (s *Server) handleCalls(w http.ResponseWriter, r *http.Request) {
	out := []callJSON{}
	for _, rg := range s.rings.of(caller(r.Context()).user.ID) {
		out = append(out, callJSON{
			ChannelID: rg.ChannelID, Caller: rg.Caller, Callee: rg.Callee, Video: rg.Video,
			StartedAt: rg.Started, ExpiresAt: rg.Started.Add(ringFor),
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// handleRing rings the peer of a direct-message channel; the caller joins the
// call itself (POST /voice).
func (s *Server) handleRing(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Video bool `json:"video"`
	}
	if !decode(w, r, &req) {
		return
	}
	c, perms, ok := s.voiceChannel(w, r)
	if !ok {
		return
	}
	if !c.Direct {
		writeError(w, http.StatusBadRequest, "not_a_direct_channel")
		return
	}
	if !perms.Has(perm.Connect) {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	a, b, err := s.store.DirectPair(r.Context(), c.ID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	me := caller(r.Context()).user.ID
	peer := a
	if a == me {
		peer = b
	}
	rg := &ringing{ChannelID: c.ID, Caller: me, Callee: peer, Video: req.Video, Started: time.Now()}
	if !s.rings.start(rg) {
		writeError(w, http.StatusConflict, "call_ringing")
		return
	}
	time.AfterFunc(ringFor, func() {
		if s.rings.expire(rg) {
			s.publishCall(rg)
		}
	})
	s.publishCall(rg)
	w.WriteHeader(http.StatusNoContent)
}

// handleStopRing ends the ringing: the caller hangs up or the callee declines.
func (s *Server) handleStopRing(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if rg, ok := s.rings.stop(id, caller(r.Context()).user.ID); ok {
		s.publishCall(rg)
	}
	w.WriteHeader(http.StatusNoContent)
}
