// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package coop

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"saveharbor/internal/netproto"
	"saveharbor/internal/social"
)

// ---------------------------------------------------------------- sahteler

type router struct {
	mu    sync.Mutex
	mgrs  map[string]*Manager
	names map[string]string
	t     int64
	sent  []string
	cfg   social.NetCfg
}

type fakeSocial struct {
	r   *router
	uid string
}

func (f *fakeSocial) UID() string { return f.uid }
func (f *fakeSocial) SendCoop(ctx context.Context, to, sid string, o social.Offer) error {
	f.r.mu.Lock()
	f.r.t++
	o.At = time.Now().UnixMilli() + f.r.t
	f.r.sent = append(f.r.sent, f.uid+">"+to+":"+o.State)
	m := f.r.mgrs[to]
	name := f.r.names[f.uid]
	f.r.mu.Unlock()
	if m == nil {
		return nil // bu testte SaveHarbor'u açık olmayan arkadaş
	}
	go m.Handle(social.CoopMsg{Sid: sid, From: f.uid, Name: name, Offer: o})
	return nil
}
func (f *fakeSocial) ForgetCoop(ctx context.Context, sid string) error { return nil }
func (f *fakeSocial) ClaimIP(ctx context.Context, gen func(int) netip.Addr) (netip.Addr, error) {
	return gen(0), nil
}
func (f *fakeSocial) NetConfig(ctx context.Context) (social.NetCfg, error) {
	f.r.mu.Lock()
	defer f.r.mu.Unlock()
	return f.r.cfg, nil
}
func (f *fakeSocial) IDToken(ctx context.Context) (string, error) { return "tok-" + f.uid, nil }

type fakeNet struct {
	mu        sync.Mutex
	installed bool
	conflict  string
	proto     int // 0: güncel
	pub       string
	calls     []netproto.Request
	peers     map[string]netproto.PeerInfo // uid → durum
}

func (n *fakeNet) Call(r netproto.Request) (netproto.Response, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if !n.installed {
		return netproto.Response{}, ErrNotInstalled
	}
	n.calls = append(n.calls, r)
	switch r.Op {
	case "hello":
		p := netproto.Proto
		if n.proto != 0 {
			p = n.proto
		}
		return netproto.Response{OK: true, Proto: p, Conflict: n.conflict}, nil
	case "up":
		return netproto.Response{OK: true, Pub: n.pub, Cands: []string{"stun|203.0.113." + n.pub[:1] + ":47830"},
			NAT: &netproto.NATInfo{Kind: "orta"}}, nil
	case "rebind":
		return netproto.Response{OK: true, Pub: n.pub, Cands: []string{"stun|198.18.0.9:47830"}}, nil
	case "connect":
		if n.peers == nil {
			n.peers = map[string]netproto.PeerInfo{}
		}
		n.peers[r.Peer.UID] = netproto.PeerInfo{UID: r.Peer.UID, IP: r.Peer.IP, State: "connected", Path: "stun", RTTms: 23}
	case "status":
		var ps []netproto.PeerInfo
		for _, p := range n.peers {
			ps = append(ps, p)
		}
		var sid string
		for i := len(n.calls) - 1; i >= 0; i-- {
			if n.calls[i].Op == "connect" {
				sid = n.calls[i].Sid
				break
			}
		}
		return netproto.Response{OK: true, Sessions: []netproto.SessionInfo{{Sid: sid, Peers: ps}}}, nil
	}
	return netproto.Response{OK: true}, nil
}

func (n *fakeNet) ops(op string) []netproto.Request {
	n.mu.Lock()
	defer n.mu.Unlock()
	var out []netproto.Request
	for _, c := range n.calls {
		if c.Op == op {
			out = append(out, c)
		}
	}
	return out
}

type player struct {
	m      *Manager
	n      *fakeNet
	mu     sync.Mutex
	notes  []string
	game   Game
	addrs  string
	nowOff time.Duration
}

