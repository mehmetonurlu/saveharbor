// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package core

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"saveharbor/internal/i18n"
)

// ---------------------------------------------------------------- Birlikte Oyna: oyun anahtarı ve LAN bilgisi

var keySuffixes = []string{
	"game of the year edition", "goty edition", "definitive edition", "enhanced edition", "complete edition",
	"deluxe edition", "gold edition", "anniversary edition", "ultimate edition", "special edition", "remastered",
	"director s cut", "goty",
}

// GameKey aynı oyunun farklı mağaza/sürüm adlarını tek anahtara indirir
// ("Divinity: Original Sin 2 - Definitive Edition" → "divinity original sin 2").
func GameKey(name string) string {
	n := strings.ToLower(CleanGameName(name))
	var b strings.Builder
	space := false
	for _, r := range n {
		switch {
		case r == '™' || r == '®' || r == '©':
			continue
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteRune(r)
			space = false
		default:
			space = true
		}
	}
	k := b.String()
	for changed := true; changed; {
		changed = false
		for _, s := range keySuffixes {
			if strings.HasSuffix(k, " "+s) {
				k = strings.TrimSpace(strings.TrimSuffix(k, s))
				changed = true
			}
		}
	}
	if len(k) > 80 {
		k = k[:80]
	}
	return k
}

// LanInfo bir oyunun LAN desteği.
type LanInfo struct {
	State   string `json:"state"`   // "yes", "no", "?"
	Players int    `json:"players"` // 0 = bilinmiyor
	Source  string `json:"source"`  // "user", "list", "pcgw", ""
	Note    string `json:"note,omitempty"`
}

// LanUnknown bilinmeyen.
var LanUnknown = LanInfo{State: "?"}

// StatusCode Firebase durumundaki kısa değer ("1", "0", "?").
func (l LanInfo) StatusCode() string {
	switch l.State {
	case "yes":
		return "1"
	case "no":
		return "0"
	}
	return "?"
}

// ParseLanList SaveHarbor LAN listesini (lan-oyunlar.json) çözer.
// Biçim: {"v":1,"games":{"<oyun adı>":{"lan":"yes","players":4,"note":"..."}}}; anahtarlar GameKey'e çevrilir.
func ParseLanList(b []byte) (map[string]LanInfo, error) {
	var raw struct {
		V     int `json:"v"`
		Games map[string]struct {
			Lan     string `json:"lan"`
			Players int    `json:"players"`
			Note    string `json:"note"`
		} `json:"games"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, err
	}
	if raw.V != 1 {
		return nil, i18n.Errf("LAN list version %d isn't supported", raw.V)
	}
	out := map[string]LanInfo{}
	for name, g := range raw.Games {
		st := "?"
		switch g.Lan {
		case "yes", "no":
			st = g.Lan
		}
		if k := GameKey(name); k != "" {
			out[k] = LanInfo{State: st, Players: g.Players, Source: "list", Note: g.Note}
		}
	}
	return out, nil
}

// PCGWQuery bir oyunun LAN alanını PCGamingWiki Cargo API'sinden soran adres.
// Steam kimliği varsa onunla, yoksa sayfa adıyla arar.
func PCGWQuery(steamAppID int, name string) string {
	q := url.Values{}
	q.Set("action", "cargoquery")
	q.Set("format", "json")
	q.Set("tables", "Infobox_game,Multiplayer")
	q.Set("join_on", "Infobox_game._pageID=Multiplayer._pageID")
	q.Set("fields", "Multiplayer.LAN_play=lan,Multiplayer.LAN_play_players=players")
	q.Set("limit", "1")
	if steamAppID > 0 {
		q.Set("where", fmt.Sprintf(`Infobox_game.Steam_AppID HOLDS "%d"`, steamAppID))
	} else {
		clean := strings.Map(func(r rune) rune {
			if r == '"' || r == '\\' || r == '\'' {
				return -1
			}
			return r
		}, CleanGameName(name))
		q.Set("where", fmt.Sprintf(`Infobox_game._pageName="%s"`, clean))
	}
	return "https://www.pcgamingwiki.com/w/api.php?" + q.Encode()
}

var reDigits = regexp.MustCompile(`\d+`)

// ParsePCGW Cargo cevabını çözer. ok=false: oyun PCGamingWiki'de bulunamadı.
func ParsePCGW(b []byte) (LanInfo, bool) {
	var raw struct {
		Cargo []struct {
			Title map[string]any `json:"title"`
		} `json:"cargoquery"`
	}
	if json.Unmarshal(b, &raw) != nil || len(raw.Cargo) == 0 {
		return LanUnknown, false
	}
	t := raw.Cargo[0].Title
	get := func(keys ...string) string {
		for _, k := range keys {
			if v, ok := t[k]; ok {
				return strings.ToLower(strings.TrimSpace(fmt.Sprint(v)))
			}
		}
		return ""
	}
	info := LanInfo{State: "?", Source: "pcgw"}
	switch get("lan", "LAN play", "LAN_play") {
	case "true", "limited", "hackable":
		info.State = "yes"
	case "false", "n/a":
		info.State = "no"
	}
	if d := reDigits.FindString(get("players", "LAN play players", "LAN_play_players")); d != "" {
		fmt.Sscan(d, &info.Players)
	}
	return info, true
}

// ResolveLan öncelik: kullanıcının işareti > SaveHarbor listesi > PCGamingWiki > bilinmiyor.
// user: "yes"/"no"/""; pcgw: oyunda saklanan PCGamingWiki sonucu ("yes"/"no"/"?"/"").
func ResolveLan(name, user, pcgw string, list map[string]LanInfo) LanInfo {
	if user == "yes" || user == "no" {
		return LanInfo{State: user, Source: "user"}
	}
	if l, ok := list[GameKey(name)]; ok && l.State != "?" {
		return l
	}
	if pcgw == "yes" || pcgw == "no" {
		return LanInfo{State: pcgw, Source: "pcgw"}
	}
	return LanUnknown
}
