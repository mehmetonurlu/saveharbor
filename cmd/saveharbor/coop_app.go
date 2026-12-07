// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package main

// Birlikte Oyna (0.8.0): arkadaşla aynı LAN oyununu internetten, ücretsiz oynama.
// Akış ve kurallar internal/coop'ta; ağ işini saveharbor-net servisi yapar. Burada:
// uygulamaya bağlama, bildirim kartları, yerel API, overlay (kısayolla açılan arkadaş
// paneli), LAN destek bilgisi ve servisin güncellenmesi.

import (
	"context"
	_ "embed"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"saveharbor/internal/coop"
	"saveharbor/internal/core"
	"saveharbor/internal/i18n"
	"saveharbor/internal/netproto"
	"saveharbor/internal/social"
	"saveharbor/internal/update"
	"saveharbor/internal/vip"
	"saveharbor/internal/winx"
)

//go:embed lan-oyunlar.json
var lanListJSON []byte

// LanListURL güncel LAN listesi (GitHub Pages; güncelleme çıkarmadan büyür).
const LanListURL = "https://mehmetonurlu.github.io/saveharbor/lan-oyunlar.json"

type coopRuntime struct {
	mu        sync.Mutex
	rev       int64
	lan       map[string]core.LanInfo
	ovl       *winx.OverlayState
	hotKey    string // şu an kayıtlı kısayol ("" yok)
	hotFail   string // kaydedilemeyen kısayol (başka bir program almış): bir süre tekrar denenmez
	hotFailAt time.Time
	gameHwnd  uintptr // en son önde görülen oyun penceresi
	restored  bool
	pcgwBusy  map[string]bool
	pcgwFail  map[string]time.Time // son başarısız PCGamingWiki sorgusu (internet yok / sunucu hatası): 1 saat bekle
	netUpdTry bool
	netOld    string // servis eski ve kendini güncelleyecek paket yok: Ayarlar'da "Güncelle" (UAC) gösterilir (0.8.1)
}

func (a *App) coopBump() {
	a.cr.mu.Lock()
	a.cr.rev++
	a.cr.mu.Unlock()
}

func (a *App) coopRev() int64 {
	a.cr.mu.Lock()
	defer a.cr.mu.Unlock()
	return a.cr.rev
}

type socAdapter struct{ s *social.Service }

func (x socAdapter) UID() string { return x.s.UID() }
func (x socAdapter) SendCoop(ctx context.Context, to, sid string, o social.Offer) error {
	return x.s.SendCoop(ctx, to, sid, o)
}
func (x socAdapter) ForgetCoop(ctx context.Context, sid string) error {
	return x.s.ForgetCoop(ctx, sid)
}
func (x socAdapter) ClaimIP(ctx context.Context, gen func(int) netip.Addr) (netip.Addr, error) {
	return x.s.ClaimIP(ctx, gen)
}
func (x socAdapter) NetConfig(ctx context.Context) (social.NetCfg, error) { return x.s.NetConfig(ctx) }
func (x socAdapter) IDToken(ctx context.Context) (string, error)          { return x.s.C.IDToken(ctx) }

// initCoop initSocial'dan sonra çağrılır.
func (a *App) initCoop() {
	a.cr = &coopRuntime{pcgwBusy: map[string]bool{}, pcgwFail: map[string]time.Time{}}
	if m, err := core.ParseLanList(lanListJSON); err == nil {
		a.cr.lan = m
	}
	if b, err := os.ReadFile(a.path("lan-oyunlar.json")); err == nil {
		if m, err := core.ParseLanList(b); err == nil {
			a.cr.lan = m
		}
	}
	a.net = &netClient{}
	a.coop = &coop.Manager{S: socAdapter{a.soc}, N: a.net, Game: a.coopGame,
		LocalAddrs: localAddrSummary, OnChange: a.coopBump, Notify: a.coopNotify,
		Now: func() time.Time { return a.soc.C.ServerNow() }} // davet zamanı sunucu saatiyle yazılır (0.8.1)
}

