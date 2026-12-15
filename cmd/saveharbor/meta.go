// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package main

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"saveharbor/internal/core"
	"saveharbor/internal/i18n"
	"saveharbor/internal/steammeta"
	"saveharbor/internal/winx"
)

func (a *App) imgPath(id, kind string) string { return a.path("cache", id, kind) }

func (a *App) queueMeta(id string) {
	select {
	case a.metaQ <- id:
	default:
	}
}

func (a *App) metaWorker() {
	for id := range a.metaQ {
		a.fetchOnline(id, 0)
		time.Sleep(350 * time.Millisecond)
	}
}

// offlineInfo exe sürüm bilgisi ve ikonları çevrimdışı okur.
func (a *App) offlineInfo(ids []string) {
	var reqs []winx.ExeInfoReq
	for _, id := range ids {
		g, ok := a.game(id)
		if !ok || g.OfflineDone || g.Exe == "" {
			continue
		}
		_ = os.MkdirAll(a.path("cache", id), 0o755)
		ico := ""
		if g.GogID != 0 {
			if p := filepath.Join(g.InstallDir, "goggame-"+itoa64(g.GogID)+".ico"); isFile(p) {
				ico = p
			}
		}
		if ico == "" {
			if p := filepath.Join(g.InstallDir, "gfw_high.ico"); isFile(p) {
				ico = p
			}
		}
		reqs = append(reqs, winx.ExeInfoReq{ID: id, Exe: g.Exe, Ico: ico, Png: a.imgPath(id, "icon")})
	}
	if len(reqs) == 0 {
		return
	}
	res := winx.BatchExeInfo(reqs)
	for _, r := range res {
		a.update(r.ID, func(g *Game) {
			g.OfflineDone = true
			if r.Icon {
				g.Images["icon"] = true
				g.ImgRev++
			}
			p := strings.TrimSpace(strings.NewReplacer("™", "", "®", "").Replace(r.Product))
			lp := strings.ToLower(p)
			bad := p == "" || len(p) < 3 || strings.Contains(lp, "bootstrap") || strings.Contains(lp, "unreal") ||
				strings.Contains(lp, "unity") || strings.Contains(lp, "launcher") || strings.Contains(lp, "microsoft")
			if g.NameSource == "folder" && !bad {
				g.Name, g.NameSource = p, "exe"
			}
		})
	}
	// Exe bilgisi gelmeyenleri de tamamlandı say
	for _, rq := range reqs {
		a.update(rq.ID, func(g *Game) { g.OfflineDone = true })
	}
}

// matchManifest oyunu save veritabanında arar ve save kurallarını ayarlar.
func (a *App) matchManifest(id string) bool {
	ix := a.getManifest()
	g, ok := a.game(id)
	if !ok || ix == nil || g.Source == "minecraft" || g.Source == "emulator" { // kuralları yerleşik (Minecraft <base>/saves, emülatörler core/emulators.go)
		return false
	}
	e, _ := ix.Find(g.GogID, g.SteamAppID, filepath.Base(g.InstallDir), g.Name, steammeta.CleanName(g.Name))
	if e == nil {
		return false
	}
	rules := core.RulesForStore(e, g.Store)
	a.update(id, func(g *Game) {
		g.SaveRules = rules
		g.SaveRulesSource = "db"
		g.ManifestName = e.Name
		if g.SteamAppID == 0 && e.Steam != 0 {
			g.SteamAppID = e.Steam
		}
		if g.GogID == 0 && e.Gog != 0 {
			g.GogID = e.Gog
		}
	})
	return true
}

func (a *App) rematchAll() {
	for _, g := range a.sortedGames() {
		a.matchManifest(g.ID)
	}
	a.save()
}

