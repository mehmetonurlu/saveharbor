// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

// Package core: SaveHarbor'un platformdan bağımsız çekirdeği.
//
// manifest.go: Ludusavi topluluk save veritabanını (manifest.yaml) okur ve
// sadece Windows save kurallarını içeren küçük bir indekse çevirir.
// Kaynak: https://github.com/mtkennerly/ludusavi-manifest (PCGamingWiki verisi)
package core

import (
	"encoding/json"

	"os"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"saveharbor/internal/i18n"
)

const ManifestURL = "https://raw.githubusercontent.com/mtkennerly/ludusavi-manifest/master/data/manifest.yaml"

// Rule bir save kuralı: placeholder'lı yol kalıbı (ör. "<winDocuments>/My Games/X/*.sav").
type Rule struct {
	Path   string   `json:"p"`
	Tags   []string `json:"t,omitempty"`
	Stores []string `json:"st,omitempty"` // boş: her servis için geçerli
}

// Entry veritabanındaki bir oyun.
type Entry struct {
	Name  string   `json:"n"`
	Files []Rule   `json:"f,omitempty"`
	Dirs  []string `json:"d,omitempty"`
	Steam int      `json:"s,omitempty"`
	Gog   int64    `json:"g,omitempty"`
}

// Index arama tabloları ile birlikte manifest.
type Index struct {
	Format  int     `json:"format"`
	Games   []Entry `json:"games"`
	bySteam map[int]int
	byGog   map[int64]int
	byDir   map[string]int
	byName  map[string]int
}

// ---------------------------------------------------------------- mini YAML

type yline struct {
	indent int
	text   string
}

type yparser struct {
	lines []yline
	i     int
}

func splitYAMLLines(src string) []yline {
	out := make([]yline, 0, strings.Count(src, "\n")+1)
	for len(src) > 0 {
		var raw string
		if j := strings.IndexByte(src, '\n'); j >= 0 {
			raw, src = src[:j], src[j+1:]
		} else {
			raw, src = src, ""
		}
		raw = strings.TrimRight(raw, "\r \t")
		if raw == "" {
			continue
		}
		t := strings.TrimLeft(raw, " ")
		if strings.HasPrefix(t, "#") || t == "---" {
			continue
		}
		out = append(out, yline{len(raw) - len(t), t})
	}
	return out
}

func isSeqItem(t string) bool { return t == "-" || strings.HasPrefix(t, "- ") }

func (p *yparser) block() any {
	if p.i >= len(p.lines) {
		return nil
	}
	l := p.lines[p.i]
	if isSeqItem(l.text) {
		return p.seq(l.indent)
	}
	return p.mapping(l.indent)
}

func (p *yparser) mapping(ind int) map[string]any {
	m := map[string]any{}
	for p.i < len(p.lines) {
		l := p.lines[p.i]
		if l.indent < ind {
			break
		}
		if l.indent > ind { // beklenmeyen girinti: atla
			p.i++
			continue
		}
		if isSeqItem(l.text) {
			break
		}
		key, rest, ok := splitKey(l.text)
		p.i++
		if !ok {
			continue
		}
		switch rest {
		case "":
			var v any
			if p.i < len(p.lines) {
				nx := p.lines[p.i]
				if nx.indent > ind {
					v = p.block()
				} else if nx.indent == ind && isSeqItem(nx.text) {
					v = p.seq(ind)
				}
			}
			m[key] = v
		case "{}":
			m[key] = map[string]any{}
		case "[]":
			m[key] = []any{}
		default:
			m[key] = unquoteYAML(rest)
		}
	}
	return m
}

func (p *yparser) seq(ind int) []any {
	var out []any
	for p.i < len(p.lines) {
		l := p.lines[p.i]
		if l.indent < ind {
			break
		}
		if l.indent > ind {
			p.i++
			continue
		}
		if !isSeqItem(l.text) {
			break
		}
		after := strings.TrimPrefix(l.text, "-")
		rest := strings.TrimLeft(after, " ")
		if rest == "" {
			p.i++
			if p.i < len(p.lines) && p.lines[p.i].indent > ind {
				out = append(out, p.block())
			} else {
				out = append(out, nil)
			}
			continue
		}
		if _, _, ok := splitKey(rest); ok {
			col := ind + 1 + (len(after) - len(rest))
			p.lines[p.i] = yline{col, rest}
			out = append(out, p.mapping(col))
			continue
		}
		p.i++
		switch rest {
		case "{}":
			out = append(out, map[string]any{})
		case "[]":
			out = append(out, []any{})
		default:
			out = append(out, unquoteYAML(rest))
		}
	}
	return out
}

