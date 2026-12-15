// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package main

import (
	"bufio"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"

	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"saveharbor/internal/core"
	"saveharbor/internal/i18n"
	"saveharbor/internal/winx"
)

// candidate taramada bulunan olası oyun.
type candidate struct {
	Dir, Name, NameSource, Exe, Args, Source string
	GogID                                    int64
	SteamAppID                               int
	Store, StoreID, StoreRoot, StoreUser     string
	LaunchURI, PlaySource                    string
	MCLauncher, MCInstance, CloudKey         string   // 1.2: Minecraft instance'ı (bkz. Game)
	Emu, EmuCode                             string   // 1.3: emülatör oyunu (bkz. Game, emulators.go)
	EmuRules                                 []string // emülatör oyununun kayıt kuralları
	EmuShared, EmuNoAuto                     bool
}

func gameID(dir string) string {
	s := sha1.Sum([]byte(strings.ToLower(filepath.Clean(dir))))
	return "g" + hex.EncodeToString(s[:])[:12]
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// ---------------------------------------------------------------- dışlananlar (Steam, Epic vb.)

type exclusions struct {
	prefixes []string
	keywords []string
}

var vdfPathRe = regexp.MustCompile(`"path"\s+"([^"]+)"`)

func buildExclusions() *exclusions {
	ex := &exclusions{keywords: []string{
		`\steamapps\`, `\epic games\`, `\ubisoft game launcher\`, // bunlar kendi tespitleriyle bulunur
		`\windowsapps\`, `\xboxgames\`, `\battle.net\`, `\riot client\`, `\common files\`,
		`\windows\`, `\microsoft\`, `\package cache\`, `\saveharbor\`,
	}}
	steam := winx.RegString(winx.HKCU, `Software\Valve\Steam`, "SteamPath", 0)
	if steam == "" {
		steam = winx.RegString(winx.HKLM, `SOFTWARE\Valve\Steam`, "InstallPath", winx.KEY_WOW64_32KEY)
	}
	if steam != "" {
		steam = filepath.Clean(filepath.FromSlash(steam))
		ex.add(steam)
		for _, f := range []string{filepath.Join(steam, "steamapps", "libraryfolders.vdf"), filepath.Join(steam, "config", "libraryfolders.vdf")} {
			if b, err := os.ReadFile(f); err == nil {
				for _, m := range vdfPathRe.FindAllStringSubmatch(string(b), -1) {
					p := strings.ReplaceAll(m[1], `\\`, `\`)
					ex.add(filepath.Join(p, "steamapps"))
				}
			}
		}
	}
	if pd := os.Getenv("ProgramData"); pd != "" {
		items, _ := filepath.Glob(filepath.Join(pd, "Epic", "EpicGamesLauncher", "Data", "Manifests", "*.item"))
		for _, it := range items {
			var m struct {
				InstallLocation string `json:"InstallLocation"`
			}
			if b, err := os.ReadFile(it); err == nil && json.Unmarshal(b, &m) == nil && m.InstallLocation != "" {
				ex.add(m.InstallLocation)
			}
		}
	}
	return ex
}

func (ex *exclusions) add(p string) {
	ex.prefixes = append(ex.prefixes, strings.ToLower(strings.TrimRight(filepath.Clean(p), `\/`))+`\`)
}

func (ex *exclusions) excluded(dir string) bool {
	l := strings.ToLower(strings.TrimRight(filepath.Clean(dir), `\/`)) + `\`
	// 1.0.1: "C:\Program Files\Microsoft Office", "...\Microsoft OneDrive" gibi "Microsoft …" klasörleri de
	// (eskiden yalnızca tam adı "Microsoft" olan klasör dışlanıyordu).
	// "Microsoft Games" / "Microsoft Studios" (kutulu Age of Empires, Flight Simulator X…) dışlanmaz.
	if strings.Contains(l, `\microsoft `) && !strings.Contains(l, `\microsoft games\`) &&
		!strings.Contains(l, `\microsoft studios\`) && !strings.Contains(l, `flight simulator`) {
		return true
	}
	for _, p := range ex.prefixes {
		if strings.HasPrefix(l, p) {
			return true
		}
	}
	for _, k := range ex.keywords {
		if strings.Contains(l, k) {
			return true
		}
	}
	return false
}

// nonGameName ad oyun olmayan bilinen bir programı mı gösteriyor? Liste: internal/core/nongame.go (1.0.1).
func nonGameName(name string) bool { return core.NonGameName(name) }

// ---------------------------------------------------------------- "bu klasör oyun mu?"

var gameDLLs = map[string]int{
	"unityplayer.dll": 60, "steam_api64.dll": 40, "steam_api.dll": 40, "bink2w64.dll": 45, "binkw32.dll": 45,
	"binkw64.dll": 45, "galaxy64.dll": 50, "galaxy.dll": 50, "eossdk-win64-shipping.dll": 40, "nvngx_dlss.dll": 40,
	"discord_game_sdk.dll": 30, "fmod.dll": 35, "fmodstudio.dll": 40, "fmod64.dll": 35, "fmodex64.dll": 35,
	"physx3_x64.dll": 35, "physxdevice64.dll": 30, "sdl2.dll": 25, "openal32.dll": 15, "xinput1_3.dll": 10,
	"amd_fidelityfx_dx12.dll": 30, "libxess.dll": 30, "gameassembly.dll": 55, "renpy.exe": 60,
	"data.win": 50, "game.rgss3a": 60, "game.rgssad": 60, "nw.dll": 10,
}

var gameExts = map[string]int{
	".pak": 40, ".pck": 45, ".bsa": 40, ".ba2": 40, ".rpa": 50, ".forge": 40, ".archive": 40, ".big": 30,
	".wad": 25, ".vpk": 35, ".assets": 45, ".ucas": 40, ".utoc": 40, ".bundle": 15, ".gcf": 20,
}

// gameScore klasörün oyun olma ihtimali (>=40 oyun sayılır).
// Chromium/Electron tabanlı uygulamaların (Brave, Obsidian, Discord, SteelSeries GG…) izleri.
// Bu uygulamalardaki .pak dosyaları oyun dosyasıyla karışıyordu.
var chromiumMarkers = map[string]bool{
	"resources.pak": true, "chrome_100_percent.pak": true, "chrome_200_percent.pak": true, "icudtl.dat": true,
	"v8_context_snapshot.bin": true, "snapshot_blob.bin": true, "app.asar": true, "chrome.dll": true,
}

// gameScore klasörün oyun olma ihtimali (>=40 oyun sayılır).
func gameScore(dir string) int {
	s, _ := analyzeDir(dir)
	return s
}

// analyzeDir puanı ve klasörün bir Chromium/Electron uygulaması olup olmadığını döndürür.
// Güçlü bir oyun motoru izi (Unity, Unreal, GOG, Ren'Py…) varsa Chromium dosyaları önemsenmez
// (bazı oyunlar oyun içi tarayıcı için Chromium taşır).
func analyzeDir(dir string) (score int, chromiumApp bool) {
	count := 0
	strong, chromium := false, false
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		count++
		if count > 6000 {
			return filepath.SkipAll
		}
		rel, _ := filepath.Rel(dir, p)
		depth := strings.Count(rel, string(filepath.Separator))
		name := strings.ToLower(d.Name())
		if d.IsDir() {
			if p == dir {
				return nil
			}
			if depth > 3 {
				return filepath.SkipDir
			}
			// Unity veri klasörü: içine girmeden tanı (binlerce dosya taramayı tıkamasın)
			if strings.HasSuffix(name, "_data") {
				for _, f := range []string{"globalgamemanagers", "data.unity3d", "resources.assets", "sharedassets0.assets", "mainData"} {
					if isFile(filepath.Join(p, f)) {
						score += 60
						strong = true
						break
					}
				}
				if isDir(filepath.Join(p, "Managed")) || isDir(filepath.Join(p, "il2cpp_data")) {
					score += 60
					strong = true
				}
				return filepath.SkipDir
			}
			if name == "monobleedingedge" || name == "renpy" || name == "binaries" && isDir(filepath.Join(p, "Win64")) {
				score += 40
				strong = true
				return filepath.SkipDir
			}
			if name == "paks" && strings.Contains(strings.ToLower(rel), "content") {
				score += 50
				strong = true
				return filepath.SkipDir
			}
			return nil
		}
		if chromiumMarkers[name] {
			if depth <= 2 {
				chromium = true
			}
			return nil
		}
		if strings.HasPrefix(name, "goggame-") && strings.HasSuffix(name, ".info") {
			score += 100
			strong = true
		}
		if v, ok := gameDLLs[name]; ok {
			score += v
			if v >= 50 {
				strong = true
			}
		}
		if v, ok := gameExts[filepath.Ext(name)]; ok {
			score += v
			if v >= 45 {
				strong = true
			}
		}
		return nil
	})
	if chromium && !strong {
		return 0, true
	}
	return score, false
}

// ---------------------------------------------------------------- dosyalardan kimlik

type gogInfo struct {
	GameID     string `json:"gameId"`
	RootGameID string `json:"rootGameId"`
	Name       string `json:"name"`
	PlayTasks  []struct {
		Category  string `json:"category"`
		IsPrimary bool   `json:"isPrimary"`
		Path      string `json:"path"`
		Arguments string `json:"arguments"`
		Type      string `json:"type"`
	} `json:"playTasks"`
}

type dirInfo struct {
	Name, NameSource, Exe, Args string
	GogID                       int64
	SteamAppID                  int
}

func inspectDir(dir string) dirInfo {
	var di dirInfo
	infos, _ := filepath.Glob(filepath.Join(dir, "goggame-*.info"))
	for _, f := range infos {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var gi gogInfo
		if json.Unmarshal(b, &gi) != nil {
			continue
		}
		if gi.RootGameID != "" && gi.RootGameID != gi.GameID && di.GogID != 0 {
			continue // DLC
		}
		di.GogID, _ = strconv.ParseInt(gi.GameID, 10, 64)
		if gi.Name != "" {
			di.Name, di.NameSource = gi.Name, "gog"
		}
		for _, t := range gi.PlayTasks {
			if t.IsPrimary && (t.Type == "" || t.Type == "FileTask") && t.Path != "" {
				di.Exe = filepath.Join(dir, filepath.FromSlash(strings.ReplaceAll(t.Path, `\`, "/")))
				di.Args = t.Arguments
			}
		}
		if gi.RootGameID == "" || gi.RootGameID == gi.GameID {
			break
		}
	}
	for _, f := range []string{"steam_appid.txt", filepath.Join("bin", "x64", "steam_appid.txt")} {
		if b, err := os.ReadFile(filepath.Join(dir, f)); err == nil {
			if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && n > 0 {
				di.SteamAppID = n
				break
			}
		}
	}
	if di.Name == "" {
		if dataDirs, _ := filepath.Glob(filepath.Join(dir, "*_Data", "app.info")); len(dataDirs) > 0 {
			if f, err := os.Open(dataDirs[0]); err == nil {
				sc := bufio.NewScanner(f)
				var lines []string
				for sc.Scan() && len(lines) < 2 {
					lines = append(lines, strings.TrimSpace(sc.Text()))
				}
				f.Close()
				if len(lines) == 2 && lines[1] != "" {
					di.Name, di.NameSource = lines[1], "unity"
				}
			}
		}
	}
	if di.Exe == "" || !isFile(di.Exe) {
		di.Exe = pickExe(dir)
	}
	if di.Name == "" {
		di.Name, di.NameSource = prettyFolder(filepath.Base(dir)), "folder"
	}
	return di
}

var badExe = regexp.MustCompile(`(?i)^(unins|setup|install|vc_?redist|vcredist|dxsetup|dxwebsetup|ue4prereq|uninstall|crash|unitycrashhandler|easyanticheat|battleye|be_service|dotnet|python|7z|notification_helper|cefsharp|zfgamebrowser|quicksfv|redist)|crash|report|redist|updater|uninst`)
var skipDirs = map[string]bool{"redist": true, "_commonredist": true, "directx": true, "vcredist": true, "support": true,
	"__installer": true, "installer": true, "dotnet": true, "_redist": true, "prereqs": true, "thirdparty": true,
	"easyanticheat": true, "battleye": true, "crashreportclient": true, "redistributables": true, "commonredist": true}

func pickExe(dir string) string {
	type cand struct {
		path  string
		score float64
	}
	folder := core.Norm(filepath.Base(dir))
	var best cand
	count := 0
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		count++
		if count > 5000 {
			return filepath.SkipAll
		}
		rel, _ := filepath.Rel(dir, p)
		depth := strings.Count(rel, string(filepath.Separator))
		name := strings.ToLower(d.Name())
		if d.IsDir() {
			if depth > 3 || (p != dir && skipDirs[name]) || strings.HasPrefix(name, "_saveharbor") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".exe") {
			return nil
		}
		base := strings.TrimSuffix(name, ".exe")
		if badExe.MatchString(base) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		s := 30 - float64(depth)*8
		s += math.Min(20, math.Log2(float64(info.Size())/65536+1)*2.5)
		nb := core.Norm(base)
		if nb != "" && folder != "" && (strings.Contains(folder, nb) || strings.Contains(nb, folder)) {
			s += 30
		}
		if strings.Contains(base, "launcher") || strings.Contains(base, "config") || strings.Contains(base, "settings") {
			s -= 15
		}
		if strings.Contains(base, "-shipping") || strings.Contains(base, "server") || strings.Contains(base, "editor") {
			s -= 12
		}
		if strings.Contains(strings.ToLower(rel), "engine"+string(filepath.Separator)) {
			s -= 25
		}
		if s > best.score || best.path == "" {
			best = cand{p, s}
		}
		return nil
	})
	return best.path
}

var camelRe = regexp.MustCompile(`([a-z])([A-Z])`)

func prettyFolder(s string) string {
	s = strings.NewReplacer("_", " ", ".", " ").Replace(s)
	if !strings.Contains(s, " ") {
		s = camelRe.ReplaceAllString(s, "$1 $2")
	}
	return strings.Join(strings.Fields(s), " ")
}

// rootFromExe bir exe'den oyunun kök klasörünü tahmin eder (bin\x64 gibi alt klasörlerden yukarı çıkar).
func rootFromExe(exe string) string {
	dir := filepath.Dir(exe)
	sub := map[string]bool{"bin": true, "x64": true, "x86": true, "win64": true, "win32": true, "binaries": true,
		"binaries_x64": true, "release": true, "shipping": true, "game": true, "bin64": true, "bin32": true}
	for i := 0; i < 3; i++ {
		if m, _ := filepath.Glob(filepath.Join(dir, "goggame-*.info")); len(m) > 0 {
			return dir
		}
		if !sub[strings.ToLower(filepath.Base(dir))] {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return dir
}

// ---------------------------------------------------------------- kaynaklar

func gogRegistry(ex *exclusions) []candidate {
	var out []candidate
	for _, view := range []uint32{winx.KEY_WOW64_32KEY, winx.KEY_WOW64_64KEY} {
		base := `SOFTWARE\GOG.com\Games`
		for _, k := range winx.RegSubkeys(winx.HKLM, base, view) {
			p := base + `\` + k
			dir := winx.RegString(winx.HKLM, p, "path", view)
			if dir == "" || !isDir(dir) || ex.excluded(dir) {
				continue
			}
			c := candidate{Dir: filepath.Clean(dir), Source: "gog", NameSource: "gog", Store: "gog"}
			c.Name = winx.RegString(winx.HKLM, p, "gameName", view)
			c.Exe = winx.RegString(winx.HKLM, p, "exe", view)
			c.Args = winx.RegString(winx.HKLM, p, "launchParam", view)
			c.GogID, _ = strconv.ParseInt(winx.RegString(winx.HKLM, p, "gameID", view), 10, 64)
			out = append(out, c)
		}
	}
	return out
}

func cleanRegPath(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndex(s, ","); i > 0 && !strings.Contains(s[i:], `\`) {
		s = s[:i]
	}
	s = strings.Trim(s, `"`)
	return strings.TrimRight(s, `\`)
}

func uninstallRegistry(ex *exclusions) []candidate {
	var out []candidate
	path := `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`
	type src struct {
		cu   bool
		view uint32
	}
	for _, s := range []src{{false, winx.KEY_WOW64_64KEY}, {false, winx.KEY_WOW64_32KEY}, {true, 0}} {
		h := winx.HKLM
		if s.cu {
			h = winx.HKCU
		}
		for _, k := range winx.RegSubkeys(h, path, s.view) {
			p := path + `\` + k
			name := core.CleanGameName(winx.RegString(h, p, "DisplayName", s.view)) // "X Türkçe Yama 1.0" -> "X"
			if name == "" || strings.HasPrefix(k, "Steam App ") || strings.HasPrefix(k, "Uplay Install ") || nonGameName(name) {
				continue
			}
			if v, ok := winx.RegDWORD(h, p, "SystemComponent", s.view); ok && v == 1 {
				continue
			}
			if winx.RegString(h, p, "ParentKeyName", s.view) != "" {
				continue
			}
			// Adobe, Autodesk, Blender… (0.9.1): yayıncıdan ya da addan tanınan yaratıcı yazılımlar oyun değildir.
			if core.CreativeApp(name, winx.RegString(h, p, "Publisher", s.view)) {
				continue
			}
			loc := cleanRegPath(winx.RegString(h, p, "InstallLocation", s.view))
			icon := cleanRegPath(winx.RegString(h, p, "DisplayIcon", s.view))
			if loc == "" && strings.HasSuffix(strings.ToLower(icon), ".exe") {
				loc = filepath.Dir(icon)
			}
			if loc == "" || !isDir(loc) || ex.excluded(loc) {
				continue
			}
			loc = filepath.Clean(loc)
			if genericParent(loc) {
				if loc = realGameDir(loc, icon, name); loc == "" || ex.excluded(loc) {
					continue
				}
			}
			pub := strings.ToLower(winx.RegString(h, p, "Publisher", s.view))
			// 1.0.1: Microsoft, NVIDIA, Google… yayıncılı programlar ancak klasörde güçlü bir oyun izi varsa
			// (eski kutulu Microsoft oyunları gibi) aday olur. "Microsoft 365", "OneDrive" vb. böyle elenir.
			if core.NonGamePublisher(pub) && gameScore(loc) < 80 {
				continue
			}
			uninst := winx.RegString(h, p, "UninstallString", s.view)
			c := candidate{Dir: loc, Name: name, NameSource: "registry", Source: "registry"}
			switch {
			case strings.Contains(pub, "gog"):
				c.Store, c.Source = "gog", "gog"
			case strings.Contains(pub, "electronic arts") || isFile(filepath.Join(loc, "__Installer", "installerdata.xml")):
				c.Store = "ea"
			case strings.Contains(pub, "blizzard"):
				c.Store = "battlenet"
			case strings.Contains(strings.ToLower(uninst), "riotclientservices.exe") && strings.Contains(uninst, "--uninstall-product="):
				// Riot oyunları Riot Client üzerinden açılır
				prod := uninst[strings.Index(uninst, "--uninstall-product=")+len("--uninstall-product="):]
				if i := strings.IndexAny(prod, " \""); i >= 0 {
					prod = prod[:i]
				}
				client := cleanRegPath(strings.TrimSpace(uninst[:strings.Index(strings.ToLower(uninst), "riotclientservices.exe")+len("riotclientservices.exe")]))
				c.Store, c.StoreID, c.Exe, c.Args = "riot", prod, client, "--launch-product="+prod+" --launch-patchline=live"
			}
			if c.Store == "" && gameScore(loc) < 40 {
				// Kayıt "launcher" gibi bir alt klasörü gösteriyor olabilir: oyun bir üst klasörde mi?
				parent := filepath.Dir(loc)
				if genericParent(parent) || gameScore(parent) < 40 {
					continue
				}
				c.Dir, loc = parent, parent
			}
			if c.Exe == "" && strings.HasSuffix(strings.ToLower(icon), ".exe") && isFile(icon) && !badExe.MatchString(strings.ToLower(strings.TrimSuffix(filepath.Base(icon), filepath.Ext(icon)))) &&
				strings.HasPrefix(strings.ToLower(icon), strings.ToLower(loc)) {
				c.Exe = icon
			}
			out = append(out, c)
		}
	}
	return out
}

func defaultLibraryFolders() []string {
	var out []string
	for _, d := range []string{"C", "D", "E", "F", "G"} {
		for _, n := range []string{"GOG Games", "Games", "Oyunlar", `Program Files (x86)\GOG Galaxy\Games`, `Program Files\GOG Galaxy\Games`} {
			p := d + `:\` + n
			if isDir(p) {
				out = append(out, p)
			}
		}
	}
	return out
}

func folderCandidates(folders []string, ex *exclusions, known []candidate) []candidate {
	var out []candidate
	isParent := func(p string) bool {
		lp := strings.ToLower(filepath.Clean(p)) + `\`
		for _, k := range known {
			if strings.HasPrefix(strings.ToLower(filepath.Clean(k.Dir))+`\`, lp) {
				return true
			}
		}
		return false
	}
	storeRoots := map[string]bool{"steamlibrary": true, "steam": true, "epic games": true, "xboxgames": true, "ea games": true,
		"ubisoft game launcher": true, "ubisoft": true, "riot games": true, "origin games": true, "battle.net": true}
	for _, f := range folders {
		entries, err := os.ReadDir(f)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			p := filepath.Join(f, e.Name())
			if storeRoots[strings.ToLower(e.Name())] || isDir(filepath.Join(p, "steamapps")) || isParent(p) || ex.excluded(p) || gameScore(p) < 40 {
				continue
			}
			out = append(out, candidate{Dir: p, Source: "folder"})
		}
	}
	return out
}

// ---------------------------------------------------------------- tarama

func (a *App) scan() {
	a.mu.Lock()
	if a.scanning {
		a.mu.Unlock()
		return
	}
	a.scanning = true
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.scanning = false
		a.touch()
		a.mu.Unlock()
	}()

	start := time.Now()
	ex := buildExclusions()
	set := a.settings()
	if !set.manualLibrary() {
		// Otomatik kütüphane: kenara alınmış oyunlar varsa geri gelsin (0.9.5).
		a.mu.Lock()
		a.unshelveAllLocked()
		a.mu.Unlock()
	}
	folders := append(defaultLibraryFolders(), set.LibraryFolders...)
	var cands []candidate
	cands = append(cands, steamGames()...)
	cands = append(cands, epicGames()...)
	cands = append(cands, gogRegistry(ex)...)
	cands = append(cands, ubisoftGames()...)
	cands = append(cands, xboxGames()...)
	cands = append(cands, minecraftGames()...)
	cands = append(cands, a.mcInstanceCandidates()...) // 1.2: Prism, CurseForge… instance'ları
	cands = append(cands, uninstallRegistry(ex)...)
	cands = append(cands, folderCandidates(folders, ex, cands)...)
	cands = append(cands, a.emuCandidates(cands)...) // 1.3: Eden, RPCS3, RetroArch… içindeki oyunlar

	ignored := map[string]bool{}
	for _, d := range set.Ignored {
		ignored[strings.ToLower(filepath.Clean(d))] = true
	}

	// Genel klasörler (sürücü kökü, Program Files…) ve başka oyunları içine alan "kapsayıcı" klasörler
	// oyun sayılmaz: içlerinde çalışan her program o oyun oynanıyor sanılıyordu.
	// Kapsayıcı: içinde bir servis oyunu (Steam, Epic…) ya da en az iki ayrı oyun klasörü olan klasör.
	// (Tek bir iç klasör yetmez: kullanıcı oyunun alt klasöründen elle exe eklemiş olabilir.)
	type knownDir struct {
		dir   string
		store bool
	}
	var known []knownDir
	for _, c := range cands {
		if c.Source != "emulator" { // emülatör kartlarının klasörü kayıt klasörü (ya da sadece kimlik)
			known = append(known, knownDir{c.Dir, c.Store != ""})
		}
	}
	// Kullanıcının Minecraft'ı başka klasörde (TLauncher'ın özel klasörü) zaten kütüphanede: boş .minecraft eklenmesin.
	// 1.2: instance kartları bu kurala girmez; instance'lar ve .minecraft yan yana durur.
	a.mu.Lock()
	if a.migrateMCLocked() { // 1.2: 1.1.1'de "Minecraft" adıyla eklenmiş instance kartı
		defer a.save()
	}
	otherMC := a.plainMCLocked()
	for _, g := range a.data.Games {
		if !g.Missing && g.Source != "minecraft" && g.Source != "emulator" {
			known = append(known, knownDir{g.InstallDir, g.Store != ""})
		}
	}
	a.mu.Unlock()
	container := func(dir string) bool {
		inner := map[string]bool{}
		for _, k := range known {
			if core.InsideDir(dir, k.dir) {
				if k.store {
					return true
				}
				inner[core.WinKey(k.dir)] = true
			}
		}
		return len(inner) >= 2
	}

	seen := map[string]bool{}
	var added, back, rematch []string
	manual := set.manualLibrary()
	found := map[string]candidate{} // elle kütüphane (0.9.3): eklenmeyi bekleyen oyunlar
	for _, c := range cands {
		key := strings.ToLower(filepath.Clean(c.Dir))
		if seen[key] || ignored[key] {
			continue
		}
		if c.Source != "emulator" && candidateNonGame(c) { // 1.0.1: oyun olmayan bilinen programlar (core/nongame.go)
			if g, has := a.game(gameID(c.Dir)); !has || !userVouched(g) {
				continue
			}
		}
		if c.Source != "emulator" && isCreative(c.Name, c.Dir) { // Adobe, Blender, CAD… (0.9.1)
			// 0.9.2: kullanıcı geri getirdiyse (Keep) kayıt güncellenmeye devam etsin
			if g, has := a.game(gameID(c.Dir)); !has || !g.Keep {
				continue
			}
		}
		if c.Source != "minecraft" && c.Source != "emulator" && (genericParent(c.Dir) || (c.Store == "" && container(c.Dir))) {
			continue
		}
		if c.Source == "minecraft" && c.MCLauncher == "" && otherMC {
			if _, has := a.game(gameID(c.Dir)); !has {
				continue
			}
		}
		seen[key] = true
		id := gameID(c.Dir)
		a.mu.Lock()
		g, exists := a.data.Games[id]
		if exists {
			if g.Missing {
				g.Missing = false
				back = append(back, id)
				a.touch()
			}
			if c.Source == "minecraft" && (c.Exe != "" || c.LaunchURI != "") && (g.Exe == "" || !isFile(g.Exe)) {
				g.Exe, g.Args, g.LaunchURI = c.Exe, c.Args, c.LaunchURI // launcher sonradan kurulmuş
				g.OfflineDone = false
				a.touch()
			}
			if c.Source == "emulator" && refreshEmuLocked(g, c) {
				a.touch()
			}
			if applyStore(g, c) {
				a.touch()
				rematch = append(rematch, id) // servis bilgisi yeni geldi: save kurallarını yeniden eşle
			}
			a.mu.Unlock()
			continue
		}
		_, shelved := a.data.Shelved[id]
		a.mu.Unlock()
		if manual {
			// Kütüphaneye kendiliğinden girmez; "Oyun ekle" listesinden kullanıcı ekler. Kenara alınmış
			// oyun zaten o listede, kendi kaydıyla (0.9.5).
			if !shelved {
				found[id] = c
			}
			continue
		}
		g = a.newGameFrom(c)
		a.mu.Lock()
		a.data.Games[id] = g
		a.touch()
		a.mu.Unlock()
		added = append(added, id)
	}
	a.mu.Lock()
	a.found = found
	a.mu.Unlock()
	// Önceki sürümlerin yanlışlıkla oyun sandığı programları temizle (sadece otomatik eklenenler).
	var wrong, creative []string
	for _, g := range a.sortedGames() {
		// 0.9.1: önceki sürümlerin oyun sandığı yaratıcı yazılımlar (Adobe, Blender, CAD…). Elle eklenenler,
		// favoriler ve kullanıcının save klasörü gösterdikleri kalır.
		if g.Keep {
			continue // kullanıcı Ayarlar'dan geri getirdi (0.9.2)
		}
		if g.Source != "manual" && g.Source != "emulator" && !g.Favorite && len(g.UserRules) == 0 && isCreative(g.Name, g.InstallDir) {
			wrong = append(wrong, g.ID)
			creative = append(creative, g.ID)
			continue
		}
		// 1.0.1: oyun olmadığı bilinen programlar (Microsoft 365, Wallpaper Engine, Xbox uygulaması…) hangi
		// kaynaktan gelmiş olursa olsun çıkarılır; "Kütüphaneden kaldırılanlar"dan geri getirilebilir.
		if !userVouched(g) && knownNonGame(g) {
			wrong = append(wrong, g.ID)
			creative = append(creative, g.ID)
			continue
		}
		if g.Store == "" && (g.Source == "registry" || g.Source == "folder") && !g.Favorite && len(g.UserRules) == 0 && isDir(g.InstallDir) {
			if genericParent(g.InstallDir) || container(g.InstallDir) {
				wrong = append(wrong, g.ID) // 0.7.4: genel/kapsayıcı klasör yanlışlıkla oyun sanılmış
				continue
			}
			if _, app := analyzeDir(g.InstallDir); app || nonGameName(g.Name) {
				wrong = append(wrong, g.ID)
			}
		}
	}
	var creativeNames []string
	if len(wrong) > 0 {
		a.mu.Lock()
		for _, id := range creative {
			// 0.9.2: yaratıcı yazılım sanılan kayıt silinmez, "Kütüphaneden kaldırılanlar"a gider:
			// yanlışlıkla elenen bir oyun Ayarlar'dan oynama süresiyle birlikte geri getirilebilir.
			if g := a.data.Games[id]; g != nil {
				a.rememberRemoved(g)
				creativeNames = append(creativeNames, g.Name)
			}
		}
		for _, id := range wrong {
			delete(a.data.Games, id)
			delete(a.running, id)
		}
		a.touch()
		a.mu.Unlock()
		for _, id := range wrong {
			a.stopWatch(id) // açık kalan save izleyicisi sızmasın
			_ = os.RemoveAll(a.path("cache", id))
		}
	}
	if len(creativeNames) > 0 {
		a.emit("info", "", i18n.Tf("Taken out of the library because they're programs, not games: %s. If one is a game, bring it back under Settings → Removed from the library.", strings.Join(creativeNames, ", ")))
	}
	// Kaldırılmış oyunlar
	a.mu.Lock()
	for _, g := range a.data.Games {
		missing := !gamePresent(g)
		if missing != g.Missing {
			g.Missing = missing
			if !missing {
				back = append(back, g.ID)
			}
			a.touch()
		}
	}
	a.mu.Unlock()
	a.save()

	a.prepareGames(added, back)
	// 0.7.5: yama/çeviri kurulumunun adıyla eklenmiş oyunlar ("Fallout New Vegas Türkçe Yama 1.0") asıl adına döner.
	var renamed []string
	a.mu.Lock()
	for id, g := range a.data.Games {
		if g.NameSource == "registry" && core.IsPatchName(g.Name) {
			g.Name = core.CleanGameName(g.Name)
			g.MetaTried = time.Time{}
			renamed = append(renamed, id)
		}
	}
	if len(renamed) > 0 {
		a.touch()
	}
	a.mu.Unlock()
	for _, id := range renamed {
		a.queueMeta(id)
		rematch = append(rematch, id)
	}
	for _, id := range rematch {
		a.matchManifest(id)
	}
	a.save()
	if len(added) > 0 {
		a.emit("success", "", i18n.Tf("Scan finished: %d new games found.", len(added)))
	} else if nf := a.foundCount(); nf > 0 && manual {
		a.emit("info", "", i18n.Tf("Scan finished: %d games on your PC aren't in your library. Add the ones you want with \"Add game\".", nf))
	} else {
		a.emit("info", "", i18n.Tf("Scan finished (%.1f s). No new games.", time.Since(start).Seconds()))
	}
	for _, id := range back {
		if g, ok := a.game(id); ok {
			a.emit("info", id, i18n.Tf("%s was reinstalled and is back in the library.", g.Name))
		}
	}
}

// prepareGames gets newly added games (and ones that came back) ready: covers and info, play time,
// save locations and the Drive check. Used by the scan and by "Add game" in a manual library.
func (a *App) prepareGames(added, back []string) {
	for _, id := range added {
		a.steamOfflineImages(id)
	}
	a.offlineInfo(append(added, back...))
	for _, id := range added {
		a.queueMeta(id)
	}
	a.importSteamPlaytime()
	for _, id := range append(added, back...) {
		a.matchManifest(id)
		go a.cloudCheck(id, true)
	}
}

// FoundGame a game the scan found on this PC that isn't in the library yet (manual library, 0.9.3).
type FoundGame struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Store string `json:"store"`
	Dir   string `json:"dir"`
	// 0.9.5: games set aside when the library was started over keep their record and show it here.
	PlaySeconds int64  `json:"playSeconds,omitempty"`
	Saves       bool   `json:"saves,omitempty"` // has save backups (on this PC or on Drive)
	Favorite    bool   `json:"favorite,omitempty"`
	MCLauncher  string `json:"mcLauncher,omitempty"` // 1.2: Minecraft instance'ının launcher'ı (rozet)
}

// foundGames lists the games waiting to be added, by name.
func (a *App) foundGames() []FoundGame {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := a.shelvedFoundLocked()
	if out == nil {
		out = []FoundGame{}
	}
	for id, c := range a.found {
		if _, in := a.data.Games[id]; in {
			continue // added in the meantime (e.g. by picking its exe)
		}
		if _, sh := a.data.Shelved[id]; sh {
			continue
		}
		name := cleanName(c.Name)
		if name == "" {
			name = prettyFolder(filepath.Base(c.Dir))
		}
		out = append(out, FoundGame{ID: id, Name: name, Store: c.Store, Dir: filepath.Clean(c.Dir), MCLauncher: c.MCLauncher})
	}
	sort.Slice(out, func(i, j int) bool {
		if x, y := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name); x != y {
			return x < y
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// foundCount how many found games are waiting to be added.
func (a *App) foundCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	n := len(a.shelvedFoundLocked())
	for id := range a.found {
		_, in := a.data.Games[id]
		_, sh := a.data.Shelved[id]
		if !in && !sh {
			n++
		}
	}
	return n
}

// addFound puts the chosen found games in the library; returns the ids actually added.
func (a *App) addFound(ids []string) []string {
	a.mu.Lock()
	var cs []candidate
	var back []string
	for _, id := range ids {
		if g, sh := a.data.Shelved[id]; sh {
			// Kenara alınmış oyun kendi kaydıyla döner (0.9.5).
			delete(a.data.Shelved, id)
			delete(a.found, id)
			if _, in := a.data.Games[id]; !in {
				a.data.Games[id] = g
				back = append(back, id)
				a.touch()
			}
			continue
		}
		c, okc := a.found[id]
		if !okc {
			continue
		}
		delete(a.found, id)
		if _, in := a.data.Games[id]; !in {
			cs = append(cs, c)
		}
	}
	a.mu.Unlock()
	added := []string{}
	for _, c := range cs {
		g := a.newGameFrom(c)
		a.mu.Lock()
		if _, in := a.data.Games[g.ID]; !in {
			a.data.Games[g.ID] = g
			added = append(added, g.ID)
			a.touch()
		}
		a.mu.Unlock()
	}
	if len(added) == 0 && len(back) == 0 {
		return added
	}
	a.save()
	go func() {
		a.prepareGames(added, back)
		a.save()
	}()
	return append(added, back...)
}

func (a *App) newGameFrom(c candidate) *Game {
	if c.Source == "emulator" {
		return newEmuGame(c) // 1.3: klasörü kayıt klasörü; exe aranmaz
	}
	di := inspectDir(c.Dir)
	g := &Game{
		ID: gameID(c.Dir), InstallDir: filepath.Clean(c.Dir), Source: c.Source, AddedAt: time.Now(),
		AutoBackup: true, Images: map[string]bool{},
	}
	g.Name, g.NameSource = c.Name, c.NameSource
	if di.NameSource == "gog" || g.Name == "" {
		g.Name, g.NameSource = di.Name, di.NameSource
	}
	g.Exe, g.Args = c.Exe, c.Args
	if g.Exe != "" && !filepath.IsAbs(g.Exe) {
		g.Exe = filepath.Join(g.InstallDir, g.Exe)
	}
	if (g.Exe == "" || !isFile(g.Exe)) && c.Source != "minecraft" { // .minecraft içinde javaw.exe seçilmesin
		g.Exe, g.Args = di.Exe, di.Args
	}
	if c.Source == "minecraft" {
		g.LaunchURI = c.LaunchURI
		g.SaveRules, g.SaveRulesSource = []string{"<base>/saves"}, "db"
	}
	g.GogID = c.GogID
	if g.GogID == 0 {
		g.GogID = di.GogID
	}
	if g.GogID != 0 && g.Source == "folder" {
		g.Source = "gog"
	}
	g.SteamAppID = di.SteamAppID
	if c.SteamAppID != 0 {
		g.SteamAppID = c.SteamAppID
	}
	applyStore(g, c)
	g.Name = strings.TrimSpace(strings.NewReplacer("™", "", "®", "").Replace(g.Name))
	if c.Source == "minecraft" {
		g.MCLauncher, g.MCInstance, g.CloudKey = c.MCLauncher, c.MCInstance, c.CloudKey
		if g.CloudKey == "" {
			// 1.2: 1.1.1'den gelen bir instance kartı "name:minecraft" anahtarını tutuyorsa, sonradan gelen .minecraft
			// kartı o Drive klasörüne düşmesin.
			a.mu.Lock()
			if a.cloudKeyTakenLocked(cloudKeys(g)[0], g.ID) {
				g.CloudKey = "mc:default"
			}
			a.mu.Unlock()
		}
	}
	return g
}

// addManual kullanıcının seçtiği exe'yi kütüphaneye ekler.
func (a *App) addManual(exe string) (*Game, error) {
	if !isFile(exe) {
		return nil, i18n.E("file not found")
	}
	dir := rootFromExe(exe)
	id := gameID(dir)
	if genericParent(dir) { // ör. D:\Oyunlar\oyun.exe: aynı klasördeki başka exe'lerle karışmasın
		id = gameID(exe)
	}
	a.mu.Lock()
	if g, ok := a.data.Games[id]; ok {
		g.Hidden, g.Missing = false, false
		g.Exe = exe
		a.touch()
		cp := copyGame(g)
		a.mu.Unlock()
		return cp, nil
	}
	// yoksayılanlardan çıkar
	var ign []string
	for _, d := range a.data.Settings.Ignored {
		if !strings.EqualFold(filepath.Clean(d), dir) {
			ign = append(ign, d)
		}
	}
	a.data.Settings.Ignored = ign
	a.mu.Unlock()
	g := a.newGameFrom(candidate{Dir: dir, Exe: exe, Source: "manual"})
	g.ID = id
	a.mu.Lock()
	a.data.Games[id] = g
	a.touch()
	a.mu.Unlock()
	a.save()
	go func() {
		a.offlineInfo([]string{id})
		a.matchManifest(id)
		a.queueMeta(id)
		a.cloudCheck(id, true)
		a.save()
	}()
	return g, nil
}

// applyStore servis bilgilerini oyuna işler; değişiklik olduysa true.
func applyStore(g *Game, c candidate) bool {
	if c.Store == "" || (g.Store == c.Store && g.StoreID == c.StoreID && g.LaunchURI == c.LaunchURI && g.StoreRoot == c.StoreRoot) {
		return false
	}
	g.Store, g.StoreID, g.StoreRoot, g.LaunchURI, g.PlaySource = c.Store, c.StoreID, c.StoreRoot, c.LaunchURI, c.PlaySource
	if c.StoreUser != "" {
		g.StoreUser = c.StoreUser
	}
	if c.SteamAppID != 0 {
		g.SteamAppID = c.SteamAppID
	}
	if c.Store == "riot" && c.Exe != "" {
		g.Exe, g.Args = c.Exe, c.Args
	}
	if g.PlaySource == "steam" && g.StoreSeconds == 0 && g.ExtraSeconds == 0 {
		g.ExtraSeconds = g.PlaySeconds // önceden SaveHarbor'un saydığı süre kaybolmasın
	}
	return true
}

// genericParent oyun klasörü olamayacak genel klasörler (sürücü kökü, Program Files, AppData, Games…).
func genericParent(p string) bool { return core.GenericGameDir(p) }

// userVouched kullanıcı bu kaydın oyun olduğunu kendisi söylemiş mi (elle ekleme, "Geri getir", favori,
// kendi save klasörü, kendi verdiği ad)? Öyleyse otomatik listeler ona dokunmaz.
func userVouched(g *Game) bool {
	return g != nil && (g.Keep || g.Source == "manual" || g.Favorite || len(g.UserRules) > 0 || g.NameSource == "user")
}

// candidateNonGame tarama adayı merkezi listeye göre oyun olmayan bir program mı (Steam appid, Xbox paketi, ad)?
// Kullanıcı geri getirdiyse tarama onu yine de görür (userVouched kontrolü çağıranda).
func candidateNonGame(c candidate) bool {
	switch {
	case c.Store == "steam" && core.NonGameSteamApp(c.StoreID):
		return true
	case c.Store == "xbox" && core.NonGameXboxPackage(c.StoreID):
		return true
	}
	return c.Name != "" && nonGameName(c.Name)
}

// knownNonGame kayıt merkezi listeye (core/nongame.go) göre oyun olmayan bir programı mı gösteriyor?
func knownNonGame(g *Game) bool {
	if g == nil || g.Source == "minecraft" || g.Source == "emulator" { // emülatör kartının adı oyunun adı
		return false
	}
	switch {
	case g.Store == "steam" && core.NonGameSteamApp(g.StoreID):
		return true
	case g.Store == "xbox" && core.NonGameXboxPackage(g.StoreID):
		return true
	}
	return core.NonGameName(g.Name)
}

// isCreative ad ya da klasördeki program bir yaratıcı/profesyonel yazılımı mı gösteriyor (0.9.1)?
func isCreative(name, dir string) bool {
	if name == "" && dir != "" {
		name = filepath.Base(dir)
	}
	return core.CreativeApp(name, "") || core.CreativeDir(dir)
}

// realGameDir kayıt defteri genel bir klasör gösterdiğinde (bazı repack kurulumları InstallLocation'a
// "C:\Program Files (x86)" ya da sürücü kökü yazar) asıl oyun klasörünü bulmaya çalışır: önce ikonun
// klasörü, sonra adı programın adına benzeyen alt klasör. Bulamazsa "".
func realGameDir(loc, icon, name string) string {
	if strings.HasSuffix(strings.ToLower(icon), ".exe") && isFile(icon) {
		if d := rootFromExe(icon); !genericParent(d) && strings.HasPrefix(strings.ToLower(d), strings.ToLower(loc)) {
			return d
		}
	}
	want := core.Norm(name)
	if want == "" {
		return ""
	}
	entries, _ := os.ReadDir(loc)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		n := core.Norm(e.Name())
		if len(n) >= 4 && (n == want || strings.HasPrefix(want, n) || strings.HasPrefix(n, want)) {
			d := filepath.Join(loc, e.Name())
			if !genericParent(d) {
				return d
			}
		}
	}
	return ""
}
