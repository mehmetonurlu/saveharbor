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

	"golang.zx2c4.com/wireguard/conn"

	"saveharbor/internal/p2p/memnet"
)

// memListener memnet üzerinde sabit IP'li soket açar.
func memListener(n *memnet.Net, ip string) Listener {
	return func(network string, port uint16) (PacketConn, error) {
		if network == "udp6" {
			return nil, errNoV6
		}
		return n.Listen(netip.AddrPortFrom(netip.MustParseAddr(ip), port))
	}
}

// fakeStun memnet'te çalışan basit STUN sunucusu.
func fakeStun(t *testing.T, n *memnet.Net, addr string) netip.AddrPort {
	c, err := n.Listen(netip.MustParseAddrPort(addr))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	go func() {
		buf := make([]byte, 2048)
		for {
			k, from, err := c.ReadFromUDPAddrPort(buf)
			if err != nil {
				return
			}
			if tx, ok := StunRequestTx(buf[:k]); ok {
				c.WriteToUDPAddrPort(StunResponse(tx, from), from)
			}
		}
	}()
	return c.LocalAddrPort()
}

func TestMuxStunSamePort(t *testing.T) {
	n := memnet.New()
	srv := fakeStun(t, n, "198.51.100.1:3478")
	m := NewMuxBind(memListener(n, "203.0.113.5"))
	port, err := m.Listen(47830)
	if err != nil || port != 47830 {
		t.Fatal(port, err)
	}
	defer m.Shutdown()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	got, err := m.Stun(ctx, srv)
	if err != nil || got != netip.MustParseAddrPort("203.0.113.5:47830") {
		t.Fatal(got, err)
	}
}

func TestMuxDemux(t *testing.T) {
	n := memnet.New()
	srv := fakeStun(t, n, "198.51.100.1:3478")
	m := NewMuxBind(memListener(n, "203.0.113.5"))
	m.Listen(0)
	defer m.Shutdown()
	fns, _, err := m.Open(0)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := n.Listen(netip.MustParseAddrPort("203.0.113.9:5000"))
	me := netip.AddrPortFrom(netip.MustParseAddr("203.0.113.5"), m.Port())

	var sid [16]byte
	sid[0] = 7
	probed := make(chan netip.AddrPort, 1)
	m.OnProbe(sid, func(from netip.AddrPort, b []byte) { probed <- from })

	// STUN
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := m.Stun(ctx, srv); err != nil {
		t.Fatal(err)
	}
	// sonda
	pr := append(append([]byte("SHP1"), sid[:]...), 0, 1, 2, 3, 4, 5, 6, 7, 8)
	other.WriteToUDPAddrPort(pr, me)
	select {
	case f := <-probed:
		if f != other.LocalAddrPort() {
			t.Fatal(f)
		}
	case <-time.After(time.Second):
		t.Fatal("sonda gelmedi")
	}
	// WireGuard tipi 1
	wgp := []byte{1, 0, 0, 0, 0xAA, 0xBB}
	other.WriteToUDPAddrPort(wgp, me)
	// röle verisi
	rel := append([]byte("SHRD12345678"), 3, 4, 0, 0, 0, 0xCC)
	other.WriteToUDPAddrPort(rel, me)

	packets := [][]byte{make([]byte, 1500)}
	sizes := []int{0}
	eps := []conn.Endpoint{nil}
	for i, want := range []string{"203.0.113.9:5000", "relay:203.0.113.9:5000/3132333435363738/3"} {
		k, err := fns[0](packets, sizes, eps)
		if err != nil || k != 1 {
			t.Fatal(err)
		}
		if eps[0].DstToString() != want {
			t.Fatalf("%d: %s", i, eps[0].DstToString())
		}
		if i == 0 && sizes[0] != len(wgp) {
			t.Fatal("wg boyut")
		}
		if i == 1 && (sizes[0] != 5 || packets[0][4] != 0xCC) {
			t.Fatal("röle yükü")
		}
	}
	// ParseEndpoint gidiş-dönüş
	e, err := m.ParseEndpoint("relay:203.0.113.9:5000/3132333435363738/3")
	if err != nil || e.DstToString() != "relay:203.0.113.9:5000/3132333435363738/3" {
		t.Fatal(e, err)
	}
	// Close sonrası ReceiveFunc ErrClosed, ama STUN hâlâ çalışır
	m.Close()
	if _, err := fns[0](packets, sizes, eps); err == nil {
		t.Fatal("kapalı bind okudu")
	}
	if _, err := m.Stun(ctx, srv); err != nil {
		t.Fatal("bind kapanınca STUN da kapandı")
	}
}
