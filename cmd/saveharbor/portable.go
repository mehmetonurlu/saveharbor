// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"saveharbor/internal/i18n"
	"saveharbor/internal/update"
	"saveharbor/internal/winx"
)

// Açılış türü (0.8.2): kurulu / klasöre çıkarılmış (taşınabilir) / arşivin içinden açılmış.
// Arşivin içinden (WinRAR, 7-Zip, Gezgin) açılan exe geçici bir klasörde TEK BAŞINA çalışır: yanında
// saveharbor-net.exe yoktur ve arşiv kapanınca silinir. Orada güncelleme kurmak, otomatik başlatma yazmak
// ya da sürümü "açılamadı" diye işaretlemek (veriler %APPDATA%'da ortak) kurulu kopyayı da bozar.

var (
	launchOnce sync.Once
	launchVal  string
)

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func launchKind() string {
	launchOnce.Do(func() {
		launchVal = update.LaunchInstalled
		exe, err := os.Executable()
		if err != nil || !strings.EqualFold(filepath.Base(exe), "SaveHarbor.exe") {
			return // geliştirme kopyası (run-dev.bat)
		}
		launchVal = update.LaunchKind(filepath.Dir(exe), winx.RegString(winx.HKCU, uninstallKey, "InstallLocation", 0), os.TempDir())
	})
	return launchVal
}

func inArchive() bool { return launchKind() == update.LaunchArchive }

// errInArchive arşivden açılmışken yapılamayan işler için.
var errInArchive = i18n.E("SaveHarbor was opened from inside an archive (WinRAR/zip), so this can't be done. Install SaveHarbor with \"Download installer\" at the top, then try again. Your play times and settings are kept.")

// cleanStaleAutostart otomatik başlatma kaydı, arşivden açılmış eski bir kopyanın artık var olmayan
// geçici exe'sini gösteriyorsa siler (0.8.1'de arşivden açıp "Windows açılınca başlat"ı seçenler için).
func cleanStaleAutostart() {
	exe := update.ExeFromCommand(winx.RegString(winx.HKCU, runKey, "SaveHarbor", 0))
	if exe == "" || !update.InArchiveTemp(filepath.Dir(exe), os.TempDir()) {
		return
	}
	if _, err := os.Stat(exe); err != nil {
		_ = winx.SetAutostart("SaveHarbor", "", false)
	}
}

// setupURL hep son kurulum sihirbazını indiren GitHub bağlantısı.
func setupURL() string { return update.InstallerURL(updateRepo) }
