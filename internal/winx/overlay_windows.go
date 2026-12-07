// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package winx

// Birlikte Oyna overlay'i (0.8.0). Steam'in Shift+Tab penceresi oyunun çizimine DLL
// enjekte eder (hile korumalı oyunlarda ban riski). SaveHarbor bunu yapmaz: kısayola
// basınca SaveHarbor'un kendi penceresi "overlay kipine" geçer — kenarlıksız, en üstte,
// oyunun ekranını kaplar; tekrar basınca/Esc ile eski yerine döner ve odak oyuna geri
// verilir. Kenarlıksız/pencereli oyunlarda çalışır; özel (exclusive) tam ekranda Windows
// başka pencereyi oyunun üstüne koyamaz.
//
// Kısayol sadece SaveHarbor'un bildiği bir oyun öndeyken kayıtlıdır (RegisterHotKey),
// oyun önden çıkınca bırakılır — yoksa her programda Shift+Tab bozulurdu.

import (
	"strings"
	"unsafe"
)

var (
	procOvGetWindowLongPtrW        = user32.NewProc("GetWindowLongPtrW")
	procOvSetWindowLongPtrW        = user32.NewProc("SetWindowLongPtrW")
	procOvGetWindowPlacement       = user32.NewProc("GetWindowPlacement")
	procOvSetWindowPlacement       = user32.NewProc("SetWindowPlacement")
	procOvRegisterHotKey           = user32.NewProc("RegisterHotKey")
	procOvUnregisterHotKey         = user32.NewProc("UnregisterHotKey")
	procOvGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procOvSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procOvIsWindow                 = user32.NewProc("IsWindow")
)

type winPlacement struct {
	Length           uint32
	Flags            uint32
	ShowCmd          uint32
	PtMinPosition    point
	PtMaxPosition    point
	RcNormalPosition popRect
	RcDevice         popRect
}

// OverlayState overlay'e girmeden önceki pencere hali.
type OverlayState struct {
	Active   bool
	Game     uintptr // overlay kapanınca odağın döneceği oyun penceresi
	style    uintptr
	exStyle  uintptr
	place    winPlacement
	wasShown bool
}

const (
	gwlStyle   = ^uintptr(15) // -16
	gwlExStyle = ^uintptr(19) // -20
)

// ForegroundWindow öndeki pencere ve sürecinin kimliği.
func ForegroundWindow() (hwnd uintptr, pid uint32) {
	hwnd, _, _ = procGetForegroundWindow.Call()
	if hwnd != 0 {
		procOvGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	}
	return
}

// ExclusiveFullscreen özel tam ekran D3D oyunu öndeyse (overlay gösterilemez).
func ExclusiveFullscreen() bool { return FullscreenBusy() }

// EnterOverlay pencereyi oyunun ekranını kaplayan en üst pencereye çevirir.
func EnterOverlay(hwnd, game uintptr) *OverlayState {
	st := &OverlayState{Active: true, Game: game, wasShown: IsVisible(hwnd) && !IsMinimized(hwnd)}
	st.style, _, _ = procOvGetWindowLongPtrW.Call(hwnd, gwlStyle)
	st.exStyle, _, _ = procOvGetWindowLongPtrW.Call(hwnd, gwlExStyle)
	st.place.Length = uint32(unsafe.Sizeof(st.place))
	procOvGetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&st.place)))

	ref := game
	if ref == 0 {
		ref = hwnd
	}
	mon, _, _ := procFsMonitorFromWindow.Call(ref, 2)
	mi := popMonInfo{}
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	procFsGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi)))
	r := mi.RcMonitor

	const wsPopup, wsVisible, wsCaption, wsThick, wsSysMenu, wsMinBox, wsMaxBox = 0x80000000, 0x10000000, 0x00C00000, 0x00040000, 0x00080000, 0x00020000, 0x00010000
	ns := (st.style &^ (wsCaption | wsThick | wsSysMenu | wsMinBox | wsMaxBox)) | wsPopup | wsVisible
	procOvSetWindowLongPtrW.Call(hwnd, gwlStyle, ns)
	if IsMinimized(hwnd) {
		procShowWindow.Call(hwnd, 9) // SW_RESTORE
	}
	// HWND_TOPMOST, ekranın tamamı; FRAMECHANGED|SHOWWINDOW
	procSetWindowPos.Call(hwnd, ^uintptr(0), uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 0x0020|0x0040)
	ShowAndFocus(hwnd)
	procSetWindowPos.Call(hwnd, ^uintptr(0), 0, 0, 0, 0, 0x0001|0x0002) // ShowAndFocus NOTOPMOST yapar: tekrar en üste
	return st
}

// ExitOverlay pencereyi eski haline döndürür ve odağı oyuna verir.
func ExitOverlay(hwnd uintptr, st *OverlayState) {
	if st == nil || !st.Active {
		return
	}
	st.Active = false
	procOvSetWindowLongPtrW.Call(hwnd, gwlStyle, st.style)
	procOvSetWindowLongPtrW.Call(hwnd, gwlExStyle, st.exStyle)
	procSetWindowPos.Call(hwnd, ^uintptr(1), 0, 0, 0, 0, 0x0001|0x0002|0x0010|0x0020) // NOTOPMOST, FRAMECHANGED
	st.place.Length = uint32(unsafe.Sizeof(st.place))
	if !st.wasShown {
		st.place.ShowCmd = 0 // SW_HIDE
	}
	procOvSetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&st.place)))
	if st.wasShown {
		ShowBehind(hwnd)
	}
	if st.Game != 0 {
		if ok, _, _ := procOvIsWindow.Call(st.Game); ok != 0 {
			procKeybdEvent.Call(0x12, 0, 0, 0)
			procOvSetForegroundWindow.Call(st.Game)
			procKeybdEvent.Call(0x12, 0, 2, 0)
		}
	}
}

// Hotkey bir kısayol.
type Hotkey struct {
	Mods uint32 // MOD_ALT=1, MOD_CONTROL=2, MOD_SHIFT=4
	VK   uint32
}

// ParseHotkey "shift+tab", "shift+f1", "ctrl+shift+o".
func ParseHotkey(s string) (Hotkey, bool) {
	var h Hotkey
	for _, p := range strings.Split(strings.ToLower(s), "+") {
		switch p {
		case "shift":
			h.Mods |= 4
		case "ctrl":
			h.Mods |= 2
		case "alt":
			h.Mods |= 1
		case "tab":
			h.VK = 0x09
		case "f1":
			h.VK = 0x70
		case "o":
			h.VK = 'O'
		default:
			return h, false
		}
	}
	return h, h.VK != 0 && h.Mods != 0
}

// HotkeyID WM_HOTKEY kimliği.
const HotkeyID = 0x5348

// RegisterOverlayHotkey kısayolu pencereye bağlar (pencerenin iş parçacığında çağrılmalı).
func RegisterOverlayHotkey(hwnd uintptr, h Hotkey) bool {
	r, _, _ := procOvRegisterHotKey.Call(hwnd, HotkeyID, uintptr(h.Mods|0x4000), uintptr(h.VK)) // MOD_NOREPEAT
	return r != 0
}

// UnregisterOverlayHotkey kısayolu bırakır.
func UnregisterOverlayHotkey(hwnd uintptr) {
	procOvUnregisterHotKey.Call(hwnd, HotkeyID)
}
