// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package netsvc

import (
	"context"
	"crypto/rand"
	"encoding/hex"

	"fmt"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"golang.zx2c4.com/wireguard/tun"

	"saveharbor/internal/i18n"
	. "saveharbor/internal/netproto"
	"saveharbor/internal/p2p"
	"saveharbor/internal/vnet"
)

func natWire(n p2p.NATInfo) *NATInfo {
	m := ""
	if n.Mapped.IsValid() {
		m = n.Mapped.String()
	}
	return &NATInfo{Mapped: m, Symmetric: n.Symmetric, HasV6: n.HasV6, PortMapped: n.PortMapped, Kind: n.Kind}
}

// Platform servisin işletim sistemine dokunan kısmı (Windows: Wintun + netsh).
type Platform interface {
	CreateTUN(mtu int) (tun.Device, error)
	Configure(self netip.Addr) error // IP/16 ata, ağ profilini Özel yap
	SetActive(active bool) error     // oturum varken metrik 1 (LAN yayınları bizim karta gelsin), yokken yüksek
	Conflict() string                // fiziksel ağ 10.77.0.0/16 ile çakışıyorsa o adres
	Gateway() netip.Addr             // NAT-PMP için (bilinmiyorsa geçersiz)
	LocalAddrs() []netip.Addr
}

// Zamanlamalar (testler kısaltır).
var (
	PingEvery     = 2 * time.Second
	UpgradeEvery  = 30 * time.Second
	ClientGrace   = 5 * time.Second
	RelayWait     = 8 * time.Second
	ConnectBudget = 20 * time.Second
)

// Host servisin çekirdeği; bütün istekleri sırayla işler.
type Host struct {
	P       Platform
	Listen  p2p.Listener
	Version string
	Port    uint16
	Update  func(Request) error
	Logf    func(string, ...any)

	mu       sync.Mutex
	m        *p2p.MuxBind
	eng      *vnet.Engine
	self     netip.Addr
	pub      vnet.Key
	cands    []string
	nat      p2p.NATInfo
	release  func()
	sessions map[string]*session
	tickets  map[string][]byte // röle adresi → bilet
	gone     time.Time         // istemci (SaveHarbor) bağlantısı koptuğu an
	started  time.Time         // servisin açıldığı an
	hadCli   bool              // en az bir kez istemci bağlandı mı
	stop     chan struct{}
	lastUsed time.Time
}

type session struct {
	sid   string
	sidb  [16]byte
	relay *Relay
	peers map[string]*peer
}

type peer struct {
	uid, name   string
	pub         vnet.Key
	ip          netip.Addr
	cands       []p2p.Candidate
	state, path string
	err         string
	rtt         time.Duration
	fails       int
	busy        bool
	lastUpgrade time.Time
	gen         int // her yeniden bağlanmada artar; eski denemeler sonucu yazmaz
}

func (h *Host) logf(f string, a ...any) {
	if h.Logf != nil {
		h.Logf(f, a...)
	}
}

// Start izleme döngüsünü başlatır.
func (h *Host) Start() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stop != nil {
		return
	}
	h.sessions = map[string]*session{}
	h.tickets = map[string][]byte{}
	h.stop = make(chan struct{})
	h.lastUsed = time.Now()
	h.started = time.Now()
	go h.monitor(h.stop)
}

// Close her şeyi kapatır.
func (h *Host) Close() {
	h.mu.Lock()
	if h.stop != nil {
		close(h.stop)
		h.stop = nil
	}
	h.teardownLocked()
	h.mu.Unlock()
}

// ClientGone SaveHarbor'un boru bağlantısı koptu.
func (h *Host) ClientGone() {
	h.mu.Lock()
	h.gone = time.Now()
	h.mu.Unlock()
}

// ClientBack yeni bağlantı geldi.
func (h *Host) ClientBack() {
	h.mu.Lock()
	h.gone = time.Time{}
	h.hadCli = true
	h.lastUsed = time.Now()
	h.mu.Unlock()
}

// IdleFor oturum ve istemci olmadan geçen süre (servis 60 sn sonra kendini kapatır).
func (h *Host) IdleFor() time.Duration {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.sessions) > 0 {
		return 0
	}
	if !h.gone.IsZero() {
		return time.Since(h.gone)
	}
	if !h.hadCli && !h.started.IsZero() {
		return time.Since(h.started) // hiç istemci gelmedi: yine de kapanır (0.8.1)
	}
	return 0
}

