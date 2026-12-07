// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"saveharbor/internal/i18n"
	"saveharbor/internal/winx"
)

// Hata raporlama (0.9.1).
//
//   - Günlük: %APPDATA%\SaveHarbor\logs\saveharbor.log (bildirimler, hatalar, açılış/kapanış).
//     1 MB'ı geçince bir öncekine (saveharbor.old.log) döner.
//   - Çökme: Go'nun çökme çıktısı logs\crash-current.txt'ye yazılır (debug.SetCrashOutput). Bir sonraki
//     açılışta doluysa crash-<tarih>.txt olur ve arayüzde "SaveHarbor beklenmedik şekilde kapandı" çubuğu çıkar.
//   - "Sorun bildir": son günlük + varsa çökme + kullanıcının yazdığı, kişisel bilgiler (e-posta, kullanıcı
//     klasörü, Google anahtarları) silinerek tek bir metin olur; panoya kopyalanır ve GitHub Issues açılır.
//   - Sentry (isteğe bağlı): sentry.json'a DSN yazılırsa çökme raporu kullanıcı izin verince (ya da "hep gönder"
//     seçiliyse) Sentry'ye gider. DSN boşsa hiçbir şey gönderilmez.

const (
	issuesURL   = "https://github.com/mehmetonurlu/saveharbor/issues/new"
	logMax      = 1 << 20
	logLines    = 250
	crashKeep   = 5
	crashMaxLen = 64 << 10
)

//go:embed sentry.json
var sentryJSON []byte

type crashInfo struct {
	File    string    `json:"file"`
	At      time.Time `json:"at"`
	Summary string    `json:"summary"`
	text    string
}

var (
	diagMu       sync.Mutex
	pendingCrash *crashInfo
	logWriter    *cappedWriter
)

func logDir() string {
	d := filepath.Join(dataDir(), "logs")
	_ = os.MkdirAll(d, 0o755)
	return d
}

// cappedWriter bir oturumda günlüğün şişmesini engeller.
type cappedWriter struct {
	mu      sync.Mutex
	f       *os.File
	written int64
}

func (w *cappedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil || w.written > 4*logMax {
		return len(p), nil
	}
	n, err := w.f.Write(p)
	w.written += int64(n)
	return len(p), err
}

// initDiag tek kopya kilidi alındıktan sonra, programın en başında çağrılır.
func initDiag() {
	dir := logDir()
	lp := filepath.Join(dir, "saveharbor.log")
	if st, err := os.Stat(lp); err == nil && st.Size() > logMax {
		_ = os.Rename(lp, filepath.Join(dir, "saveharbor.old.log"))
	}
	if f, err := os.OpenFile(lp, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		logWriter = &cappedWriter{f: f}
		log.SetOutput(logWriter)
		log.SetFlags(log.Ldate | log.Ltime)
	}
	log.Printf("---- SaveHarbor %s start (%s, %s)", AppVersion, runtime.GOOS, windowsVersion())

	// Önceki açılışın çökme çıktısı: doluysa sakla, sonra yeni (boş) dosyayı aç.
	cur := filepath.Join(dir, "crash-current.txt")
	if b, err := os.ReadFile(cur); err == nil && len(bytes.TrimSpace(b)) > 0 {
		st, _ := os.Stat(cur)
		at := time.Now()
		if st != nil {
			at = st.ModTime()
		}
		name := "crash-" + at.Format("2006-01-02_15-04-05") + ".txt"
		if os.Rename(cur, filepath.Join(dir, name)) == nil {
			pendingCrash = &crashInfo{File: name, At: at, Summary: crashSummary(string(b)), text: trimCrash(string(b))}
			log.Printf("previous run crashed: %s (%s)", name, pendingCrash.Summary)
		}
	}
	if f, err := os.OpenFile(cur, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644); err == nil {
		_ = debug.SetCrashOutput(f, debug.CrashOptions{})
		f.Close() // SetCrashOutput kendi kopyasını tutar
	}
	pruneCrashes(dir)
}

func pruneCrashes(dir string) {
	m, _ := filepath.Glob(filepath.Join(dir, "crash-2*.txt"))
	sort.Sort(sort.Reverse(sort.StringSlice(m)))
	for i, p := range m {
		if i >= crashKeep {
			os.Remove(p)
		}
	}
}

