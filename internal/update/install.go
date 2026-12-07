// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package update

import "strings"

// Kurulumla ilgili saf kararlar (0.8.2). Windows'a özgü kısımlar cmd/setup ve cmd/saveharbor'da;
// buradakiler Linux'ta test edilir.

// InstallerAsset GitHub sürümüne eklenen kurulum sihirbazının adı. Sürüm numarası adda YOK:
// böylece releases/latest/download/SaveHarbor-Setup.exe bağlantısı her zaman son sürümü indirir.
const InstallerAsset = "SaveHarbor-Setup.exe"

// InstallerURL repo ("kullanıcı/depo") için hep son kurulumu indiren bağlantı (arkadaşa verilecek olan).
func InstallerURL(repo string) string {
	return "https://github.com/" + repo + "/releases/latest/download/" + InstallerAsset
}

// Birlikte Oyna bileşeni için kurulumun yapacağı iş.
const (
	NetInstall = "install" // servis yok: kur
	NetUpdate  = "update"  // servis var ama bu kurulumdan eski: güncelle
	NetCurrent = "current" // servis zaten bu sürüm ya da daha yeni: dokunma (UAC sorma)
)

// NetSetupAction kurulu servis sürümüne (kurulu değilse "") göre ne yapılacağını söyler.
func NetSetupAction(installed, setup string) string {
	installed = strings.TrimSpace(installed)
	if installed == "" {
		return NetInstall
	}
	if Compare(installed, setup) < 0 {
		return NetUpdate
	}
	return NetCurrent
}

// winPath Windows yolunu karşılaştırma için sadeleştirir: / → \, sondaki \ atılır, küçük harf.
func winPath(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), "/", `\`)
	for strings.HasSuffix(p, `\`) && len(p) > 3 { // "C:\" kök olarak kalsın
		p = strings.TrimSuffix(p, `\`)
	}
	return strings.ToLower(p)
}

// IsPortable program kurulum klasörü dışında çalışıyorsa true (ör. GitHub'dan inen zip'ten açılmış).
// installLoc kayıt defterindeki InstallLocation; boşsa SaveHarbor hiç kurulmamış demektir.
func IsPortable(exeDir, installLoc string) bool {
	if strings.TrimSpace(installLoc) == "" {
		return true
	}
	return winPath(exeDir) != winPath(installLoc)
}

// Programın nereden açıldığı (0.8.2).
const (
	LaunchInstalled = "installed" // kurulum sihirbazının klasörü
	LaunchPortable  = "portable"  // zip bir klasöre çıkarılıp açılmış: çalışır, ama kurulum önerilir
	LaunchArchive   = "archive"   // WinRAR/7-Zip/Gezgin arşivin İÇİNDEN açmış: exe tek başına geçici klasörde,
	// yanında saveharbor-net.exe yok, arşiv kapanınca silinir. Güncelleme ve otomatik başlatma burada yapılmamalı.
)

// archiveMarkers arşiv programlarının "içinden aç" için kullandığı geçici klasör adlarının başı (küçük harf).
var archiveMarkers = []string{`rar$ex`, `rar$di`, `7zo`, `temp1_`, `temp2_`, `temp3_`, `.bdz`, `_ar_tmp`}

// InArchiveTemp exeDir bir arşivin içinden açılmış programın geçici klasörü mü?
// tempDir %TEMP% (boş olabilir): altındaki her şey geçici sayılır.
func InArchiveTemp(exeDir, tempDir string) bool {
	d := winPath(exeDir)
	if t := winPath(tempDir); t != "" && strings.HasPrefix(d, t+`\`) {
		return true
	}
	for _, seg := range strings.Split(d, `\`) {
		for _, m := range archiveMarkers {
			if strings.HasPrefix(seg, m) || (strings.HasPrefix(m, ".") && strings.Contains(seg, m)) {
				return true
			}
		}
	}
	return false
}

// LaunchKind exe klasörü, kayıt defterindeki InstallLocation ve %TEMP%'e göre açılış türünü verir.
func LaunchKind(exeDir, installLoc, tempDir string) string {
	if strings.TrimSpace(installLoc) != "" && winPath(exeDir) == winPath(installLoc) {
		return LaunchInstalled
	}
	if InArchiveTemp(exeDir, tempDir) {
		return LaunchArchive
	}
	return LaunchPortable
}

// ExeFromCommand Run kaydındaki komuttan exe yolunu çıkarır: `"C:\a b\x.exe" --tray` → `C:\a b\x.exe`.
func ExeFromCommand(cmd string) string {
	cmd = strings.TrimSpace(cmd)
	if strings.HasPrefix(cmd, `"`) {
		if i := strings.Index(cmd[1:], `"`); i >= 0 {
			return cmd[1 : 1+i]
		}
		return strings.Trim(cmd, `"`)
	}
	if i := strings.Index(strings.ToLower(cmd), ".exe"); i >= 0 {
		return cmd[:i+4]
	}
	return cmd
}