func splitKey(t string) (key, rest string, ok bool) {
	if t == "" {
		return
	}
	if t[0] == '"' || t[0] == '\'' {
		q := t[0]
		j := 1
		for j < len(t) {
			if q == '"' && t[j] == '\\' {
				j += 2
				continue
			}
			if t[j] == q {
				if q == '\'' && j+1 < len(t) && t[j+1] == '\'' {
					j += 2
					continue
				}
				break
			}
			j++
		}
		if j >= len(t) {
			return
		}
		after := t[j+1:]
		if after == ":" {
			return unquoteYAML(t[:j+1]), "", true
		}
		if strings.HasPrefix(after, ": ") {
			return unquoteYAML(t[:j+1]), strings.TrimSpace(after[2:]), true
		}
		return "", "", false
	}
	if idx := strings.Index(t, ": "); idx >= 0 {
		return t[:idx], strings.TrimSpace(t[idx+2:]), true
	}
	if strings.HasSuffix(t, ":") {
		return t[:len(t)-1], "", true
	}
	return
}

func unquoteYAML(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		if u, err := strconv.Unquote(s); err == nil {
			return u
		}
		return s[1 : len(s)-1]
	}
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'")
	}
	if i := strings.Index(s, " #"); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	return s
}

// ParseYAML küçük YAML parçalarını genel yapıya çevirir (test ve hata ayıklama için).
func ParseYAML(src string) any {
	p := &yparser{lines: splitYAMLLines(src)}
	return p.block()
}

// ---------------------------------------------------------------- manifest

var winPlaceholders = map[string]bool{
	"<root>": true, "<game>": true, "<base>": true, "<home>": true, "<storeUserId>": true,
	"<storeGameId>": true, "<osUserName>": true, "<winAppData>": true, "<winLocalAppData>": true,
	"<winLocalAppDataLow>": true, "<winDocuments>": true, "<winPublic>": true,
	"<winProgramData>": true, "<winDir>": true,
}

// ParseManifest ham manifest.yaml'ı Windows save kuralları olan oyunlara indirger.
func ParseManifest(src string) *Index {
	p := &yparser{lines: splitYAMLLines(src)}
	ix := &Index{}
	for p.i < len(p.lines) {
		l := p.lines[p.i]
		if l.indent != 0 {
			p.i++
			continue
		}
		name, rest, ok := splitKey(l.text)
		p.i++
		if !ok || rest != "" {
			continue
		}
		if p.i >= len(p.lines) || p.lines[p.i].indent == 0 {
			continue
		}
		v, _ := p.block().(map[string]any)
		if e := extractEntry(name, v); e != nil {
			ix.Games = append(ix.Games, *e)
		}
	}
	ix.build()
	return ix
}

func extractEntry(name string, v map[string]any) *Entry {
	if v == nil {
		return nil
	}
	e := &Entry{Name: name}
	if files, ok := v["files"].(map[string]any); ok {
		for path, rv := range files {
			rm, _ := rv.(map[string]any)
			tags := strList(rm["tags"])
			if len(tags) > 0 && !contains(tags, "save") {
				continue
			}
			ok, stores := windowsStores(rm["when"])
			if !ok || !pathPlaceholdersOK(path) {
				continue
			}
			e.Files = append(e.Files, Rule{Path: path, Tags: tags, Stores: stores})
		}
	}
	if regs, ok := v["registry"].(map[string]any); ok {
		for key, rv := range regs {
			rm, _ := rv.(map[string]any)
			tags := strList(rm["tags"])
			if len(tags) > 0 && !contains(tags, "save") {
				continue
			}
			ok, stores := windowsStores(rm["when"])
			if !ok || !strings.HasPrefix(strings.ToUpper(key), "HKEY_CURRENT_USER/") {
				continue
			}
			e.Files = append(e.Files, Rule{Path: RegPrefix + key, Tags: tags, Stores: stores})
		}
	}
	sort.Slice(e.Files, func(i, j int) bool { return e.Files[i].Path < e.Files[j].Path })
	if len(e.Files) == 0 {
		return nil
	}
	if dirs, ok := v["installDir"].(map[string]any); ok {
		for k := range dirs {
			e.Dirs = append(e.Dirs, k)
		}
		sort.Strings(e.Dirs)
	}
	if s, ok := v["steam"].(map[string]any); ok {
		e.Steam, _ = strconv.Atoi(str(s["id"]))
	}
	if g, ok := v["gog"].(map[string]any); ok {
		e.Gog, _ = strconv.ParseInt(str(g["id"]), 10, 64)
	}
	return e
}

