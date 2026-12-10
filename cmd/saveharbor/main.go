// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

// SaveHarbor — Steam/Epic dışındaki ("öksüz") oyunlar için kütüphane, süre takibi,
// save yedekleme (Google Drive) ve mod yönetimi.
//
// Mehmet Onurlu tarafından Claude ile yapıldı.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	webview2 "github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/pkg/edge"
	"github.com/jchv/go-webview2/webviewloader"

	"saveharbor/internal/core"
	"saveharbor/internal/i18n"
	"saveharbor/internal/update"
	"saveharbor/internal/winx"
)

const (
	preferredPort = 47821
	iconID        = 1 // exe içindeki ikon grubu
	mutexName     = `Local\SaveHarborApp`
)

func init() { runtime.LockOSThread() } // pencere ve mesaj döngüsü ana iş parçacığında

type session struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
	PID   int    `json:"pid"`
}

func hasArg(name string) bool {
	for _, a := range os.Args[1:] {
		if strings.EqualFold(a, name) {
			return true
		}
	}
	return false
}

// callExisting çalışan SaveHarbor'a komut yollar (show/quit/ping).
func callExisting(cmd string) bool {
	b, err := os.ReadFile(filepath.Join(dataDir(), "session.json"))
	if err != nil {
		return false
	}
	var s session
	if json.Unmarshal(b, &s) != nil || s.Port == 0 {
		return false
	}
	req, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/api/%s", s.Port, cmd), bytes.NewReader(nil))
	req.Header.Set("X-SH-Token", s.Token)
	c := &http.Client{Timeout: 3 * time.Second}
	resp, err := c.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == 200
}

