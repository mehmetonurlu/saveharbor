// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

// Package coop, SaveHarbor uygulamasındaki "Birlikte Oyna" oturum yöneticisidir:
// davet → kabul → bağlanma → bitiş akışı. Firebase (social) ile mesajlaşır, ağ
// servisine (saveharbor-net) netproto istekleri yollar. Platformdan bağımsızdır.
//
// Topoloji yıldız: daveti yapan "ev sahibi"dir; her misafir sadece ev sahibine bağlanır
// (LAN oyunlarında misafirler zaten sadece kurucuyla konuşur). Ev sahibi aynı oturuma
// en fazla 7 misafir ekleyebilir.
//
// Gizlilik: davette sadece oyun ve sanal IP gider. Genel IP'ler (adaylar) misafir kabul
// edince ve sadece o kişiyle paylaşılır; oturum bitince Firebase'den silinir.
package coop

import (
	"context"
	"encoding/hex"
	"errors"

	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"saveharbor/internal/core"
	"saveharbor/internal/i18n"
	"saveharbor/internal/netproto"
	"saveharbor/internal/social"
	"saveharbor/internal/vip"
)

// Social Firebase tarafı (social.Service uyar; testlerde sahte).
type Social interface {
	UID() string
	SendCoop(ctx context.Context, to, sid string, o social.Offer) error
	ForgetCoop(ctx context.Context, sid string) error
	ClaimIP(ctx context.Context, gen func(attempt int) netip.Addr) (netip.Addr, error)
	NetConfig(ctx context.Context) (social.NetCfg, error)
	IDToken(ctx context.Context) (string, error)
}

// Net ağ servisi istemcisi. Servis kurulu değilse ErrNotInstalled döner.
type Net interface {
	Call(req netproto.Request) (netproto.Response, error)
}

// Hatalar.
var (
	ErrNotInstalled = i18n.E("Play Together needs the virtual network service installed once.")
	ErrExpired      = i18n.E("The invite has expired.")
	ErrNoGame       = i18n.E("Open the game from SaveHarbor first.")
	ErrMaxGuests    = i18n.E("A session can have at most 7 friends.")
)

// DefaultStun ücretsiz STUN sunucuları.
var DefaultStun = []string{"stun.l.google.com:19302", "stun1.l.google.com:19302", "stun.cloudflare.com:3478"}

// MaxGuests ev sahibi başına misafir.
const MaxGuests = 7

// Game o an oynanan oyun.
type Game struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Lan   string `json:"lan"` // "1", "0", "?"
	Store string `json:"store"`
}

// Peer oturumdaki bir arkadaş.
type Peer struct {
	UID   string `json:"uid"`
	Name  string `json:"name"`
	State string `json:"state"` // invited, connecting, connected, reconnecting, failed, rejected, expired
	Path  string `json:"path"`  // lan, v6, stun, upnp, relay
	RTTms int    `json:"rttMs"`
	IP    string `json:"ip"`
	Err   string `json:"error,omitempty"`

	pub       string
	cands     []string
	invitedAt time.Time
	lastMsg   string
}

// Session bir Birlikte Oyna oturumu.
type Session struct {
	Sid      string  `json:"sid"`
	Host     bool    `json:"host"`
	HostUID  string  `json:"hostUid"`
	HostName string  `json:"hostName"`
	Game     string  `json:"game"`
	GameName string  `json:"gameName"`
	State    string  `json:"state"` // pending (misafirin cevabı bekleniyor), active
	Peers    []*Peer `json:"peers"`
	At       int64   `json:"at"` // davet zamanı (ms)

	peers map[string]*Peer
	sent  bool // bilgilerimizi (aday) yolladık mı
}

// View arayüze giden durum.
type View struct {
	Installed bool       `json:"installed"`
	Conflict  string     `json:"conflict,omitempty"`
	MyIP      string     `json:"myIp"`
	NAT       string     `json:"nat,omitempty"`
	Sessions  []*Session `json:"sessions"`
	Error     string     `json:"error,omitempty"`
	Now       int64      `json:"now"` // sunucu saatine göre şimdi (ms); arayüz geri sayımı bilgisayar saatine güvenmesin (0.8.1)
}

