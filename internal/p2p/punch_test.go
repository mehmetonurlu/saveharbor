// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package p2p

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"saveharbor/internal/p2p/memnet"
)

type host struct {
	m     *MuxBind
	cands []Candidate
	info  NATInfo
}

// newHost bir NAT arkasında (kind<0 ise doğrudan internette) bir SaveHarbor.
func newHost(t *testing.T, n *memnet.Net, lanIP string, stuns []netip.AddrPort) *host {
	t.Helper()
	m := NewMuxBind(memListener(n, lanIP))
	if _, err := m.Listen(47830); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Shutdown)
	return &host{m: m}
}

func (h *host) gather(t *testing.T, lanIP string, stuns []netip.AddrPort) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	h.cands, h.info, _ = Gather(ctx, h.m, GatherConfig{Stun: stuns,
		LocalAddrs: func() []netip.Addr { return []netip.Addr{netip.MustParseAddr(lanIP)} }})
}

type punchResult struct {
	p   Path
	err error
}

func punchBoth(t *testing.T, a, b *host) (punchResult, punchResult) {
	var sid [16]byte
	sid[3] = 9
	ra, rb := make(chan punchResult, 1), make(chan punchResult, 1)
	go func() { p, err := a.m.Punch(context.Background(), sid, b.cands); ra <- punchResult{p, err} }()
	go func() { p, err := b.m.Punch(context.Background(), sid, a.cands); rb <- punchResult{p, err} }()
	return <-ra, <-rb
}

func setup(t *testing.T, ka, kb memnet.Kind) (*host, *host) {
	n := memnet.New()
	s1 := fakeStun(t, n, "198.51.100.1:3478")
	s2 := fakeStun(t, n, "198.51.100.2:3478")
	n.NewNAT(netip.MustParseAddr("203.0.113.10"), netip.MustParsePrefix("192.168.1.0/24"), ka)
	n.NewNAT(netip.MustParseAddr("203.0.113.20"), netip.MustParsePrefix("192.168.2.0/24"), kb)
	a := newHost(t, n, "192.168.1.5", nil)
	b := newHost(t, n, "192.168.2.7", nil)
	a.gather(t, "192.168.1.5", []netip.AddrPort{s1, s2})
	b.gather(t, "192.168.2.7", []netip.AddrPort{s1, s2})
	return a, b
}

func init() { PunchTimeout = 1500 * time.Millisecond }

func TestGatherSymmetric(t *testing.T) {
	a, b := setup(t, memnet.Symmetric, memnet.FullCone)
	if !a.info.Symmetric || a.info.Kind != "siki" {
		t.Fatalf("%+v", a.info)
	}
	if b.info.Symmetric || b.info.Kind != "orta" {
		t.Fatalf("%+v", b.info)
	}
}

func TestPunchConeCone(t *testing.T) {
	a, b := setup(t, memnet.FullCone, memnet.AddrRestricted)
	ra, rb := punchBoth(t, a, b)
	if ra.err != nil || rb.err != nil || ra.p.Kind != "stun" || rb.p.Kind != "stun" {
		t.Fatalf("%+v %+v", ra, rb)
	}
	if ra.p.Addr.Addr() != netip.MustParseAddr("203.0.113.20") {
		t.Fatal(ra.p.Addr)
	}
}

func TestPunchPortRestrictedBoth(t *testing.T) {
	a, b := setup(t, memnet.PortRestricted, memnet.PortRestricted)
	ra, rb := punchBoth(t, a, b)
	if ra.err != nil || rb.err != nil || ra.p.Kind != "stun" {
		t.Fatalf("%+v %+v", ra, rb)
	}
}

func TestPunchSymmetricVsFullCone(t *testing.T) {
	a, b := setup(t, memnet.Symmetric, memnet.FullCone)
	ra, rb := punchBoth(t, a, b)
	if ra.err != nil || rb.err != nil {
		t.Fatalf("%+v %+v", ra, rb)
	}
}

func TestPunchSymmetricVsPortRestricted(t *testing.T) {
	a, b := setup(t, memnet.Symmetric, memnet.PortRestricted)
	ra, rb := punchBoth(t, a, b)
	if ra.err != ErrNoDirect || rb.err != ErrNoDirect {
		t.Fatalf("doğrudan olmamalıydı: %+v %+v", ra, rb)
	}
}

// İnceleme odağı 3: aynı ev, modemde hairpin yok → LAN yolu.
func TestPunchSameLAN(t *testing.T) {
	n := memnet.New()
	s1 := fakeStun(t, n, "198.51.100.1:3478")
	n.NewNAT(netip.MustParseAddr("203.0.113.10"), netip.MustParsePrefix("192.168.1.0/24"), memnet.PortRestricted)
	a := newHost(t, n, "192.168.1.5", nil)
	b := newHost(t, n, "192.168.1.6", nil)
	a.gather(t, "192.168.1.5", []netip.AddrPort{s1})
	b.gather(t, "192.168.1.6", []netip.AddrPort{s1})
	ra, rb := punchBoth(t, a, b)
	if ra.err != nil || ra.p.Kind != "lan" || rb.p.Kind != "lan" || ra.p.Addr.String() != "192.168.1.6:47830" {
		t.Fatalf("%+v %+v", ra, rb)
	}
}

