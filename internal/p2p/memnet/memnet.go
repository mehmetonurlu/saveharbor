// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

// Package memnet, testler için bellek içi bir UDP ağı ve NAT taklitçisidir.
// Gerçek modem davranışlarını (full-cone, adres/port kısıtlı, simetrik NAT,
// hairpin yok) taklit eder; p2p, röle ve tünel testleri kullanır.
package memnet

import (
	"errors"
	"net"
	"net/netip"
	"sync"
)

// Kind NAT türü.
type Kind int

const (
	FullCone Kind = iota
	AddrRestricted
	PortRestricted
	Symmetric
)

type packet struct {
	b    []byte
	from netip.AddrPort
}

// Net bir sanal internet.
type Net struct {
	mu    sync.Mutex
	conns map[netip.AddrPort]*Conn
	nats  []*NAT
	down  map[netip.Addr]bool
}

// New boş bir ağ.
func New() *Net {
	return &Net{conns: map[netip.AddrPort]*Conn{}, down: map[netip.Addr]bool{}}
}

// NAT bir ev modemi.
type NAT struct {
	Public  netip.Addr
	LAN     netip.Prefix
	Kind    Kind
	Hairpin bool
	next    uint16
	out     map[string]uint16              // eşleme anahtarı → dış port
	in      map[uint16]netip.AddrPort      // dış port → iç adres
	sent    map[uint16]map[string]struct{} // dış port → izinli uzak (ip ya da ip:port)
	symDest map[uint16]netip.AddrPort      // simetrik: dış port → tek uzak
}

// NewNAT ağa bir modem ekler.
func (n *Net) NewNAT(public netip.Addr, lan netip.Prefix, kind Kind) *NAT {
	n.mu.Lock()
	defer n.mu.Unlock()
	x := &NAT{Public: public, LAN: lan, Kind: kind, next: 20000, out: map[string]uint16{},
		in: map[uint16]netip.AddrPort{}, sent: map[uint16]map[string]struct{}{}, symDest: map[uint16]netip.AddrPort{}}
	n.nats = append(n.nats, x)
	return x
}

// SetDown bir adresin ağını kapatır/açar (Wi-Fi koptu gibi).
func (n *Net) SetDown(a netip.Addr, down bool) {
	n.mu.Lock()
	n.down[a] = down
	n.mu.Unlock()
}

// Listen bir adreste soket açar (port 0 → boş port).
func (n *Net) Listen(a netip.AddrPort) (*Conn, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if a.Port() == 0 {
		for p := uint16(40000); ; p++ {
			c := netip.AddrPortFrom(a.Addr(), p)
			if _, used := n.conns[c]; !used {
				a = c
				break
			}
		}
	}
	if _, used := n.conns[a]; used {
		return nil, errors.New("adres kullanımda")
	}
	c := &Conn{net: n, addr: a, ch: make(chan packet, 256), done: make(chan struct{})}
	n.conns[a] = c
	return c, nil
}

func (n *Net) natOf(a netip.Addr) *NAT {
	for _, x := range n.nats {
		if x.LAN.Contains(a) {
			return x
		}
	}
	return nil
}

func (n *Net) natByPublic(a netip.Addr) *NAT {
	for _, x := range n.nats {
		if x.Public == a {
			return x
		}
	}
	return nil
}

func (n *Net) send(b []byte, from, to netip.AddrPort) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.down[from.Addr()] || n.down[to.Addr()] {
		return
	}
	src := from
	sn := n.natOf(from.Addr())
	dn := n.natOf(to.Addr())
	if sn != nil && sn == dn { // aynı ev ağı
		n.deliver(b, from, to)
		return
	}
	if sn != nil {
		src = sn.outbound(from, to)
		if pn := n.natByPublic(to.Addr()); pn == sn && !sn.Hairpin {
			return // hairpin yok
		}
	}
	if dn != nil {
		return // başka bir evin özel adresine internetten ulaşılamaz
	}
	if pn := n.natByPublic(to.Addr()); pn != nil {
		inner, ok := pn.inbound(src, to.Port())
		if !ok {
			return
		}
		n.deliver(b, src, inner)
		return
	}
	n.deliver(b, src, to)
}

func (n *Net) deliver(b []byte, from, to netip.AddrPort) {
	c := n.conns[to]
	if c == nil {
		return
	}
	cp := append([]byte(nil), b...)
	select {
	case c.ch <- packet{cp, from}:
	default: // kuyruk dolu: düşür (UDP gibi)
	}
}

func (x *NAT) outbound(from, to netip.AddrPort) netip.AddrPort {
	key := from.String()
	if x.Kind == Symmetric {
		key += ">" + to.String()
	}
	p, ok := x.out[key]
	if !ok {
		p = x.next
		x.next++
		x.out[key] = p
		x.in[p] = from
		x.sent[p] = map[string]struct{}{}
		if x.Kind == Symmetric {
			x.symDest[p] = to
		}
	}
	x.sent[p][to.Addr().String()] = struct{}{}
	x.sent[p][to.String()] = struct{}{}
	return netip.AddrPortFrom(x.Public, p)
}

func (x *NAT) inbound(from netip.AddrPort, port uint16) (netip.AddrPort, bool) {
	inner, ok := x.in[port]
	if !ok {
		return inner, false
	}
	allowed := x.sent[port]
	switch x.Kind {
	case AddrRestricted:
		_, ok = allowed[from.Addr().String()]
	case PortRestricted:
		_, ok = allowed[from.String()]
	case Symmetric:
		ok = x.symDest[port] == from
	}
	return inner, ok
}

// Conn bir sanal UDP soketi (p2p.PacketConn uyumlu).
type Conn struct {
	net  *Net
	addr netip.AddrPort
	ch   chan packet
	once sync.Once
	done chan struct{}
}

func (c *Conn) ReadFromUDPAddrPort(b []byte) (int, netip.AddrPort, error) {
	select {
	case p := <-c.ch:
		return copy(b, p.b), p.from, nil
	case <-c.done:
		return 0, netip.AddrPort{}, net.ErrClosed
	}
}

func (c *Conn) WriteToUDPAddrPort(b []byte, to netip.AddrPort) (int, error) {
	select {
	case <-c.done:
		return 0, net.ErrClosed
	default:
	}
	c.net.send(b, c.addr, to)
	return len(b), nil
}

func (c *Conn) LocalAddrPort() netip.AddrPort { return c.addr }

func (c *Conn) Close() error {
	c.once.Do(func() {
		close(c.done)
		c.net.mu.Lock()
		delete(c.net.conns, c.addr)
		c.net.mu.Unlock()
	})
	return nil
}
