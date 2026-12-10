// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"saveharbor/internal/core"
	"saveharbor/internal/i18n"
	"saveharbor/internal/social"
	"saveharbor/internal/winx"
)

// Arkadaşlar ve sohbet. Altyapı internal/social'da; burada uygulamaya bağlanır:
// Google oturumu, oyun durumu, tepsi bildirimleri ve yerel API.

//go:embed firebase_config.json
var firebaseConfigJSON []byte

func embeddedFirebase() social.Config {
	var c social.Config
	_ = json.Unmarshal(firebaseConfigJSON, &c)
	return c
}

// SocialData sosyal ayarlar (data.json içinde).
type SocialData struct {
	UID          string `json:"uid"`
	Code         string `json:"code"`
	Invisible    bool   `json:"invisible"`
	NoEmailFind  bool   `json:"noEmailFind"`
	NoGameNotify bool   `json:"noGameNotify"`
	NoMsgNotify  bool   `json:"noMsgNotify"`
	NoSound      bool   `json:"noSound"`     // bildirim sesi kapalı
	InGame       string `json:"inGame"`      // oyun sırasında bildirim: "" ya da "show", "quiet" (sessiz), "later" (oyundan sonra)
	OverlayKey   string `json:"overlayKey"`  // Birlikte Oyna overlay kısayolu: "" / "auto", "shift+tab", "shift+f1", "ctrl+shift+o", "off"
	APIKey       string `json:"apiKey"`      // gömülü ayar yoksa elle girilen
	DatabaseURL  string `json:"databaseUrl"` // gömülü ayar yoksa elle girilen
}

var (
	reUID = regexp.MustCompile(`^[A-Za-z0-9]{1,128}$`)
	reCID = regexp.MustCompile(`^(dm-[A-Za-z0-9]{1,128}-[A-Za-z0-9]{1,128}|g-[A-Za-z0-9_-]{20})$`)
	reMID = regexp.MustCompile(`^[A-Za-z0-9_-]{20}$`)
)

func (a *App) socialConfig() social.Config {
	if c := embeddedFirebase(); c.Valid() {
		return c
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return social.Config{APIKey: a.data.Social.APIKey, DatabaseURL: a.data.Social.DatabaseURL}
}

func (a *App) socialData() SocialData {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.data.Social
}

// initSocial servisi kurar (main'de bir kez).
func (a *App) initSocial() {
	cl := social.New(a.socialConfig(), a.drive.AuthTokens)
	s := social.NewService(cl)
	s.ProfileF = func() social.Profile {
		a.mu.Lock()
		defer a.mu.Unlock()
		p := a.data.Profile
		if p == nil {
			return social.Profile{}
		}
		return social.Profile{Name: p.Name, Photo: p.PhotoURL, Email: p.Email}
	}
	s.OptionsF = func() social.Options {
		d := a.socialData()
		return social.Options{Invisible: d.Invisible, EmailFind: !d.NoEmailFind}
	}
	s.StatusF = a.playStatus
	s.Saved = func() (string, string) { d := a.socialData(); return d.UID, d.Code }
	s.Save = func(uid, code string) {
		a.mu.Lock()
		changed := a.data.Social.UID != uid || a.data.Social.Code != code
		a.data.Social.UID, a.data.Social.Code = uid, code
		a.mu.Unlock()
		if changed {
			a.save()
		}
	}
	s.Viewing = func() string {
		a.mu.Lock()
		defer a.mu.Unlock()
		// Sohbet sadece pencere gerçekten öndeyse "okunuyor" sayılır; arkadaysa bildirim gelsin.
		if a.viewChat == "" || time.Since(a.viewAt) > 5*time.Second || !a.uiFocused() {
			return ""
		}
		return a.viewChat
	}
	s.OnNotice = a.onSocialNotice
	a.soc = s
	a.initCoop()
}

// playStatus arkadaşlara gösterilecek oyun (en önce açılan). Birlikte Oyna da bunu kullanır (coopGame).
// 1.0.1: gizli oyunlar ve oyun olmadığı bilinen programlar arkadaşlara hiç gösterilmez; süreleri yine sayılır.
// Yalnızca gizli bir oyun açıksa kullanıcı arkadaşlarına "çevrimiçi" görünür.
func (a *App) playStatus() social.Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	var st social.Status
	var first time.Time
	for id, since := range a.running {
		g, ok := a.data.Games[id]
		if !ok || !sharePlaying(g) {
			continue
		}
		if first.IsZero() || since.Before(first) {
			first = since
			lan := a.lanFor(g.Name, g.LanUser, g.LanPCGW)
			st = social.Status{Game: g.Name, AppID: g.SteamAppID, Since: since.UnixMilli(),
				GameKey: core.GameKey(g.Name), Lan: lan.StatusCode(), Store: g.Store}
		}
	}
	return st
}

