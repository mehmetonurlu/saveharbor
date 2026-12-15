// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package main

import (
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"

	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"saveharbor/internal/core"
	"saveharbor/internal/gdrive"
	"saveharbor/internal/i18n"
	"saveharbor/internal/steammeta"
	"saveharbor/internal/winx"
)

//go:embed web
var webFS embed.FS

//go:embed google_client.json
var googleClientJSON []byte

func embeddedGoogle() (string, string) {
	var c struct {
		ID     string `json:"client_id"`
		Secret string `json:"client_secret"`
	}
	_ = json.Unmarshal(googleClientJSON, &c)
	return c.ID, c.Secret
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(400)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func readBody(r *http.Request, v any) {
	b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if len(b) > 0 {
		_ = json.Unmarshal(b, v)
	}
}

func (a *App) handler() http.Handler {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(webFS, "web")
	static := http.FileServer(http.FS(sub))
	mux.Handle("GET /", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		static.ServeHTTP(w, r)
	}))
	mux.HandleFunc("GET /img/{id}/{kind}", a.hImage)
	mux.HandleFunc("GET /avatar", a.hAvatar)
	mux.HandleFunc("GET /shot/{id}/{name}", a.hShot)

	api := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, a.auth(h)) }
	api("GET /api/state", a.hState)
	api("GET /api/status", a.hStatus)
	api("POST /api/scan", func(w http.ResponseWriter, r *http.Request) { go a.scan(); writeJSON(w, ok()) })
	api("POST /api/add-game", a.hAddGame)
	api("GET /api/found", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, a.foundGames()) })
	api("POST /api/found/add", a.hFoundAdd)
	api("POST /api/library-mode", a.hLibraryMode)
	api("GET /api/games/{id}", a.hGame)
	api("POST /api/games/{id}/play-check", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, a.playCheck(r.PathValue("id"))) })
	api("POST /api/games/{id}/launch", a.hLaunch)
	api("POST /api/games/{id}/backup", a.hBackup)
	api("GET /api/games/{id}/cloud", a.hCloud)
	api("GET /api/games/{id}/cloud-compare", a.hCloudCompare)
	api("POST /api/games/{id}/restore", a.hRestore)
	api("POST /api/games/{id}/update", a.hUpdate)
	api("POST /api/games/{id}/save-folder", a.hSaveFolder)
	api("POST /api/games/{id}/save-rule/remove", a.hRemoveRule)
	api("POST /api/games/{id}/save-rule/reset", a.hResetRules)
	api("GET /api/games/{id}/meta-search", a.hMetaSearch)
	api("POST /api/games/{id}/meta-set", a.hMetaSet)
	api("POST /api/games/{id}/image", a.hImagePick)
	api("POST /api/games/{id}/pick-exe", a.hPickExe)
	api("POST /api/games/{id}/open", a.hOpen)
	api("POST /api/games/{id}/remove", a.hRemove)
	api("GET /api/removed", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, a.removedGames()) })
	api("POST /api/games/{id}/conflict", a.hConflict)
	api("POST /api/games/{id}/pin", a.hPin)                    // 0.9.6
	api("POST /api/games/{id}/export", a.hExport)              // 0.9.6
	api("POST /api/games/{id}/delete-backup", a.hDeleteBackup) // 1.1.1
	api("POST /api/removed/restore", a.hRemovedRestore)
	api("GET /api/games/{id}/mods", a.hMods)
	api("POST /api/games/{id}/mods/folder", a.hModFolder)
	api("POST /api/games/{id}/mods/folder/remove", a.hModFolderRemove)
	api("POST /api/games/{id}/mods/toggle", a.hModToggle)
	api("POST /api/games/{id}/mods/install", a.hModInstall)
	api("POST /api/games/{id}/mods/delete", a.hModDelete)
	api("POST /api/settings", a.hSettings)
	api("POST /api/library-folder/add", a.hLibAdd)
	api("POST /api/library-folder/remove", a.hLibRemove)
	api("POST /api/google/login", a.hGoogleLogin)
	api("POST /api/google/logout", func(w http.ResponseWriter, r *http.Request) {
		a.stopSocial(true)
		a.drive.Logout()
		a.mu.Lock()
		a.data.Settings.DriveRootID = ""
		for _, g := range a.data.Games {
			g.DriveFolderID = ""
		}
		a.touch()
		a.mu.Unlock()
		a.save()
		writeJSON(w, ok())
	})
	api("POST /api/manifest/update", func(w http.ResponseWriter, r *http.Request) { go a.updateManifest(true); writeJSON(w, ok()) })
	api("POST /api/open-url", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ URL string }
		readBody(r, &b)
		if strings.HasPrefix(b.URL, "https://") {
			_ = winx.ShellOpen(b.URL)
		}
		writeJSON(w, ok())
	})
	api("POST /api/show", func(w http.ResponseWriter, r *http.Request) { a.openUI(); writeJSON(w, ok()) })
	api("POST /api/ping", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, ok()) })
	api("POST /api/games/{id}/relocate", a.hRelocate)
	api("POST /api/games/{id}/not-playing", a.hNotPlaying)
	api("POST /api/games/{id}/unignore-exe", a.hUnignoreExe)
	api("POST /api/quit", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, ok()); go a.quit() })
	a.diagRoutes(api)
	a.socialRoutes(api)
	a.coopRoutes(api)
	a.updateRoutes(api)
	return a.hostCheck(mux)
}