// fetchOnline Steam mağazasından bilgi ve görselleri çeker. forceAppID>0 ise o oyunu kullanır.
func (a *App) fetchOnline(id string, forceAppID int) bool {
	set := a.settings()
	if !set.OnlineMeta && forceAppID == 0 {
		return false
	}
	g, ok := a.game(id)
	// Minecraft Steam'de yok ("Minecraft Dungeons" gibi yanlış eşleşmesin); emülatör oyunları da konsol oyunu,
	// benzer adlı PC oyununun kapağı gelmesin (1.3). Kullanıcı Steam'den elle seçerse (forceAppID) gelir.
	if !ok || ((g.Source == "minecraft" || g.Source == "emulator") && forceAppID == 0) {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	appid := forceAppID
	if appid == 0 {
		appid = g.SteamAppID
	}
	if appid == 0 {
		names := []string{steammeta.CleanName(g.Name)}
		if g.ManifestName != "" {
			names = append(names, g.ManifestName)
		}
		items, err := steammeta.Search(ctx, names[0])
		if err != nil {
			a.update(id, func(g *Game) { g.MetaTried = time.Now() })
			return false
		}
		best, score := steammeta.BestMatch(items, names...)
		if score >= 0.80 {
			appid = best.ID
		}
	}
	if appid == 0 {
		a.update(id, func(g *Game) { g.MetaTried = time.Now() })
		return false
	}
	d, err := steammeta.AppDetails(ctx, appid)
	if err != nil {
		a.update(id, func(g *Game) { g.MetaTried = time.Now() })
		return false
	}
	_ = os.MkdirAll(a.path("cache", id), 0o755)
	got := map[string]bool{}
	assets := steammeta.StoreAssets(ctx, appid)
	for _, kind := range []string{"cover", "hero", "logo", "header"} {
		if g.Images["custom-"+kind] {
			continue
		}
		urls := append(assets[kind], steammeta.ImageURLs(appid, kind)...)
		if kind == "header" && d.Header != "" {
			urls = append([]string{d.Header}, urls...)
		}
		if err := steammeta.DownloadFirst(ctx, urls, a.imgPath(id, kind)); err == nil {
			got[kind] = true
		} else if forceAppID > 0 {
			os.Remove(a.imgPath(id, kind))
		}
	}
	a.update(id, func(g *Game) {
		g.SteamAppID = appid
		if g.NameSource != "user" && d.Name != "" {
			g.Name, g.NameSource = strings.TrimSpace(strings.NewReplacer("™", "", "®", "").Replace(d.Name)), "steam"
		}
		g.Description, g.Developers, g.Publishers, g.Genres = d.Description, d.Developers, d.Publishers, d.Genres
		g.Release, g.Metacritic = d.Release, d.Metacritic
		for k, v := range got {
			g.Images[k] = v
		}
		if forceAppID > 0 {
			for _, k := range []string{"cover", "hero", "logo", "header"} {
				if !g.Images["custom-"+k] {
					g.Images[k] = got[k]
				}
			}
		}
		g.MetaSource = "steam"
		g.MetaTried = time.Now()
		g.ImgRev++
	})
	a.matchManifest(id)
	a.save()
	return true
}

// setCustomImage kullanıcının seçtiği görseli kapak/arka plan yapar.
func (a *App) setCustomImage(id, kind, src string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	_ = os.MkdirAll(a.path("cache", id), 0o755)
	dst := a.imgPath(id, kind)
	tmp := dst + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, dst) // yarım kopya eski görselin yerine geçmesin
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	a.update(id, func(g *Game) { g.Images[kind] = true; g.Images["custom-"+kind] = true; g.ImgRev++ })
	a.save()
	return nil
}

// updateManifest save veritabanını indirir (haftada bir).
func (a *App) updateManifest(force bool) {
	set := a.settings()
	if !force && a.getManifest() != nil && time.Since(set.ManifestUpdated) < 7*24*time.Hour {
		return
	}
	a.emit("info", "", i18n.T("Updating the save database…"))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", core.ManifestURL, nil)
	req.Header.Set("User-Agent", "SaveHarbor/"+AppVersion)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		a.emit("error", "", i18n.T("Couldn't download the save database (no internet?). Continuing with the old data."))
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		a.emit("error", "", i18n.T("Couldn't download the save database: ")+resp.Status)
		return
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		a.emit("error", "", i18n.T("Couldn't download the save database."))
		return
	}
	ix := core.ParseManifest(string(b))
	b = nil
	if ix.Count() < 100 {
		a.emit("error", "", i18n.T("Couldn't read the save database."))
		return
	}
	_ = ix.SaveIndex(a.path("manifest-index.json"))
	a.manifestMu.Lock()
	a.manifest = ix
	a.manifestMu.Unlock()
	a.mu.Lock()
	a.data.Settings.ManifestUpdated = time.Now()
	a.touch()
	a.mu.Unlock()
	a.rematchAll()
	a.emit("success", "", i18n.Tf("Save database updated: %d games recognized.", ix.Count()))
	for _, g := range a.sortedGames() {
		if !g.Missing && len(g.SaveRules) > 0 && g.CloudChecked.IsZero() {
			go a.cloudCheck(g.ID, true)
		}
	}
}
