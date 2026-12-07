// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package core

import (
	"os"
	"testing"
)

func TestBundledLanList(t *testing.T) {
	b, err := os.ReadFile("../../cmd/saveharbor/lan-oyunlar.json")
	if err != nil {
		t.Fatal(err)
	}
	m, err := ParseLanList(b)
	if err != nil || len(m) < 30 {
		t.Fatal(len(m), err)
	}
	if m[GameKey("Divinity: Original Sin 2 - Definitive Edition")].State != "yes" || m[GameKey("Minecraft")].State != "yes" {
		t.Fatal("DOS2/Minecraft listede yok")
	}
}
