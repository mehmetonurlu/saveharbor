// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package core

import (
	"net/url"
	"strings"
	"testing"
)

func TestGameKey(t *testing.T) {
	same := []string{"Divinity: Original Sin 2 - Definitive Edition", "Divinity Original Sin 2", "DIVINITY: ORIGINAL SIN 2™",
		"Divinity: Original Sin 2 Türkçe Yama 1.0"}
	for _, n := range same {
		if k := GameKey(n); k != "divinity original sin 2" {
			t.Fatalf("%q → %q", n, k)
		}
	}
	if GameKey("Divinity: Original Sin") == GameKey("Divinity: Original Sin 2") {
		t.Fatal("1 ve 2 aynı sayıldı")
	}
	if GameKey("Fallout: New Vegas GOTY Edition") != "fallout new vegas" {
		t.Fatal(GameKey("Fallout: New Vegas GOTY Edition"))
	}
	if GameKey("Age of Empires II: Definitive Edition") != "age of empires ii" {
		t.Fatal(GameKey("Age of Empires II: Definitive Edition"))
	}
}

func TestResolveLanPriority(t *testing.T) {
	list := map[string]LanInfo{"terraria": {State: "yes", Source: "list"}, "x": {State: "?", Source: "list"}}
	cases := []struct {
		name, user, pcgw, want, src string
	}{
		{"Terraria", "no", "yes", "no", "user"},
		{"Terraria", "", "no", "yes", "list"},
		{"X", "", "no", "no", "pcgw"},
		{"Bilinmeyen Oyun", "", "", "?", ""},
		{"Bilinmeyen Oyun", "", "?", "?", ""},
	}
	for _, c := range cases {
		l := ResolveLan(c.name, c.user, c.pcgw, list)
		if l.State != c.want || l.Source != c.src {
			t.Fatalf("%+v → %+v", c, l)
		}
	}
	if (LanInfo{State: "yes"}).StatusCode() != "1" || LanUnknown.StatusCode() != "?" {
		t.Fatal("durum kodu")
	}
}

func TestParsePCGW(t *testing.T) {
	yes := `{"cargoquery":[{"title":{"lan":"true","players":"4"}}]}`
	l, ok := ParsePCGW([]byte(yes))
	if !ok || l.State != "yes" || l.Players != 4 || l.Source != "pcgw" {
		t.Fatalf("%+v", l)
	}
	if l, _ := ParsePCGW([]byte(`{"cargoquery":[{"title":{"LAN play":"false"}}]}`)); l.State != "no" {
		t.Fatalf("%+v", l)
	}
	if l, _ := ParsePCGW([]byte(`{"cargoquery":[{"title":{"lan":"limited","players":"2-8"}}]}`)); l.State != "yes" || l.Players != 2 {
		t.Fatalf("%+v", l)
	}
	if _, ok := ParsePCGW([]byte(`{"cargoquery":[]}`)); ok {
		t.Fatal("boş cevap bulundu sayıldı")
	}
	u := PCGWQuery(435150, "")
	if !strings.Contains(u, url.QueryEscape(`Infobox_game.Steam_AppID HOLDS "435150"`)) {
		t.Fatal(u)
	}
	if strings.Contains(PCGWQuery(0, `Oyun" OR 1=1`), "%22+OR") {
		t.Fatal("tırnak temizlenmedi")
	}
}

func TestParseLanList(t *testing.T) {
	b := `{"v":1,"games":{"Divinity: Original Sin 2":{"lan":"yes","players":4},"Some Game":{"lan":"no"}}}`
	m, err := ParseLanList([]byte(b))
	if err != nil || m["divinity original sin 2"].State != "yes" || m["divinity original sin 2"].Players != 4 || m["some game"].State != "no" {
		t.Fatal(m, err)
	}
	if _, err := ParseLanList([]byte(`{"v":2}`)); err == nil {
		t.Fatal("bilinmeyen sürüm")
	}
}
