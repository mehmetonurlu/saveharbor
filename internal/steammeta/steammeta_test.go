// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package steammeta

import "testing"

func TestMatching(t *testing.T) {
	if got := CleanName("Cyberpunk 2077™ (GOG) [v2.1]"); got != "Cyberpunk 2077" {
		t.Fatalf("clean: %q", got)
	}
	items := []SearchItem{{ID: 1, Name: "Cyberpunk 2077: Phantom Liberty"}, {ID: 1091500, Name: "Cyberpunk 2077"}}
	best, score := BestMatch(items, "Cyberpunk 2077")
	if best.ID != 1091500 || score < 0.9 {
		t.Fatalf("best %+v %.2f", best, score)
	}
	if s := Similarity("The Witcher 3: Wild Hunt - Game of the Year Edition", "The Witcher 3: Wild Hunt"); s < 0.9 {
		t.Fatalf("edition similarity %.2f", s)
	}
	if s := Similarity("Hollow Knight", "Hollow Knight: Silksong"); s >= 0.8 {
		t.Fatalf("should not match sequel: %.2f", s)
	}
}
