// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

// secretcheck derlemede çalışır ve exe'lere ya da kaynak koda gizli bir anahtar girmediğini denetler (0.9.1).
//
//		go run ./cmd/secretcheck [dist]
//
//	  - Programa gömülen ayar dosyalarında sadece bilinen, gizli olmayan alanlar olabilir
//	    (Google masaüstü istemci kimliği, Firebase apiKey/databaseURL, Sentry DSN — hepsi herkese açık değerler;
//	    güvenliği Firebase kuralları ve Google'ın masaüstü akışı sağlar).
//	  - Kaynak kodda özel anahtar biçiminde bir şey olmamalı (imza anahtarı, PEM, servis hesabı JSON'u).
//	  - SH_SIGN_KEY ayarlıysa: imza anahtarının gizli kısmı dist/ altındaki hiçbir dosyada geçmemeli.
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"saveharbor/internal/update"
)

var allowed = map[string][]string{
	"cmd/saveharbor/google_client.json":   {"client_id", "client_secret"},
	"cmd/saveharbor/firebase_config.json": {"apiKey", "databaseURL"},
	"cmd/saveharbor/sentry.json":          {"dsn"},
}

var badMarkers = []string{
	"-----BEGIN PRIVATE KEY", "-----BEGIN RSA PRIVATE KEY", "-----BEGIN EC PRIVATE KEY", "-----BEGIN OPENSSH PRIVATE KEY",
	`"private_key":`, `"type": "service_account"`, "private: ed25519:",
}

func main() {
	fail := false
	bad := func(f string, a ...any) {
		fmt.Fprintf(os.Stderr, "secretcheck: "+f+"\n", a...)
		fail = true
	}

	for p, keys := range allowed {
		b, err := os.ReadFile(filepath.FromSlash(p))
		if err != nil {
			continue
		}
		var m map[string]any
		if json.Unmarshal(b, &m) != nil {
			bad("%s isn't valid JSON", p)
			continue
		}
		for k := range m {
			ok := false
			for _, a := range keys {
				ok = ok || a == k
			}
			if !ok {
				bad("%s: unexpected field %q (only %v may be embedded)", p, k, keys)
			}
		}
	}
	if dsn, _ := readDSN(); strings.Contains(dsn, ":") && strings.Count(dsn, "@") == 1 {
		// Sentry DSN'inde "anahtar:gizli@" biçimi eskidir ve gizli kısım exe'ye girmemeli.
		if user := strings.SplitN(strings.TrimPrefix(strings.TrimPrefix(dsn, "https://"), "http://"), "@", 2)[0]; strings.Contains(user, ":") {
			bad("sentry.json: the DSN contains a secret key; use the public DSN (https://<key>@<host>/<project>)")
		}
	}

	for _, root := range []string{"cmd", "internal", "firebase", "tools"} {
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if strings.HasSuffix(p, "_test.go") || filepath.Base(p) == "main.go" && strings.Contains(filepath.ToSlash(p), "cmd/secretcheck") {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(p))
			if ext == ".exe" || ext == ".zip" || ext == ".syso" || ext == ".png" || ext == ".ico" || ext == ".dll" {
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return nil
			}
			for _, m := range badMarkers {
				if bytes.Contains(b, []byte(m)) && !(m == "private: ed25519:" && strings.Contains(filepath.ToSlash(p), "internal/update/sign.go")) {
					bad("%s contains something that looks like a private key (%q)", p, m)
				}
			}
			return nil
		})
	}

	if kp := os.Getenv("SH_SIGN_KEY"); kp != "" && len(os.Args) > 1 {
		kb, err := os.ReadFile(kp)
		if err != nil {
			bad("couldn't read SH_SIGN_KEY: %v", err)
		} else if priv, err := update.ParsePrivateKey(kb); err != nil {
			bad("couldn't parse SH_SIGN_KEY: %v", err)
		} else {
			seed := priv.Seed()
			needles := [][]byte{seed, []byte(base64.StdEncoding.EncodeToString(seed)), bytes.TrimSpace(kb)}
			_ = filepath.WalkDir(os.Args[1], func(p string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return nil
				}
				b, err := os.ReadFile(p)
				if err != nil {
					return nil
				}
				for _, n := range needles {
					if len(n) > 0 && bytes.Contains(b, n) {
						bad("%s contains the signing key!", p)
						break
					}
				}
				return nil
			})
		}
	}
	if fail {
		os.Exit(1)
	}
	fmt.Println("secretcheck: no secrets found in the build")
}

func readDSN() (string, error) {
	b, err := os.ReadFile(filepath.FromSlash("cmd/saveharbor/sentry.json"))
	if err != nil {
		return "", err
	}
	var c struct {
		DSN string `json:"dsn"`
	}
	err = json.Unmarshal(b, &c)
	return strings.TrimSpace(c.DSN), err
}
