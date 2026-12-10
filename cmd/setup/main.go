// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

// SaveHarbor setup wizard (SaveHarbor-Setup.exe).
// Hızlı İndir'in kurulumundan uyarlandı: WebView2 penceresi, adım adım günlük, güncelleme modu.
// Program kullanıcının kendi klasörüne, yönetici izni olmadan kurulur. 0.8.2'den beri isteğe bağlı
// Birlikte Oyna bileşeni (ağ servisi) için Windows bir kez yönetici izni sorar (net.go).
package main

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	webview2 "github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"

	"saveharbor/internal/i18n"
	"saveharbor/internal/update"
	"saveharbor/internal/winx"
)

const (
	version      = "1.1.0"
	iconID       = 1
	uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\SaveHarbor`
)

//go:embed payload.zip
var payload []byte

//go:embed setup.html
var page string

//go:embed icon.png
var iconPNG []byte

func init() { runtime.LockOSThread() }

type options struct {
	Dir       string `json:"dir"`
	Desktop   bool   `json:"desktop"`
	Autostart bool   `json:"autostart"`
	Net       bool   `json:"net"`  // Birlikte Oyna bileşenini kur/güncelle (0.8.2)
	Lang      string `json:"lang"` // interface language chosen in the wizard (0.9.0)
	// Library: "auto" (every game found goes into the library) or "manual" (the user adds the games they
	// want; recommended). Asked on new installs only; empty on updates, which keep the current setting (0.9.3).
	Library string `json:"library"`
}

var (
	w          webview2.WebView
	hwnd       uintptr
	busy       sync.Mutex
	finalDir   string
	installing atomic.Bool
)

// js Go'dan arayüzdeki bir fonksiyonu çağırır.
func js(f string, args ...any) {
	parts := make([]string, len(args))
	for i, a := range args {
		b, _ := json.Marshal(a)
		parts[i] = string(b)
	}
	code := f + "(" + strings.Join(parts, ",") + ")"
	w.Dispatch(func() { w.Eval(code) })
}

func installedDir() string { return winx.RegString(winx.HKCU, uninstallKey, "InstallLocation", 0) }

func defaultDir() string {
	if d := installedDir(); d != "" {
		return d
	}
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "SaveHarbor")
}

func normalizeDir(d string) string {
	d = filepath.Clean(strings.TrimSpace(d))
	if !strings.EqualFold(filepath.Base(d), "SaveHarbor") {
		d = filepath.Join(d, "SaveHarbor")
	}
	return d
}

func main() {
	// The wizard starts in the language SaveHarbor already uses on this PC, otherwise in English.
	// Message boxes shown before the window opens use the Windows language when nothing is saved yet.
	startLang = i18n.FromDataFile(filepath.Join(os.Getenv("APPDATA"), "SaveHarbor", "data.json"))
	if startLang != "" {
		i18n.Set(startLang)
	} else {
		i18n.Set(i18n.Detect())
	}
	if v, err := webviewloader.GetInstalledVersion(); err != nil || v == "" {
		if winx.MessageBox(i18n.T("SaveHarbor Setup"), i18n.T("Setup needs Microsoft Edge WebView2 (built into Windows 11, usually installed on Windows 10).\n\nOpen the download page? Run setup again after installing it."), winx.MB_YESNO|winx.MB_ICONWARNING) == winx.IDYES {
			_ = winx.ShellOpen(winx.WebView2DownloadURL)
		}
		return
	}
	tmp, _ := os.MkdirTemp("", "saveharbor-setup")
	defer os.RemoveAll(tmp)

	os.Setenv("WEBVIEW2_DEFAULT_BACKGROUND_COLOR", "FF09090B")
	width, height := winx.ScaleDPI(820), winx.ScaleDPI(580)
	w = webview2.NewWithOptions(webview2.WebViewOptions{
		DataPath:  tmp,
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title: i18n.T("SaveHarbor Setup"), Width: uint(width), Height: uint(height), IconId: iconID, Center: true,
		},
	})
	if w == nil {
		winx.MessageBox(i18n.T("SaveHarbor Setup"), i18n.T("The setup window couldn't open (WebView2 error)."), winx.MB_ICONERROR)
		return
	}
	hwnd = uintptr(w.Window())
	w.SetSize(width, height, webview2.HintFixed)
	winx.SetTitleBarDark(hwnd)

	webview2.CloseHandler = func() bool {
		if installing.Load() {
			return winx.MessageBoxOwner(hwnd, i18n.T("SaveHarbor Setup"), i18n.T("Setup is still running. Close anyway?"), winx.MB_YESNO|winx.MB_ICONWARNING) != winx.IDYES
		}
		return false
	}

	w.Bind("setupInfo", func() map[string]any {
		existing := winx.RegString(winx.HKCU, uninstallKey, "DisplayVersion", 0)
		lang := startLang
		if lang == "" {
			lang = "en" // English first; Turkish is offered as the second language
		}
		i18n.Set(lang)
		// The window was created with the pre-window language (Windows' on a first install); match the page.
		go w.Dispatch(func() { w.SetTitle(i18n.T("SaveHarbor Setup")) })
		libMode, libGames := currentLibrary()
		return map[string]any{"version": version, "dir": defaultDir(), "existing": existing,
			"net": netAction(), "netVer": netServiceVersion(), "lang": lang,
			"libraryMode": libMode, "libraryGames": libGames}
	})
	w.Bind("setLanguage", func(l string) {
		i18n.Set(l)
		go w.Dispatch(func() { w.SetTitle(i18n.T("SaveHarbor Setup")) })
	})
	w.Bind("pickDir", func(cur string) {
		go func() {
			start := filepath.Dir(cur)
			if _, err := os.Stat(start); err != nil {
				start = ""
			}
			if p := winx.PickFolder(hwnd, i18n.T("Choose the folder to install SaveHarbor in"), start); p != "" {
				js("onPicked", normalizeDir(p))
			}
		}()
	})
	w.Bind("install", func(o options) {
		if !busy.TryLock() {
			return
		}
		installing.Store(true)
		go func() {
			defer busy.Unlock()
			err := install(o)
			installing.Store(false)
			if err != nil {
				js("installFailed", err.Error())
				return
			}
			js("installDone")
		}()
	})
	w.Bind("finishSetup", func(launch bool) {
		if launch && finalDir != "" {
			cmd := exec.Command(filepath.Join(finalDir, "SaveHarbor.exe"))
			cmd.Dir = finalDir
			_ = cmd.Start()
		}
		w.Terminate()
	})
	w.SetHtml(strings.Replace(page, "{{ICON}}", "data:image/png;base64,"+base64.StdEncoding.EncodeToString(iconPNG), -1))
	w.Run()
}

func step(id, text, state string) { js("logStep", id, text, state) }

// stopRunning açık SaveHarbor'a "kapan" der, gerekirse sonlandırır.
func stopRunning() {
	b, err := os.ReadFile(filepath.Join(os.Getenv("APPDATA"), "SaveHarbor", "session.json"))
	if err == nil {
		var s struct {
			Port  int    `json:"port"`
			Token string `json:"token"`
		}
		if json.Unmarshal(b, &s) == nil && s.Port > 0 {
			req, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/api/quit", s.Port), bytes.NewReader(nil))
			req.Header.Set("X-SH-Token", s.Token)
			c := &http.Client{Timeout: 3 * time.Second}
			if r, err := c.Do(req); err == nil {
				r.Body.Close()
				time.Sleep(1500 * time.Millisecond)
			}
		}
	}
	winx.KillRunning("SaveHarbor.exe")
	time.Sleep(500 * time.Millisecond)
}

func install(o options) error {
	// Boşluk denetimi normalizeDir'den ÖNCE: normalizeDir("") "SaveHarbor" (göreli yol) döndürdüğü için
	// eskiden buradaki denetim hiç çalışmıyordu.
	dir := strings.TrimSpace(o.Dir)
	if dir == "" {
		dir = defaultDir()
	}
	dir = normalizeDir(dir)
	if !filepath.IsAbs(dir) {
		return i18n.Errf("invalid install folder: %q (choose a folder with \"Change\")", dir)
	}
	finalDir = dir
	js("setProgress", 2, i18n.T("Preparing…"))

	step("stop", i18n.T("Closing SaveHarbor if it's open"), "run")
	stopRunning()
	step("stop", i18n.T("Program closed"), "ok")
	js("setProgress", 10, "")

	step("files", i18n.T("Copying files"), "run")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return i18n.Errf("couldn't create the folder: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		return err
	}
	var total, done int64
	for _, f := range zr.File {
		total += int64(f.UncompressedSize64)
	}
	for _, f := range zr.File {
		target := filepath.Join(dir, filepath.FromSlash(f.Name))
		if !strings.HasPrefix(target, dir+string(os.PathSeparator)) {
			continue
		}
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(target, 0o755)
			continue
		}
		_ = os.MkdirAll(filepath.Dir(target), 0o755)
		if err := extract(f, target); err != nil {
			return i18n.Errf("couldn't write %s: %v (if SaveHarbor is open, close it and try again)", f.Name, err)
		}
		done += int64(f.UncompressedSize64)
		js("setProgress", 10+float64(done)*60/float64(max(total, 1)), i18n.T("Copying: ")+filepath.Base(f.Name))
	}
	os.Remove(filepath.Join(dir, "SaveHarbor.ico")) // v0.1'den kalan
	step("files", i18n.T("Files copied"), "ok")
	saveLanguage(o.Lang)
	saveLibraryMode(o.Library)
	exe := filepath.Join(dir, "SaveHarbor.exe")

	step("reg", i18n.T("Creating shortcuts and registry entries"), "run")
	js("setProgress", 75, i18n.T("Creating shortcuts…"))
	desc := i18n.T("SaveHarbor - game library and cloud saves")
	icon := themeIconIndex() // 0.9.6: Liman temasını kullanan birinde kısayol Liman ikonuyla kalsın
	if err := winx.CreateShortcutIcon(winx.StartMenuShortcut(), exe, "", dir, exe, icon, desc); err != nil {
		step("reg", i18n.T("Couldn't create the Start menu shortcut"), "warn")
	}
	if o.Desktop {
		_ = winx.CreateShortcutIcon(winx.DesktopShortcut(), exe, "", dir, exe, icon, desc)
	} else {
		os.Remove(winx.DesktopShortcut())
	}
	_ = winx.SetAutostart("SaveHarbor", `"`+exe+`" --tray`, o.Autostart)
	js("setProgress", 90, i18n.T("Registering with Windows…"))
	reg := map[string]string{
		"DisplayName":          "SaveHarbor",
		"DisplayVersion":       version,
		"Publisher":            "Mehmet Onurlu",
		"DisplayIcon":          exe + "," + strconv.Itoa(icon),
		"InstallLocation":      dir,
		"UninstallString":      `"` + exe + `" --uninstall`,
		"QuietUninstallString": `"` + exe + `" --uninstall --quiet`,
		"Comments":             i18n.T("Game library, play time tracking and Google Drive save backup"),
		"InstallDate":          time.Now().Format("20060102"),
	}
	for k, v := range reg {
		if err := winx.RegSetString(winx.HKCU, uninstallKey, k, v); err != nil {
			return i18n.Errf("couldn't register with Windows: %v", err)
		}
	}
	_ = winx.RegSetDWORD(winx.HKCU, uninstallKey, "NoModify", 1)
	_ = winx.RegSetDWORD(winx.HKCU, uninstallKey, "NoRepair", 1)
	_ = winx.RegSetDWORD(winx.HKCU, uninstallKey, "EstimatedSize", dirSizeKB(dir))
	step("reg", i18n.T("Shortcuts and registry entries ready"), "ok")

	switch act := netAction(); {
	case act == update.NetCurrent:
		step("net", i18n.T("Play Together component is already up to date"), "ok")
	case o.Net:
		text := i18n.T("Installing the Play Together component — Windows will ask for permission")
		if act == update.NetUpdate {
			text = i18n.T("Updating the Play Together component — Windows will ask for permission")
		}
		step("net", text, "run")
		js("setProgress", 94, i18n.T("Click Yes in Windows' permission window…"))
		switch err := installNet(dir); {
		case err == nil:
			step("net", i18n.T("Play Together component ready"), "ok")
		case errors.Is(err, winx.ErrCancelled):
			step("net", i18n.T("Play Together wasn't installed (permission not granted). You can install it later in SaveHarbor under Settings → Play Together."), "warn")
		default:
			step("net", i18n.Tf("Play Together couldn't be installed: %s. SaveHarbor is installed anyway; you can try again under Settings → Play Together.", err.Error()), "warn")
		}
	default:
		step("net", i18n.T("Play Together skipped (you can install it under Settings → Play Together)"), "ok")
	}
	js("setProgress", 100, i18n.T("Done"))
	return nil
}

func extract(f *zip.File, target string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	tmp := target + ".new"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, rc)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	if _, err := os.Stat(target); err == nil {
		old := target + ".old"
		os.Remove(old)
		if err := os.Rename(target, old); err != nil {
			os.Remove(tmp)
			return err
		}
		defer os.Remove(old)
	}
	return os.Rename(tmp, target)
}

func dirSizeKB(dir string) uint32 {
	var n int64
	_ = filepath.Walk(dir, func(_ string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			n += info.Size()
		}
		return nil
	})
	return uint32(n / 1024)
}

var startLang string // language SaveHarbor already uses on this PC ("" on a first install)

// saveLanguage hands the wizard's language to SaveHarbor, which reads it on its next start.
func saveLanguage(l string) {
	if l = i18n.Normalize(l); l == "" {
		return
	}
	d := filepath.Join(os.Getenv("APPDATA"), "SaveHarbor")
	_ = os.MkdirAll(d, 0o755)
	_ = os.WriteFile(filepath.Join(d, "language.txt"), []byte(l), 0o644)
}

// currentLibrary reads how SaveHarbor on this PC builds its library and how many games are in it,
// so an update can offer the choice again with the current setting picked (0.9.5).
func currentLibrary() (mode string, games int) {
	b, err := os.ReadFile(filepath.Join(os.Getenv("APPDATA"), "SaveHarbor", "data.json"))
	if err != nil {
		return "", 0
	}
	var d struct {
		Settings struct {
			LibraryMode string `json:"libraryMode"`
		} `json:"settings"`
		Games map[string]json.RawMessage `json:"games"`
	}
	if json.Unmarshal(b, &d) != nil {
		return "", 0
	}
	return d.Settings.LibraryMode, len(d.Games)
}

// themeIconIndex is the icon SaveHarbor's shortcuts use for the theme picked in the app (0.9.6):
// 0 classic, 1 Harbor (the second icon group in SaveHarbor.exe).
func themeIconIndex() int {
	b, err := os.ReadFile(filepath.Join(os.Getenv("APPDATA"), "SaveHarbor", "data.json"))
	if err != nil {
		return 0
	}
	var d struct {
		Settings struct {
			Theme string `json:"theme"`
		} `json:"settings"`
	}
	if json.Unmarshal(b, &d) == nil && d.Settings.Theme == "harbor" {
		return 1
	}
	return 0
}

// saveLibraryMode hands the wizard's library choice to SaveHarbor, which reads it on its next start.
// New installs and updates both ask (0.9.5); picking "manual" over an automatic library starts it over.
func saveLibraryMode(m string) {
	if m != "auto" && m != "manual" {
		return
	}
	d := filepath.Join(os.Getenv("APPDATA"), "SaveHarbor")
	_ = os.MkdirAll(d, 0o755)
	_ = os.WriteFile(filepath.Join(d, "library-mode.txt"), []byte(m), 0o644)
}
