// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package main

// Kendi kendini güncelleme.
//
//   - 15 dakikada bir (ve açılıştan 20 sn sonra) GitHub'daki son sürüme bakılır.
//   - Otomatik modda yeni sürüm arka planda indirilir, imzası doğrulanır ve açılır. Kurulum:
//     bir sonraki açılışta, ya da SaveHarbor 10 dakikadır tepsideyken ve oyun açık değilken sessizce.
//     [acil] sürümlerde tepsideyse beklemeden kurulur; pencere açıksa kırmızı kart çıkar.
//   - Manuel modda sadece haber verilir; "İndir ve kur" ile kurulur.
//   - Kurulum eski exe'yi SaveHarbor.exe.old yapar, yenisini yerine koyar ve yeni sürümü başlatır.
//     Yeni sürüm 90 sn içinde açıldığını bildirmezse ya da hemen kapanırsa eskisine dönülür ve o
//     sürüm bu bilgisayarda bir daha kendiliğinden denenmez.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"saveharbor/internal/i18n"
	"saveharbor/internal/update"
	"saveharbor/internal/winx"
)

const (
	updateEvery    = 15 * time.Minute
	updateIdleWait = 10 * time.Minute // normal güncelleme: bu kadar süre tepside beklediyse kur
	bootTimeout    = 90 * time.Second
)

// readyInfo indirilip doğrulanmış, kurulmayı bekleyen sürüm (update/ready.json).
type readyInfo struct {
	Version string    `json:"version"`
	Notes   string    `json:"notes"`
	Urgent  bool      `json:"urgent"`
	Size    int64     `json:"size"`
	Files   []string  `json:"files"`
	Dir     string    `json:"dir"`
	At      time.Time `json:"at"`
	User    bool      `json:"user"` // kullanıcı "İndir ve kur" dedi (manuel modda da açılışta kurulur)
}

func writeReady(r *readyInfo) error {
	b, _ := json.MarshalIndent(r, "", " ")
	return os.WriteFile(filepath.Join(updDir(), "ready.json"), b, 0o644)
}

// startupUpdateMode açılışta (uygulama yüklenmeden) ayarlardaki güncelleme modunu okur.
func startupUpdateMode() string {
	b, err := os.ReadFile(filepath.Join(dataDir(), "data.json"))
	if err == nil {
		var d struct {
			Settings struct {
				UpdateMode string `json:"updateMode"`
			} `json:"settings"`
		}
		if json.Unmarshal(b, &d) == nil && d.Settings.UpdateMode == "manual" {
			return "manual"
		}
	}
	return "auto"
}

// winShown pencere ekranda mı (küçültülmüş de sayılır; tepsiye gizliyse hayır).
func (a *App) winShown() bool { return a.hwnd != 0 && winx.IsVisible(a.hwnd) }

type updState struct {
	phase       string // "", checking, downloading, ready, error
	avail       *update.Release
	done, total int64
	err         string
	lastCheck   time.Time
	ready       *readyInfo
	userWants   bool // manuel: "İndir ve kur"a basıldı
	userForce   bool // "Yine de şimdi kur": oyun açık görünse de kur (0.7.5)
	notified    map[string]bool
	hiddenSince time.Time
	failedNote  string // açılışta: geri dönülen sürüm
	cancel      context.CancelFunc
}

func updDir() string { return filepath.Join(dataDir(), "update") }

func loadReady() *readyInfo {
	b, err := os.ReadFile(filepath.Join(updDir(), "ready.json"))
	if err != nil {
		return nil
	}
	var r readyInfo
	if json.Unmarshal(b, &r) != nil || update.Normalize(r.Version) == "" || len(r.Files) == 0 || r.Dir == "" {
		return nil
	}
	return &r
}

// argValue "--ad=değer" biçimindeki argümanı okur.
func argValue(name string) string {
	for _, a := range os.Args[1:] {
		if k, v, ok := strings.Cut(a, "="); ok && strings.EqualFold(k, name) {
			return v
		}
	}
	return ""
}

