// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package core

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func testRegFile(key string) string {
	k := strings.ReplaceAll(key, "/", `\`)
	return "Windows Registry Editor Version 5.00\r\n\r\n[" + k + "]\r\n\"Slot\"=dword:00000001\r\n\r\n[" + k + "\\Sub]\r\n\"Bin\"=hex:00,01,\\\r\n  02,03\r\n"
}

func regUTF16(s string) []byte {
	u := utf16.Encode([]rune(s))
	b := []byte{0xFF, 0xFE}
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	return b
}

// writeRawZip saldırganın elle hazırlayabileceği bir yedek zip'i yazar.
func writeRawZip(t *testing.T, p string, files map[string][]byte) {
	t.Helper()
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, _ := zw.Create(metaName)
	w.Write([]byte(`{"app":"SaveHarbor","game":"X","created":"` + time.Now().Format(time.RFC3339) + `"}`))
	for n, b := range files {
		w, _ := zw.Create(n)
		w.Write(b)
	}
	zw.Close()
	f.Close()
}

// 0.9.3: yedek, oyunun save kurallarının dışına (Başlangıç klasörü, başka oyun, kayıt defteri Run) yazamaz.
func TestRestoreStaysInsideRules(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	base := filepath.Join(root, "games", "Foo")
	outside := filepath.Join(root, "Startup", "evil.bat")
	v := Vars{"home": home, "base": base}
	rules := []string{"<home>/Saved Games/Foo*/**/*.sav", "<base>/Saves", "reg:HKEY_CURRENT_USER/Software/Foo"}

	imported := []string{}
	RegistryImport = func(src string) error {
		b, _ := os.ReadFile(src)
		imported = append(imported, decodeReg(b))
		return nil
	}
	defer func() { RegistryImport = nil }()

	good := testRegFile("HKEY_CURRENT_USER/Software/Foo")
	evilReg := good + "\r\n[HKEY_CURRENT_USER\\Software\\Microsoft\\Windows\\CurrentVersion\\Run]\r\n\"x\"=\"evil.exe\"\r\n"
	zp := filepath.Join(root, "x.zip")
	writeRawZip(t, zp, map[string][]byte{
		"[home]/Saved Games/FooBar/slot/a.sav":                        []byte("ok1"),
		"[base]/Saves/deep/c.dat":                                     []byte("ok2"),
		"[home]/Saved Games/FooBar/notes.txt":                         []byte("no: *.sav only"),
		"[base]/Other/x.dat":                                          []byte("no"),
		"[abs]" + filepath.ToSlash(outside):                           []byte("no"),
		"[registry]/" + regFileName("HKEY_CURRENT_USER/Software/Foo"): regUTF16(good),
		"[registry]/" + regFileName("HKEY_CURRENT_USER/Software/Microsoft/Windows/CurrentVersion/Run"): regUTF16(evilReg),
	})
	res, err := Restore(zp, v, rules)
	if err != nil {
		t.Fatal(err)
	}
	if res.Written != 3 || res.Skipped != 4 {
		t.Fatalf("written %d skipped %d", res.Written, res.Skipped)
	}
	if b, _ := os.ReadFile(filepath.Join(home, "Saved Games", "FooBar", "slot", "a.sav")); string(b) != "ok1" {
		t.Error("allowed save not written")
	}
	if b, _ := os.ReadFile(filepath.Join(base, "Saves", "deep", "c.dat")); string(b) != "ok2" {
		t.Error("allowed base save not written")
	}
	for _, p := range []string{outside, filepath.Join(base, "Other", "x.dat"), filepath.Join(home, "Saved Games", "FooBar", "notes.txt")} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("wrote outside the rules: %s", p)
		}
	}
	if len(imported) != 1 || imported[0] != good {
		t.Fatalf("registry imports: %q", imported)
	}

	// Doğru adlı ama içine yabancı anahtar gizlenmiş .reg de içe aktarılmaz.
	imported = nil
	zp2 := filepath.Join(root, "y.zip")
	writeRawZip(t, zp2, map[string][]byte{"[registry]/" + regFileName("HKEY_CURRENT_USER/Software/Foo"): regUTF16(evilReg)})
	if res, _ := Restore(zp2, v, rules); res.Written != 0 || len(imported) != 0 {
		t.Fatalf("smuggled key imported: %+v %q", res, imported)
	}
}

func TestRegFileAllowed(t *testing.T) {
	k := regKeyOf("reg:HKEY_CURRENT_USER/Software/Foo")
	cases := map[string]bool{
		testRegFile("HKEY_CURRENT_USER/Software/Foo"):                              true,
		"REGEDIT4\n[HKEY_CURRENT_USER\\Software\\Foo\\A]\n":                        true,
		"[HKEY_CURRENT_USER\\Software\\Foo]\n":                                     false, // başlık yok
		"REGEDIT4\n[HKEY_CURRENT_USER\\Software\\FooBar]\n":                        false, // kardeş anahtar
		"REGEDIT4\n[-HKEY_CURRENT_USER\\Software]\n":                               false, // üst anahtarı silme
		"REGEDIT4\n[HKEY_LOCAL_MACHINE\\Software\\Foo]\n":                          false,
		"Windows Registry Editor Version 5.00\n":                                   false, // anahtar yok
		"REGEDIT4\n  [HKEY_CURRENT_USER\\Software\\Foo]\n[HKEY_CLASSES_ROOT\\x]\n": false,
	}
	for c, want := range cases {
		if got := RegFileAllowed([]byte(c), k); got != want {
			t.Errorf("%q: got %v want %v", c, got, want)
		}
	}
	if RegFileAllowed([]byte(testRegFile("HKEY_LOCAL_MACHINE/Software/Foo")), regKeyOf("reg:HKEY_LOCAL_MACHINE/Software/Foo")) {
		t.Error("HKLM import allowed")
	}
}

func TestPathAllowedBroadRule(t *testing.T) {
	if PathAllowed("/x/y", []string{"/"}, Vars{}) || PathAllowed("C:/x", []string{"C:/"}, Vars{}) {
		t.Error("a rule covering a whole drive must not allow restores")
	}
	if PathAllowed("/oyun/saves/a", []string{"<base>/saves"}, Vars{}) {
		t.Error("unknown placeholder allowed")
	}
}
