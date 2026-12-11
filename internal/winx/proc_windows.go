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

const PROCESS_QUERY_LIMITED_INFORMATION = 0x1000

// Proc çalışan bir süreç.
type Proc struct {
	PID  uint32
	Name string
}

// ListProcesses çalışan süreçleri listeler.
func ListProcesses() []Proc {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer syscall.CloseHandle(snap)
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	if err := syscall.Process32First(snap, &e); err != nil {
		return nil
	}
	var out []Proc
	for {
		out = append(out, Proc{PID: e.ProcessID, Name: syscall.UTF16ToString(e.ExeFile[:])})
		if err := syscall.Process32Next(snap, &e); err != nil {
			break
		}
	}
	return out
}

// ProcessPath sürecin tam exe yolu ("" = erişilemedi).
func ProcessPath(pid uint32) string {
	h, err := syscall.OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer syscall.CloseHandle(h)
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	r, _, _ := procQueryFullProcessImageNameW.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

var (
	ntdll                         = syscall.NewLazyDLL("ntdll.dll")
	procNtQueryInformationProcess = ntdll.NewProc("NtQueryInformationProcess")
)

// ProcessCommandLine sürecin komut satırı ("" = erişilemedi). Windows 8.1+ (ProcessCommandLineInformation).
// Sadece PROCESS_QUERY_LIMITED_INFORMATION ister; başka sürecin belleğini okumaz.
func ProcessCommandLine(pid uint32) string {
	h, err := syscall.OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer syscall.CloseHandle(h)
	const processCommandLineInformation = 60
	buf := make([]byte, 8192)
	for try := 0; ; try++ {
		var need uint32
		r, _, _ := procNtQueryInformationProcess.Call(uintptr(h), processCommandLineInformation,
			uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&need)))
		if r == 0 {
			break
		}
		if try == 0 && need > uint32(len(buf)) && need <= 1<<20 {
			buf = make([]byte, need)
			continue
		}
		return ""
	}
	// Tamponun başında UNICODE_STRING {Length, MaximumLength uint16; Buffer *uint16}, metin aynı tamponun içinde.
	type unicodeString struct {
		Length, MaximumLength uint16
		Buffer                uintptr
	}
	if len(buf) < int(unsafe.Sizeof(unicodeString{})) {
		return ""
	}
	us := (*unicodeString)(unsafe.Pointer(&buf[0]))
	base := uintptr(unsafe.Pointer(&buf[0]))
	if us.Buffer < base || us.Length == 0 {
		return ""
	}
	off := int(us.Buffer - base)
	n := int(us.Length)
	if off < 0 || off+n > len(buf) || n%2 != 0 {
		return ""
	}
	u := make([]uint16, n/2)
	for i := range u {
		u[i] = uint16(buf[off+2*i]) | uint16(buf[off+2*i+1])<<8
	}
	return syscall.UTF16ToString(u)
}

// ---------------------------------------------------------------- görünür pencere başlıkları (1.1.1)

var (
	procEnumWindows              = user32.NewProc("EnumWindows")
	procGetWindowTextW           = user32.NewProc("GetWindowTextW")
	procGetWindowTextLengthW     = user32.NewProc("GetWindowTextLengthW")
	procIsWindowVisibleTitle     = user32.NewProc("IsWindowVisible")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")

	titlesMu  sync.Mutex
	titlesOut map[uint32][]string
	// syscall.NewCallback kalıcı bir kayıt açar (sayısı sınırlı): bir kez oluşturulur.
	titlesCB = syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		if v, _, _ := procIsWindowVisibleTitle.Call(hwnd); v == 0 {
			return 1
		}
		n, _, _ := procGetWindowTextLengthW.Call(hwnd)
		if n == 0 || n > 512 {
			return 1
		}
		buf := make([]uint16, n+1)
		procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), n+1)
		var pid uint32
		procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if pid != 0 {
			titlesOut[pid] = append(titlesOut[pid], syscall.UTF16ToString(buf))
		}
		return 1
	})
)

// WindowTitles görünür üst düzey pencerelerin başlıkları, süreç kimliğine göre.
func WindowTitles() map[uint32][]string {
	titlesMu.Lock()
	defer titlesMu.Unlock()
	titlesOut = map[uint32][]string{}
	procEnumWindows.Call(titlesCB, 0)
	out := titlesOut
	titlesOut = nil
	return out
}

var procGetLongPathNameW = kernel32.NewProc("GetLongPathNameW")

// LongPath 8.3 kısa adlı bir yolu (C:\Users\MEHMET~1\...) uzun adına çevirir; çevrilemezse aynen döndürür (1.2).
// Prism, ASCII dışı karakterli instance yollarını Java'ya kısa adla verir.
func LongPath(p string) string {
	in, err := syscall.UTF16PtrFromString(p)
	if err != nil {
		return p
	}
	buf := make([]uint16, 1024)
	n, _, _ := procGetLongPathNameW.Call(uintptr(unsafe.Pointer(in)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 || int(n) > len(buf) {
		return p
	}
	return syscall.UTF16ToString(buf[:n])
}
