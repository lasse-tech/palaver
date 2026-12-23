// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import "testing"

func TestAttachmentsEnv(t *testing.T) {
	t.Setenv("PALAVER_ATTACHMENTS_MEMBER_MB", "250")
	t.Setenv("PALAVER_ATTACHMENTS_SERVER_MB", "")
	if q, err := attachmentsEnv(); err != nil || q.Member != 250<<20 || q.Server != 10<<30 {
		t.Errorf("attachmentsEnv = %+v, %v", q, err)
	}
	for _, v := range []string{"0", "-1", "1GB", "99999999999"} {
		t.Setenv("PALAVER_ATTACHMENTS_MEMBER_MB", v)
		if _, err := attachmentsEnv(); err == nil {
			t.Errorf("%q accepted", v)
		}
	}
}
