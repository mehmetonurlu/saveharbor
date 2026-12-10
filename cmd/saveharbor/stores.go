// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"saveharbor/internal/core"
	"saveharbor/internal/i18n"
	"saveharbor/internal/winx"
)

// Servis (mağaza) adları ve ekranda görünen isimleri.
var storeNames = map[string]string{
	"steam": "Steam", "epic": "Epic Games", "ea": "EA", "ubisoft": "Ubisoft", "gog": "GOG",
	"battlenet": "Battle.net", "xbox": "Xbox", "riot": "Riot Games",
}

// ---------------------------------------------------------------- Steam

func steamRoot() string {
	p := winx.RegString(winx.HKCU, `Software\Valve\Steam`, "SteamPath", 0)
	if p == "" {
		p = winx.RegString(winx.HKLM, `SOFTWARE\Valve\Steam`, "InstallPath", winx.KEY_WOW64_32KEY)
	}
	if p == "" {
		return ""
	}
	p = filepath.Clean(filepath.FromSlash(p))
	if !isDir(p) {
		return ""
	}
	return p
}

func readVDF(p string) core.VDF {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	return core.ParseVDF(string(b))
}

func steamLibraries(root string) []string {
	libs := []string{root}
	seen := map[string]bool{strings.ToLower(root): true}
	for _, f := range []string{filepath.Join(root, "steamapps", "libraryfolders.vdf"), filepath.Join(root, "config", "libraryfolders.vdf")} {
		lf := readVDF(f).Obj("libraryfolders")
		for k, v := range lf {
			var p string
			switch t := v.(type) {
			case core.VDF:
				p = t.Str("path")
			case string:
				if _, err := strconv.Atoi(k); err == nil { // eski biçim: "1" "D:\\SteamLibrary"
					p = t
				}
			}
			if p == "" {
				continue
			}
			p = filepath.Clean(p)
			if !seen[strings.ToLower(p)] && isDir(p) {
				seen[strings.ToLower(p)] = true
				libs = append(libs, p)
			}
		}
	}
	return libs
}

// steamActiveUser oturum açmış Steam hesabının kimliği (userdata klasör adı).
func steamActiveUser(root string) string {
	if v, ok := winx.RegDWORD(winx.HKCU, `Software\Valve\Steam\ActiveProcess`, "ActiveUser", 0); ok && v != 0 {
		if isDir(filepath.Join(root, "userdata", strconv.FormatUint(uint64(v), 10))) {
			return strconv.FormatUint(uint64(v), 10)
		}
	}
	entries, _ := os.ReadDir(filepath.Join(root, "userdata"))
	best, bestT := "", time.Time{}
	for _, e := range entries {
		if !e.IsDir() || e.Name() == "0" {
			continue
		}
		st, err := os.Stat(filepath.Join(root, "userdata", e.Name(), "config", "localconfig.vdf"))
		if err == nil && st.ModTime().After(bestT) {
			best, bestT = e.Name(), st.ModTime()
		}
	}
	return best
}

func steamGames() []candidate {
	root := steamRoot()
	if root == "" {
		return nil
	}
	user := steamActiveUser(root)
	var out []candidate
	for _, lib := range steamLibraries(root) {
		acfs, _ := filepath.Glob(filepath.Join(lib, "steamapps", "appmanifest_*.acf"))
		for _, f := range acfs {
			app := readVDF(f).Obj("AppState")
			id, name, dir := app.Str("appid"), app.Str("name"), app.Str("installdir")
			flags, _ := strconv.Atoi(app.Str("StateFlags"))
			ln := strings.ToLower(name)
			if id == "" || dir == "" || flags&4 == 0 || strings.Contains(ln, "redistributable") ||
				strings.HasPrefix(ln, "proton") || strings.HasPrefix(ln, "steam linux runtime") || ln == "steamvr" {
				continue
			}
			install := filepath.Join(lib, "steamapps", "common", dir)
			if !isDir(install) {
				continue
			}
			appid, _ := strconv.Atoi(id)
			out = append(out, candidate{Dir: install, Name: name, NameSource: "steam", Source: "steam", Store: "steam",
				StoreID: id, StoreRoot: root, StoreUser: user, LaunchURI: "steam://rungameid/" + id, PlaySource: "steam", SteamAppID: appid})
		}
	}
	return out
}

