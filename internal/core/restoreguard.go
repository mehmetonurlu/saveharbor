// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package core

import (
	"bytes"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

// Geri yükleme koruması (0.9.3): bir yedek zip'i (ör. Drive'dan inen ya da başkasının verdiği) bu
// bilgisayarda ancak oyunun save kurallarının kapsadığı yerlere yazabilir. Önceden "[abs]" ve "[drive]"
// girdileri diskte herhangi bir yere (ör. Başlangıç klasörü), "[registry]" girdileri de kayıt defterinin
// herhangi bir yerine (ör. HKCU\…\Run) yazılabiliyordu.

// splitLower yolu küçük harfli parçalarına ayırır ("C:\A\b" -> ["c:", "a", "b"]).
func splitLower(p string) []string {
	var out []string
	for _, s := range strings.Split(strings.ToLower(strings.ReplaceAll(p, `\`, "/")), "/") {
		if s != "" && s != "." {
			out = append(out, s)
		}
	}
	return out
}

// matchPrefix kalıp parçaları hedefin baştaki parçalarıyla eşleşiyor mu? Kalıp bittiğinde hedefin
// geri kalanı eşleşen klasörün içindedir (Collect de eşleşen klasörleri bütünüyle yedekler).
func matchPrefix(pat, t []string) bool {
	if len(pat) == 0 {
		return true
	}
	if pat[0] == "**" {
		for i := 0; i <= len(t); i++ {
			if matchPrefix(pat[1:], t[i:]) {
				return true
			}
		}
		return false
	}
	if len(t) == 0 {
		return false
	}
	if ok, _ := filepath.Match(pat[0], t[0]); !ok {
		return false
	}
	return matchPrefix(pat[1:], t[1:])
}

// PathAllowed gerçek yol, kurallardan birinin bu bilgisayarda kapsadığı yerde mi?
func PathAllowed(target string, rules []string, v Vars) bool {
	ts := splitLower(filepath.Clean(target))
	if len(ts) == 0 {
		return false
	}
	for _, r := range rules {
		if strings.HasPrefix(r, RegPrefix) {
			continue
		}
		pat, ok := Expand(r, v)
		if !ok {
			continue
		}
		ps := splitLower(pat)
		if len(ps) < 2 { // kök klasörün ya da sürücünün tamamını kapsayan kural güvenilmez
			continue
		}
		if matchPrefix(ps, ts) {
			return true
		}
	}
	return false
}

// regKeyOf "reg:HKEY_CURRENT_USER/Software/X" kuralını "hkey_current_user\software\x" biçimine getirir.
func regKeyOf(rule string) string {
	k := strings.TrimPrefix(rule, RegPrefix)
	return strings.ToLower(strings.Trim(strings.ReplaceAll(k, "/", `\`), `\ `))
}

// regAllowedKey zip'teki "[registry]/<ad>.reg" girdisinin hangi kurala ait olduğunu bulur ("" = hiçbiri).
func regAllowedKey(name string, rules []string) string {
	file := strings.TrimPrefix(name, "[registry]/")
	for _, r := range rules {
		if !strings.HasPrefix(r, RegPrefix) {
			continue
		}
		key := strings.TrimPrefix(r, RegPrefix)
		if strings.EqualFold(regFileName(key), file) {
			return regKeyOf(r)
		}
	}
	return ""
}

// decodeReg .reg dosyasının metnini çözer (reg.exe export UTF-16LE + BOM yazar; REGEDIT4 ANSI'dir).
func decodeReg(b []byte) string {
	if len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE {
		b = b[2:]
		u := make([]uint16, len(b)/2)
		for i := range u {
			u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
		}
		return string(utf16.Decode(u))
	}
	return string(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}))
}

// RegFileAllowed .reg içeriğindeki her anahtar izin verilen anahtarın kendisi ya da altında mı?
// Başlığı tanınmayan ya da tek bir yabancı anahtar içeren dosya içe aktarılmaz.
func RegFileAllowed(content []byte, allowedKey string) bool {
	if allowedKey == "" || !strings.HasPrefix(allowedKey, `hkey_current_user\`) {
		return false
	}
	lines := strings.Split(strings.ReplaceAll(decodeReg(content), "\r", ""), "\n")
	header := false
	keys := 0
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		if !header {
			if ln != "Windows Registry Editor Version 5.00" && ln != "REGEDIT4" {
				return false
			}
			header = true
			continue
		}
		if !strings.HasPrefix(ln, "[") {
			continue // değer satırı ya da çok satırlı hex değerin devamı
		}
		if !strings.HasSuffix(ln, "]") {
			return false
		}
		k := strings.ToLower(strings.TrimPrefix(ln[1:len(ln)-1], "-"))
		k = strings.TrimRight(k, `\ `)
		if k != allowedKey && !strings.HasPrefix(k, allowedKey+`\`) {
			return false
		}
		keys++
	}
	return header && keys > 0
}
