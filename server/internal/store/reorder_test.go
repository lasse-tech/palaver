// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"slices"
	"testing"
)

func TestReorder(t *testing.T) {
	all := []Channel{
		{ID: 1, Kind: KindText},
		{ID: 2, Kind: KindVoice},
		{ID: 3, Kind: KindText},
		{ID: 4, Kind: KindText},
		{ID: 5, Kind: KindText, Direct: true},
		{ID: 6, Kind: KindVoice},
	}
	ids := func(cs []Channel) []int64 {
		out := make([]int64, len(cs))
		for i, c := range cs {
			out[i] = c.ID
		}
		return out
	}

	// 3 stays hidden from the caller: 4 and 1 swap around it.
	got, ok := reorder(all, KindText, []int64{4, 1})
	if !ok || !slices.Equal(ids(got), []int64{4, 2, 3, 1, 5, 6}) {
		t.Errorf("reorder text = %v, %v", ids(got), ok)
	}
	got, ok = reorder(all, KindVoice, []int64{6, 2})
	if !ok || !slices.Equal(ids(got), []int64{1, 6, 3, 4, 5, 2}) {
		t.Errorf("reorder voice = %v, %v", ids(got), ok)
	}
	for _, bad := range [][]int64{{1, 2}, {1, 1}, {1, 5}, {9}} {
		if _, ok := reorder(all, KindText, bad); ok {
			t.Errorf("reorder %v accepted", bad)
		}
	}
}