// reDriveID Google Drive dosya kimliği (geçici dosya adında da kullanılıyor).
var reDriveID = regexp.MustCompile(`^[A-Za-z0-9_-]{10,200}$`)

func ok() map[string]bool { return map[string]bool{"ok": true} }

// hostCheck DNS yeniden bağlama saldırılarına karşı sadece yerel Host başlığını kabul eder.
func (a *App) hostCheck(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Host
		if i := strings.LastIndex(h, ":"); i > 0 {
			h = h[:i]
		}
		if h != "127.0.0.1" && h != "localhost" {
			http.Error(w, "forbidden", 403)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// auth her API isteğinde oturum anahtarını ister (başka web sitelerinin yerel API'ye erişmesini engeller).
func (a *App) auth(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-SH-Token")), []byte(a.token)) != 1 {
			http.Error(w, "unauthorized", 401)
			return
		}
		h(w, r)
	})
}

func (a *App) hImage(w http.ResponseWriter, r *http.Request) {
	id, kind := r.PathValue("id"), r.PathValue("kind")
	if !validName(id) || !map[string]bool{"cover": true, "hero": true, "logo": true, "icon": true, "header": true}[kind] {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(a.imgPath(id, kind))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := f.Read(head)
	_, _ = f.Seek(0, 0)
	w.Header().Set("Content-Type", http.DetectContentType(head[:n]))
	w.Header().Set("Cache-Control", "max-age=86400")
	_, _ = io.Copy(w, f)
}

type googleState struct {
	Configured bool   `json:"configured"`
	Embedded   bool   `json:"embedded"`
	SignedIn   bool   `json:"signedIn"`
	Email      string `json:"email"`
	Name       string `json:"name"`
	Photo      string `json:"photo"`
	Folder     string `json:"folder"`
	DriveOK    bool   `json:"driveOk"` // Drive izni gerçekten verilmiş mi
}

func (a *App) googleState() googleState {
	e, n, p := a.drive.Account()
	eid, _ := embeddedGoogle()
	if pr := a.profileView(); pr != nil {
		if pr.Name != "" {
			n = pr.Name
		}
		if pr.PhotoRev > 0 {
			p = "/avatar?v=" + strconv.Itoa(pr.PhotoRev) // yerelde saklanan fotoğraf (internetsiz de görünür)
		}
	}
	return googleState{Configured: a.drive.Configured(), Embedded: eid != "", SignedIn: a.drive.SignedIn(), Email: e, Name: n, Photo: p, Folder: driveRootName, DriveOK: a.drive.DriveGranted()}
}

func (a *App) hState(w http.ResponseWriter, r *http.Request) {
	games := a.sortedGames()
	a.mu.Lock()
	set := a.data.Settings
	set.GoogleClientSecret = strings.Repeat("•", min(len(set.GoogleClientSecret), 8))
	rev := a.rev
	a.mu.Unlock()
	ix := a.getManifest()
	writeJSON(w, map[string]any{
		"games": games, "settings": set, "google": a.googleState(), "profile": a.profileView(), "rev": rev, "version": AppVersion,
		"manifest":  map[string]any{"count": ix.Count(), "updated": set.ManifestUpdated},
		"autostart": winx.Autostart("SaveHarbor"),
		"stores":    storeNames,
		"dataDir":   a.dir,
		"launch":    launchKind(),
		"setupUrl":  setupURL(),
		"crash":     a.crashView(),
		"sentry":    sentryDSN() != "",
		"found":     a.foundCount(),
	})
}

func (a *App) hStatus(w http.ResponseWriter, r *http.Request) {
	since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	chat := r.URL.Query().Get("chat")
	if !reCID.MatchString(chat) {
		chat = ""
	}
	socRev := a.soc.Rev()
	a.mu.Lock()
	a.lastPing = time.Now()
	a.viewChat, a.viewAt = chat, time.Now()
	running := map[string]int64{}
	runExe := map[string]string{}
	for id, t := range a.running {
		running[id] = int64(time.Since(t).Seconds())
		if x := a.runExe[id]; x != "" {
			runExe[id] = filepath.Base(x)
		}
	}
	busy := map[string]string{}
	for k, v := range a.busy {
		busy[k] = v
	}
	var evs []Event
	for _, e := range a.events {
		if e.ID > since {
			evs = append(evs, e)
		}
	}
	last := a.eventSeq
	rev, scanning := a.rev, a.scanning
	a.mu.Unlock()
	writeJSON(w, map[string]any{"rev": rev, "running": running, "runExe": runExe, "busy": busy, "events": evs, "lastEvent": last, "scanning": scanning, "social": socRev, "coop": a.coopRev(), "update": a.updView()})
}

func (a *App) hAddGame(w http.ResponseWriter, r *http.Request) {
	files := winx.PickFiles(a.hwnd, i18n.T("Choose the game's exe file"), []winx.Filter{{Name: i18n.T("Game"), Spec: "*.exe"}}, false)
	if len(files) == 0 {
		writeJSON(w, map[string]any{"cancelled": true})
		return
	}
	g, err := a.addManual(files[0])
	if err != nil {
		writeErr(w, err)
		return
	}
	a.emit("success", g.ID, i18n.Tf("%s was added to the library.", g.Name))
	writeJSON(w, map[string]any{"id": g.ID})
}

// hFoundAdd adds the games the user picked from "Found on this PC" (manual library, 0.9.3).
func (a *App) hFoundAdd(w http.ResponseWriter, r *http.Request) {
	var b struct {
		IDs []string `json:"ids"`
	}
	readBody(r, &b)
	added := a.addFound(b.IDs)
	switch len(added) {
	case 0:
	case 1:
		if g, okg := a.game(added[0]); okg {
			a.emit("success", g.ID, i18n.Tf("%s was added to the library.", g.Name))
		}
	default:
		a.emit("success", "", i18n.Tf("%d games were added to the library.", len(added)))
	}
	writeJSON(w, map[string]any{"added": added})
}

// hLibraryMode sets how the library is built (Settings, the first-launch question; 0.9.5).
// reset with "manual": the current games move to the "Add game" list so the user picks their library
// from scratch (favorites and games added by hand stay).
func (a *App) hLibraryMode(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Mode  string `json:"mode"`
		Reset bool   `json:"reset"`
	}
	readBody(r, &b)
	if b.Mode != "auto" && b.Mode != "manual" {
		writeErr(w, errors.New(i18n.T("Unknown library setting.")))
		return
	}
	n := a.setLibraryMode(b.Mode, b.Reset)
	writeJSON(w, map[string]any{"shelved": n})
}

