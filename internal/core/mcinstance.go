// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package core

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// mcinstance.go (1.2): Minecraft launcher'larının instance'ları (Prism, MultiMC, CurseForge, Modrinth App,
// ATLauncher, GDLauncher). Her instance ayrı bir oyun kartı olur; dünyaları .minecraft gibi <oyun klasörü>/saves
// altındadır. Burada sadece dosya okuma ve yol işleri var (Windows API yok), Linux'ta da test edilir.

// Launcher kimlikleri (Game.MCLauncher). "" = varsayılan .minecraft kartı.
const (
	MCPrism      = "prism"
	MCMultiMC    = "multimc"
	MCCurseForge = "curseforge"
	MCModrinth   = "modrinth"
	MCATLauncher = "atlauncher"
	MCGDLauncher = "gdlauncher"
	MCOther      = "other" // listede olmayan launcher: oyun açılınca --gameDir'den öğrenilir
)

// MCInstance bir launcher instance'ı.
type MCInstance struct {
	Launcher string // MCPrism…
	ID       string // instance klasörünün adı (Prism/MultiMC'de --launch ile verilen kimlik)
	Name     string // launcher'da görünen ad
	Root     string // instance klasörü
	GameDir  string // oyunun klasörü (--gameDir; saves burada)
	Played   bool   // en az bir kez oynanmış
}

// CardName kütüphanede görünen ad: "Minecraft · All the Mods 9".
func (m MCInstance) CardName() string { return "Minecraft · " + m.Name }

// CloudKey instance'ın Drive anahtarı: "mc:prism:all the mods 9". Başka bilgisayardaki aynı instance aynı
// anahtarla aynı klasörü bulur; aynı adlı iki instance farklı launcher'larda olsa da karışmaz.
func (m MCInstance) CloudKey() string {
	return "mc:" + m.Launcher + ":" + strings.ToLower(strings.TrimSpace(m.ID))
}

// InstancesDir instance'ın içinde durduğu klasör (aynı launcher'ın başka instance'ları da burada). Other'da "".
func (m MCInstance) InstancesDir() string {
	if m.Launcher == MCOther || m.Root == "" {
		return ""
	}
	return filepath.Dir(m.Root)
}

// MCLauncherTitle arayüzde gösterilen launcher adı.
func MCLauncherTitle(l string) string {
	switch l {
	case MCPrism:
		return "Prism"
	case MCMultiMC:
		return "MultiMC"
	case MCCurseForge:
		return "CurseForge"
	case MCModrinth:
		return "Modrinth"
	case MCATLauncher:
		return "ATLauncher"
	case MCGDLauncher:
		return "GDLauncher"
	}
	return ""
}

// ---------------------------------------------------------------- komut satırı

// mcEntryPoints Prism/MultiMC/PolyMC'nin Java başlatıcısı. Bunlar --gameDir vermez: oyunun parametrelerini
// stdin'den geçirir. Komut satırında sadece "-Djava.library.path=<instance>/natives" ve bu sınıf görünür.
var mcEntryPoints = []string{"org.prismlauncher.entrypoint", "org.multimc.entrypoint", "org.polymc.entrypoint"}

// MinecraftEntryPoint komut satırı Prism/MultiMC/PolyMC'nin açtığı bir oyun mu?
func MinecraftEntryPoint(cmdline string) bool {
	l := strings.ToLower(cmdline)
	for _, k := range mcEntryPoints {
		if strings.Contains(l, k) {
			return true
		}
	}
	return false
}

// MinecraftNativesRoot Prism/MultiMC komut satırındaki "-Djava.library.path=<instance>/natives" değerinden
// instance klasörünü çıkarır ("" = yok). Yol Windows'ta 8.3 kısa adla gelebilir; uzun ada çevirmek çağıranın işi.
func MinecraftNativesRoot(cmdline string) string {
	const key = "-djava.library.path="
	i := strings.Index(strings.ToLower(cmdline), key)
	if i < 0 {
		return ""
	}
	start := i + len(key)
	quoted := i > 0 && cmdline[i-1] == '"' // "-Djava.library.path=C:\a b\natives"
	rest := cmdline[start:]
	var v string
	switch {
	case strings.HasPrefix(rest, `"`):
		rest = rest[1:]
		if j := strings.IndexByte(rest, '"'); j >= 0 {
			v = rest[:j]
		}
	case quoted:
		if j := strings.IndexByte(rest, '"'); j >= 0 {
			v = rest[:j]
		}
	default:
		if j := strings.IndexAny(rest, " \t"); j >= 0 {
			rest = rest[:j]
		}
		v = rest
	}
	if k := strings.IndexByte(v, ';'); k >= 0 { // birden fazla yol: ilki instance'ınki
		v = v[:k]
	}
	v = strings.TrimRight(strings.TrimSpace(v), `\/`)
	j := strings.LastIndexAny(v, `\/`)
	if j <= 0 || !strings.EqualFold(v[j+1:], "natives") {
		return ""
	}
	return v[:j]
}

