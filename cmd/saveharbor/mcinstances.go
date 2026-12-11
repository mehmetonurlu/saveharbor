// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package main

import (
	"os"
	"path/filepath"
	"strings"

	"saveharbor/internal/core"
	"saveharbor/internal/i18n"
	"saveharbor/internal/winx"
)

// mcinstances.go (1.2): Prism, MultiMC, CurseForge… instance'ları kütüphanede. Her oynanmış instance ayrı bir
// Minecraft kartı ("Minecraft · All the Mods 9"); dünya bazlı yedek, sürüm klasörleri, 20'lik sınır ve sabitleme
// .minecraft ile aynen çalışır (Source "minecraft", kural <base>/saves). Farkı: kendi Drive anahtarı
// (Game.CloudKey = "mc:<launcher>:<klasör>") ve Oyna düğmesinin açtığı launcher. Dosya okuma işleri core/mcinstance.go'da.

// defaultMCDir varsayılan Minecraft klasörü (%APPDATA%\.minecraft).
func defaultMCDir() string {
	if ad := os.Getenv("APPDATA"); ad != "" {
		return filepath.Join(ad, ".minecraft")
	}
	return ""
}

func isDefaultMCDir(dir string) bool {
	d := defaultMCDir()
	return d != "" && core.WinKey(d) == core.WinKey(dir)
}

// mcLauncherExe instance'ı açacak launcher ve argümanları. Prism/MultiMC doğrudan instance'ı açar.
func mcLauncherExe(m core.MCInstance) (exe, args string) {
	for _, f := range core.MCLauncherExes(m, os.Getenv) {
		if isFile(f) {
			return f, core.MCLaunchArgs(m)
		}
	}
	if m.Launcher == core.MCOther {
		return minecraftLauncher(m.GameDir), "" // TLauncher vb.
	}
	return "", ""
}

// mcCandidate instance'tan kütüphane adayı.
func mcCandidate(m core.MCInstance) candidate {
	c := candidate{Dir: filepath.Clean(m.GameDir), Name: m.CardName(), NameSource: "minecraft", Source: "minecraft",
		MCLauncher: m.Launcher, MCInstance: m.ID, CloudKey: m.CloudKey()}
	c.Exe, c.Args = mcLauncherExe(m)
	return c
}

// mcInstanceCandidates bu bilgisayardaki oynanmış instance'lar (karar 2: hiç açılmamış instance eklenmez).
// Bilinen launcher klasörleri + oyun açıkken öğrenilen yerler (MultiMC, taşınabilir Prism, tanınmayan launcher'lar).
func (a *App) mcInstanceCandidates() []candidate {
	set := a.settings()
	roots := core.MCKnownRoots(os.Getenv)
	for _, r := range set.MCRoots {
		if l, d, ok := strings.Cut(r, "|"); ok && d != "" {
			roots = append(roots, core.MCRoot{Launcher: l, Dir: d})
		}
	}
	seen := map[string]bool{}
	var out []candidate
	add := func(m core.MCInstance) {
		k := core.WinKey(m.GameDir)
		if k == "" || seen[k] || !m.Played || isDefaultMCDir(m.GameDir) {
			return
		}
		seen[k] = true
		out = append(out, mcCandidate(m))
	}
	scanned := map[string]bool{}
	for _, r := range roots {
		if k := core.WinKey(r.Dir); k != "" && !scanned[k] {
			scanned[k] = true
			for _, m := range core.ScanMCInstances(r.Launcher, r.Dir) {
				add(m)
			}
		}
	}
	for _, d := range set.MCDirs {
		if isDir(d) {
			add(core.MCInstanceAt(d))
		}
	}
	return out
}

// mcGameDirFromRoot Prism/MultiMC komut satırındaki natives yolundan bulunan instance klasörünün oyun klasörü.
func mcGameDirFromRoot(root string) string {
	if root == "" {
		return ""
	}
	root = winx.LongPath(filepath.Clean(filepath.FromSlash(root)))
	for _, n := range []string{".minecraft", "minecraft"} {
		if d := filepath.Join(root, n); isDir(d) {
			return d
		}
	}
	return ""
}

// rememberMCLocked oyun açıkken görülen instance'ın yerini Ayarlar'a yazar: bir sonraki taramada aynı launcher'ın
// öteki instance'ları da bulunur (MultiMC'nin kurulum yeri sabit değil). a.mu tutulurken çağrılır.
func (a *App) rememberMCLocked(m core.MCInstance) bool {
	s := &a.data.Settings
	if d := m.InstancesDir(); d != "" {
		for _, r := range core.MCKnownRoots(os.Getenv) {
			if r.Launcher == m.Launcher && core.WinKey(r.Dir) == core.WinKey(d) {
				return false
			}
		}
		e := m.Launcher + "|" + filepath.Clean(d)
		for _, x := range s.MCRoots {
			if strings.EqualFold(x, e) {
				return false
			}
		}
		s.MCRoots = append(s.MCRoots, e)
		return true
	}
	d := filepath.Clean(m.GameDir)
	for _, x := range s.MCDirs {
		if core.WinKey(x) == core.WinKey(d) {
			return false
		}
	}
	s.MCDirs = append(s.MCDirs, d)
	return true
}