// startSocial Google girişi ve sunucu ayarı varsa bağlanır (zaten bağlıysa yeniden başlatır).
func (a *App) startSocial() {
	if a.soc == nil {
		return
	}
	a.socMu.Lock()
	defer a.socMu.Unlock()
	if a.socCancel != nil {
		a.socCancel()
		a.socCancel = nil
	}
	a.soc.C.SetConfig(a.socialConfig())
	if !a.drive.SignedIn() || !a.soc.C.Configured() {
		a.soc.Stop()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.socCancel = cancel
	go a.soc.Run(ctx)
}

// stopSocial bağlantıyı kapatır; offline=true ise önce arkadaşlara "çevrimdışı" yazar.
func (a *App) stopSocial(offline bool) {
	if a.soc == nil {
		return
	}
	if offline {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		a.soc.GoOffline(ctx)
		cancel()
	}
	a.socMu.Lock()
	if a.socCancel != nil {
		a.socCancel()
		a.socCancel = nil
	}
	a.socMu.Unlock()
	a.soc.Stop()
	a.soc.C.Reset()
}

// gameNoticeGap aynı arkadaşın aynı oyuna girişi bu süre içinde bir kez bildirilir
// (oyun çöküp yeniden açılınca, bağlantı gidip gelince ya da durum kısa süre değişince tekrar etmesin).
const gameNoticeGap = 30 * time.Minute

func (a *App) onSocialNotice(n social.Notice) {
	d := a.socialData()
	switch n.Kind {
	case "coop":
		if n.Coop != nil && a.coop != nil {
			a.coop.Handle(*n.Coop) // kartları ve bildirimleri coop yöneticisi üretir
		}
		return
	case "game":
		if d.NoGameNotify {
			return
		}
		key := n.From + "|" + strings.ToLower(n.Body)
		a.mu.Lock()
		if a.gameNoticeAt == nil {
			a.gameNoticeAt = map[string]time.Time{}
		}
		last, seen := a.gameNoticeAt[key]
		if !seen || time.Since(last) >= gameNoticeGap {
			a.gameNoticeAt[key] = time.Now()
		}
		for k, t := range a.gameNoticeAt {
			if time.Since(t) > 2*gameNoticeGap {
				delete(a.gameNoticeAt, k)
			}
		}
		a.mu.Unlock()
		if seen && time.Since(last) < gameNoticeGap {
			return
		}
	case "message":
		if d.NoMsgNotify {
			return
		}
	}
	a.emitSocial(n, !d.NoSound)
}

// emitSocial sosyal bildirimi uygulama içi olaylara ekler; SaveHarbor penceresi önde değilse
// (tepside, küçültülmüş ya da başka bir pencerenin/oyunun arkasında) Steam'deki gibi sağ altta kart gösterir.
func (a *App) emitSocial(n social.Notice, sound bool) {
	a.mu.Lock()
	a.addEvent("social", "", n.Route, n.Text)
	focused := a.uiFocused()
	a.mu.Unlock()
	if focused {
		return // uygulama içinde küçük bildirim olarak görünür
	}
	winx.ShowPopup(a.popupFor(n, sound))
}

func (a *App) popupFor(n social.Notice, sound bool) winx.PopupMsg {
	who, body := n.Who, n.Body
	if who == "" {
		who, body = "SaveHarbor", n.Text
	}
	m := winx.PopupMsg{Kind: n.Kind, Title: who, Text: body, Initials: initials(who), Sound: sound, Route: n.Route}
	switch {
	case n.Kind == "message" && n.Chat != "":
		m.Key = "chat:" + n.Chat
	case n.From != "":
		m.Key = n.Kind + ":" + n.From
	}
	switch n.Kind {
	case "message":
		m.Kicker = i18n.T("NEW MESSAGE")
		if n.Group != "" {
			m.Kicker = i18n.T("GROUP") + " · " + i18n.Upper(n.Group)
		}
	case "game":
		m.Kicker = i18n.T("STARTED PLAYING")
		m.Text = i18n.Tf("playing %s", body)
	case "request":
		m.Kicker = i18n.T("FRIEND REQUEST")
	case "accepted":
		m.Kicker = i18n.T("NEW FRIEND")
	default:
		m.Kicker = i18n.T("NOTIFICATION")
	}
	route := n.Route
	m.OnClick = func() { a.openRoute(route) }
	m.OnLater = func() { a.setLaterRoute(route) }
	return m
}

// setLaterRoute oyun sırasında tıklanan bildirimin sayfası: SaveHarbor bir sonraki açılışında oraya gider.
func (a *App) setLaterRoute(route string) {
	if !safeRoute(route) {
		return
	}
	a.mu.Lock()
	a.laterRoute, a.laterAt = route, time.Now()
	a.mu.Unlock()
}

// takeLaterRoute bekleyen sayfayı alır (bir saatten eskiyse unutulur).
func (a *App) takeLaterRoute() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	r := a.laterRoute
	a.laterRoute = ""
	if r == "" || time.Since(a.laterAt) > time.Hour {
		return ""
	}
	return r
}