func (a *App) hGame(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	g, okg := a.game(id)
	if !okg {
		writeErr(w, errGameNotFound)
		return
	}
	type ruleView struct {
		Rule     string   `json:"rule"`
		Source   string   `json:"source"`
		Ignored  bool     `json:"ignored"`
		Resolved []string `json:"resolved"`
		Display  string   `json:"display"`
		Registry bool     `json:"registry"`
	}
	v := a.vars(g)
	var rules []ruleView
	ign := map[string]bool{}
	for _, x := range g.IgnoredRules {
		ign[x] = true
	}
	add := func(rule, src string) {
		rv := ruleView{Rule: rule, Source: src, Ignored: ign[rule]}
		if strings.HasPrefix(rule, core.RegPrefix) {
			key := strings.TrimPrefix(rule, core.RegPrefix)
			rv.Registry, rv.Display = true, i18n.T("Registry: ")+winx.RegDisplay(key)
			if winx.RegSaveExists(key) {
				rv.Resolved = []string{rv.Display}
			}
			rules = append(rules, rv)
			return
		}
		if pat, okp := expandForView(rule, v); okp {
			rv.Display = pat
			rv.Resolved = globView(rule, v)
		} else {
			rv.Display = rule
		}
		rules = append(rules, rv)
	}
	for _, x := range g.SaveRules {
		add(x, "db")
	}
	for _, x := range g.UserRules {
		add(x, "user")
	}
	var localCount int
	var localSize int64
	var localNewest time.Time
	if items, err := a.collectAll(g); err == nil {
		defer core.Cleanup(items)
		localCount = len(items)
		for _, it := range items {
			localSize += it.Size
			if it.Mod.After(localNewest) {
				localNewest = it.Mod
			}
		}
	}
	watchDirs, watching := a.watchedDirs(id)
	// 0.9.6: Minecraft'ın bu bilgisayardaki dünyaları (zaman çizelgesindeki sürüm/dünya seçimi için)
	type worldView struct {
		Folder  string    `json:"folder"`
		Name    string    `json:"name"`
		Version string    `json:"version"`
		Seed    string    `json:"seed,omitempty"`
		Mod     time.Time `json:"mod"`
	}
	worlds := []worldView{}
	if slotGame(g) {
		for _, x := range a.mcWorlds(g) {
			worlds = append(worlds, worldView{x.Folder, x.Name, core.VersionFolder(x.Version), x.Seed, x.Mod})
		}
	}
	writeJSON(w, map[string]any{
		"limits": a.limitInfo(g), "worlds": worlds,
		"game": g, "rules": rules, "backups": a.localBackups(id),
		"local": map[string]any{"files": localCount, "size": localSize, "newest": localNewest},
		"watch": map[string]any{"active": watching, "dirs": watchDirs},
	})
}

