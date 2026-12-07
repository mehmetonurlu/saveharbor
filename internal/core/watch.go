// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package core

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// WatchTarget oyun açıkken izlenecek bir klasör. Klasörün kendisi izlenir; olayların save ile
// ilgili olup olmadığı Match/Prefix ile süzülür (oyunun log ya da önbellek yazması yedek tetiklemesin).
type WatchTarget struct {
	Dir     string   // izlenen klasör
	Subtree bool     // alt klasörler de izlensin mi
	Match   []string // boş değilse: sadece bu adlara (küçük harf glob) uyan dosyalar sayılır
	Prefix  string   // boş değilse: sadece bu yolun altındaki (küçük harf) değişiklikler sayılır
}

// Relevant klasöre göre göreli yolu verilen değişiklik save ile ilgili mi? rel boşsa (bildirim
// tamponu taştıysa) ne değiştiği bilinmediği için ilgili sayılır.
func (t WatchTarget) Relevant(rel string) bool {
	if rel == "" {
		return true
	}
	if len(t.Match) > 0 {
		base := strings.ToLower(filepath.Base(rel))
		for _, m := range t.Match {
			if ok, _ := filepath.Match(m, base); ok {
				return true
			}
		}
		return false
	}
	if t.Prefix != "" {
		full := strings.ToLower(filepath.Join(t.Dir, rel))
		p := t.Prefix
		// save klasörünün içinde bir değişiklik ya da save klasörüne giden yolun oluşturulması
		return full == p || strings.HasPrefix(full, p+string(filepath.Separator)) || strings.HasPrefix(p, full+string(filepath.Separator))
	}
	return true
}

// broadRoots asla bütünüyle izlenmeyecek geniş klasörler (Belgeler, AppData, kullanıcı klasörü…).
func broadRoots(v Vars) []string {
	var out []string
	for _, k := range []string{"home", "winAppData", "winLocalAppData", "winLocalAppDataLow", "winDocuments", "winPublic", "winProgramData", "winDir", "root"} {
		if p := v[k]; p != "" {
			out = append(out, strings.ToLower(filepath.Clean(p)))
		}
	}
	return out
}

func isBroad(dir string, roots []string) bool {
	d := strings.ToLower(filepath.Clean(dir))
	if filepath.Dir(d) == d { // sürücü kökü
		return true
	}
	for _, r := range roots {
		if d == r || strings.HasPrefix(r, d+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// WatchTargets save kurallarından izlenecek klasörleri çıkarır. Kayıt defteri kuralları
// izlenmez (onlar oyun kapanınca yedeklenir).
func WatchTargets(rules []string, v Vars, limit int) []WatchTarget {
	roots := broadRoots(v)
	byDir := map[string]*WatchTarget{}
	var order []string
	add := func(t WatchTarget) {
		k := strings.ToLower(filepath.Clean(t.Dir))
		cur, ok := byDir[k]
		if !ok {
			if limit > 0 && len(order) >= limit {
				return
			}
			tt := t
			byDir[k] = &tt
			order = append(order, k)
			return
		}
		// Aynı klasör için en geniş izlemeyi tut.
		switch {
		case cur.Subtree && cur.Match == nil && cur.Prefix == "":
		case t.Subtree && t.Match == nil && t.Prefix == "":
			*cur = t
		case len(cur.Match) > 0 && len(t.Match) > 0:
			cur.Match = append(cur.Match, t.Match...)
		default:
			cur.Subtree, cur.Match, cur.Prefix = true, nil, ""
		}
	}
	for _, rule := range rules {
		if strings.HasPrefix(rule, RegPrefix) {
			continue
		}
		pat, ok := Expand(rule, v)
		if !ok {
			continue
		}
		matches := Glob(pat)
		segs := strings.Split(filepath.ToSlash(pat), "/")
		last := strings.ToLower(segs[len(segs)-1])
		if last == "**" || last == "" {
			last = "*"
		}
		for _, m := range matches {
			st, err := os.Stat(m)
			if err != nil {
				continue
			}
			if st.IsDir() {
				if !isBroad(m, roots) {
					add(WatchTarget{Dir: m, Subtree: true})
				}
				continue
			}
			add(WatchTarget{Dir: filepath.Dir(m), Match: []string{last}})
		}
		if len(matches) > 0 {
			continue
		}
		// Henüz save yok (oyun hiç kayıt almamış): kalıbın sabit kısmının var olan en derin
		// klasörünü izle, sadece save yolunun altındaki olayları say.
		var static []string
		for _, s := range segs {
			if hasMeta(s) {
				break
			}
			static = append(static, s)
		}
		staticPath := filepath.Clean(filepath.FromSlash(GlobUnescape(strings.Join(static, "/"))))
		anc := staticPath
		for {
			if st, err := os.Stat(anc); err == nil && st.IsDir() {
				break
			}
			parent := filepath.Dir(anc)
			if parent == anc {
				anc = ""
				break
			}
			anc = parent
		}
		if anc == "" || isBroad(anc, roots) {
			continue
		}
		add(WatchTarget{Dir: anc, Subtree: true, Prefix: strings.ToLower(staticPath)})
	}
	out := make([]WatchTarget, 0, len(order))
	for _, k := range order {
		out = append(out, *byDir[k])
	}
	return out
}

// QuickPrint save dosyalarının içeriğini okumadan (ad + boyut + değişiklik zamanı) parmak izi.
// Gerçekten bir şey değişti mi diye ucuzca bakmak için; asıl karşılaştırma Hash ile yapılır.
func QuickPrint(items []FileItem) string {
	h := sha256.New()
	for _, it := range items {
		fmt.Fprintf(h, "%s|%d|%d\n", strings.ToLower(it.Portable), it.Size, it.Mod.UnixNano())
	}
	return hex.EncodeToString(h.Sum(nil))
}
