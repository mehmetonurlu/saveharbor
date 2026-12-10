// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package main

// Temalar (0.9.6). "classic": CDPR esintili kırmızı-siyah arayüz. "harbor" (Liman): lacivert-turkuaz,
// yuvarlak köşeli, animasyonlu arayüz. Arayüzün kendisi web/ içinde değişir; burada Windows tarafı var:
// pencere ve tepsi ikonu, başlık çubuğu, bildirim kartları, kısayolların ikonu. Her temanın renkleri
// (vurgu, ikincil, arka plan) ayrı tutulur; temalar arasında gidip gelince kendi renklerine dönülür.

import (
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"saveharbor/internal/winx"
)

const (
	themeClassic = "classic"
	themeHarbor  = "harbor"
)

// Palette bir temanın renkleri ("#rrggbb"). Boş alan: temanın kendi rengi.
type Palette struct {
	Preset string `json:"preset,omitempty"`
	Accent string `json:"accent,omitempty"`
	Second string `json:"second,omitempty"`
	Bg     string `json:"bg,omitempty"`
}

var themeDefaults = map[string]Palette{
	themeClassic: {Accent: "#e4202a", Second: "#3fd8e6", Bg: "#09090b"},
	themeHarbor:  {Accent: "#2dd4bf", Second: "#38bdf8", Bg: "#0b1222"},
}

var reHexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
var rePreset = regexp.MustCompile(`^[a-z0-9-]{0,24}$`)

func normTheme(t string) string {
	if t == themeHarbor {
		return themeHarbor
	}
	return themeClassic
}

func (s Settings) themeName() string { return normTheme(s.Theme) }

// palette temanın geçerli renkleri (boş alanlar varsayılanla dolu).
func (s Settings) palette() Palette {
	t := s.themeName()
	p, d := s.Palettes[t], themeDefaults[t]
	if !reHexColor.MatchString(p.Accent) {
		p.Accent = d.Accent
	}
	if !reHexColor.MatchString(p.Second) {
		p.Second = d.Second
	}
	if !reHexColor.MatchString(p.Bg) || !darkEnough(p.Bg) {
		p.Bg = d.Bg
	}
	return p
}

// darkEnough: the interface keeps light text, so a background stays dark (the settings page clamps it too).
func darkEnough(hex string) bool {
	c := hexColor(hex)
	r, g, b := c>>16&0xff, c>>8&0xff, c&0xff
	return (max(r, g, b)+min(r, g, b))*100/2/255 <= 17
}

// cleanPalette arayüzden gelen renkleri doğrular; geçersiz alanlar boşalır (= varsayılan).
func cleanPalette(p Palette) Palette {
	for _, c := range []*string{&p.Accent, &p.Second, &p.Bg} {
		if !reHexColor.MatchString(*c) {
			*c = ""
		}
	}
	if !rePreset.MatchString(p.Preset) {
		p.Preset = ""
	}
	return p
}

// themeIcon temanın exe içindeki ikon grubu (pencere, tepsi) ve kısayoldaki sırası.
func themeIcon(theme string) (id, index int) {
	if theme == themeHarbor {
		return 2, 1
	}
	return iconID, 0
}

func hexColor(s string) uint32 {
	v, _ := winx.ParseHex(s)
	return v
}

// mixColor a'dan b'ye t oranında karışım (0xRRGGBB).
func mixColor(a, b uint32, t float64) uint32 {
	ch := func(sh uint) uint32 {
		x, y := float64(a>>sh&0xff), float64(b>>sh&0xff)
		return uint32(x+(y-x)*t+0.5) & 0xff
	}
	return ch(16)<<16 | ch(8)<<8 | ch(0)
}