func trimCrash(s string) string {
	if len(s) > crashMaxLen {
		s = s[:crashMaxLen] + "\n…"
	}
	return s
}

// crashSummary çökme çıktısının ilk anlamlı satırı ("panic: runtime error: …").
func crashSummary(s string) string {
	for _, ln := range strings.Split(s, "\n") {
		ln = strings.TrimSpace(ln)
		if strings.HasPrefix(ln, "panic:") || strings.HasPrefix(ln, "fatal error:") {
			if len(ln) > 160 {
				ln = ln[:160] + "…"
			}
			return ln
		}
	}
	return "crash"
}

// windowsVersion "Windows 11 Pro 23H2 (22631)" gibi.
func windowsVersion() string {
	const k = `SOFTWARE\Microsoft\Windows NT\CurrentVersion`
	name := winx.RegString(winx.HKLM, k, "ProductName", winx.KEY_WOW64_64KEY)
	build := winx.RegString(winx.HKLM, k, "CurrentBuild", winx.KEY_WOW64_64KEY)
	disp := winx.RegString(winx.HKLM, k, "DisplayVersion", winx.KEY_WOW64_64KEY)
	if b := build; b != "" {
		var n int
		fmt.Sscan(b, &n)
		if n >= 22000 { // ProductName hâlâ "Windows 10" der
			name = strings.Replace(name, "Windows 10", "Windows 11", 1)
		}
	}
	s := strings.TrimSpace(name + " " + disp)
	if build != "" {
		s += " (" + build + ")"
	}
	if s == "" {
		s = "Windows"
	}
	return s
}

// ---------------------------------------------------------------- kişisel bilgileri silme

var (
	reEmail  = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	reGToken = regexp.MustCompile(`\b(ya29\.[A-Za-z0-9_\-\.]+|1//[A-Za-z0-9_\-]{20,}|eyJ[A-Za-z0-9_\-]+\.[A-Za-z0-9_\-]+\.[A-Za-z0-9_\-]+|GOCSPX-[A-Za-z0-9_\-]+|AIza[A-Za-z0-9_\-]{30,})`)
	// C:\Users\ad, C:/Users/ad ve JSON/%q içindeki C:\\Users\\ad biçimleri (0.9.2)
	reUserDir = regexp.MustCompile(`(?i)([A-Z]:(?:\\{1,2}|/)Users(?:\\{1,2}|/))[^\\/:*?"<>|\r\n]+`)
)

// redact rapordan e-posta, Google anahtarları ve kullanıcı adı (C:\Users\<ad>) gibi bilgileri siler.
func redact(s string) string {
	s = reGToken.ReplaceAllString(s, "<token>")
	s = reEmail.ReplaceAllString(s, "<email>")
	s = reUserDir.ReplaceAllString(s, "${1}<user>")
	if h, err := os.Hostname(); err == nil && len(h) > 2 {
		// Windows bilgisayar adı yerine göre büyük ya da küçük harfle geçer ("MEHMETPC", "mehmetpc").
		s = regexp.MustCompile(`(?i)`+regexp.QuoteMeta(h)).ReplaceAllString(s, "<pc>")
	}
	return s
}

func tailLines(p string, n int) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// ---------------------------------------------------------------- rapor

func (a *App) buildReport(what string, withLog bool, crash *crashInfo) string {
	var b strings.Builder
	a.mu.Lock()
	games := len(a.data.Games)
	lang := a.data.Settings.Language
	a.mu.Unlock()
	fmt.Fprintf(&b, "SaveHarbor problem report\n\n")
	fmt.Fprintf(&b, "- Version: %s\n- Windows: %s\n- Language: %s\n- Games in library: %d\n- Google signed in: %v\n- Started from: %s\n- Time: %s\n",
		AppVersion, windowsVersion(), lang, games, a.drive.SignedIn(), launchKind(), time.Now().Format(time.RFC3339))
	if what = strings.TrimSpace(what); what != "" {
		fmt.Fprintf(&b, "\n## What happened\n\n%s\n", what)
	}
	if crash != nil && crash.text != "" {
		fmt.Fprintf(&b, "\n## Crash (%s)\n\n```\n%s\n```\n", crash.At.Format(time.RFC3339), strings.TrimSpace(crash.text))
	}
	if withLog {
		dir := logDir()
		l := tailLines(filepath.Join(dir, "saveharbor.log"), logLines)
		if strings.Count(l, "\n") < 40 {
			l = tailLines(filepath.Join(dir, "saveharbor.old.log"), 80) + "\n" + l
		}
		fmt.Fprintf(&b, "\n## Log (last lines)\n\n```\n%s\n```\n", strings.TrimSpace(l))
	}
	return redact(b.String())
}

