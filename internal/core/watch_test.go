// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWatchTargets(t *testing.T) {
	tmp := t.TempDir()
	docs := filepath.Join(tmp, "Documents")
	base := filepath.Join(tmp, "Games", "Oyun")
	mk := func(p string) {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mk(filepath.Join(docs, "My Games", "Oyun", "Saves", "slot1.sav"))
	mk(filepath.Join(base, "save", "a.dat"))
	mk(filepath.Join(base, "save", "log.txt"))
	if err := os.MkdirAll(filepath.Join(docs, "My Games"), 0o755); err != nil {
		t.Fatal(err)
	}
	v := Vars{"home": tmp, "winDocuments": docs, "base": base, "root": filepath.Dir(base)}
	rules := []string{
		"<winDocuments>/My Games/Oyun/Saves",  // klasör -> alt klasörlerle izle
		"<base>/save/*.dat",                   // dosya kalıbı -> üst klasör, sadece .dat
		"<winDocuments>/My Games/Yeni Oyun/*", // henüz yok -> My Games izlenir, ön ek süzgeciyle
		"<winDocuments>/*.cfg",                // Belgeler'in kendisi izlenmez (geniş klasör)
		"reg:HKEY_CURRENT_USER/Software/X",    // kayıt defteri izlenmez
	}
	ts := WatchTargets(rules, v, 16)
	if len(ts) != 3 {
		t.Fatalf("3 hedef bekleniyordu, %d geldi: %+v", len(ts), ts)
	}
	if !ts[0].Subtree || ts[0].Dir != filepath.Join(docs, "My Games", "Oyun", "Saves") {
		t.Errorf("klasör hedefi yanlış: %+v", ts[0])
	}
	if ts[1].Dir != filepath.Join(base, "save") || !ts[1].Relevant("b.dat") || ts[1].Relevant("log.txt") {
		t.Errorf("dosya kalıbı hedefi yanlış: %+v", ts[1])
	}
	if ts[2].Dir != filepath.Join(docs, "My Games") {
		t.Errorf("henüz olmayan save için hedef yanlış: %+v", ts[2])
	}
	if !ts[2].Relevant(filepath.Join("Yeni Oyun", "s.sav")) || !ts[2].Relevant("Yeni Oyun") || ts[2].Relevant(filepath.Join("Baska", "x")) {
		t.Errorf("ön ek süzgeci yanlış: %+v", ts[2])
	}
	if !ts[1].Relevant("") {
		t.Error("taşma (boş ad) ilgili sayılmalı")
	}
}

func TestQuickPrint(t *testing.T) {
	now := time.Now()
	a := []FileItem{{Portable: "<base>/a", Size: 1, Mod: now}}
	b := []FileItem{{Portable: "<base>/a", Size: 1, Mod: now.Add(time.Second)}}
	if QuickPrint(a) == QuickPrint(b) {
		t.Error("değişiklik zamanı farklıyken parmak izi aynı çıktı")
	}
	if QuickPrint(a) != QuickPrint([]FileItem{{Portable: "<BASE>/A", Size: 1, Mod: now}}) {
		t.Error("büyük/küçük harf parmak izini değiştirmemeli")
	}
}
