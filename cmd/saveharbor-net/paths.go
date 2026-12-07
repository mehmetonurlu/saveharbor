// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package main

// Saf yardımcılar (her platformda derlenir, Linux'ta test edilir).

import (
	"os"
	"path/filepath"
	"strings"

	"saveharbor/internal/i18n"
)

// checkLocalFile yolun yerel diskte (sürücü harfli), en fazla max baytlık normal bir dosya olduğunu denetler.
func checkLocalFile(p string, max int64) error {
	bad := i18n.E("invalid update file path")
	if !localPath(p) {
		return bad
	}
	st, err := os.Stat(p)
	if err != nil || !st.Mode().IsRegular() || st.Size() > max {
		return bad
	}
	return nil
}

// localPath "C:\..." biçiminde mutlak yerel yol mu (UNC, \\?\, \\.\ ve göreli yollar değil).
func localPath(p string) bool {
	if len(p) < 4 || strings.ContainsRune(p, 0) {
		return false
	}
	c := p[0] | 0x20
	if c < 'a' || c > 'z' || p[1] != ':' || (p[2] != '\\' && p[2] != '/') {
		return false
	}
	return filepath.IsAbs(p) && filepath.VolumeName(p) == p[:2]
}