func (a *App) hLaunch(w http.ResponseWriter, r *http.Request) {
	var b struct {
		RestoreCloud string `json:"restoreCloud"`
	}
	readBody(r, &b)
	if b.RestoreCloud != "" && !reDriveID.MatchString(b.RestoreCloud) {
		writeErr(w, i18n.E("invalid backup"))
		return
	}
	if err := a.launch(r.PathValue("id"), b.RestoreCloud); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, ok())
}

func (a *App) hBackup(w http.ResponseWriter, r *http.Request) {
	var b struct {
		World string `json:"world"` // 0.9.6 (Minecraft): sadece bu dünya
	}
	readBody(r, &b)
	id := r.PathValue("id")
	if b.World != "" && !validName(b.World) {
		writeErr(w, i18n.E("invalid world"))
		return
	}
	if err := a.backupGameOnly(id, "manual", b.World); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, ok())
}

func (a *App) hCloud(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	list, err := a.cloudBackups(ctx, r.PathValue("id"))
	if err != nil {
		if err == gdrive.ErrNotSignedIn {
			writeJSON(w, map[string]any{"signedIn": false})
			return
		}
		writeErr(w, err)
		return
	}
	if list == nil {
		list = []CloudBackup{}
	}
	writeJSON(w, map[string]any{"signedIn": true, "backups": list})
}

func (a *App) hCloudCompare(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	c, err := a.cloudCompare(ctx, r.PathValue("id"))
	if err != nil {
		if err == gdrive.ErrNotSignedIn {
			writeJSON(w, CloudCompare{})
			return
		}
		writeErr(w, err)
		return
	}
	writeJSON(w, c)
}

func (a *App) hRestore(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Source string `json:"source"`
		Ref    string `json:"ref"`
	}
	readBody(r, &b)
	id := r.PathValue("id")
	if b.Source == "cloud" && !reDriveID.MatchString(b.Ref) {
		writeErr(w, i18n.E("invalid backup"))
		return
	}
	if _, running := a.isRunning(id); running {
		writeErr(w, i18n.E("can't restore a save while the game is running; close the game first"))
		return
	}
	var err error
	if b.Source == "cloud" {
		err = a.restoreCloud(id, b.Ref)
	} else {
		err = a.restoreLocal(id, b.Ref)
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, ok())
}

func (a *App) hUpdate(w http.ResponseWriter, r *http.Request) {
	var b map[string]json.RawMessage
	readBody(r, &b)
	id := r.PathValue("id")
	limitChanged := false
	a.update(id, func(g *Game) {
		for k, raw := range b {
			switch k {
			case "name":
				var s string
				if json.Unmarshal(raw, &s) == nil && strings.TrimSpace(s) != "" {
					g.Name, g.NameSource = strings.TrimSpace(s), "user"
				}
			case "args":
				_ = json.Unmarshal(raw, &g.Args)
			case "favorite":
				_ = json.Unmarshal(raw, &g.Favorite)
			case "hidden":
				_ = json.Unmarshal(raw, &g.Hidden)
			case "autoBackup":
				_ = json.Unmarshal(raw, &g.AutoBackup)
			case "cloudRestore":
				_ = json.Unmarshal(raw, &g.CloudRestore)
			case "keepBackups": // 0.9.6: 0 = varsayılan
				var n int
				if json.Unmarshal(raw, &n) == nil && n >= 0 && n <= 500 {
					limitChanged = limitChanged || g.KeepBackups != n
					g.KeepBackups = n
				}
			case "pinsOutside":
				var on bool
				if json.Unmarshal(raw, &on) == nil {
					limitChanged = limitChanged || g.PinsOutside != on
					g.PinsOutside = on
				}
			}
		}
	})
	if _, changed := b["hidden"]; changed && a.soc != nil {
		a.soc.Kick() // 1.0.1: gizlenen oyun açıksa arkadaşlardaki "oynuyor" durumu hemen kalksın
	}
	a.save()
	if limitChanged { // sınır küçüldüyse fazlası şimdi temizlenir (sabitliler kalır)
		go a.applyLimit(id)
	}
	writeJSON(w, ok())
}

