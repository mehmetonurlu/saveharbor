// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package netsvc

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"sync"
	"testing"
	"time"

	"golang.zx2c4.com/wireguard/tun"
	"golang.zx2c4.com/wireguard/tun/tuntest"

	"saveharbor/internal/lanfwd"
	. "saveharbor/internal/netproto"
	"saveharbor/internal/p2p"
	"saveharbor/internal/p2p/memnet"
	"saveharbor/internal/relaysrv"
)

type fakePlat struct {
	mu       sync.Mutex
	lan      string
	conflict string
	ct       *tuntest.ChannelTUN
	created  int
	active   bool
	self     netip.Addr
}

func (f *fakePlat) CreateTUN(int) (tun.Device, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.created++
	f.ct = tuntest.NewChannelTUN()
	return f.ct.TUN(), nil
}
func (f *fakePlat) Configure(self netip.Addr) error {
	f.mu.Lock()
	f.self = self
	f.mu.Unlock()
	return nil
}
func (f *fakePlat) SetActive(a bool) error   { f.mu.Lock(); f.active = a; f.mu.Unlock(); return nil }
func (f *fakePlat) Conflict() string         { return f.conflict }
func (f *fakePlat) Gateway() netip.Addr      { return netip.Addr{} }
func (f *fakePlat) LocalAddrs() []netip.Addr { return []netip.Addr{netip.MustParseAddr(f.lan)} }
func (f *fakePlat) isActive() bool           { f.mu.Lock(); defer f.mu.Unlock(); return f.active }
func (f *fakePlat) tun() *tuntest.ChannelTUN { f.mu.Lock(); defer f.mu.Unlock(); return f.ct }

func init() {
	PingEvery = 150 * time.Millisecond
	ClientGrace = 200 * time.Millisecond
	p2p.PunchTimeout = 1500 * time.Millisecond
	RelayWait = 3 * time.Second
}

func newHost(t *testing.T, n *memnet.Net, lan string) (*Host, *fakePlat) {
	f := &fakePlat{lan: lan}
	h := &Host{P: f, Version: "0.8.0", Listen: func(network string, port uint16) (p2p.PacketConn, error) {
		if network == "udp6" {
			return nil, errors.New("v6 yok")
		}
		return n.Listen(netip.AddrPortFrom(netip.MustParseAddr(lan), port))
	}}
	h.Start()
	t.Cleanup(h.Close)
	return h, f
}

func fakeStun(t *testing.T, n *memnet.Net, addr string) string {
	c, _ := n.Listen(netip.MustParseAddrPort(addr))
	t.Cleanup(func() { c.Close() })
	go func() {
		buf := make([]byte, 2048)
		for {
			k, from, err := c.ReadFromUDPAddrPort(buf)
			if err != nil {
				return
			}
			if tx, ok := p2p.StunRequestTx(buf[:k]); ok {
				c.WriteToUDPAddrPort(p2p.StunResponse(tx, from), from)
			}
		}
	}()
	return addr
}

func waitState(t *testing.T, h *Host, want string) PeerInfo {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		r := h.Handle(Request{Op: "status"})
		if len(r.Sessions) == 1 && len(r.Sessions[0].Peers) == 1 && r.Sessions[0].Peers[0].State == want {
			return r.Sessions[0].Peers[0]
		}
		time.Sleep(30 * time.Millisecond)
	}
	r := h.Handle(Request{Op: "status"})
	t.Fatalf("durum %q olmadı: %+v", want, r.Sessions)
	return PeerInfo{}
}

const sid = "00112233445566778899aabbccddeeff"

func pair(t *testing.T, ka, kb memnet.Kind, relay *Relay, relayB *Relay) (*Host, *Host, *fakePlat, *fakePlat) {
	n := memnet.New()
	return pairOn(t, n, ka, kb, relay, relayB)
}