func main() {
	// Language for anything shown before the app loads its settings (uninstall, WebView2 checks).
	if l := i18n.FromDataFile(filepath.Join(dataDir(), "data.json")); l != "" {
		i18n.Set(l)
	} else {
		i18n.Set(i18n.Detect())
	}
	if hasArg("--uninstall") {
		runUninstall(hasArg("--quiet"))
		return
	}
	trayOnly := hasArg("--tray")
	behind := !trayOnly && hasArg("--behind") // yeniden başlatma: pencere var ama öne çıkmasın (oyun açık olabilir)
	mode := launchMode()
	forward := "show"
	if trayOnly || behind {
		forward = "ping"
	}

	// Tek kopya: çalışan varsa pencereyi ona açtır.
	if callExisting(forward) {
		return
	}
	locked := winx.SingleInstanceLock(mutexName)
	if !locked && hasArg("--relaunch") {
		for i := 0; i < 60 && !locked; i++ { // eski kopya kapanıyor: bekle
			time.Sleep(250 * time.Millisecond)
			locked = winx.SingleInstanceLock(mutexName)
		}
	}
	if !locked {
		for i := 0; i < 40; i++ { // başka bir kopya şu an açılıyor
			time.Sleep(250 * time.Millisecond)
			if callExisting(forward) {
				return
			}
		}
		return
	}

	initDiag() // günlük + çökme kaydı (0.9.1)

	// İndirilmiş güncelleme varsa pencere açılmadan kur (eski exe yeni sürümü başlatıp bekler).
	if r := loadReady(); r != nil && !hasArg("--no-update") && argValue("--update-failed") == "" {
		if update.Compare(r.Version, AppVersion) > 0 && (r.User || startupUpdateMode() == "auto") && runUpdate(r, mode) {
			return
		}
	}

	if v, err := webviewloader.GetInstalledVersion(); err != nil || v == "" {
		if winx.MessageBox("SaveHarbor", i18n.T("SaveHarbor's window needs Microsoft Edge WebView2 (built into Windows 11, usually installed on Windows 10).\n\nOpen the download page?"), winx.MB_YESNO|winx.MB_ICONWARNING) == winx.IDYES {
			_ = winx.ShellOpen(winx.WebView2DownloadURL)
		}
		return
	}

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", preferredPort))
	if err != nil {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			winx.MessageBox("SaveHarbor", i18n.T("SaveHarbor couldn't start: ")+err.Error(), winx.MB_ICONERROR)
			return
		}
	}

	core.RegistryExport, core.RegistryImport = winx.RegExport, winx.RegImport

	a := newApp()
	a.crash = pendingCrash
	a.initSocial() // yerel API ilk istekte hazır olsun
	a.started = time.Now()
	a.relaunched = hasArg("--relaunch")
	a.port = ln.Addr().(*net.TCPAddr).Port
	tb := make([]byte, 24)
	_, _ = rand.Read(tb)
	a.token = hex.EncodeToString(tb)
	sb, _ := json.Marshal(session{Port: a.port, Token: a.token, PID: os.Getpid()})
	_ = os.WriteFile(a.path("session.json"), sb, 0o600)
	_ = os.RemoveAll(a.path("ui")) // v0.1'in tarayıcı profili

	srv := &http.Server{Handler: a.handler(), ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)
	a.url = a.pageURL()
	go func() { time.Sleep(30 * time.Second); a.autoCrashReport() }()

	// ---- pencere
	os.Setenv("WEBVIEW2_DEFAULT_BACKGROUND_COLOR", webviewBackground(a.settings())) // açılışta beyaz parlama olmasın
	startIcon, _ := themeIcon(a.settings().themeName())
	sw, sh := winx.ScreenSize()
	ww, wh := winx.ScaleDPI(1440), winx.ScaleDPI(900)
	if ww > sw*92/100 {
		ww = sw * 92 / 100
	}
	if wh > sh*88/100 {
		wh = sh * 88 / 100
	}
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		DataPath:  a.path("webview"),
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title: "SaveHarbor", Width: uint(ww), Height: uint(wh), IconId: uint(startIcon), Center: true, Hidden: trayOnly || behind,
		},
	})
	if w == nil {
		if winx.MessageBox("SaveHarbor", i18n.T("The window couldn't open. Microsoft Edge WebView2 may be missing or damaged.\n\nOpen the download page?"), winx.MB_YESNO|winx.MB_ICONWARNING) == winx.IDYES {
			_ = winx.ShellOpen(winx.WebView2DownloadURL)
		}
		return
	}
	a.w = w
	a.hwnd = uintptr(w.Window())
	if argValue("--updated-from") != "" {
		markBootOK() // güncellemeyi yapan eski sürüm bunu bekliyor
	}
	w.SetSize(winx.ScaleDPI(1100), winx.ScaleDPI(700), webview2.HintMin)
	if behind {
		winx.ShowBehind(a.hwnd)
		a.w.SetVisible(true)
	}

	// ---- tepsi
	a.tray = winx.NewTray(startIcon, "SaveHarbor")
	a.applyThemeUI()               // 0.9.6: başlık çubuğu, pencere/tepsi ikonu ve kartlar temaya göre
	go a.syncThemeShortcuts(false) // kurulum kısayolu yeniden yazdıysa Liman ikonunu geri ver
	a.tray.OnOpen = a.show
	a.tray.OnBalloonClick = a.onBalloonClick
	a.tray.Menu = a.trayMenu
	winx.PopupFallback = func(m winx.PopupMsg) { // kart penceresi açılamazsa Windows bildirimi
		a.mu.Lock()
		a.balloonGame, a.balloonRoute = "", m.Route
		a.mu.Unlock()
		a.tray.Balloon("SaveHarbor · "+m.Title, m.Text)
	}
	winx.PopupState = a.popupState

	webview2.CloseHandler = func() bool {
		if a.quitting.Load() {
			return false
		}
		if a.settings().CloseToTray {
			a.hide()
			if !a.settings().TrayHintShown {
				a.tray.Balloon(i18n.T("SaveHarbor is running in the background"), i18n.T("I'm still tracking your games and backing up your saves. Click the icon next to the clock to open me."))
				a.mu.Lock()
				a.data.Settings.TrayHintShown = true
				a.mu.Unlock()
				go a.save()
			}
			return true
		}
		if !a.confirmQuit() {
			return true
		}
		a.quitting.Store(true)
		return false
	}
	webview2.ProcessFailedHandler = a.onProcessFailed
	webview2.ExtraWndProc = func(hwnd, msg, wp, lp uintptr) (uintptr, bool) {
		const wmSize, sizeMinimized = 0x0005, 1
		if hwnd == a.hwnd && msg == wmSize {
			a.w.SetVisible(wp != sizeMinimized) // küçültülünce çizimi durdur
		}
		return a.coopWndProc(hwnd, msg, wp, lp)
	}

	go cleanStaleAutostart() // 0.8.2: arşivden açılmış eski kopyanın silinmiş exe'sine bakan kayıt
	a.startUpdater()
	go a.monitorLoop()
	go a.startSocial()
	go a.coopLoop()
	if a.drive.SignedIn() { // eski sürümden gelen girişler için profili oluştur, fotoğrafı tazele
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			a.syncProfile(ctx, false)
		}()
	}
	go a.metaWorker()
	go a.retryLoop()
	go a.trayTipLoop()
	go func() {
		a.scan() // önce oyunlar (hızlı), sonra save veritabanı
		if a.getManifest() == nil {
			a.updateManifest(true)
		}
		for _, g := range a.sortedGames() {
			if g.MetaSource == "" && time.Since(g.MetaTried) > 72*time.Hour && !g.Missing {
				a.queueMeta(g.ID)
			}
		}
		a.updateManifest(false)
	}()

	w.Navigate(a.pageURL())
	if !trayOnly {
		go a.checkAlive()
	}
	w.Run()

	// ---- kapanış
	a.quitting.Store(true)
	a.tray.Remove()
	a.coopShutdown()   // Birlikte Oyna oturumları biter, sanal ağ kapanır
	a.stopSocial(true) // arkadaşlar "çevrimdışı" görsün
	a.save()
	_ = srv.Close()
	os.Remove(a.path("session.json"))
	if r, rmode := a.pendingApply(); r != nil {
		time.Sleep(1500 * time.Millisecond) // WebView2 yardımcı süreçleri kapansın
		winx.ReleaseSingleInstance()
		if !runUpdate(r, rmode) { // kurulamadı: eski sürümle hemen geri aç
			args := append([]string{"--relaunch", "--update-failed=" + r.Version}, modeArgs(rmode)...)
			exe, _ := os.Executable()
			_ = exec.Command(exe, args...).Start()
		}
	}
	os.Exit(0)
}

