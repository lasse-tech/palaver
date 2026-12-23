// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// A flood of changes: one publish at once, one at the end of the interval.
func TestNoticeMerges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var published atomic.Int64
		n := &notice{every: membersEvery, publish: func() { published.Add(1) }}
		for range 1000 {
			n.raise()
		}
		if got := published.Load(); got != 1 {
			t.Errorf("published at once: %d, want 1", got)
		}
		time.Sleep(3 * membersEvery)
		synctest.Wait()
		if got := published.Load(); got != 2 {
			t.Errorf("published after the interval: %d, want 2", got)
		}
	})
}
