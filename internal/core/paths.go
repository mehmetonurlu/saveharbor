// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package core

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var placeholderRe = regexp.MustCompile(`<[A-Za-z]+>`)

// Vars placeholder adı (köşeli parantezsiz, ör. "winDocuments") -> gerçek yol.
type Vars map[string]string

// contractOrder: taşınabilir yol üretirken kullanılacak değişkenler.
var contractOrder = []string{
	"base", "root", "winLocalAppDataLow", "winLocalAppData", "winAppData", "winDocuments",
	"winPublic", "winProgramData", "home",
}

// GlobEscape metindeki glob karakterlerini kaçışlar.
func GlobEscape(s string) string { return globEscape(s) }

// GlobUnescape GlobEscape'in tersini yapar (ekranda göstermek için).
func GlobUnescape(s string) string {
	return strings.NewReplacer("[[]", "[", "[*]", "*", "[?]", "?").Replace(s)
}

// globEscape bir değişken değerindeki glob karakterlerini kaçışlar.
func globEscape(s string) string {
	r := strings.NewReplacer("[", "[[]", "*", "[*]", "?", "[?]")
	return r.Replace(s)
}

// Expand placeholder'lı kuralı glob kalıbına çevirir. Bilinmeyen placeholder varsa ok=false.
func Expand(rule string, v Vars) (string, bool) {
	ok := true
	out := placeholderRe.ReplaceAllStringFunc(rule, func(m string) string {
		name := m[1 : len(m)-1]
		val, has := v[name]
		if (name == "storeUserId" || name == "storeGameId") && (!has || val == "") {
			return "*"
		}
		if !has || val == "" {
			ok = false
			return ""
		}
		return globEscape(filepath.ToSlash(val))
	})
	if !ok {
		return "", false
	}
	return out, true
}

func hasMeta(s string) bool { return strings.ContainsAny(s, "*?[") }

// Glob kalıba uyan mevcut dosya/klasörleri döndürür. "**" ve büyük/küçük harf duyarsız eşleşme destekler.
func Glob(pattern string) []string {
	pattern = filepath.ToSlash(pattern)
	segs := strings.Split(pattern, "/")
	var cur []string
	start := 0
	switch {
	case strings.HasPrefix(pattern, "/"):
		cur = []string{"/"}
		start = 1
	case len(segs[0]) == 2 && segs[0][1] == ':':
		cur = []string{segs[0] + string(filepath.Separator)}
		start = 1
	default:
		return nil
	}
	for _, s := range segs[start:] {
		if s == "" || s == "." {
			continue
		}
		if len(cur) == 0 {
			return nil
		}
		var next []string
		switch {
		case s == "**":
			for _, c := range cur {
				next = append(next, c)
				count := 0
				_ = filepath.WalkDir(c, func(p string, d fs.DirEntry, err error) error {
					if err != nil {
						return nil
					}
					if d.IsDir() && p != c {
						next = append(next, p)
						count++
						if count > 5000 {
							return filepath.SkipAll
						}
					}
					return nil
				})
			}
		case hasMeta(s):
			ls := strings.ToLower(s)
			for _, c := range cur {
				entries, err := os.ReadDir(c)
				if err != nil {
					continue
				}
				for _, e := range entries {
					if ok, _ := filepath.Match(ls, strings.ToLower(e.Name())); ok {
						next = append(next, filepath.Join(c, e.Name()))
					}
				}
			}
		default:
			for _, c := range cur {
				next = append(next, filepath.Join(c, s))
			}
		}
		if len(next) > 20000 {
			next = next[:20000]
		}
		cur = next
	}
	seen := map[string]bool{}
	var out []string
	for _, c := range cur {
		k := strings.ToLower(c)
		if seen[k] {
			continue
		}
		if _, err := os.Stat(c); err == nil {
			seen[k] = true
			out = append(out, c)
		}
	}
	sort.Strings(out)
	return out
}

// Contract gerçek yolu taşınabilir placeholder'lı yola çevirir ("<winDocuments>/My Games/X").
func Contract(path string, v Vars) string {
	p := filepath.ToSlash(filepath.Clean(path))
	lp := strings.ToLower(p)
	best, bestLen := "", 0
	for _, name := range contractOrder {
		val := v[name]
		if val == "" {
			continue
		}
		vv := strings.TrimRight(filepath.ToSlash(filepath.Clean(val)), "/")
		lv := strings.ToLower(vv)
		if lp == lv || strings.HasPrefix(lp, lv+"/") {
			if len(vv) > bestLen {
				best, bestLen = name, len(vv)
			}
		}
	}
	if best == "" {
		return p
	}
	return "<" + best + ">" + p[bestLen:]
}

// PortableToZip "<winDocuments>/a/b" -> "[winDocuments]/a/b", "D:/x/y" -> "[drive]/D/x/y".
func PortableToZip(portable string) string {
	if strings.HasPrefix(portable, "<") {
		if i := strings.Index(portable, ">"); i > 0 {
			return "[" + portable[1:i] + "]" + portable[i+1:]
		}
	}
	p := portable
	if len(p) >= 2 && p[1] == ':' {
		return "[drive]/" + p[:1] + p[2:]
	}
	return "[abs]" + p
}

// ZipToPath zip girdisini bu bilgisayardaki gerçek yola çevirir.
func ZipToPath(name string, v Vars) (string, bool) {
	if !strings.HasPrefix(name, "[") {
		return "", false
	}
	i := strings.Index(name, "]")
	if i < 0 {
		return "", false
	}
	key, rest := name[1:i], name[i+1:]
	// Windows'ta "\" de ayırıcıdır: "..\..\" ile hedef klasörün dışına yazılamasın.
	for _, part := range strings.FieldsFunc(rest, func(r rune) bool { return r == '/' || r == '\\' }) {
		if strings.TrimRight(part, ". ") == "" && strings.Contains(part, "..") {
			return "", false
		}
	}
	rest = strings.ReplaceAll(rest, "\\", "/")
	switch key {
	case "drive":
		rest = strings.TrimPrefix(rest, "/")
		if len(rest) < 1 {
			return "", false
		}
		return filepath.FromSlash(rest[:1] + ":" + rest[1:]), true
	case "abs":
		return filepath.FromSlash(rest), true
	}
	base := v[key]
	if base == "" {
		return "", false
	}
	return filepath.Join(base, filepath.FromSlash(rest)), true
}

// RulesFromEntry manifest kurallarının yol listesini döndürür.
func RulesFromEntry(e *Entry) []string {
	var out []string
	for _, r := range e.Files {
		out = append(out, r.Path)
	}
	return out
}