func (r *router) add(uid, name string, keyChar string) *player {
	p := &player{n: &fakeNet{installed: true, pub: strings.Repeat(keyChar, 64)}, game: Game{Key: "divinity original sin 2", Name: "Divinity: Original Sin 2", Lan: "1", Store: "gog"}, addrs: "a"}
	p.m = &Manager{S: &fakeSocial{r, uid}, N: p.n,
		Game:       func() Game { p.mu.Lock(); defer p.mu.Unlock(); return p.game },
		Now:        func() time.Time { p.mu.Lock(); defer p.mu.Unlock(); return time.Now().Add(p.nowOff) },
		LocalAddrs: func() string { p.mu.Lock(); defer p.mu.Unlock(); return p.addrs },
		Notify: func(kind, title, text, sid string) {
			p.mu.Lock()
			p.notes = append(p.notes, kind+":"+title)
			p.mu.Unlock()
		}}
	r.mu.Lock()
	if r.mgrs == nil {
		r.mgrs, r.names = map[string]*Manager{}, map[string]string{}
	}
	r.mgrs[uid], r.names[uid] = p.m, name
	r.mu.Unlock()
	return p
}

func (p *player) has(note string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, n := range p.notes {
		if n == note {
			return true
		}
	}
	return false
}

func wait(t *testing.T, what string, f func() bool) {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if f() {
			return
		}
	}
	t.Fatal("zaman aşımı:", what)
}

var bg = context.Background()

// ---------------------------------------------------------------- testler

func TestStateHappyPath(t *testing.T) {
	r := &router{}
	a := r.add("alice", "Ayşe", "a")
	b := r.add("bob", "Burak", "b")
	sid, err := a.m.Invite(bg, "bob", "Burak")
	if err != nil {
		t.Fatal(err)
	}
	wait(t, "B daveti görsün", func() bool { v := b.m.View(); return len(v.Sessions) == 1 && v.Sessions[0].State == "pending" })
	if !b.has("invite:Ayşe") {
		t.Fatal("davet bildirimi")
	}
	// davette aday/genel IP yok (gizlilik)
	if strings.Contains(strings.Join(r.sent, ","), "acc") {
		t.Fatal("kabulden önce kabul")
	}
	if err := b.m.Accept(bg, sid); err != nil {
		t.Fatal(err)
	}
	wait(t, "iki taraf servise bağlan desin", func() bool { return len(a.n.ops("connect")) == 1 && len(b.n.ops("connect")) == 1 })
	ca, cb := a.n.ops("connect")[0], b.n.ops("connect")[0]
	if ca.Peer.UID != "bob" || ca.Peer.Pub != strings.Repeat("b", 64) || len(ca.Peer.Cands) != 1 || ca.Sid != sid {
		t.Fatalf("%+v", ca.Peer)
	}
	if cb.Peer.UID != "alice" || cb.Peer.Pub != strings.Repeat("a", 64) || !strings.HasPrefix(cb.Peer.IP, "10.77.") {
		t.Fatalf("%+v", cb.Peer)
	}
	if ca.Relay != nil {
		t.Fatal("röle tanımlı değilken röle gitti")
	}
	a.m.Tick(bg)
	if v := a.m.View(); v.Sessions[0].Peers[0].State != "connected" || v.Sessions[0].Peers[0].Path != "stun" {
		t.Fatalf("%+v", v.Sessions[0].Peers[0])
	}
	if !a.has("accepted:Burak") || !a.has("connected:Burak") {
		t.Fatal(a.notes)
	}
	// bitiş: karşı taraf da kapatır
	if err := a.m.End(bg, sid); err != nil {
		t.Fatal(err)
	}
	wait(t, "B oturumu kapatsın", func() bool { return len(b.m.View().Sessions) == 0 && len(b.n.ops("disconnect")) == 1 })
}

// İnceleme odağı 4: eski davet kabul edilmez, servis hiç çağrılmaz.
func TestStateExpired(t *testing.T) {
	r := &router{}
	a := r.add("alice", "Ayşe", "a")
	b := r.add("bob", "Burak", "b")
	sid, _ := a.m.Invite(bg, "bob", "Burak")
	wait(t, "davet", func() bool { return len(b.m.View().Sessions) == 1 })
	b.mu.Lock()
	b.nowOff = 121 * time.Second
	b.mu.Unlock()
	before := len(b.n.ops("up")) + len(b.n.ops("connect"))
	if err := b.m.Accept(bg, sid); err != ErrExpired {
		t.Fatal(err)
	}
	if len(b.n.ops("up"))+len(b.n.ops("connect")) != before || len(b.m.View().Sessions) != 0 {
		t.Fatal("süresi dolmuş davet bir şey kurdu")
	}
	// Tick de süresi dolanı temizler
	r2 := &router{}
	c := r2.add("c", "C", "c")
	d := r2.add("d", "D", "d")
	c.m.Invite(bg, "d", "D")
	wait(t, "davet", func() bool { return len(d.m.View().Sessions) == 1 })
	d.mu.Lock()
	d.nowOff = 121 * time.Second
	d.mu.Unlock()
	d.m.Tick(bg)
	if len(d.m.View().Sessions) != 0 {
		t.Fatal("Tick süresi dolan daveti silmedi")
	}
}

