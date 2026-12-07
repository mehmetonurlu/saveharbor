// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package main

// Birlikte Oyna bileşeni (0.8.2): kurulum sırasında ağ servisi de kurulur.
// Program yine kullanıcının klasörüne, yönetici izni olmadan kurulur; sadece servis için
// Windows bir kez izin sorar (servis SYSTEM olarak çalıştığı için Program Files'a kurulmak zorunda).
// Sonraki güncellemelerde servis kendini imzalı paketle UAC'sız yeniler (cmd/saveharbor/coop_app.go).

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"

	"saveharbor/internal/i18n"
	"saveharbor/internal/netproto"
	"saveharbor/internal/update"
	"saveharbor/internal/winx"
)

// netServiceVersion kurulu servisin sürümü; kurulu değilse "".
func netServiceVersion() string {
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return ""
	}
	defer windows.CloseServiceHandle(m)
	name, _ := windows.UTF16PtrFromString(netproto.ServiceName)
	s, err := windows.OpenService(m, name, windows.SERVICE_QUERY_STATUS)
	if err != nil {
		if !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return ""
		}
	} else {
		windows.CloseServiceHandle(s)
	}
	pf, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return "0.8.0"
	}
	b, err := os.ReadFile(filepath.Join(pf, "SaveHarbor", "Net", "version.txt"))
	if v := strings.TrimSpace(string(b)); err == nil && v != "" && len(v) < 20 {
		return v
	}
	return "0.8.0" // 0.8.0 servisi sürüm dosyası yazmazdı
}

// netAction kurulumun Birlikte Oyna için yapacağı iş: update.NetInstall / NetUpdate / NetCurrent.
func netAction() string { return update.NetSetupAction(netServiceVersion(), version) }

func currentUserSID() string {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return ""
	}
	return u.User.Sid.String()
}

// installNet kurulan klasördeki saveharbor-net.exe'yi yönetici izniyle çalıştırır ve bitmesini bekler.
// Kullanıcı izni vermezse winx.ErrCancelled döner (kurulum yine başarılı sayılır).
func installNet(dir string) error {
	exe := filepath.Join(dir, "saveharbor-net.exe")
	if _, err := os.Stat(exe); err != nil {
		return i18n.E("saveharbor-net.exe is missing from the setup package")
	}
	res := filepath.Join(os.TempDir(), fmt.Sprintf("saveharbor-net-%d.txt", time.Now().UnixNano()))
	defer os.Remove(res)
	params := "install " + currentUserSID() + ` "--result=` + res + `"`
	code, err := winx.ShellExecuteWait("runas", exe, params, dir, 3*time.Minute)
	if err != nil {
		return err
	}
	msg := ""
	if b, rerr := os.ReadFile(res); rerr == nil {
		msg = strings.TrimSpace(string(b))
	}
	if code != 0 {
		if msg == "" || msg == "ok" {
			msg = i18n.Tf("error code %d", code)
		}
		return errors.New(msg)
	}
	return nil
}
