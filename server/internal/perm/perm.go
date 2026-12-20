// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package perm defines the permission flags that roles grant.
package perm

// Set is a bit set of permissions as stored in roles.permissions.
type Set int64

// Permission flags. Persisted: never renumber.
const (
	Admin          Set = 1 << 0
	ManageChannels Set = 1 << 1
	ViewChannel    Set = 1 << 2
	SendMessages   Set = 1 << 3
	Connect        Set = 1 << 4
	Speak          Set = 1 << 5
	ScreenShare    Set = 1 << 6
	Moderate       Set = 1 << 7
	// AttachFiles: upload files to a chat (with SendMessages); not end-to-end encrypted.
	AttachFiles Set = 1 << 8
	// Camera: publish a camera track in voice channels.
	Camera Set = 1 << 9

	// last is the highest flag.
	last = Camera
)

// ChannelFlags are the flags a channel override may grant or deny.
const ChannelFlags = ViewChannel | SendMessages | Connect | Speak | ScreenShare | Moderate | AttachFiles | Camera

// InChannel applies channel overrides to role permissions s: deny, then
// allow (allow wins). Admin keeps everything.
func (s Set) InChannel(allow, deny Set) Set {
	if s&Admin != 0 {
		return s
	}
	return (s &^ (deny & ChannelFlags)) | (allow & ChannelFlags)
}

// Has reports whether s grants p. Admin implies every permission.
func (s Set) Has(p Set) bool {
	return s&Admin != 0 || s&p == p
}

// Names maps each flag to its API name.
var Names = map[Set]string{
	Admin:          "admin",
	ManageChannels: "manage_channels",
	ViewChannel:    "view_channel",
	SendMessages:   "send_messages",
	Connect:        "connect",
	Speak:          "speak",
	ScreenShare:    "screen_share",
	Moderate:       "moderate",
	AttachFiles:    "attach_files",
	Camera:         "camera",
}

// Parse turns API names into a set; ok is false for an unknown name.
func Parse(names []string) (Set, bool) {
	var s Set
	for _, n := range names {
		found := false
		for bit, name := range Names {
			if name == n {
				s |= bit
				found = true
			}
		}
		if !found {
			return 0, false
		}
	}
	return s, true
}

// Flags returns the API names of the flags set in s, admin not expanded.
func (s Set) Flags() []string {
	out := make([]string, 0, len(Names))
	for bit := Admin; bit <= last; bit <<= 1 {
		if s&bit != 0 {
			out = append(out, Names[bit])
		}
	}
	return out
}

// List returns the API names of all permissions s grants, admin expanded.
func (s Set) List() []string {
	out := make([]string, 0, len(Names))
	for bit := Admin; bit <= last; bit <<= 1 {
		if s.Has(bit) {
			out = append(out, Names[bit])
		}
	}
	return out
}
