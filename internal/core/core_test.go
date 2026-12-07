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

const sampleManifest = `---
"#Archon Classic":
  files:
    <base>/Data:
      tags:
        - save
  installDir:
    Archon Classic: {}
  launch:
    <base>/Archon.exe:
      - when:
          - bit: 32
            os: windows
  steam:
    id: 337960
Cyberpunk 2077:
  cloud:
    epic: true
    gog: true
    steam: true
  files:
    <base>/r6/cache/modded:
      tags:
        - config
    <home>/Saved Games/CD Projekt Red/Cyberpunk 2077:
      tags:
        - save
      when:
        - os: windows
    <winLocalAppData>/CD Projekt Red/Cyberpunk 2077/UserSettings.json:
      tags:
        - config
      when:
        - os: windows
    <xdgData>/Cyberpunk:
      tags:
        - save
      when:
        - os: linux
  gog:
    id: 1423049311
  installDir:
    Cyberpunk 2077: {}
  steam:
    id: 1091500
"Game: With Colon":
  files:
    "<winDocuments>/My Games/Colon: Game/*.sav":
      tags:
        - save
      when:
        - os: windows
          store: steam
        - os: windows
  installDir:
    ColonGame: {}
Steam Only:
  files:
    <root>/userdata/<storeUserId>/123/remote:
      when:
        - store: steam
  steam:
    id: 123
Registry Only:
  registry:
    HKEY_CURRENT_USER/Software/Foo:
      tags:
        - save
`

func TestParseManifest(t *testing.T) {
	ix := ParseManifest(sampleManifest)
	if ix.Count() != 5 {
		for _, g := range ix.Games {
			t.Logf("%+v", g)
		}
		t.Fatalf("want 5 games, got %d", ix.Count())
	}
	e, how := ix.Find(1423049311, 0, "", "")
	if e == nil || e.Name != "Cyberpunk 2077" || how != "gog" {
		t.Fatalf("gog lookup failed: %v %s", e, how)
	}
	if len(e.Files) != 1 || e.Files[0].Path != "<home>/Saved Games/CD Projekt Red/Cyberpunk 2077" {
		t.Fatalf("cyberpunk rules: %+v", e.Files)
	}
	if e.Steam != 1091500 {
		t.Fatalf("steam id %d", e.Steam)
	}
	if e2, _ := ix.Find(0, 0, "colongame", ""); e2 == nil || e2.Name != "Game: With Colon" {
		t.Fatalf("dir lookup failed: %+v", e2)
	}
	if e3, _ := ix.Find(0, 0, "", "ARCHON classic!"); e3 == nil {
		t.Fatalf("name lookup failed")
	}
	if e4, _ := ix.Find(0, 337960, "", ""); e4 == nil || e4.Name != "#Archon Classic" {
		t.Fatalf("steam lookup failed")
	}
	tmp := filepath.Join(t.TempDir(), "ix.json")
	if err := ix.SaveIndex(tmp); err != nil {
		t.Fatal(err)
	}
	ix2, err := LoadIndex(tmp)
	if err != nil || ix2.Count() != 5 {
		t.Fatal("reload failed", err)
	}
}