// localAddrSummary makinenin IP adreslerinin özeti (Wi-Fi değişti/uykudan uyandı mı diye).
func localAddrSummary() string {
	var s []string
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok {
				if ip, ok := netip.AddrFromSlice(n.IP); ok && !vip.Net.Contains(ip.Unmap()) && !ip.IsLinkLocalUnicast() {
					s = append(s, ip.Unmap().String())
				}
			}
		}
	}
	sort.Strings(s)
	return strings.Join(s, ",")
}

// lanFor bir oyunun LAN bilgisi (elle işaret > liste > PCGamingWiki).
func (a *App) lanFor(name, user, pcgw string) core.LanInfo {
	if a.cr == nil {
		return core.ResolveLan(name, user, pcgw, nil)
	}
	a.cr.mu.Lock()
	list := a.cr.lan
	a.cr.mu.Unlock()
	return core.ResolveLan(name, user, pcgw, list)
}

// coopGame şu an oynanan oyun (arkadaşlara gösterilenle aynı).
func (a *App) coopGame() coop.Game {
	st := a.playStatus()
	return coop.Game{Key: st.GameKey, Name: st.Game, Lan: st.Lan, Store: st.Store}
}

// coopLoop saniyede bir: gelen kutusunu toparla, süreler, servis durumu, kısayol.
func (a *App) coopLoop() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	hk := time.NewTicker(300 * time.Millisecond)
	defer hk.Stop()
	lanAt := time.Time{}
	for {
		select {
		case <-a.quitCh:
			return
		case <-hk.C:
			a.hotkeyWatch()
			continue
		case <-t.C:
		}
		v := a.soc.View()
		if !v.Ready {
			continue
		}
		a.cr.mu.Lock()
		first := !a.cr.restored
		a.cr.restored = true
		a.cr.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		if first {
			a.coop.Restore(ctx, a.soc.CoopInbox())
			go a.netUpdateMaybe()
		}
		a.coop.Tick(ctx)
		cancel()
		if time.Since(lanAt) > 24*time.Hour {
			lanAt = time.Now()
			go a.refreshLanList()
		}
		a.checkPCGW()
	}
}

// ---------------------------------------------------------------- bildirimler

func (a *App) coopNotify(kind, title, text, sid string) {
	route := "#/friends/coop"
	full := title + " " + text
	a.mu.Lock()
	a.addEvent("social", "", route, full)
	focused := a.uiFocused()
	a.mu.Unlock()
	a.coopBump()
	d := a.socialData()
	m := winx.PopupMsg{Kind: "game", Title: title, Text: text, Initials: initials(title), Sound: !d.NoSound, Route: route, Key: "coop:" + sid + ":" + kind}
	m.OnClick = func() { a.openRoute(route) }
	m.OnLater = func() { a.setLaterRoute(route) }
	switch kind {
	case "invite":
		m.Kicker, m.Urgent, m.Key = i18n.T("PLAY TOGETHER"), true, "coop:"+sid
		// Kalan süre sunucu saatine göre hesaplanır; kartın geri sayımı bu bilgisayarın saatiyle işler (0.8.1).
		if left := a.coop.InviteLeft(sid); left > 0 {
			m.Deadline = time.Now().Add(left)
		}
		m.Actions = []winx.PopupAction{
			{Label: i18n.T("Decline"), Do: func() { _ = a.coop.Reject(context.Background(), sid) }},
			{Label: i18n.T("Accept"), Primary: true, Do: func() { a.coopAccept(sid) }},
		}
		winx.ShowPopup(m) // pencere önde olsa da: 2 dk içinde cevap ister
		return
	case "accepted":
		m.Kicker = i18n.T("PLAY TOGETHER")
	case "connected":
		m.Kicker = i18n.T("CONNECTED")
		m.Text = text + i18n.T(" — join LAN in the game")
	case "rejected", "ended":
		m.Kicker, m.Kind = i18n.T("PLAY TOGETHER"), "info"
	case "failed":
		m.Kicker, m.Kind = i18n.T("COULDN'T CONNECT"), "message"
	}
	if !focused {
		winx.ShowPopup(m)
	}
}

