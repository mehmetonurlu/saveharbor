// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package main

import "testing"

// 0.8.1: servis (SYSTEM) sadece yerel diskteki dosyayı okur; ağ/aygıt/göreli yollar reddedilir.
func TestLocalPath(t *testing.T) {
	ok := []string{`C:\Users\a\AppData\Roaming\SaveHarbor\net-update\0.8.1\paket.zip`, `d:/oyun/paket.zip`}
	bad := []string{`\\sunucu\pay\paket.zip`, `\\?\C:\x\paket.zip`, `\\.\pipe\x`, `paket.zip`, `C:paket.zip`, `1:\x\y`, "C:\\a\x00b", ``}
	for _, p := range ok {
		if !localPath(p) && isWindowsLike() {
			t.Errorf("reddedildi: %q", p)
		}
	}
	for _, p := range bad {
		if localPath(p) {
			t.Errorf("kabul edildi: %q", p)
		}
	}
}
