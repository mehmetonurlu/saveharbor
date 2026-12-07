// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package winx

import (
	"strings"
	"syscall"
	"unsafe"
)

const (
	KEY_WOW64_64KEY = 0x0100
	KEY_WOW64_32KEY = 0x0200
)

var (
	HKLM syscall.Handle = syscall.HKEY_LOCAL_MACHINE
	HKCU syscall.Handle = syscall.HKEY_CURRENT_USER

	procRegCreateKeyExW = advapi32.NewProc("RegCreateKeyExW")
	procRegSetValueExW  = advapi32.NewProc("RegSetValueExW")
	procRegDeleteTreeW  = advapi32.NewProc("RegDeleteTreeW")
	procRegDeleteValueW = advapi32.NewProc("RegDeleteValueW")
)

// RegSubkeys alt anahtar isimlerini döndürür. view: 0, KEY_WOW64_64KEY veya KEY_WOW64_32KEY.
func RegSubkeys(root syscall.Handle, path string, view uint32) []string {
	var h syscall.Handle
	if err := syscall.RegOpenKeyEx(root, ptr(path), 0, syscall.KEY_READ|view, &h); err != nil {
		return nil
	}
	defer syscall.RegCloseKey(h)
	var out []string
	buf := make([]uint16, 512)
	for i := uint32(0); i < 100000; i++ {
		n := uint32(len(buf))
		if err := syscall.RegEnumKeyEx(h, i, &buf[0], &n, nil, nil, nil, nil); err != nil {
			break
		}
		out = append(out, syscall.UTF16ToString(buf[:n]))
	}
	return out
}

// RegString bir metin değeri okur ("" = varsayılan değer).
func RegString(root syscall.Handle, path, name string, view uint32) string {
	var h syscall.Handle
	if err := syscall.RegOpenKeyEx(root, ptr(path), 0, syscall.KEY_READ|view, &h); err != nil {
		return ""
	}
	defer syscall.RegCloseKey(h)
	var typ, n uint32
	np := ptr(name)
	if err := syscall.RegQueryValueEx(h, np, nil, &typ, nil, &n); err != nil || n == 0 {
		return ""
	}
	buf := make([]uint16, n/2+1)
	if err := syscall.RegQueryValueEx(h, np, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &n); err != nil {
		return ""
	}
	switch typ {
	case syscall.REG_SZ, syscall.REG_EXPAND_SZ:
		return syscall.UTF16ToString(buf)
	case syscall.REG_DWORD:
		return itoa(int(*(*uint32)(unsafe.Pointer(&buf[0]))))
	}
	return ""
}

// RegDWORD bir DWORD değeri okur.
func RegDWORD(root syscall.Handle, path, name string, view uint32) (uint32, bool) {
	var h syscall.Handle
	if err := syscall.RegOpenKeyEx(root, ptr(path), 0, syscall.KEY_READ|view, &h); err != nil {
		return 0, false
	}
	defer syscall.RegCloseKey(h)
	var typ uint32
	var v uint32
	n := uint32(4)
	if err := syscall.RegQueryValueEx(h, ptr(name), nil, &typ, (*byte)(unsafe.Pointer(&v)), &n); err != nil || typ != syscall.REG_DWORD {
		return 0, false
	}
	return v, true
}

func regCreate(root syscall.Handle, path string) (syscall.Handle, error) {
	var h syscall.Handle
	r, _, _ := procRegCreateKeyExW.Call(uintptr(root), uintptr(unsafe.Pointer(ptr(path))), 0, 0, 0,
		uintptr(syscall.KEY_WRITE|syscall.KEY_READ), 0, uintptr(unsafe.Pointer(&h)), 0)
	if r != 0 {
		return 0, syscall.Errno(r)
	}
	return h, nil
}