// removedLocked kullanıcı bu klasörün oyununu kütüphaneden kaldırdı mı (Ayarlar → Kütüphaneden kaldırılanlar)?
func (a *App) removedLocked(dir string) bool {
	if _, ok := a.data.RemovedGames[removedKey(dir)]; ok {
		return true
	}
	for _, d := range a.data.Settings.Ignored {
		if strings.EqualFold(filepath.Clean(d), filepath.Clean(dir)) {
			return true
		}
	}
	return false
}

// plainMCLocked kütüphanede launcher'sız (varsayılan .minecraft ya da TLauncher'ın özel klasörü) bir Minecraft var mı?
func (a *App) plainMCLocked() bool {
	for _, g := range a.data.Games {
		if g.Source == "minecraft" && !g.Missing && g.MCLauncher == "" {
			return true
		}
	}
	return false
}

// cloudKeyTakenLocked bu Drive anahtarını başka bir oyun kullanıyor mu?
func (a *App) cloudKeyTakenLocked(key, except string) bool {
	for id, g := range a.data.Games {
		if id != except && cloudKeys(g)[0] == key {
			return true
		}
	}
	return false
}

// migrateMCLocked 1.1.1'den geçiş (plan madde 6): .minecraft olmadığı için "Minecraft" adıyla eklenmiş bir instance
// kartı instance'ın adını alır. Drive'daki klasörü ve yedekleri yerinde kalır: eski anahtar CloudKey'e yazılır.
// 1.1.1'in bu kartta topladığı süre ayrılamaz, kartta kalır. a.mu tutulurken çağrılır.
func (a *App) migrateMCLocked() bool {
	changed := false
	for _, g := range a.data.Games {
		if g.Source != "minecraft" || g.MCLauncher != "" || g.InstallDir == "" || isDefaultMCDir(g.InstallDir) || !isDir(g.InstallDir) {
			continue
		}
		m := core.MCInstanceAt(g.InstallDir)
		if m.Launcher == core.MCOther {
			continue // TLauncher'ın özel klasörü gibi: varsayılan kart olarak kalır
		}
		if g.CloudKey == "" {
			// 1.1.1 bu kartı hep "Minecraft" adıyla ekledi; Drive klasörü o adın anahtarıyla oluştu. Kullanıcı kartın
			// adını sonradan değiştirmiş olsa da klasörün anahtarı budur.
			g.CloudKey = "name:" + core.Norm("Minecraft")
		}
		g.MCLauncher, g.MCInstance = m.Launcher, m.ID
		if g.NameSource == "minecraft" { // kullanıcı adını değiştirdiyse dokunma
			g.Name = m.CardName()
		}
		if exe, args := mcLauncherExe(m); exe != "" {
			g.Exe, g.Args, g.LaunchURI = exe, args, ""
		}
		a.rememberMCLocked(m)
		changed = true
	}
	if changed {
		a.touch()
	}
	return changed
}

// addMinecraft oyun açıkken görülen Minecraft klasörünü (--gameDir) kütüphaneye ekler. 1.2: her instance ayrı kart;
// "zaten bir Minecraft var" kuralı yalnızca launcher'sız klasörler için geçerli. Elle kütüphanede eklenmez, yeri
// hatırlanır ve "Oyun ekle" listesinde bekler.
func (a *App) addMinecraft(dir string) {
	dir = filepath.Clean(dir)
	if !isDir(dir) || genericParent(dir) {
		return
	}
	id := gameID(dir)
	var c candidate
	inst := !isDefaultMCDir(dir)
	var m core.MCInstance
	if inst {
		m = core.MCInstanceAt(dir)
		m.Played = true
	}
	a.mu.Lock()
	if _, exists := a.data.Games[id]; exists || a.removedLocked(dir) {
		a.mu.Unlock()
		return // kullanıcı bu kartı kütüphaneden kaldırdı: oynayınca geri gelmesin
	}
	plain := a.plainMCLocked()
	if inst && m.Launcher == core.MCOther && !plain {
		inst = false // 1.1.1'deki gibi: tek Minecraft'ı başka klasörde (TLauncher) olan kullanıcının varsayılan kartı
	}
	if !inst && plain {
		a.mu.Unlock()
		return
	}
	manual := a.data.Settings.manualLibrary()
	if inst {
		a.rememberMCLocked(m)
	} else if !isDefaultMCDir(dir) {
		a.rememberMCLocked(core.MCInstance{Launcher: core.MCOther, GameDir: dir}) // taramada da bulunsun
	}
	a.mu.Unlock()
	if inst {
		c = mcCandidate(m)
	} else {
		c = candidate{Dir: dir, Name: "Minecraft", NameSource: "minecraft", Source: "minecraft", Exe: minecraftLauncher(dir)}
	}
	if manual {
		// Elle kütüphane: eklenmez, bir sonraki taramayı beklemeden "Oyun ekle" listesinde görünür.
		a.mu.Lock()
		if _, sh := a.data.Shelved[id]; !sh {
			if a.found == nil {
				a.found = map[string]candidate{}
			}
			a.found[id] = c
			a.touch()
		}
		a.mu.Unlock()
		a.save()
		return
	}
	g := a.newGameFrom(c)
	a.mu.Lock()
	if _, exists := a.data.Games[id]; exists {
		a.mu.Unlock()
		return
	}
	a.data.Games[id] = g
	a.touch()
	a.mu.Unlock()
	a.save()
	if inst {
		a.emit("success", id, i18n.Tf("%s was added to the library.", g.Name))
	} else {
		a.emit("success", id, i18n.T("Minecraft was added to the library."))
	}
	a.offlineInfo([]string{id})
	go a.cloudCheck(id, true)
	a.save()
}