// nativeColors başlık çubuğu ve bildirim kartı renkleri.
func nativeColors(s Settings) (caption, text, border uint32, pc winx.PopupColors) {
	p := s.palette()
	acc, sec, bg := hexColor(p.Accent), hexColor(p.Second), hexColor(p.Bg)
	if s.themeName() == themeHarbor {
		caption, text, border = mixColor(bg, 0xffffff, 0.02), 0xe6edf7, mixColor(bg, 0xffffff, 0.12)
		pc = winx.PopupColors{Accent: acc, Second: sec, Bg: mixColor(bg, 0xffffff, 0.04), BgHover: mixColor(bg, 0xffffff, 0.08),
			Border: mixColor(bg, 0xffffff, 0.14), Avatar: mixColor(bg, 0xffffff, 0.1), Kicker: 0x6b7a93, Title: 0xeef3fa,
			Body: 0xb7c2d4, Button: mixColor(bg, 0xffffff, 0.1), ButtonText: 0xe6edf7, Rounded: true}
		return
	}
	pc = winx.ClassicPopupColors
	pc.Accent = acc
	if reHexColor.MatchString(s.Palettes[themeClassic].Second) {
		pc.Second = sec
	}
	caption, text, border = 0x0b0b0d, 0xece9e4, acc
	if bg != 0x09090b { // arka plan değiştirildiyse kartlar da ona uysun
		caption = mixColor(bg, 0xffffff, 0.01)
		pc.Bg, pc.BgHover, pc.Border = mixColor(bg, 0xffffff, 0.04), mixColor(bg, 0xffffff, 0.07), mixColor(bg, 0xffffff, 0.16)
		pc.Avatar, pc.Button = mixColor(bg, 0xffffff, 0.11), mixColor(bg, 0xffffff, 0.11)
	}
	return
}

// webviewBackground pencere açılırken (sayfa gelmeden) görünen renk: "FFrrggbb".
func webviewBackground(s Settings) string {
	return "FF" + s.palette().Bg[1:]
}

// applyThemeUI pencere, tepsi ve kartları temaya uydurur. UI iş parçacığında çağrılmalı.
func (a *App) applyThemeUI() {
	s := a.settings()
	id, _ := themeIcon(s.themeName())
	caption, text, border, pc := nativeColors(s)
	winx.SetPopupColors(pc)
	if a.hwnd != 0 {
		winx.SetWindowIcon(a.hwnd, id)
		winx.SetTitleBarColors(a.hwnd, caption, text, border)
	}
	a.tray.SetIcon(id)
}

// applyThemeNative applyThemeUI'yi UI iş parçacığında çalıştırır.
func (a *App) applyThemeNative() {
	if a.w == nil {
		return
	}
	a.w.Dispatch(a.applyThemeUI)
}

// syncThemeShortcuts masaüstü, Başlat ve görev çubuğu kısayollarının ikonunu temaya uydurur. Kurulum ya da
// kullanıcı bir kısayolu yeniden oluşturduysa (değişme zamanı farklıysa) Liman ikonunu tekrar verir.
// Temayı hiç değiştirmemiş kullanıcıda hiçbir şey yapmaz.
func (a *App) syncThemeShortcuts(force bool) {
	a.iconMu.Lock()
	defer a.iconMu.Unlock()
	s := a.settings()
	theme := s.themeName()
	_, index := themeIcon(theme)
	paths := winx.ThemeShortcuts()
	need := force || normTheme(s.IconTheme) != theme
	if !need && theme == themeHarbor {
		for _, p := range paths {
			if st, err := os.Stat(p); err == nil && st.ModTime().UnixNano() != s.IconStamps[p] {
				need = true
			}
		}
	}
	if !need {
		return
	}
	if _, err := winx.SetShortcutIcons(paths, index); err != nil {
		log.Printf("theme: shortcut icons: %v", err)
	}
	// Ayarlar → Uygulamalar listesindeki ikon.
	if dir := winx.RegString(winx.HKCU, uninstallKey, "InstallLocation", 0); dir != "" {
		_ = winx.RegSetString(winx.HKCU, uninstallKey, "DisplayIcon", filepath.Join(dir, "SaveHarbor.exe")+","+strconv.Itoa(index))
	}
	stamps := map[string]int64{}
	for _, p := range paths {
		if st, err := os.Stat(p); err == nil {
			stamps[p] = st.ModTime().UnixNano()
		}
	}
	a.mu.Lock()
	a.data.Settings.IconTheme = theme
	a.data.Settings.IconStamps = stamps
	a.mu.Unlock()
	a.save()
}