type steamTime struct{ minutes, last int64 }

func steamPlaytimes(root, user string) map[string]steamTime {
	out := map[string]steamTime{}
	if user == "" {
		return out
	}
	apps := readVDF(filepath.Join(root, "userdata", user, "config", "localconfig.vdf")).Obj("UserLocalConfigStore", "Software", "Valve", "Steam", "apps")
	for id, v := range apps {
		o, ok := v.(core.VDF)
		if !ok {
			continue
		}
		m, _ := strconv.ParseInt(o.Str("Playtime"), 10, 64)
		l, _ := strconv.ParseInt(o.Str("LastPlayed"), 10, 64)
		if m > 0 || l > 0 {
			out[id] = steamTime{m, l}
		}
	}
	return out
}

// importSteamPlaytime Steam'in tuttuğu oynama sürelerini SaveHarbor'a aktarır.
func (a *App) importSteamPlaytime() {
	root := steamRoot()
	if root == "" {
		return
	}
	user := steamActiveUser(root)
	pts := steamPlaytimes(root, user)
	changed := false
	a.mu.Lock()
	for _, g := range a.data.Games {
		if g.Store != "steam" {
			continue
		}
		if user != "" && g.StoreUser != user {
			g.StoreUser = user
		}
		p, ok := pts[g.StoreID]
		if !ok {
			continue
		}
		if sec := p.minutes * 60; sec != g.StoreSeconds {
			g.StoreSeconds, g.ExtraSeconds = sec, 0 // Steam yeni oturumu da saydı: kendi sayacımızı sıfırla
			changed = true
		}
		g.PlaySeconds = g.StoreSeconds + g.ExtraSeconds
		if p.last > 0 {
			if t := time.Unix(p.last, 0); t.After(g.LastPlayed) {
				g.LastPlayed = t
				changed = true
			}
		}
	}
	if changed {
		a.touch()
	}
	a.mu.Unlock()
	if changed {
		a.save()
	}
}

// steamOfflineImages Steam'in kendi önbelleğindeki kapakları kullanır (internet gerekmez).
func (a *App) steamOfflineImages(id string) {
	g, ok := a.game(id)
	if !ok || g.Store != "steam" || g.StoreRoot == "" {
		return
	}
	cache := filepath.Join(g.StoreRoot, "appcache", "librarycache")
	want := map[string][]string{
		"cover":  {"library_600x900_2x.jpg", "library_600x900.jpg", "library_capsule.jpg"},
		"hero":   {"library_hero.jpg", "library_hero_blur.jpg"},
		"logo":   {"logo.png", "logo_2x.png"},
		"header": {"header.jpg", "library_header.jpg"},
	}
	found := map[string]string{}
	// Eski düzen: librarycache/<appid>_library_600x900.jpg
	for kind, names := range want {
		for _, n := range names {
			if p := filepath.Join(cache, g.StoreID+"_"+n); isFile(p) {
				found[kind] = p
				break
			}
		}
	}
	// Yeni düzen: librarycache/<appid>/<karma>/library_600x900.jpg
	if dir := filepath.Join(cache, g.StoreID); isDir(dir) {
		_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			for kind, names := range want {
				if found[kind] != "" {
					continue
				}
				for _, n := range names {
					if strings.EqualFold(d.Name(), n) {
						found[kind] = p
					}
				}
			}
			return nil
		})
	}
	if len(found) == 0 {
		return
	}
	_ = os.MkdirAll(a.path("cache", id), 0o755)
	got := map[string]bool{}
	for kind, src := range found {
		if g.Images[kind] {
			continue
		}
		if copyFile(src, a.imgPath(id, kind)) == nil {
			got[kind] = true
		}
	}
	if len(got) > 0 {
		a.update(id, func(g *Game) {
			for k := range got {
				g.Images[k] = true
			}
			g.ImgRev++
		})
	}
}

// ---------------------------------------------------------------- Epic Games

