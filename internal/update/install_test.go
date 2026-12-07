// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package update

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNetSetupAction(t *testing.T) {
	cases := []struct{ inst, setup, want string }{
		{"", "0.8.2", NetInstall},
		{"  ", "0.8.2", NetInstall},
		{"0.8.0", "0.8.2", NetUpdate},
		{"0.8.1", "0.8.2", NetUpdate},
		{"0.8.2", "0.8.2", NetCurrent},
		{"0.9.0", "0.8.2", NetCurrent}, // daha yeni servisi eski kurulum ezmesin
	}
	for _, c := range cases {
		if got := NetSetupAction(c.inst, c.setup); got != c.want {
			t.Errorf("NetSetupAction(%q,%q)=%q, istenen %q", c.inst, c.setup, got, c.want)
		}
	}
}

func TestIsPortable(t *testing.T) {
	loc := `C:\Users\a\AppData\Local\Programs\SaveHarbor`
	cases := []struct {
		dir, loc string
		want     bool
	}{
		{loc, loc, false},
		{`c:\users\A\appdata\local\programs\saveharbor\`, loc, false}, // büyük/küçük harf + sondaki \
		{`C:/Users/a/AppData/Local/Programs/SaveHarbor`, loc, false},
		{`C:\Users\a\Downloads\SaveHarbor-v0.8.1-Guncelleme`, loc, true},
		{`C:\Users\a\Downloads\x`, "", true}, // hiç kurulmamış
		{`C:\Users\a\AppData\Local\Temp\Temp1_SaveHarbor.zip`, loc, true},
	}
	for _, c := range cases {
		if got := IsPortable(c.dir, c.loc); got != c.want {
			t.Errorf("IsPortable(%q,%q)=%v, istenen %v", c.dir, c.loc, got, c.want)
		}
	}
}

func TestInstallerURL(t *testing.T) {
	want := "https://github.com/u/r/releases/latest/download/SaveHarbor-Setup.exe"
	if got := InstallerURL("u/r"); got != want {
		t.Fatalf("InstallerURL=%q", got)
	}
}

// 0.8.2'den beri sürüme SaveHarbor-Kurulum.exe de eklenir: güncelleyici yine sadece Guncelleme.zip'i almalı.
func TestReleaseIgnoresInstallerAsset(t *testing.T) {
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/u/r/releases/tags/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"tag_name":"v0.8.2","body":"- x","assets":[
			{"name":"SaveHarbor-Kurulum.exe","size":14000000,"browser_download_url":"%[1]s/dl/setup"},
			{"name":"SaveHarbor-v0.8.2-Guncelleme.zip","size":7000000,"browser_download_url":"%[1]s/dl/pkg"},
			{"name":"SaveHarbor-v0.8.2-Guncelleme.zip.sig","size":10,"browser_download_url":"%[1]s/dl/sig"}]}`, srv.URL)
	})
	srv = httptest.NewServer(mux)
	defer srv.Close()
	s := &Source{Repo: "u/r", WebBase: srv.URL, APIBase: srv.URL, Client: srv.Client(), Agent: "test"}
	rel, err := s.Release(context.Background(), "v0.8.2")
	if err != nil {
		t.Fatal(err)
	}
	if rel.AssetName != "SaveHarbor-v0.8.2-Guncelleme.zip" || rel.AssetURL != srv.URL+"/dl/pkg" || rel.SigURL != srv.URL+"/dl/sig" || rel.Size != 7000000 {
		t.Fatalf("yanlış dosya seçildi: %+v", rel)
	}
}

func TestLaunchKind(t *testing.T) {
	loc := `C:\Users\a\AppData\Local\Programs\SaveHarbor`
	tmp := `C:\Users\a\AppData\Local\Temp`
	cases := []struct{ dir, loc, want string }{
		{loc, loc, LaunchInstalled},
		{`C:\Users\a\AppData\Local\Temp\Rar$EXa12345.6789`, loc, LaunchArchive},                     // WinRAR "içinden aç"
		{`C:\Users\a\AppData\Local\Temp\7zO8A1B2C3D`, "", LaunchArchive},                            // 7-Zip
		{`C:\Users\a\AppData\Local\Temp\Temp1_SaveHarbor-v0.8.1-Guncelleme.zip`, "", LaunchArchive}, // Windows Gezgini
		{`D:\WinRARTemp\Rar$EXa1.2`, loc, LaunchArchive},                                            // %TEMP% dışı ama WinRAR klasörü
		{`C:\Users\a\AppData\Local\Temp\bir_klasor`, loc, LaunchArchive},                            // %TEMP% altı her şey geçici
		{`C:\Users\a\Downloads\SaveHarbor-v0.8.1-Guncelleme`, loc, LaunchPortable},                  // çıkarılıp açılmış
		{`C:\Users\a\Downloads\SaveHarbor`, "", LaunchPortable},
		{`C:\Users\a\Desktop\Temperature`, "", LaunchPortable}, // "temp" ile başlayan normal klasör arşiv sayılmaz
	}
	for _, c := range cases {
		if got := LaunchKind(c.dir, c.loc, tmp); got != c.want {
			t.Errorf("LaunchKind(%q,%q)=%q, istenen %q", c.dir, c.loc, got, c.want)
		}
	}
}

func TestExeFromCommand(t *testing.T) {
	cases := map[string]string{
		`"C:\Users\a\AppData\Local\Temp\Rar$EXa1.2\SaveHarbor.exe" --tray`: `C:\Users\a\AppData\Local\Temp\Rar$EXa1.2\SaveHarbor.exe`,
		`C:\x\SaveHarbor.exe --tray`:                                       `C:\x\SaveHarbor.exe`,
		`"C:\x y\SaveHarbor.exe"`:                                          `C:\x y\SaveHarbor.exe`,
		``:                                                                 ``,
	}
	for in, want := range cases {
		if got := ExeFromCommand(in); got != want {
			t.Errorf("ExeFromCommand(%q)=%q, istenen %q", in, got, want)
		}
	}
}