func (a *App) hReport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text  string `json:"text"`
		Log   bool   `json:"log"`
		Crash bool   `json:"crash"`
	}
	readBody(r, &req)
	var crash *crashInfo
	if req.Crash {
		crash = a.lastCrash()
	}
	rep := a.buildReport(req.Text, req.Log, crash)
	name := "report-" + time.Now().Format("2006-01-02_15-04-05") + ".txt"
	p := filepath.Join(logDir(), name)
	_ = os.WriteFile(p, []byte(rep), 0o644)
	title := "Problem: " + firstLine(req.Text, 70)
	if crash != nil {
		title = "Crash: " + firstLine(crash.Summary, 70)
	}
	// Adres çok uzun olmasın: gövdeye özet ve kısaltılmış rapor; tamamı panoda ve dosyada.
	u := issueURL(title, rep)
	log.Printf("problem report prepared: %s", name)
	writeJSON(w, map[string]any{"report": rep, "file": p, "issueUrl": u, "sentry": sentryDSN() != ""})
}

// issueURL GitHub'ın "yeni sorun" adresi. Adres en fazla ~8 KB olabildiği için gövde kodlanmış
// hâliyle sınırın altına inene kadar (UTF-8 harfini bölmeden) kısaltılır (0.9.2; önceden 5000 harf
// kesiliyordu, Türkçe harfler ve satır sonları kodlanınca adres 15 KB'ı bulabiliyordu).
func issueURL(title, rep string) string {
	const maxURL = 7500
	base := issuesURL + "?title=" + url.QueryEscape(title) + "&body="
	note := "\n…\n\n(" + i18n.T("The full report was copied to the clipboard; paste it here in place of this text.") + ")"
	body := rep
	for n := len(rep); len(base)+len(url.QueryEscape(body)) > maxURL && n > 0; {
		n = n * 3 / 4
		for n > 0 && !utf8.RuneStart(rep[n]) {
			n--
		}
		body = rep[:n] + note
	}
	return base + url.QueryEscape(body)
}

func firstLine(s string, n int) string {
	s = strings.TrimSpace(strings.SplitN(strings.TrimSpace(s), "\n", 2)[0])
	if s == "" {
		return "SaveHarbor " + AppVersion
	}
	if r := []rune(s); len(r) > n {
		s = string(r[:n]) + "…"
	}
	return s
}

func (a *App) lastCrash() *crashInfo {
	diagMu.Lock()
	defer diagMu.Unlock()
	if a.crash != nil {
		return a.crash
	}
	// Çubuk kapatılmış olsa da en son çökme rapora eklenebilsin.
	m, _ := filepath.Glob(filepath.Join(logDir(), "crash-2*.txt"))
	if len(m) == 0 {
		return nil
	}
	sort.Strings(m)
	p := m[len(m)-1]
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	st, _ := os.Stat(p)
	ci := &crashInfo{File: filepath.Base(p), Summary: crashSummary(string(b)), text: trimCrash(string(b))}
	if st != nil {
		ci.At = st.ModTime()
	}
	return ci
}

// crashView arayüzdeki "beklenmedik şekilde kapandı" çubuğu için (nil: gösterme).
func (a *App) crashView() *crashInfo {
	diagMu.Lock()
	defer diagMu.Unlock()
	if a.crash == nil || time.Since(a.crash.At) > 7*24*time.Hour {
		return nil
	}
	a.mu.Lock()
	seen := a.data.Settings.CrashSeen
	a.mu.Unlock()
	if seen == a.crash.File {
		return nil
	}
	return a.crash
}

