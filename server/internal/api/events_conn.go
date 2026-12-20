// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"golang.org/x/net/websocket"

	"github.com/lasse-tech/palaver/server/internal/store"
)

// handleEvents upgrades to a WebSocket. Sign-in: first message
// {"type": "auth", "token": "…"}. Any origin. Limited per IP and while
// signing in.
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	from := ipKey(s.guards.clientIP(r))
	if ok, wait := s.guards.events.Take(from); !ok {
		writeTooMany(w, wait)
		return
	}
	if !s.events.beginSignIn(from) {
		writeTooMany(w, busyRetry)
		return
	}
	var once sync.Once
	signedIn := func() { once.Do(func() { s.events.endSignIn(from) }) }
	defer signedIn()
	websocket.Server{
		Handshake: func(*websocket.Config, *http.Request) error { return nil },
		Handler:   eventsConn{s: s, signedIn: signedIn}.serve,
	}.ServeHTTP(w, r)
}

// eventsConn is one upgraded connection; signedIn runs once sign-in is over.
type eventsConn struct {
	s        *Server
	signedIn func()
}

// serve runs the connection until either side ends it.
func (e eventsConn) serve(conn *websocket.Conn) {
	s, signedIn := e.s, e.signedIn
	defer func() { _ = conn.Close() }()
	conn.MaxPayloadBytes = eventsMaxIn
	ctx := conn.Request().Context()
	p, ok := s.eventsSignIn(ctx, conn)
	signedIn()
	if !ok {
		return
	}
	sub := &subscriber{
		send:    make(chan outbound, eventsQueue),
		refresh: make(chan struct{}, 1),
		done:    make(chan struct{}),
		p:       p,
	}
	s.events.add(sub)
	defer s.events.remove(sub)

	go s.readEvents(conn, sub)
	s.writeEvents(ctx, conn, sub)
}

// eventsSignIn reads the first message and checks its session token.
func (s *Server) eventsSignIn(ctx context.Context, conn *websocket.Conn) (principal, bool) {
	fail := func() (principal, bool) {
		_ = writeEvent(conn, Event{Type: EventError, Error: "unauthenticated"})
		_ = writeRaw(conn, websocket.CloseFrame, closePayload(closeUnauthorized))
		return principal{}, false
	}
	if err := conn.SetReadDeadline(time.Now().Add(eventsAuthWait)); err != nil {
		return principal{}, false
	}
	var msg struct {
		Type  string `json:"type"`
		Token string `json:"token"`
	}
	if err := websocket.JSON.Receive(conn, &msg); err != nil || msg.Type != "auth" || msg.Token == "" {
		return fail()
	}
	p, err := s.sessionPrincipal(ctx, msg.Token)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			slog.ErrorContext(ctx, "events sign-in", "err", err)
		}
		return fail()
	}
	if err := writeEvent(conn, Event{Type: EventHello}); err != nil {
		return principal{}, false
	}
	return p, true
}

// sessionPrincipal looks up the account behind a session token, with its
// channel permissions.
func (s *Server) sessionPrincipal(ctx context.Context, token string) (principal, error) {
	user, perms, err := s.sessionUser(ctx, token)
	if err != nil {
		return principal{}, err
	}
	p := principal{user: user, perms: perms, token: token}
	if !user.Pending {
		if p.channels, err = s.store.ChannelPermissions(ctx, user.ID, perms); err != nil {
			return principal{}, err
		}
	}
	return p, nil
}