// ---------------------------------------------------------------- dosyalar

// ReadKV "anahtar=değer" satırlı bir dosyayı okur (Prism/MultiMC instance.cfg, prismlauncher.cfg). Bölüm başlıkları
// ([General]) atlanır. Değer tırnak içindeyse tırnaklar atılır.
func ReadKV(path string) map[string]string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '[' || line[0] == '#' || line[0] == ';' {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
			v = v[1 : len(v)-1]
		}
		if k = strings.TrimSpace(k); k != "" {
			out[k] = v
		}
	}
	return out
}

func mcIsDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func mcIsFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// MCPlayed oyun klasöründe bir kez oynandığını gösteren iz var mı: logs/latest.log ya da level.dat'lı bir dünya.
func MCPlayed(gameDir string) bool {
	if gameDir == "" {
		return false
	}
	if mcIsFile(filepath.Join(gameDir, "logs", "latest.log")) {
		return true
	}
	ents, _ := os.ReadDir(filepath.Join(gameDir, "saves"))
	for _, e := range ents {
		if e.IsDir() && mcIsFile(filepath.Join(gameDir, "saves", e.Name(), "level.dat")) {
			return true
		}
	}
	return false
}

// readJSON küçük bir JSON dosyasını okur.
func readJSON(path string, v any) bool {
	st, err := os.Stat(path)
	if err != nil || st.IsDir() || st.Size() > 32<<20 {
		return false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return json.Unmarshal(b, v) == nil
}

// playedAt bir tarih metni gerçekten oynanmış bir zamanı mı gösteriyor ("0001-01-01…" = hiç oynanmadı).
func playedAt(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	for _, f := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02T15:04:05.999999999"} {
		if t, err := time.Parse(f, s); err == nil {
			return t.Year() > 2000
		}
	}
	return false
}

// prismFamily Prism/MultiMC instance klasörünün hangi launcher'a ait olduğu.
func prismFamily(root string) string {
	data := filepath.Dir(filepath.Dir(root)) // <veri>/instances/<instance>
	switch {
	case mcIsFile(filepath.Join(data, "multimc.cfg")) || mcIsFile(filepath.Join(data, "MultiMC.exe")):
		return MCMultiMC
	case mcIsFile(filepath.Join(data, "prismlauncher.cfg")) || mcIsFile(filepath.Join(data, "prismlauncher.exe")):
		return MCPrism
	case strings.Contains(WinKey(root), "multimc"):
		return MCMultiMC
	}
	return MCPrism // PolyMC ve özel InstanceDir'li Prism da buraya düşer
}