// markBad bir sürümün bu bilgisayarda açılamadığını not eder (uygulama açılınca ayarlara aktarılır).
func markBad(version, reason string) {
	_ = os.MkdirAll(updDir(), 0o755)
	f, err := os.OpenFile(filepath.Join(updDir(), "bad.txt"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err == nil {
		fmt.Fprintf(f, "%s\t%s\n", update.Normalize(version), strings.ReplaceAll(reason, "\n", " "))
		f.Close()
	}
}

func dropReady(r *readyInfo) {
	os.Remove(filepath.Join(updDir(), "ready.json"))
	if r != nil && r.Dir != "" && strings.HasPrefix(filepath.Clean(r.Dir), filepath.Clean(updDir())) {
		_ = os.RemoveAll(filepath.Dir(r.Dir)) // update/<sürüm>
	}
}

// runUpdate hazır sürümü kurar ve yeni sürümü başlatır. Bu kopya o sırada penceresiz olmalı.
// true: iş bitti, bu süreç kapanmalı (yeni sürüm ya da geri dönülmüş eski sürüm açıldı).
// false: hiçbir şey değişmedi, bu kopya çalışmaya devam edebilir.
func runUpdate(r *readyInfo, mode string) bool {
	if inArchive() {
		return false // arşivin geçici klasörüne kurulmaz; başarısız sayılıp kurulu kopyada da engellenmesin (0.8.2)
	}
	exe, err := os.Executable()
	if err != nil || !strings.EqualFold(filepath.Base(exe), "SaveHarbor.exe") {
		return false // geliştirme kopyası (run-dev.bat): dokunma
	}
	dir := filepath.Dir(exe)
	undo, err := update.Swap(r.Dir, dir, r.Files)
	if err != nil {
		markBad(r.Version, err.Error())
		dropReady(r)
		return false
	}
	regOK := winx.RegKeyExists(winx.HKCU, uninstallKey)
	if regOK {
		_ = winx.RegSetString(winx.HKCU, uninstallKey, "DisplayVersion", r.Version)
	}
	okFile := filepath.Join(updDir(), "boot-ok")
	os.Remove(okFile)
	winx.ReleaseSingleInstance()

	args := append([]string{"--relaunch", "--updated-from=" + AppVersion}, modeArgs(mode)...)
	cmd := exec.Command(exe, args...)
	cmd.Dir = dir
	booted := false
	exited := make(chan struct{})
	if err = cmd.Start(); err == nil {
		go func() { _ = cmd.Wait(); close(exited) }()
		booted = waitBoot(okFile, r.Version, exited)
	}
	if booted {
		return true
	}

	// ---- geri dönüş
	reason := i18n.T("the new version didn't start")
	if err != nil {
		reason = err.Error()
	}
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
		select {
		case <-exited:
		case <-time.After(5 * time.Second):
		}
		time.Sleep(time.Second) // WebView2 yardımcıları kapansın
	}
	if uerr := undo(); uerr != nil {
		reason += i18n.T("; undo: ") + uerr.Error()
	}
	if regOK {
		_ = winx.RegSetString(winx.HKCU, uninstallKey, "DisplayVersion", AppVersion)
	}
	markBad(r.Version, reason)
	dropReady(r)
	args = append([]string{"--relaunch", "--update-failed=" + r.Version}, modeArgs(mode)...)
	back := exec.Command(exe, args...)
	back.Dir = dir
	_ = back.Start()
	return true
}

// waitBoot yeni sürümün "açıldım" demesini bekler; dedikten sonra birkaç saniye ayakta kalmalı.
func waitBoot(okFile, version string, exited <-chan struct{}) bool {
	deadline := time.Now().Add(bootTimeout)
	for time.Now().Before(deadline) {
		select {
		case <-exited:
			return false
		case <-time.After(300 * time.Millisecond):
		}
		if b, err := os.ReadFile(okFile); err == nil && update.Normalize(strings.TrimSpace(string(b))) == update.Normalize(version) {
			select {
			case <-exited:
				return false
			case <-time.After(8 * time.Second):
				return true
			}
		}
	}
	return false
}

// markBootOK güncellemeyle açılan yeni sürüm, penceresi kurulunca bunu yazar.
func markBootOK() {
	_ = os.MkdirAll(updDir(), 0o755)
	_ = os.WriteFile(filepath.Join(updDir(), "boot-ok"), []byte(AppVersion), 0o644)
}

// ---------------------------------------------------------------- uygulama tarafı

func (a *App) updSource() *update.Source {
	return update.NewSource(updateRepo, "SaveHarbor/"+AppVersion+" (+https://github.com/"+updateRepo+")")
}

// startUpdater açılışta çağrılır (tepsi hazır olduktan sonra).
func (a *App) startUpdater() {
	_ = os.MkdirAll(updDir(), 0o755)
	a.updMu.Lock()
	a.upd.notified = map[string]bool{}
	a.updMu.Unlock()

	// başarısız denemeler
	if b, err := os.ReadFile(filepath.Join(updDir(), "bad.txt")); err == nil {
		a.mu.Lock()
		for _, ln := range strings.Split(string(b), "\n") {
			v, _, _ := strings.Cut(ln, "\t")
			if v = update.Normalize(v); v != "" && !containsStr(a.data.Settings.UpdateBad, v) {
				a.data.Settings.UpdateBad = append(a.data.Settings.UpdateBad, v)
			}
		}
		a.touch()
		a.mu.Unlock()
		os.Remove(filepath.Join(updDir(), "bad.txt"))
		a.save()
	}
	if v := update.Normalize(argValue("--update-failed")); v != "" {
		a.updMu.Lock()
		a.upd.failedNote = v
		a.updMu.Unlock()
		a.balloonTo("#/settings/update", i18n.T("SaveHarbor couldn't update"), i18n.Tf("v%s didn't start; continuing with v%s. Details in Settings → Updates.", v, AppVersion))
	}
	if from := update.Normalize(argValue("--updated-from")); from != "" {
		notes := ""
		if r := loadReady(); r != nil && update.Normalize(r.Version) == update.Normalize(AppVersion) {
			notes = r.Notes
		}
		a.mu.Lock()
		s := &a.data.Settings
		s.UpdatedFrom, s.NotesVersion, s.CurrentNotes, s.NotesSeen = from, AppVersion, notes, false
		a.touch()
		a.mu.Unlock()
		a.save()
		if !a.uiVisible() {
			a.balloonTo("#/settings/update", i18n.T("SaveHarbor updated"), i18n.Tf("v%s is installed. Click to see what's new.", AppVersion))
		}
	}
	if inArchive() {
		return // arşivden açılmış kopya güncelleme indirmez/kurmaz; arayüz kurulumu önerir (0.8.2)
	}
	if r := loadReady(); r != nil && update.Compare(r.Version, AppVersion) > 0 {
		a.updMu.Lock()
		a.upd.ready, a.upd.phase = r, "ready"
		a.updMu.Unlock()
	}
	go a.updateLoop()
}

func (a *App) updateLoop() {
	select {
	case <-time.After(20 * time.Second):
	case <-a.quitCh:
		return
	}
	// Temizlik ilk kontrolden ÖNCE ve aynı döngüde yapılır: 0.7.1'de ayrı çalıştığı için
	// yavaş bağlantıda o an inmekte/açılmakta olan güncellemeyi silebiliyordu.
	a.cleanupUpdates()
	next := time.Now()
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		if !time.Now().Before(next) {
			_ = a.checkUpdate(false)
			next = time.Now().Add(updateEvery)
		}
		a.maybeApplyUpdate()
		select {
		case <-a.quitCh:
			return
		case <-t.C:
		}
	}
}