func pairOn(t *testing.T, n *memnet.Net, ka, kb memnet.Kind, relay, relayB *Relay) (*Host, *Host, *fakePlat, *fakePlat) {
	s1 := fakeStun(t, n, "198.51.100.1:3478")
	s2 := fakeStun(t, n, "198.51.100.2:3478")
	n.NewNAT(netip.MustParseAddr("203.0.113.10"), netip.MustParsePrefix("192.168.1.0/24"), ka)
	n.NewNAT(netip.MustParseAddr("203.0.113.20"), netip.MustParsePrefix("192.168.2.0/24"), kb)
	a, fa := newHost(t, n, "192.168.1.5")
	b, fb := newHost(t, n, "192.168.2.7")
	ua := a.Handle(Request{Op: "up", Self: "10.77.1.2", Stun: []string{s1, s2}})
	ub := b.Handle(Request{Op: "up", Self: "10.77.3.4", Stun: []string{s1, s2}})
	if !ua.OK || !ub.OK {
		t.Fatal(ua.Error, ub.Error)
	}
	ra := a.Handle(Request{Op: "connect", Sid: sid, Relay: relay, Peer: &PeerWire{UID: "uidB", Pub: ub.Pub, IP: "10.77.3.4", Cands: ub.Cands}})
	rb := b.Handle(Request{Op: "connect", Sid: sid, Relay: relayB, Peer: &PeerWire{UID: "uidA", Pub: ua.Pub, IP: "10.77.1.2", Cands: ua.Cands}})
	if !ra.OK || !rb.OK {
		t.Fatal(ra.Error, rb.Error)
	}
	return a, b, fa, fb
}