func safeRoute(route string) bool {
	return (strings.HasPrefix(route, "#/friends") || strings.HasPrefix(route, "#/settings")) && !strings.ContainsAny(route, `'"\<>`)
}

// initials "Veli Efendi" → "VE".
func initials(name string) string {
	out := []rune{}
	for _, w := range strings.Fields(name) {
		r := []rune(w)
		if len(r) > 0 && (unicode.IsLetter(r[0]) || unicode.IsDigit(r[0])) {
			out = append(out, []rune(i18n.Upper(string(r[0])))...) // İngilizcede "i" → "I", Türkçede "İ"
		}
		if len(out) >= 2 {
			out = out[:2]
			break
		}
	}
	if len(out) == 0 {
		return "?"
	}
	return string(out)
}

// openRoute pencereyi açıp bir sayfaya gider (herhangi bir iş parçacığından).
func (a *App) openRoute(route string) {
	if a.w == nil {
		return
	}
	ok := safeRoute(route)
	a.w.Dispatch(func() {
		a.show()
		if ok {
			a.w.Eval(fmt.Sprintf("location.hash = '%s'", route))
		}
	})
}

// ---------------------------------------------------------------- yerel API

type socialState struct {
	social.View
	MutedUntil    int64             `json:"mutedUntil,omitempty"` // 1.1.0: spam cezası bitişi (ms)
	Bio           string            `json:"bio"`                  // 1.1.0: kendi profilimiz
	Showcase      []social.ShowItem `json:"showcase"`
	ShowcaseGames []string          `json:"showcaseGames"` // vitrindeki oyunların kütüphane kimlikleri
	Configured    bool              `json:"configured"`
	Embedded      bool              `json:"embedded"`
	SignedIn      bool              `json:"signedIn"`
	NotifyGame    bool              `json:"notifyGame"`
	NotifyMsg     bool              `json:"notifyMsg"`
	Sound         bool              `json:"notifySound"`
	InGame        string            `json:"inGame"`
	APIKey        string            `json:"apiKey,omitempty"`
	DatabaseURL   string            `json:"databaseUrl,omitempty"`
}