type epicItem struct {
	DisplayName      string   `json:"DisplayName"`
	InstallLocation  string   `json:"InstallLocation"`
	LaunchExecutable string   `json:"LaunchExecutable"`
	AppName          string   `json:"AppName"`
	MainGameAppName  string   `json:"MainGameAppName"`
	CatalogNamespace string   `json:"CatalogNamespace"`
	CatalogItemID    string   `json:"CatalogItemId"`
	AppCategories    []string `json:"AppCategories"`
	Incomplete       bool     `json:"bIsIncompleteInstall"`
}

func epicGames() []candidate {
	pd := os.Getenv("ProgramData")
	if pd == "" {
		return nil
	}
	items, _ := filepath.Glob(filepath.Join(pd, "Epic", "EpicGamesLauncher", "Data", "Manifests", "*.item"))
	var out []candidate
	for _, f := range items {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var it epicItem
		if json.Unmarshal(b, &it) != nil || it.Incomplete || it.InstallLocation == "" || !isDir(it.InstallLocation) {
			continue
		}
		if it.MainGameAppName != "" && it.MainGameAppName != it.AppName {
			continue // DLC
		}
		if len(it.AppCategories) > 0 && !containsStr(it.AppCategories, "games") {
			continue // Unreal Engine, eklentiler vb.
		}
		c := candidate{Dir: filepath.Clean(it.InstallLocation), Name: it.DisplayName, NameSource: "epic", Source: "epic", Store: "epic", StoreID: it.AppName}
		if it.LaunchExecutable != "" {
			c.Exe = filepath.Join(c.Dir, filepath.FromSlash(it.LaunchExecutable))
		}
		if it.CatalogNamespace != "" && it.CatalogItemID != "" {
			c.LaunchURI = fmt.Sprintf("com.epicgames.launcher://apps/%s%%3A%s%%3A%s?action=launch&silent=true", it.CatalogNamespace, it.CatalogItemID, it.AppName)
		} else {
			c.LaunchURI = "com.epicgames.launcher://apps/" + it.AppName + "?action=launch&silent=true"
		}
		out = append(out, c)
	}
	return out
}

