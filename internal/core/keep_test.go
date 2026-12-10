// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package core

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestLimitStatus(t *testing.T) {
	cases := []struct {
		limit, pinned int
		out           bool
		warn, full    bool
	}{
		{20, 16, false, false, false},
		{20, 17, false, true, false}, // sınırın 3 altı
		{20, 19, false, true, false},
		{20, 20, false, true, true},
		{10, 7, false, true, false},
		{10, 6, false, false, false},
		{3, 0, false, false, false},
		{3, 1, false, true, false}, // küçük sınır: ilk sabitlemeden itibaren
		{3, 3, false, true, true},
		{1, 1, false, true, true},
		{20, 500, true, false, false}, // sınırın dışında: hiç uyarı yok
	}
	for _, c := range cases {
		w, f := LimitStatus(c.limit, c.pinned, c.out)
		if w != c.warn || f != c.full {
			t.Errorf("LimitStatus(%d,%d,%v) = %v,%v; want %v,%v", c.limit, c.pinned, c.out, w, f, c.warn, c.full)
		}
	}
}

func TestPruneList(t *testing.T) {
	P, U := true, false
	// yeniden eskiye: 5 yedek, 2. ve 4. sabit
	list := []bool{U, P, U, P, U}
	if got := PruneList(list, 3, false); !reflect.DeepEqual(got, []int{2, 4}) {
		t.Fatalf("dahil, sınır 3: %v", got) // 2 sabit + en yeni 1 sabitsiz kalır
	}
	if got := PruneList(list, 3, true); got != nil {
		t.Fatalf("dışında, sınır 3: %v", got) // 3 sabitsiz zaten sınırda
	}
	if got := PruneList(list, 2, true); !reflect.DeepEqual(got, []int{4}) {
		t.Fatalf("dışında, sınır 2: %v", got)
	}
	// sabitliler sınırı aşsa bile silinmez
	if got := PruneList([]bool{P, P, P, U}, 2, false); !reflect.DeepEqual(got, []int{3}) {
		t.Fatalf("sabitler sınırı aşınca: %v", got)
	}
	if got := PruneList(nil, 5, false); got != nil {
		t.Fatalf("boş liste: %v", got)
	}
}

func TestBackupName(t *testing.T) {
	at := time.Date(2026, 12, 10, 10, 29, 5, 0, time.Local)
	got := BackupName("Minecraft", "1.21.4", "Benim Dünyam", at)
	if got != "minecraft-v1.21.4-Benim Dünyam-2026-12-10_10-29-05.zip" {
		t.Fatal(got)
	}
	if got := BackupName("Minecraft", "", `a:b/c`, at); got != "minecraft-v-unknown-a_b_c-2026-12-10_10-29-05.zip" {
		t.Fatal(got)
	}
	if VersionFolder("v1.2") != "v1.2" || VersionFolder("24w14a") != "v24w14a" || VersionFolder("  ") != UnknownVersion {
		t.Fatal("VersionFolder")
	}
	if SlotKey("v1.21.4", "New World") != "v1.21.4/new world" {
		t.Fatal("SlotKey")
	}
	long := strings.Repeat("ç", 100)
	if v := PropValue("shWorld", long); len(v) > 124-len("shWorld") || !strings.HasPrefix(long, v) {
		t.Fatal("PropValue")
	}
}

// nbt test için küçük bir NBT yazıcısı.
type nbtW struct{ bytes.Buffer }

func (w *nbtW) name(t byte, n string) {
	w.WriteByte(t)
	binary.Write(w, binary.BigEndian, uint16(len(n)))
	w.WriteString(n)
}
func (w *nbtW) str(n, v string) {
	w.name(tagString, n)
	binary.Write(w, binary.BigEndian, uint16(len(v)))
	w.WriteString(v)
}
func (w *nbtW) i32(n string, v int32) { w.name(tagInt, n); binary.Write(w, binary.BigEndian, v) }

func levelDat(withVersion bool) []byte {
	var w nbtW
	w.name(tagCompound, "")
	w.name(tagCompound, "Data")
	// atlanması gereken türler
	w.name(tagList, "ServerBrands")
	w.WriteByte(tagString)
	binary.Write(&w, binary.BigEndian, int32(2))
	for _, s := range []string{"vanilla", "fabric"} {
		binary.Write(&w, binary.BigEndian, uint16(len(s)))
		w.WriteString(s)
	}
	w.name(tagLongArray, "Junk")
	binary.Write(&w, binary.BigEndian, int32(2))
	w.Write(make([]byte, 16))
	w.name(tagCompound, "GameRules")
	w.str("doDaylightCycle", "true")
	w.WriteByte(tagEnd)
	w.i32("DataVersion", 4189)
	w.name(tagCompound, "WorldGenSettings")
	w.name(tagLong, "seed")
	binary.Write(&w, binary.BigEndian, int64(-4172144997902289642))
	w.WriteByte(tagEnd)
	if withVersion {
		w.name(tagCompound, "Version")
		w.i32("Id", 4189)
		w.str("Name", "1.21.4")
		w.WriteByte(tagEnd)
	}
	w.str("LevelName", "Benim Dünyam")
	w.WriteByte(tagEnd) // Data
	w.WriteByte(tagEnd) // kök
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	zw.Write(w.Bytes())
	zw.Close()
	return gz.Bytes()
}

func TestParseLevelDat(t *testing.T) {
	info, err := ParseLevelDat(bytes.NewReader(levelDat(true)))
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != "Benim Dünyam" || info.Version != "1.21.4" || info.DataVersion != 4189 || !info.HasSeed || info.Seed != -4172144997902289642 {
		t.Fatalf("%+v", info)
	}
	if tag := info.SeedTag(); len(tag) != 6 || tag == (WorldInfo{HasSeed: true, Seed: 1}).SeedTag() || (WorldInfo{}).SeedTag() != "" {
		t.Fatalf("SeedTag %q", tag)
	}
	info, err = ParseLevelDat(bytes.NewReader(levelDat(false)))
	if err != nil || info.Version != "" || info.Name != "Benim Dünyam" {
		t.Fatalf("eski dünya: %+v %v", info, err)
	}
	if _, err := ParseLevelDat(bytes.NewReader([]byte("not nbt"))); err == nil {
		t.Fatal("bozuk dosya kabul edildi")
	}
	b := levelDat(true)
	if _, err := ParseLevelDat(bytes.NewReader(b[:len(b)/2])); err == nil {
		t.Fatal("yarım dosya kabul edildi")
	}
}
