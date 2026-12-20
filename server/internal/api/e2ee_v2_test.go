// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import "testing"

// The label is signed by every client (lib/e2ee.ts); changing it breaks all bindings.
func TestIdentityBindingMessage(t *testing.T) {
	got := string(identityBindingMessage(42, []byte{0xAB}))
	if want := "palaver/identity-binding/v1|user:42|\xab"; got != want {
		t.Errorf("identityBindingMessage = %q, want %q", got, want)
	}
}
