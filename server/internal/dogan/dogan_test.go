// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package dogan

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/lasse-tech/palaver/server/internal/store"
)

// TestSigningMessage pins the heartbeat message to protocol v1.
func TestSigningMessage(t *testing.T) {
	got := string(signingMessage("epsaea7hrxck19dh", 1790000000, []byte(`{"seq":1}`)))
	want := "dogan/heartbeat/v1\nepsaea7hrxck19dh\n1790000000\n" +
		"b41e95c43f388d561b146326d84e3a6b9e31c4ef32ab97c04774c31aada3246a"
	if got != want {
		t.Fatalf("signing message:\n got %q\nwant %q", got, want)
	}
}

// TestRegisterMessages pins the register and deregister messages to protocol v1.
func TestRegisterMessages(t *testing.T) {
	got := string(deregisterMessage("epsaea7hrxck19dh", 1790000000, []byte(`{"seq":1}`)))
	want := "dogan/deregister/v1\nepsaea7hrxck19dh\n1790000000\n" +
		"b41e95c43f388d561b146326d84e3a6b9e31c4ef32ab97c04774c31aada3246a"
	if got != want {
		t.Fatalf("deregister message:\n got %q\nwant %q", got, want)
	}
	key := make([]byte, 32)
	key[0] = 0xab
	got = string(registerMessage("n0nce", "https://palaver.example", key))
	want = "dogan/register/v1\nn0nce\nhttps://palaver.example\nab" + strings.Repeat("00", 31)
	if got != want {
		t.Fatalf("register message:\n got %q\nwant %q", got, want)
	}
}

// TestIconMessage pins the icon upload message to protocol v1.
func TestIconMessage(t *testing.T) {
	got := string(iconMessage("epsaea7hrxck19dh", 1790000000, []byte(`{"seq":1}`)))
	want := "dogan/icon/v1\nepsaea7hrxck19dh\n1790000000\n" +
		"b41e95c43f388d561b146326d84e3a6b9e31c4ef32ab97c04774c31aada3246a"
	if got != want {
		t.Fatalf("icon message:\n got %q\nwant %q", got, want)
	}
}

// TestWithhold checks that withheld counts are absent and named in withheld.
func TestWithhold(t *testing.T) {
	n := func(v int64) *int64 { return &v }
	hb := Heartbeat{
		Usage:  Usage{Accounts: n(9), Online: n(4), InVoice: n(2), VoiceChannelsActive: n(1), ScreenShares: n(1)},
		Health: Health{LiveKitRooms: n(1)},
	}
	withhold(&hb, store.DoganShare{Accounts: false, Online: true, Voice: false, Streams: false})
	body, err := json.Marshal(hb)
	if err != nil {
		t.Fatal(err)
	}
	got := string(body)
	for _, gone := range []string{"accounts", "in_voice", "voice_channels_active", "screen_shares", "livekit_rooms"} {
		if strings.Contains(got, `"`+gone+`":`) {
			t.Errorf("%s was sent: %s", gone, got)
		}
	}
	if !strings.Contains(got, `"online":4`) || !strings.Contains(got, `"withheld":["accounts","voice","streams"]`) {
		t.Errorf("heartbeat: %s", got)
	}
}

func TestRemoteInterval(t *testing.T) {
	for seconds, want := range map[int]time.Duration{
		-1: minInterval, 0: minInterval, 1: minInterval, 20211507185753197: maxInterval,
		120: 2 * time.Minute, 3600: maxInterval, 86400: maxInterval,
	} {
		if got := remoteInterval(seconds); got != want {
			t.Errorf("remoteInterval(%d) = %v, want %v", seconds, got, want)
		}
	}
}
