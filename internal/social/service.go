// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package social

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"saveharbor/internal/core"
	"saveharbor/internal/i18n"
)

// Veritabanı yapısı (kurallar: firebase/database.rules.json)
//
//	pub/<uid>            {n, p, c}         herkese açık ad, fotoğraf, arkadaş kodu
//	codes/<KOD>          <uid>             arkadaş kodu → kullanıcı
//	em/<e-posta,anahtar> <uid>             e-postayla bulunmak isteyenler (0.7.2; sadece o e-postanın sahibi yazabilir)
//	emails/<sha256>      <uid>             eski (0.6–0.7.1) e-posta kaydı; artık sadece siliniyor
//	u/<uid>/req/<from>   {n, p, at}        gelen istekler
//	u/<uid>/sent/<to>    {n, p, at}        gönderilen istekler
//	u/<uid>/fr/<fid>     {n, p, since}     arkadaşlar
//	u/<uid>/st/<fid>     {s, g, a, gs, hb} arkadaşın durumu (arkadaş yazar)
//	u/<uid>/bl/<bid>     {n, at}           engellenenler
//	u/<uid>/ch/<cid>     {t, n, o, last, lf, lfn, at, un}  sohbet listesi (cid: dm-<a>-<b> ya da g-<id>)
//	chats/<cid>/m        {o, t, n, mem{uid:true}, at}       sohbet bilgisi
//	chats/<cid>/msg/<id> {f, x, at, k}     mesajlar
//
// Her kullanıcı sadece kendi u/<uid> düğümünü okur ve onu tek bir akışla dinler; arkadaşların
// durumları ve yeni mesaj bildirimleri yazan tarafından oraya da yazılır (fan-out). Böylece
// her SaveHarbor sunucuya tek bir bağlantı açar.

// Profile kullanıcının görünen bilgileri (Google hesabından).
type Profile struct {
	Name  string
	Photo string
	Email string
}

// Options sosyal tercihler.
type Options struct {
	Invisible bool // arkadaşlar beni çevrimdışı görsün
	EmailFind bool // e-postamla bulunabileyim
}

// Status bu bilgisayardaki durum.
type Status struct {
	Game    string
	AppID   int
	Since   int64  // ms
	GameKey string // core.GameKey (aynı oyunu farklı mağazalarda eşlemek için)
	Lan     string // "1" LAN var, "0" yok, "?" bilinmiyor
	Store   string // steam, gog, … ("" bağımsız)
}

// Notice arayüze/tepsiye giden sosyal bildirim.
type Notice struct {
	Kind  string // request, accepted, game, message
	Text  string
	Route string
	Chat  string
	Who   string   // bildirim kartının başlığı (kişi adı)
	Body  string   // bildirim kartının metni (mesaj, oyun adı…)
	Group string   // grup mesajıysa grubun adı
	From  string   // bildirimi doğuran kişinin uid'si (aynı kişiden gelenleri birleştirmek için)
	Coop  *CoopMsg // Kind "coop": Birlikte Oyna mesajı
}

// Person kısa kişi bilgisi.
type Person struct {
	UID   string `json:"uid"`
	Name  string `json:"name"`
	Photo string `json:"photo"`
	At    int64  `json:"at"`
}

// Friend arkadaş ve durumu.
type Friend struct {
	Person
	Since     int64  `json:"since"`
	State     string `json:"state"` // online, game, offline
	Game      string `json:"game"`
	AppID     int    `json:"appId"`
	GameSince int64  `json:"gameSince"`
	LastSeen  int64  `json:"lastSeen"`
	GameKey   string `json:"gameKey"`
	Lan       string `json:"lan"`
	Store     string `json:"store"`
}

// ChatItem sohbet listesindeki satır.
type ChatItem struct {
	ID           string `json:"id"`
	Type         string `json:"type"` // d (birebir), g (grup)
	Name         string `json:"name"`
	Other        string `json:"other,omitempty"`
	Last         string `json:"last"`
	LastFrom     string `json:"lastFrom"`
	LastFromName string `json:"lastFromName"`
	At           int64  `json:"at"`
	Unread       int    `json:"unread"`
}

// Message sohbet mesajı.
type Message struct {
	ID       string `json:"id"`
	From     string `json:"from"`
	FromName string `json:"fromName"`
	Photo    string `json:"photo"`
	Text     string `json:"text"`
	At       int64  `json:"at"`
	Sys      bool   `json:"sys,omitempty"`
}

// GroupInfo grup bilgisi.
type GroupInfo struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Owner   string   `json:"owner"`
	Members []Person `json:"members"`
}

// View arayüze giden durum.
type View struct {
	State     string     `json:"state"` // off, connecting, online, poll, error
	Error     string     `json:"error,omitempty"`
	Ready     bool       `json:"ready"`
	UID       string     `json:"uid"`
	Name      string     `json:"name"`
	Photo     string     `json:"photo"`
	Code      string     `json:"code"`
	Invisible bool       `json:"invisible"`
	EmailFind bool       `json:"emailFind"`
	Game      string     `json:"game"`
	Friends   []Friend   `json:"friends"`
	Incoming  []Person   `json:"incoming"`
	Outgoing  []Person   `json:"outgoing"`
	Blocked   []Person   `json:"blocked"`
	Chats     []ChatItem `json:"chats"`
	Unread    int        `json:"unread"`
	Requests  int        `json:"requests"`
	Rev       int64      `json:"rev"`
}

// OnlineWindow kalp atışı bu süreden eskiyse arkadaş çevrimdışı sayılır.
const OnlineWindow = 10 * time.Minute

// Heartbeat durum tazeleme aralığı.
const Heartbeat = 4 * time.Minute

type meta struct {
	Owner string
	Type  string
	Name  string
	Mem   []string
	at    time.Time
}

// Service arkadaşlık ve sohbet işlemleri.
type Service struct {
	C *Client

	// Uygulamanın verdikleri
	OnNotice func(Notice)
	OnChange func()
	Viewing  func() string             // şu an açık olan sohbet (bildirimi bastırmak için)
	Saved    func() (uid, code string) // bu bilgisayarda kayıtlı kod
	Save     func(uid, code string)    // kodu kaydet
	ProfileF func() Profile            // güncel profil
	OptionsF func() Options            // güncel tercihler
	StatusF  func() Status             // güncel oyun durumu
	Now      func() time.Time          // test için
	Sleep    func(context.Context, time.Duration) bool

	mu      sync.Mutex
	tree    *Tree
	uid     string
	code    string
	state   string
	lastErr string
	ready   bool
	rev     int64
	pub     map[string]Person
	metas   map[string]*meta
	kick    chan struct{}
	base    *Tree // bildirimi üretilmemiş değişikliklerden önceki hal
	settle  *time.Timer

	sendMu   sync.Mutex
	spam     spamState            // 1.1.0: kademeli spam cezası (spam.go)
	lastSend map[string]time.Time // sohbet -> son gönderim

	myBio  string     // 1.1.0: kendi herkese açık profilimiz (profile.go)
	mySC   []ShowItem // vitrin
	mineAt time.Time
}