// ReadMCInstance tek bir instance klasörünü okur. ok=false: bu launcher'ın instance'ı gibi görünmüyor.
func ReadMCInstance(launcher, root string) (MCInstance, bool) {
	root = filepath.Clean(root)
	m := MCInstance{Launcher: launcher, ID: filepath.Base(root), Name: filepath.Base(root), Root: root, GameDir: root}
	if b := m.ID; b == "" || b[0] == '.' || b[0] == '_' || !mcIsDir(root) { // Prism'in _MMC_TEMP, .tmp klasörleri
		return m, false
	}
	switch launcher {
	case MCPrism, MCMultiMC:
		cfg := ReadKV(filepath.Join(root, "instance.cfg"))
		if cfg == nil {
			return m, false
		}
		if n := strings.TrimSpace(cfg["name"]); n != "" {
			m.Name = n
		}
		m.GameDir = filepath.Join(root, "minecraft")
		if d := filepath.Join(root, ".minecraft"); mcIsDir(d) {
			m.GameDir = d
		}
		if n, _ := strconv.ParseInt(cfg["lastLaunchTime"], 10, 64); n > 0 {
			m.Played = true
		}
		if n, _ := strconv.ParseInt(cfg["totalTimePlayed"], 10, 64); n > 0 {
			m.Played = true
		}
	case MCCurseForge:
		var j struct {
			Name       string `json:"name"`
			LastPlayed string `json:"lastPlayed"`
		}
		if !readJSON(filepath.Join(root, "minecraftinstance.json"), &j) {
			return m, false
		}
		if n := strings.TrimSpace(j.Name); n != "" {
			m.Name = n
		}
		m.Played = playedAt(j.LastPlayed)
	case MCModrinth:
		var j struct { // eski Modrinth App (theseus) profile.json; yenisi veritabanında tutar, klasör adı kalır
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
		}
		if readJSON(filepath.Join(root, "profile.json"), &j) && strings.TrimSpace(j.Metadata.Name) != "" {
			m.Name = strings.TrimSpace(j.Metadata.Name)
		}
	case MCATLauncher:
		var j struct {
			Launcher struct {
				Name string `json:"name"`
			} `json:"launcher"`
		}
		if readJSON(filepath.Join(root, "instance.json"), &j) && strings.TrimSpace(j.Launcher.Name) != "" {
			m.Name = strings.TrimSpace(j.Launcher.Name)
		}
	case MCGDLauncher:
		if d := filepath.Join(root, "instance"); mcIsDir(d) { // GDLauncher Carbon: <instance>/instance
			m.GameDir = d
		}
		var j struct {
			Name string `json:"name"`
		}
		for _, f := range []string{"instance.json", ".instance.json", "config.json"} {
			if readJSON(filepath.Join(root, f), &j) && strings.TrimSpace(j.Name) != "" {
				m.Name = strings.TrimSpace(j.Name)
				break
			}
		}
	default:
		return m, false
	}
	if !m.Played {
		m.Played = MCPlayed(m.GameDir)
	}
	return m, true
}

