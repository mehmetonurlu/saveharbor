// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package core

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf16"
)

// emulators.go (1.3): emülatörlerin içindeki oyunlar. Her emülatörün kayıt klasörü okunur, kaydı olan her oyun
// ayrı bir kütüphane kartı olur (EmuGame). Kayıtların tutuluş biçimine göre üç grup var:
//   A) her oyunun kendi kayıt klasörü (Switch ailesi, Ryujinx, RPCS3, PPSSPP, Vita3K, shadPS4, Cemu, 3DS, Xenia, Wii)
//   B) her oyunun kendi kayıt dosyası, adı ROM'dan (RetroArch, mGBA, melonDS, DuckStation, Project64, GameCube GCI)
//   C) bütün oyunlar tek dosyada (PCSX2 hafıza kartları, xemu sabit diski, Dolphin .raw kart): tek kart.
// Kurallar <base> (kartın klasörü) ve <root> (kartın kök klasörü, Game.StoreRoot) ile yazılır; böylece başka
// bilgisayarda geri yüklenirken o bilgisayardaki kendi klasörüne açılır.

// Emulator desteklenen bir emülatör.
type Emulator struct {
	ID      string   // "eden", "rpcs3"… (Drive anahtarında kullanılır, değişmez)
	Name    string   // görünen ad
	Console string   // "Switch", "PS3"…
	Exes    []string // exe adı önekleri (küçük harf, .exe'siz)
}

// Emulators desteklenen emülatörler (popüler 20 + Switch/3DS çatalları).
var Emulators = []Emulator{
	{"eden", "Eden", "Switch", []string{"eden"}},
	{"citron", "Citron", "Switch", []string{"citron"}},
	{"sudachi", "Sudachi", "Switch", []string{"sudachi"}},
	{"yuzu", "yuzu", "Switch", []string{"yuzu"}},
	{"ryujinx", "Ryujinx", "Switch", []string{"ryujinx"}},
	{"rpcs3", "RPCS3", "PS3", []string{"rpcs3"}},
	{"ppsspp", "PPSSPP", "PSP", []string{"ppssppwindows", "ppsspp"}},
	{"vita3k", "Vita3K", "PS Vita", []string{"vita3k"}},
	{"shadps4", "shadPS4", "PS4", []string{"shadps4"}},
	{"cemu", "Cemu", "Wii U", []string{"cemu"}},
	{"azahar", "Azahar", "3DS", []string{"azahar"}},
	{"citra", "Citra", "3DS", []string{"citra"}},
	{"lime3ds", "Lime3DS", "3DS", []string{"lime3ds"}},
	{"xenia", "Xenia", "Xbox 360", []string{"xenia"}},
	{"dolphin", "Dolphin", "GameCube/Wii", []string{"dolphin"}},
	{"retroarch", "RetroArch", "", []string{"retroarch"}},
	{"duckstation", "DuckStation", "PS1", []string{"duckstation"}},
	{"mgba", "mGBA", "GBA", []string{"mgba"}},
	{"melonds", "melonDS", "DS", []string{"melonds"}},
	{"project64", "Project64", "N64", []string{"project64"}},
	{"pcsx2", "PCSX2", "PS2", []string{"pcsx2"}},
	{"xemu", "xemu", "Xbox", []string{"xemu"}},
}

// EmulatorByID kimlikten emülatör (yoksa nil).
func EmulatorByID(id string) *Emulator {
	for i := range Emulators {
		if Emulators[i].ID == id {
			return &Emulators[i]
		}
	}
	return nil
}