// Handle bir isteği işler.
func (h *Host) Handle(req Request) Response {
	if l := i18n.Normalize(req.Lang); l != "" {
		i18n.Set(l)
	}
	switch req.Op {
	case "hello":
		return Response{OK: true, Proto: Proto, Version: h.Version, Conflict: h.P.Conflict()}
	case "up":
		return h.up(req)
	case "connect":
		return h.connect(req)
	case "disconnect":
		h.disconnect(req.Sid, peerUID(req))
		return Response{OK: true}
	case "status":
		return h.status()
	case "diag":
		return h.diag(req)
	case "rebind":
		return h.rebind(req)
	case "update":
		if h.Update == nil {
			return fail(i18n.E("update not supported"))
		}
		if err := h.Update(req); err != nil {
			return fail(err)
		}
		return Response{OK: true}
	case "down":
		h.mu.Lock()
		h.teardownLocked()
		h.mu.Unlock()
		return Response{OK: true}
	}
	return fail(i18n.Errf("unknown request %q", req.Op))
}

func peerUID(r Request) string {
	if r.Peer != nil {
		return r.Peer.UID
	}
	return ""
}

func fail(err error) Response { return Response{Error: err.Error()} }

func resolveAll(ctx context.Context, list []string) []netip.AddrPort {
	var out []netip.AddrPort
	for _, s := range list {
		if ap, err := netip.ParseAddrPort(s); err == nil {
			out = append(out, ap)
			continue
		}
		host, port, err := net.SplitHostPort(s)
		if err != nil {
			continue
		}
		pn, err := strconv.Atoi(port)
		if err != nil || pn <= 0 || pn > 65535 {
			continue
		}
		c, cancel := context.WithTimeout(ctx, 2*time.Second)
		ips, err := net.DefaultResolver.LookupNetIP(c, "ip4", host)
		cancel()
		if err == nil && len(ips) > 0 {
			out = append(out, netip.AddrPortFrom(ips[0].Unmap(), uint16(pn)))
		}
	}
	return out
}

func (h *Host) up(req Request) Response {
	self, err := netip.ParseAddr(req.Self)
	if err != nil || !p2p.VirtualNet.Contains(self) {
		return fail(i18n.E("invalid virtual IP"))
	}
	h.mu.Lock()
	if h.eng != nil && h.self != self {
		h.mu.Unlock()
		return fail(i18n.E("the virtual network is open with another IP"))
	}
	if h.eng == nil {
		if c := h.P.Conflict(); c != "" {
			h.mu.Unlock()
			return Response{Error: i18n.Tf("Your home network clashes with the virtual network (%s); the virtual network wasn't set up.", c), Conflict: c}
		}
		if err := h.openLocked(self); err != nil {
			h.teardownLocked()
			h.mu.Unlock()
			return fail(err)
		}
	}
	m := h.m
	h.lastUsed = time.Now()
	h.mu.Unlock()
	cands, nat := h.gather(context.Background(), req.Stun, req.PortMap, m)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.cands, h.nat = cands, nat
	return Response{OK: true, Pub: h.pub.Hex(), Port: m.Port(), Cands: cands, NAT: natWire(nat)}
}

func (h *Host) openLocked(self netip.Addr) error {
	if h.m == nil {
		h.m = p2p.NewMuxBind(h.Listen)
		port := h.Port
		if port == 0 {
			port = 47830
		}
		if _, err := h.m.Listen(port); err != nil {
			h.m = nil
			return i18n.Errf("couldn't open the UDP port: %v", err)
		}
	}
	t, err := h.P.CreateTUN(vnet.MTU)
	if err != nil {
		return i18n.Errf("couldn't create the virtual network adapter: %v", err)
	}
	if err := h.P.Configure(self); err != nil {
		t.Close()
		return i18n.Errf("couldn't configure the virtual network adapter: %v", err)
	}
	priv, pub := vnet.GenerateKey()
	eng, err := vnet.NewEngine(t, h.m, self, priv, h.Logf)
	if err != nil {
		t.Close()
		return err
	}
	h.eng, h.self, h.pub = eng, self, pub
	_ = h.P.SetActive(false)
	return nil
}

func (h *Host) teardownLocked() {
	for sid, s := range h.sessions {
		h.endSessionLocked(sid, s)
	}
	if h.eng != nil {
		h.eng.Close()
		h.eng = nil
	}
	if h.release != nil {
		go h.release()
		h.release = nil
	}
	_ = h.P.SetActive(false)
}

