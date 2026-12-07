// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package vnet

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"

	"golang.zx2c4.com/wireguard/tun/tuntest"

	"saveharbor/internal/lanfwd"
	"saveharbor/internal/p2p"
	"saveharbor/internal/p2p/memnet"
	"saveharbor/internal/relaysrv"
)

func TestIPForUID(t *testing.T) {
	a := IPForUID("uidAAAA", 0)
	if a != IPForUID("uidAAAA", 0) {
		t.Fatal("sabit değil")
	}
	if a == IPForUID("uidAAAA", 1) {
		t.Fatal("attempt değişince aynı")
	}
	for i := 0; i < 5000; i++ {
		ip := IPForUID("u"+string(rune(i)), i%3).As4()
		if ip[0] != 10 || ip[1] != 77 || ip[2] == 0 || ip[2] == 255 || ip[3] == 0 || ip[3] == 255 {
			t.Fatal("yasak adres", ip)
		}
	}
}

type side struct {
	m   *p2p.MuxBind
	ct  *tuntest.ChannelTUN
	e   *Engine
	ip  netip.Addr
	pub Key
}

func newSide(t *testing.T, n *memnet.Net, pubIP string, vip string) *side {
	m := p2p.NewMuxBind(func(network string, port uint16) (p2p.PacketConn, error) {
		if network == "udp6" {
			return nil, errors.New("v6 yok")
		}
		return n.Listen(netip.AddrPortFrom(netip.MustParseAddr(pubIP), port))
	})
	if _, err := m.Listen(47830); err != nil {
		t.Fatal(err)
	}
	priv, pub := GenerateKey()
	ct := tuntest.NewChannelTUN()
	e, err := NewEngine(ct.TUN(), m, netip.MustParseAddr(vip), priv, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.Close(); m.Shutdown() })
	return &side{m, ct, e, netip.MustParseAddr(vip), pub}
}

func link(t *testing.T, a, b *side, epA, epB string) {
	if err := a.e.AddPeer(PeerSpec{b.pub, b.ip}); err != nil {
		t.Fatal(err)
	}
	if err := b.e.AddPeer(PeerSpec{a.pub, a.ip}); err != nil {
		t.Fatal(err)
	}
	if epA != "" {
		if err := a.e.SetEndpoint(b.pub, epA); err != nil {
			t.Fatal(err)
		}
	}
	if epB != "" {
		if err := b.e.SetEndpoint(a.pub, epB); err != nil {
			t.Fatal(err)
		}
	}
}

