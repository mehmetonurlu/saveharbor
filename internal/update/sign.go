// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package update

import (
	"bufio"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"

	"fmt"
	"io"
	"os"
	"strings"

	"saveharbor/internal/i18n"
)

// İmza, paketin SHA-256 özetini ve sürüm numarasını birlikte kapsar. Sürüm de imzalandığı için
// eski bir paket yeni sürüm gibi gösterilemez (geri sürüm saldırısı).
//
// Gün gelir post-quantum (ML-DSA) imzaya geçilirse "alg:" satırı değişir; eski programlar
// tanımadıkları imzayı reddeder, yeni programlar ikisini de okuyabilir.

const sigAlg = "ed25519"

// SigFile .sig dosyasının içeriği.
type SigFile struct {
	Alg     string
	Version string
	SHA256  string // küçük harf hex
	Sig     []byte
}

func signedMessage(version, sumHex string) []byte {
	return []byte("saveharbor-update\n" + Normalize(version) + "\n" + strings.ToLower(sumHex) + "\n")
}

// FileSHA256 dosyanın SHA-256 özeti (hex).
func FileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Sign paketi imzalar ve .sig dosyasının metnini döner.
func Sign(priv ed25519.PrivateKey, version, sumHex string) string {
	sig := ed25519.Sign(priv, signedMessage(version, sumHex))
	return fmt.Sprintf("SaveHarbor güncelleme imzası\nalg: %s\nversion: %s\nsha256: %s\nsig: %s\n",
		sigAlg, Normalize(version), strings.ToLower(sumHex), base64.StdEncoding.EncodeToString(sig))
}

// ParseSig .sig dosyasını okur.
func ParseSig(b []byte) (*SigFile, error) {
	s := &SigFile{}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch strings.TrimSpace(k) {
		case "alg":
			s.Alg = v
		case "version":
			s.Version = v
		case "sha256":
			s.SHA256 = strings.ToLower(v)
		case "sig":
			d, err := base64.StdEncoding.DecodeString(v)
			if err != nil {
				return nil, i18n.E("couldn't read the signature")
			}
			s.Sig = d
		}
	}
	if s.Alg == "" || s.Version == "" || len(s.SHA256) != 64 || len(s.Sig) == 0 {
		return nil, i18n.E("the signature file is incomplete")
	}
	return s, nil
}

// ParsePublicKeys "ed25519:<base64>" biçimindeki anahtarları okur.
func ParsePublicKeys(keys []string) []ed25519.PublicKey {
	var out []ed25519.PublicKey
	for _, k := range keys {
		alg, v, ok := strings.Cut(strings.TrimSpace(k), ":")
		if !ok || alg != sigAlg {
			continue
		}
		b, err := base64.StdEncoding.DecodeString(v)
		if err == nil && len(b) == ed25519.PublicKeySize {
			out = append(out, ed25519.PublicKey(b))
		}
	}
	return out
}

// Verify indirilen paketin imzasını, özetini ve sürümünü denetler.
func Verify(pkgPath string, sigText []byte, version string, keys []ed25519.PublicKey) error {
	if len(keys) == 0 {
		return i18n.E("the program has no update key")
	}
	s, err := ParseSig(sigText)
	if err != nil {
		return err
	}
	if s.Alg != sigAlg {
		return i18n.Errf("this signature type isn't recognized (%s); update SaveHarbor by hand from the website", s.Alg)
	}
	if Normalize(s.Version) != Normalize(version) {
		return i18n.E("the signature belongs to another version")
	}
	sum, err := FileSHA256(pkgPath)
	if err != nil {
		return err
	}
	if sum != s.SHA256 {
		return i18n.E("the downloaded file is damaged or was changed")
	}
	msg := signedMessage(version, sum)
	for _, k := range keys {
		if ed25519.Verify(k, msg, s.Sig) {
			return nil
		}
	}
	return i18n.E("the signature couldn't be verified; the update wasn't installed")
}

// KeyFile gizli anahtar dosyasının biçimi.
const keyHeader = "SaveHarbor güncelleme imza anahtarı (GİZLİ — kimseyle paylaşma)"

// FormatPrivateKey gizli anahtarı metne çevirir.
func FormatPrivateKey(priv ed25519.PrivateKey) string {
	pub := priv.Public().(ed25519.PublicKey)
	return keyHeader + "\nprivate: ed25519:" + base64.StdEncoding.EncodeToString(priv.Seed()) +
		"\npublic: ed25519:" + base64.StdEncoding.EncodeToString(pub) + "\n"
}

// ParsePrivateKey anahtar metnini okur.
func ParsePrivateKey(b []byte) (ed25519.PrivateKey, error) {
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ":")
		if !ok || strings.TrimSpace(k) != "private" {
			continue
		}
		v = strings.TrimSpace(v)
		v = strings.TrimPrefix(v, sigAlg+":")
		seed, err := base64.StdEncoding.DecodeString(v)
		if err != nil || len(seed) != ed25519.SeedSize {
			return nil, i18n.E("the secret key is damaged")
		}
		return ed25519.NewKeyFromSeed(seed), nil
	}
	return nil, i18n.E("no secret key in the file")
}
