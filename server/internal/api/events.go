// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"cmp"
	"encoding/json"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/lasse-tech/palaver/server/internal/perm"
	"github.com/lasse-tech/palaver/server/internal/store"
)

// Server push over GET /api/events (#7): events name what changed, the client
// fetches details over REST. No content, except minutes updates and cursors
// (ciphertext, #120). Publish: s.events.Publish(Event{…}, audience).

// Event types.
const (
	// EventHello: connection authenticated; client reloads everything.
	EventHello = "hello"
	// EventChannels: channel list or read markers changed.
	EventChannels = "channels"
	// EventMessages: messages of ChannelID changed; Rev: newest revision if known.
	EventMessages = "messages"
	// EventMembers: member list changed.
	EventMembers = "members"
	// EventPending: accounts waiting for an admin changed (admins only).
	EventPending = "pending"
	// EventServer: server name or picture changed.
	EventServer = "server"
	// EventMe: recipient's own account changed.
	EventMe = "me"
	// EventSounds: sound list changed.
	EventSounds = "sounds"
	// EventKeys: channel keys changed. With ChannelID: keys for that channel
	// arrived. Without: someone may lack keys.
	EventKeys = "keys"
	// EventError: sent before closing a connection that failed to sign in.
	EventError = "error"
	// EventVoiceMove: recipient moved to voice channel ChannelID.
	EventVoiceMove = "voice_move"
	// EventVoiceTimeout: recipient disconnected from voice after voiceTimeout.
	EventVoiceTimeout = "voice_timeout"
	// EventMinutes: minutes MinutesID in voice channel ChannelID started or ended.
	EventMinutes = "minutes"
	// EventMinutesTemplates: the templates of voice channel ChannelID changed.
	EventMinutesTemplates = "minutes_templates"
	// EventMinutesUpdate: update Rev of minutes MinutesID by Author; Body and
	// KeyVersion unless large.
	EventMinutesUpdate = "minutes_update"
	// EventMinutesAwareness: Author's cursor in minutes MinutesID; never stored.
	EventMinutesAwareness = "minutes_awareness"
	// EventCall: a 1:1 call in direct-message channel ChannelID started or
	// stopped ringing (GET /api/calls).
	EventCall = "call"
)

// Event is one change notice.
type Event struct {
	Type      string `json:"type"`
	ChannelID int64  `json:"channel_id,omitempty"`
	Rev       int64  `json:"rev,omitempty"`
	Error     string `json:"error,omitempty"`
	// Minutes only.
	MinutesID  int64  `json:"minutes_id,omitempty"`
	Author     int64  `json:"author,omitempty"`
	KeyVersion int    `json:"key_version,omitempty"`
	Body       []byte `json:"body,omitempty"`
}

// outbound is a queued event. check is set when the connection's permissions
// were being reloaded at Publish time: the writer evaluates it after the
// reload, so a member who just lost access never receives the event.
type outbound struct {
	msg   []byte
	check audience
}

// audience decides per connection whether it gets an event.
type audience func(p principal) bool

// everyone: every signed-in account, pending ones included.
func everyone(principal) bool { return true }

// admitted: accounts that see the member list and channels.
func admitted(p principal) bool { return !p.user.Pending && p.perms.Has(perm.ViewChannel) }

// admins: admin accounts.
func admins(p principal) bool { return p.perms.Has(perm.Admin) }

// only: the given account (all of its devices).
func only(userID int64) audience {
	return func(p principal) bool { return p.user.ID == userID }
}

// seeing: accounts that may see the channel, overrides included.
func (s *Server) seeing(c store.Channel) audience {
	return func(p principal) bool { return channelAccess{p: p, overrides: p.channels}.canSee(c) }
}

// Connection timing and limits.
const (
	eventsPing     = 25 * time.Second
	eventsIdle     = 75 * time.Second
	eventsAuthWait = 3 * time.Second
	eventsWrite    = 10 * time.Second
	// Per IP (IPv6: /64): eventsBurst connections, then one per eventsEvery.
	eventsBurst = 20
	eventsEvery = 3 * time.Second
	// Max connections waiting for sign-in, in all and per IP (IPv6: /64).
	eventsSigningIn      = 64
	eventsSigningInPerIP = 8
	// Max connections per account; the oldest closes.
	eventsPerUser = 10
	// eventsReloadFailures: permission reloads that may fail in a row before the connection closes.
	eventsReloadFailures = 3
	// eventsQueue: queued events per connection; beyond that it is dropped.
	eventsQueue = 64
	// eventsMaxIn caps messages from clients.
	eventsMaxIn = 4 << 10
	// closeUnauthorized: sign-in failed or the session ended.
	closeUnauthorized = 4001
)

// hub fans events out to the open connections.
type hub struct {
	mu   sync.Mutex
	subs map[*subscriber]struct{}
	// seq numbers connections in sign-in order.
	seq uint64
	// signingIn bounds connections waiting for sign-in.
	signingIn chan struct{}
	// pending counts them per source.near and source.wide, so one source
	// cannot take the pool.
	pending map[string]int
}