func expect(t *testing.T, ct *tuntest.ChannelTUN, want []byte) {
	t.Helper()
	select {
	case got := <-ct.Inbound:
		if string(got) != string(want) {
			t.Fatalf("farklı paket\n%x\n%x", got, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("paket gelmedi")
	}
}

func TestEngineTwoPeersPing(t *testing.T) {
	n := memnet.New()
	a := newSide(t, n, "203.0.113.1", "10.77.1.2")
	b := newSide(t, n, "203.0.113.2", "10.77.3.4")
	link(t, a, b, "203.0.113.2:47830", "203.0.113.1:47830")

	u := lanfwd.BuildUDP(a.ip, b.ip, 50000, 23243, []byte("selam"))
	a.ct.Outbound <- u
	expect(t, b.ct, u)

	// LAN yayını da karşıya yayın olarak ulaşır
	bc := lanfwd.BuildUDP(a.ip, lanfwd.LimitBcast, 50000, 23243, []byte("LAN?"))
	a.ct.Outbound <- bc
	expect(t, b.ct, bc)

	if d, err := a.e.Ping(b.ip, 3*time.Second); err != nil || d <= 0 {
		t.Fatal(d, err)
	}
	st := a.e.Stats()
	if len(st) != 1 || st[0].IP != b.ip || st[0].Endpoint != "203.0.113.2:47830" || st[0].LastHandshake.IsZero() {
		t.Fatalf("%+v", st)
	}
}

func TestEngineRejectsForeignAllowedIP(t *testing.T) {
	n := memnet.New()
	a := newSide(t, n, "203.0.113.1", "10.77.1.2")
	_, pub := GenerateKey()
	for _, ip := range []string{"8.8.8.8", "192.168.1.1", "10.77.1.2", "10.77.255.255"} {
		if err := a.e.AddPeer(PeerSpec{pub, netip.MustParseAddr(ip)}); err == nil {
			t.Fatal("kabul edildi:", ip)
		}
	}
	if err := a.e.SetEndpoint(pub, "1.2.3.4:5\nprivate_key=00"); err == nil {
		t.Fatal("enjeksiyon kabul edildi")
	}
	if _, err := NewEngine(tuntest.NewChannelTUN().TUN(), a.m, netip.MustParseAddr("192.168.0.5"), Key{}, nil); err == nil {
		t.Fatal("sanal ağ dışı kendi IP")
	}
}

// --- röle → doğrudan yükseltme ---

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

func TestPunchUpgradesFromRelay(t *testing.T) {
	n := memnet.New()
	v := &relaysrv.FirebaseVerifier{ProjectID: "p", Keys: func() (map[string]*rsa.PublicKey, error) {
		return map[string]*rsa.PublicKey{"k": &rkey.PublicKey}, nil
	}}
	srv := relaysrv.NewServer(relaysrv.DefaultConfig([]byte("0123456789abcdef0123456789abcdef"), testRelayPriv, v))
	rpc, _ := n.Listen(netip.MustParseAddrPort("198.51.100.50:47840"))
	go srv.Serve(rpc)
	defer rpc.Close()
	relay := rpc.LocalAddrPort()

	a := newSide(t, n, "203.0.113.1", "10.77.1.2")
	b := newSide(t, n, "203.0.113.2", "10.77.3.4")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var sid [8]byte
	copy(sid[:], "upgrade1")
	for _, x := range []struct {
		s   *side
		uid string
	}{{a, "uidA"}, {b, "uidB"}} {
		tk, err := x.s.m.RelayAlloc(ctx, relay, testRelayPub, token(x.uid))
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := x.s.m.RelayBind(ctx, relay, tk, sid); err != nil {
			t.Fatal(err)
		}
	}
	for a.m.RelayEndpoint(sid, "uidB") == nil || b.m.RelayEndpoint(sid, "uidA") == nil {
		time.Sleep(10 * time.Millisecond)
	}
	link(t, a, b, a.m.RelayEndpoint(sid, "uidB").DstToString(), b.m.RelayEndpoint(sid, "uidA").DstToString())
	u := lanfwd.BuildUDP(a.ip, b.ip, 1, 2, []byte("röle"))
	a.ct.Outbound <- u
	expect(t, b.ct, u)
	if !strings.HasPrefix(a.e.Stats()[0].Endpoint, "relay:") {
		t.Fatal("röle kullanılmıyor")
	}
	// doğrudan yol bulundu: sadece A ucunu değiştirir; B dolaşım (roaming) ile kendiliğinden geçer
	a.e.SetEndpoint(b.pub, "203.0.113.2:47830")
	u2 := lanfwd.BuildUDP(a.ip, b.ip, 1, 2, []byte("dogrudan"))
	a.ct.Outbound <- u2
	expect(t, b.ct, u2)
	deadline := time.Now().Add(3 * time.Second)
	for b.e.Stats()[0].Endpoint != "203.0.113.1:47830" {
		if time.Now().After(deadline) {
			t.Fatal("B doğrudana geçmedi:", b.e.Stats()[0].Endpoint)
		}
		time.Sleep(20 * time.Millisecond)
	}
	u3 := lanfwd.BuildUDP(b.ip, a.ip, 2, 1, []byte("cevap"))
	b.ct.Outbound <- u3
	expect(t, a.ct, u3)
}

var testRelayPriv, testRelayPub = func() (p2p.RelayKey, p2p.RelayKey) {
	priv, pub, err := p2p.GenerateRelayKey()
	if err != nil {
		panic(err)
	}
	return priv, pub
}()