// ScanMCInstances bir launcher'ın instances klasöründeki instance'lar (ada göre sıralı).
func ScanMCInstances(launcher, dir string) []MCInstance {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []MCInstance
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		if m, ok := ReadMCInstance(launcher, filepath.Join(dir, e.Name())); ok {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// MCInstanceAt oyun açıkken görülen bir oyun klasörünün (--gameDir ya da Prism'de natives'ten bulunan klasör)
// hangi launcher'ın hangi instance'ı olduğunu bulur. Tanınmayan klasör MCOther olarak döner; adı klasörden gelir.
func MCInstanceAt(gameDir string) MCInstance {
	gameDir = filepath.Clean(gameDir)
	base := strings.ToLower(filepath.Base(gameDir))
	parent := filepath.Dir(gameDir)
	k := WinKey(gameDir)
	try := func(l, root string) (MCInstance, bool) {
		m, ok := ReadMCInstance(l, root)
		if ok && WinKey(m.GameDir) != k { // oyun klasörü bu instance'ınki değil
			m.GameDir = gameDir
		}
		return m, ok
	}
	if base == ".minecraft" || base == "minecraft" {
		if mcIsFile(filepath.Join(parent, "instance.cfg")) {
			if m, ok := try(prismFamily(parent), parent); ok {
				return m
			}
		}
	}
	if mcIsFile(filepath.Join(gameDir, "minecraftinstance.json")) || strings.Contains(k, `\curseforge\minecraft\instances\`) {
		if m, ok := try(MCCurseForge, gameDir); ok {
			return m
		}
	}
	if strings.Contains(k, `\modrinthapp\profiles\`) || strings.Contains(k, `\com.modrinth.theseus\profiles\`) {
		if m, ok := try(MCModrinth, gameDir); ok {
			return m
		}
	}
	if strings.Contains(k, `\atlauncher\instances\`) {
		if m, ok := try(MCATLauncher, gameDir); ok {
			return m
		}
	}
	if strings.Contains(k, "gdlauncher") {
		root := gameDir
		if base == "instance" {
			root = parent
		}
		if m, ok := try(MCGDLauncher, root); ok {
			return m
		}
	}
	name := filepath.Base(gameDir)
	if base == ".minecraft" || base == "minecraft" {
		if p := filepath.Base(parent); p != "" && p != "." && p != string(filepath.Separator) {
			name = p
		}
	}
	return MCInstance{Launcher: MCOther, ID: name, Name: name, Root: gameDir, GameDir: gameDir, Played: true}
}

// ---------------------------------------------------------------- bilinen yerler ve başlatma

// MCRoot bir launcher'ın instances klasörü.
type MCRoot struct {
	Launcher, Dir string
}

// PrismInstanceDir Prism'in instances klasörü: prismlauncher.cfg'deki InstanceDir (göreli ise veri klasörüne göre).
func PrismInstanceDir(dataDir string) string {
	d := strings.TrimSpace(ReadKV(filepath.Join(dataDir, "prismlauncher.cfg"))["InstanceDir"])
	if d == "" {
		d = "instances"
	}
	d = filepath.FromSlash(d)
	if !filepath.IsAbs(d) && !(len(d) >= 2 && d[1] == ':') {
		d = filepath.Join(dataDir, d)
	}
	return filepath.Clean(d)
}

// MCKnownRoots launcher'ların varsayılan instance klasörleri. env: os.Getenv (testte sahte).
func MCKnownRoots(env func(string) string) []MCRoot {
	var out []MCRoot
	add := func(l string, parts ...string) {
		if parts[0] == "" {
			return
		}
		out = append(out, MCRoot{l, filepath.Join(parts...)})
	}
	if ad := env("APPDATA"); ad != "" {
		out = append(out, MCRoot{MCPrism, PrismInstanceDir(filepath.Join(ad, "PrismLauncher"))})
	}
	add(MCCurseForge, env("USERPROFILE"), "curseforge", "minecraft", "Instances")
	add(MCModrinth, env("APPDATA"), "ModrinthApp", "profiles")
	add(MCModrinth, env("APPDATA"), "com.modrinth.theseus", "profiles")
	add(MCATLauncher, env("APPDATA"), "ATLauncher", "instances")
	add(MCGDLauncher, env("APPDATA"), "gdlauncher_next", "instances")
	add(MCGDLauncher, env("APPDATA"), "gdlauncher_carbon", "data", "instances")
	return out
}

// MCLauncherExes launcher'ın olası exe yerleri (ilk var olan kullanılır).
func MCLauncherExes(m MCInstance, env func(string) string) []string {
	var out []string
	add := func(parts ...string) {
		if parts[0] != "" {
			out = append(out, filepath.Join(parts...))
		}
	}
	data := ""
	if d := m.InstancesDir(); d != "" {
		data = filepath.Dir(d)
	}
	local, pf, pf86, ad := env("LOCALAPPDATA"), env("ProgramFiles"), env("ProgramFiles(x86)"), env("APPDATA")
	switch m.Launcher {
	case MCPrism:
		if data != "" && strings.Contains(WinKey(data), "polymc") { // PolyMC: Prism'in exe'si bu instance'ı tanımaz
			add(data, "polymc.exe")
			add(local, "Programs", "PolyMC", "polymc.exe")
			break
		}
		add(data, "prismlauncher.exe") // taşınabilir kurulum
		add(local, "Programs", "PrismLauncher", "prismlauncher.exe")
		add(pf, "PrismLauncher", "prismlauncher.exe")
		add(pf86, "PrismLauncher", "prismlauncher.exe")
	case MCMultiMC:
		add(data, "MultiMC.exe")
	case MCCurseForge:
		add(local, "Programs", "CurseForge Windows", "CurseForge.exe")
		add(pf, "CurseForge Windows", "CurseForge.exe")
		add(pf86, "CurseForge Windows", "CurseForge.exe")
	case MCModrinth:
		add(local, "Modrinth App", "Modrinth App.exe")
		add(local, "Programs", "Modrinth App", "Modrinth App.exe")
		add(pf, "Modrinth App", "Modrinth App.exe")
	case MCATLauncher:
		add(data, "ATLauncher.exe")
		add(ad, "ATLauncher", "ATLauncher.exe")
	case MCGDLauncher:
		add(local, "Programs", "gdlauncher", "GDLauncher.exe")
		add(local, "Programs", "GDLauncher Carbon", "GDLauncher Carbon.exe")
		add(local, "Programs", "gdlauncher-carbon", "GDLauncher Carbon.exe")
	}
	return out
}

// MCLaunchArgs Oyna düğmesinin launcher'a verdiği argümanlar: Prism ve MultiMC doğrudan instance'ı açar.
func MCLaunchArgs(m MCInstance) string {
	id := strings.ReplaceAll(m.ID, `"`, "")
	switch m.Launcher {
	case MCPrism:
		return `--launch "` + id + `"`
	case MCMultiMC:
		return `-l "` + id + `"`
	}
	return ""
}