// NewService servis oluşturur.
func NewService(c *Client) *Service {
	s := &Service{C: c, tree: &Tree{}, state: "off", pub: map[string]Person{}, metas: map[string]*meta{}, kick: make(chan struct{}, 1)}
	s.Now = time.Now
	if c != nil {
		s.Now = c.ServerNow // sunucu zamanıyla yazılan hb/t değerleriyle karşılaştırılır (0.8.1)
	}
	s.Sleep = func(ctx context.Context, d time.Duration) bool {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return false
		case <-t.C:
			return true
		}
	}
	return s
}

func (s *Service) prof() Profile {
	if s.ProfileF != nil {
		return s.ProfileF()
	}
	return Profile{}
}

func (s *Service) opts() Options {
	if s.OptionsF != nil {
		return s.OptionsF()
	}
	return Options{EmailFind: true}
}

func (s *Service) changed() {
	s.mu.Lock()
	s.rev++
	s.mu.Unlock()
	if s.OnChange != nil {
		s.OnChange()
	}
}

func (s *Service) setState(st, errText string) {
	s.mu.Lock()
	same := s.state == st && s.lastErr == errText
	s.state, s.lastErr = st, errText
	s.mu.Unlock()
	if !same {
		s.changed()
	}
}

// UID bağlı kullanıcının kimliği.
func (s *Service) UID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.uid
}

// Rev değişiklik sayacı.
func (s *Service) Rev() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rev
}

// Stop bağlantı kapanınca durumu sıfırlar.
func (s *Service) Stop() {
	s.mu.Lock()
	s.state, s.lastErr, s.ready = "off", "", false
	s.tree, s.base = &Tree{}, nil
	s.uid = ""
	s.metas = map[string]*meta{}
	s.mu.Unlock()
	s.changed()
}

// Kick durum yayınını hemen tetikler (oyun açıldı/kapandı, ayar değişti).
func (s *Service) Kick() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

// ---------------------------------------------------------------- bağlantı döngüsü

// Run iptal edilene kadar bağlı kalır: giriş, profil, durum yayını, akış.
func (s *Service) Run(ctx context.Context) {
	backoff := 2 * time.Second
	fails := 0
	for ctx.Err() == nil {
		s.setState("connecting", "")
		uid, err := s.C.SignIn(ctx)
		if err == nil {
			s.mu.Lock()
			if uid != s.uid {
				s.uid, s.tree, s.ready, s.code, s.base = uid, &Tree{}, false, "", nil
				s.metas = map[string]*meta{}
			}
			s.mu.Unlock()
			err = s.ensureProfile(ctx)
		}
		if err == nil {
			_ = s.loadMine(ctx) // 1.1.0: bio ve vitrin (kurallar yoksa boş)
			s.loadMute(ctx)     // 1.1.0: süren uzun spam cezası
		}
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			s.setState("error", friendlyErr(err))
			if !s.Sleep(ctx, backoff) {
				return
			}
			backoff = min(backoff*2, 2*time.Minute)
			continue
		}

		sub, cancel := context.WithCancel(ctx)
		go s.presenceLoop(sub)
		got := false
		if fails >= 3 {
			// Akış açılamıyor (ör. ücretsiz plandaki aynı anda bağlantı sınırı): bir süre aralıklı sorgula.
			// 1.1.0: her sorgu kullanıcının bütün dalını indirdiği için aralık 15 sn'den 60 sn'ye çıktı
			// (sınır dolunca herkes bu moda düşer ve aylık indirme kotasını birlikte eritirdi). Sohbet
			// açıkken (pencere önde) 20 sn: yazışma yavaşlamasın.
			s.setState("poll", "")
			end := s.Now().Add(5 * time.Minute)
			for sub.Err() == nil && s.Now().Before(end) {
				var root any
				if err := s.C.Get(sub, "u/"+uid, nil, &root); err == nil {
					s.apply([]Event{{Type: "put", Path: "/"}}, root)
				}
				if !s.Sleep(sub, s.pollEvery()) {
					break
				}
			}
			fails = 0
			err = nil
		} else {
			err = s.C.Stream(sub, "u/"+uid, func(ev Event) {
				if !got {
					got = true
					fails, backoff = 0, 2*time.Second
				}
				s.apply([]Event{ev}, nil)
			})
		}
		cancel()
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, ErrAuthRevoked) {
			continue
		}
		if !got {
			fails++
		}
		if err != nil {
			s.setState("connecting", friendlyErr(err))
		}
		if !s.Sleep(ctx, backoff) {
			return
		}
		backoff = min(backoff*2, time.Minute)
	}
}

func friendlyErr(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, ErrNotConfigured) {
		return i18n.T("The social server isn't set up.")
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		return i18n.T("Can't reach the server. Check your internet connection.")
	}
	return err.Error()
}

// presenceLoop durumu arkadaşlara yayınlar: başta, değişince ve kalp atışı olarak.
func (s *Service) presenceLoop(ctx context.Context) {
	_ = s.publish(ctx, false)
	t := time.NewTicker(Heartbeat)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-s.kick:
		}
		_ = s.publish(ctx, false)
	}
}

// GoOffline kapanırken arkadaşlara "çevrimdışı" yazar.
func (s *Service) GoOffline(ctx context.Context) {
	if s.UID() == "" {
		return
	}
	_ = s.publish(ctx, true)
}

func (s *Service) statusObj(off bool) map[string]any {
	o := s.opts()
	if off || o.Invisible {
		return map[string]any{"s": "off", "hb": ServerTime}
	}
	var st Status
	if s.StatusF != nil {
		st = s.StatusF()
	}
	if st.Game != "" {
		m := map[string]any{"s": "game", "g": trunc(st.Game, 80), "gs": st.Since, "hb": ServerTime}
		if st.AppID > 0 {
			m["a"] = st.AppID
		}
		if st.GameKey != "" {
			m["k"] = trunc(st.GameKey, 80)
		}
		if st.Lan == "1" || st.Lan == "0" || st.Lan == "?" {
			m["l"] = st.Lan
		}
		if st.Store != "" {
			m["m"] = trunc(st.Store, 20)
		}
		return m
	}
	return map[string]any{"s": "on", "hb": ServerTime}
}

func (s *Service) publish(ctx context.Context, off bool) error {
	s.mu.Lock()
	uid := s.uid
	var friends []string
	for f := range s.tree.Map("fr") {
		friends = append(friends, f)
	}
	s.mu.Unlock()
	if uid == "" || len(friends) == 0 {
		return nil
	}
	obj := s.statusObj(off)
	up := map[string]any{}
	for _, f := range friends {
		up["u/"+f+"/st/"+uid] = obj
	}
	err := s.C.Update(ctx, "", up)
	if err != nil && IsPermission(err) && (obj["k"] != nil || obj["l"] != nil || obj["m"] != nil) {
		// 0.8.0 kuralları (k/l/m) Firebase'de henüz yayınlanmamış olabilir: eski biçimle dene,
		// "X oynuyor" durumu yine gitsin.
		delete(obj, "k")
		delete(obj, "l")
		delete(obj, "m")
		for _, f := range friends {
			up["u/"+f+"/st/"+uid] = obj
		}
		err = s.C.Update(ctx, "", up)
	}
	if err != nil && IsPermission(err) {
		// Biri az önce arkadaşlıktan çıkarmış olabilir: tek tek dene.
		for _, f := range friends {
			_ = s.C.Put(ctx, "u/"+f+"/st/"+uid, obj)
		}
		return nil
	}
	return err
}

