// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package update

import (
	"archive/zip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.6.0", "0.7.0", -1}, {"v0.7.1", "0.7.1", 0}, {"0.7.10", "0.7.9", 1}, {"0.7", "0.7.0", 0},
		{"1.0.0", "0.99.99", 1}, {"0.7.1-beta", "0.7.1", 0}, {"bozuk", "0.1.0", -1},
	}
	for _, c := range cases {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("Compare(%q,%q)=%d, beklenen %d", c.a, c.b, got, c.want)
		}
	}
	if Normalize("v0.07.1") != "0.7.1" {
		t.Error("Normalize")
	}
}

func TestParseNotes(t *testing.T) {
	n, u := ParseNotes("[acil]\r\n- Save hatası düzeltildi\r\n- Bir şey daha")
	if !u || n != "- Save hatası düzeltildi\n- Bir şey daha" {
		t.Errorf("acil: %v %q", u, n)
	}
	n, u = ParseNotes("\n[ACİL] Drive yükleme hatası düzeltildi")
	if !u || n != "Drive yükleme hatası düzeltildi" {
		t.Errorf("ACİL tek satır: %v %q", u, n)
	}
	n, u = ParseNotes("- Yeni tema\n- [acil] değil bu")
	if u || !strings.HasPrefix(n, "- Yeni tema") {
		t.Errorf("normal: %v %q", u, n)
	}
}

func makeZip(t *testing.T, path string, files map[string]string) {
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for n, c := range files {
		w, _ := zw.Create(n)
		w.Write([]byte(c))
	}
	zw.Close()
	f.Close()
}

func TestSignVerify(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	dir := t.TempDir()
	pkg := filepath.Join(dir, "p.zip")
	makeZip(t, pkg, map[string]string{"SaveHarbor.exe": "yeni"})
	sum, _ := FileSHA256(pkg)
	sig := Sign(priv, "0.7.1", sum)
	keys := ParsePublicKeys([]string{"ed25519:" + base64.StdEncoding.EncodeToString(pub)})
	if len(keys) != 1 {
		t.Fatal("anahtar okunamadı")
	}
	if err := Verify(pkg, []byte(sig), "v0.7.1", keys); err != nil {
		t.Fatalf("geçerli imza reddedildi: %v", err)
	}
	if err := Verify(pkg, []byte(sig), "0.7.2", keys); err == nil {
		t.Error("başka sürüm kabul edildi")
	}
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	if err := Verify(pkg, []byte(sig), "0.7.1", []ed25519.PublicKey{other}); err == nil {
		t.Error("yabancı anahtar kabul edildi")
	}
	os.WriteFile(pkg, []byte("kurcalanmış"), 0o644)
	if err := Verify(pkg, []byte(sig), "0.7.1", keys); err == nil {
		t.Error("değiştirilmiş dosya kabul edildi")
	}
	// anahtar dosyası gidiş-dönüş
	back, err := ParsePrivateKey([]byte(FormatPrivateKey(priv)))
	if err != nil || !back.Equal(priv) {
		t.Fatalf("anahtar dosyası: %v", err)
	}
}

func TestExtractSwap(t *testing.T) {
	dir := t.TempDir()
	pkg := filepath.Join(dir, "p.zip")
	makeZip(t, pkg, map[string]string{"SaveHarbor.exe": "yeni"})
	staged := filepath.Join(dir, "staged")
	files, err := Extract(pkg, staged)
	if err != nil || len(files) != 1 {
		t.Fatalf("extract: %v %v", files, err)
	}
	inst := filepath.Join(dir, "inst")
	os.MkdirAll(inst, 0o755)
	os.WriteFile(filepath.Join(inst, "SaveHarbor.exe"), []byte("eski"), 0o644)
	undo, err := Swap(staged, inst, files)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(inst, "SaveHarbor.exe")); string(b) != "yeni" {
		t.Fatal("yeni dosya yerinde değil")
	}
	if b, _ := os.ReadFile(filepath.Join(inst, "SaveHarbor.exe.old")); string(b) != "eski" {
		t.Fatal("eski dosya .old olmadı")
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(inst, "SaveHarbor.exe")); string(b) != "eski" {
		t.Fatal("geri alma çalışmadı")
	}

	bad := filepath.Join(dir, "bad.zip")
	makeZip(t, bad, map[string]string{"../kaçak.exe": "x", "SaveHarbor.exe": "y"})
	if _, err := Extract(bad, filepath.Join(dir, "s2")); err == nil {
		t.Error("klasör dışına çıkan dosya kabul edildi")
	}
	noexe := filepath.Join(dir, "noexe.zip")
	makeZip(t, noexe, map[string]string{"readme.txt": "x"})
	if _, err := Extract(noexe, filepath.Join(dir, "s3")); err == nil {
		t.Error("exe'siz paket kabul edildi")
	}
}