func (a *App) hSaveFolder(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	g, okg := a.game(id)
	if !okg {
		writeErr(w, errGameNotFound)
		return
	}
	start := a.vars(g)["winDocuments"]
	p := winx.PickFolder(a.hwnd, i18n.Tf("Choose the save folder for %s", g.Name), start)
	if p == "" {
		writeJSON(w, map[string]any{"cancelled": true})
		return
	}
	rule := contractRule(p, a.vars(g))
	a.update(id, func(g *Game) {
		for _, x := range g.UserRules {
			if x == rule {
				return
			}
		}
		g.UserRules = append(g.UserRules, rule)
	})
	a.save()
	writeJSON(w, ok())
}

func (a *App) hRemoveRule(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Rule string `json:"rule"`
	}
	readBody(r, &b)
	a.update(r.PathValue("id"), func(g *Game) {
		var u []string
		for _, x := range g.UserRules {
			if x != b.Rule {
				u = append(u, x)
			}
		}
		if len(u) == len(g.UserRules) && !slices.Contains(g.IgnoredRules, b.Rule) { // veritabanı kuralı: yoksay
			g.IgnoredRules = append(g.IgnoredRules, b.Rule)
		}
		g.UserRules = u
	})
	a.save()
	writeJSON(w, ok())
}

func (a *App) hResetRules(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	a.update(id, func(g *Game) { g.IgnoredRules = nil })
	a.matchManifest(id)
	a.save()
	writeJSON(w, ok())
}

func (a *App) hMetaSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, []any{})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	items, err := steammeta.Search(ctx, q)
	if err != nil {
		writeErr(w, i18n.E("couldn't reach the Steam store"))
		return
	}
	if items == nil {
		items = []steammeta.SearchItem{}
	}
	writeJSON(w, items)
}

func (a *App) hMetaSet(w http.ResponseWriter, r *http.Request) {
	var b struct {
		AppID int `json:"appId"`
	}
	readBody(r, &b)
	id := r.PathValue("id")
	if b.AppID <= 0 {
		writeErr(w, i18n.E("invalid choice"))
		return
	}
	a.update(id, func(g *Game) {
		if g.NameSource == "user" {
			g.NameSource = "registry"
		}
	})
	if !a.fetchOnline(id, b.AppID) {
		writeErr(w, i18n.E("couldn't get the game info"))
		return
	}
	writeJSON(w, ok())
}

func (a *App) hImagePick(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Kind string `json:"kind"`
	}
	readBody(r, &b)
	if b.Kind != "cover" && b.Kind != "hero" && b.Kind != "logo" {
		writeErr(w, i18n.E("invalid image type"))
		return
	}
	files := winx.PickFiles(a.hwnd, i18n.T("Choose an image"), []winx.Filter{{Name: i18n.T("Images"), Spec: "*.jpg;*.jpeg;*.png;*.webp"}}, false)
	if len(files) == 0 {
		writeJSON(w, map[string]any{"cancelled": true})
		return
	}
	if err := a.setCustomImage(r.PathValue("id"), b.Kind, files[0]); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, ok())
}

func (a *App) hPickExe(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	files := winx.PickFiles(a.hwnd, i18n.T("Choose the game's exe file"), []winx.Filter{{Name: i18n.T("Program"), Spec: "*.exe"}}, false)
	if len(files) == 0 {
		writeJSON(w, map[string]any{"cancelled": true})
		return
	}
	a.update(id, func(g *Game) {
		g.Exe = files[0]
		g.OfflineDone = false
		if g.Store == "" { // servissiz oyunda (ör. Minecraft) seçilen exe, mağaza adresinden önce gelsin
			g.LaunchURI = ""
		}
	})
	a.save()
	go func() { a.offlineInfo([]string{id}); a.save() }()
	writeJSON(w, ok())
}

func (a *App) hOpen(w http.ResponseWriter, r *http.Request) {
	var b struct {
		What string `json:"what"`
		Path string `json:"path"`
	}
	readBody(r, &b)
	id := r.PathValue("id")
	g, okg := a.game(id)
	if !okg {
		writeErr(w, errGameNotFound)
		return
	}
	var target string
	switch b.What {
	case "install":
		target = g.InstallDir
		if g.Source == "emulator" && !isDir(target) { // 1.3: kartın klasörü sadece kimlik olabilir
			target = g.StoreRoot
		}
	case "backups":
		_ = os.MkdirAll(a.backupDir(id), 0o755)
		target = a.backupDir(id)
	case "path":
		// sadece bu oyunun save konumları veya mod klasörleri açılabilir
		allowed := false
		v := a.vars(g)
		for _, rule := range effectiveRules(g) {
			for _, p := range globView(rule, v) {
				if strings.EqualFold(p, b.Path) {
					allowed = true
				}
			}
		}
		for _, f := range g.ModFolders {
			if strings.EqualFold(a.modDirAbs(g, f), b.Path) {
				allowed = true
			}
		}
		if allowed {
			target = b.Path
		}
	}
	if target == "" {
		writeErr(w, i18n.E("couldn't open"))
		return
	}
	if !isDir(target) {
		target = filepath.Dir(target)
	}
	_ = winx.ShellOpen(target)
	writeJSON(w, ok())
}