// ensureProfile herkese açık profili, arkadaş kodunu ve e-posta kaydını hazırlar.
func (s *Service) ensureProfile(ctx context.Context) error {
	uid := s.UID()
	p := s.prof()
	var pub map[string]any
	if err := s.C.Get(ctx, "pub/"+uid, nil, &pub); err != nil {
		return err
	}
	code := Str(pub, "c")
	if code != "" {
		var owner string
		if s.C.Get(ctx, "codes/"+code, nil, &owner) != nil || owner != uid {
			code = ""
		}
	}
	if code == "" && s.Saved != nil {
		if su, sc := s.Saved(); su == uid && sc != "" {
			var owner string
			if s.C.Get(ctx, "codes/"+sc, nil, &owner) == nil && owner == uid {
				code = sc
			}
		}
	}
	for i := 0; code == "" && i < 8; i++ {
		c := RandCode(6)
		err := s.C.Put(ctx, "codes/"+c, uid)
		if err == nil {
			code = c
		} else if !IsPermission(err) {
			return err
		}
	}
	if code == "" {
		return i18n.E("couldn't create a friend code")
	}
	name := strings.TrimSpace(p.Name)
	if name == "" {
		name = strings.SplitN(p.Email, "@", 2)[0]
	}
	if name == "" {
		name = "Oyuncu"
	}
	np := map[string]any{"n": trunc(name, 60), "c": code}
	if okPhoto(p.Photo) {
		np["p"] = p.Photo
	}
	if Str(pub, "n") != np["n"] || Str(pub, "c") != code || Str(pub, "p") != Str(np, "p") || len(pub) != len(np) {
		if err := s.C.Put(ctx, "pub/"+uid, np); err != nil {
			return err
		}
	}
	s.mu.Lock()
	s.code = code
	s.mu.Unlock()
	if s.Save != nil {
		s.Save(uid, code)
	}
	_ = s.syncEmail(ctx)
	return nil
}

// EmailHash eski sürümlerin (0.6–0.7.1) e-posta kaydında kullandığı özet. Kurallar bir özetin
// gerçekten yazan kişinin e-postası olduğunu denetleyemediği için başkasının e-postasını "kapmak"
// mümkündü; bu yüzden 0.7.2'den beri sadece eski kaydı silmek için kullanılır.
func EmailHash(email string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
	return hex.EncodeToString(sum[:])
}

// EmailKey e-postanın veritabanı anahtarı: küçük harf, "." yerine ",". Güvenlik kuralı aynı
// dönüşümü giriş anahtarındaki (doğrulanmış) e-postaya uygular; böylece bir e-posta kaydını sadece
// o e-postanın sahibi yazabilir. Anahtara giremeyecek karakter varsa "" döner.
func EmailKey(email string) string {
	e := strings.ToLower(strings.TrimSpace(email))
	at := strings.IndexByte(e, '@')
	if at <= 0 || at == len(e)-1 || len(e) > 200 || strings.ContainsAny(e, "$#[]/ ,") {
		return ""
	}
	for _, r := range e {
		if r < 32 || r == 127 {
			return ""
		}
	}
	return strings.ReplaceAll(e, ".", ",")
}

func (s *Service) syncEmail(ctx context.Context) error {
	uid, email := s.UID(), s.prof().Email
	if uid == "" || email == "" {
		return nil
	}
	key, h := EmailKey(email), EmailHash(email)
	if key != "" {
		var owner string
		err := s.C.Get(ctx, "em/"+key, nil, &owner)
		if err == nil {
			if s.opts().EmailFind && owner != uid {
				err = s.C.Put(ctx, "em/"+key, uid)
			} else if !s.opts().EmailFind && owner != "" {
				err = s.C.Delete(ctx, "em/"+key)
			}
		}
		if err == nil {
			// Yeni kayıt tamam: eski (özetli) kayıt bizimse sil.
			var legacy string
			if s.C.Get(ctx, "emails/"+h, nil, &legacy) == nil && legacy == uid {
				_ = s.C.Delete(ctx, "emails/"+h)
			}
			return nil
		}
		if !IsPermission(err) {
			return err
		}
		// Sunucuda yeni kurallar henüz yayınlanmamış: eski kayıtla devam et.
	}
	var owner string
	if err := s.C.Get(ctx, "emails/"+h, nil, &owner); err != nil {
		return err
	}
	if s.opts().EmailFind {
		if owner == "" {
			return s.C.Put(ctx, "emails/"+h, uid)
		}
		return nil
	}
	if owner == uid {
		return s.C.Delete(ctx, "emails/"+h)
	}
	return nil
}

// OptionsChanged tercihler değişince çağrılır.
func (s *Service) OptionsChanged(ctx context.Context) {
	if s.UID() == "" {
		return
	}
	_ = s.syncEmail(ctx)
	s.Kick()
	s.changed()
}

// ---------------------------------------------------------------- akış ve bildirimler

// apply akış olaylarını uygular ve değişikliklere göre bildirim üretir.
// root verilirse ağaç tamamen onunla değiştirilir (aralıklı sorgu).
// Tek bir güncelleme birkaç olay halinde gelebildiği için bildirimler kısa bir sessizlikten sonra
// "önceki hal ↔ şimdiki hal" karşılaştırmasıyla üretilir.
func (s *Service) apply(evs []Event, root any) {
	s.mu.Lock()
	var old *Tree
	if s.ready && s.base == nil {
		old = s.tree.Clone()
	}
	if root != nil || (len(evs) == 1 && evs[0].Data == nil && evs[0].Path == "/") {
		s.tree.Root = root
	} else {
		for _, ev := range evs {
			_ = s.tree.Apply(ev)
		}
	}
	first := !s.ready
	s.ready = true
	if root != nil {
		s.state, s.lastErr = "poll", ""
	} else if s.state != "online" && s.state != "poll" {
		s.state, s.lastErr = "online", ""
	}
	if old != nil {
		s.base = old
	}
	if !first {
		if s.settle == nil {
			s.settle = time.AfterFunc(SettleDelay, s.flush)
		} else {
			s.settle.Reset(SettleDelay)
		}
	}
	friends := len(s.tree.Map("fr"))
	s.mu.Unlock()
	if first && friends > 0 {
		s.Kick()
	}
	s.changed()
}

// SettleDelay bildirim üretmeden önce beklenen sessizlik.
var SettleDelay = 250 * time.Millisecond