// subscriber is one open connection.
type subscriber struct {
	seq     uint64
	send    chan outbound
	refresh chan struct{}
	done    chan struct{}
	once    sync.Once

	mu sync.Mutex
	p  principal
	// want counts Refresh calls, have the last one a reload has caught up
	// with; want != have: p may be stale.
	want, have uint64

	// lastAwareness: last relayed cursor (reader only).
	lastAwareness time.Time
	// reloadFailures: permission reloads failed in a row (writer only).
	reloadFailures int
}

func newHub() *hub {
	return &hub{subs: map[*subscriber]struct{}{}, signingIn: make(chan struct{}, eventsSigningIn), pending: map[string]int{}}
}

func (sub *subscriber) principal() principal {
	sub.mu.Lock()
	defer sub.mu.Unlock()
	return sub.p
}

// current returns the principal and whether it reflects every Refresh.
func (sub *subscriber) current() (principal, bool) {
	sub.mu.Lock()
	defer sub.mu.Unlock()
	return sub.p, sub.want == sub.have
}

// wanted is the Refresh count a reload starting now catches up with.
func (sub *subscriber) wanted() uint64 {
	sub.mu.Lock()
	defer sub.mu.Unlock()
	return sub.want
}

// setPrincipal stores a principal loaded after the gen-th Refresh.
func (sub *subscriber) setPrincipal(p principal, gen uint64) {
	sub.mu.Lock()
	sub.p = p
	sub.have = max(sub.have, gen)
	sub.mu.Unlock()
}

// stale marks the principal as outdated and wakes the writer to reload it.
func (sub *subscriber) stale() {
	sub.mu.Lock()
	sub.want++
	sub.mu.Unlock()
	select {
	case sub.refresh <- struct{}{}:
	default:
	}
}

// stop ends the connection (idempotent).
func (sub *subscriber) stop() {
	sub.once.Do(func() { close(sub.done) })
}

// Publish sends ev to every connection in the audience; drops connections
// with a full queue. A connection whose permissions are not reloaded since
// the last Refresh (call Refresh before Publish after a permission change) is
// judged after its reload, not by its old permissions.
func (h *hub) Publish(ev Event, to audience) {
	msg, err := json.Marshal(ev)
	if err != nil {
		slog.Error("encode event", "err", err)
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for sub := range h.subs {
		out := outbound{msg: msg}
		if p, fresh := sub.current(); !fresh {
			out.check = to
		} else if !to(p) {
			continue
		}
		select {
		case sub.send <- out:
		default:
			sub.stop()
		}
	}
}

// Refresh makes the user's connections reload their permissions now.
func (h *hub) Refresh(userID int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for sub := range h.subs {
		if sub.principal().user.ID != userID {
			continue
		}
		sub.stale()
	}
}

// RefreshAll makes every connection reload its permissions now.
func (h *hub) RefreshAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for sub := range h.subs {
		sub.stale()
	}
}

// beginSignIn holds a sign-in place for from; false if from or all places are taken.
func (h *hub) beginSignIn(from source) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.pending[from.near] >= eventsSigningInPerIP ||
		(from.wide != "" && h.pending[from.wide] >= eventsSigningInPerIP*wideFactor) {
		return false
	}
	select {
	case h.signingIn <- struct{}{}:
	default:
		return false
	}
	h.pending[from.near]++
	if from.wide != "" {
		h.pending[from.wide]++
	}
	return true
}

// endSignIn frees the place beginSignIn held.
func (h *hub) endSignIn(from source) {
	h.mu.Lock()
	defer h.mu.Unlock()
	<-h.signingIn
	for _, key := range []string{from.near, from.wide} {
		if h.pending[key]--; h.pending[key] <= 0 {
			delete(h.pending, key)
		}
	}
}

// count is the number of open connections.
func (h *hub) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}

// add registers a signed-in connection; closes the account's oldest beyond
// eventsPerUser.
func (h *hub) add(sub *subscriber) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.seq++
	sub.seq = h.seq
	user := sub.principal().user.ID
	var mine []*subscriber
	for other := range h.subs {
		if other.principal().user.ID == user {
			mine = append(mine, other)
		}
	}
	if len(mine) >= eventsPerUser {
		slices.SortFunc(mine, func(a, b *subscriber) int { return cmp.Compare(a.seq, b.seq) })
		for _, old := range mine[:len(mine)-eventsPerUser+1] {
			old.stop()
			delete(h.subs, old)
		}
	}
	h.subs[sub] = struct{}{}
}

func (h *hub) remove(sub *subscriber) {
	h.mu.Lock()
	delete(h.subs, sub)
	h.mu.Unlock()
}

// closeAll ends every connection (shutdown).
func (h *hub) closeAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for sub := range h.subs {
		sub.stop()
	}
}