// EmulatorForExe exe yolu ya da adı bir emülatörün mü? Güncelleyici/kaldırıcı gibi yardımcılar sayılmaz.
func EmulatorForExe(exe string) *Emulator {
	n := strings.ToLower(filepath.Base(strings.ReplaceAll(exe, `\`, "/")))
	if !strings.HasSuffix(n, ".exe") {
		return nil
	}
	n = strings.TrimSuffix(n, ".exe")
	for _, bad := range []string{"update", "uninst", "unins", "maintenance", "crash", "installer", "setup"} {
		if strings.Contains(n, bad) {
			return nil
		}
	}
	for i := range Emulators {
		for _, p := range Emulators[i].Exes {
			if n == p {
				return &Emulators[i]
			}
			if strings.HasPrefix(n, p) && strings.ContainsRune("-_. 0123456789", rune(n[len(p)])) {
				return &Emulators[i]
			}
		}
	}
	return nil
}

// EmuGame emülatörde kaydı bulunan bir oyun (kütüphane kartı adayı).
type EmuGame struct {
	Emu    string   // Emulator.ID
	Code   string   // oyunun kimliği: TitleID, seri no (BLUS30443), ROM adı…
	Name   string   // bulunabildiyse oyunun adı ("" = bilinmiyor; arayüz konsol + kod gösterir)
	Dir    string   // kartın klasörü (<base>; anahtar). B/C grubunda var olmayan, sadece kimlik olan bir yol olabilir.
	Root   string   // var olan kök klasör (<root>); silinirse kart "kaldırılmış" olur
	Rules  []string // kayıt kuralları (<base>/<root> ile)
	Rom    string   // biliniyorsa oyun dosyası (Oyna düğmesi için)
	Shared bool     // C grubu: emülatörün bütün oyunları bu tek kartta
	NoAuto bool     // otomatik yedek kapalı başlar (çok büyük olabilecek dosyalar: xemu diski)
}

// CloudKey Drive'daki klasör anahtarı: emülatör + oyun kodu. Ad değişse de, başka bilgisayarda klasör yolu
// farklı olsa da aynı kalır.
func (g EmuGame) CloudKey() string { return "emu:" + g.Emu + ":" + strings.ToLower(g.Code) }

// EmuEnv tarama için bilgisayarın klasörleri (testte sahte klasörler verilir).
type EmuEnv struct {
	AppData, LocalAppData, Documents, ProgramFiles, ProgramFilesX86 string
	// Exes emülatör kimliği -> bilinen exe yolları (çalışırken görülen, taramada bulunan, kütüphanedeki).
	// Taşınabilir kurulumlarda (RPCS3, RetroArch zip…) veriler exe'nin yanındadır.
	Exes map[string][]string
}

func (e EmuEnv) exeDirs(id string) []string {
	var out []string
	seen := map[string]bool{}
	for _, x := range e.Exes[id] {
		d := filepath.Dir(x)
		if k := WinKey(d); x != "" && !seen[k] {
			seen[k] = true
			out = append(out, d)
		}
	}
	return out
}

func join(base string, parts ...string) string {
	if base == "" {
		return ""
	}
	return filepath.Join(append([]string{base}, parts...)...)
}

// KnownEmuExes yükleyicilerin bilinen kurulum yerleri (taşınabilir sürümler için oyunu açınca yer öğrenilir).
func KnownEmuExes(e EmuEnv) map[string][]string {
	out := map[string][]string{}
	add := func(id, p string) {
		if p != "" && isFileC(p) {
			out[id] = append(out[id], p)
		}
	}
	for _, pf := range []string{e.ProgramFiles, e.ProgramFilesX86} {
		add("dolphin", join(pf, "Dolphin", "Dolphin.exe"))
		add("dolphin", join(pf, "Dolphin-x64", "Dolphin.exe"))
		add("pcsx2", join(pf, "PCSX2", "pcsx2-qt.exe"))
		add("ppsspp", join(pf, "PPSSPP", "PPSSPPWindows64.exe"))
		add("mgba", join(pf, "mGBA", "mGBA.exe"))
		add("project64", join(pf, "Project64 3.0", "Project64.exe"))
		add("project64", join(pf, "Project64 2.4", "Project64.exe"))
		add("retroarch", join(pf, "RetroArch", "retroarch.exe"))
		add("xemu", join(pf, "xemu", "xemu.exe"))
	}
	add("retroarch", `C:\RetroArch-Win64\retroarch.exe`)
	add("retroarch", `C:\RetroArch\retroarch.exe`)
	add("duckstation", join(e.LocalAppData, "Programs", "DuckStation", "duckstation-qt-x64-ReleaseLTCG.exe"))
	add("eden", join(e.LocalAppData, "Programs", "Eden", "eden.exe"))
	add("azahar", join(e.ProgramFiles, "Azahar", "azahar.exe"))
	return out
}

// ScanEmulators bütün emülatörlerdeki, kaydı olan oyunlar.
func ScanEmulators(e EmuEnv) []EmuGame {
	var out []EmuGame
	for _, f := range []func(EmuEnv) []EmuGame{
		scanYuzuFamily, scanRyujinx, scanRPCS3, scanPPSSPP, scanVita3K, scanShadPS4, scanCemu, scan3DS,
		scanXenia, scanDolphin, scanRetroArch, scanDuckStation, scanMGBA, scanMelonDS, scanProject64,
		scanPCSX2, scanXemu,
	} {
		out = append(out, f(e)...)
	}
	// Aynı emülatörde aynı kod bir kez (iki kök klasör aynı yeri gösterebilir).
	seen := map[string]bool{}
	var uniq []EmuGame
	for _, g := range out {
		if k := g.CloudKey(); !seen[k] {
			seen[k] = true
			uniq = append(uniq, g)
		}
	}
	return uniq
}

// ---------------------------------------------------------------- yardımcılar

func isFileC(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func isDirC(p string) bool {
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func subdirs(dir string) []string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

func files(dir string) []string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		if !e.IsDir() {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

// hasFiles klasörde (alt klasörler dahil) en az bir dosya var mı? Boş kayıt klasörleri kart olmaz.
func hasFiles(dir string) bool {
	found := false
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

// newestMod klasördeki en yeni dosyanın zamanı (Unix nano).
func newestMod(dir string) int64 {
	var t int64
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if fi, e := d.Info(); e == nil && fi.ModTime().UnixNano() > t {
				t = fi.ModTime().UnixNano()
			}
		}
		return nil
	})
	return t
}

var (
	hex16Re  = regexp.MustCompile(`^[0-9A-Fa-f]{16}$`)
	hex8Re   = regexp.MustCompile(`^[0-9A-Fa-f]{8}$`)
	hex32Re  = regexp.MustCompile(`^[0-9A-Fa-f]{32}$`)
	serialRe = regexp.MustCompile(`^([A-Z]{4}[0-9]{5})`)
	romIDRe  = regexp.MustCompile(`\[([0-9A-Fa-f]{16})\]`)
	romTagRe = regexp.MustCompile(`\s*[\(\[][^\)\]]*[\)\]]`)
)

// esc kural içine yazılacak dosya/klasör adı (köşeli parantez, yıldız…).
func esc(rel string) string { return GlobEscape(filepath.ToSlash(rel)) }

// RomTitle ROM dosya adından oyun adı: "Super Mario World (USA) [!].sfc" -> "Super Mario World".
func RomTitle(file string) string {
	b := filepath.Base(file)
	b = strings.TrimSuffix(b, filepath.Ext(b))
	if t := strings.TrimSpace(romTagRe.ReplaceAllString(b, "")); t != "" {
		b = t
	}
	return strings.Join(strings.Fields(strings.ReplaceAll(b, "_", " ")), " ")
}

// iniValues "anahtar=değer" satırlarından (ini/toml/yaml benzeri) değerleri okur; anahtar eşleşmesi regex ile.
func iniValues(path string, key *regexp.Regexp) []string {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []string
	for _, ln := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
		ln = strings.TrimSpace(ln)
		i := strings.IndexAny(ln, "=:")
		if i <= 0 {
			continue
		}
		k := strings.TrimSpace(ln[:i])
		if !key.MatchString(k) {
			continue
		}
		v := strings.TrimSpace(ln[i+1:])
		v = strings.Trim(v, `"'`)
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

// cfgPath ayar dosyasındaki yolu açar: göreli yollar ayar dosyasının (ya da verilen) klasörüne göre.
func cfgPath(v, rel string) string {
	v = strings.TrimSpace(strings.Trim(v, `"'`))
	if v == "" || strings.EqualFold(v, "default") {
		return ""
	}
	v = filepath.FromSlash(strings.ReplaceAll(v, `\\`, `\`))
	if filepath.IsAbs(v) || (len(v) >= 2 && v[1] == ':') {
		return filepath.Clean(v)
	}
	return filepath.Join(rel, v)
}

// ---------------------------------------------------------------- PARAM.SFO (PS3, PSP, Vita, PS4)

// ReadSFO PlayStation PARAM.SFO dosyasının metin alanları (TITLE, MAINTITLE, TITLE_ID…).
func ReadSFO(path string) map[string]string {
	b, err := os.ReadFile(path)
	if err != nil || len(b) < 20 || string(b[:4]) != "\x00PSF" {
		return nil
	}
	le32 := binary.LittleEndian.Uint32
	le16 := binary.LittleEndian.Uint16
	keyT, dataT, n := int(le32(b[8:])), int(le32(b[12:])), int(le32(b[16:]))
	if n > 512 {
		return nil
	}
	cstr := func(off, max int) string {
		if off < 0 || off >= len(b) {
			return ""
		}
		end := len(b)
		if max > 0 && off+max < end {
			end = off + max
		}
		s := b[off:end]
		if i := strings.IndexByte(string(s), 0); i >= 0 {
			s = s[:i]
		}
		return string(s)
	}
	out := map[string]string{}
	for i := 0; i < n; i++ {
		e := 20 + 16*i
		if e+16 > len(b) {
			break
		}
		ko, fm, ln, do := int(le16(b[e:])), le16(b[e+2:]), int(le32(b[e+4:])), int(le32(b[e+12:]))
		if fm != 0x0204 && fm != 0x0004 {
			continue
		}
		if k := cstr(keyT+ko, 64); k != "" {
			out[k] = strings.TrimSpace(cstr(dataT+do, ln))
		}
	}
	return out
}

func sfoTitle(paths ...string) string {
	for _, p := range paths {
		if m := ReadSFO(p); m != nil {
			for _, k := range []string{"MAINTITLE", "TITLE"} {
				if t := strings.Join(strings.Fields(m[k]), " "); t != "" {
					return t
				}
			}
		}
	}
	return ""
}

// serialGroups "BLUS30443-SLOT1", "BLUS30443DATA"… klasörlerini seri numarasına göre toplar (RPCS3, PPSSPP).
func serialGroups(saveDir, emu string) []EmuGame {
	groups := map[string][]string{}
	var order []string
	for _, d := range subdirs(saveDir) {
		m := serialRe.FindStringSubmatch(strings.ToUpper(d))
		if m == nil || !hasFiles(filepath.Join(saveDir, d)) {
			continue
		}
		if groups[m[1]] == nil {
			order = append(order, m[1])
		}
		groups[m[1]] = append(groups[m[1]], d)
	}
	var out []EmuGame
	for _, code := range order {
		var sfos []string
		for _, d := range groups[code] {
			sfos = append(sfos, filepath.Join(saveDir, d, "PARAM.SFO"))
		}
		out = append(out, EmuGame{Emu: emu, Code: code, Name: sfoTitle(sfos...),
			Dir: filepath.Join(saveDir, code), Root: saveDir, Rules: []string{"<root>/" + esc(code) + "*"}})
	}
	return out
}

// ---------------------------------------------------------------- Switch (Eden, Citron, Sudachi, yuzu)

// switchTitles bilinen birkaç oyun (ROM adında kimlik yoksa); asıl kaynak ROM dosya adları.
var switchTitles = map[string]string{
	"0100000000010000": "Super Mario Odyssey",
	"01007EF00011E000": "The Legend of Zelda: Breath of the Wild",
	"0100F2C0115B6000": "The Legend of Zelda: Tears of the Kingdom",
	"0100152000022000": "Mario Kart 8 Deluxe",
	"01006A800016E000": "Super Smash Bros. Ultimate",
	"01006F8002326000": "Animal Crossing: New Horizons",
}

// SwitchSystemTitle sistem modülü/uygulaması mı (0100000000000000–010000000000FFFF)? İlk oyunlar hemen
// sonrasından başlar (Super Mario Odyssey 0100000000010000).
func SwitchSystemTitle(id string) bool { return strings.HasPrefix(strings.ToUpper(id), "010000000000") }

// switchRoms oyun klasörlerindeki ROM'lar: TitleID -> (ad, dosya). Adlar "Oyun [0100...][v0].nsp" biçiminden.
// Güncelleme dosyası (…800) yalnızca ad için ana oyuna sayılır.
func switchRoms(dirs []string) map[string][2]string {
	out := map[string][2]string{}
	exts := map[string]bool{".nsp": true, ".xci": true, ".nsz": true, ".xcz": true, ".nca": false}
	for _, root := range dirs {
		if !isDirC(root) {
			continue
		}
		count := 0
		_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if rel, _ := filepath.Rel(root, p); strings.Count(rel, string(filepath.Separator)) >= 3 {
					return filepath.SkipDir
				}
				return nil
			}
			if count++; count > 20000 {
				return filepath.SkipAll
			}
			if !exts[strings.ToLower(filepath.Ext(p))] {
				return nil
			}
			m := romIDRe.FindStringSubmatch(d.Name())
			if m == nil {
				return nil
			}
			id := strings.ToUpper(m[1])
			name := d.Name()
			if i := strings.Index(name, "["); i > 0 {
				name = name[:i]
			}
			name = strings.TrimSpace(romTagRe.ReplaceAllString(name, ""))
			if strings.HasSuffix(id, "800") { // güncelleme
				base := id[:13] + "000"
				if _, has := out[base]; !has && name != "" {
					out[base] = [2]string{name, ""}
				}
				return nil
			}
			if prev, has := out[id]; !has || prev[1] == "" {
				out[id] = [2]string{name, p}
			}
			return nil
		})
	}
	return out
}

var gameDirKey = regexp.MustCompile(`(?i)^Paths\\gamedirs\\\d+\\path$`)

func scanYuzuFamily(e EmuEnv) []EmuGame {
	var out []EmuGame
	for _, emu := range []string{"eden", "citron", "sudachi", "yuzu"} {
		var users []string
		users = append(users, join(e.AppData, emu))
		for _, d := range e.exeDirs(emu) {
			users = append(users, filepath.Join(d, "user"))
		}
		for _, u := range users {
			if !isDirC(u) {
				continue
			}
			cfg := filepath.Join(u, "config", "qt-config.ini")
			nand := filepath.Join(u, "nand")
			if v := iniValues(cfg, regexp.MustCompile(`(?i)^nand_directory$`)); len(v) > 0 {
				if p := cfgPath(v[0], u); isDirC(p) {
					nand = p
				}
			}
			var romDirs []string
			for _, v := range iniValues(cfg, gameDirKey) {
				if p := cfgPath(v, u); p != "" && !strings.EqualFold(v, "SDMC") && !strings.EqualFold(v, "UserNAND") && !strings.EqualFold(v, "SysNAND") {
					romDirs = append(romDirs, p)
				}
			}
			roms := switchRoms(romDirs)
			out = append(out, switchSaves(emu, filepath.Join(nand, "user", "save", "0000000000000000"), roms)...)
		}
	}
	return out
}

// switchSaves <profil>/<TitleID> klasörleri. Aynı oyun birden fazla profilde varsa en son oynananınki alınır;
// kural <base> olduğu için başka bilgisayarda o bilgisayarın kendi profil klasörüne geri yüklenir.
func switchSaves(emu, saveRoot string, roms map[string][2]string) []EmuGame {
	type pick struct {
		dir string
		t   int64
	}
	best := map[string]pick{}
	var order []string
	for _, prof := range subdirs(saveRoot) {
		if !hex32Re.MatchString(prof) || strings.Trim(prof, "0") == "" {
			continue
		}
		for _, tid := range subdirs(filepath.Join(saveRoot, prof)) {
			if !hex16Re.MatchString(tid) || SwitchSystemTitle(tid) {
				continue
			}
			d := filepath.Join(saveRoot, prof, tid)
			if !hasFiles(d) {
				continue
			}
			id := strings.ToUpper(tid)
			t := newestMod(d)
			if p, has := best[id]; !has {
				order = append(order, id)
				best[id] = pick{d, t}
			} else if t > p.t {
				best[id] = pick{d, t}
			}
		}
	}
	var out []EmuGame
	for _, id := range order {
		name, rom := roms[id][0], roms[id][1]
		if name == "" {
			name = switchTitles[id]
		}
		out = append(out, EmuGame{Emu: emu, Code: id, Name: name, Dir: best[id].dir, Root: saveRoot,
			Rules: []string{"<base>"}, Rom: rom})
	}
	return out
}

// ---------------------------------------------------------------- Ryujinx

var ryuGameDirs = regexp.MustCompile(`"game_dirs"\s*:\s*\[([^\]]*)\]`)
var jsonStr = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`)
var ryuTitle = regexp.MustCompile(`"title"\s*:\s*"((?:[^"\\]|\\.)*)"`)

func jsonUnquote(s string) string {
	return strings.NewReplacer(`\\`, `\`, `\"`, `"`, `\/`, `/`).Replace(s)
}

func scanRyujinx(e EmuEnv) []EmuGame {
	roots := []string{join(e.AppData, "Ryujinx")}
	for _, d := range e.exeDirs("ryujinx") {
		roots = append(roots, filepath.Join(d, "portable"))
	}
	var out []EmuGame
	for _, r := range roots {
		saveRoot := filepath.Join(r, "bis", "user", "save")
		if !isDirC(saveRoot) {
			continue
		}
		var romDirs []string
		if b, err := os.ReadFile(filepath.Join(r, "Config.json")); err == nil {
			if m := ryuGameDirs.FindSubmatch(b); m != nil {
				for _, s := range jsonStr.FindAllSubmatch(m[1], -1) {
					romDirs = append(romDirs, filepath.FromSlash(jsonUnquote(string(s[1]))))
				}
			}
		}
		roms := switchRoms(romDirs)
		seen := map[string]bool{}
		for _, idx := range subdirs(saveRoot) {
			if !hex16Re.MatchString(idx) {
				continue
			}
			d := filepath.Join(saveRoot, idx)
			tid, typ, ok := ryuExtra(d)
			// Yalnızca hesap kayıtları (tür 1): sıra numarası (klasör adı) bilgisayardan bilgisayara değişir,
			// kural <base> olduğu için geri yükleme o bilgisayarda o oyunun kendi klasörüne yapılır.
			if !ok || typ != 1 || tid == "" || SwitchSystemTitle(tid) || seen[tid] || !hasFiles(d) {
				continue
			}
			seen[tid] = true
			name, rom := roms[tid][0], roms[tid][1]
			if name == "" {
				if b, err := os.ReadFile(filepath.Join(r, "games", strings.ToLower(tid), "gui", "metadata.json")); err == nil {
					if m := ryuTitle.FindSubmatch(b); m != nil {
						name = jsonUnquote(string(m[1]))
					}
				}
			}
			if name == "" {
				name = switchTitles[tid]
			}
			out = append(out, EmuGame{Emu: "ryujinx", Code: tid, Name: name, Dir: d, Root: saveRoot,
				Rules: []string{"<base>"}, Rom: rom})
		}
	}
	return out
}

// ryuExtra Ryujinx kayıt klasörünün ExtraData0 dosyasından TitleID ve kayıt türü (SaveDataAttribute:
// ProgramId u64 @0, UserId 16 bayt @8, SystemSaveDataId u64 @24, Type u8 @32).
func ryuExtra(dir string) (tid string, typ byte, ok bool) {
	for _, n := range []string{"ExtraData0", "ExtraData1"} {
		b, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil || len(b) < 33 {
			continue
		}
		pid := binary.LittleEndian.Uint64(b)
		if pid == 0 {
			continue
		}
		return strings.ToUpper(hexU64(pid)), b[32], true
	}
	return "", 0, false
}

func hexU64(v uint64) string {
	const digits = "0123456789abcdef"
	var buf [16]byte
	for i := 15; i >= 0; i-- {
		buf[i] = digits[v&0xf]
		v >>= 4
	}
	return string(buf[:])
}

// ---------------------------------------------------------------- PlayStation

func scanRPCS3(e EmuEnv) []EmuGame {
	var out []EmuGame
	for _, d := range e.exeDirs("rpcs3") {
		home := filepath.Join(d, "dev_hdd0", "home")
		for _, u := range subdirs(home) {
			out = append(out, serialGroups(filepath.Join(home, u, "savedata"), "rpcs3")...)
		}
	}
	return out
}

func scanPPSSPP(e EmuEnv) []EmuGame {
	mems := []string{join(e.Documents, "PPSSPP")}
	for _, d := range e.exeDirs("ppsspp") {
		if b, err := os.ReadFile(filepath.Join(d, "installed.txt")); err == nil {
			if p := cfgPath(strings.TrimSpace(strings.SplitN(string(b), "\n", 2)[0]), d); p != "" {
				mems = append(mems, p)
			}
		}
		mems = append(mems, filepath.Join(d, "memstick"))
	}
	var out []EmuGame
	for _, m := range mems {
		out = append(out, serialGroups(filepath.Join(m, "PSP", "SAVEDATA"), "ppsspp")...)
	}
	return out
}

func scanVita3K(e EmuEnv) []EmuGame {
	prefs := []string{join(e.AppData, "Vita3K", "Vita3K")}
	for _, d := range e.exeDirs("vita3k") {
		prefs = append(prefs, d)
		for _, v := range iniValues(filepath.Join(d, "config.yml"), regexp.MustCompile(`^pref-path$`)) {
			if p := cfgPath(v, d); p != "" {
				prefs = append(prefs, p)
			}
		}
	}
	var out []EmuGame
	for _, p := range prefs {
		sd := filepath.Join(p, "ux0", "user", "00", "savedata")
		for _, id := range subdirs(sd) {
			if !serialRe.MatchString(strings.ToUpper(id)) || !hasFiles(filepath.Join(sd, id)) {
				continue
			}
			out = append(out, EmuGame{Emu: "vita3k", Code: strings.ToUpper(id),
				Name: sfoTitle(filepath.Join(p, "ux0", "app", id, "sce_sys", "param.sfo")),
				Dir:  filepath.Join(sd, id), Root: sd, Rules: []string{"<base>"}})
		}
	}
	return out
}

func scanShadPS4(e EmuEnv) []EmuGame {
	users := []string{join(e.AppData, "shadPS4")}
	for _, d := range e.exeDirs("shadps4") {
		users = append(users, filepath.Join(d, "user"))
	}
	var out []EmuGame
	for _, u := range users {
		var bases []string
		for _, uid := range subdirs(filepath.Join(u, "savedata")) {
			bases = append(bases, filepath.Join(u, "savedata", uid))
		}
		for _, uid := range subdirs(filepath.Join(u, "home")) {
			bases = append(bases, filepath.Join(u, "home", uid, "savedata"))
		}
		for _, b := range bases {
			for _, id := range subdirs(b) {
				d := filepath.Join(b, id)
				if !serialRe.MatchString(strings.ToUpper(id)) || !hasFiles(d) {
					continue
				}
				var sfos []string
				for _, s := range subdirs(d) {
					sfos = append(sfos, filepath.Join(d, s, "sce_sys", "param.sfo"))
				}
				out = append(out, EmuGame{Emu: "shadps4", Code: strings.ToUpper(id), Name: sfoTitle(sfos...),
					Dir: d, Root: b, Rules: []string{"<base>"}})
			}
		}
	}
	return out
}

// ---------------------------------------------------------------- Nintendo (Cemu, 3DS, Dolphin)

var cemuMLC = regexp.MustCompile(`(?s)<mlc_path>([^<]*)</mlc_path>`)
var cemuLong = regexp.MustCompile(`(?s)<longname_en[^>]*>([^<]*)</longname_en>`)
var cemuCache = regexp.MustCompile(`(?is)(?:title_?id)[^0-9a-f]{1,8}([0-9a-f]{16}).{0,400}?<name>([^<]+)</name>`)

func scanCemu(e EmuEnv) []EmuGame {
	cfgs := []string{join(e.AppData, "Cemu")}
	for _, d := range e.exeDirs("cemu") {
		cfgs = append(cfgs, filepath.Join(d, "portable"), d)
	}
	var out []EmuGame
	for _, c := range cfgs {
		if !isDirC(c) {
			continue
		}
		mlc := filepath.Join(c, "mlc01")
		if b, err := os.ReadFile(filepath.Join(c, "settings.xml")); err == nil {
			if m := cemuMLC.FindSubmatch(b); m != nil {
				if p := cfgPath(string(m[1]), c); isDirC(p) {
					mlc = p
				}
			}
		}
		names := map[string]string{}
		if b, err := os.ReadFile(filepath.Join(c, "title_list_cache.xml")); err == nil {
			for _, m := range cemuCache.FindAllSubmatch(b, -1) {
				names[strings.ToUpper(string(m[1]))] = strings.TrimSpace(string(m[2]))
			}
		}
		sd := filepath.Join(mlc, "usr", "save", "00050000")
		for _, id := range subdirs(sd) {
			d := filepath.Join(sd, id, "user")
			if !hex8Re.MatchString(id) || !hasFiles(d) {
				continue
			}
			code := "00050000" + strings.ToUpper(id)
			name := names[code]
			if name == "" {
				if b, err := os.ReadFile(filepath.Join(mlc, "usr", "title", "00050000", id, "meta", "meta.xml")); err == nil {
					if m := cemuLong.FindSubmatch(b); m != nil {
						name = strings.Join(strings.Fields(string(m[1])), " ")
					}
				}
			}
			out = append(out, EmuGame{Emu: "cemu", Code: code, Name: name, Dir: d, Root: sd, Rules: []string{"<base>"}})
		}
	}
	return out
}

func scan3DS(e EmuEnv) []EmuGame {
	var out []EmuGame
	for _, emu := range []struct{ id, dir string }{{"azahar", "Azahar"}, {"citra", "Citra"}, {"lime3ds", "Lime3DS"}} {
		users := []string{join(e.AppData, emu.dir)}
		for _, d := range e.exeDirs(emu.id) {
			users = append(users, filepath.Join(d, "user"))
		}
		for _, u := range users {
			if !isDirC(u) {
				continue
			}
			sdmc := filepath.Join(u, "sdmc")
			if v := iniValues(filepath.Join(u, "config", "qt-config.ini"), regexp.MustCompile(`(?i)^sdmc_directory$`)); len(v) > 0 {
				if p := cfgPath(v[0], u); isDirC(p) {
					sdmc = p
				}
			}
			n3 := filepath.Join(sdmc, "Nintendo 3DS")
			for _, a := range subdirs(n3) {
				for _, b := range subdirs(filepath.Join(n3, a)) {
					td := filepath.Join(n3, a, b, "title", "00040000")
					for _, id := range subdirs(td) {
						d := filepath.Join(td, id, "data")
						if !hex8Re.MatchString(id) || !hasFiles(d) {
							continue
						}
						out = append(out, EmuGame{Emu: emu.id, Code: "00040000" + strings.ToUpper(id), Dir: d, Root: td,
							Rules: []string{"<base>"}})
					}
				}
			}
		}
	}
	return out
}

func dolphinRoots(e EmuEnv) []string {
	roots := []string{join(e.Documents, "Dolphin Emulator"), join(e.AppData, "Dolphin Emulator")}
	for _, d := range e.exeDirs("dolphin") {
		roots = append(roots, filepath.Join(d, "User"))
	}
	return roots
}

func scanDolphin(e EmuEnv) []EmuGame {
	var out []EmuGame
	for _, r := range dolphinRoots(e) {
		if !isDirC(r) {
			continue
		}
		// Wii: title/00010000/<oyun kodu, onaltılık ASCII>/data; ad banner.bin'den (UTF-16BE, 0x20'den).
		wd := filepath.Join(r, "Wii", "title", "00010000")
		for _, id := range subdirs(wd) {
			d := filepath.Join(wd, id, "data")
			if !hex8Re.MatchString(id) || !hasFiles(d) {
				continue
			}
			code := asciiHex(id)
			if code == "" {
				code = strings.ToUpper(id)
			}
			out = append(out, EmuGame{Emu: "dolphin", Code: "wii-" + code, Name: wiiBanner(filepath.Join(d, "banner.bin")),
				Dir: d, Root: wd, Rules: []string{"<base>"}})
		}
		// GameCube: GCI klasörleri (oyun başına dosya) ya da .raw kartlar (tek kart).
		gc := filepath.Join(r, "GC")
		for _, region := range subdirs(gc) {
			for _, card := range []string{"Card A", "Card B"} {
				cd := filepath.Join(gc, region, card)
				byCode := map[string][]string{}
				var order []string
				for _, f := range files(cd) {
					if !strings.EqualFold(filepath.Ext(f), ".gci") {
						continue
					}
					code := gciCode(filepath.Join(cd, f))
					if code == "" {
						continue
					}
					if byCode[code] == nil {
						order = append(order, code)
					}
					byCode[code] = append(byCode[code], f)
				}
				for _, code := range order {
					var rules []string
					for _, f := range byCode[code] {
						rules = append(rules, "<root>/"+esc(f))
					}
					rules = append(rules, "<root>/*-"+esc(code)+"-*.gci")
					out = append(out, EmuGame{Emu: "dolphin", Code: "gc-" + strings.ToLower(region) + "-" + code,
						Name: gciName(filepath.Join(cd, byCode[code][0])), Dir: filepath.Join(cd, code), Root: cd, Rules: rules})
				}
			}
		}
		var raws []string
		for _, f := range files(gc) {
			if strings.EqualFold(filepath.Ext(f), ".raw") {
				raws = append(raws, f)
			}
		}
		if len(raws) > 0 {
			out = append(out, EmuGame{Emu: "dolphin", Code: "gc-cards", Dir: gc, Root: gc,
				Rules: []string{"<base>/*.raw"}, Shared: true})
		}
	}
	return out
}

func asciiHex(h string) string {
	var b strings.Builder
	for i := 0; i+1 < len(h); i += 2 {
		var v byte
		for _, c := range strings.ToLower(h[i : i+2]) {
			v <<= 4
			switch {
			case c >= '0' && c <= '9':
				v |= byte(c - '0')
			case c >= 'a' && c <= 'f':
				v |= byte(c-'a') + 10
			}
		}
		if v < 0x20 || v > 0x7e {
			return ""
		}
		b.WriteByte(v)
	}
	return b.String()
}

func wiiBanner(p string) string {
	b, err := os.ReadFile(p)
	if err != nil || len(b) < 0x60 || string(b[:4]) != "WIBN" {
		return ""
	}
	var u []uint16
	for i := 0x20; i+1 < 0x60; i += 2 {
		c := binary.BigEndian.Uint16(b[i:])
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	return strings.Join(strings.Fields(string(utf16.Decode(u))), " ")
}

// gciCode GCI dosyasının başındaki 4 harfli oyun kodu.
func gciCode(p string) string {
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	var h [4]byte
	if n, _ := f.Read(h[:]); n < 4 {
		return ""
	}
	for _, c := range h {
		if !(c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return ""
		}
	}
	return string(h[:])
}

// gciName GCI açıklamasının ilk satırı (oyun adı): başlıktan sonra, 0x3C'deki ofsette 32 bayt.
func gciName(p string) string {
	b, err := os.ReadFile(p)
	if err != nil || len(b) < 0x40 {
		return ""
	}
	off := 0x40 + int(binary.BigEndian.Uint32(b[0x3C:]))
	if off+32 > len(b) {
		return ""
	}
	s := b[off : off+32]
	if i := strings.IndexByte(string(s), 0); i >= 0 {
		s = s[:i]
	}
	for _, c := range s {
		if c < 0x20 || c > 0x7e {
			return ""
		}
	}
	return strings.Join(strings.Fields(string(s)), " ")
}

// ---------------------------------------------------------------- Xbox (Xenia, xemu)

func scanXenia(e EmuEnv) []EmuGame {
	roots := []string{join(e.Documents, "Xenia")}
	roots = append(roots, e.exeDirs("xenia")...)
	var out []EmuGame
	for _, r := range roots {
		content := filepath.Join(r, "content")
		var bases []string
		for _, d := range subdirs(content) {
			switch {
			case hex16Re.MatchString(d): // profil (XUID)
				bases = append(bases, filepath.Join(content, d))
			case hex8Re.MatchString(d):
				bases = append(bases, content) // eski düzen: content/<TitleID>
			}
		}
		seen := map[string]bool{}
		for _, b := range bases {
			if seen[WinKey(b)] {
				continue
			}
			seen[WinKey(b)] = true
			for _, id := range subdirs(b) {
				d := filepath.Join(b, id, "00000001") // 00000001 = kayıt; 00000002 DLC, 000B0000 güncelleme
				if !hex8Re.MatchString(id) || !hasFiles(d) {
					continue
				}
				out = append(out, EmuGame{Emu: "xenia", Code: strings.ToUpper(id), Dir: d, Root: b, Rules: []string{"<base>"}})
			}
		}
	}
	return out
}

func scanXemu(e EmuEnv) []EmuGame {
	cfgs := []string{join(e.AppData, "xemu", "xemu")}
	cfgs = append(cfgs, e.exeDirs("xemu")...)
	var out []EmuGame
	for _, c := range cfgs {
		hdd := filepath.Join(c, "xbox_hdd.qcow2")
		if v := iniValues(filepath.Join(c, "xemu.toml"), regexp.MustCompile(`^hdd_path$`)); len(v) > 0 {
			if p := cfgPath(v[0], c); p != "" {
				hdd = p
			}
		}
		if !isFileC(hdd) {
			continue
		}
		out = append(out, EmuGame{Emu: "xemu", Code: "hdd", Dir: hdd, Root: filepath.Dir(hdd),
			Rules: []string{"<root>/" + esc(filepath.Base(hdd))}, Shared: true, NoAuto: true})
	}
	return out
}

// ---------------------------------------------------------------- ROM adlı kayıt dosyaları (B grubu)

// fileGroups klasördeki (ve alt klasörlerindeki, derinlik ≤ depth) kayıt dosyalarını ROM adına göre toplar.
func fileGroups(emu, dir string, exts map[string]bool, depth int) []EmuGame {
	type grp struct {
		rels []string
	}
	groups := map[string]*grp{}
	var order []string
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		if d.IsDir() {
			if p != dir && strings.Count(rel, string(filepath.Separator)) >= depth {
				return filepath.SkipDir
			}
			return nil
		}
		if !exts[strings.ToLower(filepath.Ext(p))] {
			return nil
		}
		base := strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
		k := strings.ToLower(base)
		if groups[k] == nil {
			groups[k] = &grp{}
			order = append(order, k)
		}
		groups[k].rels = append(groups[k].rels, rel)
		return nil
	})
	var out []EmuGame
	for _, k := range order {
		g := groups[k]
		first := g.rels[0]
		base := strings.TrimSuffix(filepath.Base(first), filepath.Ext(first))
		var rules []string
		seenDir := map[string]bool{}
		for _, r := range g.rels {
			sub := filepath.Dir(r)
			if seenDir[sub] {
				continue
			}
			seenDir[sub] = true
			p := esc(base) + ".*"
			if sub != "." {
				p = esc(sub) + "/" + p
			}
			rules = append(rules, "<root>/"+p)
		}
		out = append(out, EmuGame{Emu: emu, Code: k, Name: RomTitle(base), Dir: filepath.Join(dir, base), Root: dir, Rules: rules})
	}
	return out
}

var raSaveKey = regexp.MustCompile(`^savefile_directory$`)

func scanRetroArch(e EmuEnv) []EmuGame {
	roots := []string{join(e.AppData, "RetroArch")}
	roots = append(roots, e.exeDirs("retroarch")...)
	exts := map[string]bool{".srm": true, ".sav": true, ".mcr": true, ".mcd": true, ".eep": true, ".sra": true,
		".fla": true, ".mpk": true, ".dsv": true, ".rtc": true}
	var out []EmuGame
	seen := map[string]bool{}
	for _, r := range roots {
		if !isDirC(r) {
			continue
		}
		saves := filepath.Join(r, "saves")
		if v := iniValues(filepath.Join(r, "retroarch.cfg"), raSaveKey); len(v) > 0 {
			s := v[0]
			if strings.HasPrefix(s, ":") { // ":\saves" = RetroArch klasörüne göre
				s = strings.TrimLeft(s[1:], `\/`)
			}
			if p := cfgPath(s, r); p != "" {
				saves = p
			}
		}
		if seen[WinKey(saves)] || !isDirC(saves) {
			continue
		}
		seen[WinKey(saves)] = true
		out = append(out, fileGroups("retroarch", saves, exts, 2)...)
	}
	return out
}

func scanDuckStation(e EmuEnv) []EmuGame {
	roots := []string{join(e.Documents, "DuckStation"), join(e.LocalAppData, "DuckStation")}
	roots = append(roots, e.exeDirs("duckstation")...)
	var out []EmuGame
	cardSuffix := regexp.MustCompile(`_\d$`)
	for _, r := range roots {
		mc := filepath.Join(r, "memcards")
		if v := iniValues(filepath.Join(r, "settings.ini"), regexp.MustCompile(`^Directory$`)); len(v) > 0 {
			if p := cfgPath(v[0], r); isDirC(p) {
				mc = p
			}
		}
		groups := map[string]bool{}
		var order []string
		shared := false
		for _, f := range files(mc) {
			if !strings.EqualFold(filepath.Ext(f), ".mcd") {
				continue
			}
			base := strings.TrimSuffix(f, filepath.Ext(f))
			if strings.HasPrefix(strings.ToLower(base), "shared_card") {
				shared = true
				continue
			}
			base = cardSuffix.ReplaceAllString(base, "")
			if !groups[strings.ToLower(base)] {
				groups[strings.ToLower(base)] = true
				order = append(order, base)
			}
		}
		for _, base := range order {
			out = append(out, EmuGame{Emu: "duckstation", Code: strings.ToLower(base), Name: RomTitle(base),
				Dir: filepath.Join(mc, base), Root: mc,
				Rules: []string{"<root>/" + esc(base) + ".mcd", "<root>/" + esc(base) + "_?.mcd"}})
		}
		if shared {
			out = append(out, EmuGame{Emu: "duckstation", Code: "shared", Dir: filepath.Join(mc, "shared_card"), Root: mc,
				Rules: []string{"<root>/shared_card*.mcd"}, Shared: true})
		}
	}
	return out
}

// romSaves son açılan ROM'ların yanındaki (ya da ayardaki kayıt klasöründeki) kayıt dosyaları (mGBA, melonDS).
func romSaves(emu string, roms []string, saveDir string, ext string) []EmuGame {
	var out []EmuGame
	seen := map[string]bool{}
	for _, rom := range roms {
		rom = filepath.FromSlash(rom)
		base := strings.TrimSuffix(filepath.Base(rom), filepath.Ext(rom))
		dir := saveDir
		if dir == "" {
			dir = filepath.Dir(rom)
		}
		if base == "" || seen[strings.ToLower(base)] || !isFileC(filepath.Join(dir, base+ext)) {
			continue
		}
		seen[strings.ToLower(base)] = true
		out = append(out, EmuGame{Emu: emu, Code: strings.ToLower(base), Name: RomTitle(base), Dir: filepath.Join(dir, base),
			Root: dir, Rules: []string{"<root>/" + esc(base) + ext}, Rom: rom})
	}
	return out
}

func scanMGBA(e EmuEnv) []EmuGame {
	cfgs := []string{join(e.AppData, "mGBA")}
	cfgs = append(cfgs, e.exeDirs("mgba")...)
	var out []EmuGame
	for _, c := range cfgs {
		cfg := filepath.Join(c, "config.ini")
		roms := iniValues(cfg, regexp.MustCompile(`^recent\.\d+$`))
		saveDir := ""
		if v := iniValues(cfg, regexp.MustCompile(`^savegamePath$`)); len(v) > 0 {
			saveDir = cfgPath(v[0], c)
		}
		out = append(out, romSaves("mgba", roms, saveDir, ".sav")...)
	}
	return out
}

var melonRecent = regexp.MustCompile(`(?i)^RecentROM(_\d+)?$`)

func scanMelonDS(e EmuEnv) []EmuGame {
	cfgs := []string{join(e.AppData, "melonDS")}
	cfgs = append(cfgs, e.exeDirs("melonds")...)
	var out []EmuGame
	for _, c := range cfgs {
		for _, name := range []string{"melonDS.toml", "melonDS.ini"} {
			cfg := filepath.Join(c, name)
			var roms []string
			for _, v := range iniValues(cfg, melonRecent) {
				if strings.HasPrefix(v, "[") { // toml dizisi
					for _, s := range jsonStr.FindAllStringSubmatch(v, -1) {
						roms = append(roms, jsonUnquote(s[1]))
					}
					continue
				}
				roms = append(roms, v)
			}
			saveDir := ""
			if v := iniValues(cfg, regexp.MustCompile(`(?i)^SaveFilePath$`)); len(v) > 0 {
				saveDir = cfgPath(v[0], c)
			}
			out = append(out, romSaves("melonds", roms, saveDir, ".sav")...)
		}
	}
	return out
}

func scanProject64(e EmuEnv) []EmuGame {
	exts := map[string]bool{".eep": true, ".sra": true, ".fla": true, ".mpk": true}
	var out []EmuGame
	for _, d := range e.exeDirs("project64") {
		out = append(out, fileGroups("project64", filepath.Join(d, "Save"), exts, 1)...)
	}
	return out
}

func scanPCSX2(e EmuEnv) []EmuGame {
	roots := []string{join(e.Documents, "PCSX2")}
	roots = append(roots, e.exeDirs("pcsx2")...)
	var out []EmuGame
	for _, r := range roots {
		mc := filepath.Join(r, "memcards")
		for _, ini := range []string{filepath.Join(r, "inis", "PCSX2.ini"), filepath.Join(r, "inis", "PCSX2_ui.ini")} {
			if v := iniValues(ini, regexp.MustCompile(`^MemoryCards$`)); len(v) > 0 {
				if p := cfgPath(v[0], r); isDirC(p) {
					mc = p
					break
				}
			}
		}
		if !isDirC(mc) || !hasFiles(mc) {
			continue
		}
		out = append(out, EmuGame{Emu: "pcsx2", Code: "memcards", Dir: mc, Root: mc, Rules: []string{"<base>"}, Shared: true})
	}
	return out
}

// ---------------------------------------------------------------- oynanıyor tespiti

// EmuTitleMatch emülatör penceresinin başlığı bu oyunu mu gösteriyor? Ad (harf/rakam olarak) ya da kod
// (seri no, TitleID) başlıkta geçerse evet. Çok kısa adlar ("Go") yanlış eşleşmesin diye sayılmaz.
func EmuTitleMatch(title, name, code string) bool {
	if title == "" {
		return false
	}
	if n := Norm(name); len([]rune(n)) >= 4 && strings.Contains(Norm(title), n) {
		return true
	}
	c := strings.ToUpper(strings.TrimSpace(code))
	if len(c) >= 6 && strings.Contains(strings.ToUpper(strings.ReplaceAll(title, "-", "")), strings.ReplaceAll(c, "-", "")) {
		return true
	}
	return false
}
