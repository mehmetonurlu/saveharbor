// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package winx

import (
	"errors"
	"syscall"
	"time"
	"unsafe"

	"saveharbor/internal/i18n"
)

// 0.8.1: yönetici izniyle açılan bir programın bitmesini bekleyip çıkış kodunu almak için
// (ağ servisi kurulumu). ShellExecute sadece başlatır; kurulumun sonunu ve hatasını göremiyorduk.

var (
	procShellExecuteExW     = shell32.NewProc("ShellExecuteExW")
	procWaitForSingleObject = kernel32.NewProc("WaitForSingleObject")
	procGetExitCodeProcess  = kernel32.NewProc("GetExitCodeProcess")
	procCloseHandleSW       = kernel32.NewProc("CloseHandle")
)

// shellExecuteInfo = SHELLEXECUTEINFOW (amd64'te 112 bayt; alan hizalaması Go ile aynı).
type shellExecuteInfo struct {
	cbSize       uint32
	fMask        uint32
	hwnd         uintptr
	lpVerb       *uint16
	lpFile       *uint16
	lpParameters *uint16
	lpDirectory  *uint16
	nShow        int32
	hInstApp     uintptr
	lpIDList     uintptr
	lpClass      *uint16
	hkeyClass    uintptr
	dwHotKey     uint32
	hIcon        uintptr
	hProcess     uintptr
}

const (
	seeMaskNoCloseProcess = 0x00000040
	seeMaskNoAsync        = 0x00000100
	seeMaskFlagNoUI       = 0x00000400
)

// ErrCancelled kullanıcı Windows izin penceresinde "Hayır" dedi.
var ErrCancelled = i18n.E("permission not granted")

// ShellExecuteWait programı başlatır (verb "runas" = yönetici izni sorar), bitmesini en fazla
// timeout kadar bekler ve çıkış kodunu döner. Süre dolarsa hata döner (program çalışmaya devam eder).
func ShellExecuteWait(verb, file, args, dir string, timeout time.Duration) (uint32, error) {
	var si shellExecuteInfo
	si.cbSize = uint32(unsafe.Sizeof(si))
	si.fMask = seeMaskNoCloseProcess | seeMaskNoAsync | seeMaskFlagNoUI
	si.lpVerb = ptrOrNilP(verb)
	si.lpFile = ptr(file)
	si.lpParameters = ptrOrNilP(args)
	si.lpDirectory = ptrOrNilP(dir)
	si.nShow = 0 // SW_HIDE: konsol penceresi açılmasın
	r, _, e := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&si)))
	if r == 0 {
		if errno, ok := e.(syscall.Errno); ok && errno == 1223 { // ERROR_CANCELLED
			return 0, ErrCancelled
		}
		return 0, errors.New(i18n.T("couldn't start: ") + e.Error())
	}
	if si.hProcess == 0 {
		return 0, i18n.E("couldn't get a handle to the started program")
	}
	defer procCloseHandleSW.Call(si.hProcess)
	ms := uint32(timeout / time.Millisecond)
	w, _, _ := procWaitForSingleObject.Call(si.hProcess, uintptr(ms))
	if w != 0 { // WAIT_OBJECT_0 değil
		return 0, i18n.E("timed out")
	}
	var code uint32
	if ok, _, e := procGetExitCodeProcess.Call(si.hProcess, uintptr(unsafe.Pointer(&code))); ok == 0 {
		return 0, errors.New(i18n.T("couldn't read the exit code: ") + e.Error())
	}
	return code, nil
}

func ptrOrNilP(s string) *uint16 {
	if s == "" {
		return nil
	}
	return ptr(s)
}