func TestHostConnectAndTraffic(t *testing.T) {
	a, b, fa, fb := pair(t, memnet.PortRestricted, memnet.FullCone, nil, nil)
	pa := waitState(t, a, "connected")
	waitState(t, b, "connected")
	if pa.Path != "stun" || !fa.isActive() || !fb.isActive() {
		t.Fatalf("%+v active=%v", pa, fa.isActive())
	}
	// LAN yayını A → B
	bc := lanfwd.BuildUDP(netip.MustParseAddr("10.77.1.2"), lanfwd.LimitBcast, 50000, 23243, []byte("LAN?"))
	fa.tun().Outbound <- bc
	select {
	case got := <-fb.tun().Inbound:
		if !bytes.Equal(got, bc) {
			t.Fatal("yayın bozuk")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("yayın gelmedi")
	}
	// ping ölçülüyor
	deadline := time.Now().Add(3 * time.Second)
	for waitState(t, a, "connected").RTTms == 0 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	// bitiş: kart kalkar, metrik geri döner
	a.Handle(Request{Op: "disconnect", Sid: sid})
	if fa.isActive() || len(a.Handle(Request{Op: "status"}).Sessions) != 0 {
		t.Fatal("oturum kapanmadı")
	}
}

// İnceleme odağı 2: SaveHarbor çökerse/kapanırsa oturum ve düşük metrik kalmaz.
func TestPipeDropEndsSessions(t *testing.T) {
	a, _, fa, _ := pair(t, memnet.FullCone, memnet.FullCone, nil, nil)
	waitState(t, a, "connected")
	a.ClientGone()
	deadline := time.Now().Add(3 * time.Second)
	for len(a.Handle(Request{Op: "status"}).Sessions) > 0 || fa.isActive() {
		if time.Now().After(deadline) {
			t.Fatal("istemci gidince oturum kapanmadı")
		}
		time.Sleep(30 * time.Millisecond)
	}
	if a.IdleFor() <= 0 {
		t.Fatal("boşta sayılmadı")
	}
}

// İnceleme odağı 5: ev ağı 10.77.x.x ise kart kurulmaz.
func TestConflictCheck(t *testing.T) {
	n := memnet.New()
	a, fa := newHost(t, n, "10.77.4.1")
	fa.conflict = "10.77.4.1"
	if r := a.Handle(Request{Op: "hello"}); r.Conflict != "10.77.4.1" || r.Proto != Proto {
		t.Fatalf("%+v", r)
	}
	r := a.Handle(Request{Op: "up", Self: "10.77.1.2"})
	if r.OK || r.Conflict == "" || fa.created != 0 {
		t.Fatalf("çakışmada kart kuruldu: %+v created=%d", r, fa.created)
	}
}

func TestBadRequests(t *testing.T) {
	n := memnet.New()
	a, _ := newHost(t, n, "192.168.1.5")
	for _, r := range []Request{
		{Op: "up", Self: "192.168.1.9"},
		{Op: "connect", Sid: sid, Peer: &PeerWire{UID: "x", Pub: "00", IP: "10.77.3.4"}},
		{Op: "connect", Sid: "kısa", Peer: &PeerWire{UID: "x"}},
		{Op: "nope"},
	} {
		if a.Handle(r).OK {
			t.Fatalf("kabul edildi: %+v", r)
		}
	}
	// sanal ağ açılmadan bağlantı yok
	r := a.Handle(Request{Op: "connect", Sid: sid, Peer: &PeerWire{UID: "x", Pub: "0000000000000000000000000000000000000000000000000000000000000000", IP: "10.77.3.4"}})
	if r.OK {
		t.Fatal("up olmadan connect")
	}
}

var rkey, _ = rsa.GenerateKey(rand.Reader, 2048)

func token(uid string) string {
	enc := base64.RawURLEncoding.EncodeToString
	h, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": "k"})
	p, _ := json.Marshal(map[string]any{"iss": "https://securetoken.google.com/p", "aud": "p", "sub": uid,
		"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix()})
	si := enc(h) + "." + enc(p)
	sum := sha256.Sum256([]byte(si))
	sig, _ := rsa.SignPKCS1v15(rand.Reader, rkey, crypto.SHA256, sum[:])
	return si + "." + enc(sig)
}

func TestHostRelayFallback(t *testing.T) {
	n := memnet.New()
	v := &relaysrv.FirebaseVerifier{ProjectID: "p", Keys: func() (map[string]*rsa.PublicKey, error) {
		return map[string]*rsa.PublicKey{"k": &rkey.PublicKey}, nil
	}}
	srv := relaysrv.NewServer(relaysrv.DefaultConfig([]byte("0123456789abcdef0123456789abcdef"), testRelayPriv, v))
	rpc, _ := n.Listen(netip.MustParseAddrPort("198.51.100.50:47840"))
	go srv.Serve(rpc)
	defer rpc.Close()
	rk := hex.EncodeToString(testRelayPub[:])
	ra := &Relay{Addrs: []string{"198.51.100.50:47840"}, Keys: []string{rk}, IDToken: token("uidA"), UID: "uidA"}
	rb := &Relay{Addrs: []string{"198.51.100.50:47840"}, Keys: []string{rk}, IDToken: token("uidB"), UID: "uidB"}
	a, b, _, _ := pairOn(t, n, memnet.Symmetric, memnet.PortRestricted, ra, rb)
	pa := waitState(t, a, "connected")
	pb := waitState(t, b, "connected")
	if pa.Path != "relay" || pb.Path != "relay" {
		t.Fatalf("%+v %+v", pa, pb)
	}
	// diag röleye erişebiliyor
	if d := a.Handle(Request{Op: "diag", Relay: ra}); d.Relay[:2] != "ok" {
		t.Fatal(d.Relay)
	}
}

func TestNoRelayFailsClearly(t *testing.T) {
	a, _, _, _ := pair(t, memnet.Symmetric, memnet.PortRestricted, nil, nil)
	p := waitState(t, a, "failed")
	if p.Error != ErrNoRelay.Error() {
		t.Fatal(p.Error)
	}
}

func TestProtoRoundTrip(t *testing.T) {
	pr, pw := io.Pipe()
	var buf bytes.Buffer
	c := NewCodec(struct {
		io.Reader
		io.Writer
	}{pr, &buf})
	go func() {
		NewCodec(struct {
			io.Reader
			io.Writer
		}{nil, pw}).Write(Request{Op: "connect", Sid: sid, Peer: &PeerWire{UID: "u", Cands: []string{"stun|1.2.3.4:5"}}})
	}()
	var r Request
	if err := c.Read(&r); err != nil || r.Op != "connect" || r.Peer.Cands[0] != "stun|1.2.3.4:5" {
		t.Fatal(r, err)
	}
	c.Write(Response{OK: true, Sessions: []SessionInfo{{Sid: sid}}})
	var resp Response
	if err := NewCodec(struct {
		io.Reader
		io.Writer
	}{&buf, nil}).Read(&resp); err != nil || !resp.OK || resp.Sessions[0].Sid != sid {
		t.Fatal(resp, err)
	}
}

// 0.8.1: SaveHarbor servisi başlatıp hiç bağlanmazsa servis yine de boşta sayılır (60 sn sonra kapanır).
func TestIdleWithoutClient(t *testing.T) {
	a, _ := newHost(t, memnet.New(), "192.168.1.10")
	time.Sleep(20 * time.Millisecond)
	if a.IdleFor() <= 0 {
		t.Fatal("hiç istemci gelmeden boşta sayılmadı")
	}
	a.ClientBack()
	if a.IdleFor() != 0 {
		t.Fatal("istemci bağlıyken boşta sayıldı")
	}
}

// 0.8.1: başarısız connect boş oturum bırakmaz (yoksa servis hiç kapanmaz).
func TestConnectFailureLeavesNoSession(t *testing.T) {
	n := memnet.New()
	a, _ := newHost(t, n, "192.168.1.10")
	a.ClientBack()
	if r := a.Handle(Request{Op: "up", Self: "10.77.1.2"}); !r.OK {
		t.Fatalf("up: %s", r.Error)
	}
	pub := hexKey()
	// kendi IP'miz eş IP'si olarak verilirse AddPeer reddeder
	r := a.Handle(Request{Op: "connect", Sid: NewSid(), Peer: &PeerWire{UID: "u2", Pub: pub, IP: "10.77.1.2"}})
	if r.OK {
		t.Fatal("kendi IP'mizle eş kabul edildi")
	}
	if n := len(a.Handle(Request{Op: "status"}).Sessions); n != 0 {
		t.Fatalf("başarısız connect sonrası %d oturum kaldı", n)
	}
	a.ClientGone()
	time.Sleep(20 * time.Millisecond)
	if a.IdleFor() <= 0 {
		t.Fatal("boş oturum yüzünden boşta sayılmıyor")
	}
}

func hexKey() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	const hx = "0123456789abcdef"
	out := make([]byte, 64)
	for i, c := range b {
		out[2*i], out[2*i+1] = hx[c>>4], hx[c&15]
	}
	return string(out)
}

var testRelayPriv, testRelayPub = func() (p2p.RelayKey, p2p.RelayKey) {
	priv, pub, err := p2p.GenerateRelayKey()
	if err != nil {
		panic(err)
	}
	return priv, pub
}()

// Anahtarı verilmemiş röleye kimlik jetonu hiç gönderilmez.
func TestHostRelayNeedsKey(t *testing.T) {
	n := memnet.New()
	got := make(chan []byte, 16)
	rpc, _ := n.Listen(netip.MustParseAddrPort("198.51.100.50:47840"))
	defer rpc.Close()
	go func() {
		buf := make([]byte, 65536)
		for {
			k, _, err := rpc.ReadFromUDPAddrPort(buf)
			if err != nil {
				return
			}
			got <- append([]byte(nil), buf[:k]...)
		}
	}()
	ra := &Relay{Addrs: []string{"198.51.100.50:47840"}, IDToken: token("uidA"), UID: "uidA"}
	rb := &Relay{Addrs: []string{"198.51.100.50:47840"}, IDToken: token("uidB"), UID: "uidB"}
	a, _, _, _ := pairOn(t, n, memnet.Symmetric, memnet.PortRestricted, ra, rb)
	waitState(t, a, "failed")
	for {
		select {
		case b := <-got:
			if bytes.Contains(b, []byte(token("uidA"))) || bytes.Contains(b, []byte(token("uidB"))) {
				t.Fatal("jeton röleye gitti")
			}
			if len(b) >= 4 && string(b[:3]) == "SHR" {
				t.Fatalf("anahtarsız röleye istek gitti: %q", b[:4])
			}
		default:
			return
		}
	}
}