func (a *App) hSocial(w http.ResponseWriter, r *http.Request) {
	d := a.socialData()
	st := socialState{View: a.soc.View(), Configured: a.soc.C.Configured(), Embedded: embeddedFirebase().Valid(), SignedIn: a.drive.SignedIn(),
		NotifyGame: !d.NoGameNotify, NotifyMsg: !d.NoMsgNotify, Sound: !d.NoSound, InGame: inGameMode(d.InGame)}
	if !st.Embedded {
		st.APIKey, st.DatabaseURL = d.APIKey, d.DatabaseURL
	}
	if t := a.soc.MutedUntil(); !t.IsZero() {
		st.MutedUntil = t.UnixMilli()
	}
	st.Bio, st.Showcase = a.soc.Mine()
	st.ShowcaseGames = a.showcaseGames(st.Showcase)
	writeJSON(w, st)
}

// showcaseGames vitrindeki oyunların bu bilgisayardaki kütüphane kimlikleri.
func (a *App) showcaseGames(sc []social.ShowItem) []string {
	out := []string{}
	if len(sc) == 0 {
		return out
	}
	ids := map[string]bool{}
	for _, x := range sc {
		ids[x.ID] = true
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for id, g := range a.data.Games {
		if ids[social.ShowID(core.GameKey(g.Name))] {
			out = append(out, id)
		}
	}
	return out
}

// showcaseTime oyun kapanınca vitrindeki süresini tazeler (Steam oyunlarında Steam'in süresi
// içeri alındıktan sonra). Vitrinde olmayan oyun için istek atılmaz.
func (a *App) showcaseTime(id string, delay time.Duration) {
	if a.soc == nil {
		return
	}
	go func() {
		time.Sleep(delay)
		g, ok := a.game(id)
		if !ok {
			return
		}
		key := core.GameKey(g.Name)
		if !a.soc.Showcased(key) {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		a.soc.ShowcaseTime(ctx, key, g.PlaySeconds)
	}()
}

func socCtx(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), 25*time.Second)
}

// socErr sunucu hatalarını kullanıcıya anlaşılır gösterir.
func socErr(w http.ResponseWriter, err error) {
	var me *social.MutedError
	if errors.As(err, &me) { // 1.1.0: arayüz geri sayım gösterebilsin
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(429)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": me.Error(), "mutedUntil": me.Until.UnixMilli()})
		return
	}
	msg := err.Error()
	if social.IsPermission(err) {
		msg = i18n.T("This action isn't allowed.")
	} else if strings.Contains(msg, "dial tcp") || strings.Contains(msg, "no such host") || strings.Contains(msg, "Client.Timeout") {
		msg = i18n.T("Can't reach the server. Check your internet connection.")
	} else if msg != "" {
		// İlk harf dilin kuralıyla büyür ("istek…" → "İstek…"); bayt değil harf alınır (ç, ş, ö… bozulmasın).
		_, n := utf8.DecodeRuneInString(msg)
		msg = i18n.Upper(msg[:n]) + msg[n:]
		if !strings.HasSuffix(msg, ".") {
			msg += "."
		}
	}
	writeErr(w, errors.New(msg))
}

type uidBody struct {
	UID string `json:"uid"`
}

func (a *App) uidOp(op func(ctx context.Context, uid string) error, done string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var b uidBody
		readBody(r, &b)
		if !reUID.MatchString(b.UID) {
			writeErr(w, errBadPerson)
			return
		}
		ctx, cancel := socCtx(r)
		defer cancel()
		if err := op(ctx, b.UID); err != nil {
			socErr(w, err)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "message": i18n.T(done)})
	}
}

func (a *App) cidOp(op func(ctx context.Context, cid string, r *http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cid := r.PathValue("cid")
		if !reCID.MatchString(cid) {
			writeErr(w, i18n.E("invalid chat"))
			return
		}
		ctx, cancel := socCtx(r)
		defer cancel()
		v, err := op(ctx, cid, r)
		if err != nil {
			socErr(w, err)
			return
		}
		if v == nil {
			v = ok()
		}
		writeJSON(w, v)
	}
}

func cleanUIDs(in []string) []string {
	var out []string
	for _, u := range in {
		if reUID.MatchString(u) {
			out = append(out, u)
		}
	}
	return out
}

