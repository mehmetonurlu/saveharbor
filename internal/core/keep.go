// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package core

import (
	"strings"
	"time"
	"unicode/utf8"
)

// Yedek sınırı ve sabitleme (0.9.6).
//
// Her oyunun bir yedek sınırı vardır (Minecraft'ta her sürümün her dünyası için ayrı ayrı). Sınır
// dolunca sabitlenmemiş en eski yedek silinir; sabitlenmiş yedeğe hiç dokunulmaz.
//
//   - Sabitlenenler sınıra dahil (varsayılan): sabitli yedek sayısı sınıra ulaşınca yeni yedek alınmaz.
//     Sınırın 3 altına gelince uyarılır (sınır 3 ya da daha azsa ilk sabitlemeden itibaren).
//   - Sabitlenenler sınırın dışında: istenen kadar yedek sabitlenebilir; sınır sadece sabitlenmemişleri sayar.

// WarnMargin sabitli yedek sayısı sınırın bu kadar altına gelince "sınır doluyor" uyarısı çıkar.
const WarnMargin = 3

// LimitStatus sabitli yedek sayısına göre uyarı durumu: warn "sınır doluyor", full "yeni yedek alınamaz".
// Sabitlenenler sınırın dışındaysa ikisi de hiç olmaz.
func LimitStatus(limit, pinned int, pinsOutside bool) (warn, full bool) {
	if pinsOutside || limit < 1 {
		return false, false
	}
	at := limit - WarnMargin
	if at < 1 {
		at = 1
	}
	return pinned >= at, pinned >= limit
}

// PruneList yeniden eskiye sıralı bir yedek listesinde silinecek olanların sırasını döndürür.
// pinned[i] i. yedek sabitli mi. Sabitliler hiç silinmez.
func PruneList(pinned []bool, limit int, pinsOutside bool) []int {
	if limit < 1 {
		limit = 1
	}
	keep := limit
	if !pinsOutside {
		n := 0
		for _, p := range pinned {
			if p {
				n++
			}
		}
		keep = limit - n
		if keep < 0 {
			keep = 0
		}
	}
	var del []int
	seen := 0
	for i, p := range pinned {
		if p {
			continue
		}
		seen++
		if seen > keep {
			del = append(del, i)
		}
	}
	return del
}

// SafeName dosya/klasör adında Windows'un kabul etmediği karakterleri temizler.
func SafeName(s, fallback string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`\/:*?"<>|`, r) || r < 32 {
			return '_'
		}
		return r
	}, s)
	s = strings.TrimSpace(strings.Trim(s, ". "))
	if s == "" {
		s = fallback
	}
	return s
}

// clip metni en fazla n karaktere kısaltır.
func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:n]))
}

// UnknownVersion sürümü okunamayan (1.9'dan eski) dünyaların sürüm klasörü.
const UnknownVersion = "v-unknown"

// VersionFolder sürüm adından Drive klasörü adı: "1.21.4" -> "v1.21.4".
func VersionFolder(version string) string {
	v := SafeName(clip(strings.TrimSpace(version), 40), "")
	if v == "" {
		return UnknownVersion
	}
	if !strings.HasPrefix(strings.ToLower(v), "v") || len(v) < 2 || v[1] < '0' || v[1] > '9' {
		v = "v" + v
	}
	return v
}

// BackupName sürüm ve dünya bazlı yedeğin dosya adı:
// "minecraft-v1.21.4-Benim Dunyam-2026-12-10_10-29-05.zip". Tarih-saat, aynı adlı dünyaların
// ("My World") ve aynı dünyanın yedeklerinin çakışmasını önler.
func BackupName(game, version, world string, t time.Time) string {
	g := strings.ReplaceAll(strings.ToLower(SafeName(clip(game, 40), "game")), " ", "-")
	w := SafeName(clip(world, 60), "world")
	return g + "-" + VersionFolder(version) + "-" + w + "-" + t.Format("2006-01-02_15-04-05") + ".zip"
}

// SlotKey bir sürüm/dünya kovasının anahtarı (Windows klasör adları büyük/küçük harf duyarsız).
func SlotKey(versionFolder, world string) string {
	return strings.ToLower(versionFolder) + "/" + strings.ToLower(world)
}

// PropValue Drive appProperties değerini sınırın (anahtar+değer en fazla 124 bayt) içinde tutar.
func PropValue(key, val string) string {
	max := 124 - len(key)
	if len(val) <= max {
		return val
	}
	for max > 0 && !utf8.RuneStart(val[max]) {
		max--
	}
	return val[:max]
}