// ---------------------------------------------------------------- pencere

// launchMode bu kopyanın nasıl açıldığı: "tray" (tepside), "behind" (arkada) ya da "" (önde).
func launchMode() string {
	if hasArg("--tray") {
		return "tray"
	}
	if hasArg("--behind") {
		return "behind"
	}
	return ""
}

func modeArgs(mode string) []string {
	switch mode {
	case "tray":
		return []string{"--tray"}
	case "behind":
		return []string{"--behind"}
	}
	return nil
}

// reopenMode yeniden başlarken pencerenin hali: gizliyse tepside, açık ama önde değilse (ör. oyun
// oynanıyor) arkada, öndeyse önde. Böylece yeniden başlama hiçbir zaman oyunu küçültmez.
func (a *App) reopenMode() string {
	switch {
	case !a.winShown():
		return "tray"
	case !a.uiFocused():
		return "behind"
	}
	return ""
}

// show pencereyi açar. UI iş parçacığında çalışmalı.
func (a *App) show() {
	a.w.SetVisible(true)
	winx.ShowAndFocus(a.hwnd)
	a.w.SetVisible(true)
	if r := a.takeLaterRoute(); r != "" { // oyun sırasında tıklanan bildirimin sayfası
		a.w.Eval(fmt.Sprintf("location.hash = '%s'", r))
	}
	go a.checkAlive()
}

// hide pencereyi tepsiye gizler. UI iş parçacığında çalışmalı.
func (a *App) hide() {
	winx.HideWindow(a.hwnd)
	a.w.SetVisible(false)
}

// openUI herhangi bir iş parçacığından pencereyi açar.
func (a *App) openUI() {
	if a.w != nil {
		a.w.Dispatch(a.show)
	}
}

// openGame pencereyi açıp bir oyunun sayfasına gider.
func (a *App) openGame(id string) {
	if a.w == nil {
		return
	}
	a.w.Dispatch(func() {
		a.show()
		if validName(id) {
			a.w.Eval(fmt.Sprintf("location.hash = '#/game/%s'", id))
		}
	})
}

func (a *App) uiVisible() bool {
	return a.hwnd != 0 && winx.IsVisible(a.hwnd) && !winx.IsMinimized(a.hwnd)
}

// uiFocused pencere açık VE en önde mi (başka bir uygulamanın/oyunun arkasında değil).
func (a *App) uiFocused() bool {
	return a.uiVisible() && winx.IsForeground(a.hwnd)
}