func TestStateRelayPassed(t *testing.T) {
	r := &router{cfg: social.NetCfg{Relays: []social.RelayCfg{{Host: "198.51.100.50", Port: 47840, Key: testRK},
		{Host: "198.51.100.51", Port: 47840}}}} // ikincinin anahtarı yok: atlanır
	a := r.add("alice", "Ayşe", "a")
	b := r.add("bob", "Burak", "b")
	sid, _ := a.m.Invite(bg, "bob", "Burak")
	wait(t, "davet", func() bool { return len(b.m.View().Sessions) == 1 })
	b.m.Accept(bg, sid)
	wait(t, "bağlan", func() bool { return len(a.n.ops("connect")) == 1 && len(b.n.ops("connect")) == 1 })
	rl := a.n.ops("connect")[0].Relay
	if rl == nil || len(rl.Addrs) != 1 || rl.Addrs[0] != "198.51.100.50:47840" || len(rl.Keys) != 1 || rl.Keys[0] != testRK ||
		rl.IDToken != "tok-alice" || rl.UID != "alice" {
		t.Fatalf("%+v", rl)
	}
	// röle STUN listesine de eklenir
	up := a.n.ops("up")[0]
	if !strings.Contains(strings.Join(up.Stun, ","), "198.51.100.50:47840") {
		t.Fatal(up.Stun)
	}
}

func TestStateRejectAndNotInstalled(t *testing.T) {
	r := &router{}
	a := r.add("alice", "Ayşe", "a")
	b := r.add("bob", "Burak", "b")
	sid, _ := a.m.Invite(bg, "bob", "Burak")
	wait(t, "davet", func() bool { return len(b.m.View().Sessions) == 1 })
	b.m.Reject(bg, sid)
	wait(t, "ret", func() bool { return a.has("rejected:Burak") })
	a.n.mu.Lock()
	a.n.installed = false
	a.n.mu.Unlock()
	if _, err := a.m.Invite(bg, "bob", "Burak"); err != ErrNotInstalled {
		t.Fatal(err)
	}
	if a.m.View().Installed {
		t.Fatal("kurulu sanılıyor")
	}
	a.mu.Lock()
	a.game = Game{}
	a.mu.Unlock()
	a.n.installed = true
	if _, err := a.m.Invite(bg, "bob", "Burak"); err != ErrNoGame {
		t.Fatal(err)
	}
}

// İnceleme odağı 1: ağ değişince yeniden bağlanma ve yeni adaylar arkadaşa gider.
func TestStateNetworkChangeReconnects(t *testing.T) {
	r := &router{}
	a := r.add("alice", "Ayşe", "a")
	b := r.add("bob", "Burak", "b")
	sid, _ := a.m.Invite(bg, "bob", "Burak")
	wait(t, "davet", func() bool { return len(b.m.View().Sessions) == 1 })
	b.m.Accept(bg, sid)
	wait(t, "bağlan", func() bool { return len(a.n.ops("connect")) == 1 && len(b.n.ops("connect")) == 1 })
	b.m.Tick(bg) // ilk adres özeti
	b.mu.Lock()
	b.addrs = "wifi-degisti"
	b.mu.Unlock()
	b.m.mu.Lock()
	b.m.addrsAt = time.Time{}
	b.m.mu.Unlock()
	b.m.Tick(bg)
	if len(b.n.ops("rebind")) != 1 {
		t.Fatal("rebind çağrılmadı")
	}
	wait(t, "A yeni adaylarla yeniden bağlansın", func() bool {
		c := a.n.ops("connect")
		return len(c) == 2 && c[1].Peer.Cands[0] == "stun|198.18.0.9:47830"
	})
}

