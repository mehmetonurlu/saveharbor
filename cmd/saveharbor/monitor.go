// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package main

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"saveharbor/internal/core"
	"saveharbor/internal/i18n"
	"saveharbor/internal/winx"
)

func fmtDur(d time.Duration) string {
	m := int(d.Minutes())
	if m < 1 {
		return i18n.T("less than a minute")
	}
	if m < 60 {
		return i18n.Tf("%d min", m)
	}
	return i18n.Tf("%d h %d min", m/60, m%60)
}

// monitorLoop çalışan süreçleri izler: oynama süresi ve oyun kapanınca otomatik yedek.
func (a *App) monitorLoop() {
	// pid -> süreç bilgisi. Ad değişirse (Windows PID'leri çabuk yeniden kullanır) yol yeniden okunur.
	type procInfo struct {
		name, path string
		mc         int8 // Minecraft istemcisi mi: 0 bakılmadı, 1 evet, 2 hayır
		mcTries    int8 // komut satırı okunamadıysa kaç kez denendi (1.1.1)
		mcDir      string
		mcAdd      bool // 1.2: kütüphanede olmayan instance için ekleme başlatıldı
	}
	procs := map[uint32]*procInfo{}
	self, _ := os.Executable()
	emuW := &emuWatch{} // 1.3: emülatör kapanınca kısa tarama
	self = strings.ToLower(self)
	last := time.Now()
	lastSave := time.Now()
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-a.quitCh:
			a.stopAllWatches()
			return
		case <-tick.C:
		}
		now := time.Now()
		elapsed := now.Sub(last)
		last = now
		if elapsed > 30*time.Second { // uyku/hazırda bekleme sonrası şişirme
			elapsed = 3 * time.Second
		}

		list := winx.ListProcesses()
		alive := map[uint32]bool{}
		for _, p := range list {
			if p.PID <= 4 {
				continue
			}
			alive[p.PID] = true
			if pi, ok := procs[p.PID]; !ok || pi.name != p.Name {
				procs[p.PID] = &procInfo{name: p.Name, path: strings.ToLower(winx.ProcessPath(p.PID))}
			}
		}
		for pid := range procs {
			if !alive[pid] {
				delete(procs, pid)
			}
		}

		// Oyun klasörleri. Genel klasörler (C:\, Program Files, Games…) klasörle eşleşmez, sadece exe'nin
		// kendisiyle: yoksa oradaki her program o oyun "oynanıyor" sayılıyordu.
		dirs := map[string]string{}
		exact := map[string]string{} // exe yolu -> oyun
		ignore := map[string]bool{}  // oyun+"|"+exe yolu: kullanıcı "Oynamıyorum" dedi
		mcID, mcPlain := "", ""
		mcDirs := map[string]string{} // Minecraft klasörü -> oyun (birden fazla kurulum olabilir)
		var emuGames []emuRef         // 1.3: emülatör kartları (pencere başlığından tanınır)
		a.mu.Lock()
		for _, g := range a.data.Games {
			if g.Missing || g.InstallDir == "" {
				continue
			}
			for _, x := range g.IgnoreExes {
				ignore[g.ID+"|"+strings.ToLower(filepath.Clean(x))] = true
			}
			if g.Source == "minecraft" { // Minecraft Java'da çalışır: komut satırından tanınır
				// 1.2: klasörü okunamayan oyun varsayılan karta (launcher'sız Minecraft) yazılır. Yoksa her turda aynı
				// kart seçilsin (map sırası rastgele): en son oynanan, eşitse kimliği küçük olan.
				if g.MCLauncher == "" && (mcPlain == "" || g.ID < mcPlain) {
					mcPlain = g.ID
				}
				if cur := a.data.Games[mcID]; mcID == "" || cur == nil || g.LastPlayed.After(cur.LastPlayed) ||
					(g.LastPlayed.Equal(cur.LastPlayed) && g.ID < mcID) {
					mcID = g.ID
				}
				mcDirs[core.WinKey(g.InstallDir)] = g.ID
				continue
			}
			if g.Source == "emulator" { // klasörü kayıt klasörü: süreçle değil, emülatörün pencere başlığıyla eşleşir
				emuGames = append(emuGames, emuRef{id: g.ID, emu: g.Emu, name: g.Name, code: g.EmuCode, shared: g.EmuShared})
				continue
			}
			if core.GenericGameDir(g.InstallDir) {
				if g.Exe != "" {
					exact[strings.ToLower(filepath.Clean(g.Exe))] = g.ID
				}
				continue
			}
			dirs[g.ID] = g.InstallDir
		}
		if mcPlain != "" {
			mcID = mcPlain
		}
		a.mu.Unlock()

		nowRunning := map[string]bool{}
		pids := map[string]map[uint32]bool{} // oyun -> süreçleri (ekran görüntüsü için)
		trigger := map[string]string{}       // oyun -> onu "oynanıyor" yapan exe (bildirimde gösterilir)
		emuSeen := map[string]string{}       // 1.3: açık emülatörler: kimlik -> exe
		var titles map[uint32][]string       // pencere başlıkları (emülatör açıksa bir kez okunur)
		for pid, pi := range procs {
			if pi.path == "" || pi.path == self {
				continue
			}
			id := exact[pi.path]
			if em := core.EmulatorForExe(pi.path); em != nil {
				// 1.3: emülatördeki oyun, emülatörün kendi kartından (klasör taramasıyla eklenmişse) önce gelir.
				emuSeen[em.ID] = pi.path
				if titles == nil {
					titles = winx.WindowTitles()
				}
				if eid := emuMatch(titles[pid], em.ID, emuGames); eid != "" {
					id = eid
				}
			}
			if id == "" && !core.NeverGameProcess(pi.path) { // Steam istemcisi, yardımcılar, güncelleyiciler… asla oyun değil
				id = core.OwnerDir(pi.path, dirs)
			}
			if id != "" && ignore[id+"|"+pi.path] {
				id = ""
			}
			if id == "" && core.IsJavaExe(pi.name) {
				if pi.mc == 0 {
					// 1.1.1: komut satırı okunamadıysa (süreç yeni açılıyor, erişim yok) "Minecraft değil" diye
					// kalıcı işaretlenmez; birkaç tur daha denenir. Önceden oyun o oturum boyunca görünmez kalıyordu.
					cl := winx.ProcessCommandLine(pid)
					switch {
					case core.IsMinecraftClient(cl):
						pi.mc, pi.mcDir = 1, core.MinecraftGameDir(cl)
						if pi.mcDir == "" && core.MinecraftEntryPoint(cl) {
							// 1.2: Prism/MultiMC --gameDir vermez; instance natives yolundan bulunur.
							pi.mcDir = mcGameDirFromRoot(core.MinecraftNativesRoot(cl))
						} else if pi.mcDir != "" {
							pi.mcDir = winx.LongPath(filepath.Clean(filepath.FromSlash(pi.mcDir))) // 8.3 kısa ad gelebilir
						}
					case cl != "" || pi.mcTries >= 5:
						pi.mc = 2
					default:
						pi.mcTries++
					}
				}
				if pi.mc == 1 {
					// 1.2: süre --gameDir'i eşleşen karta yazılır. Eşleşmeyen klasör (yeni instance, başka klasördeki
					// Minecraft) kütüphaneye eklenir, sonraki turlardan itibaren süre ona yazılır. Elle kütüphanede
					// eklenmez, "Oyun ekle" listesinde bekler (addMinecraft). Varsayılan karta yalnızca klasör hiç
					// okunamadığında düşer.
					switch d := mcDirs[core.WinKey(pi.mcDir)]; {
					case d != "":
						id = d
					case pi.mcDir == "":
						id = mcID
					case mcPlain != "" && isDefaultMCDir(pi.mcDir):
						id = mcPlain // .minecraft kütüphanede değil ama Minecraft'ı başka klasörde (1.1.1 davranışı)
					case !pi.mcAdd:
						pi.mcAdd = true
						go a.addMinecraft(pi.mcDir)
					}
				}
			}
			if id != "" && ignore[id+"|"+pi.path] {
				id = ""
			}
			if id != "" {
				nowRunning[id] = true
				if pids[id] == nil {
					pids[id] = map[uint32]bool{}
				}
				pids[id][pid] = true
				if trigger[id] == "" {
					trigger[id] = pi.path
				}
			}
		}

		// 1.1.1: Minecraft açık görünmüyorsa pencere başlığına da bakılır ("Minecraft 26.4"). Komut satırı okunamayan ya da
		// javaw.exe dışında bir adla açılan oyun da böylece sayılır. Launcher'ın penceresi ("Minecraft Launcher") eşleşmez.
		if mcID != "" && !minecraftSeen(nowRunning, mcDirs) {
			for pid, titles := range winx.WindowTitles() {
				pi := procs[pid]
				if pi == nil || pi.path == "" || pi.path == self || core.NeverGameProcess(pi.path) {
					continue
				}
				java := core.IsJavaExe(pi.name)
				if !slices.ContainsFunc(titles, func(t string) bool { return core.IsMinecraftWindowTitle(t, java) }) {
					continue
				}
				id := mcID
				if pi.mcDir != "" {
					if id = mcDirs[core.WinKey(pi.mcDir)]; id == "" {
						continue // 1.2: kütüphanede olmayan instance (ekleniyor ya da elle kütüphanede bekliyor)
					}
				}
				if ignore[id+"|"+pi.path] {
					continue
				}
				nowRunning[id] = true
				if pids[id] == nil {
					pids[id] = map[uint32]bool{}
				}
				pids[id][pid] = true
				if trigger[id] == "" {
					trigger[id] = pi.path
				}
			}
		}

		emuW.after(a, emuSeen)
		a.noteRunPIDs(pids)
		if len(pids) > 0 {
			a.maybeShots()
		}

		var started, stopped []string
		var stoppedDur []time.Duration
		a.mu.Lock()
		for id := range nowRunning {
			if _, ok := a.running[id]; !ok {
				a.running[id] = now
				started = append(started, id)
			}
			if t := trigger[id]; t != "" {
				a.runExe[id] = t
			}
			if g, ok := a.data.Games[id]; ok {
				d := int64(elapsed.Seconds() + 0.5)
				if g.PlaySource == "steam" { // Steam süresi + Steam'in henüz yazmadığı bu oturum
					g.ExtraSeconds += d
					g.PlaySeconds = g.StoreSeconds + g.ExtraSeconds
				} else {
					g.PlaySeconds += d
				}
				g.LastPlayed = now
				a.dirty = true
			}
		}
		for id, since := range a.running {
			if !nowRunning[id] {
				delete(a.running, id)
				delete(a.runExe, id)
				stopped = append(stopped, id)
				stoppedDur = append(stoppedDur, now.Sub(since))
			}
		}
		if len(started)+len(stopped) > 0 {
			a.touch()
		}
		if len(started)+len(stopped) > 0 && a.soc != nil {
			a.soc.Kick() // arkadaşlar "X oynuyor" görsün
		}
		dirty := a.dirty
		a.mu.Unlock()

		for _, id := range started {
			if g, ok := a.game(id); ok {
				msg := i18n.Tf("Playing %s. Tracking time.", g.Name)
				if t := trigger[id]; t != "" {
					msg = i18n.Tf("Playing %s (%s). Tracking time.", g.Name, filepath.Base(t))
				}
				a.emit("info", id, msg)
				a.startWatch(id)
			}
		}
		for i, id := range stopped {
			a.stopWatch(id)
			g, ok := a.game(id)
			if !ok {
				a.endSession(id)
				a.forgetShot(id)
				continue
			}
			a.emit("info", id, i18n.Tf("%s closed · this session %s", g.Name, fmtDur(stoppedDur[i])))
			if g.PlaySource == "steam" {
				go func() { time.Sleep(20 * time.Second); a.importSteamPlaytime() }()
				a.showcaseTime(id, 40*time.Second) // 1.1.0: vitrindeyse profildeki süre
			} else {
				a.showcaseTime(id, 2*time.Second)
			}
			if a.settings().AutoBackup && g.AutoBackup {
				go func(id string) {
					defer a.forgetShot(id)
					defer a.endSession(id)
					time.Sleep(6 * time.Second) // oyunun dosyaları yazmayı bitirsin
					if err := a.backupGame(id, "auto"); err != nil && err != core.ErrTooBig {
						a.emit("error", id, i18n.T("Backup failed: ")+err.Error())
					}
				}(id)
			} else {
				a.endSession(id)
				a.forgetShot(id)
			}
		}
		if len(stopped) > 0 || (dirty && time.Since(lastSave) > 30*time.Second) {
			a.save()
			lastSave = time.Now()
		}
	}
}

