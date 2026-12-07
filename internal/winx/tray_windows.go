// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package winx

import (
	"sync"
	"syscall"
	"unsafe"
)

// Hızlı İndir'deki tepsi simgesinden uyarlandı. Pencerenin mesaj döngüsünü (UI iş parçacığı) kullanır.

var (
	procRegisterClassExW       = user32.NewProc("RegisterClassExW")
	procCreateWindowExW        = user32.NewProc("CreateWindowExW")
	procDefWindowProcW         = user32.NewProc("DefWindowProcW")
	procPostMessageW           = user32.NewProc("PostMessageW")
	procLoadImageW             = user32.NewProc("LoadImageW")
	procCreatePopupMenu        = user32.NewProc("CreatePopupMenu")
	procAppendMenuW            = user32.NewProc("AppendMenuW")
	procTrackPopupMenu         = user32.NewProc("TrackPopupMenu")
	procDestroyMenu            = user32.NewProc("DestroyMenu")
	procSetMenuDefaultItem     = user32.NewProc("SetMenuDefaultItem")
	procGetCursorPos           = user32.NewProc("GetCursorPos")
	procSetForegroundWindow    = user32.NewProc("SetForegroundWindow")
	procRegisterWindowMessageW = user32.NewProc("RegisterWindowMessageW")
	procShellNotifyIconW       = shell32.NewProc("Shell_NotifyIconW")
)

type notifyIconData struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         GUID
	HBalloonIcon     uintptr
}

type wndClassEx struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type point struct{ X, Y int32 }

const (
	wmTray          = 0x8000 + 21
	nimAdd          = 0
	nimModify       = 1
	nimDelete       = 2
	nifMessage      = 0x1
	nifIcon         = 0x2
	nifTip          = 0x4
	nifInfo         = 0x10
	nifShowTip      = 0x80
	niifUser        = 0x4
	niifLargeIcon   = 0x20
	wmLButtonUp     = 0x202
	wmLButtonDbl    = 0x203
	wmRButtonUp     = 0x205
	ninBalloonClick = 0x405
)

// MenuItem tepsi menüsü öğesi. Boş Text ayırıcı ekler.
type MenuItem struct {
	Text     string
	Default  bool
	Disabled bool
	OnClick  func()
}

// Tray bildirim alanı simgesi.
type Tray struct {
	mu             sync.Mutex
	hwnd           uintptr
	icon, big      uintptr
	tip            string
	OnOpen         func()
	OnBalloonClick func()
	Menu           func() []MenuItem
	taskbarMsg     uintptr
	added          bool
}

var theTray *Tray

func moduleHandle() uintptr {
	h, _, _ := procGetModuleHandleW.Call(0)
	return h
}

func loadIcon(id, size int) uintptr {
	h, _, _ := procLoadImageW.Call(moduleHandle(), uintptr(id), 1, uintptr(size), uintptr(size), 0)
	return h
}

// NewTray simgeyi oluşturur. UI iş parçacığında (mesaj döngüsünün olduğu yerde) çağrılmalı.
func NewTray(iconID int, tip string) *Tray {
	t := &Tray{tip: tip}
	sm, _, _ := procGetSystemMetrics.Call(49) // SM_CXSMICON
	lg, _, _ := procGetSystemMetrics.Call(11) // SM_CXICON
	t.icon = loadIcon(iconID, int(sm))
	t.big = loadIcon(iconID, int(lg))
	cls := ptr("SaveHarborTray")
	wc := wndClassEx{LpfnWndProc: syscall.NewCallback(trayProc), HInstance: moduleHandle(), LpszClassName: cls}
	wc.CbSize = uint32(unsafe.Sizeof(wc))
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	t.hwnd, _, _ = procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(ptr("SaveHarbor Tepsi"))), 0, 0, 0, 0, 0, 0, 0, moduleHandle(), 0)
	t.taskbarMsg, _, _ = procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(ptr("TaskbarCreated"))))
	theTray = t
	t.add()
	return t
}

func (t *Tray) data() *notifyIconData {
	d := &notifyIconData{UID: 1, HWnd: t.hwnd, UCallbackMessage: wmTray, HIcon: t.icon}
	d.CbSize = uint32(unsafe.Sizeof(*d))
	copyUTF16(d.SzTip[:], t.tip)
	return d
}

func copyUTF16(dst []uint16, s string) {
	u, _ := syscall.UTF16FromString(s)
	if len(u) > len(dst) {
		u = u[:len(dst)]
		u[len(u)-1] = 0
	}
	copy(dst, u)
}

func (t *Tray) add() {
	d := t.data()
	d.UFlags = nifMessage | nifIcon | nifTip | nifShowTip
	r, _, _ := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(d)))
	t.added = r != 0
}

// SetTip üzerine gelince görünen yazıyı değiştirir.
func (t *Tray) SetTip(tip string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if tip == t.tip {
		return
	}
	t.tip = tip
	d := t.data()
	d.UFlags = nifTip | nifShowTip
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(d)))
}

// Balloon simgenin yanında bildirim gösterir (Windows 10/11'de bildirim kartı).
func (t *Tray) Balloon(title, msg string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	d := t.data()
	d.UFlags = nifInfo
	copyUTF16(d.SzInfoTitle[:], truncate(title, 60))
	copyUTF16(d.SzInfo[:], truncate(msg, 250))
	d.DwInfoFlags = niifUser | niifLargeIcon
	d.HBalloonIcon = t.big
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(d)))
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// Remove simgeyi kaldırır.
func (t *Tray) Remove() {
	if t == nil || !t.added {
		return
	}
	d := t.data()
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(d)))
	t.added = false
}

func (t *Tray) showMenu() {
	if t.Menu == nil {
		return
	}
	items := t.Menu()
	m, _, _ := procCreatePopupMenu.Call()
	if m == 0 {
		return
	}
	defer procDestroyMenu.Call(m)
	for i, it := range items {
		if it.Text == "" {
			procAppendMenuW.Call(m, 0x800, 0, 0)
			continue
		}
		fl := uintptr(0)
		if it.Disabled {
			fl = 0x1 // MF_GRAYED
		}
		procAppendMenuW.Call(m, fl, uintptr(i+1), uintptr(unsafe.Pointer(ptr(it.Text))))
		if it.Default {
			procSetMenuDefaultItem.Call(m, uintptr(i+1), 0)
		}
	}
	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(t.hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(m, 0x0100|0x0002|0x0020, uintptr(pt.X), uintptr(pt.Y), 0, t.hwnd, 0)
	procPostMessageW.Call(t.hwnd, 0, 0, 0)
	if cmd > 0 && int(cmd) <= len(items) {
		if f := items[cmd-1].OnClick; f != nil {
			f()
		}
	}
}

func trayProc(hwnd, msg, wp, lp uintptr) uintptr {
	t := theTray
	if t != nil && hwnd == t.hwnd {
		switch {
		case msg == wmTray:
			switch lp & 0xFFFF {
			case ninBalloonClick:
				if t.OnBalloonClick != nil {
					t.OnBalloonClick()
				} else if t.OnOpen != nil {
					t.OnOpen()
				}
			case wmLButtonUp, wmLButtonDbl:
				if t.OnOpen != nil {
					t.OnOpen()
				}
			case wmRButtonUp:
				t.showMenu()
			}
			return 0
		case t.taskbarMsg != 0 && msg == t.taskbarMsg:
			t.add() // Gezgin yeniden başladı
			return 0
		}
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
}