func (a *App) socialRoutes(api func(string, http.HandlerFunc)) {
	s := a.soc
	api("GET /api/social", a.hSocial)
	api("POST /api/social/find", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Q string `json:"q"`
		}
		readBody(r, &b)
		ctx, cancel := socCtx(r)
		defer cancel()
		p, err := s.Find(ctx, b.Q)
		if err != nil {
			socErr(w, err)
			return
		}
		v := s.View()
		rel := ""
		for _, f := range v.Friends {
			if f.UID == p.UID {
				rel = "friend"
			}
		}
		for _, x := range v.Outgoing {
			if x.UID == p.UID {
				rel = "sent"
			}
		}
		for _, x := range v.Incoming {
			if x.UID == p.UID {
				rel = "incoming"
			}
		}
		if s.IsBlocked(p.UID) {
			rel = "blocked"
		}
		writeJSON(w, map[string]any{"person": p, "relation": rel})
	})
	api("POST /api/social/request", func(w http.ResponseWriter, r *http.Request) {
		var b uidBody
		readBody(r, &b)
		if !reUID.MatchString(b.UID) {
			writeErr(w, errBadPerson)
			return
		}
		ctx, cancel := socCtx(r)
		defer cancel()
		res, err := s.SendRequest(ctx, b.UID)
		if err != nil {
			socErr(w, err)
			return
		}
		msg := i18n.T("Friend request sent.")
		if res == "accepted" {
			msg = i18n.T("They had sent you a request too; you're friends now!")
		}
		writeJSON(w, map[string]any{"ok": true, "result": res, "message": msg})
	})
	api("POST /api/social/accept", a.uidOp(s.Accept, i18n.Key("You're friends now!")))
	api("POST /api/social/reject", a.uidOp(s.Reject, i18n.Key("Request declined.")))
	api("POST /api/social/cancel", a.uidOp(s.Cancel, i18n.Key("Request withdrawn.")))
	api("POST /api/social/unfriend", a.uidOp(s.Unfriend, i18n.Key("Removed from friends.")))
	api("POST /api/social/block", a.uidOp(s.Block, i18n.Key("Blocked. They can't send you requests or message you one-on-one.")))
	api("POST /api/social/unblock", a.uidOp(s.Unblock, i18n.Key("Unblocked.")))
	api("POST /api/social/dm", func(w http.ResponseWriter, r *http.Request) {
		var b uidBody
		readBody(r, &b)
		if !reUID.MatchString(b.UID) {
			writeErr(w, errBadPerson)
			return
		}
		ctx, cancel := socCtx(r)
		defer cancel()
		cid, err := s.OpenDM(ctx, b.UID)
		if err != nil {
			socErr(w, err)
			return
		}
		writeJSON(w, map[string]any{"id": cid})
	})
	api("GET /api/social/chat/{cid}/messages", a.cidOp(func(ctx context.Context, cid string, r *http.Request) (any, error) {
		q := r.URL.Query()
		after, before := q.Get("after"), q.Get("before")
		for _, k := range []string{after, before} {
			if k != "" && !reMID.MatchString(k) {
				return nil, i18n.E("invalid message id")
			}
		}
		msgs, err := s.Messages(ctx, cid, after, before, 60)
		if err != nil {
			return nil, err
		}
		return map[string]any{"messages": msgs, "more": before == "" && after == "" && len(msgs) >= 60 || before != "" && len(msgs) >= 60}, nil
	}))
	api("POST /api/social/chat/{cid}/send", a.cidOp(func(ctx context.Context, cid string, r *http.Request) (any, error) {
		var b struct {
			Text string `json:"text"`
		}
		readBody(r, &b)
		return nil, s.Send(ctx, cid, b.Text)
	}))
	api("POST /api/social/chat/{cid}/read", a.cidOp(func(ctx context.Context, cid string, r *http.Request) (any, error) {
		return nil, s.MarkRead(ctx, cid)
	}))
	api("POST /api/social/chat/{cid}/hide", a.cidOp(func(ctx context.Context, cid string, r *http.Request) (any, error) {
		return nil, s.HideChat(ctx, cid)
	}))
	api("POST /api/social/group", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Name    string   `json:"name"`
			Members []string `json:"members"`
		}
		readBody(r, &b)
		ctx, cancel := socCtx(r)
		defer cancel()
		cid, err := s.CreateGroup(ctx, b.Name, cleanUIDs(b.Members))
		if err != nil && cid == "" {
			socErr(w, err)
			return
		}
		writeJSON(w, map[string]any{"id": cid})
	})
	api("GET /api/social/group/{cid}", a.cidOp(func(ctx context.Context, cid string, r *http.Request) (any, error) {
		return s.Group(ctx, cid)
	}))
	api("POST /api/social/group/{cid}/add", a.cidOp(func(ctx context.Context, cid string, r *http.Request) (any, error) {
		var b struct {
			Members []string `json:"members"`
		}
		readBody(r, &b)
		return nil, s.GroupAdd(ctx, cid, cleanUIDs(b.Members))
	}))
	api("POST /api/social/group/{cid}/kick", a.cidOp(func(ctx context.Context, cid string, r *http.Request) (any, error) {
		var b uidBody
		readBody(r, &b)
		if !reUID.MatchString(b.UID) {
			return nil, errBadPerson
		}
		return nil, s.GroupKick(ctx, cid, b.UID)
	}))
	api("POST /api/social/group/{cid}/rename", a.cidOp(func(ctx context.Context, cid string, r *http.Request) (any, error) {
		var b struct {
			Name string `json:"name"`
		}
		readBody(r, &b)
		return nil, s.GroupRename(ctx, cid, b.Name)
	}))
	api("POST /api/social/group/{cid}/leave", a.cidOp(func(ctx context.Context, cid string, r *http.Request) (any, error) {
		return nil, s.GroupLeave(ctx, cid)
	}))
	api("POST /api/social/group/{cid}/delete", a.cidOp(func(ctx context.Context, cid string, r *http.Request) (any, error) {
		return nil, s.GroupDelete(ctx, cid)
	}))
	// 1.1.0: herkese açık profil (bio + vitrin)
	api("GET /api/social/profile/{uid}", func(w http.ResponseWriter, r *http.Request) {
		uid := r.PathValue("uid")
		if !reUID.MatchString(uid) {
			writeErr(w, errBadPerson)
			return
		}
		ctx, cancel := socCtx(r)
		defer cancel()
		p, err := s.Profile(ctx, uid)
		if err != nil {
			socErr(w, err)
			return
		}
		rel := ""
		if uid == s.UID() {
			rel = "me"
		} else if s.IsBlocked(uid) {
			rel = "blocked"
		} else {
			v := s.View()
			for _, f := range v.Friends {
				if f.UID == uid {
					rel = "friend"
				}
			}
			for _, x := range v.Outgoing {
				if x.UID == uid {
					rel = "sent"
				}
			}
			for _, x := range v.Incoming {
				if x.UID == uid {
					rel = "incoming"
				}
			}
		}
		writeJSON(w, map[string]any{"profile": p, "relation": rel})
	})
	api("POST /api/social/bio", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Bio string `json:"bio"`
		}
		readBody(r, &b)
		ctx, cancel := socCtx(r)
		defer cancel()
		if err := s.SetBio(ctx, b.Bio); err != nil {
			socErr(w, err)
			return
		}
		bio, _ := s.Mine()
		writeJSON(w, map[string]any{"ok": true, "bio": bio})
	})
	api("POST /api/social/showcase", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Game string `json:"game"` // kütüphane kimliği
			ID   string `json:"id"`   // ya da vitrin kimliği (kaldırmak için)
			On   bool   `json:"on"`
		}
		readBody(r, &b)
		ctx, cancel := socCtx(r)
		defer cancel()
		var err error
		msg := ""
		if b.Game != "" {
			g, ok := a.game(b.Game)
			if !ok {
				writeErr(w, i18n.E("game not found"))
				return
			}
			key := core.GameKey(g.Name)
			if b.On {
				if g.Hidden {
					writeErr(w, i18n.E("hidden games can't be showcased; unhide it first"))
					return
				}
				err = s.AddShowcase(ctx, social.ShowItem{Name: g.Name, Key: key, AppID: g.SteamAppID, Seconds: g.PlaySeconds})
				msg = i18n.Tf("%s will be showcased on your profile.", g.Name)
			} else {
				err = s.RemoveShowcase(ctx, social.ShowID(key))
				msg = i18n.Tf("%s was removed from your profile.", g.Name)
			}
		} else {
			err = s.RemoveShowcase(ctx, b.ID)
			msg = i18n.T("Removed from your profile.")
		}
		if err != nil {
			socErr(w, err)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "message": msg})
	})
	api("POST /api/social/settings", a.hSocialSettings)
	api("POST /api/social/test-notify", a.hTestNotify)
}