func TestPunchWrongSidIgnored(t *testing.T) {
	a, b := setup(t, memnet.FullCone, memnet.FullCone)
	var sidA, sidB [16]byte
	sidA[0], sidB[0] = 1, 2
	b.m.ServeProbes(sidB) // b başka oturumu dinliyor
	_, err := a.m.Punch(context.Background(), sidA, b.cands)
	if err != ErrNoDirect {
		t.Fatal("yanlış oturumun cevabı yol seçtirdi", err)
	}
}

// İnceleme odağı 1: ağ değişince (soketler yeniden açılır) yeniden delik açılır.
func TestRebindKeepsSession(t *testing.T) {
	a, b := setup(t, memnet.FullCone, memnet.PortRestricted)
	if ra, _ := punchBoth(t, a, b); ra.err != nil {
		t.Fatal(ra.err)
	}
	if _, err := a.m.Rebind(); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	ra, rb := punchBoth(t, a, b)
	if ra.err != nil || rb.err != nil || time.Since(start) > 10*time.Second {
		t.Fatalf("%+v %+v", ra, rb)
	}
}

func TestParseCandidate(t *testing.T) {
	for _, s := range []string{"stun|203.0.113.4:5000", "v6|[2001:db8::1]:47830", "lan|192.168.1.5:47830"} {
		c, ok := ParseCandidate(s)
		if !ok || c.String() != s {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"relay|1.2.3.4:5", "stun|1.2.3.4", "x", "stun|1.2.3.4:0"} {
		if _, ok := ParseCandidate(s); ok {
			t.Fatal("kabul edildi:", s)
		}
	}
}

func TestGatherFiltersLoopbackAndLinkLocal(t *testing.T) {
	n := memnet.New()
	m := NewMuxBind(memListener(n, "192.168.1.10"))
	m.Listen(47830)
	defer m.Shutdown()
	cands, _, _ := Gather(context.Background(), m, GatherConfig{LocalAddrs: func() []netip.Addr {
		var out []netip.Addr
		for _, s := range []string{"127.0.0.1", "169.254.1.1", "fe80::1", "10.77.3.4", "192.168.1.10", "2001:db8::5", "fd00::7"} {
			out = append(out, netip.MustParseAddr(s))
		}
		return out
	}})
	got := map[string]bool{}
	for _, c := range cands {
		got[c.String()] = true
	}
	want := []string{"lan|192.168.1.10:47830", "v6|[2001:db8::5]:47830", "lan|[fd00::7]:47830"}
	if len(cands) != len(want) {
		t.Fatal(cands)
	}
	for _, w := range want {
		if !got[w] {
			t.Fatal("eksik", w, cands)
		}
	}
}

type fakeMapper struct{ ext netip.AddrPort }

func (f fakeMapper) Map(ctx context.Context, port uint16, life time.Duration) (netip.AddrPort, func(), error) {
	return f.ext, func() {}, nil
}

func TestGatherCone(t *testing.T) {
	n := memnet.New()
	s1 := fakeStun(t, n, "198.51.100.1:3478")
	s2 := fakeStun(t, n, "198.51.100.2:3478")
	n.NewNAT(netip.MustParseAddr("203.0.113.10"), netip.MustParsePrefix("192.168.1.0/24"), memnet.PortRestricted)
	m := NewMuxBind(memListener(n, "192.168.1.5"))
	m.Listen(47830)
	defer m.Shutdown()
	lan := func() []netip.Addr { return []netip.Addr{netip.MustParseAddr("192.168.1.5")} }
	_, info, _ := Gather(context.Background(), m, GatherConfig{Stun: []netip.AddrPort{s1, s2}, LocalAddrs: lan})
	if info.Kind != "orta" || info.Symmetric {
		t.Fatalf("%+v", info)
	}
	cands, info, _ := Gather(context.Background(), m, GatherConfig{Stun: []netip.AddrPort{s1, s2}, LocalAddrs: lan,
		PortMapper: fakeMapper{netip.MustParseAddrPort("203.0.113.10:47830")}})
	hasUpnp := false
	for _, c := range cands {
		hasUpnp = hasUpnp || c.Kind == "upnp"
	}
	if info.Kind != "acik" || !hasUpnp {
		t.Fatalf("%+v %v", info, cands)
	}
}

// Telde görülen nonce ile başka adresten gelen cevap yolu çalamaz.
func TestPongOnlyFromProbedAddr(t *testing.T) {
	n := memnet.New()
	m := NewMuxBind(memListener(n, "203.0.113.5"))
	port, err := m.Listen(47830)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Shutdown()
	me := netip.AddrPortFrom(netip.MustParseAddr("203.0.113.5"), port)
	var sid [16]byte
	copy(sid[:], "oturum-kimligi-1")
	p := m.ServeProbes(sid)
	defer m.StopProbes(sid)
	real := netip.MustParseAddrPort("198.51.100.7:4000")
	p.mu.Lock()
	p.sent[42] = sentProbe{time.Now(), "stun", real}
	p.mu.Unlock()
	evil, _ := n.Listen(netip.MustParseAddrPort("192.0.2.66:4000"))
	defer evil.Close()
	evil.WriteToUDPAddrPort(probePacket(sid, probePong, 42), me)
	select {
	case got := <-p.got:
		t.Fatalf("başka adresten cevap kabul edildi: %v", got.Addr)
	case <-time.After(200 * time.Millisecond):
	}
	good, _ := n.Listen(real)
	defer good.Close()
	good.WriteToUDPAddrPort(probePacket(sid, probePong, 42), me)
	select {
	case got := <-p.got:
		if got.Addr != real {
			t.Fatal(got.Addr)
		}
	case <-time.After(time.Second):
		t.Fatal("asıl cevap kabul edilmedi")
	}
}