// RegSetString metin değeri yazar (anahtarı gerekirse oluşturur).
func RegSetString(root syscall.Handle, path, name, value string) error {
	h, err := regCreate(root, path)
	if err != nil {
		return err
	}
	defer syscall.RegCloseKey(h)
	v, _ := syscall.UTF16FromString(value)
	r, _, _ := procRegSetValueExW.Call(uintptr(h), uintptr(unsafe.Pointer(ptr(name))), 0, syscall.REG_SZ,
		uintptr(unsafe.Pointer(&v[0])), uintptr(len(v)*2))
	if r != 0 {
		return syscall.Errno(r)
	}
	return nil
}

// RegSetDWORD DWORD değeri yazar.
func RegSetDWORD(root syscall.Handle, path, name string, value uint32) error {
	h, err := regCreate(root, path)
	if err != nil {
		return err
	}
	defer syscall.RegCloseKey(h)
	r, _, _ := procRegSetValueExW.Call(uintptr(h), uintptr(unsafe.Pointer(ptr(name))), 0, syscall.REG_DWORD,
		uintptr(unsafe.Pointer(&value)), 4)
	if r != 0 {
		return syscall.Errno(r)
	}
	return nil
}

// RegDeleteValue değeri siler.
func RegDeleteValue(root syscall.Handle, path, name string) {
	var h syscall.Handle
	if err := syscall.RegOpenKeyEx(root, ptr(path), 0, syscall.KEY_WRITE, &h); err != nil {
		return
	}
	defer syscall.RegCloseKey(h)
	procRegDeleteValueW.Call(uintptr(h), uintptr(unsafe.Pointer(ptr(name))))
}

// RegDeleteTree anahtarı tüm alt anahtarlarıyla siler.
func RegDeleteTree(root syscall.Handle, path string) {
	procRegDeleteTreeW.Call(uintptr(root), uintptr(unsafe.Pointer(ptr(path))))
	var h syscall.Handle
	// RegDeleteTree anahtarın kendisini bırakabilir: üst anahtardan sil
	parent, leaf := splitParent(path)
	if err := syscall.RegOpenKeyEx(root, ptr(parent), 0, syscall.KEY_WRITE, &h); err == nil {
		advapi32.NewProc("RegDeleteKeyW").Call(uintptr(h), uintptr(unsafe.Pointer(ptr(leaf))))
		syscall.RegCloseKey(h)
	}
}

func splitParent(p string) (string, string) {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '\\' {
			return p[:i], p[i+1:]
		}
	}
	return "", p
}

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

// SetAutostart Windows açılışında çalıştırmayı ayarlar.
func SetAutostart(name, command string, on bool) error {
	if on {
		return RegSetString(HKCU, runKey, name, command)
	}
	RegDeleteValue(HKCU, runKey, name)
	return nil
}

// Autostart açılışta çalışma kaydı var mı?
func Autostart(name string) bool {
	return RegString(HKCU, runKey, name, 0) != ""
}

// regSub "HKEY_CURRENT_USER/Software/X" -> "Software\X" (sadece HKCU desteklenir).
func regSub(key string) (string, bool) {
	k := strings.ReplaceAll(key, "/", `\`)
	const p = `HKEY_CURRENT_USER\`
	if len(k) <= len(p) || !strings.EqualFold(k[:len(p)], p) {
		return "", false
	}
	return k[len(p):], true
}

// RegDisplay kuralı ekranda gösterilecek biçime çevirir.
func RegDisplay(key string) string {
	if sub, ok := regSub(key); ok {
		return `HKCU\` + sub
	}
	return key
}

// RegSaveExists kayıt defteri save anahtarı bu bilgisayarda var mı?
func RegSaveExists(key string) bool {
	sub, ok := regSub(key)
	return ok && RegKeyExists(HKCU, sub)
}

// RegExport bir HKCU anahtarını .reg dosyasına aktarır.
func RegExport(key, dst string) error {
	sub, ok := regSub(key)
	if !ok || !RegKeyExists(HKCU, sub) {
		return syscall.ERROR_FILE_NOT_FOUND
	}
	return HiddenCmd("reg.exe", "export", `HKCU\`+sub, dst, "/y").Run()
}

// RegImport .reg dosyasını kayıt defterine geri yükler.
func RegImport(src string) error {
	return HiddenCmd("reg.exe", "import", src).Run()
}