// windowsStores kuralın Windows'ta geçerli olup olmadığını ve hangi servislere özel olduğunu döndürür.
// stores boşsa kural her servis için geçerlidir.
func windowsStores(w any) (ok bool, stores []string) {
	list, isList := w.([]any)
	if !isList || len(list) == 0 {
		return true, nil
	}
	anyStore := false
	for _, c := range list {
		cm, _ := c.(map[string]any)
		osName := str(cm["os"])
		if osName != "" && osName != "windows" {
			continue
		}
		ok = true
		if st := str(cm["store"]); st == "" {
			anyStore = true
		} else if !contains(stores, st) {
			stores = append(stores, st)
		}
	}
	if anyStore {
		stores = nil
	}
	return ok, stores
}

// StoreAliases SaveHarbor servis adlarının veritabanındaki karşılıkları.
var StoreAliases = map[string][]string{
	"steam":     {"steam"},
	"epic":      {"epic", "heroic", "legendary"},
	"gog":       {"gog", "gogGalaxy", "other", "otherWindows", "otherHome"},
	"ea":        {"origin", "ea"},
	"ubisoft":   {"uplay", "ubisoft"},
	"xbox":      {"microsoft"},
	"battlenet": {"other", "otherWindows", "otherHome"},
	"":          {"gog", "gogGalaxy", "other", "otherWindows", "otherHome"},
}

// RulesForStore oyunun servisine uyan save kurallarını döndürür.
func RulesForStore(e *Entry, store string) []string {
	aliases, ok := StoreAliases[store]
	if !ok {
		aliases = StoreAliases[""]
	}
	var out []string
	for _, r := range e.Files {
		if len(r.Stores) == 0 {
			out = append(out, r.Path)
			continue
		}
		for _, st := range r.Stores {
			if contains(aliases, st) {
				out = append(out, r.Path)
				break
			}
		}
	}
	return out
}

func pathPlaceholdersOK(path string) bool {
	if !strings.HasPrefix(path, "<") {
		// Mutlak Windows yolu ise kabul et (ör. C:/...)
		return len(path) > 2 && path[1] == ':'
	}
	for _, m := range placeholderRe.FindAllString(path, -1) {
		if !winPlaceholders[m] {
			return false
		}
	}
	return true
}

func str(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case nil:
		return ""
	default:
		b, _ := json.Marshal(t)
		return string(b)
	}
}

func strList(v any) []string {
	l, _ := v.([]any)
	var out []string
	for _, x := range l {
		if s := str(x); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// Norm isimleri karşılaştırma için sadeleştirir: küçük harf, sadece harf/rakam.
func Norm(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (ix *Index) build() {
	ix.bySteam = map[int]int{}
	ix.byGog = map[int64]int{}
	ix.byDir = map[string]int{}
	ix.byName = map[string]int{}
	for i, g := range ix.Games {
		if g.Steam != 0 {
			ix.bySteam[g.Steam] = i
		}
		if g.Gog != 0 {
			ix.byGog[g.Gog] = i
		}
		for _, d := range g.Dirs {
			k := strings.ToLower(d)
			if _, dup := ix.byDir[k]; !dup {
				ix.byDir[k] = i
			}
		}
		if n := Norm(g.Name); n != "" {
			if _, dup := ix.byName[n]; !dup {
				ix.byName[n] = i
			}
		}
	}
}

// Count veritabanındaki oyun sayısı.
func (ix *Index) Count() int {
	if ix == nil {
		return 0
	}
	return len(ix.Games)
}

// Find en güvenilirden başlayarak eşleşme arar: GOG id, Steam id, kurulum klasörü, isim.
func (ix *Index) Find(gog int64, steam int, dirName string, names ...string) (*Entry, string) {
	if ix == nil {
		return nil, ""
	}
	if gog != 0 {
		if i, ok := ix.byGog[gog]; ok {
			return &ix.Games[i], "gog"
		}
	}
	if steam != 0 {
		if i, ok := ix.bySteam[steam]; ok {
			return &ix.Games[i], "steam"
		}
	}
	for _, n := range names {
		if i, ok := ix.byName[Norm(n)]; ok && Norm(n) != "" {
			return &ix.Games[i], "name"
		}
	}
	if dirName != "" {
		if i, ok := ix.byDir[strings.ToLower(dirName)]; ok {
			return &ix.Games[i], "dir"
		}
	}
	return nil, ""
}

// SaveIndex / LoadIndex: indeksi küçük bir JSON olarak saklar (hızlı açılış için).
// IndexFormat indeks biçimi değişince eski önbellek yeniden indirilir.
const IndexFormat = 2

func (ix *Index) SaveIndex(path string) error {
	ix.Format = IndexFormat
	b, err := json.Marshal(ix)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func LoadIndex(path string) (*Index, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	ix := &Index{}
	if err := json.Unmarshal(b, ix); err != nil {
		return nil, err
	}
	if ix.Format != IndexFormat {
		return nil, i18n.E("old index format")
	}
	ix.build()
	return ix, nil
}
