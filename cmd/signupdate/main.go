// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

// Command signupdate güncelleme paketini hazırlar ve imzalar.
//
//	go run ./cmd/signupdate keygen <anahtar.txt>          yeni imza anahtarı üretir (bir kez)
//	go run ./cmd/signupdate package <dist>                 dist/SaveHarbor-vX.Y.Z-Guncelleme.zip'i hazırlar;
//	                                                       SH_SIGN_KEY ortam değişkeni bir anahtar dosyasını
//	                                                       gösteriyorsa .sig imzasını da yazar
//	go run ./cmd/signupdate sign <anahtar.txt> <paket.zip> [sürüm]
//	go run ./cmd/signupdate verify <paket.zip> [sürüm]     programa gömülü anahtarla denetler
//
// Gizli anahtar KAYNAK KODA, GitHub'a ya da kurulum zip'ine girmez.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"

	"saveharbor/internal/update"
)

func appVersion() string {
	b, err := os.ReadFile(filepath.Join("cmd", "saveharbor", "app.go"))
	if err != nil {
		log.Fatal("couldn't read the version (run from the project folder): ", err)
	}
	m := regexp.MustCompile(`const AppVersion = "([^"]+)"`).FindSubmatch(b)
	if m == nil {
		log.Fatal("AppVersion not found in app.go")
	}
	return string(m[1])
}

// embeddedKeys programa gömülü açık anahtarlar (internal/update/keys.go; 0.8.0'dan beri
// SaveHarbor ve ağ servisi aynı listeyi kullanır).
func embeddedKeys() []ed25519.PublicKey { return update.ParsePublicKeys(update.PublicKeys) }

func sign(keyPath, pkg, ver string) {
	kb, err := os.ReadFile(keyPath)
	if err != nil {
		log.Fatal(err)
	}
	priv, err := update.ParsePrivateKey(kb)
	if err != nil {
		log.Fatal(err)
	}
	pub := priv.Public().(ed25519.PublicKey)
	match := false
	for _, k := range embeddedKeys() {
		if k.Equal(pub) {
			match = true
		}
	}
	if !match {
		log.Fatal("This key doesn't match the key built into the program; nobody could update with this signature. Check update_key.go.")
	}
	sum, err := update.FileSHA256(pkg)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(pkg+".sig", []byte(update.Sign(priv, ver, sum)), 0o644); err != nil {
		log.Fatal(err)
	}
	sig, _ := os.ReadFile(pkg + ".sig")
	if err := update.Verify(pkg, sig, ver, []ed25519.PublicKey{pub}); err != nil {
		log.Fatal("signature check failed: ", err)
	}
	fmt.Printf("Signed: %s.sig (v%s, sha256 %s)\n", filepath.Base(pkg), update.Normalize(ver), sum[:16]+"…")
}

func copyFile(src, dst string) {
	in, err := os.Open(src)
	if err != nil {
		log.Fatal(err)
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		log.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		log.Fatal(err)
	}
	if err := out.Close(); err != nil {
		log.Fatal(err)
	}
}

func main() {
	log.SetFlags(0)
	if len(os.Args) < 2 {
		log.Fatal("usage: signupdate keygen|package|sign|verify …")
	}
	switch os.Args[1] {
	case "keygen":
		if len(os.Args) != 3 {
			log.Fatal("usage: signupdate keygen <key.txt>")
		}
		if _, err := os.Stat(os.Args[2]); err == nil {
			log.Fatal("file already exists; an old key is never overwritten")
		}
		_, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(os.Args[2], []byte(update.FormatPrivateKey(priv)), 0o600); err != nil {
			log.Fatal(err)
		}
		fmt.Println("Public key (for update_key.go):")
		fmt.Println("ed25519:" + base64.StdEncoding.EncodeToString(priv.Public().(ed25519.PublicKey)))
	case "package":
		if len(os.Args) != 3 {
			log.Fatal("usage: signupdate package <dist>")
		}
		ver := appVersion()
		dst := filepath.Join(os.Args[2], update.AssetName(ver))
		copyFile(filepath.Join("cmd", "setup", "payload.zip"), dst)
		fmt.Println("Update package:", dst)
		if k := os.Getenv("SH_SIGN_KEY"); k != "" {
			sign(k, dst, ver)
		} else {
			fmt.Println("(no SH_SIGN_KEY: package not signed; an unsigned package installs on no SaveHarbor)")
		}
	case "sign":
		if len(os.Args) < 4 {
			log.Fatal("usage: signupdate sign <key.txt> <package.zip> [version]")
		}
		ver := appVersion()
		if len(os.Args) > 4 {
			ver = os.Args[4]
		}
		sign(os.Args[2], os.Args[3], ver)
	case "verify":
		if len(os.Args) < 3 {
			log.Fatal("usage: signupdate verify <package.zip> [version]")
		}
		ver := appVersion()
		if len(os.Args) > 3 {
			ver = os.Args[3]
		}
		sig, err := os.ReadFile(os.Args[2] + ".sig")
		if err != nil {
			log.Fatal(err)
		}
		if err := update.Verify(os.Args[2], sig, ver, embeddedKeys()); err != nil {
			log.Fatal("INVALID: ", err)
		}
		fmt.Println("Valid signature ✓")
	default:
		log.Fatal("bilinmeyen komut: ", os.Args[1])
	}
}
