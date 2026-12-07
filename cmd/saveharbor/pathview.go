// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package main

import (
	"path/filepath"
	"strings"

	"saveharbor/internal/core"
)

// contractRule kullanıcının seçtiği klasörü taşınabilir kurala çevirir.
func contractRule(p string, v core.Vars) string {
	c := core.Contract(p, v)
	if strings.HasPrefix(c, "<") {
		if i := strings.Index(c, ">"); i > 0 {
			return c[:i+1] + core.GlobEscape(c[i+1:])
		}
	}
	return core.GlobEscape(c)
}

// expandForView kuralı ekranda gösterilecek Windows yoluna çevirir.
func expandForView(rule string, v core.Vars) (string, bool) {
	pat, ok := core.Expand(rule, v)
	if !ok {
		return "", false
	}
	return filepath.FromSlash(core.GlobUnescape(pat)), true
}

func globView(rule string, v core.Vars) []string {
	pat, ok := core.Expand(rule, v)
	if !ok {
		return nil
	}
	return core.Glob(pat)
}