// readEvents handles client messages (presence, minutes cursors); ends the
// connection on EOF or after eventsIdle.
func (s *Server) readEvents(conn *websocket.Conn, sub *subscriber) {
	defer sub.stop()
	for {
		if err := conn.SetReadDeadline(time.Now().Add(eventsIdle)); err != nil {
			return
		}
		var msg struct {
			Type   string `json:"type"`
			Status string `json:"status"`
			// Idle: seconds without input (desktop app).
			Idle *int `json:"idle"`
			// Activity: current game (desktop app).
			Activity string `json:"activity"`
			// Minutes cursor (type "minutes_awareness").
			ChannelID  int64  `json:"channel_id"`
			MinutesID  int64  `json:"minutes_id"`
			KeyVersion int    `json:"key_version"`
			Body       []byte `json:"body"`
		}
		if err := websocket.JSON.Receive(conn, &msg); err != nil {
			if !errors.Is(err, io.EOF) {
				slog.Debug("events read", "err", err)
			}
			return
		}
		if msg.Type == EventMinutesAwareness {
			s.relayAwareness(conn.Request().Context(), sub, msg.ChannelID, msg.MinutesID, msg.KeyVersion, msg.Body)
			continue
		}
		activity, ok := validActivity(msg.Activity)
		if msg.Type == "presence" && validStatus(msg.Status) && ok {
			pr := sub.principal()
			s.setPresence(pr.user, pr.token, msg.Status, msg.Idle, activity)
		}
	}
}

// writeEvents is the connection's only writer: events, pings, permission
// reloads.
func (s *Server) writeEvents(ctx context.Context, conn *websocket.Conn, sub *subscriber) {
	ticker := time.NewTicker(eventsPing)
	defer ticker.Stop()
	for {
		select {
		case <-sub.done:
			return
		case <-ctx.Done():
			return
		case out := <-sub.send:
			if out.check != nil {
				// Queued while the principal was stale: reload first, again
				// if another Refresh came meanwhile; still stale (database
				// error): drop rather than judge by old rights.
				for range eventsReloadFailures {
					if _, fresh := sub.current(); fresh {
						break
					}
					select {
					case <-sub.refresh:
					default:
					}
					failures := sub.reloadFailures
					if !s.reloadSubscriber(ctx, conn, sub) {
						return
					}
					if sub.reloadFailures > failures {
						break
					}
				}
				p, fresh := sub.current()
				if !fresh || !out.check(p) {
					continue
				}
			}
			if err := writeRaw(conn, websocket.TextFrame, out.msg); err != nil {
				return
			}
		case <-sub.refresh:
			if !s.reloadSubscriber(ctx, conn, sub) {
				return
			}
		case <-ticker.C:
			if !s.reloadSubscriber(ctx, conn, sub) {
				return
			}
			if err := writeRaw(conn, websocket.PingFrame, nil); err != nil {
				return
			}
		}
	}
}

// reloadSubscriber re-reads the connection's account and permissions;
// returns false for an ended session.
func (s *Server) reloadSubscriber(ctx context.Context, conn *websocket.Conn, sub *subscriber) bool {
	gen := sub.wanted()
	p, err := s.sessionPrincipal(ctx, sub.principal().token)
	if errors.Is(err, store.ErrNotFound) {
		_ = writeEvent(conn, Event{Type: EventError, Error: "unauthenticated"})
		_ = writeRaw(conn, websocket.CloseFrame, closePayload(closeUnauthorized))
		return false
	}
	if err != nil {
		slog.WarnContext(ctx, "events reload", "err", err)
		// Stale meanwhile: channel events wait or drop (writeEvents); after a few failures in a row, the
		// client reconnects instead.
		sub.reloadFailures++
		return sub.reloadFailures < eventsReloadFailures
	}
	sub.reloadFailures = 0
	sub.setPrincipal(p, gen)
	return true
}

// writeEvent sends one event as a text frame.
func writeEvent(conn *websocket.Conn, ev Event) error {
	msg, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	return writeRaw(conn, websocket.TextFrame, msg)
}

// writeRaw sends one frame; connection's writer only.
func writeRaw(conn *websocket.Conn, frame byte, payload []byte) error {
	if err := conn.SetWriteDeadline(time.Now().Add(eventsWrite)); err != nil {
		return err
	}
	conn.PayloadType = frame
	_, err := conn.Write(payload)
	return err
}

// closePayload is a close frame's body: the status code.
func closePayload(code uint16) []byte {
	return binary.BigEndian.AppendUint16(nil, code)
}
