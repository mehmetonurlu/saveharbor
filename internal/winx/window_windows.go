// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package winx

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

var (
	dwmapi = syscall.NewLazyDLL("dwmapi.dll")

	procShowWindow              = user32.NewProc("ShowWindow")
	procIsIconic                = user32.NewProc("IsIconic")
	procIsWindowVisible         = user32.NewProc("IsWindowVisible")
	procSetWindowPos            = user32.NewProc("SetWindowPos")
	procKeybdEvent              = user32.NewProc("keybd_event")
	procGetForegroundWindow     = user32.NewProc("GetForegroundWindow")
	procDwmSetWindowAttribute   = dwmapi.NewProc("DwmSetWindowAttribute")
	procCreateMutexW            = kernel32.NewProc("CreateMutexW")
	procCoInitializeEx          = ole32.NewProc("CoInitializeEx")
	procCoUninitialize          = ole32.NewProc("CoUninitialize")
	procCoCreateInstance        = ole32.NewProc("CoCreateInstance")
	procSHCreateItemFromParsing = shell32.NewProc("SHCreateItemFromParsingName")
)

// WebView2DownloadURL Microsoft'un WebView2 indirme sayfası.
const WebView2DownloadURL = "https://go.microsoft.com/fwlink/p/?LinkId=2124703"

// ScaleDPI 96 dpi'lik bir boyutu sistem ölçeğine çevirir.
func ScaleDPI(v int) int {
	if procGetDpiForSystem.Find() != nil {
		return v
	}
	dpi, _, _ := procGetDpiForSystem.Call()
	if dpi == 0 {
		return v
	}
	return v * int(dpi) / 96
}

// ScreenSize birincil ekranın fiziksel boyutu.
func ScreenSize() (int, int) {
	w, _, _ := procGetSystemMetrics.Call(0)
	h, _, _ := procGetSystemMetrics.Call(1)
	return int(w), int(h)
}

func HideWindow(hwnd uintptr) { procShowWindow.Call(hwnd, 0) }

func IsVisible(hwnd uintptr) bool {
	r, _, _ := procIsWindowVisible.Call(hwnd)
	return r != 0
}

func IsMinimized(hwnd uintptr) bool {
	r, _, _ := procIsIconic.Call(hwnd)
	return r != 0
}

func IsForeground(hwnd uintptr) bool {
	r, _, _ := procGetForegroundWindow.Call()
	return r == hwnd
}

// ShowAndFocus pencereyi geri getirip öne alır.
func ShowAndFocus(hwnd uintptr) {
	if IsMinimized(hwnd) {
		procShowWindow.Call(hwnd, 9) // SW_RESTORE
	} else {
		procShowWindow.Call(hwnd, 5) // SW_SHOW
	}
	procKeybdEvent.Call(0x12, 0, 0, 0) // ALT: arka plandaki süreç öne geçebilsin
	procSetForegroundWindow.Call(hwnd)
	procKeybdEvent.Call(0x12, 0, 2, 0)
	const noMoveSize = 0x0001 | 0x0002
	procSetWindowPos.Call(hwnd, ^uintptr(0), 0, 0, 0, 0, noMoveSize) // HWND_TOPMOST
	procSetWindowPos.Call(hwnd, ^uintptr(1), 0, 0, 0, 0, noMoveSize) // HWND_NOTOPMOST
	procSetForegroundWindow.Call(hwnd)
}

// ShowBehind pencereyi odak almadan, diğer pencerelerin arkasında gösterir: önde oyun varsa ona
// dokunmaz (yeniden başlatma/güncelleme sonrası pencere oyunun önüne fırlamasın).
func ShowBehind(hwnd uintptr) {
	procSetWindowPos.Call(hwnd, 1, 0, 0, 0, 0, 0x0001|0x0002|0x0010|0x0040) // HWND_BOTTOM; NOSIZE|NOMOVE|NOACTIVATE|SHOWWINDOW
}

// SetTitleBarDark başlık çubuğunu SaveHarbor temasına boyar (Windows 10 20H1+/11).
func SetTitleBarDark(hwnd uintptr) {
	if procDwmSetWindowAttribute.Find() != nil {
		return
	}
	on := int32(1)
	caption := uint32(0x000D0B0B) // #0B0B0D (BGR)
	text := uint32(0x00E4E9EC)    // #ECE9E4
	border := uint32(0x002A20E4)  // #E4202A kırmızı kenar
	procDwmSetWindowAttribute.Call(hwnd, 20, uintptr(unsafe.Pointer(&on)), 4)
	procDwmSetWindowAttribute.Call(hwnd, 19, uintptr(unsafe.Pointer(&on)), 4)
	procDwmSetWindowAttribute.Call(hwnd, 35, uintptr(unsafe.Pointer(&caption)), 4)
	procDwmSetWindowAttribute.Call(hwnd, 36, uintptr(unsafe.Pointer(&text)), 4)
	procDwmSetWindowAttribute.Call(hwnd, 34, uintptr(unsafe.Pointer(&border)), 4)
}

// SingleInstanceLock adlı bir mutex oluşturur; false = başka bir kopya çalışıyor.
func SingleInstanceLock(name string) bool {
	h, _, err := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(ptr(name))))
	if err == syscall.Errno(183) { // ERROR_ALREADY_EXISTS
		if h != 0 {
			syscall.CloseHandle(syscall.Handle(h))
		}
		return false
	}
	if h != 0 {
		instanceHandle = syscall.Handle(h)
	}
	return h != 0
}

var instanceHandle syscall.Handle

// ReleaseSingleInstance tek kopya kilidini bırakır (güncellemede yeni sürüm açılabilsin diye).
func ReleaseSingleInstance() {
	if instanceHandle != 0 {
		syscall.CloseHandle(instanceHandle)
		instanceHandle = 0
	}
}

// KillRunning aynı adlı diğer süreçleri sonlandırır (bu süreç hariç).
func KillRunning(image string) {
	_ = HiddenCmd("taskkill", "/F", "/IM", image, "/FI", "PID ne "+strconv.Itoa(os.Getpid())).Run()
}

// DeleteLater bu süreç kapandıktan birkaç saniye sonra klasörü siler.
func DeleteLater(dir string) {
	dir = strings.TrimRight(dir, `\`)
	cmd := exec.Command("cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: CREATE_NO_WINDOW,
		CmdLine: `cmd.exe /c ping -n 4 127.0.0.1 >nul & rmdir /s /q "` + dir + `"`}
	cmd.Dir = os.TempDir()
	_ = cmd.Start()
}

// RegKeyExists anahtar var mı?
func RegKeyExists(root syscall.Handle, path string) bool {
	var h syscall.Handle
	if err := syscall.RegOpenKeyEx(root, ptr(path), 0, syscall.KEY_READ, &h); err != nil {
		return false
	}
	syscall.RegCloseKey(h)
	return true
}