// hCrash çökme çubuğundaki seçim: "send" (Sentry'ye gönder), "dismiss".
func (a *App) hCrash(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action string `json:"action"`
		Always bool   `json:"always"`
	}
	readBody(r, &req)
	c := a.crashView()
	a.mu.Lock()
	if c != nil {
		a.data.Settings.CrashSeen = c.File
	}
	if req.Always {
		a.data.Settings.CrashAuto = true
	}
	a.touch()
	a.mu.Unlock()
	a.save()
	if req.Action == "send" && c != nil {
		if err := a.sendSentry(c); err != nil {
			writeErr(w, err)
			return
		}
	}
	writeJSON(w, ok())
}

// autoCrashReport "hep gönder" seçiliyse açılışta yeni çökmeyi sormadan gönderir.
func (a *App) autoCrashReport() {
	c := a.crashView()
	if c == nil || !a.settings().CrashAuto || sentryDSN() == "" {
		return
	}
	if a.sendSentry(c) == nil {
		a.mu.Lock()
		a.data.Settings.CrashSeen = c.File
		a.touch()
		a.mu.Unlock()
		a.save()
	}
}

// ---------------------------------------------------------------- Sentry (isteğe bağlı)

func sentryDSN() string {
	var c struct {
		DSN string `json:"dsn"`
	}
	_ = json.Unmarshal(sentryJSON, &c)
	return strings.TrimSpace(c.DSN)
}

// sendSentry çökmeyi Sentry'nin "envelope" arayüzüyle yollar. Rapor önce redact'ten geçer.
func (a *App) sendSentry(c *crashInfo) error {
	dsn := sentryDSN()
	if dsn == "" {
		return i18n.E("automatic crash reports aren't set up in this version; use \"Report a problem\" instead")
	}
	u, err := url.Parse(dsn)
	if err != nil || u.User == nil || u.Host == "" {
		return i18n.E("invalid crash report address")
	}
	key := u.User.Username()
	project := strings.Trim(u.Path, "/")
	endpoint := fmt.Sprintf("%s://%s/api/%s/envelope/", u.Scheme, u.Host, project)
	idb := make([]byte, 16)
	_, _ = rand.Read(idb)
	eid := hex.EncodeToString(idb)
	text := redact(c.text)
	event := map[string]any{
		"event_id":    eid,
		"timestamp":   c.At.UTC().Format(time.RFC3339),
		"platform":    "go",
		"level":       "fatal",
		"release":     "saveharbor@" + AppVersion,
		"environment": "production",
		"contexts":    map[string]any{"os": map[string]any{"name": "Windows", "version": windowsVersion()}},
		"tags":        map[string]string{"lang": i18n.Lang()},
		"exception": map[string]any{"values": []map[string]any{{
			"type": "panic", "value": c.Summary, "mechanism": map[string]any{"type": "go.panic", "handled": false},
		}}},
		"extra": map[string]any{"crash": text},
	}
	eb, _ := json.Marshal(event)
	hb, _ := json.Marshal(map[string]any{"event_id": eid, "dsn": dsn, "sent_at": time.Now().UTC().Format(time.RFC3339)})
	var body bytes.Buffer
	body.Write(hb)
	body.WriteString("\n")
	body.WriteString(`{"type":"event","length":` + fmt.Sprint(len(eb)) + "}\n")
	body.Write(eb)
	body.WriteString("\n")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "POST", endpoint, &body)
	req.Header.Set("Content-Type", "application/x-sentry-envelope")
	req.Header.Set("X-Sentry-Auth", "Sentry sentry_version=7, sentry_client=saveharbor/"+AppVersion+", sentry_key="+key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 300 {
		return i18n.Errf("crash report wasn't accepted: %s", resp.Status)
	}
	log.Printf("crash report sent (%s)", c.File)
	return nil
}

func (a *App) diagRoutes(api func(string, http.HandlerFunc)) {
	api("POST /api/diag/report", a.hReport)
	api("POST /api/diag/crash", a.hCrash)
	api("POST /api/diag/open-logs", func(w http.ResponseWriter, r *http.Request) {
		_ = winx.ShellOpen(logDir())
		writeJSON(w, ok())
	})
}