func TestBackupRoundTrip(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home", "mehmet")
	base := filepath.Join(root, "games", "Foo [GOG]")
	saveDir := filepath.Join(home, "Saved Games", "Foo")
	os.MkdirAll(filepath.Join(saveDir, "slot1"), 0o755)
	os.MkdirAll(filepath.Join(base, "Saves"), 0o755)
	os.WriteFile(filepath.Join(saveDir, "slot1", "a.sav"), []byte("hello"), 0o644)
	os.WriteFile(filepath.Join(saveDir, "b.sav"), []byte("world"), 0o644)
	os.WriteFile(filepath.Join(saveDir, "readme.txt"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(base, "Saves", "c.dat"), []byte("base-save"), 0o644)

	v := Vars{"home": home, "base": base}
	rules := []string{"<home>/Saved Games/FOO*/**/*.SAV", "<base>/Saves"}
	items, err := Collect(rules, v, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		for _, it := range items {
			t.Log(it.Portable)
		}
		t.Fatalf("want 3 items got %d", len(items))
	}
	h1, _ := Hash(items)
	zp := filepath.Join(root, "b.zip")
	if err := WriteZip(zp, items, Meta{Game: "Foo", Created: time.Now(), Hash: h1}); err != nil {
		t.Fatal(err)
	}
	m, err := ReadMeta(zp)
	if err != nil || m.Hash != h1 || m.Files != 3 {
		t.Fatalf("meta %+v %v", m, err)
	}
	// Başka bir "bilgisayara" geri yükle
	home2 := filepath.Join(root, "home2", "ali")
	base2 := filepath.Join(root, "D", "Oyunlar", "Foo")
	res, err := Restore(zp, Vars{"home": home2, "base": base2}, rules)
	if err != nil || res.Written != 3 {
		t.Fatalf("restore %+v %v", res, err)
	}
	b, _ := os.ReadFile(filepath.Join(home2, "Saved Games", "Foo", "slot1", "a.sav"))
	if string(b) != "hello" {
		t.Fatalf("content %q", b)
	}
	b, _ = os.ReadFile(filepath.Join(base2, "Saves", "c.dat"))
	if string(b) != "base-save" {
		t.Fatalf("base content %q", b)
	}
	items2, _ := Collect([]string{"<home>/Saved Games/Foo/**/*.sav", "<base>/Saves"}, Vars{"home": home2, "base": base2}, 0)
	h2, _ := Hash(items2)
	if h1 != h2 {
		t.Fatalf("hash should be portable: %s vs %s", h1, h2)
	}
	if _, err := Collect(rules, v, 3); err != ErrTooBig {
		t.Fatalf("want ErrTooBig, got %v", err)
	}
}

func TestZipPaths(t *testing.T) {
	if got := PortableToZip("<winDocuments>/My Games/X/a.sav"); got != "[winDocuments]/My Games/X/a.sav" {
		t.Fatal(got)
	}
	if _, ok := ZipToPath("[home]/../../etc/passwd", Vars{"home": "/h"}); ok {
		t.Fatal("zip slip not blocked")
	}
	if _, ok := Expand("<xdgData>/x", Vars{}); ok {
		t.Fatal("unknown placeholder should fail")
	}
	p, _ := Expand("<base>/Saves", Vars{"base": "/g/Foo [GOG]*"})
	if p != "/g/Foo [[]GOG][*]/Saves" {
		t.Fatal(p)
	}
}

func TestRegistryRules(t *testing.T) {
	src := `Reg Game:
  registry:
    HKEY_CURRENT_USER/Software/RegCo/RegGame:
      tags:
        - save
    HKEY_LOCAL_MACHINE/Software/RegCo/Other:
      tags:
        - save
  steam:
    id: 42
`
	ix := ParseManifest(src)
	e, _ := ix.Find(0, 42, "")
	if e == nil || len(e.Files) != 1 || e.Files[0].Path != "reg:HKEY_CURRENT_USER/Software/RegCo/RegGame" {
		t.Fatalf("registry rule: %+v", e)
	}
	root := t.TempDir()
	stored := map[string]string{}
	RegistryExport = func(key, dst string) error { return os.WriteFile(dst, regUTF16(testRegFile(key)), 0o644) }
	RegistryImport = func(src string) error { b, _ := os.ReadFile(src); stored["x"] = string(b); return nil }
	defer func() { RegistryExport, RegistryImport = nil, nil }()
	items, err := Collect(RulesFromEntry(e), Vars{}, 0)
	if err != nil || len(items) != 1 || !items[0].Temp {
		t.Fatalf("collect %+v %v", items, err)
	}
	zp := filepath.Join(root, "r.zip")
	if err := WriteZip(zp, items, Meta{Game: "Reg", Created: time.Now()}); err != nil {
		t.Fatal(err)
	}
	Cleanup(items)
	if _, err := os.Stat(items[0].Abs); !os.IsNotExist(err) {
		t.Fatal("temp not cleaned")
	}
	res, err := Restore(zp, Vars{}, RulesFromEntry(e))
	if err != nil || res.Written != 1 || decodeReg([]byte(stored["x"])) != testRegFile("HKEY_CURRENT_USER/Software/RegCo/RegGame") {
		t.Fatalf("restore %+v %v %v", res, err, stored)
	}
}

func TestStoreRules(t *testing.T) {
	ix := ParseManifest(sampleManifest)
	e, _ := ix.Find(0, 123, "")
	if e == nil {
		t.Fatal("steam-only game missing")
	}
	if r := RulesForStore(e, "steam"); len(r) != 1 {
		t.Fatalf("steam rules: %v", r)
	}
	if r := RulesForStore(e, "gog"); len(r) != 0 {
		t.Fatalf("gog should not get steam rule: %v", r)
	}
	c, _ := ix.Find(0, 0, "colongame")
	if len(RulesForStore(c, "epic")) != 1 || len(RulesForStore(c, "")) != 1 {
		t.Fatal("rule with an any-store condition must apply everywhere")
	}
	p, ok := Expand("<root>/userdata/<storeUserId>/<storeGameId>/remote", Vars{"root": "/s", "storeGameId": "123"})
	if !ok || p != "/s/userdata/*/123/remote" {
		t.Fatal(p)
	}
}

func TestVDF(t *testing.T) {
	src := `"AppState"
{
	"appid"		"1091500"
	"name"		"Cyberpunk 2077"
	"installdir"		"Cyberpunk 2077"
	"StateFlags"		"4"
	"UserConfig" { "language" "turkish" }
}
// yorum
"libraryfolders" { "0" { "path" "C:\\Program Files (x86)\\Steam" "apps" { "1091500" "123" } } }
"UserLocalConfigStore" { "Software" { "Valve" { "Steam" { "apps" { "1091500" { "LastPlayed" "1733200000" "Playtime" "8125" } } } } } }`
	v := ParseVDF(src)
	if v.Str("AppState", "name") != "Cyberpunk 2077" || v.Str("appstate", "STATEFLAGS") != "4" {
		t.Fatalf("acf: %v", v)
	}
	if v.Str("libraryfolders", "0", "path") != `C:\Program Files (x86)\Steam` {
		t.Fatal("path escape:", v.Str("libraryfolders", "0", "path"))
	}
	if v.Str("UserLocalConfigStore", "Software", "Valve", "Steam", "Apps", "1091500", "Playtime") != "8125" {
		t.Fatal("playtime")
	}
}

func TestZipToPathTraversal(t *testing.T) {
	v := Vars{"base": "/oyun"}
	for _, bad := range []string{"[base]/../x", `[base]/..\..\x`, `[base]/a\..\..\x`, "[base]/.../x"} {
		if p, ok := ZipToPath(bad, v); ok {
			t.Errorf("%q kabul edildi: %q", bad, p)
		}
	}
	if p, ok := ZipToPath(`[base]/saves\slot1.sav`, v); !ok || filepath.ToSlash(p) != "/oyun/saves/slot1.sav" {
		t.Errorf("ters eğik çizgili ad: %q %v", p, ok)
	}
}
