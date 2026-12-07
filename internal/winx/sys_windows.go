// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

// Package winx: SaveHarbor için Windows yardımcıları (harici paket kullanmadan, doğrudan Win32 API).
package winx

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	"saveharbor/internal/i18n"
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
	crypt32  = syscall.NewLazyDLL("crypt32.dll")

	procQueryFullProcessImageNameW = kernel32.NewProc("QueryFullProcessImageNameW")
	procLocalFree                  = kernel32.NewProc("LocalFree")
	procGetModuleHandleW           = kernel32.NewProc("GetModuleHandleW")
	procMessageBoxW                = user32.NewProc("MessageBoxW")
	procGetSystemMetrics           = user32.NewProc("GetSystemMetrics")
	procGetDpiForSystem            = user32.NewProc("GetDpiForSystem")
	procShellExecuteW              = shell32.NewProc("ShellExecuteW")
	procSHGetKnownFolderPath       = shell32.NewProc("SHGetKnownFolderPath")
	procCoTaskMemFree              = ole32.NewProc("CoTaskMemFree")
	procCryptProtectData           = crypt32.NewProc("CryptProtectData")
	procCryptUnprotectData         = crypt32.NewProc("CryptUnprotectData")
)

const CREATE_NO_WINDOW = 0x08000000

// MessageBox bayrakları
const (
	MB_OK              = 0x0
	MB_OKCANCEL        = 0x1
	MB_YESNOCANCEL     = 0x3
	MB_YESNO           = 0x4
	MB_ICONERROR       = 0x10
	MB_ICONQUESTION    = 0x20
	MB_ICONWARNING     = 0x30
	MB_ICONINFORMATION = 0x40
	MB_DEFBUTTON2      = 0x100
	MB_SETFOREGROUND   = 0x10000
	MB_TOPMOST         = 0x40000
	IDOK               = 1
	IDCANCEL           = 2
	IDYES              = 6
	IDNO               = 7
)

func ptr(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func ptrOrNil(s string) uintptr {
	if s == "" {
		return 0
	}
	return uintptr(unsafe.Pointer(ptr(s)))
}

// UTF16PtrToString sıfır sonlu UTF-16 metni okur.
func UTF16PtrToString(p *uint16) string {
	if p == nil {
		return ""
	}
	n := 0
	for q := unsafe.Pointer(p); *(*uint16)(q) != 0; n++ {
		q = unsafe.Add(q, 2)
	}
	return syscall.UTF16ToString(unsafe.Slice(p, n))
}

// MessageBox standart Windows mesaj kutusu.
func MessageBox(title, text string, flags uint32) int {
	r, _, _ := procMessageBoxW.Call(0, uintptr(unsafe.Pointer(ptr(text))), uintptr(unsafe.Pointer(ptr(title))), uintptr(flags|MB_SETFOREGROUND|MB_TOPMOST))
	return int(r)
}

// ShellOpen dosya/klasör/URL'yi varsayılan uygulamayla açar.
func ShellOpen(target string) error {
	return ShellExecute("open", target, "", "")
}

// ShellExecute programı Windows kabuğu üzerinden başlatır (gerekirse UAC sorar).
func ShellExecute(verb, file, args, dir string) error {
	r, _, _ := procShellExecuteW.Call(0, ptrOrNil(verb), uintptr(unsafe.Pointer(ptr(file))), ptrOrNil(args), ptrOrNil(dir), 1)
	if r <= 32 {
		return errors.New(i18n.T("couldn't start: ") + file + " (" + shellErr(r) + ")")
	}
	return nil
}

func shellErr(r uintptr) string {
	switch r {
	case 2:
		return i18n.T("file not found")
	case 3:
		return i18n.T("folder not found")
	case 5:
		return i18n.T("access denied")
	case 1223:
		return i18n.T("cancelled")
	}
	return i18n.T("error code ") + itoa(int(r))
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// HiddenCmd konsol penceresi açmadan komut hazırlar.
func HiddenCmd(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: CREATE_NO_WINDOW}
	return c
}

// GUID Windows GUID yapısı.
type GUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	FOLDERID_Documents       = GUID{0xFDD39AD0, 0x238F, 0x46AF, [8]byte{0xAD, 0xB4, 0x6C, 0x85, 0x48, 0x03, 0x69, 0xC7}}
	FOLDERID_SavedGames      = GUID{0x4C5C32FF, 0xBB9D, 0x43B0, [8]byte{0xB5, 0xB4, 0x2D, 0x72, 0xE5, 0x4E, 0xAA, 0xA4}}
	FOLDERID_LocalAppDataLow = GUID{0xA520A1A4, 0x1780, 0x4FF6, [8]byte{0xBD, 0x18, 0x16, 0x73, 0x43, 0xC5, 0xAF, 0x16}}
	FOLDERID_Desktop         = GUID{0xB4BFCC3A, 0xDB2C, 0x424C, [8]byte{0xB0, 0x29, 0x7F, 0xE9, 0x9A, 0x87, 0xC6, 0x41}}
	FOLDERID_Programs        = GUID{0xA77F5D77, 0x2E2B, 0x44C3, [8]byte{0xA6, 0xA2, 0xAB, 0xA6, 0x01, 0x05, 0x4A, 0x51}}
	FOLDERID_Public          = GUID{0xDFDF76A2, 0xC82A, 0x4D63, [8]byte{0x90, 0x6A, 0x56, 0x44, 0xAC, 0x45, 0x73, 0x85}}
)