// cleanupUpdates eski sürümden kalanları temizler: kurulmuş/eskimiş paketler, boot-ok ve
// program klasöründeki .old dosyaları (eski exe bu sırada çoktan kapanmış olur).
func (a *App) cleanupUpdates() {
	if r := loadReady(); r != nil && update.Compare(r.Version, AppVersion) <= 0 {
		dropReady(r)
	}
	keep := ""
	if r := loadReady(); r != nil {
		keep = filepath.Base(filepath.Dir(r.Dir))
	}
	a.updMu.Lock()
	busy := a.upd.phase == "downloading"
	a.updMu.Unlock()
	if !busy {
		ents, _ := os.ReadDir(updDir())
		for _, e := range ents {
			if e.IsDir() && e.Name() != keep {
				_ = os.RemoveAll(filepath.Join(updDir(), e.Name()))
			}
		}
	}
	os.Remove(filepath.Join(updDir(), "boot-ok"))
	update.CleanupOld(winx.ExeDir())
}

func (a *App) updateMode() string {
	if m := a.settings().UpdateMode; m == "manual" {
		return m
	}
	return "auto"
}

// checkUpdate GitHub'a son sürümü sorar. manual: "Şimdi kontrol et" düğmesi (hata döner).
func (a *App) checkUpdate(manual bool) error {
	if inArchive() {
		return errInArchive
	}
	if !a.updChecking.CompareAndSwap(false, true) {
		return nil
	}
	defer a.updChecking.Store(false)
	a.updMu.Lock()
	if a.upd.phase == "" || a.upd.phase == "error" {
		a.upd.phase = "checking"
	}
	a.updMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	src := a.updSource()
	tag, err := src.LatestTag(ctx)
	var rel *update.Release
	if err == nil && update.Compare(tag, AppVersion) > 0 {
		a.updMu.Lock()
		cached := a.upd.avail
		a.updMu.Unlock()
		if cached != nil && update.Normalize(cached.Tag) == update.Normalize(tag) {
			rel = cached
		} else {
			rel, err = src.Release(ctx, tag)
		}
	}
	if errors.Is(err, update.ErrNoRelease) {
		err = nil
	}

	a.updMu.Lock()
	a.upd.lastCheck = time.Now()
	if a.upd.phase == "checking" {
		a.upd.phase = ""
	}
	if err != nil {
		if a.upd.phase == "" {
			a.upd.phase = "error"
		}
		a.upd.err = i18n.T("Couldn't check for updates: ") + err.Error()
	} else {
		if a.upd.phase == "error" {
			a.upd.phase = ""
		}
		a.upd.err = ""
		a.upd.avail = rel
	}
	a.updMu.Unlock()
	if err != nil {
		if manual {
			return errors.New(i18n.T("couldn't check for updates: ") + err.Error())
		}
		return nil
	}
	a.afterCheck()
	return nil
}

