// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

// Package update SaveHarbor'un kendi kendini güncellemesi: GitHub Releases'tan yeni sürümü bulur,
// indirir, Ed25519 imzasını doğrular, dosyaları açar ve program klasöründe yer değiştirir.
//
// Yayın biçimi (github.com/<repo>/releases):
//
//	etiket:  v0.7.1
//	notlar:  Türkçe madde listesi; ilk satır "[acil]" ise güncelleme acil sayılır
//	dosyalar: SaveHarbor-v0.7.1-Guncelleme.zip ve SaveHarbor-v0.7.1-Guncelleme.zip.sig
//
// Bu paket Windows'a bağlı değildir; testleri her yerde çalışır.
package update

import (
	"strconv"
	"strings"
)

// Release GitHub'daki bir sürüm.
type Release struct {
	Version   string `json:"version"`   // "0.7.1"
	Tag       string `json:"tag"`       // "v0.7.1"
	Notes     string `json:"notes"`     // [acil] satırı çıkarılmış notlar
	Urgent    bool   `json:"urgent"`    // notların başında [acil] var
	Published string `json:"published"` // ISO tarih
	AssetName string `json:"assetName"`
	AssetURL  string `json:"assetUrl"`
	Size      int64  `json:"size"`
	SigURL    string `json:"sigUrl"`
	PageURL   string `json:"pageUrl"`
}

// ParseVersion "v0.7.1", "0.7.1", "0.7.1-beta" gibi yazımlardan sayıları çıkarır.
func ParseVersion(s string) ([]int, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	if i := strings.IndexAny(s, "-+ "); i >= 0 {
		s = s[:i]
	}
	if s == "" {
		return nil, false
	}
	parts := strings.Split(s, ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

// Normalize sürümü "0.7.1" biçimine getirir ("" = geçersiz).
func Normalize(s string) string {
	v, ok := ParseVersion(s)
	if !ok {
		return ""
	}
	parts := make([]string, len(v))
	for i, n := range v {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ".")
}

// Compare a<b ise -1, eşitse 0, a>b ise 1 döner. Geçersiz sürüm en küçük sayılır.
func Compare(a, b string) int {
	va, oka := ParseVersion(a)
	vb, okb := ParseVersion(b)
	switch {
	case !oka && !okb:
		return 0
	case !oka:
		return -1
	case !okb:
		return 1
	}
	for i := 0; i < len(va) || i < len(vb); i++ {
		x, y := 0, 0
		if i < len(va) {
			x = va[i]
		}
		if i < len(vb) {
			y = vb[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// ParseNotes sürüm notlarının başındaki [acil] işaretini ayırır.
// "[acil]", "[ACİL]", "[Acil] Save hatası düzeltildi" gibi yazımları tanır.
func ParseNotes(body string) (notes string, urgent bool) {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	lines := strings.Split(body, "\n")
	for i, ln := range lines {
		t := strings.TrimSpace(ln)
		if t == "" {
			continue
		}
		low := strings.ToLower(strings.ReplaceAll(t, "İ", "i"))
		if strings.HasPrefix(low, "[acil]") || strings.HasPrefix(low, "[urgent]") {
			urgent = true
			rest := strings.TrimSpace(t[strings.Index(t, "]")+1:])
			if rest == "" {
				lines = append(lines[:i], lines[i+1:]...)
			} else {
				lines[i] = rest
			}
		}
		break
	}
	return strings.TrimSpace(strings.Join(lines, "\n")), urgent
}

// AssetName güncelleme paketinin GitHub'daki adı.
func AssetName(version string) string { return "SaveHarbor-v" + Normalize(version) + "-Guncelleme.zip" }
