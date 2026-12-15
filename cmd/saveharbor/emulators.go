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
	"time"

	"saveharbor/internal/core"
	"saveharbor/internal/i18n"
	"saveharbor/internal/winx"
)

// emulators.go (1.3): emülatörlerin içindeki oyunlar kütüphanede. Eden, RPCS3, RetroArch… içinde kaydı olan her
// oyun ayrı bir kart olur (Source "emulator"). Kayıt okuma işleri core/emulators.go'da. Kartın klasörü
// (InstallDir) oyunun kayıt klasörüdür ya da sadece kimlik olan bir yoldur; var olup olmadığına StoreRoot'tan
// (emülatörün kayıt kökü) bakılır. Drive'da kendi anahtarıyla (Game.CloudKey = "emu:<emülatör>:<kod>") durur.
// "Oynanıyor": emülatörün süreci açık ve penceresinin başlığında oyunun adı ya da kodu geçiyor.

// emuEnv bu bilgisayarın klasörleri ve bilinen emülatör exe'leri.
func (a *App) emuEnv(cands []candidate) core.EmuEnv {
	e := core.EmuEnv{
		AppData:         os.Getenv("APPDATA"),
		LocalAppData:    os.Getenv("LOCALAPPDATA"),
		Documents:       winx.KnownFolder(winx.FOLDERID_Documents),
		ProgramFiles:    os.Getenv("ProgramFiles"),
		ProgramFilesX86: os.Getenv("ProgramFiles(x86)"),
	}
	if e.Documents == "" {
		if home := os.Getenv("USERPROFILE"); home != "" {
			e.Documents = filepath.Join(home, "Documents")
		}
	}
	e.Exes = core.KnownEmuExes(e)
	seen := map[string]bool{}
	for _, list := range e.Exes {
		for _, x := range list {
			seen[core.WinKey(x)] = true
		}
	}
	add := func(exe string) {
		if exe == "" || seen[core.WinKey(exe)] || !isFile(exe) {
			return
		}
		if em := core.EmulatorForExe(exe); em != nil {
			seen[core.WinKey(exe)] = true
			e.Exes[em.ID] = append(e.Exes[em.ID], exe)
		}
	}
	set := a.settings()
	for _, s := range set.EmuExes { // oyun açıkken öğrenilen yerler (taşınabilir kurulumlar)
		if _, p, ok := strings.Cut(s, "|"); ok {
			add(p)
		}
	}
	for _, c := range cands { // bu taramada klasörlerde bulunan exe'ler
		x := c.Exe
		if x != "" && !filepath.IsAbs(x) {
			x = filepath.Join(c.Dir, x)
		}
		add(x)
	}
	a.mu.Lock()
	var exes []string
	for _, g := range a.data.Games { // kütüphanede kart olarak duran emülatörler
		if g.Source != "emulator" {
			exes = append(exes, g.Exe)
		}
	}
	a.mu.Unlock()
	for _, x := range exes {
		add(x)
	}
	return e
}

// emuCandidates emülatörlerde kaydı bulunan oyunlar (kütüphane adayları).
func (a *App) emuCandidates(cands []candidate) []candidate {
	env := a.emuEnv(cands)
	var out []candidate
	for _, g := range core.ScanEmulators(env) {
		out = append(out, emuCandidate(g, env))
	}
	return out
}

// emuCandidate kartın adayı: ad bilinmiyorsa "Switch · 0100…", ortak kartlarda "PCSX2 · hafıza kartları".
func emuCandidate(g core.EmuGame, env core.EmuEnv) candidate {
	em := core.EmulatorByID(g.Emu)
	name := g.Name
	switch {
	case g.Shared:
		what := i18n.T("memory cards")
		if g.Emu == "xemu" {
			what = i18n.T("hard disk")
		}
		name = em.Name + " · " + what
	case name == "":
		con := em.Console
		if con == "" {
			con = em.Name
		}
		name = con + " · " + g.Code
	}
	c := candidate{Dir: filepath.Clean(g.Dir), Name: name, NameSource: "emulator", Source: "emulator",
		StoreRoot: g.Root, CloudKey: g.CloudKey(), Emu: g.Emu, EmuCode: g.Code, EmuRules: g.Rules,
		EmuShared: g.Shared, EmuNoAuto: g.NoAuto}
	for _, x := range env.Exes[g.Emu] {
		if isFile(x) {
			c.Exe = x
			break
		}
	}
	if c.Exe != "" && g.Rom != "" {
		c.Args = emuLaunchArgs(g.Emu, g.Rom)
	}
	return c
}

// emuLaunchArgs Oyna düğmesi oyunu doğrudan açsın (ROM'u bilinen emülatörlerde); diğerleri emülatörü açar.
func emuLaunchArgs(emu, rom string) string {
	q := `"` + rom + `"`
	switch emu {
	case "eden", "citron", "sudachi", "yuzu":
		return "-g " + q
	case "ryujinx", "mgba", "melonds":
		return q
	}
	return ""
}

// newEmuGame adaydan kart.
func newEmuGame(c candidate) *Game {
	g := &Game{
		ID: gameID(c.Dir), InstallDir: filepath.Clean(c.Dir), Source: "emulator", AddedAt: time.Now(),
		AutoBackup: !c.EmuNoAuto, Images: map[string]bool{},
		Name: c.Name, NameSource: "emulator", Exe: c.Exe, Args: c.Args, StoreRoot: c.StoreRoot,
		SaveRules: append([]string(nil), c.EmuRules...), SaveRulesSource: "emulator",
		CloudKey: c.CloudKey, Emu: c.Emu, EmuCode: c.EmuCode, EmuShared: c.EmuShared,
	}
	return g
}

