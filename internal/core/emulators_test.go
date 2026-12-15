// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package core

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	tm, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return tm
}

func writeFile(t *testing.T, p string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// makeSFO küçük bir PARAM.SFO üretir (yalnızca utf8 metin alanları).
func makeSFO(fields map[string]string) []byte {
	var keys []string
	for k := range fields {
		keys = append(keys, k)
	}
	var keyT, dataT []byte
	type ent struct{ ko, ln, do int }
	var ents []ent
	for _, k := range keys {
		v := fields[k] + "\x00"
		ents = append(ents, ent{len(keyT), len(v), len(dataT)})
		keyT = append(keyT, []byte(k+"\x00")...)
		dataT = append(dataT, []byte(v)...)
	}
	hdr := 20 + 16*len(keys)
	out := make([]byte, hdr)
	copy(out, "\x00PSF")
	binary.LittleEndian.PutUint32(out[4:], 0x101)
	binary.LittleEndian.PutUint32(out[8:], uint32(hdr))
	binary.LittleEndian.PutUint32(out[12:], uint32(hdr+len(keyT)))
	binary.LittleEndian.PutUint32(out[16:], uint32(len(keys)))
	for i, e := range ents {
		o := 20 + 16*i
		binary.LittleEndian.PutUint16(out[o:], uint16(e.ko))
		binary.LittleEndian.PutUint16(out[o+2:], 0x0204)
		binary.LittleEndian.PutUint32(out[o+4:], uint32(e.ln))
		binary.LittleEndian.PutUint32(out[o+8:], uint32(e.ln))
		binary.LittleEndian.PutUint32(out[o+12:], uint32(e.do))
	}
	out = append(out, keyT...)
	return append(out, dataT...)
}

// resolve kartın kurallarını bu bilgisayarda açar (uygulamadaki gibi <base>/<root>).
func resolve(t *testing.T, g EmuGame) []string {
	t.Helper()
	v := Vars{"base": g.Dir, "root": g.Root}
	var out []string
	seen := map[string]bool{}
	for _, r := range g.Rules {
		p, ok := Expand(r, v)
		if !ok {
			t.Fatalf("kural açılamadı: %s", r)
		}
		for _, f := range Glob(p) {
			if !seen[f] { // uygulamadaki Collect de aynı dosyayı bir kez alır
				seen[f] = true
				out = append(out, f)
			}
		}
	}
	return out
}

func byKey(gs []EmuGame) map[string]EmuGame {
	m := map[string]EmuGame{}
	for _, g := range gs {
		m[g.CloudKey()] = g
	}
	return m
}

func TestEmulatorForExe(t *testing.T) {
	cases := map[string]string{
		`C:\Emu\Eden\eden.exe`:                         "eden",
		`D:\x\duckstation-qt-x64-ReleaseLTCG.exe`:      "duckstation",
		`C:\PPSSPP\PPSSPPWindows64.exe`:                "ppsspp",
		`C:\xenia\xenia_canary.exe`:                    "xenia",
		`C:\PCSX2\pcsx2-qt.exe`:                        "pcsx2",
		`C:\Citra\citra-qt.exe`:                        "citra",
		`C:\Citron\citron.exe`:                         "citron",
		`C:\RetroArch-Win64\retroarch.exe`:             "retroarch",
		`C:\Program Files\Dolphin\Dolphin.exe`:         "dolphin",
		`C:\Program Files\Dolphin\DolphinTool.exe`:     "",
		`C:\RetroArch-Win64\retroarch_updater.exe`:     "",
		`C:\Games\Eden Ring\EdenRing.exe`:              "",
		`C:\Program Files\Eden\maintenancetool.exe`:    "",
		`C:\Ryujinx\Ryujinx.exe`:                       "ryujinx",
		`C:\Ryujinx\Ryujinx.Ava.exe`:                   "ryujinx",
		`C:\Ryujinx\Ryujinx.SDL2.Headless.exe`:         "ryujinx",
		`C:\Games\yuzu-windows-msvc\yuzu.exe`:          "yuzu",
		`C:\Program Files\Project64 3.0\Project64.exe`: "project64",
	}
	for exe, want := range cases {
		got := ""
		if e := EmulatorForExe(exe); e != nil {
			got = e.ID
		}
		if got != want {
			t.Errorf("%s: %q, beklenen %q", exe, got, want)
		}
	}
}

func TestScanEden(t *testing.T) {
	tmp := t.TempDir()
	ad := filepath.Join(tmp, "AppData")
	user := filepath.Join(ad, "eden")
	roms := filepath.Join(tmp, "Switch Oyunları")
	writeFile(t, filepath.Join(user, "config", "qt-config.ini"), []byte(
		"[UI]\nPaths\\gamedirs\\1\\path=SDMC\nPaths\\gamedirs\\4\\path="+filepath.ToSlash(roms)+"\nPaths\\gamedirs\\size=4\n"))
	writeFile(t, filepath.Join(roms, "Hollow Knight [0100633007D48000][v0].nsp"), []byte("x"))
	writeFile(t, filepath.Join(roms, "upd", "Celeste [01002B30028F6800][v1].nsp"), []byte("x"))
	save := filepath.Join(user, "nand", "user", "save", "0000000000000000")
	prof := "A1B2C3D4E5F60718293A4B5C6D7E8F90"
	writeFile(t, filepath.Join(save, prof, "0100633007D48000", "user1.dat"), []byte("hk"))
	writeFile(t, filepath.Join(save, prof, "01002B30028F6000", "save.dat"), []byte("c"))
	writeFile(t, filepath.Join(save, prof, "0100F2C0115B6000", "progress.sav"), []byte("z"))
	writeFile(t, filepath.Join(save, prof, "0100000000001000", "sys.dat"), []byte("s")) // sistem uygulaması (qlaunch)
	os.MkdirAll(filepath.Join(save, prof, "010000000000FFFF"), 0o755)                   // boş
	os.MkdirAll(filepath.Join(save, prof, "0100AAAAAAAAA000"), 0o755)                   // boş kayıt klasörü

	gs := byKey(ScanEmulators(EmuEnv{AppData: ad}))
	if len(gs) != 3 {
		t.Fatalf("3 oyun bekleniyordu: %+v", gs)
	}
	hk := gs["emu:eden:0100633007d48000"]
	if hk.Name != "Hollow Knight" || !strings.HasSuffix(hk.Rom, ".nsp") || hk.Dir != filepath.Join(save, prof, "0100633007D48000") {
		t.Errorf("Hollow Knight: %+v", hk)
	}
	if got := resolve(t, hk); len(got) != 1 || got[0] != hk.Dir {
		t.Errorf("kural: %v", got)
	}
	if c := gs["emu:eden:01002b30028f6000"]; c.Name != "Celeste" || c.Rom != "" {
		t.Errorf("güncelleme dosyasından ad: %+v", c)
	}
	if z := gs["emu:eden:0100f2c0115b6000"]; z.Name != "The Legend of Zelda: Tears of the Kingdom" {
		t.Errorf("yerleşik ad: %+v", z)
	}
}

func TestScanEdenPortableAndTwoProfiles(t *testing.T) {
	tmp := t.TempDir()
	exe := filepath.Join(tmp, "Eden", "eden.exe")
	writeFile(t, exe, []byte("x"))
	save := filepath.Join(tmp, "Eden", "user", "nand", "user", "save", "0000000000000000")
	old := filepath.Join(save, "11111111111111111111111111111111", "0100633007D48000", "a.dat")
	cur := filepath.Join(save, "22222222222222222222222222222222", "0100633007D48000", "a.dat")
	writeFile(t, old, []byte("eski"))
	writeFile(t, cur, []byte("yeni"))
	past := mustTime(t, "2020-01-01T00:00:00Z")
	os.Chtimes(old, past, past)
	gs := ScanEmulators(EmuEnv{Exes: map[string][]string{"eden": {exe}}})
	if len(gs) != 1 || gs[0].Dir != filepath.Dir(cur) {
		t.Fatalf("en son oynanan profil seçilmeli: %+v", gs)
	}
}

func TestScanRyujinx(t *testing.T) {
	tmp := t.TempDir()
	ad := filepath.Join(tmp, "AppData")
	r := filepath.Join(ad, "Ryujinx")
	extra := func(tid uint64, typ byte) []byte {
		b := make([]byte, 64)
		binary.LittleEndian.PutUint64(b, tid)
		b[32] = typ
		return b
	}
	acc := filepath.Join(r, "bis", "user", "save", "0000000000000001")
	writeFile(t, filepath.Join(acc, "ExtraData0"), extra(0x0100633007D48000, 1))
	writeFile(t, filepath.Join(acc, "0", "user1.dat"), []byte("x"))
	dev := filepath.Join(r, "bis", "user", "save", "0000000000000002")
	writeFile(t, filepath.Join(dev, "ExtraData0"), extra(0x0100633007D48000, 3)) // cihaz kaydı: atlanır
	writeFile(t, filepath.Join(dev, "0", "cache.dat"), []byte("x"))
	writeFile(t, filepath.Join(r, "games", "0100633007d48000", "gui", "metadata.json"), []byte(`{"title": "Hollow Knight", "favorite": false}`))
	gs := ScanEmulators(EmuEnv{AppData: ad})
	if len(gs) != 1 || gs[0].Code != "0100633007D48000" || gs[0].Name != "Hollow Knight" || gs[0].Dir != acc {
		t.Fatalf("Ryujinx: %+v", gs)
	}
}

func TestScanRPCS3AndPPSSPP(t *testing.T) {
	tmp := t.TempDir()
	exe := filepath.Join(tmp, "rpcs3", "rpcs3.exe")
	writeFile(t, exe, []byte("x"))
	sd := filepath.Join(tmp, "rpcs3", "dev_hdd0", "home", "00000001", "savedata")
	writeFile(t, filepath.Join(sd, "BLUS30443-SLOT1", "PARAM.SFO"), makeSFO(map[string]string{"TITLE": "Demon's Souls", "SUB_TITLE": "Slot 1"}))
	writeFile(t, filepath.Join(sd, "BLUS30443-SLOT1", "USR-DATA"), []byte("x"))
	writeFile(t, filepath.Join(sd, "BLUS30443DATA", "DATA"), []byte("x"))
	writeFile(t, filepath.Join(sd, "BLUS30443-SLOTX", "keep"), []byte("x"))
	writeFile(t, filepath.Join(sd, "NPUB31154AUTO", "SAVE"), []byte("x"))
	doc := filepath.Join(tmp, "Docs")
	pp := filepath.Join(doc, "PPSSPP", "PSP", "SAVEDATA")
	writeFile(t, filepath.Join(pp, "ULUS10041DATA00", "PARAM.SFO"), makeSFO(map[string]string{"TITLE": "Grand Theft Auto: Liberty City Stories"}))
	writeFile(t, filepath.Join(pp, "ULUS10041DATA00", "DATA.BIN"), []byte("x"))
	gs := byKey(ScanEmulators(EmuEnv{Documents: doc, Exes: map[string][]string{"rpcs3": {exe}}}))
	ds := gs["emu:rpcs3:blus30443"]
	if ds.Name != "Demon's Souls" {
		t.Fatalf("RPCS3: %+v", gs)
	}
	if got := resolve(t, ds); len(got) != 3 {
		t.Errorf("üç kayıt klasörü bekleniyordu: %v", got)
	}
	if _, ok := gs["emu:rpcs3:npub31154"]; !ok {
		t.Errorf("ikinci oyun yok: %+v", gs)
	}
	if g := gs["emu:ppsspp:ulus10041"]; g.Name != "Grand Theft Auto: Liberty City Stories" {
		t.Errorf("PPSSPP: %+v", g)
	}
}

func TestScanRetroArch(t *testing.T) {
	tmp := t.TempDir()
	exe := filepath.Join(tmp, "RetroArch-Win64", "retroarch.exe")
	writeFile(t, exe, []byte("x"))
	writeFile(t, filepath.Join(tmp, "RetroArch-Win64", "retroarch.cfg"), []byte("savefile_directory = \":\\saves\"\n"))
	saves := filepath.Join(tmp, "RetroArch-Win64", "saves")
	writeFile(t, filepath.Join(saves, "Super Mario World (USA).srm"), []byte("x"))
	writeFile(t, filepath.Join(saves, "Snes9x", "Super Mario World (USA).srm"), []byte("x"))
	writeFile(t, filepath.Join(saves, "Pokemon - Emerald Version (USA, Europe) [!].srm"), []byte("x"))
	writeFile(t, filepath.Join(saves, "notes.txt"), []byte("x"))
	gs := byKey(ScanEmulators(EmuEnv{Exes: map[string][]string{"retroarch": {exe}}}))
	if len(gs) != 2 {
		t.Fatalf("2 oyun bekleniyordu: %+v", gs)
	}
	smw := gs["emu:retroarch:super mario world (usa)"]
	if smw.Name != "Super Mario World" || len(resolve(t, smw)) != 2 {
		t.Errorf("SMW: %+v %v", smw, resolve(t, smw))
	}
	pk := gs["emu:retroarch:pokemon - emerald version (usa, europe) [!]"]
	if pk.Name != "Pokemon - Emerald Version" || len(resolve(t, pk)) != 1 {
		t.Errorf("köşeli parantezli ad: %+v %v", pk, resolve(t, pk))
	}
}

func TestScanDolphin(t *testing.T) {
	tmp := t.TempDir()
	doc := filepath.Join(tmp, "Docs")
	root := filepath.Join(doc, "Dolphin Emulator")
	// Wii: RMGE = 524d4745
	banner := make([]byte, 0xA0)
	copy(banner, "WIBN")
	for i, r := range "Super Mario Galaxy" {
		binary.BigEndian.PutUint16(banner[0x20+2*i:], uint16(r))
	}
	writeFile(t, filepath.Join(root, "Wii", "title", "00010000", "524d4745", "data", "banner.bin"), banner)
	writeFile(t, filepath.Join(root, "Wii", "title", "00010000", "524d4745", "data", "GameData.bin"), []byte("x"))
	// GameCube GCI
	gci := make([]byte, 0x40+0x60)
	copy(gci, "GALE01")
	binary.BigEndian.PutUint32(gci[0x3C:], 0x20)
	copy(gci[0x60:], "Super Smash Bros. Melee")
	card := filepath.Join(root, "GC", "USA", "Card A")
	writeFile(t, filepath.Join(card, "01-GALE-SuperSmashBros0110290334.gci"), gci)
	writeFile(t, filepath.Join(root, "GC", "MemoryCardB.USA.raw"), []byte("x"))
	gs := byKey(ScanEmulators(EmuEnv{Documents: doc}))
	if g := gs["emu:dolphin:wii-rmge"]; g.Name != "Super Mario Galaxy" {
		t.Errorf("Wii: %+v", gs)
	}
	g := gs["emu:dolphin:gc-usa-gale"]
	if g.Name != "Super Smash Bros. Melee" || len(resolve(t, g)) != 1 {
		t.Errorf("GCI: %+v", g)
	}
	if g := gs["emu:dolphin:gc-cards"]; !g.Shared || len(resolve(t, g)) != 1 {
		t.Errorf(".raw kart: %+v", g)
	}
}

func TestScanSharedCards(t *testing.T) {
	tmp := t.TempDir()
	doc := filepath.Join(tmp, "Docs")
	ad := filepath.Join(tmp, "AppData")
	writeFile(t, filepath.Join(doc, "PCSX2", "memcards", "Mcd001.ps2"), []byte("x"))
	writeFile(t, filepath.Join(ad, "xemu", "xemu", "xbox_hdd.qcow2"), []byte("x"))
	writeFile(t, filepath.Join(doc, "DuckStation", "memcards", "Crash Bandicoot (USA)_1.mcd"), []byte("x"))
	writeFile(t, filepath.Join(doc, "DuckStation", "memcards", "shared_card_1.mcd"), []byte("x"))
	gs := byKey(ScanEmulators(EmuEnv{Documents: doc, AppData: ad}))
	if g := gs["emu:pcsx2:memcards"]; !g.Shared || len(resolve(t, g)) != 1 {
		t.Errorf("PCSX2: %+v", gs)
	}
	if g := gs["emu:xemu:hdd"]; !g.Shared || !g.NoAuto || len(resolve(t, g)) != 1 {
		t.Errorf("xemu: %+v", g)
	}
	if g := gs["emu:duckstation:crash bandicoot (usa)"]; g.Name != "Crash Bandicoot" || len(resolve(t, g)) != 1 {
		t.Errorf("DuckStation: %+v", g)
	}
	if g := gs["emu:duckstation:shared"]; !g.Shared {
		t.Errorf("DuckStation ortak kart: %+v", g)
	}
}

func TestScanMGBAMelonDS(t *testing.T) {
	tmp := t.TempDir()
	ad := filepath.Join(tmp, "AppData")
	roms := filepath.Join(tmp, "ROMs")
	writeFile(t, filepath.Join(roms, "Pokemon Emerald.gba"), []byte("x"))
	writeFile(t, filepath.Join(roms, "Pokemon Emerald.sav"), []byte("x"))
	writeFile(t, filepath.Join(roms, "Metroid Fusion.gba"), []byte("x")) // kaydı yok
	writeFile(t, filepath.Join(ad, "mGBA", "config.ini"), []byte("[ports.qt]\nrecent.0="+filepath.Join(roms, "Pokemon Emerald.gba")+
		"\nrecent.1="+filepath.Join(roms, "Metroid Fusion.gba")+"\n"))
	exe := filepath.Join(tmp, "melonDS", "melonDS.exe")
	writeFile(t, exe, []byte("x"))
	writeFile(t, filepath.Join(roms, "Mario Kart DS.nds"), []byte("x"))
	writeFile(t, filepath.Join(roms, "Mario Kart DS.sav"), []byte("x"))
	writeFile(t, filepath.Join(tmp, "melonDS", "melonDS.toml"), []byte(`RecentROM = ["`+filepath.ToSlash(filepath.Join(roms, "Mario Kart DS.nds"))+`"]`+"\n"))
	gs := byKey(ScanEmulators(EmuEnv{AppData: ad, Exes: map[string][]string{"melonds": {exe}}}))
	if g := gs["emu:mgba:pokemon emerald"]; g.Name != "Pokemon Emerald" || g.Rom == "" || len(resolve(t, g)) != 1 {
		t.Errorf("mGBA: %+v", gs)
	}
	if _, ok := gs["emu:mgba:metroid fusion"]; ok {
		t.Error("kaydı olmayan ROM kart olmamalı")
	}
	if g := gs["emu:melonds:mario kart ds"]; len(resolve(t, g)) != 1 {
		t.Errorf("melonDS: %+v", gs)
	}
}

func TestScanCemu3DSXeniaVitaShad(t *testing.T) {
	tmp := t.TempDir()
	ad := filepath.Join(tmp, "AppData")
	doc := filepath.Join(tmp, "Docs")
	mlc := filepath.Join(ad, "Cemu", "mlc01")
	writeFile(t, filepath.Join(mlc, "usr", "save", "00050000", "101c9500", "user", "80000001", "game_data.sav"), []byte("x"))
	writeFile(t, filepath.Join(mlc, "usr", "title", "00050000", "101c9500", "meta", "meta.xml"),
		[]byte(`<menu><longname_en type="string" length="512">The Legend of Zelda
Breath of the Wild</longname_en></menu>`))
	writeFile(t, filepath.Join(ad, "Azahar", "sdmc", "Nintendo 3DS", strings.Repeat("0", 32), strings.Repeat("0", 32),
		"title", "00040000", "00055d00", "data", "00000001", "main"), []byte("x"))
	writeFile(t, filepath.Join(doc, "Xenia", "content", "E030000012345678", "4D5307E6", "00000001", "save"), []byte("x"))
	writeFile(t, filepath.Join(ad, "Vita3K", "Vita3K", "ux0", "user", "00", "savedata", "PCSE00001", "sce_sys", "x"), []byte("x"))
	writeFile(t, filepath.Join(ad, "Vita3K", "Vita3K", "ux0", "app", "PCSE00001", "sce_sys", "param.sfo"), makeSFO(map[string]string{"TITLE": "Persona 4 Golden"}))
	writeFile(t, filepath.Join(ad, "shadPS4", "savedata", "1", "CUSA00001", "SAVE0", "sce_sys", "param.sfo"), makeSFO(map[string]string{"MAINTITLE": "Bloodborne", "TITLE": "Kayıt"}))
	gs := byKey(ScanEmulators(EmuEnv{AppData: ad, Documents: doc}))
	if g := gs["emu:cemu:00050000101c9500"]; g.Name != "The Legend of Zelda Breath of the Wild" {
		t.Errorf("Cemu: %+v", gs)
	}
	if _, ok := gs["emu:azahar:0004000000055d00"]; !ok {
		t.Errorf("Azahar: %+v", gs)
	}
	if _, ok := gs["emu:xenia:4d5307e6"]; !ok {
		t.Errorf("Xenia: %+v", gs)
	}
	if g := gs["emu:vita3k:pcse00001"]; g.Name != "Persona 4 Golden" {
		t.Errorf("Vita3K: %+v", g)
	}
	if g := gs["emu:shadps4:cusa00001"]; g.Name != "Bloodborne" {
		t.Errorf("shadPS4: %+v", g)
	}
}

func TestEmuTitleMatch(t *testing.T) {
	cases := []struct {
		title, name, code string
		want              bool
	}{
		{"eden | v0.0.4 | Hollow Knight (64-bit) | 1.5.12 | Vulkan", "Hollow Knight", "0100633007D48000", true},
		{"RPCS3 0.0.35 | Vulkan | FPS: 30 | Demon's Souls [BLUS30443]", "", "BLUS30443", true},
		{"PPSSPP v1.18 - ULUS-10041 : GTA LCS", "", "ULUS10041", true},
		{"eden | v0.0.4", "Hollow Knight", "0100633007D48000", false},
		{"Dolphin 2412 | Go Vacation", "Go", "", false},
	}
	for _, c := range cases {
		if got := EmuTitleMatch(c.title, c.name, c.code); got != c.want {
			t.Errorf("%q / %q / %q: %v", c.title, c.name, c.code, got)
		}
	}
}

func TestRomTitle(t *testing.T) {
	for in, want := range map[string]string{
		"Super Mario World (USA).sfc":        "Super Mario World",
		"Legend of Zelda, The (USA) [!].nes": "Legend of Zelda, The",
		"crash_bandicoot":                    "crash bandicoot",
		"(USA).sfc":                          "(USA)",
	} {
		if got := RomTitle(in); got != want {
			t.Errorf("%q: %q, beklenen %q", in, got, want)
		}
	}
}

// Geri yükleme yalnızca kartın kendi dosyalarına yazabilmeli: başka oyunun kaydına dokunulmamalı.
func TestEmuRulesRestoreGuard(t *testing.T) {
	root := filepath.Join(t.TempDir(), "savedata")
	g := EmuGame{Dir: filepath.Join(root, "BLUS30443"), Root: root, Rules: []string{"<root>/" + esc("BLUS30443") + "*"}}
	v := Vars{"base": g.Dir, "root": g.Root}
	if !PathAllowed(filepath.Join(root, "BLUS30443-SLOT1", "USR-DATA"), g.Rules, v) {
		t.Error("kendi kayıt klasörü izinli olmalı")
	}
	if PathAllowed(filepath.Join(root, "NPUB31154AUTO", "SAVE"), g.Rules, v) {
		t.Error("başka oyunun klasörü izinli olmamalı")
	}
	ra := EmuGame{Dir: filepath.Join(root, "Mario [!]"), Root: root, Rules: []string{"<root>/" + esc("Mario [!]") + ".*"}}
	v = Vars{"base": ra.Dir, "root": ra.Root}
	if !PathAllowed(filepath.Join(root, "Mario [!].srm"), ra.Rules, v) || PathAllowed(filepath.Join(root, "Mario Kart.srm"), ra.Rules, v) {
		t.Error("RetroArch kuralı yalnızca o ROM'un dosyasını kapsamalı")
	}
}