// coopAccept karttan/arayüzden kabul: servis yoksa önce kurar (UAC).
func (a *App) coopAccept(sid string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	err := a.coop.Accept(ctx, sid)
	if errors.Is(err, coop.ErrNotInstalled) {
		if winx.FullscreenBusy() || winx.ForegroundFullscreen() {
			a.notifyInfo(i18n.T("Virtual network will be installed"), i18n.T("Windows will ask for permission; the screen may dim for a moment."))
		}
		if ierr := a.installNet(); ierr != nil {
			a.notifyInfo(i18n.T("Play Together"), ierr.Error())
			return ierr
		}
		err = a.coop.Accept(ctx, sid)
	}
	if err != nil {
		a.notifyInfo(i18n.T("Play Together"), err.Error())
	}
	return err
}

func (a *App) notifyInfo(title, text string) {
	a.mu.Lock()
	a.addEvent("info", "", "#/friends/coop", title+": "+text)
	a.mu.Unlock()
	winx.ShowPopup(winx.PopupMsg{Kind: "info", Kicker: i18n.T("PLAY TOGETHER"), Title: title, Text: text, Initials: "SH", Route: "#/friends/coop"})
}

// ---------------------------------------------------------------- LAN bilgisi

func (a *App) refreshLanList() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", LanListURL, nil)
	req.Header.Set("User-Agent", "SaveHarbor/"+AppVersion)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
	m, err := core.ParseLanList(b)
	if err != nil || len(m) == 0 {
		return
	}
	a.cr.mu.Lock()
	a.cr.lan = m
	a.cr.mu.Unlock()
	_ = os.WriteFile(a.path("lan-oyunlar.json"), b, 0o644)
}

// checkPCGW açık oyunların LAN bilgisini PCGamingWiki'den bir kez (30 günde bir) sorar.
func (a *App) checkPCGW() {
	type job struct {
		id, name string
		appID    int
	}
	var jobs []job
	a.mu.Lock()
	for id := range a.running {
		g, ok := a.data.Games[id]
		if !ok || g.LanUser != "" || time.Since(g.LanChecked) < 30*24*time.Hour {
			continue
		}
		jobs = append(jobs, job{id, g.Name, g.SteamAppID})
	}
	a.mu.Unlock()
	for _, j := range jobs {
		a.cr.mu.Lock()
		// Sorgu başarısız olduysa (internet yok, sunucu hatası) bir saat bekle: coopLoop saniyede bir
		// çağırdığı için eskiden oyun boyunca her saniye yeni bir istek açılıyordu.
		busy := a.cr.pcgwBusy[j.id] || time.Since(a.cr.pcgwFail[j.id]) < time.Hour
		if !busy {
			a.cr.pcgwBusy[j.id] = true
		}
		a.cr.mu.Unlock()
		if busy {
			continue
		}
		go func(j job) {
			defer func() { a.cr.mu.Lock(); delete(a.cr.pcgwBusy, j.id); a.cr.mu.Unlock() }()
			failed := func() { a.cr.mu.Lock(); a.cr.pcgwFail[j.id] = time.Now(); a.cr.mu.Unlock() }
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			req, _ := http.NewRequestWithContext(ctx, "GET", core.PCGWQuery(j.appID, j.name), nil)
			req.Header.Set("User-Agent", "SaveHarbor/"+AppVersion+" (https://mehmetonurlu.github.io/saveharbor/)")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				failed()
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != 200 { // geçici sunucu hatası oyunu 30 gün "bilinmiyor" yapmasın
				failed()
				return
			}
			b, err := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
			if err != nil {
				failed()
				return
			}
			info, found := core.ParsePCGW(b)
			st := "?"
			if found {
				st = info.State
			}
			a.update(j.id, func(g *Game) { g.LanPCGW, g.LanChecked = st, time.Now() })
			a.soc.Kick() // durum (LAN bilgisi) arkadaşlara gitsin
		}(j)
	}
}

