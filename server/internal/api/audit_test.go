// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import "testing"

// auditActions: no empty or repeated entries.
func TestAuditActionsUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, a := range auditActions {
		if a == "" || seen[a] {
			t.Errorf("action %q empty or repeated", a)
		}
		seen[a] = true
	}
}

func TestPositiveParam(t *testing.T) {
	for v, want := range map[string]bool{"": true, "1": true, "200": true, "0": false, "-3": false, "x": false} {
		if _, ok := positiveParam(v); ok != want {
			t.Errorf("positiveParam(%q) ok = %v, want %v", v, ok, want)
		}
	}
}