// hRemove oyunu kütüphaneden kaldırır. Oyun dosyalarına ve yedeklere dokunulmaz; klasör
// "kaldırılanlar" listesine girer ve taramalar onu geri eklemez. Ayarlar → Kütüphane'den geri alınabilir.
// Birden çok oyun için gövdede {"ids": [...]} gönderilebilir (0.9.1).
func (a *App) hRemove(w http.ResponseWriter, r *http.Request) {
	var b struct {
		IDs []string `json:"ids"`
	}
	readBody(r, &b)
	ids := b.IDs
	if id := r.PathValue("id"); id != "" && id != "-" {
		ids = append(ids, id)
	}
	var removed []string
	a.mu.Lock()
	for _, id := range ids {
		g, okg := a.data.Games[id]
		if !okg {
			continue
		}
		if _, running := a.running[id]; running {
			continue // açık oyun kaldırılmaz (süre sayımı ve save izleme yarım kalmasın)
		}
		a.rememberRemoved(g)
		delete(a.data.Games, id)
		removed = append(removed, id)
	}
	if len(removed) > 0 {
		a.touch()
	}
	a.mu.Unlock()
	for _, id := range removed {
		a.stopWatch(id)
		a.forgetShot(id)
	}
	a.save()
	if len(removed) == 0 && len(ids) > 0 {
		writeErr(w, i18n.E("close the game first, then remove it"))
		return
	}
	writeJSON(w, map[string]any{"ok": true, "removed": len(removed)})
}

// RemovedGame Ayarlar'daki "kaldırılan oyunlar" listesi.
type RemovedGame struct {
	Dir  string `json:"dir"`
	Name string `json:"name"`
}

func (a *App) removedGames() []RemovedGame {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := []RemovedGame{}
	for _, d := range a.data.Settings.Ignored {
		n := a.data.Settings.Removed[filepath.Clean(d)]
		if n == "" {
			n = filepath.Base(d)
		}
		out = append(out, RemovedGame{Dir: d, Name: n})
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// hRemovedRestore kaldırılan bir oyunu geri getirir: listeden çıkarır ve yeniden tarar.
func (a *App) hRemovedRestore(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Dir string `json:"dir"`
	}
	readBody(r, &b)
	a.mu.Lock()
	var keep []string
	for _, d := range a.data.Settings.Ignored {
		if !strings.EqualFold(filepath.Clean(d), filepath.Clean(b.Dir)) {
			keep = append(keep, d)
		}
	}
	a.data.Settings.Ignored = keep
	delete(a.data.Settings.Removed, filepath.Clean(b.Dir))
	// 0.9.2: oyun kaydıyla (oynama süresi, save klasörleri, favori) geri gelir; elle eklenen oyunlar da.
	var back *Game
	if g := a.data.RemovedGames[removedKey(b.Dir)]; g != nil {
		delete(a.data.RemovedGames, removedKey(b.Dir))
		if _, exists := a.data.Games[g.ID]; !exists && g.ID != "" {
			g.Keep = true
			g.Missing = !gamePresent(g)
			a.data.Games[g.ID] = g
			back = g
		}
	}
	a.touch()
	a.mu.Unlock()
	a.save()
	if back != nil {
		a.emit("success", back.ID, i18n.Tf("%s is back in the library.", back.Name))
	}
	manual := a.settings().manualLibrary()
	go func() {
		a.scan()
		// 0.9.3: in a manual library the scan only lists the game as found; the user asked for it back, so add it.
		if back == nil && manual {
			a.addFound([]string{gameID(b.Dir)})
		}
	}()
	writeJSON(w, ok())
}

func (a *App) hMods(w http.ResponseWriter, r *http.Request) {
	views, sugg, err := a.modsView(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	if views == nil {
		views = []ModFolderView{}
	}
	if sugg == nil {
		sugg = []string{}
	}
	writeJSON(w, map[string]any{"folders": views, "suggestions": sugg})
}

func (a *App) hModFolder(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Key string `json:"key"`
	}
	readBody(r, &b)
	id := r.PathValue("id")
	g, okg := a.game(id)
	if !okg {
		writeErr(w, errGameNotFound)
		return
	}
	path := b.Key
	if path == "" {
		path = winx.PickFolder(a.hwnd, i18n.Tf("Choose the mod folder for %s", g.Name), g.InstallDir)
		if path == "" {
			writeJSON(w, map[string]any{"cancelled": true})
			return
		}
	} else if hasDotDotPart(path) { // 0.9.3: "Mods..v2" gibi geçerli adlar reddedilmesin
		writeErr(w, i18n.E("invalid folder"))
		return
	}
	if err := a.addModFolder(id, path); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, ok())
}