// afterCheck yeni sürüm bulunduysa moda göre indirir ya da haber verir.
func (a *App) afterCheck() {
	a.updMu.Lock()
	rel, ready, wants := a.upd.avail, a.upd.ready, a.upd.userWants
	downloading := a.upd.phase == "downloading"
	a.updMu.Unlock()
	if rel == nil || downloading || (ready != nil && update.Compare(ready.Version, rel.Version) >= 0) {
		return
	}
	set := a.settings()
	if containsStr(set.UpdateBad, rel.Version) && !wants {
		return
	}
	if a.updateMode() == "manual" && !wants {
		a.updMu.Lock()
		if a.upd.notified == nil {
			a.upd.notified = map[string]bool{}
		}
		first := !a.upd.notified[rel.Version]
		a.upd.notified[rel.Version] = true
		a.updMu.Unlock()
		if first && rel.Urgent {
			a.emitTo("error", "#/settings/update", i18n.T("SaveHarbor · Important update"), i18n.Tf("An important SaveHarbor update is available: v%s (%s). Click to install.", rel.Version, fmtSize(rel.Size)))
		} else if first && set.UpdateSkip != rel.Version {
			a.emitTo("info", "#/settings/update", "SaveHarbor", i18n.Tf("A new SaveHarbor version is available: v%s (%s).", rel.Version, fmtSize(rel.Size)))
		}
		return
	}
	go a.downloadUpdate(rel)
}