// hTestNotify 4 saniye sonra deneme bildirimi gösterir (bu sürede başka pencereye/oyuna geçilebilsin).
func (a *App) hTestNotify(w http.ResponseWriter, r *http.Request) {
	d := a.socialData()
	go func() {
		time.Sleep(4 * time.Second)
		n := social.Notice{Kind: "message", Who: "SaveHarbor", Body: i18n.T("Notifications are working! This is how it'll look when a friend writes or starts a game."), Route: "#/settings", Chat: "test"}
		if a.uiFocused() {
			n.Body = i18n.T("Cards don't appear while the window is in front; they show when you switch to other apps. This card was shown as a test.")
		}
		winx.ShowPopup(a.popupFor(n, !d.NoSound))
	}()
	writeJSON(w, ok())
}

func (a *App) hSocialSettings(w http.ResponseWriter, r *http.Request) {
	var b map[string]json.RawMessage
	readBody(r, &b)
	restart, opts := false, false
	a.mu.Lock()
	d := &a.data.Social
	for k, raw := range b {
		var on bool
		_ = json.Unmarshal(raw, &on)
		switch k {
		case "invisible":
			d.Invisible, opts = on, true
		case "emailFind":
			d.NoEmailFind, opts = !on, true
		case "notifyGame":
			d.NoGameNotify = !on
		case "notifyMsg":
			d.NoMsgNotify = !on
		case "notifySound":
			d.NoSound = !on
		case "inGame":
			var v string
			_ = json.Unmarshal(raw, &v)
			d.InGame = inGameMode(v)
		case "apiKey":
			var v string
			_ = json.Unmarshal(raw, &v)
			d.APIKey, restart = strings.TrimSpace(v), true
		case "databaseUrl":
			var v string
			_ = json.Unmarshal(raw, &v)
			d.DatabaseURL, restart = strings.TrimRight(strings.TrimSpace(v), "/"), true
		}
	}
	a.touch()
	a.mu.Unlock()
	a.save()
	if restart {
		go a.startSocial()
	} else if opts {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			a.soc.OptionsChanged(ctx)
		}()
	}
	writeJSON(w, ok())
}