func TestStateAddThirdPeer(t *testing.T) {
	r := &router{}
	a := r.add("alice", "Ayşe", "a")
	b := r.add("bob", "Burak", "b")
	c := r.add("can", "Can", "c")
	sid, _ := a.m.Invite(bg, "bob", "Burak")
	sid2, err := a.m.Invite(bg, "can", "Can")
	if err != nil || sid2 != sid {
		t.Fatal("aynı oyunda ikinci davet aynı oturuma eklenmeli", sid, sid2, err)
	}
	wait(t, "davetler", func() bool { return len(b.m.View().Sessions) == 1 && len(c.m.View().Sessions) == 1 })
	b.m.Accept(bg, sid)
	c.m.Accept(bg, sid)
	wait(t, "ev sahibi ikisine bağlansın", func() bool { return len(a.n.ops("connect")) == 2 })
	if n := len(a.m.View().Sessions[0].Peers); n != 2 {
		t.Fatal(n)
	}
	for i := 0; i < 6; i++ {
		a.m.Invite(bg, fmt.Sprintf("x%d", i), "X")
	}
	if _, err := a.m.Invite(bg, "fazla", "F"); err != ErrMaxGuests {
		t.Fatal(err)
	}
}

func TestCanPlayTogether(t *testing.T) {
	me := Game{Key: "divinity original sin 2", Lan: "1", Store: "gog"}
	f := func(state, key, lan, store, game string) social.Friend {
		return social.Friend{State: state, GameKey: key, Lan: lan, Store: store, Game: game}
	}
	cases := []struct {
		me      Game
		f       social.Friend
		blocked bool
		ok      bool
		has     string
	}{
		{me, f("game", "divinity original sin 2", "1", "gog", ""), false, true, ""},
		{me, f("online", "", "", "", ""), false, false, "oyunda değil"},
		{me, f("game", "minecraft", "1", "", ""), false, false, "Aynı oyunu"},
		{me, f("game", "divinity original sin 2", "0", "gog", ""), false, false, "LAN yok"},
		{Game{Key: "x", Lan: "?"}, f("game", "x", "?", "", ""), false, true, "bilinmiyor"},
		{me, f("game", "divinity original sin 2", "1", "steam", ""), false, true, "Farklı mağaza"},
		{me, f("game", "", "", "", "Divinity: Original Sin 2 - Definitive Edition"), false, false, "eski"},
		{Game{}, f("game", "x", "1", "", ""), false, false, "Önce"},
		{me, f("game", "divinity original sin 2", "1", "gog", ""), true, false, "Engellediğin"},
	}
	for i, c := range cases {
		ok, reason, warn := CanPlay(c.me, c.f, c.blocked)
		if ok != c.ok || (c.has != "" && !strings.Contains(reason+warn, c.has)) || (c.has == "" && reason+warn != "") {
			t.Fatalf("%d: ok=%v reason=%q warn=%q", i, ok, reason, warn)
		}
	}
}

func TestRestoreCleansStale(t *testing.T) {
	r := &router{}
	a := r.add("alice", "Ayşe", "a")
	fresh := social.CoopMsg{Sid: NewSid(), From: "bob", Name: "Burak", Offer: social.Offer{State: "inv", At: time.Now().UnixMilli()}}
	old := social.CoopMsg{Sid: NewSid(), From: "bob", Name: "Burak", Offer: social.Offer{State: "inv", At: time.Now().Add(-time.Hour).UnixMilli()}}
	ended := social.CoopMsg{Sid: NewSid(), From: "can", Offer: social.Offer{State: "upd"}}
	a.m.Restore(bg, []social.CoopMsg{fresh, old, ended})
	v := a.m.View()
	if len(v.Sessions) != 1 || v.Sessions[0].Sid != fresh.Sid {
		t.Fatalf("%+v", v.Sessions)
	}
}

const testRK = "abababababababababababababababababababababababababababababababab"

// Eski servis (jetonu düz gönderen) ya da anahtarsız röle: kimlik jetonu servise hiç verilmez.
func TestRelayWithheld(t *testing.T) {
	for _, tc := range []struct {
		name  string
		proto int
		key   string
	}{{"eski servis", 1, testRK}, {"anahtarsız röle", 0, ""}} {
		r := &router{cfg: social.NetCfg{Relays: []social.RelayCfg{{Host: "198.51.100.50", Port: 47840, Key: tc.key}}}}
		a := r.add("alice", "Ayşe", "a")
		b := r.add("bob", "Burak", "b")
		a.n.mu.Lock()
		a.n.proto = tc.proto
		a.n.mu.Unlock()
		sid, _ := a.m.Invite(bg, "bob", "Burak")
		wait(t, "davet", func() bool { return len(b.m.View().Sessions) == 1 })
		b.m.Accept(bg, sid)
		wait(t, "bağlan", func() bool { return len(a.n.ops("connect")) == 1 })
		if rl := a.n.ops("connect")[0].Relay; rl != nil {
			t.Fatalf("%s: röle bilgisi verildi: %+v", tc.name, rl)
		}
	}
}