func (a *App) onBalloonClick() {
	a.mu.Lock()
	id, route := a.balloonGame, a.balloonRoute
	a.balloonGame, a.balloonRoute = "", ""
	a.mu.Unlock()
	if id != "" {
		a.w.Eval(fmt.Sprintf("location.hash = '#/game/%s'", id))
	} else if safeRoute(route) {
		a.w.Eval(fmt.Sprintf("location.hash = '%s'", route))
	}
	a.show()
}

// checkAlive pencere açıldıktan sonra arayüzün gerçekten yüklendiğini doğrular (beyaz pencere koruması).
func (a *App) checkAlive() {
	if !a.checking.CompareAndSwap(false, true) {
		return
	}
	defer a.checking.Store(false)
	alive := func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return time.Since(a.lastPing) < 4*time.Second
	}
	wait := func(d time.Duration) bool {
		for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(250 * time.Millisecond) {
			if alive() {
				return true
			}
		}
		return alive()
	}
	if wait(8 * time.Second) {
		return
	}
	a.w.Dispatch(func() { a.w.Navigate(a.pageURL()) })
	if wait(15*time.Second) || time.Since(a.started) < 90*time.Second {
		return
	}
	a.relaunch()
}

func (a *App) onProcessFailed(kind int) {
	switch kind {
	case edge.ProcessFailedBrowserExited:
		go a.relaunch()
	case edge.ProcessFailedRenderExited, edge.ProcessFailedRenderUnresponsive, edge.ProcessFailedFrameRenderExited:
		now := time.Now()
		recent := a.crashes[:0]
		for _, t := range a.crashes {
			if now.Sub(t) < time.Minute {
				recent = append(recent, t)
			}
		}
		a.crashes = append(recent, now)
		if len(a.crashes) >= 3 {
			go a.relaunch()
			return
		}
		a.w.Navigate(a.pageURL())
	}
}

// relaunch programı temiz bir kopyayla yeniden başlatır.
func (a *App) relaunch() {
	if a.relaunched && time.Since(a.started) < 60*time.Second {
		return
	}
	if !a.quitting.CompareAndSwap(false, true) {
		return
	}
	args := append([]string{"--relaunch"}, modeArgs(a.reopenMode())...)
	a.save()
	a.tray.Remove()
	os.Remove(a.path("session.json"))
	exe, _ := os.Executable()
	_ = exec.Command(exe, args...).Start()
	os.Exit(0)
}

// ---------------------------------------------------------------- tepsi

func (a *App) trayMenu() []winx.MenuItem {
	items := []winx.MenuItem{{Text: i18n.T("Open SaveHarbor"), Default: true, OnClick: a.show}}
	a.mu.Lock()
	type pg struct{ id, name string }
	var playing []pg
	for id := range a.running {
		if g, ok := a.data.Games[id]; ok {
			playing = append(playing, pg{id, g.Name})
		}
	}
	a.mu.Unlock()
	for _, p := range playing {
		id := p.id
		items = append(items, winx.MenuItem{Text: "▶  " + i18n.Tf("Playing %s", p.name), OnClick: func() { a.openGame(id) }})
	}
	if t := a.socialTrayText(); t != "" {
		items = append(items, winx.MenuItem{Text: t, OnClick: func() {
			a.w.Eval("location.hash = '#/friends'")
			a.show()
		}})
	}
	a.updMu.Lock()
	ready := a.upd.ready
	a.updMu.Unlock()
	if ready != nil {
		gameOpen := len(playing) > 0
		text := "⟳  " + i18n.Tf("Install update (v%s)", ready.Version)
		if gameOpen {
			text = "⟳  " + i18n.Tf("v%s installs when the game closes", ready.Version)
		}
		items = append(items, winx.MenuItem{Text: text, Disabled: gameOpen, OnClick: func() {
			m := ""
			if !a.winShown() {
				m = "tray"
			}
			go a.restartForUpdate(m)
		}})
	}
	items = append(items,
		winx.MenuItem{},
		winx.MenuItem{Text: i18n.T("Scan for games"), OnClick: func() { go a.scan() }},
		winx.MenuItem{Text: i18n.T("Upload pending backups to Drive"), Disabled: !a.drive.SignedIn(), OnClick: func() { go a.retryPending() }},
		winx.MenuItem{},
		winx.MenuItem{Text: i18n.T("Exit"), OnClick: func() {
			if a.confirmQuit() {
				a.quit()
			}
		}},
	)
	return items
}