func (a *App) downloadUpdate(rel *update.Release) {
	a.updMu.Lock()
	if a.upd.phase == "downloading" {
		a.updMu.Unlock()
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	a.upd.phase, a.upd.done, a.upd.total, a.upd.err, a.upd.cancel = "downloading", 0, rel.Size, "", cancel
	a.updMu.Unlock()
	defer cancel()
	go func() { // program kapanırsa indirmeyi bırak
		select {
		case <-a.quitCh:
			cancel()
		case <-ctx.Done():
		}
	}()

	r, err := a.fetchVerified(ctx, rel)
	a.updMu.Lock()
	a.upd.cancel = nil
	if err != nil {
		a.upd.phase, a.upd.err = "error", i18n.Tf("couldn't download v%s: ", rel.Version)+err.Error()
		a.updMu.Unlock()
		a.updMu.Lock()
		first := a.upd.notified != nil && !a.upd.notified["sig:"+rel.Version]
		if first {
			a.upd.notified["sig:"+rel.Version] = true
		}
		a.updMu.Unlock()
		if e := err.Error(); first && (strings.Contains(e, i18n.T("signature")) || strings.Contains(e, i18n.T("damaged"))) {
			a.emitTo("error", "#/settings/update", i18n.T("SaveHarbor · Update"), i18n.T("The update couldn't be verified and wasn't installed: ")+err.Error())
		}
		return
	}
	a.upd.ready, a.upd.phase = r, "ready"
	wants := a.upd.userWants
	a.updMu.Unlock()
	if a.updateMode() == "auto" && !wants && !r.Urgent {
		a.emitTo("info", "#/settings/update", "SaveHarbor", i18n.Tf("v%s downloaded; SaveHarbor will update itself the next time it starts.", r.Version))
	}
	a.maybeApplyUpdate()
}

// fetchVerified paketi ve imzasını indirir, doğrular, açar ve ready.json'u yazar.
func (a *App) fetchVerified(ctx context.Context, rel *update.Release) (*readyInfo, error) {
	src := a.updSource()
	vdir := filepath.Join(updDir(), rel.Version)
	_ = os.RemoveAll(vdir)
	if err := os.MkdirAll(vdir, 0o755); err != nil {
		return nil, err
	}
	fail := func(err error) (*readyInfo, error) { _ = os.RemoveAll(vdir); return nil, err }
	sig, err := src.Fetch(ctx, rel.SigURL, 64<<10)
	if err != nil {
		return fail(i18n.Errf("signature file: %v", err))
	}
	pkg := filepath.Join(vdir, "paket.zip")
	err = src.Download(ctx, rel.AssetURL, pkg, rel.Size, func(done, total int64) {
		a.updMu.Lock()
		a.upd.done, a.upd.total = done, total
		a.updMu.Unlock()
	})
	if err != nil {
		return fail(err)
	}
	if err := update.Verify(pkg, sig, rel.Version, update.ParsePublicKeys(updatePublicKeys)); err != nil {
		return fail(err)
	}
	a.keepNetUpdate(pkg, sig, rel.Version) // ağ servisi kendini bu paketle günceller (imzayı kendisi de denetler)
	files, err := update.Extract(pkg, filepath.Join(vdir, "files"))
	if err != nil {
		return fail(err)
	}
	os.Remove(pkg)
	a.updMu.Lock()
	user := a.upd.userWants
	a.updMu.Unlock()
	r := &readyInfo{Version: rel.Version, Notes: rel.Notes, Urgent: rel.Urgent, Size: rel.Size, Files: files, Dir: filepath.Join(vdir, "files"), At: time.Now(), User: user}
	if err := writeReady(r); err != nil {
		return fail(err)
	}
	return r, nil
}

// updBlocker güncellemenin şu an neden kurulamayacağı ("" = kurulabilir).
func (a *App) updBlocker() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.running) > 0 || (a.coop != nil && a.coop.Busy()) {
		return "game"
	}
	if len(a.busy) > 0 {
		return "busy"
	}
	return ""
}

// maybeApplyUpdate hazır güncellemeyi uygun anda kurar (30 sn'de bir ve indirme bitince çağrılır).
func (a *App) maybeApplyUpdate() {
	if a.quitting.Load() {
		return
	}
	visible := a.winShown()
	a.updMu.Lock()
	r, wants, force := a.upd.ready, a.upd.userWants, a.upd.userForce
	if visible {
		a.upd.hiddenSince = time.Time{}
	} else if a.upd.hiddenSince.IsZero() {
		a.upd.hiddenSince = time.Now()
	}
	hiddenFor := time.Duration(0)
	if !a.upd.hiddenSince.IsZero() {
		hiddenFor = time.Since(a.upd.hiddenSince)
	}
	a.updMu.Unlock()
	if r == nil || update.Compare(r.Version, AppVersion) <= 0 {
		return
	}
	block := a.updBlocker()
	if force && block == "game" {
		block = ""
	}
	auto := a.updateMode() == "auto"
	want := wants || (auto && !visible && (r.Urgent || hiddenFor >= updateIdleWait))
	if !want && !(r.Urgent && auto) {
		return
	}
	if block != "" {
		// Oyun sırasında haber verilmez (bildirim oyunu bölmesin); arayüzdeki şerit ve tepsi menüsü durumu gösterir.
		return
	}
	if want {
		a.restartForUpdate(a.reopenMode())
	}
}

// restartForUpdate programı kapatıp güncellemeyi kurar (asıl iş main'in kapanış kısmında).
func (a *App) restartForUpdate(mode string) {
	a.updMu.Lock()
	r := a.upd.ready
	a.updMu.Unlock()
	if r == nil {
		return
	}
	a.mu.Lock()
	a.updApply, a.updApplyMode = r, mode
	a.mu.Unlock()
	a.quit()
}

// pendingApply kapanışta kurulacak güncelleme.
func (a *App) pendingApply() (*readyInfo, string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.updApply, a.updApplyMode
}

// ---------------------------------------------------------------- arayüz