// Manager oturum yöneticisi.
type Manager struct {
	S          Social
	N          Net
	Game       func() Game
	Now        func() time.Time
	LocalAddrs func() string // ağ değişimini fark etmek için (adreslerin özeti)
	OnChange   func()
	Notify     func(kind, title, text, sid string) // kind: invite, accepted, rejected, connected, ended, failed

	mu        sync.Mutex
	sessions  map[string]*Session
	ip        netip.Addr
	cfg       *social.NetCfg
	cfgAt     time.Time
	installed int // 0 bilinmiyor, 1 evet, -1 hayır
	conflict  string
	proto     int // servisin protokol sürümü (hello)
	nat       string
	lastAddrs string
	addrsAt   time.Time
	lastErr   string
}

func (m *Manager) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

func (m *Manager) changed() {
	if m.OnChange != nil {
		m.OnChange()
	}
}

func (m *Manager) notify(kind, title, text, sid string) {
	if m.Notify != nil {
		m.Notify(kind, title, text, sid)
	}
}

func (m *Manager) init() {
	if m.sessions == nil {
		m.sessions = map[string]*Session{}
	}
}

// NewSid rastgele oturum kimliği.
func NewSid() string {
	var b [16]byte
	if _, err := randRead(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

// ---------------------------------------------------------------- kurallar

// CanPlay, arkadaşa "Birlikte Oyna" denebilir mi. ok=false ise reason düğmenin altında gri yazar;
// ok=true ve warn doluysa davet uyarıyla gider.
func CanPlay(me Game, f social.Friend, blocked bool) (ok bool, reason, warn string) {
	if blocked {
		return false, i18n.T("You can't play with someone you blocked."), ""
	}
	if f.State != "game" {
		return false, i18n.T("Your friend isn't in a game right now."), ""
	}
	if me.Key == "" {
		return false, i18n.T("Open the same game from SaveHarbor first."), ""
	}
	if f.GameKey == "" {
		if core.GameKey(f.Game) == me.Key {
			return false, i18n.T("Your friend's SaveHarbor is outdated; Play Together needs 0.8.0."), ""
		}
		return false, i18n.T("You're not playing the same game."), ""
	}
	if f.GameKey != me.Key {
		return false, i18n.T("You're not playing the same game."), ""
	}
	if me.Lan == "0" || f.Lan == "0" {
		return false, i18n.T("This game has no LAN mode; Play Together only works in games with LAN support."), ""
	}
	if me.Lan != "1" && f.Lan != "1" {
		warn = i18n.T("This game's LAN support is unknown; you can still try.")
	}
	if me.Store != "" && f.Store != "" && me.Store != f.Store {
		w := i18n.Tf("Different store versions (%s / %s) may not see each other.", storeName(me.Store), storeName(f.Store))
		if warn != "" {
			warn += " "
		}
		warn += w
	}
	return true, "", warn
}

func storeName(s string) string {
	switch s {
	case "steam":
		return "Steam"
	case "gog":
		return "GOG"
	case "epic":
		return "Epic"
	case "ea":
		return "EA"
	case "ubisoft":
		return "Ubisoft"
	case "xbox":
		return "Xbox"
	}
	return s
}

// ---------------------------------------------------------------- servis

func (m *Manager) call(req netproto.Request) (netproto.Response, error) {
	r, err := m.N.Call(req)
	m.mu.Lock()
	if errors.Is(err, ErrNotInstalled) {
		m.installed = -1
	} else if err == nil {
		m.installed = 1
	}
	m.mu.Unlock()
	if err != nil {
		return r, err
	}
	if !r.OK {
		return r, errors.New(r.Error)
	}
	return r, nil
}

// Ready servis kurulu mu, ağ çakışması var mı (Ayarlar ve ilk davet için).
func (m *Manager) Ready() error {
	r, err := m.call(netproto.Request{Op: "hello"})
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.conflict = r.Conflict
	m.proto = r.Proto
	m.mu.Unlock()
	if r.Conflict != "" {
		return i18n.Errf("Your home network (%s) clashes with SaveHarbor's virtual network (10.77.x.x); Play Together can't be used on this PC.", r.Conflict)
	}
	if r.Proto < netproto.MinProto {
		return i18n.E("The network service is outdated; it will renew itself when SaveHarbor updates.")
	}
	return nil
}

func (m *Manager) myIP(ctx context.Context) (netip.Addr, error) {
	m.mu.Lock()
	ip := m.ip
	m.mu.Unlock()
	if ip.IsValid() {
		return ip, nil
	}
	uid := m.S.UID()
	ip, err := m.S.ClaimIP(ctx, func(a int) netip.Addr { return vip.ForUID(uid, a) })
	if err != nil {
		return ip, i18n.Errf("couldn't get a virtual IP: %v", err)
	}
	m.mu.Lock()
	m.ip = ip
	m.mu.Unlock()
	return ip, nil
}

func (m *Manager) netCfg(ctx context.Context) social.NetCfg {
	m.mu.Lock()
	if m.cfg != nil && m.now().Sub(m.cfgAt) < 10*time.Minute {
		c := *m.cfg
		m.mu.Unlock()
		return c
	}
	m.mu.Unlock()
	c, err := m.S.NetConfig(ctx)
	if err != nil {
		return social.NetCfg{}
	}
	m.mu.Lock()
	m.cfg, m.cfgAt = &c, m.now()
	m.mu.Unlock()
	return c
}

func (m *Manager) stunList(c social.NetCfg) []string {
	out := append([]string{}, DefaultStun...)
	out = append(out, c.Stun...)
	for _, r := range c.Relays {
		out = append(out, r.Host+":"+strconv.Itoa(r.Port)) // röle de STUN cevabı verir
	}
	return out
}

func (m *Manager) relay(ctx context.Context, c social.NetCfg) *netproto.Relay {
	m.mu.Lock()
	proto := m.proto
	m.mu.Unlock()
	// Eski servis (0.9.3 ve öncesi) jetonu röleye düz UDP'de yollar: ona jeton verilmez.
	if proto < netproto.RelayProto {
		return nil
	}
	r := &netproto.Relay{UID: m.S.UID()}
	for _, x := range c.Relays {
		if x.Host == "" || x.Port <= 0 || x.Port >= 65536 {
			continue
		}
		if k, err := hex.DecodeString(x.Key); err != nil || len(k) != 32 {
			continue // anahtarı tanımlı olmayan röleye kimlik gönderilmez
		}
		r.Addrs = append(r.Addrs, x.Host+":"+strconv.Itoa(x.Port))
		r.Keys = append(r.Keys, x.Key)
	}
	if len(r.Addrs) == 0 {
		return nil
	}
	tok, err := m.S.IDToken(ctx)
	if err != nil {
		return nil
	}
	r.IDToken = tok
	return r
}

// up sanal ağı açar, adaylarımızı ve anahtarımızı döner.
func (m *Manager) up(ctx context.Context) (pub string, cands []string, ip netip.Addr, err error) {
	if err := m.Ready(); err != nil {
		return "", nil, ip, err
	}
	ip, err = m.myIP(ctx)
	if err != nil {
		return "", nil, ip, err
	}
	c := m.netCfg(ctx)
	r, err := m.call(netproto.Request{Op: "up", Self: ip.String(), Stun: m.stunList(c), PortMap: true})
	if err != nil {
		return "", nil, ip, err
	}
	if r.NAT != nil {
		m.mu.Lock()
		m.nat = r.NAT.Kind
		m.mu.Unlock()
	}
	return r.Pub, r.Cands, ip, nil
}

func validPeer(p *Peer) bool {
	b, err := hex.DecodeString(p.pub)
	if err != nil || len(b) != 32 {
		return false
	}
	ip, err := netip.ParseAddr(p.IP)
	return err == nil && vip.Net.Contains(ip)
}

func (m *Manager) connect(ctx context.Context, sid string, p Peer) error {
	c := m.netCfg(ctx)
	_, err := m.call(netproto.Request{Op: "connect", Sid: sid, Relay: m.relay(ctx, c),
		Peer: &netproto.PeerWire{UID: p.UID, Name: p.Name, Pub: p.pub, IP: p.IP, Cands: p.cands}})
	return err
}

// ---------------------------------------------------------------- kullanıcı işlemleri

// Invite bir arkadaşı oynadığın oyuna çağırır. Aynı oyunda açık bir oturumun varsa ona ekler.
func (m *Manager) Invite(ctx context.Context, uid, name string) (string, error) {
	g := Game{}
	if m.Game != nil {
		g = m.Game()
	}
	if g.Key == "" {
		return "", ErrNoGame
	}
	if err := m.Ready(); err != nil {
		return "", err
	}
	ip, err := m.myIP(ctx)
	if err != nil {
		return "", err
	}
	m.mu.Lock()
	m.init()
	var s *Session
	for _, x := range m.sessions {
		if x.Host && x.Game == g.Key {
			s = x
		}
		if !x.Host && x.HostUID == uid && x.State == "active" {
			m.mu.Unlock()
			return "", i18n.E("You're already playing together with this friend.")
		}
	}
	if s == nil {
		s = &Session{Sid: NewSid(), Host: true, HostUID: m.S.UID(), Game: g.Key, GameName: g.Name, State: "active",
			peers: map[string]*Peer{}, At: m.now().UnixMilli()}
		m.sessions[s.Sid] = s
	}
	if p := s.peers[uid]; p != nil && p.State != "rejected" && p.State != "expired" && p.State != "failed" {
		m.mu.Unlock()
		return s.Sid, nil // zaten davetli/bağlı
	}
	n := 0
	for _, p := range s.peers {
		if p.State != "rejected" && p.State != "expired" {
			n++
		}
	}
	if n >= MaxGuests {
		m.mu.Unlock()
		return "", ErrMaxGuests
	}
	s.peers[uid] = &Peer{UID: uid, Name: name, State: "invited", invitedAt: m.now()}
	sid := s.Sid
	m.mu.Unlock()
	m.changed()
	err = m.S.SendCoop(ctx, uid, sid, social.Offer{State: "inv", Game: g.Key, GameName: g.Name, IP: ip.String()})
	if err != nil {
		m.mu.Lock()
		delete(s.peers, uid)
		if len(s.peers) == 0 {
			delete(m.sessions, sid)
		}
		m.mu.Unlock()
		m.changed()
		return "", err
	}
	return sid, nil
}

func (m *Manager) get(sid string) *Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.init()
	return m.sessions[sid]
}

// Accept gelen daveti kabul eder.
func (m *Manager) Accept(ctx context.Context, sid string) error {
	m.mu.Lock()
	m.init()
	s := m.sessions[sid]
	if s == nil || s.Host || s.State != "pending" {
		m.mu.Unlock()
		return i18n.E("Invite not found.")
	}
	if m.now().UnixMilli()-s.At > social.InviteTTL.Milliseconds() {
		delete(m.sessions, sid)
		m.mu.Unlock()
		go m.S.ForgetCoop(context.Background(), sid)
		m.changed()
		return ErrExpired // İnceleme odağı 4: süresi geçmiş davet hiçbir şey kurmaz
	}
	host := s.peers[s.HostUID]
	m.mu.Unlock()
	pub, cands, ip, err := m.up(ctx)
	if err != nil {
		return err
	}
	if err := m.S.SendCoop(ctx, s.HostUID, sid, social.Offer{State: "acc", Pub: pub, IP: ip.String(), Cands: cands}); err != nil {
		return err
	}
	m.mu.Lock()
	s.State, s.sent = "active", true
	host.State = "connecting"
	ready := validPeer(host)
	hp := *host
	m.mu.Unlock()
	m.changed()
	if ready { // ev sahibinin bilgisi kabulden önce geldiyse
		return m.connect(ctx, sid, hp)
	}
	return nil
}

// Reject daveti reddeder.
func (m *Manager) Reject(ctx context.Context, sid string) error {
	m.mu.Lock()
	m.init()
	s := m.sessions[sid]
	if s == nil || s.Host {
		m.mu.Unlock()
		return nil
	}
	delete(m.sessions, sid)
	m.mu.Unlock()
	m.changed()
	_ = m.S.SendCoop(ctx, s.HostUID, sid, social.Offer{State: "rej"})
	return m.S.ForgetCoop(ctx, sid)
}

// End oturumu bitirir (herkese haber verir).
func (m *Manager) End(ctx context.Context, sid string) error {
	m.mu.Lock()
	m.init()
	s := m.sessions[sid]
	if s == nil {
		m.mu.Unlock()
		return nil
	}
	delete(m.sessions, sid)
	var to []string
	for uid, p := range s.peers {
		if p.State != "rejected" && p.State != "expired" {
			to = append(to, uid)
		}
	}
	m.mu.Unlock()
	m.changed()
	for _, uid := range to {
		_ = m.S.SendCoop(ctx, uid, sid, social.Offer{State: "end"})
	}
	_, _ = m.call(netproto.Request{Op: "disconnect", Sid: sid})
	return m.S.ForgetCoop(ctx, sid)
}

// Kick ev sahibi bir misafiri çıkarır.
func (m *Manager) Kick(ctx context.Context, sid, uid string) error {
	m.mu.Lock()
	s := m.sessions[sid]
	if s == nil || !s.Host || s.peers[uid] == nil {
		m.mu.Unlock()
		return nil
	}
	delete(s.peers, uid)
	last := len(s.peers) == 0
	m.mu.Unlock()
	if last {
		_ = m.S.SendCoop(ctx, uid, sid, social.Offer{State: "end"})
		return m.End(ctx, sid)
	}
	m.changed()
	_ = m.S.SendCoop(ctx, uid, sid, social.Offer{State: "end"})
	_, err := m.call(netproto.Request{Op: "disconnect", Sid: sid, Peer: &netproto.PeerWire{UID: uid}})
	return err
}

// ---------------------------------------------------------------- gelen mesajlar

// Restore açılışta gelen kutusunu toparlar: taze davetler gösterilir, gerisi silinir
// (SaveHarbor kapalıyken biten oturumlar geri gelmesin).
func (m *Manager) Restore(ctx context.Context, inbox []social.CoopMsg) {
	seen := map[string]bool{}
	for _, msg := range inbox {
		if msg.Offer.State == "inv" && !msg.Expired(m.now()) {
			m.Handle(msg)
			seen[msg.Sid] = true
		}
	}
	for _, msg := range inbox {
		if !seen[msg.Sid] {
			seen[msg.Sid] = true
			_ = m.S.ForgetCoop(ctx, msg.Sid)
		}
	}
}

// Handle bir arkadaştan gelen Birlikte Oyna mesajını işler.
func (m *Manager) Handle(msg social.CoopMsg) {
	o := msg.Offer
	key := o.State + "|" + strconv.FormatInt(o.At, 10)
	m.mu.Lock()
	m.init()
	s := m.sessions[msg.Sid]
	var p *Peer
	if s != nil {
		p = s.peers[msg.From]
		if p != nil && p.lastMsg == key {
			m.mu.Unlock()
			return // aynı mesaj ikinci kez
		}
		if p != nil {
			p.lastMsg = key
		}
	}
	switch o.State {
	case "inv":
		if s != nil || msg.Expired(m.now()) {
			m.mu.Unlock()
			if s == nil {
				go m.S.ForgetCoop(context.Background(), msg.Sid)
			}
			return
		}
		at := o.At
		if at == 0 {
			at = m.now().UnixMilli()
		}
		host := &Peer{UID: msg.From, Name: msg.Name, State: "invited", IP: o.IP, lastMsg: key}
		s = &Session{Sid: msg.Sid, HostUID: msg.From, HostName: msg.Name, Game: o.Game, GameName: o.GameName,
			State: "pending", At: at, peers: map[string]*Peer{msg.From: host}}
		m.sessions[msg.Sid] = s
		m.mu.Unlock()
		m.changed()
		m.notify("invite", msg.Name, i18n.Tf("invites you to play %s together", nameOr(o.GameName)), msg.Sid)
		return
	case "acc":
		if s == nil || !s.Host || p == nil || p.State != "invited" {
			m.mu.Unlock()
			return
		}
		if m.now().Sub(p.invitedAt) > social.InviteTTL+30*time.Second {
			p.State = "expired"
			m.mu.Unlock()
			m.changed()
			return
		}
		p.pub, p.cands, p.IP, p.State = o.Pub, o.Cands, o.IP, "connecting"
		if !validPeer(p) {
			p.State, p.Err = "failed", i18n.T("your friend sent broken connection details")
			m.mu.Unlock()
			m.changed()
			return
		}
		name := p.Name
		m.mu.Unlock()
		m.changed()
		m.notify("accepted", name, i18n.T("accepted the invite — connecting"), msg.Sid)
		go m.hostConnect(msg.Sid, msg.From)
		return
	case "upd":
		if s == nil || p == nil {
			m.mu.Unlock()
			return
		}
		if o.Pub != "" {
			p.pub = o.Pub
		}
		if o.IP != "" {
			p.IP = o.IP
		}
		if len(o.Cands) > 0 {
			p.cands = o.Cands
		}
		ready := validPeer(p) && (s.Host || s.sent)
		pc := *p
		m.mu.Unlock()
		if ready {
			go m.connect(context.Background(), msg.Sid, pc)
		}
		m.changed()
		return
	case "rej":
		if s == nil || !s.Host || p == nil {
			m.mu.Unlock()
			return
		}
		p.State = "rejected"
		name := p.Name
		m.mu.Unlock()
		m.changed()
		m.notify("rejected", name, i18n.T("declined the invite"), msg.Sid)
		return
	case "end":
		if s == nil || p == nil {
			m.mu.Unlock()
			return
		}
		name := p.Name
		delete(s.peers, msg.From)
		ended := !s.Host || len(s.peers) == 0
		if ended {
			delete(m.sessions, msg.Sid)
		}
		m.mu.Unlock()
		m.changed()
		if ended {
			_, _ = m.call(netproto.Request{Op: "disconnect", Sid: msg.Sid})
			_ = m.S.ForgetCoop(context.Background(), msg.Sid)
		} else {
			_, _ = m.call(netproto.Request{Op: "disconnect", Sid: msg.Sid, Peer: &netproto.PeerWire{UID: msg.From}})
		}
		m.notify("ended", name, i18n.T("left the session"), msg.Sid)
		return
	}
	m.mu.Unlock()
}

func nameOr(g string) string {
	if strings.TrimSpace(g) == "" {
		return i18n.T("a game")
	}
	return g
}

func (m *Manager) setFailed(sid, uid string, err error) {
	m.mu.Lock()
	if s := m.sessions[sid]; s != nil {
		if p := s.peers[uid]; p != nil {
			p.State, p.Err = "failed", err.Error()
		}
	}
	m.mu.Unlock()
	m.changed()
}

// hostConnect ev sahibi: kabul gelince ağı açar, bilgilerini misafire yollar ve bağlanır.
func (m *Manager) hostConnect(sid, uid string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pub, cands, ip, err := m.up(ctx)
	if err != nil {
		m.setFailed(sid, uid, err)
		return
	}
	if err := m.S.SendCoop(ctx, uid, sid, social.Offer{State: "upd", Pub: pub, IP: ip.String(), Cands: cands}); err != nil {
		m.setFailed(sid, uid, err)
		return
	}
	m.mu.Lock()
	s := m.sessions[sid]
	if s == nil || s.peers[uid] == nil {
		m.mu.Unlock()
		return
	}
	s.sent = true
	p := *s.peers[uid]
	m.mu.Unlock()
	if err := m.connect(ctx, sid, p); err != nil {
		m.setFailed(sid, uid, err)
	}
}

// ---------------------------------------------------------------- periyodik

// Tick saniyede bir çağrılır: süresi dolan davetler, servis durumu, ağ değişimi.
func (m *Manager) Tick(ctx context.Context) {
	now := m.now()
	var forget []string
	m.mu.Lock()
	m.init()
	active := false
	for sid, s := range m.sessions {
		if !s.Host && s.State == "pending" && now.UnixMilli()-s.At > social.InviteTTL.Milliseconds() {
			delete(m.sessions, sid)
			forget = append(forget, sid)
			continue
		}
		live := 0
		for _, p := range s.peers {
			if s.Host && p.State == "invited" && now.Sub(p.invitedAt) > social.InviteTTL {
				p.State = "expired"
			}
			switch p.State {
			case "connecting", "connected", "reconnecting", "failed":
				active = true
				live++
			case "invited":
				live++
			}
		}
		if s.Host && live == 0 && now.Sub(time.UnixMilli(s.At)) > 10*time.Second {
			delete(m.sessions, sid) // herkes reddetti/zaman aşımı
			forget = append(forget, sid)
		}
	}
	checkAddrs := active && m.LocalAddrs != nil && now.Sub(m.addrsAt) >= 5*time.Second
	if checkAddrs {
		m.addrsAt = now
	}
	m.mu.Unlock()
	for _, sid := range forget {
		_ = m.S.ForgetCoop(ctx, sid)
	}
	if len(forget) > 0 {
		m.changed()
	}
	if !active {
		return
	}
	if r, err := m.call(netproto.Request{Op: "status"}); err == nil {
		m.applyStatus(r)
	}
	if checkAddrs {
		a := m.LocalAddrs()
		m.mu.Lock()
		prev := m.lastAddrs
		m.lastAddrs = a
		m.mu.Unlock()
		if prev != "" && a != prev {
			m.rebind(ctx) // İnceleme odağı 1: Wi-Fi değişti / uykudan uyandı
		}
	}
}

func (m *Manager) applyStatus(r netproto.Response) {
	m.mu.Lock()
	changed := false
	var events []func()
	for _, si := range r.Sessions {
		s := m.sessions[si.Sid]
		if s == nil {
			continue
		}
		for _, pi := range si.Peers {
			p := s.peers[pi.UID]
			if p == nil {
				continue
			}
			if p.State != pi.State || p.Path != pi.Path || p.RTTms != pi.RTTms {
				changed = true
			}
			if pi.State == "connected" && p.State != "connected" {
				name, path := p.Name, pi.Path
				events = append(events, func() { m.notify("connected", name, i18n.Tf("connected (%s)", PathText(path)), si.Sid) })
			}
			if pi.State == "failed" && p.State != "failed" {
				name, e := p.Name, pi.Error
				events = append(events, func() { m.notify("failed", name, e, si.Sid) })
			}
			p.State, p.Path, p.RTTms, p.Err = pi.State, pi.Path, pi.RTTms, pi.Error
		}
	}
	m.mu.Unlock()
	if changed {
		m.changed()
	}
	for _, e := range events {
		e()
	}
}

func (m *Manager) rebind(ctx context.Context) {
	c := m.netCfg(ctx)
	r, err := m.call(netproto.Request{Op: "rebind", Stun: m.stunList(c), PortMap: true})
	if err != nil {
		return
	}
	m.mu.Lock()
	ip := m.ip
	type target struct{ sid, uid string }
	var ts []target
	for sid, s := range m.sessions {
		if !s.sent {
			continue
		}
		for uid, p := range s.peers {
			if p.State != "invited" && p.State != "rejected" && p.State != "expired" {
				ts = append(ts, target{sid, uid})
			}
		}
	}
	m.mu.Unlock()
	for _, t := range ts {
		_ = m.S.SendCoop(ctx, t.uid, t.sid, social.Offer{State: "upd", Pub: r.Pub, IP: ip.String(), Cands: r.Cands})
	}
}

// PathText bağlantı türünün Türkçesi.
func PathText(p string) string {
	switch p {
	case "lan":
		return i18n.T("same network")
	case "v6":
		return i18n.T("direct, IPv6")
	case "stun", "upnp":
		return i18n.T("direct")
	case "relay":
		return i18n.T("via relay")
	}
	return p
}

// View arayüz için durum.
// InviteLeft gelen davetin kalan süresi (sunucu saatine göre; davet yoksa 0).
func (m *Manager) InviteLeft(sid string) time.Duration {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sessions[sid]
	if s == nil || s.Host {
		return 0
	}
	left := social.InviteTTL - time.Duration(m.now().UnixMilli()-s.At)*time.Millisecond
	if left < 0 {
		return 0
	}
	if left > social.InviteTTL {
		left = social.InviteTTL
	}
	return left
}

func (m *Manager) View() View {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.init()
	v := View{Installed: m.installed >= 0, Conflict: m.conflict, NAT: m.nat, Sessions: []*Session{}, Error: m.lastErr, Now: m.now().UnixMilli()}
	if m.ip.IsValid() {
		v.MyIP = m.ip.String()
	}
	for _, s := range m.sessions {
		c := *s
		c.Peers = nil
		for _, p := range s.peers {
			pc := *p
			c.Peers = append(c.Peers, &pc)
		}
		sort.Slice(c.Peers, func(i, j int) bool { return c.Peers[i].Name < c.Peers[j].Name })
		v.Sessions = append(v.Sessions, &c)
	}
	sort.Slice(v.Sessions, func(i, j int) bool { return v.Sessions[i].At > v.Sessions[j].At })
	return v
}

// Busy açık (bağlı ya da bağlanan) bir oturum var mı (güncelleme kurulumu beklesin).
func (m *Manager) Busy() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.sessions {
		if s.State == "active" && len(s.peers) > 0 {
			for _, p := range s.peers {
				if p.State == "connected" || p.State == "connecting" || p.State == "reconnecting" {
					return true
				}
			}
		}
	}
	return false
}

// EndAll hepsini bitirir (SaveHarbor kapanırken).
func (m *Manager) EndAll(ctx context.Context) {
	m.mu.Lock()
	var sids []string
	for sid := range m.sessions {
		sids = append(sids, sid)
	}
	m.mu.Unlock()
	for _, sid := range sids {
		_ = m.End(ctx, sid)
	}
}

// Diag bağlantı testi.
func (m *Manager) Diag(ctx context.Context) (netproto.Response, error) {
	c := m.netCfg(ctx)
	return m.call(netproto.Request{Op: "diag", Stun: m.stunList(c), PortMap: true, Relay: m.relay(ctx, c)})
}