func (a *App) hModFolderRemove(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Key string `json:"key"`
	}
	readBody(r, &b)
	a.removeModFolder(r.PathValue("id"), b.Key)
	writeJSON(w, ok())
}

func (a *App) hModToggle(w http.ResponseWriter, r *http.Request) {
	var b struct{ Key, Name string }
	readBody(r, &b)
	if err := a.toggleMod(r.PathValue("id"), b.Key, b.Name); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, ok())
}

func (a *App) hModDelete(w http.ResponseWriter, r *http.Request) {
	var b struct{ Key, Name string }
	readBody(r, &b)
	if err := a.deleteMod(r.PathValue("id"), b.Key, b.Name); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, ok())
}

func (a *App) hModInstall(w http.ResponseWriter, r *http.Request) {
	var b struct{ Key string }
	readBody(r, &b)
	id := r.PathValue("id")
	if _, running := a.isRunning(id); running {
		writeErr(w, i18n.E("mods can't be installed while the game is running"))
		return
	}
	files := winx.PickFiles(a.hwnd, i18n.T("Choose the mod files to install"), []winx.Filter{{Name: i18n.T("Mod files"), Spec: "*.zip;*.7z;*.rar;*.archive;*.pak;*.dll;*.esp;*.esm;*.lua;*.reds"}, {Name: i18n.T("All files"), Spec: "*.*"}}, true)
	if len(files) == 0 {
		writeJSON(w, map[string]any{"cancelled": true})
		return
	}
	note, err := a.installMods(id, b.Key, files)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, map[string]any{"ok": true, "note": note})
}

func (a *App) hSettings(w http.ResponseWriter, r *http.Request) {
	var b map[string]json.RawMessage
	readBody(r, &b)
	credsChanged, modeChanged, themeChanged, colorsChanged := false, false, false, false
	a.mu.Lock()
	s := &a.data.Settings
	for k, raw := range b {
		switch k {
		case "keepBackups":
			var n int
			if json.Unmarshal(raw, &n) == nil && n >= 1 && n <= 500 {
				s.KeepBackups = n
			}
		case "maxBackupMB":
			var n int
			if json.Unmarshal(raw, &n) == nil && n >= 10 && n <= 50000 {
				s.MaxBackupMB = n
			}
		case "autoBackup":
			_ = json.Unmarshal(raw, &s.AutoBackup)
		case "checkCloudBeforePlay":
			_ = json.Unmarshal(raw, &s.CheckCloudBeforePlay)
		case "onlineMeta":
			_ = json.Unmarshal(raw, &s.OnlineMeta)
		case "trayHintShown":
			_ = json.Unmarshal(raw, &s.TrayHintShown)
		case "closeToTray":
			_ = json.Unmarshal(raw, &s.CloseToTray)
		case "liveBackup":
			_ = json.Unmarshal(raw, &s.LiveBackup)
		case "noShots":
			_ = json.Unmarshal(raw, &s.NoShots)
		case "crashAuto":
			_ = json.Unmarshal(raw, &s.CrashAuto)
		case "welcomeShown":
			_ = json.Unmarshal(raw, &s.WelcomeShown)
		case "language":
			var l string
			if json.Unmarshal(raw, &l) == nil && i18n.Normalize(l) != "" {
				s.Language = i18n.Normalize(l)
				i18n.Set(s.Language)
			}
		case "updateMode":
			var m string
			if json.Unmarshal(raw, &m) == nil && (m == "auto" || m == "manual") {
				modeChanged = s.UpdateMode != m
				s.UpdateMode = m
			}
		case "theme": // 0.9.6
			var t string
			if json.Unmarshal(raw, &t) == nil && (t == themeClassic || t == themeHarbor) && normTheme(s.Theme) != t {
				s.Theme = t
				themeChanged = true
			}
		case "palette": // 0.9.6: {"theme": "harbor", "accent": "#…", "second": "#…", "bg": "#…", "preset": "…"}
			var p struct {
				Theme string `json:"theme"`
				Palette
			}
			if json.Unmarshal(raw, &p) == nil && (p.Theme == themeClassic || p.Theme == themeHarbor) {
				if s.Palettes == nil {
					s.Palettes = map[string]Palette{}
				}
				if c := cleanPalette(p.Palette); c == (Palette{}) {
					delete(s.Palettes, p.Theme)
				} else {
					s.Palettes[p.Theme] = c
				}
				colorsChanged = true
			}
		case "googleClientId":
			_ = json.Unmarshal(raw, &s.GoogleClientID)
			s.GoogleClientID = strings.TrimSpace(s.GoogleClientID)
			credsChanged = true
		case "googleClientSecret":
			var v string
			if json.Unmarshal(raw, &v) == nil && !strings.Contains(v, "•") {
				s.GoogleClientSecret = strings.TrimSpace(v)
				credsChanged = true
			}
		}
	}
	a.touch()
	a.mu.Unlock()
	if raw, okb := b["autostart"]; okb {
		var on bool
		_ = json.Unmarshal(raw, &on)
		exe, _ := os.Executable()
		if !(on && inArchive()) { // arşivin geçici klasörü silinir: oraya otomatik başlatma yazılmaz (0.8.2)
			_ = winx.SetAutostart("SaveHarbor", `"`+exe+`" --tray`, on)
		}
	}
	if credsChanged {
		id, secret := a.googleCreds()
		a.drive.SetCredentials(id, secret)
	}
	a.save()
	if modeChanged {
		go a.afterCheck() // otomatiğe geçildiyse bekleyen sürüm hemen insin
	}
	if themeChanged || colorsChanged {
		a.applyThemeNative()
	}
	if themeChanged {
		go a.syncThemeShortcuts(true)
	}
	writeJSON(w, ok())
}