func (h *Host) gather(ctx context.Context, stun []string, portMap bool, m *p2p.MuxBind) ([]string, p2p.NATInfo) {
	cfg := p2p.GatherConfig{Stun: resolveAll(ctx, stun), LocalAddrs: h.P.LocalAddrs}
	if portMap {
		cfg.PortMapper = p2p.NewPortMapper(h.P.Gateway)
	}
	cs, nat, rel := p2p.Gather(ctx, m, cfg)
	h.mu.Lock()
	if h.release != nil {
		go h.release()
	}
	h.release = rel
	h.mu.Unlock()
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.String())
	}
	return out, nat
}

func (h *Host) connect(req Request) Response {
	sidb, err := hex.DecodeString(req.Sid)
	if err != nil || len(sidb) != 16 {
		return fail(i18n.E("invalid session id"))
	}
	pw := req.Peer
	if pw == nil || pw.UID == "" || len(pw.UID) > 128 {
		return fail(i18n.E("peer details missing"))
	}
	pub, err := vnet.ParseKey(pw.Pub)
	if err != nil {
		return fail(err)
	}
	ip, err := netip.ParseAddr(pw.IP)
	if err != nil || !p2p.VirtualNet.Contains(ip) {
		return fail(i18n.E("the peer's virtual IP is invalid"))
	}
	var cands []p2p.Candidate
	for _, s := range pw.Cands {
		if c, ok := p2p.ParseCandidate(s); ok && len(cands) < 16 {
			cands = append(cands, c)
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.eng == nil {
		return fail(i18n.E("the virtual network isn't open"))
	}
	s := h.sessions[req.Sid]
	isNew := s == nil
	if isNew {
		s = &session{sid: req.Sid, peers: map[string]*peer{}}
		copy(s.sidb[:], sidb)
	}
	// Hata yolunda yeni oturum haritada kalmasın (0.8.1: boş oturum yüzünden IdleFor hep 0 dönüyor,
	// servis kendini kapatmıyordu).
	dropIfEmpty := func() {
		if len(s.peers) == 0 && h.sessions[req.Sid] == s {
			delete(h.sessions, req.Sid)
		}
	}
	p := s.peers[pw.UID]
	if p == nil {
		for _, other := range h.sessions {
			for _, q := range other.peers {
				if q.ip == ip && q.uid != pw.UID {
					return fail(i18n.E("this virtual IP belongs to another player"))
				}
			}
		}
		p = &peer{uid: pw.UID}
	} else if p.pub != pub {
		h.eng.RemovePeer(p.pub)
	}
	if err := h.eng.AddPeer(vnet.PeerSpec{Pub: pub, IP: ip}); err != nil {
		delete(s.peers, pw.UID)
		dropIfEmpty()
		return fail(err)
	}
	if isNew {
		h.sessions[req.Sid] = s
	}
	if req.Relay != nil {
		s.relay = req.Relay
	}
	s.peers[pw.UID] = p
	p.name, p.pub, p.ip, p.cands = pw.Name, pub, ip, cands
	_ = h.P.SetActive(true)
	h.startConnectLocked(s, p)
	return Response{OK: true}
}

func (h *Host) startConnectLocked(s *session, p *peer) {
	if p.state == "connected" {
		p.state = "reconnecting"
	} else {
		p.state = "connecting"
	}
	p.err, p.fails = "", 0
	p.gen++
	p.busy = true
	go h.connectPeer(s, p, p.gen)
}

func (h *Host) current(s *session, p *peer, gen int) bool {
	return h.sessions[s.sid] == s && s.peers[p.uid] == p && p.gen == gen && h.eng != nil
}

func (h *Host) connectPeer(s *session, p *peer, gen int) {
	ctx, cancel := context.WithTimeout(context.Background(), ConnectBudget)
	defer cancel()
	h.mu.Lock()
	m, eng, cands, pub := h.m, h.eng, p.cands, p.pub
	h.mu.Unlock()
	if eng == nil {
		return
	}
	path, err := m.Punch(ctx, s.sidb, cands)
	if err == nil {
		h.mu.Lock()
		if h.current(s, p, gen) {
			if e := eng.SetEndpoint(pub, path.Addr.String()); e == nil {
				p.state, p.path, p.rtt, p.busy, p.lastUpgrade = "connected", path.Kind, path.RTT, false, time.Now()
			} else {
				p.state, p.err, p.busy = "failed", e.Error(), false
			}
		}
		h.mu.Unlock()
		return
	}
	ep, rerr := h.viaRelay(ctx, s, p)
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.current(s, p, gen) {
		return
	}
	p.busy, p.lastUpgrade = false, time.Now()
	if rerr != nil {
		p.state, p.err = "failed", rerr.Error()
		return
	}
	if e := eng.SetEndpoint(pub, ep.DstToString()); e != nil {
		p.state, p.err = "failed", e.Error()
		return
	}
	p.state, p.path = "connected", "relay"
}

// ErrNoRelay doğrudan bağlanılamadı ve röle tanımlı değil.
var ErrNoRelay = i18n.E("Couldn't connect directly and there's no relay server (both sides may be behind strict NAT).")

func (h *Host) viaRelay(ctx context.Context, s *session, p *peer) (*p2p.Endpoint, error) {
	h.mu.Lock()
	r, m := s.relay, h.m
	h.mu.Unlock()
	if r == nil || len(r.Addrs) == 0 {
		return nil, ErrNoRelay
	}
	var sid8 [8]byte
	copy(sid8[:], s.sidb[:8])
	var last error = ErrNoRelay
	for i, a := range r.Addrs {
		// Anahtarı olmayan röleye (eski uygulama ya da eksik cfg/net) kimlik jetonu gönderilmez.
		if i >= len(r.Keys) {
			break
		}
		key, err := p2p.ParseRelayKey(r.Keys[i])
		if err != nil {
			continue
		}
		res := resolveAll(ctx, []string{a})
		if len(res) == 0 {
			continue
		}
		addr := res[0]
		h.mu.Lock()
		tk := h.tickets[addr.String()]
		h.mu.Unlock()
		if tk == nil {
			t, err := m.RelayAlloc(ctx, addr, key, r.IDToken)
			if err != nil {
				last = i18n.Errf("couldn't connect to the relay: %v", err)
				continue
			}
			tk = t
			h.mu.Lock()
			h.tickets[addr.String()] = t
			h.mu.Unlock()
		}
		if _, _, err := m.RelayBind(ctx, addr, tk, sid8); err != nil {
			h.mu.Lock()
			delete(h.tickets, addr.String()) // bilet eskimiş olabilir
			h.mu.Unlock()
			last = i18n.Errf("relay: %v", err)
			continue
		}
		deadline := time.Now().Add(RelayWait)
		for time.Now().Before(deadline) && ctx.Err() == nil {
			if ep := m.RelayEndpoint(sid8, p.uid); ep != nil {
				return ep, nil
			}
			time.Sleep(50 * time.Millisecond)
		}
		last = i18n.E("your friend didn't connect to the relay")
	}
	return nil, last
}

func (h *Host) endSessionLocked(sid string, s *session) {
	for _, p := range s.peers {
		if h.eng != nil {
			h.eng.RemovePeer(p.pub)
		}
	}
	if h.m != nil {
		h.m.StopProbes(s.sidb)
		var sid8 [8]byte
		copy(sid8[:], s.sidb[:8])
		h.m.RelayForget(sid8)
	}
	delete(h.sessions, sid)
}

func (h *Host) disconnect(sid, uid string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.sessions[sid]
	if s != nil {
		if uid != "" && len(s.peers) > 1 {
			if p := s.peers[uid]; p != nil {
				if h.eng != nil {
					h.eng.RemovePeer(p.pub)
				}
				delete(s.peers, uid)
			}
		} else {
			h.endSessionLocked(sid, s)
		}
	}
	if len(h.sessions) == 0 {
		h.teardownLocked() // kart kalkar, metrik geri döner, anahtarlar atılır
	}
}

func (h *Host) status() Response {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := Response{OK: true}
	if h.eng != nil {
		r.Self = h.self.String()
		r.Pub = h.pub.Hex()
		r.NAT = natWire(h.nat)
		r.Cands = h.cands
	}
	for _, s := range h.sessions {
		si := SessionInfo{Sid: s.sid}
		for _, p := range s.peers {
			si.Peers = append(si.Peers, PeerInfo{UID: p.uid, Name: p.name, IP: p.ip.String(), State: p.state, Path: p.path,
				RTTms: int(p.rtt / time.Millisecond), Error: p.err})
		}
		r.Sessions = append(r.Sessions, si)
	}
	return r
}

func (h *Host) diag(req Request) Response {
	h.mu.Lock()
	m := h.m
	temp := false
	if m == nil {
		m = p2p.NewMuxBind(h.Listen)
		if _, err := m.Listen(0); err != nil {
			h.mu.Unlock()
			return fail(err)
		}
		temp = true
	}
	h.mu.Unlock()
	if temp {
		defer m.Shutdown()
	}
	ctx := context.Background()
	cands, nat := h.gather(ctx, req.Stun, req.PortMap, m)
	r := Response{OK: true, Cands: cands, NAT: natWire(nat), Relay: "yok", Conflict: h.P.Conflict()}
	if req.Relay != nil && len(req.Relay.Addrs) > 0 {
		r.Relay = "erişilemedi"
		for _, a := range resolveAll(ctx, req.Relay.Addrs) {
			c, cancel := context.WithTimeout(ctx, 2*time.Second)
			t0 := time.Now()
			_, err := m.Stun(c, a)
			cancel()
			if err == nil {
				r.Relay = fmt.Sprintf("ok %dms", time.Since(t0).Milliseconds())
				break
			}
		}
	}
	return r
}

func (h *Host) rebind(req Request) Response {
	h.mu.Lock()
	m := h.m
	h.mu.Unlock()
	if m == nil {
		return fail(i18n.E("the virtual network isn't open"))
	}
	if _, err := m.Rebind(); err != nil {
		return fail(err)
	}
	cands, nat := h.gather(context.Background(), req.Stun, req.PortMap, m)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.cands, h.nat = cands, nat
	for _, s := range h.sessions {
		for _, p := range s.peers {
			h.startConnectLocked(s, p)
		}
	}
	return Response{OK: true, Pub: h.pub.Hex(), Cands: cands, NAT: natWire(nat)}
}

func (h *Host) monitor(stop chan struct{}) {
	t := time.NewTicker(PingEvery)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
		}
		h.mu.Lock()
		if !h.gone.IsZero() && time.Since(h.gone) > ClientGrace && len(h.sessions) > 0 {
			// SaveHarbor kapandı/çöktü: oturumlar açık kalmaz, metrik geri alınır (İnceleme odağı 2)
			h.logf("no client: closing sessions")
			h.teardownLocked()
		}
		type job struct {
			s *session
			p *peer
		}
		var pings, upgrades []job
		for _, s := range h.sessions {
			for _, p := range s.peers {
				if p.busy {
					continue
				}
				switch p.state {
				case "connected", "reconnecting":
					pings = append(pings, job{s, p})
					if p.path == "relay" && time.Since(p.lastUpgrade) > UpgradeEvery {
						p.lastUpgrade = time.Now()
						upgrades = append(upgrades, job{s, p})
					}
				}
			}
		}
		eng, m := h.eng, h.m
		h.mu.Unlock()
		if eng == nil {
			continue
		}
		for _, j := range pings {
			go func(j job) {
				rtt, err := eng.Ping(j.p.ip, PingEvery*3/4)
				h.mu.Lock()
				defer h.mu.Unlock()
				if h.sessions[j.s.sid] != j.s || j.p.busy {
					return
				}
				if err == nil {
					j.p.rtt, j.p.fails = rtt, 0
					if j.p.state == "reconnecting" {
						j.p.state = "connected"
					}
					return
				}
				j.p.fails++
				if j.p.fails >= 3 && j.p.state == "connected" {
					h.logf("%s not responding: reconnecting", j.p.uid)
					h.startConnectLocked(j.s, j.p)
				}
			}(j)
		}
		for _, j := range upgrades {
			go func(j job) {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				h.mu.Lock()
				cands, pub, gen := j.p.cands, j.p.pub, j.p.gen
				h.mu.Unlock()
				path, err := m.Punch(ctx, j.s.sidb, cands)
				if err != nil {
					return
				}
				h.mu.Lock()
				defer h.mu.Unlock()
				if h.current(j.s, j.p, gen) && j.p.path == "relay" && eng.SetEndpoint(pub, path.Addr.String()) == nil {
					j.p.path, j.p.rtt = path.Kind, path.RTT // röleden doğrudana, oyun kopmadan
				}
			}(j)
		}
	}
}

// NewSid rastgele oturum kimliği (32 hex).
func NewSid() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
