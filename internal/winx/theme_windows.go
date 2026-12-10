// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package winx

// Tema değişince Windows tarafında değişenler (0.9.6): pencere ve tepsi ikonu, başlık çubuğu
// renkleri, bildirim kartları ve masaüstü / Başlat / görev çubuğu kısayollarının ikonu.

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	procSendMessageW   = user32.NewProc("SendMessageW")
	procSHChangeNotify = shell32.NewProc("SHChangeNotify")

	procCreateRoundRectRgn = gdi32.NewProc("CreateRoundRectRgn")
	procRoundRect          = gdi32.NewProc("RoundRect")
	procGetStockObject     = gdi32.NewProc("GetStockObject")
)

// RGB 0xRRGGBB biçimindeki rengi Windows'un COLORREF (0x00BBGGRR) biçimine çevirir.
func RGB(c uint32) uint32 { return (c&0xFF)<<16 | (c & 0xFF00) | (c>>16)&0xFF }

// ParseHex "#rrggbb" rengini 0xRRGGBB olarak döndürür.
func ParseHex(s string) (uint32, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return 0, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	return uint32(v), err == nil
}

// SetWindowIcon pencerenin başlık çubuğu ve görev çubuğu ikonunu exe'deki bir ikon grubuyla değiştirir.
func SetWindowIcon(hwnd uintptr, id int) {
	if hwnd == 0 {
		return
	}
	sm, _, _ := procGetSystemMetrics.Call(49) // SM_CXSMICON
	lg, _, _ := procGetSystemMetrics.Call(11) // SM_CXICON
	const wmSetIcon = 0x0080
	if h := loadIcon(id, int(sm)); h != 0 {
		procSendMessageW.Call(hwnd, wmSetIcon, 0, h) // ICON_SMALL
	}
	if h := loadIcon(id, int(lg)); h != 0 {
		procSendMessageW.Call(hwnd, wmSetIcon, 1, h) // ICON_BIG
	}
}

// SetTitleBarColors başlık çubuğunu verilen renklere boyar (0xRRGGBB; Windows 11, eski sürümlerde koyu mod).
func SetTitleBarColors(hwnd uintptr, caption, text, border uint32) {
	if procDwmSetWindowAttribute.Find() != nil {
		return
	}
	on := int32(1)
	c, t, b := RGB(caption), RGB(text), RGB(border)
	procDwmSetWindowAttribute.Call(hwnd, 20, uintptr(unsafe.Pointer(&on)), 4)
	procDwmSetWindowAttribute.Call(hwnd, 19, uintptr(unsafe.Pointer(&on)), 4)
	procDwmSetWindowAttribute.Call(hwnd, 35, uintptr(unsafe.Pointer(&c)), 4)
	procDwmSetWindowAttribute.Call(hwnd, 36, uintptr(unsafe.Pointer(&t)), 4)
	procDwmSetWindowAttribute.Call(hwnd, 34, uintptr(unsafe.Pointer(&b)), 4)
}

// SetIcon tepsi simgesini exe'deki başka bir ikon grubuyla değiştirir.
func (t *Tray) SetIcon(id int) {
	if t == nil {
		return
	}
	sm, _, _ := procGetSystemMetrics.Call(49)
	lg, _, _ := procGetSystemMetrics.Call(11)
	icon, big := loadIcon(id, int(sm)), loadIcon(id, int(lg))
	if icon == 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.icon, t.big = icon, big
	if !t.added {
		return
	}
	d := t.data()
	d.UFlags = nifIcon
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(d)))
}

// PinnedShortcut görev çubuğuna sabitlenmiş SaveHarbor kısayolunun yolu (sabitlenmemişse dosya yoktur).
func PinnedShortcut() string {
	d := os.Getenv("APPDATA")
	if d == "" {
		return ""
	}
	return filepath.Join(d, "Microsoft", "Internet Explorer", "Quick Launch", "User Pinned", "TaskBar", "SaveHarbor.lnk")
}

// ThemeShortcuts ikonu temayla değişen kısayollar: masaüstü, Başlat menüsü, görev çubuğu.
func ThemeShortcuts() []string {
	var out []string
	for _, p := range []string{DesktopShortcut(), StartMenuShortcut(), PinnedShortcut()} {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// SetShortcutIcons var olan SaveHarbor kısayollarının ikonunu programın içindeki index'inci ikon grubuna
// çevirir (0: klasik, 1: Liman). Hedefi SaveHarbor.exe olmayan kısayollara dokunmaz; kısayolun hedefi,
// klasörü ve açıklaması olduğu gibi kalır. Değişen kısayolların yollarını döndürür.
func SetShortcutIcons(paths []string, index int) ([]string, error) {
	var list []string
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			list = append(list, PSQuote(p))
		}
	}
	if len(list) == 0 {
		return nil, nil
	}
	s := `$sh = New-Object -ComObject WScript.Shell
$done = @()
foreach ($p in @(` + strings.Join(list, ",") + `)) {
  try {
    $s = $sh.CreateShortcut($p)
    if ($s.TargetPath -notlike '*\SaveHarbor.exe') { continue }
    $want = $s.TargetPath + ',` + strconv.Itoa(index) + `'
    if ($s.IconLocation -ne $want) { $s.IconLocation = $want; $s.Save() }
    $done += $p
  } catch {}
}
[IO.File]::WriteAllText(%%OUT%%, ($done -join "` + "`n" + `"), [Text.Encoding]::UTF8)`
	out, err := RunPS(s, time.Minute)
	var done []string
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			done = append(done, l)
		}
	}
	if len(done) > 0 {
		RefreshShellIcons(done)
	}
	return done, err
}

// RefreshShellIcons Gezgin'e kısayolların değiştiğini bildirir; ikonlar yeniden çizilir.
func RefreshShellIcons(paths []string) {
	if procSHChangeNotify.Find() != nil {
		return
	}
	const shcneUpdateItem, shcneAssocChanged, shcnfPathW, shcnfFlush = 0x00002000, 0x08000000, 0x0005, 0x1000
	for _, p := range paths {
		u, err := syscall.UTF16PtrFromString(p)
		if err != nil {
			continue
		}
		procSHChangeNotify.Call(shcneUpdateItem, shcnfPathW|shcnfFlush, uintptr(unsafe.Pointer(u)), 0)
	}
	// İkon önbelleğini tazeler (görev çubuğuna sabitlenmiş ikon dahil).
	procSHChangeNotify.Call(shcneAssocChanged, shcnfFlush, 0, 0)
}
