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

// TestWorldBackupRoundTrip 0.9.6: tek bir Minecraft dünyası (adında glob karakterleri olsa da) yedeklenir ve
// geri yüklenirken sadece o dünyanın klasörüne yazılır; aynı zip'teki başka bir dünyanın dosyaları atlanır.
func TestWorldBackupRoundTrip(t *testing.T) {
	src := t.TempDir()
	world := "My [World] (1)"
	write := func(base, rel, body string) {
		p := filepath.Join(base, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(src, "saves/"+world+"/level.dat", "L")
	write(src, "saves/"+world+"/region/r.0.0.mca", "R")
	write(src, "saves/Other/level.dat", "O")

	v := Vars{"base": src}
	rule := "<base>/saves/" + GlobEscape(world)
	items, err := Collect([]string{rule}, v, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("2 dosya bekleniyordu, %d geldi: %+v", len(items), items)
	}
	zip := filepath.Join(t.TempDir(), "w.zip")
	if err := WriteZip(zip, items, Meta{Created: time.Now(), World: world, Version: "1.21.4"}); err != nil {
		t.Fatal(err)
	}
	m, err := ReadMeta(zip)
	if err != nil || m.World != world || m.Version != "1.21.4" {
		t.Fatalf("meta: %+v %v", m, err)
	}

	// Başka bir bilgisayar: aynı dünyayı geri yükle; kural başka dünyaya izin vermiyor.
	dst := t.TempDir()
	res, err := Restore(zip, Vars{"base": dst}, []string{"<base>/saves/" + GlobEscape("Other")})
	if err != nil || res.Written != 0 || res.Skipped != 2 {
		t.Fatalf("başka dünyanın kuralıyla yazıldı: %+v %v", res, err)
	}
	res, err = Restore(zip, Vars{"base": dst}, []string{rule})
	if err != nil || res.Written != 2 {
		t.Fatalf("geri yükleme: %+v %v", res, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "saves", world, "region", "r.0.0.mca")); string(b) != "R" {
		t.Fatal("dünya dosyası yerinde değil")
	}
}