func containsStr(l []string, s string) bool {
	for _, x := range l {
		if strings.EqualFold(x, s) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- Ubisoft Connect

func ubisoftGames() []candidate {
	var out []candidate
	seen := map[string]bool{}
	for _, view := range []uint32{winx.KEY_WOW64_32KEY, winx.KEY_WOW64_64KEY} {
		base := `SOFTWARE\Ubisoft\Launcher\Installs`
		for _, id := range winx.RegSubkeys(winx.HKLM, base, view) {
			if seen[id] {
				continue
			}
			dir := winx.RegString(winx.HKLM, base+`\`+id, "InstallDir", view)
			if dir == "" {
				continue
			}
			dir = filepath.Clean(filepath.FromSlash(dir))
			if !isDir(dir) {
				continue
			}
			seen[id] = true
			name := ""
			for _, v := range []uint32{winx.KEY_WOW64_32KEY, winx.KEY_WOW64_64KEY} {
				if name = winx.RegString(winx.HKLM, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\Uplay Install `+id, "DisplayName", v); name != "" {
					break
				}
			}
			ns := "ubisoft"
			if name == "" {
				name, ns = prettyFolder(filepath.Base(dir)), "folder"
			}
			out = append(out, candidate{Dir: dir, Name: name, NameSource: ns, Source: "ubisoft", Store: "ubisoft", StoreID: id, LaunchURI: "uplay://launch/" + id + "/0"})
		}
	}
	return out
}

// ---------------------------------------------------------------- Xbox / Game Pass

func xboxGames() []candidate {
	var out []candidate
	for _, x := range winx.XboxGames() {
		if x.Dir == "" || x.PFN == "" || x.App == "" {
			continue
		}
		// 1.0.1: Xbox uygulaması, Game Bar, Gaming Services… oyun gibi işaretli olabilir ama oyun değildir.
		// Bunlar tarama sırasında elenir (detect.go, candidateNonGame): kullanıcı geri getirdiyse kalabilsin.
		out = append(out, candidate{Dir: filepath.Clean(x.Dir), Name: x.Name, NameSource: "xbox", Source: "xbox", Store: "xbox",
			StoreID: x.PFN, LaunchURI: `shell:AppsFolder\` + x.PFN + "!" + x.App})
	}
	return out
}

// launchTarget oyunu nasıl başlatacağımız: servis adresi ya da exe.
func launchGame(g *Game) error {
	if strings.HasPrefix(g.LaunchURI, "shell:") {
		return winx.ShellExecute("open", "explorer.exe", g.LaunchURI, "")
	}
	if g.LaunchURI != "" {
		return winx.ShellOpen(g.LaunchURI)
	}
	if g.Exe == "" || !isFile(g.Exe) {
		return i18n.E("the game's exe file wasn't found; you can choose the exe on the General tab")
	}
	return winx.ShellExecute("open", g.Exe, g.Args, filepath.Dir(g.Exe))
}

// ---------------------------------------------------------------- Minecraft (Java Edition)

// minecraftGames %APPDATA%\.minecraft klasöründen Minecraft'ı bulur. TLauncher, resmi launcher ve benzerleri
// oyunu buraya kurar; oyun klasöründe exe yoktur (Java ile çalışır), o yüzden klasör puanlaması onu hiç
// tanımıyordu. Oyna düğmesi bulunan launcher'ı açar; "oynanıyor" tespiti javaw.exe'nin komut satırından yapılır.
func minecraftGames() []candidate {
	appdata := os.Getenv("APPDATA")
	if appdata == "" {
		return nil
	}
	dir := filepath.Join(appdata, ".minecraft")
	if !isDir(dir) {
		return nil
	}
	if !isDir(filepath.Join(dir, "versions")) && !isDir(filepath.Join(dir, "saves")) &&
		!isFile(filepath.Join(dir, "launcher_profiles.json")) && !isFile(filepath.Join(dir, "TLauncherProfiles.json")) {
		return nil
	}
	c := candidate{Dir: dir, Name: "Minecraft", NameSource: "minecraft", Source: "minecraft"}
	c.Exe = minecraftLauncher(dir)
	if c.Exe == "" {
		// Microsoft Store / Xbox uygulamasındaki Minecraft Launcher
		if local := os.Getenv("LOCALAPPDATA"); local != "" && isDir(filepath.Join(local, "Packages", "Microsoft.4297127D64EC6_8wekyb3d8bbwe")) {
			c.LaunchURI = `shell:AppsFolder\Microsoft.4297127D64EC6_8wekyb3d8bbwe!Minecraft`
		}
	}
	return []candidate{c}
}

// minecraftLauncher kurulu Minecraft launcher'ının exe'si (önce TLauncher, sonra resmi launcher).
func minecraftLauncher(mcDir string) string {
	var found []string
	path := `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`
	for _, h := range []struct {
		root syscall.Handle
		view uint32
	}{{winx.HKCU, 0}, {winx.HKLM, winx.KEY_WOW64_64KEY}, {winx.HKLM, winx.KEY_WOW64_32KEY}} {
		for _, k := range winx.RegSubkeys(h.root, path, h.view) {
			p := path + `\` + k
			name := strings.ToLower(winx.RegString(h.root, p, "DisplayName", h.view))
			if !strings.Contains(name, "tlauncher") && !strings.Contains(name, "minecraft launcher") &&
				!strings.Contains(name, "sklauncher") {
				continue
			}
			icon := cleanRegPath(winx.RegString(h.root, p, "DisplayIcon", h.view))
			if strings.HasSuffix(strings.ToLower(icon), ".exe") && isFile(icon) && !badExe.MatchString(strings.TrimSuffix(strings.ToLower(filepath.Base(icon)), ".exe")) {
				found = append(found, icon)
				continue
			}
			if loc := cleanRegPath(winx.RegString(h.root, p, "InstallLocation", h.view)); loc != "" {
				for _, n := range []string{"TLauncher.exe", "MinecraftLauncher.exe", "SKlauncher.exe"} {
					if isFile(filepath.Join(loc, n)) {
						found = append(found, filepath.Join(loc, n))
					}
				}
			}
		}
	}
	found = append(found, filepath.Join(mcDir, "TLauncher.exe"))
	for _, pf := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles")} {
		if pf != "" {
			found = append(found, filepath.Join(pf, "Minecraft Launcher", "MinecraftLauncher.exe"),
				filepath.Join(pf, "Minecraft", "MinecraftLauncher.exe"))
		}
	}
	for _, f := range found {
		if isFile(f) {
			return f
		}
	}
	return ""
}