func (s *Service) flush() {
	s.mu.Lock()
	base, uid := s.base, s.uid
	s.base = nil
	cur := s.tree.Clone()
	s.mu.Unlock()
	if base == nil {
		return
	}
	notices, newFriend := diff(base, cur, uid, s.viewing())
	if newFriend {
		s.Kick()
	}
	if s.OnNotice != nil {
		for _, n := range notices {
			s.OnNotice(n)
		}
	}
}

func (s *Service) viewing() string {
	if s.Viewing != nil {
		return s.Viewing()
	}
	return ""
}

func diff(old, cur *Tree, me, viewing string) (out []Notice, newFriend bool) {
	oReq, nReq := old.Map("req"), cur.Map("req")
	for k, v := range nReq {
		if _, ok := oReq[k]; !ok {
			m, _ := v.(map[string]any)
			out = append(out, Notice{Kind: "request", Text: i18n.Tf("%s sent you a friend request.", nameOr(Str(m, "n"))), Route: "#/friends/requests",
				Who: nameOr(Str(m, "n")), Body: i18n.T("sent you a friend request"), From: k})
		}
	}
	oFr, nFr := old.Map("fr"), cur.Map("fr")
	oSent := old.Map("sent")
	for k, v := range nFr {
		if _, ok := oFr[k]; !ok {
			newFriend = true
			if _, was := oSent[k]; was {
				m, _ := v.(map[string]any)
				out = append(out, Notice{Kind: "accepted", Text: i18n.Tf("%s accepted your friend request.", nameOr(Str(m, "n"))), Route: "#/friends",
					Who: nameOr(Str(m, "n")), Body: i18n.T("accepted your friend request"), From: k})
			}
		}
	}
	oSt, nSt := old.Map("st"), cur.Map("st")
	for k, v := range nSt {
		m, _ := v.(map[string]any)
		om := Sub(oSt, k)
		// 1.0.1: eski sürümdeki arkadaş oyun olmayan bir programı "oynuyor" diye yayınlayabilir: bildirim olmaz.
		if Str(m, "s") == "game" && Str(m, "g") != "" && !core.NonGameName(Str(m, "g")) && (Str(om, "s") != "game" || Str(om, "g") != Str(m, "g")) {
			if _, isFriend := nFr[k]; isFriend {
				out = append(out, Notice{Kind: "game", Text: i18n.Tf("%s is playing %s now.", nameOr(Str(Sub(nFr, k), "n")), Str(m, "g")), Route: "#/friends",
					Who: nameOr(Str(Sub(nFr, k), "n")), Body: Str(m, "g"), From: k})
			}
		}
	}
	oCh, nCh := old.Map("ch"), cur.Map("ch")
	for cid, v := range nCh {
		m, _ := v.(map[string]any)
		om := Sub(oCh, cid)
		if Num(m, "at") > Num(om, "at") && Str(m, "lf") != me && Str(m, "lf") != "" && cid != viewing {
			if _, blocked := cur.Map("bl")[Str(m, "lf")]; blocked {
				continue // engellenen kişinin grup mesajı bildirim olarak da gelmez
			}
			who, grp := nameOr(Str(m, "lfn")), ""
			if f := Sub(nFr, Str(m, "lf")); Str(f, "n") != "" {
				who = Str(f, "n") // arkadaşsa kendi kaydımızdaki ad (lfn'yi herhangi bir üye yazabilir)
			}
			if Str(m, "t") == "g" {
				grp = Str(m, "n")
			}
			text := who
			if grp != "" {
				text += " · " + grp
			}
			out = append(out, Notice{Kind: "message", Text: text + ": " + Str(m, "last"), Route: "#/friends/" + cid, Chat: cid,
				Who: who, Body: Str(m, "last"), Group: grp, From: Str(m, "lf")})
		}
	}
	out = append(out, coopDiff(old, cur)...)
	return
}

func nameOr(n string) string {
	if strings.TrimSpace(n) == "" {
		return i18n.T("A player")
	}
	return n
}

