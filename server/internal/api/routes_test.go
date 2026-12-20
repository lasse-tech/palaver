// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import "testing"

// New registers all routes; conflicting patterns panic.
func TestRoutes(_ *testing.T) {
	New(nil, nil, Options{})
}