func (a *App) trayTipLoop() {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-a.quitCh:
			return
		case <-t.C:
		}
		tip := "SaveHarbor"
		a.mu.Lock()
		for id, since := range a.running {
			if g, ok := a.data.Games[id]; ok {
				tip = "SaveHarbor — " + i18n.Tf("playing %s (%s)", g.Name, fmtDur(time.Since(since)))
				break
			}
		}
		if tip == "SaveHarbor" {
			for _, b := range a.busy {
				tip = "SaveHarbor — " + b
				break
			}
		}
		a.mu.Unlock()
		a.tray.SetTip(tip)
		a.flushDeferred()
	}
}

func (a *App) confirmQuit() bool {
	a.mu.Lock()
	n := len(a.running)
	a.mu.Unlock()
	if n == 0 {
		return true
	}
	return winx.MessageBoxOwner(a.hwnd, "SaveHarbor", i18n.T("A game is running right now. If you exit, play time won't be tracked and the save won't be backed up automatically when the game closes.\n\nExit anyway?"), winx.MB_YESNO|winx.MB_ICONWARNING|winx.MB_DEFBUTTON2) == winx.IDYES
}

var quitOnce sync.Once

// quit programı kapatır (her iş parçacığından çağrılabilir).
func (a *App) quit() {
	quitOnce.Do(func() {
		a.quitting.Store(true)
		close(a.quitCh)
		a.save()
		if a.w != nil {
			a.w.Dispatch(func() { a.w.Destroy() })
		} else {
			os.Exit(0)
		}
	})
}

// ---------------------------------------------------------------- kaldırma

const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\SaveHarbor`

func runUninstall(quiet bool) {
	if !quiet && winx.MessageBox(i18n.T("Uninstall SaveHarbor"), i18n.T("Remove SaveHarbor from your PC?\n\nYour save backups on Google Drive are not touched."), winx.MB_YESNO|winx.MB_ICONQUESTION) != winx.IDYES {
		return
	}
	delData := !quiet && winx.MessageBox(i18n.T("Uninstall SaveHarbor"), i18n.T("Also delete play times, settings and the save backups on this PC?\n\nIf you say No, you'll pick up where you left off if you install SaveHarbor again."), winx.MB_YESNO|winx.MB_ICONQUESTION|winx.MB_DEFBUTTON2) == winx.IDYES
	if callExisting("quit") {
		time.Sleep(1500 * time.Millisecond)
	}
	winx.KillRunning("SaveHarbor.exe")
	time.Sleep(time.Second) // WebView2 yardımcı süreçleri kapansın
	if serviceInstalled() { // Birlikte Oyna ağ servisi (yönetici izni ister)
		if err := (&App{net: &netClient{}}).uninstallNet(); err != nil && !quiet {
			pf := os.Getenv("ProgramFiles")
			if pf == "" {
				pf = `C:\Program Files`
			}
			// Uygulama klasörü birazdan silinecek: servisin kendi kopyasını göster (0.8.1).
			winx.MessageBox(i18n.T("Uninstall SaveHarbor"), err.Error()+i18n.T("\n\nYou can remove it later from a command prompt opened as administrator with:\n")+"\""+filepath.Join(pf, "SaveHarbor", "Net", "saveharbor-net.exe")+"\" uninstall", winx.MB_ICONWARNING)
		}
	}
	os.Remove(winx.DesktopShortcut())
	os.Remove(winx.StartMenuShortcut())
	_ = winx.SetAutostart("SaveHarbor", "", false)
	winx.RegDeleteTree(winx.HKCU, uninstallKey)
	d := dataDir()
	if delData {
		_ = os.RemoveAll(d)
	} else {
		_ = os.RemoveAll(filepath.Join(d, "webview"))
		os.Remove(filepath.Join(d, "session.json"))
	}
	if !quiet {
		winx.MessageBox("SaveHarbor", i18n.T("SaveHarbor has been uninstalled. See you!"), winx.MB_ICONINFORMATION)
	}
	dir := winx.ExeDir()
	if strings.EqualFold(filepath.Base(dir), "SaveHarbor") {
		winx.DeleteLater(dir)
	}
}
