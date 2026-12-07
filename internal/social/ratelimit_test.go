// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package social

import (
	"testing"
	"time"
)

func TestAllowSend(t *testing.T) {
	s := &Service{}
	now := time.Unix(1_000_000, 0)
	for i := 0; i < sendBurst; i++ {
		if !s.allowSend(now.Add(time.Duration(i) * 100 * time.Millisecond)) {
			t.Fatalf("message %d should be allowed", i+1)
		}
	}
	if s.allowSend(now.Add(time.Second)) {
		t.Fatal("burst limit not enforced")
	}
	if !s.allowSend(now.Add(sendWindow + time.Second)) {
		t.Fatal("limit should reset after the window")
	}
}