// refreshEmuLocked var olan kartı yeni taramayla günceller (kurallar, kök, exe, sonradan bulunan ad).
// Kullanıcının verdiği ad ve kendi kuralları (UserRules) korunur. a.mu tutulurken çağrılır.
func refreshEmuLocked(g *Game, c candidate) bool {
	changed := false
	if c.StoreRoot != "" && g.StoreRoot != c.StoreRoot {
		g.StoreRoot, changed = c.StoreRoot, true
	}
	if g.SaveRulesSource == "emulator" && strings.Join(g.SaveRules, "\n") != strings.Join(c.EmuRules, "\n") {
		g.SaveRules, changed = append([]string(nil), c.EmuRules...), true
	}
	if c.Exe != "" && (g.Exe == "" || !isFile(g.Exe)) {
		g.Exe, g.Args, g.OfflineDone, changed = c.Exe, c.Args, false, true
	}
	if g.NameSource == "emulator" && c.Name != "" && g.Name != c.Name {
		g.Name, g.MetaTried, changed = c.Name, time.Time{}, true
	}
	return changed
}

// gamePresent kartın oyunu bu bilgisayarda hâlâ var mı? Emülatör kartlarında kayıt kökü (StoreRoot) yeter:
// kartın klasörü sadece kimlik olabilir.
func gamePresent(g *Game) bool {
	if g.Source == "emulator" {
		return isDir(g.StoreRoot)
	}
	return isDir(g.InstallDir)
}

// rememberEmuExeLocked oyun açıkken görülen emülatörün yerini Ayarlar'a yazar (RPCS3, RetroArch zip gibi
// taşınabilir kurulumların kayıtları exe'nin yanında). Yeni yer ise true. a.mu tutulurken çağrılır.
func (a *App) rememberEmuExeLocked(emu, exe string) bool {
	exe = filepath.Clean(exe)
	e := emu + "|" + exe
	for _, x := range a.data.Settings.EmuExes {
		if strings.EqualFold(x, e) {
			return false
		}
	}
	a.data.Settings.EmuExes = append(a.data.Settings.EmuExes, e)
	return true
}

// emuRefresh yalnızca emülatörlere bakar (emülatör kapanınca, yeni yer öğrenilince): yeni oynanan oyun
// klasör taramasını beklemeden kütüphaneye girer (elle kütüphanede "Oyun ekle" listesine).
func (a *App) emuRefresh() {
	a.mu.Lock()
	busy := a.scanning // tam tarama zaten emülatörlere de bakıyor
	a.mu.Unlock()
	if busy {
		return
	}
	set := a.settings()
	ignored := map[string]bool{}
	for _, d := range set.Ignored {
		ignored[strings.ToLower(filepath.Clean(d))] = true
	}
	manual := set.manualLibrary()
	var added []string
	for _, c := range a.emuCandidates(nil) {
		if ignored[strings.ToLower(filepath.Clean(c.Dir))] {
			continue
		}
		id := gameID(c.Dir)
		a.mu.Lock()
		if g, ok := a.data.Games[id]; ok {
			if refreshEmuLocked(g, c) {
				a.touch()
			}
			if g.Missing && gamePresent(g) {
				g.Missing = false
				a.touch()
			}
			a.mu.Unlock()
			continue
		}
		if _, shelved := a.data.Shelved[id]; manual {
			if !shelved {
				if a.found == nil {
					a.found = map[string]candidate{}
				}
				a.found[id] = c
				a.touch()
			}
			a.mu.Unlock()
			continue
		}
		a.data.Games[id] = newEmuGame(c)
		a.touch()
		a.mu.Unlock()
		added = append(added, id)
	}
	a.save()
	if len(added) > 0 {
		a.prepareGames(added, nil)
		a.save()
		a.emit("success", "", i18n.Tf("Scan finished: %d new games found.", len(added)))
	}
}

// emuRef monitör turunda emülatör kartının özeti (a.mu dışında kullanılır).
type emuRef struct {
	id, emu, name, code string
	shared              bool
}

// emuMatch emülatörün pencere başlıklarına göre hangi kart oynanıyor? Oyun bulunamazsa emülatörün ortak kartı
// (PCSX2 hafıza kartları…) varsa o; yoksa "".
func emuMatch(titles []string, emu string, games []emuRef) string {
	shared := ""
	for _, g := range games {
		if g.emu != emu {
			continue
		}
		if g.shared {
			shared = g.id
			continue
		}
		for _, t := range titles {
			if core.EmuTitleMatch(t, g.name, g.code) {
				return g.id
			}
		}
	}
	return shared
}

// emuWatch monitör döngüsünde emülatörlerin durumu: kapanınca kısa tarama.
type emuWatch struct {
	wasOpen  bool
	lastScan time.Time
}

// after her turun sonunda çağrılır: seen = bu turda açık emülatörler (kimlik -> exe yolu).
func (w *emuWatch) after(a *App, seen map[string]string) {
	learned := false
	if len(seen) > 0 {
		a.mu.Lock()
		for emu, exe := range seen {
			if a.rememberEmuExeLocked(emu, exe) {
				learned = true
			}
		}
		if learned {
			a.touch()
		}
		a.mu.Unlock()
	}
	closed := w.wasOpen && len(seen) == 0
	w.wasOpen = len(seen) > 0
	if (learned || closed) && time.Since(w.lastScan) > time.Minute {
		w.lastScan = time.Now()
		go a.emuRefresh()
	}
}
