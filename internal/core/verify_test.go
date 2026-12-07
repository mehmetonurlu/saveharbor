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

// Yarım kalmış ya da bozulmuş bir zip yedek sayılmamalı ve ondan geri yükleme yapılmamalı (0.9.1).
func TestVerifyZip(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "save.dat")
	data := make([]byte, 64<<10)
	for i := range data {
		data[i] = byte(i * 7)
	}
	if err := os.WriteFile(src, data, 0o644); err != nil {
		t.Fatal(err)
	}
	items := []FileItem{{Abs: src, Portable: "<home>/save.dat", Size: int64(len(data)), Mod: time.Now()}}
	zp := filepath.Join(dir, "b.zip")
	if err := WriteZip(zp, items, Meta{Game: "X", Created: time.Now(), PlaySeconds: 3600}); err != nil {
		t.Fatal(err)
	}
	if err := VerifyZip(zp); err != nil {
		t.Fatalf("good zip rejected: %v", err)
	}
	if m, err := ReadMeta(zp); err != nil || m.PlaySeconds != 3600 {
		t.Fatalf("meta: %+v %v", m, err)
	}
	b, _ := os.ReadFile(zp)

	// yarım dosya
	half := filepath.Join(dir, "half.zip")
	_ = os.WriteFile(half, b[:len(b)/2], 0o644)
	if VerifyZip(half) == nil {
		t.Error("truncated zip accepted")
	}
	// ortasında bir bayt bozuk (CRC tutmamalı)
	bad := append([]byte(nil), b...)
	bad[len(bad)/3] ^= 0xFF
	badp := filepath.Join(dir, "bad.zip")
	_ = os.WriteFile(badp, bad, 0o644)
	if VerifyZip(badp) == nil {
		t.Error("corrupted zip accepted")
	}
	// bozuk yedekten geri yükleme hiçbir dosyaya dokunmamalı
	out := t.TempDir()
	if _, err := Restore(badp, Vars{"home": out}, []string{"<home>/save.dat"}); err == nil {
		t.Error("restore from a corrupted zip should fail")
	}
	if _, err := os.Stat(filepath.Join(out, "save.dat")); err == nil {
		t.Error("corrupted restore wrote a file")
	}
}