// inGameMode oyun sırasındaki bildirim tercihini doğrular.
func inGameMode(v string) string {
	switch v {
	case "quiet", "later":
		return v
	}
	return "show"
}

// popupState bildirim kartları için: SaveHarbor'un bildiği bir oyun açık mı, oyun sırasında ne yapılsın.
func (a *App) popupState() (bool, string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.running) > 0, inGameMode(a.data.Social.InGame)
}

// socialTrayItem tepsi menüsündeki "Arkadaşlar" satırı.
func (a *App) socialTrayText() string {
	if a.soc == nil || a.soc.UID() == "" {
		return ""
	}
	v := a.soc.View()
	on := 0
	for _, f := range v.Friends {
		if f.State != "offline" {
			on++
		}
	}
	t := i18n.T("Friends")
	if on > 0 {
		t += i18n.Tf(" (%d online)", on)
	}
	if n := v.Unread + v.Requests; n > 0 {
		t += i18n.Tf(" · %d new", n)
	}
	return t
}

var errBadPerson = i18n.E("invalid person")

// sharePlaying bu oyun açıkken arkadaşlara "oynuyor" denebilir mi (Birlikte Oyna için de)?
// Gizli oyunlar (1.0.1) ve oyun olmadığı bilinen programlar paylaşılmaz (kullanıcı oyun dediyse paylaşılır).
func sharePlaying(g *Game) bool {
	return g != nil && !g.Hidden && (userVouched(g) || !knownNonGame(g))
}