// sahte GitHub: github.com yönlendirmesi + API + dosyalar
func fakeGitHub(t *testing.T, tag, body string, pkg []byte, sig string) *httptest.Server {
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/u/r/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		if tag == "" {
			http.Redirect(w, r, srv.URL+"/u/r/releases", http.StatusFound)
			return
		}
		http.Redirect(w, r, srv.URL+"/u/r/releases/tag/"+tag, http.StatusFound)
	})
	mux.HandleFunc("/repos/u/r/releases/tags/", func(w http.ResponseWriter, r *http.Request) {
		v := Normalize(tag)
		fmt.Fprintf(w, `{"tag_name":%q,"body":%q,"published_at":"2026-12-04T10:00:00Z","html_url":"x","assets":[
			{"name":"SaveHarbor-v%s-Guncelleme.zip","size":%d,"browser_download_url":"%s/dl/pkg"},
			{"name":"SaveHarbor-v%s-Guncelleme.zip.sig","size":10,"browser_download_url":"%s/dl/sig"}]}`,
			tag, body, v, len(pkg), srv.URL, v, srv.URL)
	})
	mux.HandleFunc("/dl/pkg", func(w http.ResponseWriter, r *http.Request) { w.Write(pkg) })
	mux.HandleFunc("/dl/sig", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(sig)) })
	srv = httptest.NewServer(mux)
	return srv
}

func TestEndToEnd(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	dir := t.TempDir()
	pkgPath := filepath.Join(dir, "src.zip")
	makeZip(t, pkgPath, map[string]string{"SaveHarbor.exe": "v0.7.1"})
	pkg, _ := os.ReadFile(pkgPath)
	sum, _ := FileSHA256(pkgPath)
	srv := fakeGitHub(t, "v0.7.1", "[acil]\n- Save hatası düzeltildi", pkg, Sign(priv, "0.7.1", sum))
	defer srv.Close()

	s := &Source{Repo: "u/r", WebBase: srv.URL, APIBase: srv.URL, Client: srv.Client(), Agent: "test"}
	ctx := context.Background()
	tag, err := s.LatestTag(ctx)
	if err != nil || tag != "v0.7.1" {
		t.Fatalf("LatestTag: %q %v", tag, err)
	}
	rel, err := s.Release(ctx, tag)
	if err != nil {
		t.Fatal(err)
	}
	if !rel.Urgent || rel.Version != "0.7.1" || rel.Size != int64(len(pkg)) || rel.Notes != "- Save hatası düzeltildi" {
		t.Fatalf("release: %+v", rel)
	}
	dst := filepath.Join(dir, "dl.zip")
	var last int64
	if err := s.Download(ctx, rel.AssetURL, dst, rel.Size, func(d, _ int64) { last = d }); err != nil {
		t.Fatal(err)
	}
	if last != rel.Size {
		t.Errorf("ilerleme %d/%d", last, rel.Size)
	}
	sig, _ := s.Fetch(ctx, rel.SigURL, 4096)
	if err := Verify(dst, sig, rel.Version, []ed25519.PublicKey{pub}); err != nil {
		t.Fatal(err)
	}

	empty := fakeGitHub(t, "", "", nil, "")
	defer empty.Close()
	s2 := &Source{Repo: "u/r", WebBase: empty.URL, APIBase: empty.URL, Client: empty.Client()}
	if _, err := s2.LatestTag(ctx); err != ErrNoRelease {
		t.Errorf("sürümsüz depo: %v", err)
	}
}