// KnownFolder Windows bilinen klasör yolunu döndürür (OneDrive'a taşınmış Belgeler dahil).
func KnownFolder(id GUID) string {
	var p *uint16
	r, _, _ := procSHGetKnownFolderPath.Call(uintptr(unsafe.Pointer(&id)), 0, 0, uintptr(unsafe.Pointer(&p)))
	if r != 0 || p == nil {
		return ""
	}
	defer procCoTaskMemFree.Call(uintptr(unsafe.Pointer(p)))
	return UTF16PtrToString(p)
}

// ScreenSizeDIP birincil ekran boyutu (ölçeklenmiş mantıksal piksel).
func ScreenSizeDIP() (int, int) {
	w, _, _ := procGetSystemMetrics.Call(0)
	h, _, _ := procGetSystemMetrics.Call(1)
	dpi := uintptr(96)
	if procGetDpiForSystem.Find() == nil {
		if d, _, _ := procGetDpiForSystem.Call(); d > 0 {
			dpi = d
		}
	}
	return int(w) * 96 / int(dpi), int(h) * 96 / int(dpi)
}

// ExeDir çalışan programın klasörü.
func ExeDir() string {
	p, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(p)
}

// ---------------------------------------------------------------- DPAPI

type dataBlob struct {
	cb   uint32
	data *byte
}

func blob(b []byte) *dataBlob {
	if len(b) == 0 {
		return &dataBlob{}
	}
	return &dataBlob{uint32(len(b)), &b[0]}
}

func (b *dataBlob) bytes() []byte {
	if b.data == nil || b.cb == 0 {
		return nil
	}
	out := make([]byte, b.cb)
	copy(out, unsafe.Slice(b.data, b.cb))
	return out
}

// Protect veriyi Windows kullanıcı hesabına bağlı olarak şifreler (DPAPI).
func Protect(data []byte) ([]byte, error) {
	var out dataBlob
	r, _, err := procCryptProtectData.Call(uintptr(unsafe.Pointer(blob(data))), 0, 0, 0, 0, 0x1, uintptr(unsafe.Pointer(&out)))
	if r == 0 {
		return nil, err
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.data)))
	return out.bytes(), nil
}

// Unprotect DPAPI şifresini çözer.
func Unprotect(data []byte) ([]byte, error) {
	var out dataBlob
	r, _, err := procCryptUnprotectData.Call(uintptr(unsafe.Pointer(blob(data))), 0, 0, 0, 0, 0x1, uintptr(unsafe.Pointer(&out)))
	if r == 0 {
		return nil, err
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.data)))
	return out.bytes(), nil
}

// ShortcutPaths SaveHarbor kısayollarının konumları (masaüstü, Başlat menüsü).
func ShortcutPaths() []string {
	var out []string
	if d := KnownFolder(FOLDERID_Desktop); d != "" {
		out = append(out, filepath.Join(d, "SaveHarbor.lnk"))
	}
	if d := KnownFolder(FOLDERID_Programs); d != "" {
		out = append(out, filepath.Join(d, "SaveHarbor.lnk"))
	}
	return out
}

// DesktopShortcut masaüstü kısayol yolu.
func DesktopShortcut() string {
	if d := KnownFolder(FOLDERID_Desktop); d != "" {
		return filepath.Join(d, "SaveHarbor.lnk")
	}
	return ""
}

// StartMenuShortcut Başlat menüsü kısayol yolu.
func StartMenuShortcut() string {
	if d := KnownFolder(FOLDERID_Programs); d != "" {
		return filepath.Join(d, "SaveHarbor.lnk")
	}
	return ""
}

// MessageBoxOwner bir pencereye bağlı mesaj kutusu.
func MessageBoxOwner(owner uintptr, title, text string, flags uint32) int {
	r, _, _ := procMessageBoxW.Call(owner, uintptr(unsafe.Pointer(ptr(text))), uintptr(unsafe.Pointer(ptr(title))), uintptr(flags|MB_SETFOREGROUND))
	return int(r)
}