func (a *App) hLibAdd(w http.ResponseWriter, r *http.Request) {
	p := winx.PickFolder(a.hwnd, i18n.T("Choose the folder where your games are installed (e.g. D:\\Games)"), "")
	if p == "" {
		writeJSON(w, map[string]any{"cancelled": true})
		return
	}
	a.mu.Lock()
	exists := false
	for _, f := range a.data.Settings.LibraryFolders {
		if strings.EqualFold(f, p) {
			exists = true
		}
	}
	if !exists {
		a.data.Settings.LibraryFolders = append(a.data.Settings.LibraryFolders, p)
		sort.Strings(a.data.Settings.LibraryFolders)
	}
	a.touch()
	a.mu.Unlock()
	a.save()
	go a.scan()
	writeJSON(w, ok())
}

func (a *App) hLibRemove(w http.ResponseWriter, r *http.Request) {
	var b struct{ Path string }
	readBody(r, &b)
	a.mu.Lock()
	var out []string
	for _, f := range a.data.Settings.LibraryFolders {
		if f != b.Path {
			out = append(out, f)
		}
	}
	a.data.Settings.LibraryFolders = out
	a.touch()
	a.mu.Unlock()
	a.save()
	writeJSON(w, ok())
}

func (a *App) hGoogleLogin(w http.ResponseWriter, r *http.Request) {
	if !a.drive.Configured() {
		writeErr(w, gdrive.ErrNotConfigured)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	if err := a.drive.Login(ctx, winx.ShellOpen); err != nil {
		writeErr(w, err)
		return
	}
	a.syncProfile(ctx, true) // profil kendiliğinden oluşur/güncellenir
	go a.startSocial()       // arkadaşlar ve sohbet aynı Google hesabıyla bağlanır
	a.mu.Lock()
	a.data.Settings.WelcomeShown = true
	a.touch()
	a.mu.Unlock()
	go func() {
		a.retryPending()
		for _, g := range a.sortedGames() {
			if !g.Missing && len(effectiveRules(g)) > 0 {
				a.cloudCheck(g.ID, true)
			}
		}
		a.save()
	}()
	writeJSON(w, ok())
}

// hRelocate taşınmış/yeniden kurulmuş bir oyunun yeni yerini gösterir.
func (a *App) hRelocate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	g, okg := a.game(id)
	if !okg {
		writeErr(w, errGameNotFound)
		return
	}
	files := winx.PickFiles(a.hwnd, i18n.Tf("Choose the exe file for %s", g.Name), []winx.Filter{{Name: i18n.T("Game"), Spec: "*.exe"}}, false)
	if len(files) == 0 {
		writeJSON(w, map[string]any{"cancelled": true})
		return
	}
	dir := rootFromExe(files[0])
	var merged []string
	a.mu.Lock()
	gg, okk := a.data.Games[id]
	for oid, og := range a.data.Games {
		if oid != id && strings.EqualFold(filepath.Clean(og.InstallDir), dir) {
			// Taramanın aynı klasör için açtığı kopyayı birleştir; o kopyada biriken süre kaybolmasın.
			if okk && og.PlaySource != "steam" && gg.PlaySource != "steam" {
				gg.PlaySeconds += og.PlaySeconds
			}
			if okk && og.LastPlayed.After(gg.LastPlayed) {
				gg.LastPlayed = og.LastPlayed
			}
			delete(a.data.Games, oid)
			delete(a.running, oid)
			merged = append(merged, oid)
		}
	}
	if okk {
		gg.InstallDir, gg.Exe, gg.Missing = dir, files[0], false
		a.touch()
	}
	a.mu.Unlock()
	for _, oid := range merged {
		a.stopWatch(oid)
	}
	a.matchManifest(id)
	a.save()
	a.emit("success", id, i18n.Tf("%s was found in its new location.", g.Name))
	go a.cloudCheck(id, true)
	writeJSON(w, ok())
}

var errGameNotFound = i18n.E("game not found")