// ---------------------------------------------------------------- servis güncellemesi

// keepNetUpdate indirilen ve doğrulanmış güncelleme paketini servis için saklar
// (servis imzayı kendisi yeniden doğrular). updater.go çağırır.
func (a *App) keepNetUpdate(pkg string, sig []byte, version string) {
	dir := a.path("net-update", update.Normalize(version))
	_ = os.RemoveAll(a.path("net-update"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	in, err := os.Open(pkg)
	if err != nil {
		return
	}
	defer in.Close()
	out, err := os.Create(filepath.Join(dir, "paket.zip"))
	if err != nil {
		return
	}
	_, err = io.Copy(out, in)
	out.Close()
	if err == nil {
		_ = os.WriteFile(filepath.Join(dir, "paket.sig"), sig, 0o644)
	}
}

// netUpdateMaybe servis bu SaveHarbor'dan eskiyse saklanan paketle günceller (UAC'sız).
func (a *App) netUpdateMaybe() {
	a.checkNetOld()
	dir := a.path("net-update", update.Normalize(AppVersion))
	if _, err := os.Stat(filepath.Join(dir, "paket.zip")); err != nil {
		return
	}
	if !serviceInstalled() {
		_ = os.RemoveAll(a.path("net-update")) // kurulumda güncel exe uygulama klasöründen kopyalanır
		return
	}
	r, err := a.net.Call(netproto.Request{Op: "hello"})
	if err != nil {
		return
	}
	if update.Compare(r.Version, AppVersion) >= 0 {
		_ = os.RemoveAll(a.path("net-update"))
		return
	}
	if a.coop.Busy() {
		return // oturum varken değil; sonraki açılışta
	}
	if _, err := a.net.Call(netproto.Request{Op: "update", Zip: filepath.Join(dir, "paket.zip"), Sig: filepath.Join(dir, "paket.sig"), Version: AppVersion}); err == nil {
		a.net.Close()
		_ = os.RemoveAll(a.path("net-update"))
		a.cr.mu.Lock()
		a.cr.netOld = ""
		a.cr.mu.Unlock()
		a.coopBump()
	}
}

// checkNetOld servis bu SaveHarbor'dan eskiyse not eder (servisi başlatmadan; 0.8.1).
// Otomatik güncellemeyle gelen paket varsa servis UAC'sız kendini yeniler ve not silinir;
// SaveHarbor Kurulum.exe ile güncellendiyse paket yoktur: Ayarlar → Birlikte Oyna'da
// "Servisi güncelle" düğmesi çıkar (yönetici izni ister).
func (a *App) checkNetOld() {
	v := netServiceVersion()
	old := ""
	if v != "" && update.Compare(v, AppVersion) < 0 {
		old = v
	}
	a.cr.mu.Lock()
	changed := a.cr.netOld != old
	a.cr.netOld = old
	a.cr.mu.Unlock()
	if changed {
		a.coopBump()
	}
}

// ---------------------------------------------------------------- overlay ve kısayol

func overlayKey(setting string, steam bool) string {
	switch setting {
	case "off":
		return ""
	case "shift+tab", "shift+f1", "ctrl+shift+o":
		return setting
	}
	if steam {
		return "shift+f1" // Steam'in Shift+Tab'ıyla çakışmasın
	}
	return "shift+tab"
}

// hotkeyWatch: kısayol sadece SaveHarbor'un bildiği bir oyun öndeyken (ya da overlay açıkken) kayıtlı.
func (a *App) hotkeyWatch() {
	if a.w == nil {
		return
	}
	a.mu.Lock()
	nrun := len(a.running)
	a.mu.Unlock()
	a.cr.mu.Lock()
	ovlOn := a.cr.ovl != nil && a.cr.ovl.Active
	cur := a.cr.hotKey
	a.cr.mu.Unlock()
	want := ""
	if nrun > 0 || ovlOn {
		fg, pid := winx.ForegroundWindow()
		steam, isGame := false, false
		if fg != 0 && fg != a.hwnd {
			exe := strings.ToLower(winx.ProcessPath(pid))
			a.mu.Lock()
			for id, x := range a.runExe {
				if exe != "" && strings.ToLower(x) == exe {
					isGame = true
					if g, ok := a.data.Games[id]; ok && g.Store == "steam" {
						steam = true
					}
				}
			}
			a.mu.Unlock()
		}
		if isGame {
			a.cr.mu.Lock()
			a.cr.gameHwnd = fg
			a.cr.mu.Unlock()
		}
		if isGame || ovlOn {
			want = overlayKey(a.socialData().OverlayKey, steam)
			if ovlOn && cur != "" {
				want = cur
			}
		}
	}
	if want == cur {
		return
	}
	// Kısayolu başka bir program almışsa kayıt başarısız olur; eskiden saniyede ~3 kez yeniden deneniyordu.
	a.cr.mu.Lock()
	recentFail := want != "" && a.cr.hotFail == want && time.Since(a.cr.hotFailAt) < 30*time.Second
	a.cr.mu.Unlock()
	if recentFail && cur == "" {
		return
	}
	a.w.Dispatch(func() {
		winx.UnregisterOverlayHotkey(a.hwnd)
		got := ""
		if hk, ok := winx.ParseHotkey(want); ok && want != "" && winx.RegisterOverlayHotkey(a.hwnd, hk) {
			got = want
		}
		a.cr.mu.Lock()
		a.cr.hotKey = got
		if want != "" && got == "" {
			a.cr.hotFail, a.cr.hotFailAt = want, time.Now()
		} else {
			a.cr.hotFail = ""
		}
		a.cr.mu.Unlock()
	})
}

// toggleOverlay kısayola basılınca (UI iş parçacığında).
func (a *App) toggleOverlay() {
	a.cr.mu.Lock()
	st := a.cr.ovl
	game := a.cr.gameHwnd
	a.cr.mu.Unlock()
	if st != nil && st.Active {
		a.exitOverlayUI(true)
		return
	}
	if winx.FullscreenBusy() {
		winx.ShowPopup(winx.PopupMsg{Kind: "info", Kicker: "OVERLAY", Title: i18n.T("The game is in exclusive full screen"),
			Text: i18n.T("For the overlay, choose \"Borderless window\" in the game's display settings."), Initials: "SH"})
		return
	}
	st = winx.EnterOverlay(a.hwnd, game)
	a.cr.mu.Lock()
	a.cr.ovl = st
	a.cr.mu.Unlock()
	a.w.SetVisible(true)
	a.w.Eval("window.shOverlay && shOverlay(true)")
}

// exitOverlayUI overlay'i kapatır (UI iş parçacığında). refocus: odağı oyuna ver.
func (a *App) exitOverlayUI(refocus bool) {
	a.cr.mu.Lock()
	st := a.cr.ovl
	a.cr.ovl = nil
	a.cr.mu.Unlock()
	if st == nil || !st.Active {
		return
	}
	if !refocus {
		st.Game = 0
	}
	a.w.Eval("window.shOverlay && shOverlay(false)")
	winx.ExitOverlay(a.hwnd, st)
}

func (a *App) overlayActive() bool {
	a.cr.mu.Lock()
	defer a.cr.mu.Unlock()
	return a.cr.ovl != nil && a.cr.ovl.Active
}

// coopWndProc ana pencere mesajları: kısayol ve overlay'den çıkış.
func (a *App) coopWndProc(hwnd, msg, wp, lp uintptr) (uintptr, bool) {
	if hwnd != a.hwnd || a.cr == nil {
		return 0, false
	}
	switch msg {
	case 0x0312: // WM_HOTKEY
		if wp == winx.HotkeyID {
			a.toggleOverlay()
			return 0, true
		}
	case 0x0006: // WM_ACTIVATE
		if wp&0xFFFF == 0 && a.overlayActive() { // başka pencereye geçildi (Alt+Tab): overlay kapansın
			go a.w.Dispatch(func() { a.exitOverlayUI(false) })
		}
	}
	return 0, false
}

// ---------------------------------------------------------------- yerel API

type coopFriend struct {
	OK     bool   `json:"ok"`
	Reason string `json:"reason,omitempty"`
	Warn   string `json:"warn,omitempty"`
}

func (a *App) coopRoutes(api func(string, http.HandlerFunc)) {
	api("GET /api/coop", func(w http.ResponseWriter, r *http.Request) {
		me := a.coopGame()
		fr := map[string]coopFriend{}
		for _, f := range a.soc.View().Friends {
			ok, reason, warn := coop.CanPlay(me, f, a.soc.IsBlocked(f.UID))
			fr[f.UID] = coopFriend{ok, reason, warn}
		}
		a.cr.mu.Lock()
		hot, ovl, netOld := a.cr.hotKey, a.cr.ovl != nil && a.cr.ovl.Active, a.cr.netOld
		a.cr.mu.Unlock()
		v := a.coop.View()
		if v.Installed && !serviceInstalled() {
			v.Installed = false
		}
		writeJSON(w, map[string]any{"rev": a.coopRev(), "view": v, "game": me, "friends": fr,
			"overlayKey": overlayKey(a.socialData().OverlayKey, false), "overlaySetting": a.socialData().OverlayKey,
			"hotkey": hot, "overlay": ovl, "installed": serviceInstalled(), "netOld": netOld})
	})
	sidOp := func(f func(ctx context.Context, sid string) error) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var b struct {
				Sid string `json:"sid"`
				UID string `json:"uid"`
			}
			readBody(r, &b)
			if !social.ValidSid(b.Sid) {
				writeErr(w, i18n.E("session not found"))
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
			defer cancel()
			if err := f(ctx, b.Sid); err != nil {
				writeErr(w, err)
				return
			}
			writeJSON(w, ok())
		}
	}
	api("POST /api/coop/invite", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			UID string `json:"uid"`
		}
		readBody(r, &b)
		if !reUID.MatchString(b.UID) {
			writeErr(w, i18n.E("friend not found"))
			return
		}
		name := i18n.T("Your friend")
		var fr *social.Friend
		for _, f := range a.soc.View().Friends {
			if f.UID == b.UID {
				f := f
				fr = &f
				name = f.Name
			}
		}
		if fr == nil {
			writeErr(w, i18n.E("you can only play together with your friends"))
			return
		}
		if ok, reason, _ := coop.CanPlay(a.coopGame(), *fr, a.soc.IsBlocked(b.UID)); !ok {
			writeErr(w, errors.New(reason))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		sid, err := a.coop.Invite(ctx, b.UID, name)
		if errors.Is(err, coop.ErrNotInstalled) {
			writeJSON(w, map[string]any{"needInstall": true})
			return
		}
		if err != nil {
			if social.IsPermission(err) {
				err = i18n.E("Couldn't send the invite: the server refused (SaveHarbor 0.8.0's Firebase rules may not be published yet).")
			}
			writeErr(w, err)
			return
		}
		writeJSON(w, map[string]any{"sid": sid})
	})
	api("POST /api/coop/accept", sidOp(func(ctx context.Context, sid string) error { return a.coopAccept(sid) }))
	api("POST /api/coop/reject", sidOp(a.coop.Reject))
	api("POST /api/coop/end", sidOp(a.coop.End))
	api("POST /api/coop/kick", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Sid string `json:"sid"`
			UID string `json:"uid"`
		}
		readBody(r, &b)
		if !social.ValidSid(b.Sid) || !reUID.MatchString(b.UID) {
			writeErr(w, i18n.E("invalid request"))
			return
		}
		if err := a.coop.Kick(r.Context(), b.Sid, b.UID); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, ok())
	})
	api("POST /api/coop/install", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Update bool `json:"update"` // 0.8.1: kurulu ama eski servisi yenile
		}
		readBody(r, &b)
		if serviceInstalled() && !b.Update {
			writeJSON(w, ok())
			return
		}
		if b.Update && a.coop.Busy() {
			writeErr(w, i18n.E("End the open Play Together session first."))
			return
		}
		a.net.Close() // servis yeniden kurulurken boru kapanır
		if err := a.installNet(); err != nil {
			writeErr(w, err)
			return
		}
		a.checkNetOld()
		a.coopBump()
		writeJSON(w, ok())
	})
	api("POST /api/coop/uninstall", func(w http.ResponseWriter, r *http.Request) {
		if a.coop.Busy() {
			writeErr(w, i18n.E("End the open Play Together session first."))
			return
		}
		if err := a.uninstallNet(); err != nil {
			writeErr(w, err)
			return
		}
		a.coopBump()
		writeJSON(w, ok())
	})
	api("POST /api/coop/diag", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
		defer cancel()
		res, err := a.coop.Diag(ctx)
		if errors.Is(err, coop.ErrNotInstalled) {
			writeJSON(w, map[string]any{"needInstall": true})
			return
		}
		if err != nil {
			writeErr(w, err)
			return
		}
		ipv6 := false
		nat := ""
		if res.NAT != nil {
			ipv6, nat = res.NAT.HasV6, res.NAT.Kind
		}
		writeJSON(w, map[string]any{"nat": nat, "ipv6": ipv6, "upnp": res.NAT != nil && res.NAT.PortMapped, "relay": res.Relay,
			"conflict": res.Conflict, "myIp": a.coop.View().MyIP})
	})
	api("POST /api/coop/settings", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			OverlayKey string `json:"overlayKey"`
		}
		readBody(r, &b)
		switch b.OverlayKey {
		case "auto", "off", "shift+tab", "shift+f1", "ctrl+shift+o":
		default:
			writeErr(w, i18n.E("invalid hotkey"))
			return
		}
		a.mu.Lock()
		a.data.Social.OverlayKey = b.OverlayKey
		a.touch()
		a.mu.Unlock()
		go a.save()
		writeJSON(w, ok())
	})
	api("POST /api/coop/overlay/close", func(w http.ResponseWriter, r *http.Request) {
		a.w.Dispatch(func() { a.exitOverlayUI(true) })
		writeJSON(w, ok())
	})
	api("GET /api/games/{id}/lan", func(w http.ResponseWriter, r *http.Request) {
		g, okg := a.game(r.PathValue("id"))
		if !okg {
			writeErr(w, errGameNotFound)
			return
		}
		writeJSON(w, a.lanFor(g.Name, g.LanUser, g.LanPCGW))
	})
	api("POST /api/games/{id}/lan", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			State string `json:"state"`
		}
		readBody(r, &b)
		if b.State != "yes" && b.State != "no" && b.State != "" {
			writeErr(w, i18n.E("invalid"))
			return
		}
		id := r.PathValue("id")
		if _, okg := a.game(id); !okg {
			writeErr(w, errGameNotFound)
			return
		}
		a.update(id, func(g *Game) { g.LanUser = b.State })
		a.soc.Kick()
		writeJSON(w, ok())
	})
}

// coopShutdown SaveHarbor kapanırken: oturumları bitir, servis bağlantısını kapat.
func (a *App) coopShutdown() {
	if a.coop == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	a.coop.EndAll(ctx)
	cancel()
	a.net.Close()
}