// View arayüz için güncel durum.
func (s *Service) View() View {
	s.mu.Lock()
	defer s.mu.Unlock()
	o := s.opts()
	p := s.prof()
	v := View{State: s.state, Error: s.lastErr, Ready: s.ready, UID: s.uid, Name: p.Name, Photo: p.Photo, Code: s.code,
		Invisible: o.Invisible, EmailFind: o.EmailFind, Rev: s.rev,
		Friends: []Friend{}, Incoming: []Person{}, Outgoing: []Person{}, Blocked: []Person{}, Chats: []ChatItem{}}
	if s.StatusF != nil {
		v.Game = s.StatusF().Game
	}
	now := s.Now().UnixMilli()
	st := s.tree.Map("st")
	for uid, x := range s.tree.Map("fr") {
		m, _ := x.(map[string]any)
		f := Friend{Person: Person{UID: uid, Name: nameOr(Str(m, "n")), Photo: Str(m, "p")}, Since: Num(m, "since"), State: "offline"}
		sm := Sub(st, uid)
		hb := Num(sm, "hb")
		f.LastSeen = hb
		if hb > 0 && now-hb < OnlineWindow.Milliseconds() {
			switch Str(sm, "s") {
			case "game":
				if core.NonGameName(Str(sm, "g")) { // 1.0.1: eski sürümden gelen oyun dışı program: sadece çevrimiçi
					f.State = "online"
					break
				}
				f.State, f.Game, f.AppID, f.GameSince = "game", Str(sm, "g"), int(Num(sm, "a")), Num(sm, "gs")
				f.GameKey, f.Lan, f.Store = Str(sm, "k"), Str(sm, "l"), Str(sm, "m")
			case "on":
				f.State = "online"
			}
		}
		if Str(sm, "s") == "off" {
			f.LastSeen = 0 // görünmez modda son görülme de gösterilmez
		}
		v.Friends = append(v.Friends, f)
	}
	rank := map[string]int{"game": 0, "online": 1, "offline": 2}
	sort.Slice(v.Friends, func(i, j int) bool {
		a, b := v.Friends[i], v.Friends[j]
		if rank[a.State] != rank[b.State] {
			return rank[a.State] < rank[b.State]
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	people := func(path string) []Person {
		out := []Person{}
		for uid, x := range s.tree.Map(path) {
			m, _ := x.(map[string]any)
			out = append(out, Person{UID: uid, Name: nameOr(Str(m, "n")), Photo: Str(m, "p"), At: Num(m, "at")})
		}
		sort.Slice(out, func(i, j int) bool { return out[i].At > out[j].At })
		return out
	}
	v.Incoming, v.Outgoing, v.Blocked = people("req"), people("sent"), people("bl")
	v.Requests = len(v.Incoming)
	for cid, x := range s.tree.Map("ch") {
		m, _ := x.(map[string]any)
		c := ChatItem{ID: cid, Type: Str(m, "t"), Name: Str(m, "n"), Other: Str(m, "o"), Last: Str(m, "last"), LastFrom: Str(m, "lf"), LastFromName: Str(m, "lfn"), At: Num(m, "at"), Unread: int(Num(m, "un"))}
		if c.Type == "d" {
			if f, ok := s.tree.Map("fr")[c.Other].(map[string]any); ok && Str(f, "n") != "" {
				c.Name = Str(f, "n")
			}
		}
		// "Son yazan" adını sohbetteki herhangi bir üye yazabilir: bildiğimiz kişiyse kendi
		// kaydımızdaki adı göster (0.9.4).
		if f, ok := s.tree.Map("fr")[c.LastFrom].(map[string]any); ok && Str(f, "n") != "" {
			c.LastFromName = Str(f, "n")
		} else if p, ok := s.pub[c.LastFrom]; ok {
			c.LastFromName = p.Name
		}
		if c.Name == "" {
			c.Name = i18n.T("Chat")
		}
		v.Unread += c.Unread
		v.Chats = append(v.Chats, c)
	}
	sort.Slice(v.Chats, func(i, j int) bool { return v.Chats[i].At > v.Chats[j].At })
	return v
}

// ---------------------------------------------------------------- kişiler

func (s *Service) need() (string, error) {
	uid := s.UID()
	if uid == "" {
		return "", i18n.E("you're not connected to the social server")
	}
	return uid, nil
}

func (s *Service) myCard() map[string]any {
	p := s.prof()
	m := map[string]any{"n": trunc(nameOr(p.Name), 60), "at": ServerTime}
	if okPhoto(p.Photo) {
		m["p"] = p.Photo
	}
	return m
}

// okPhoto kurallara uyan fotoğraf adresi mi? 0.9.4: sadece Google profil fotoğrafları; başka
// bir sunucudaki resim, isteği yollayan yabancıya fotoğrafı açanın IP adresini gösterirdi.
func okPhoto(u string) bool { return len(u) <= 500 && photoRe.MatchString(u) }

var photoRe = regexp.MustCompile(`^https://lh[0-9]+\.googleusercontent\.com/[^\s"'<>\\]*$`)

// NormalizeCode "sh-7k2 qmx" → "7K2QMX".
func NormalizeCode(q string) string {
	q = strings.ToUpper(strings.TrimSpace(q))
	q = strings.TrimPrefix(q, "SH-")
	q = strings.TrimPrefix(q, "SH")
	q = strings.NewReplacer(" ", "", "-", "", "#", "").Replace(q)
	return q
}

// Find arkadaş kodu ya da e-postayla kişi bulur.
func (s *Service) Find(ctx context.Context, q string) (Person, error) {
	me, err := s.need()
	if err != nil {
		return Person{}, err
	}
	q = strings.TrimSpace(q)
	if q == "" {
		return Person{}, i18n.E("type a friend code or an email")
	}
	var uid string
	if strings.Contains(q, "@") {
		if key := EmailKey(q); key != "" {
			err := s.C.Get(ctx, "em/"+key, nil, &uid)
			if IsPermission(err) { // yeni kurallar sunucuda henüz yok: eski kayda bak
				err = s.C.Get(ctx, "emails/"+EmailHash(q), nil, &uid)
			}
			if err != nil {
				return Person{}, err
			}
		}
		if uid == "" {
			return Person{}, i18n.E("nobody using SaveHarbor was found with this email (or they turned off being found by email). Ask for their friend code")
		}
	} else {
		code := NormalizeCode(q)
		ok := len(code) >= 4 && len(code) <= 10
		for _, r := range code {
			if !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
				ok = false
			}
		}
		if !ok {
			return Person{}, i18n.E("a friend code looks like SH-7K2QMX")
		}
		if err := s.C.Get(ctx, "codes/"+code, nil, &uid); err != nil {
			return Person{}, err
		}
		if uid == "" {
			return Person{}, i18n.E("no user found with this code")
		}
	}
	if uid == me {
		return Person{}, i18n.E("that's your own account")
	}
	p, err := s.person(ctx, uid, true)
	if err != nil {
		return Person{}, err
	}
	return p, nil
}

func (s *Service) person(ctx context.Context, uid string, fresh bool) (Person, error) {
	s.mu.Lock()
	if uid == s.uid {
		s.mu.Unlock()
		p := s.prof()
		return Person{UID: uid, Name: nameOr(p.Name), Photo: p.Photo}, nil
	}
	if !fresh {
		if f, ok := s.tree.Map("fr")[uid].(map[string]any); ok {
			s.mu.Unlock()
			return Person{UID: uid, Name: nameOr(Str(f, "n")), Photo: Str(f, "p")}, nil
		}
		if p, ok := s.pub[uid]; ok {
			s.mu.Unlock()
			return p, nil
		}
	}
	s.mu.Unlock()
	var m map[string]any
	if err := s.C.Get(ctx, "pub/"+uid, nil, &m); err != nil {
		return Person{}, err
	}
	p := Person{UID: uid, Name: nameOr(Str(m, "n")), Photo: Str(m, "p")}
	s.mu.Lock()
	s.pub[uid] = p
	s.mu.Unlock()
	return p, nil
}

func (s *Service) has(path string) (map[string]any, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.tree.Get(path).(map[string]any)
	return m, ok
}

// SendRequest arkadaşlık isteği yollar (karşı taraf zaten istek yollamışsa kabul eder).
func (s *Service) SendRequest(ctx context.Context, uid string) (string, error) {
	me, err := s.need()
	if err != nil {
		return "", err
	}
	if uid == "" || uid == me {
		return "", i18n.E("invalid person")
	}
	if _, ok := s.has("fr/" + uid); ok {
		return "", i18n.E("you're already friends")
	}
	if _, ok := s.has("bl/" + uid); ok {
		return "", i18n.E("you blocked this person; unblock them in Blocked first")
	}
	if _, ok := s.has("req/" + uid); ok {
		return "accepted", s.Accept(ctx, uid)
	}
	if _, ok := s.has("sent/" + uid); ok {
		return "", i18n.E("request already sent, waiting for an answer")
	}
	p, err := s.person(ctx, uid, true)
	if err != nil {
		return "", err
	}
	theirs := map[string]any{"n": trunc(p.Name, 60), "at": ServerTime}
	if okPhoto(p.Photo) {
		theirs["p"] = p.Photo
	}
	err = s.C.Update(ctx, "", map[string]any{
		"u/" + uid + "/req/" + me:  s.myCard(),
		"u/" + me + "/sent/" + uid: theirs,
	})
	if IsPermission(err) {
		return "", i18n.E("couldn't send the request")
	}
	if err != nil {
		return "", err
	}
	// Sunucudaki yazı akıştan geri gelene kadar da "gönderildi" görünsün: arka arka iki tıklama ikinci
	// isteği yollamasın, giden istekler listesi hemen dolsun (akış gelince aynı kayıt üzerine yazılır).
	local := map[string]any{"n": theirs["n"], "at": float64(s.C.ServerNow().UnixMilli())}
	if p, ok := theirs["p"]; ok {
		local["p"] = p
	}
	s.mu.Lock()
	if s.tree.Get("sent/"+uid) == nil {
		s.tree.Set("sent/"+uid, local)
	}
	s.mu.Unlock()
	s.changed()
	return "sent", nil
}

// Accept gelen isteği kabul eder.
func (s *Service) Accept(ctx context.Context, uid string) error {
	me, err := s.need()
	if err != nil {
		return err
	}
	m, ok := s.has("req/" + uid)
	if !ok {
		return i18n.E("request not found")
	}
	theirs := map[string]any{"n": trunc(nameOr(Str(m, "n")), 60), "since": ServerTime}
	if p := Str(m, "p"); okPhoto(p) {
		theirs["p"] = p
	}
	mine := s.myCard()
	delete(mine, "at")
	mine["since"] = ServerTime
	err = s.C.Update(ctx, "", map[string]any{
		"u/" + me + "/fr/" + uid:   theirs,
		"u/" + uid + "/fr/" + me:   mine,
		"u/" + me + "/req/" + uid:  nil,
		"u/" + uid + "/sent/" + me: nil,
	})
	if err != nil {
		if IsPermission(err) {
			return i18n.E("couldn't accept the request (it may have been withdrawn)")
		}
		return err
	}
	_ = s.C.Put(ctx, "u/"+uid+"/st/"+me, s.statusObj(false))
	return nil
}

// Reject gelen isteği reddeder (karşı tarafa bildirim gitmez).
func (s *Service) Reject(ctx context.Context, uid string) error {
	me, err := s.need()
	if err != nil {
		return err
	}
	return s.C.Update(ctx, "", map[string]any{"u/" + me + "/req/" + uid: nil, "u/" + uid + "/sent/" + me: nil})
}

// Cancel gönderilen isteği geri çeker.
func (s *Service) Cancel(ctx context.Context, uid string) error {
	me, err := s.need()
	if err != nil {
		return err
	}
	return s.C.Update(ctx, "", map[string]any{"u/" + me + "/sent/" + uid: nil, "u/" + uid + "/req/" + me: nil})
}

// unfriendPaths arkadaşlığı iki taraftan siler. Eski istekler de silinir (0.9.4): eski
// kurallarda kabul edenin kutusunda kalan istek, onun kendini sonradan geri eklemesine yarıyordu.
func unfriendPaths(me, uid string) map[string]any {
	return map[string]any{
		"u/" + me + "/fr/" + uid: nil, "u/" + uid + "/fr/" + me: nil,
		"u/" + me + "/st/" + uid: nil, "u/" + uid + "/st/" + me: nil,
		"u/" + me + "/req/" + uid: nil, "u/" + uid + "/req/" + me: nil,
		"u/" + me + "/sent/" + uid: nil, "u/" + uid + "/sent/" + me: nil,
	}
}

// Unfriend arkadaşlıktan çıkarır (iki taraftan da).
func (s *Service) Unfriend(ctx context.Context, uid string) error {
	me, err := s.need()
	if err != nil {
		return err
	}
	return s.C.Update(ctx, "", unfriendPaths(me, uid))
}

// Block engeller: arkadaşlık ve istekler silinir, bir daha istek yollayamaz ve birebir yazamaz.
func (s *Service) Block(ctx context.Context, uid string) error {
	me, err := s.need()
	if err != nil {
		return err
	}
	if uid == me || uid == "" {
		return i18n.E("invalid person")
	}
	p, _ := s.person(ctx, uid, false)
	up := unfriendPaths(me, uid)
	up["u/"+me+"/bl/"+uid] = map[string]any{"n": trunc(nameOr(p.Name), 60), "at": ServerTime}
	up["u/"+me+"/req/"+uid] = nil
	up["u/"+me+"/sent/"+uid] = nil
	up["u/"+uid+"/req/"+me] = nil
	up["u/"+uid+"/sent/"+me] = nil
	return s.C.Update(ctx, "", up)
}

// Unblock engeli kaldırır.
func (s *Service) Unblock(ctx context.Context, uid string) error {
	me, err := s.need()
	if err != nil {
		return err
	}
	return s.C.Delete(ctx, "u/"+me+"/bl/"+uid)
}

// IsBlocked bu kişiyi engelledim mi?
func (s *Service) IsBlocked(uid string) bool {
	_, ok := s.has("bl/" + uid)
	return ok
}

// ---------------------------------------------------------------- sohbetler

// DMID iki kişi arasındaki birebir sohbetin kimliği. Firebase kullanıcı kimliklerinde "-" olmadığı
// için güvenlik kuralları karşı tarafı bu kimlikten çıkarabilir.
func DMID(a, b string) string {
	if a > b {
		a, b = b, a
	}
	return "dm-" + a + "-" + b
}

func dmMembers(cid string) []string {
	p := strings.Split(strings.TrimPrefix(cid, "dm-"), "-")
	if len(p) != 2 {
		return nil
	}
	return p
}

// OpenDM arkadaşla birebir sohbeti açar (yoksa oluşturur).
func (s *Service) OpenDM(ctx context.Context, uid string) (string, error) {
	me, err := s.need()
	if err != nil {
		return "", err
	}
	cid := DMID(me, uid)
	if _, ok := s.has("ch/" + cid); ok {
		return cid, nil
	}
	if _, ok := s.has("fr/" + uid); !ok {
		return "", i18n.E("you can only chat with your friends")
	}
	var m map[string]any
	err = s.C.Get(ctx, "chats/"+cid+"/m", nil, &m)
	if err != nil && !IsPermission(err) {
		return "", err
	}
	if m == nil {
		err = s.C.Put(ctx, "chats/"+cid+"/m", map[string]any{"o": me, "t": "d", "mem": map[string]any{me: true, uid: true}, "at": ServerTime})
		if err != nil && !IsPermission(err) {
			return "", err
		}
	}
	p, _ := s.person(ctx, uid, false)
	idx := map[string]any{"t": "d", "o": uid, "n": trunc(p.Name, 60), "at": ServerTime, "un": 0}
	if err := s.C.Update(ctx, "u/"+me+"/ch/"+cid, idx); err != nil {
		return "", err
	}
	return cid, nil
}

func (s *Service) chatMeta(ctx context.Context, cid string, fresh bool) (*meta, error) {
	s.mu.Lock()
	mt := s.metas[cid]
	s.mu.Unlock()
	if mt != nil && !fresh && time.Since(mt.at) < 30*time.Second {
		return mt, nil
	}
	var m map[string]any
	if err := s.C.Get(ctx, "chats/"+cid+"/m", nil, &m); err != nil {
		if IsPermission(err) {
			return nil, i18n.E("you don't have access to this chat (you may have been removed from the group)")
		}
		return nil, err
	}
	if m == nil {
		return nil, i18n.E("chat not found")
	}
	mt = &meta{Owner: Str(m, "o"), Type: Str(m, "t"), Name: Str(m, "n"), at: time.Now()}
	for k := range Sub(m, "mem") {
		mt.Mem = append(mt.Mem, k)
	}
	sort.Strings(mt.Mem)
	s.mu.Lock()
	s.metas[cid] = mt
	s.mu.Unlock()
	return mt, nil
}

func preview(text string) string {
	text = strings.TrimSpace(text)
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		text = strings.TrimSpace(text[:i]) + " …"
	}
	return trunc(text, 90)
}

func trunc(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
}

// MaxMessage bir mesajın en fazla uzunluğu (1.1.0: 2000'den 500'e; sunucu kuralı eski sürümler
// için 2000'de kalıyor).
const MaxMessage = 500

// PollEvery / PollEveryChat akış açılamadığında sorgu aralığı (1.1.0).
var (
	PollEvery     = 60 * time.Second
	PollEveryChat = 20 * time.Second
)

func (s *Service) pollEvery() time.Duration {
	if s.viewing() != "" {
		return PollEveryChat
	}
	return PollEvery
}

// Send mesaj gönderir.
func (s *Service) Send(ctx context.Context, cid, text string) error {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if text == "" {
		return i18n.E("empty message")
	}
	if utf8.RuneCountInString(text) > MaxMessage {
		return i18n.E("message too long (500 characters max)")
	}
	if err := s.allowSend(time.Now(), text); err != nil {
		return err
	}
	return s.post(ctx, cid, text, false)
}

// Mesaj gönderme hızı (0.9.1). Sunucu kuralı da aynı sohbete yarım saniyeden sık yazmayı reddeder
// (firebase/database.rules.json). 1.1.0: sınırı aşmak kademeli ceza getirir (spam.go).
const (
	sendBurst  = 8                // art arda en fazla bu kadar mesaj…
	sendWindow = 10 * time.Second // …bu süre içinde
	sendGap    = 600 * time.Millisecond
)

// waitGap aynı sohbete son mesajdan bu yana sendGap geçmediyse bekler (sunucu kuralına takılmasın).
func (s *Service) waitGap(ctx context.Context, cid string) {
	s.sendMu.Lock()
	if s.lastSend == nil {
		s.lastSend = map[string]time.Time{}
	}
	wait := sendGap - time.Since(s.lastSend[cid])
	s.sendMu.Unlock()
	if wait > 0 {
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
}

func (s *Service) markSent(cid string) {
	s.sendMu.Lock()
	if s.lastSend == nil {
		s.lastSend = map[string]time.Time{}
	}
	s.lastSend[cid] = time.Now()
	s.sendMu.Unlock()
}

func (s *Service) post(ctx context.Context, cid, text string, sys bool) error {
	me, err := s.need()
	if err != nil {
		return err
	}
	for attempt := 0; attempt < 2; attempt++ {
		var members []string
		title := map[string]string{}
		other := map[string]string{}
		typ := "g"
		if strings.HasPrefix(cid, "dm-") {
			typ = "d"
			members = dmMembers(cid)
			if len(members) != 2 {
				return i18n.E("invalid chat")
			}
			for _, m := range members {
				o := members[0]
				if o == m {
					o = members[1]
				}
				p, _ := s.person(ctx, o, false)
				title[m], other[m] = p.Name, o
			}
		} else {
			mt, err := s.chatMeta(ctx, cid, attempt > 0)
			if err != nil {
				return err
			}
			members = mt.Mem
			for _, m := range members {
				title[m] = mt.Name
			}
		}
		mid := PushID()
		msg := map[string]any{"f": me, "x": text, "at": ServerTime}
		if sys {
			msg["k"] = "sys"
		}
		up := map[string]any{"chats/" + cid + "/msg/" + mid: msg}
		myName := trunc(nameOr(s.prof().Name), 60)
		for _, m := range members {
			base := "u/" + m + "/ch/" + cid + "/"
			up[base+"t"] = typ
			up[base+"n"] = trunc(nameOr(title[m]), 60)
			if typ == "d" {
				up[base+"o"] = other[m]
			}
			up[base+"last"] = preview(text)
			up[base+"lf"] = me
			up[base+"lfn"] = myName
			up[base+"at"] = ServerTime
			if m == me {
				up[base+"un"] = 0
			} else {
				up[base+"un"] = Increment(1)
			}
		}
		s.waitGap(ctx, cid)
		err = s.C.Update(ctx, "", up)
		s.markSent(cid)
		if err == nil {
			return nil
		}
		if !IsPermission(err) {
			return err
		}
		// Sunucunun hız kuralı (karşı taraf aynı anda yazdıysa) da izin hatası verir: biraz bekleyip
		// bir kez daha denenir; ikinci denemede sohbet bilgisi de tazelenir.
		if typ == "d" {
			return i18n.E("couldn't send the message: you're no longer friends")
		}
	}
	return i18n.E("couldn't send the message: you're not in this group")
}

// Messages sohbetin mesajlarını getirir. after verilirse ondan sonrakiler, before verilirse ondan öncekiler.
func (s *Service) Messages(ctx context.Context, cid, after, before string, limit int) ([]Message, error) {
	if _, err := s.need(); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 60
	}
	q := url.Values{"orderBy": {`"$key"`}}
	switch {
	case after != "":
		q.Set("startAt", quote(after))
		q.Set("limitToFirst", itoa(200))
	case before != "":
		q.Set("endAt", quote(before))
		q.Set("limitToLast", itoa(limit+1))
	default:
		q.Set("limitToLast", itoa(limit))
	}
	var raw map[string]map[string]any
	if err := s.C.Get(ctx, "chats/"+cid+"/msg", q, &raw); err != nil {
		if IsPermission(err) {
			return nil, i18n.E("you don't have access to this chat")
		}
		return nil, err
	}
	keys := make([]string, 0, len(raw))
	for k := range raw {
		if k != after && k != before {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	out := make([]Message, 0, len(keys))
	for _, k := range keys {
		m := raw[k]
		msg := Message{ID: k, From: Str(m, "f"), Text: Str(m, "x"), At: Num(m, "at"), Sys: Str(m, "k") == "sys"}
		if p, err := s.person(ctx, msg.From, false); err == nil {
			msg.FromName, msg.Photo = p.Name, p.Photo
		}
		if s.IsBlocked(msg.From) {
			// Sistem satırı da olsa: engellenen kişi "sys" işaretiyle engeli aşamasın (0.9.4).
			msg.Text, msg.Sys = "", false // arayüz "engellediğin kişinin mesajı" diye gösterir
		}
		out = append(out, msg)
	}
	return out, nil
}

func quote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// MarkRead sohbeti okundu yapar.
func (s *Service) MarkRead(ctx context.Context, cid string) error {
	me, err := s.need()
	if err != nil {
		return err
	}
	m, ok := s.has("ch/" + cid)
	if !ok || Num(m, "un") == 0 {
		return nil
	}
	return s.C.Put(ctx, "u/"+me+"/ch/"+cid+"/un", 0)
}

// HideChat sohbeti listeden kaldırır (yeni mesaj gelirse geri gelir).
func (s *Service) HideChat(ctx context.Context, cid string) error {
	me, err := s.need()
	if err != nil {
		return err
	}
	return s.C.Delete(ctx, "u/"+me+"/ch/"+cid)
}

// ---------------------------------------------------------------- gruplar

// MaxGroup bir gruptaki en fazla kişi.
const MaxGroup = 20

func cleanName(n string) (string, error) {
	n = strings.Join(strings.Fields(n), " ")
	if n == "" {
		return "", i18n.E("the group name can't be empty")
	}
	return trunc(n, 40), nil
}

// CreateGroup arkadaşlarla grup sohbeti kurar.
func (s *Service) CreateGroup(ctx context.Context, name string, uids []string) (string, error) {
	me, err := s.need()
	if err != nil {
		return "", err
	}
	if name, err = cleanName(name); err != nil {
		return "", err
	}
	mem := map[string]any{me: true}
	for _, u := range uids {
		if _, ok := s.has("fr/" + u); ok {
			mem[u] = true
		}
	}
	if len(mem) < 2 {
		return "", i18n.E("add at least one friend to the group")
	}
	if len(mem) > MaxGroup {
		return "", i18n.E("a group can have at most 20 people")
	}
	cid := "g-" + PushID()
	if err := s.C.Put(ctx, "chats/"+cid+"/m", map[string]any{"o": me, "t": "g", "n": name, "mem": mem, "at": ServerTime}); err != nil {
		if IsPermission(err) {
			return "", i18n.E("couldn't create the group (someone you added may no longer be your friend)")
		}
		return "", err
	}
	if err := s.post(ctx, cid, i18n.Tf("%s created the group.", nameOr(s.prof().Name)), true); err != nil {
		return cid, err
	}
	return cid, nil
}

// Group grup bilgisi ve üyeleri.
func (s *Service) Group(ctx context.Context, cid string) (GroupInfo, error) {
	mt, err := s.chatMeta(ctx, cid, true)
	if err != nil {
		return GroupInfo{}, err
	}
	g := GroupInfo{ID: cid, Name: mt.Name, Owner: mt.Owner, Members: []Person{}}
	for _, u := range mt.Mem {
		p, err := s.person(ctx, u, false)
		if err != nil {
			p = Person{UID: u, Name: i18n.T("A player")}
		}
		g.Members = append(g.Members, p)
	}
	sort.Slice(g.Members, func(i, j int) bool {
		if (g.Members[i].UID == g.Owner) != (g.Members[j].UID == g.Owner) {
			return g.Members[i].UID == g.Owner
		}
		return strings.ToLower(g.Members[i].Name) < strings.ToLower(g.Members[j].Name)
	})
	return g, nil
}

func (s *Service) ownGroup(ctx context.Context, cid string) (string, *meta, error) {
	me, err := s.need()
	if err != nil {
		return "", nil, err
	}
	mt, err := s.chatMeta(ctx, cid, true)
	if err != nil {
		return "", nil, err
	}
	if mt.Type != "g" {
		return "", nil, i18n.E("this isn't a group")
	}
	if mt.Owner != me {
		return "", nil, i18n.E("only the group's owner can do this")
	}
	return me, mt, nil
}

// GroupAdd gruba arkadaş ekler (sadece grubu kuran).
func (s *Service) GroupAdd(ctx context.Context, cid string, uids []string) error {
	_, mt, err := s.ownGroup(ctx, cid)
	if err != nil {
		return err
	}
	up := map[string]any{}
	var names []string
	for _, u := range uids {
		if _, ok := s.has("fr/" + u); !ok {
			continue
		}
		up["chats/"+cid+"/m/mem/"+u] = true
		p, _ := s.person(ctx, u, false)
		names = append(names, p.Name)
	}
	if len(up) == 0 {
		return i18n.E("no friends selected to add")
	}
	if len(mt.Mem)+len(up) > MaxGroup {
		return i18n.E("a group can have at most 20 people")
	}
	if err := s.C.Update(ctx, "", up); err != nil {
		return err
	}
	s.forget(cid)
	return s.post(ctx, cid, i18n.Tf("%s joined the group.", strings.Join(names, ", ")), true)
}

// GroupKick gruptan çıkarır (sadece grubu kuran).
func (s *Service) GroupKick(ctx context.Context, cid, uid string) error {
	me, _, err := s.ownGroup(ctx, cid)
	if err != nil {
		return err
	}
	if uid == me {
		return i18n.E("to remove yourself, leave the group")
	}
	p, _ := s.person(ctx, uid, false)
	if err := s.C.Update(ctx, "", map[string]any{"chats/" + cid + "/m/mem/" + uid: nil, "u/" + uid + "/ch/" + cid: nil}); err != nil {
		return err
	}
	s.forget(cid)
	return s.post(ctx, cid, i18n.Tf("%s was removed from the group.", p.Name), true)
}

// GroupRename grubun adını değiştirir (sadece grubu kuran).
func (s *Service) GroupRename(ctx context.Context, cid, name string) error {
	if _, _, err := s.ownGroup(ctx, cid); err != nil {
		return err
	}
	name, err := cleanName(name)
	if err != nil {
		return err
	}
	if err := s.C.Put(ctx, "chats/"+cid+"/m/n", name); err != nil {
		return err
	}
	s.forget(cid)
	return s.post(ctx, cid, i18n.Tf("The group was renamed to \"%s\".", name), true)
}

// GroupLeave gruptan ayrılır. Grubu kuran ayrılırsa yönetim başka bir üyeye geçer; tek kişiyse grup silinir.
func (s *Service) GroupLeave(ctx context.Context, cid string) error {
	me, err := s.need()
	if err != nil {
		return err
	}
	mt, err := s.chatMeta(ctx, cid, true)
	if err != nil {
		// Zaten çıkarılmışsak listeden kaldırmak yeter.
		_ = s.C.Delete(ctx, "u/"+me+"/ch/"+cid)
		return nil
	}
	var others []string
	for _, u := range mt.Mem {
		if u != me {
			others = append(others, u)
		}
	}
	if len(others) == 0 {
		return s.GroupDelete(ctx, cid)
	}
	_ = s.post(ctx, cid, i18n.Tf("%s left the group.", nameOr(s.prof().Name)), true)
	if mt.Owner == me {
		if err := s.C.Put(ctx, "chats/"+cid+"/m/o", others[0]); err != nil {
			return err
		}
	}
	err = s.C.Update(ctx, "", map[string]any{"chats/" + cid + "/m/mem/" + me: nil, "u/" + me + "/ch/" + cid: nil})
	s.forget(cid)
	return err
}

// GroupDelete grubu herkes için siler (sadece grubu kuran).
func (s *Service) GroupDelete(ctx context.Context, cid string) error {
	_, mt, err := s.ownGroup(ctx, cid)
	if err != nil {
		return err
	}
	up := map[string]any{}
	for _, u := range mt.Mem {
		up["u/"+u+"/ch/"+cid] = nil
	}
	if err := s.C.Update(ctx, "", up); err != nil {
		return err
	}
	_ = s.C.Delete(ctx, "chats/"+cid+"/msg")
	err = s.C.Delete(ctx, "chats/"+cid+"/m")
	s.forget(cid)
	return err
}

func (s *Service) forget(cid string) {
	s.mu.Lock()
	delete(s.metas, cid)
	s.mu.Unlock()
}