// retryLoop yüklenemeyen yedekleri ara ara tekrar dener.
func (a *App) retryLoop() {
	t := time.NewTicker(10 * time.Minute)
	defer t.Stop()
	for {
		a.retryPending()
		select {
		case <-a.quitCh:
			return
		case <-t.C:
		}
	}
}

func (a *App) retryPending() {
	a.importSteamPlaytime()
	if !a.drive.SignedIn() || !a.drive.DriveGranted() {
		return
	}
	for _, g := range a.sortedGames() {
		if g.PendingUpload {
			a.uploadPending(g.ID)
		}
	}
}

// hNotPlaying "Oynamıyorum": oyunu açık gösteren program bu oyun için yok sayılır, yanlış sayılan bu oturumun
// süresi geri alınır (0.7.5). Programın kendisine dokunulmaz.
func (a *App) hNotPlaying(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	a.mu.Lock()
	g, found := a.data.Games[id]
	since, running := a.running[id]
	exe := a.runExe[id]
	if !found || !running || exe == "" {
		a.mu.Unlock()
		writeErr(w, i18n.E("this game doesn't look like it's running right now"))
		return
	}
	if !slices.ContainsFunc(g.IgnoreExes, func(x string) bool { return strings.EqualFold(x, exe) }) {
		g.IgnoreExes = append(g.IgnoreExes, exe)
	}
	d := int64(time.Since(since).Seconds())
	if g.PlaySource == "steam" {
		g.ExtraSeconds = max(0, g.ExtraSeconds-d)
		g.PlaySeconds = g.StoreSeconds + g.ExtraSeconds
	} else {
		g.PlaySeconds = max(0, g.PlaySeconds-d)
	}
	delete(a.running, id)
	delete(a.runExe, id)
	a.dirty = true
	a.touch()
	if a.soc != nil {
		a.soc.Kick()
	}
	name := g.Name
	a.mu.Unlock()
	a.stopWatch(id)
	a.endSession(id)
	a.save()
	a.emit("success", id, i18n.Tf("%s will no longer count as %s; this session's time was undone.", filepath.Base(exe), name))
	writeJSON(w, ok())
}

// hUnignoreExe yok sayılan bir programı listeden çıkarır.
func (a *App) hUnignoreExe(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Exe string `json:"exe"`
	}
	readBody(r, &b)
	a.update(r.PathValue("id"), func(g *Game) {
		g.IgnoreExes = slices.DeleteFunc(g.IgnoreExes, func(x string) bool { return strings.EqualFold(x, b.Exe) })
	})
	a.save()
	writeJSON(w, ok())
}

// minecraftSeen kütüphanedeki Minecraft kurulumlarından biri bu turda açık bulundu mu (1.1.1)?
func minecraftSeen(running map[string]bool, mcDirs map[string]string) bool {
	for _, id := range mcDirs {
		if running[id] {
			return true
		}
	}
	return false
}