func (a *App) updView() map[string]any {
	set := a.settings()
	gameRunning := a.updBlocker() == "game"
	a.updMu.Lock()
	defer a.updMu.Unlock()
	u := a.upd
	v := map[string]any{
		"current": AppVersion, "mode": a.updateModeLocked(set), "phase": u.phase, "err": u.err,
		"done": u.done, "total": u.total, "userWants": u.userWants, "failed": u.failedNote,
		"repo": "https://github.com/" + updateRepo + "/releases",
	}
	if !u.lastCheck.IsZero() {
		v["lastCheck"] = u.lastCheck
	}
	if u.avail != nil {
		v["avail"] = map[string]any{
			"version": u.avail.Version, "notes": u.avail.Notes, "urgent": u.avail.Urgent, "size": u.avail.Size,
			"published": u.avail.Published, "page": u.avail.PageURL,
			"skipped": set.UpdateSkip == u.avail.Version, "bad": containsStr(set.UpdateBad, u.avail.Version),
		}
	}
	if u.ready != nil {
		v["ready"] = map[string]any{"version": u.ready.Version, "notes": u.ready.Notes, "urgent": u.ready.Urgent, "size": u.ready.Size}
	}
	if set.NotesVersion == AppVersion && !set.NotesSeen && set.UpdatedFrom != "" {
		v["justUpdated"] = map[string]any{"from": set.UpdatedFrom, "notes": set.CurrentNotes}
	}
	if set.NotesVersion == AppVersion {
		v["currentNotes"] = set.CurrentNotes
	}
	v["gameRunning"] = gameRunning
	return v
}

func (a *App) updateModeLocked(s Settings) string {
	if s.UpdateMode == "manual" {
		return "manual"
	}
	return "auto"
}

// hUpdateInstall "İndir ve kur" / "Şimdi yeniden başlat".
// force: kullanıcı "oyun açık görünüyor ama yine de kur" dedi (0.7.5; oyun yanlış algılanınca güncelleme takılmasın).
// Güncelleme sadece SaveHarbor'u yeniden başlatır, oyuna dokunmaz.
func (a *App) hUpdateInstall(force bool) (map[string]any, error) {
	a.updMu.Lock()
	r, rel, phase := a.upd.ready, a.upd.avail, a.upd.phase
	a.upd.userWants = true
	if force {
		a.upd.userForce = true
	}
	if r != nil && !r.User {
		r.User = true
		_ = writeReady(r)
	}
	a.updMu.Unlock()
	if r != nil {
		if a.updBlocker() == "game" && !force {
			return map[string]any{"waiting": "game"}, nil
		}
		go func() {
			time.Sleep(400 * time.Millisecond) // cevap arayüze ulaşsın
			a.restartForUpdate(a.reopenMode())
		}()
		return map[string]any{"restarting": true}, nil
	}
	if rel == nil {
		a.updMu.Lock()
		a.upd.userWants = false
		a.updMu.Unlock()
		return nil, i18n.E("no new version to install")
	}
	if phase != "downloading" {
		go a.downloadUpdate(rel)
	}
	return map[string]any{"downloading": true}, nil
}

func (a *App) updateRoutes(api func(string, http.HandlerFunc)) {
	api("GET /api/update", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, a.updView()) })
	api("POST /api/update/check", func(w http.ResponseWriter, r *http.Request) {
		if err := a.checkUpdate(true); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, a.updView())
	})
	api("POST /api/update/install", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Force bool `json:"force"`
		}
		readBody(r, &b)
		res, err := a.hUpdateInstall(b.Force)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, res)
	})
	api("POST /api/update/skip", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Version string }
		readBody(r, &b)
		a.mu.Lock()
		a.data.Settings.UpdateSkip = update.Normalize(b.Version)
		a.touch()
		a.mu.Unlock()
		a.save()
		writeJSON(w, ok())
	})
	api("POST /api/update/retry", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Version string }
		readBody(r, &b)
		v := update.Normalize(b.Version)
		a.mu.Lock()
		var keep []string
		for _, x := range a.data.Settings.UpdateBad {
			if x != v {
				keep = append(keep, x)
			}
		}
		a.data.Settings.UpdateBad = keep
		a.touch()
		a.mu.Unlock()
		a.save()
		a.updMu.Lock()
		a.upd.failedNote = ""
		a.updMu.Unlock()
		res, err := a.hUpdateInstall(false)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, res)
	})
	api("POST /api/update/notes-seen", func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		a.data.Settings.NotesSeen = true
		a.touch()
		a.mu.Unlock()
		a.save()
		writeJSON(w, ok())
	})
}
