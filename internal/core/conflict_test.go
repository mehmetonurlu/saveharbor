// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package core

import (
	"testing"
	"time"
)

func TestCloudConflict(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 20, 0, 0, 0, time.UTC)
	me := SyncState{Host: "LAPTOP", LocalHash: "L1", BaseHash: "B1", BaseAt: t0, LastUploadAt: t0}
	cases := []struct {
		name string
		c    CloudState
		s    SyncState
		want bool
	}{
		{"own backup", CloudState{"laptop", "X", t0.Add(time.Hour)}, me, false},
		{"old backup without machine", CloudState{"", "X", t0.Add(time.Hour)}, me, false},
		{"same as local", CloudState{"DESKTOP", "L1", t0.Add(time.Hour)}, me, false},
		{"already synced", CloudState{"DESKTOP", "B1", t0.Add(time.Hour)}, me, false},
		{"older than our last sync", CloudState{"DESKTOP", "X", t0.Add(-time.Hour)}, me, false},
		{"clock skew within a minute", CloudState{"DESKTOP", "X", t0.Add(30 * time.Second)}, me, false},
		{"newer from another PC", CloudState{"DESKTOP", "X", t0.Add(2 * time.Hour)}, me, true},
		{"never synced, other PC has a save", CloudState{"DESKTOP", "X", t0}, SyncState{Host: "LAPTOP", LocalHash: "L1"}, true},
		{"uploaded after it", CloudState{"DESKTOP", "X", t0.Add(time.Hour)}, SyncState{Host: "LAPTOP", LocalHash: "L1", LastUploadAt: t0.Add(2 * time.Hour)}, false},
	}
	for _, c := range cases {
		if got := CloudConflict(c.c, c.s); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
