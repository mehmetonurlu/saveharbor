// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package p2p

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.zx2c4.com/wireguard/conn"

	"saveharbor/internal/i18n"
)

// PacketConn, MuxBind'in kullandığı UDP soketi (*net.UDPConn ve memnet.Conn uyar).
type PacketConn interface {
	ReadFromUDPAddrPort(b []byte) (int, netip.AddrPort, error)
	WriteToUDPAddrPort(b []byte, to netip.AddrPort) (int, error)
	LocalAddrPort() netip.AddrPort
	Close() error
}

// Listener bir soket açar. network "udp4" ya da "udp6".
type Listener func(network string, port uint16) (PacketConn, error)

type udpConn struct{ *net.UDPConn }

func (u udpConn) LocalAddrPort() netip.AddrPort {
	return u.UDPConn.LocalAddr().(*net.UDPAddr).AddrPort()
}

// OSListener gerçek işletim sistemi soketi açar.
func OSListener(network string, port uint16) (PacketConn, error) {
	c, err := net.ListenUDP(network, &net.UDPAddr{Port: int(port)})
	if err != nil {
		return nil, err
	}
	return udpConn{c}, nil
}

// Paket önekleri.
var (
	probeMagic = []byte("SHP1")
	relayData  = []byte("SHRD")
)

type rxPacket struct {
	b  []byte
	ep *Endpoint
}

// Endpoint, wireguard-go için bir uç: doğrudan adres ya da röle yuvası.
type Endpoint struct {
	Dst   netip.AddrPort // doğrudan: eşin adresi; röle: röle sunucusu
	Relay bool
	Sid   [8]byte
	Slot  byte
}

func (e *Endpoint) ClearSrc()           {}
func (e *Endpoint) SrcToString() string { return "" }
func (e *Endpoint) SrcIP() netip.Addr   { return netip.Addr{} }
func (e *Endpoint) DstIP() netip.Addr   { return e.Dst.Addr() }
func (e *Endpoint) DstToBytes() []byte {
	b, _ := e.Dst.MarshalBinary()
	if e.Relay {
		b = append(b, e.Sid[:]...)
		b = append(b, e.Slot)
	}
	return b
}
func (e *Endpoint) DstToString() string {
	if e.Relay {
		return "relay:" + e.Dst.String() + "/" + hex.EncodeToString(e.Sid[:]) + "/" + strconv.Itoa(int(e.Slot))
	}
	return e.Dst.String()
}

// MuxBind tek UDP portunu STUN, delik açma sondaları, röle ve WireGuard
// arasında paylaştırır (STUN'un gördüğü port = WireGuard'ın portu).
type MuxBind struct {
	listen Listener

	mu      sync.Mutex
	c4, c6  PacketConn
	port    uint16
	readers sync.WaitGroup

	wg       chan rxPacket
	bindOpen bool
	bindDone chan struct{}

	stunWait  map[[12]byte]chan netip.AddrPort
	probes    map[[16]byte]func(from netip.AddrPort, b []byte)
	relayWait map[string]chan []byte
	relays    map[[8]byte]*relayState
}

var errNoV6 = i18n.E("no IPv6")

// NewMuxBind; listen nil ise OSListener.
func NewMuxBind(listen Listener) *MuxBind {
	if listen == nil {
		listen = OSListener
	}
	return &MuxBind{listen: listen, wg: make(chan rxPacket, 1024), bindDone: make(chan struct{}),
		stunWait: map[[12]byte]chan netip.AddrPort{}, probes: map[[16]byte]func(netip.AddrPort, []byte){},
		relayWait: map[string]chan []byte{}}
}

// Listen soketleri açar (port doluysa rastgele port). IPv6 açılamazsa sadece IPv4.
func (m *MuxBind) Listen(port uint16) (uint16, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.c4 != nil {
		return m.port, nil
	}
	return m.listenLocked(port)
}

func (m *MuxBind) listenLocked(port uint16) (uint16, error) {
	c4, err := m.listen("udp4", port)
	if err != nil && port != 0 {
		c4, err = m.listen("udp4", 0)
	}
	if err != nil {
		return 0, err
	}
	m.c4 = c4
	m.port = c4.LocalAddrPort().Port()
	if c6, err := m.listen("udp6", m.port); err == nil {
		m.c6 = c6
	}
	for _, c := range []PacketConn{m.c4, m.c6} {
		if c != nil {
			m.readers.Add(1)
			go m.readLoop(c)
		}
	}
	return m.port, nil
}

// Port açık yerel port.
func (m *MuxBind) Port() uint16 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.port
}

// HasV6 IPv6 soketi açık mı.
func (m *MuxBind) HasV6() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.c6 != nil
}

// Rebind soketleri kapatıp aynı (olmazsa yeni) portta yeniden açar (uyku/ağ değişimi sonrası).
func (m *MuxBind) Rebind() (uint16, error) {
	m.mu.Lock()
	port := m.port
	m.closeConnsLocked()
	m.mu.Unlock()
	m.readers.Wait()
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.listenLocked(port)
}

func (m *MuxBind) closeConnsLocked() {
	if m.c4 != nil {
		m.c4.Close()
	}
	if m.c6 != nil {
		m.c6.Close()
	}
	m.c4, m.c6 = nil, nil
}

// Shutdown her şeyi kapatır.
func (m *MuxBind) Shutdown() {
	m.mu.Lock()
	m.closeConnsLocked()
	if m.bindOpen {
		m.bindOpen = false
		close(m.bindDone)
	}
	m.mu.Unlock()
	m.readers.Wait()
}

func (m *MuxBind) readLoop(c PacketConn) {
	defer m.readers.Done()
	buf := make([]byte, 65536)
	for {
		n, from, err := c.ReadFromUDPAddrPort(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			continue // Windows'ta ICMP "port ulaşılamaz" WSAECONNRESET olarak gelir; görmezden gel
		}
		m.dispatch(buf[:n], netip.AddrPortFrom(from.Addr().Unmap(), from.Port()))
	}
}

func (m *MuxBind) dispatch(b []byte, from netip.AddrPort) {
	switch {
	case IsStun(b):
		if tx, addr, ok := ParseStun(b); ok {
			m.mu.Lock()
			ch := m.stunWait[tx]
			m.mu.Unlock()
			if ch != nil {
				select {
				case ch <- addr:
				default:
				}
			}
		}
	case len(b) >= 21 && bytes.Equal(b[:4], probeMagic):
		var sid [16]byte
		copy(sid[:], b[4:20])
		m.mu.Lock()
		fn := m.probes[sid]
		m.mu.Unlock()
		if fn != nil {
			fn(from, append([]byte(nil), b...))
		}
	case len(b) >= 4 && b[0] == 'S' && b[1] == 'H' && b[2] == 'R':
		if b[3] == 'D' {
			if len(b) < 13 {
				return
			}
			ep := &Endpoint{Dst: from, Relay: true, Slot: b[12]}
			copy(ep.Sid[:], b[4:12])
			m.pushWG(b[13:], ep)
			return
		}
		m.relayReply(b, from)
	case len(b) >= 4 && b[0] >= 1 && b[0] <= 4 && b[1] == 0 && b[2] == 0 && b[3] == 0:
		m.pushWG(b, &Endpoint{Dst: from})
	}
}

func (m *MuxBind) pushWG(b []byte, ep *Endpoint) {
	cp := append([]byte(nil), b...)
	select {
	case m.wg <- rxPacket{cp, ep}:
	default: // dolu: düşür
	}
}

// Stun bir STUN sunucusuna sorup dış adresimizi öğrenir.
func (m *MuxBind) Stun(ctx context.Context, server netip.AddrPort) (netip.AddrPort, error) {
	tx := NewTxID()
	ch := make(chan netip.AddrPort, 1)
	m.mu.Lock()
	m.stunWait[tx] = ch
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.stunWait, tx)
		m.mu.Unlock()
	}()
	req := StunRequest(tx)
	t := time.NewTicker(400 * time.Millisecond)
	defer t.Stop()
	for {
		if err := m.SendRaw(server, req); err != nil {
			return netip.AddrPort{}, err
		}
		select {
		case a := <-ch:
			return a, nil
		case <-ctx.Done():
			return netip.AddrPort{}, ctx.Err()
		case <-t.C:
		}
	}
}

// OnProbe bir oturumun sondalarını dinler (fn nil = kaldır).
func (m *MuxBind) OnProbe(sid [16]byte, fn func(from netip.AddrPort, b []byte)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if fn == nil {
		delete(m.probes, sid)
		return
	}
	m.probes[sid] = fn
}

// SendRaw adres ailesine uygun soketten ham paket yollar.
func (m *MuxBind) SendRaw(to netip.AddrPort, b []byte) error {
	to = netip.AddrPortFrom(to.Addr().Unmap(), to.Port())
	m.mu.Lock()
	c := m.c4
	if to.Addr().Is6() {
		c = m.c6
	}
	m.mu.Unlock()
	if c == nil {
		return i18n.E("no socket")
	}
	_, err := c.WriteToUDPAddrPort(b, to)
	return err
}

// --- conn.Bind ---

func (m *MuxBind) Open(port uint16) ([]conn.ReceiveFunc, uint16, error) {
	p, err := m.Listen(port)
	if err != nil {
		return nil, 0, err
	}
	m.mu.Lock()
	if m.bindOpen {
		m.mu.Unlock()
		return nil, 0, conn.ErrBindAlreadyOpen
	}
	m.bindOpen = true
	done := make(chan struct{})
	m.bindDone = done
	m.mu.Unlock()
	fn := func(packets [][]byte, sizes []int, eps []conn.Endpoint) (int, error) {
		select {
		case p := <-m.wg:
			sizes[0] = copy(packets[0], p.b)
			eps[0] = p.ep
			return 1, nil
		case <-done:
			return 0, net.ErrClosed
		}
	}
	return []conn.ReceiveFunc{fn}, p, nil
}

// Close sadece WireGuard tarafını kapatır; soketler (STUN/sonda) açık kalır.
func (m *MuxBind) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.bindOpen {
		m.bindOpen = false
		close(m.bindDone)
	}
	return nil
}

func (m *MuxBind) SetMark(uint32) error { return nil }
func (m *MuxBind) BatchSize() int       { return 1 }

func (m *MuxBind) Send(bufs [][]byte, ep conn.Endpoint) error {
	e, ok := ep.(*Endpoint)
	if !ok {
		return conn.ErrWrongEndpointType
	}
	for _, b := range bufs {
		var err error
		if e.Relay {
			f := make([]byte, 0, 13+len(b))
			f = append(f, relayData...)
			f = append(f, e.Sid[:]...)
			f = append(f, e.Slot)
			f = append(f, b...)
			err = m.SendRaw(e.Dst, f)
		} else {
			err = m.SendRaw(e.Dst, b)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// ParseEndpoint "ip:port" ya da "relay:ip:port/sidhex/slot".
func (m *MuxBind) ParseEndpoint(s string) (conn.Endpoint, error) {
	if r, ok := strings.CutPrefix(s, "relay:"); ok {
		parts := strings.Split(r, "/")
		if len(parts) != 3 {
			return nil, i18n.E("bad relay endpoint")
		}
		a, err := netip.ParseAddrPort(parts[0])
		if err != nil {
			return nil, err
		}
		sid, err := hex.DecodeString(parts[1])
		if err != nil || len(sid) != 8 {
			return nil, i18n.E("bad relay sid")
		}
		slot, err := strconv.Atoi(parts[2])
		if err != nil || slot < 0 || slot > 255 {
			return nil, i18n.E("bad relay slot")
		}
		e := &Endpoint{Dst: a, Relay: true, Slot: byte(slot)}
		copy(e.Sid[:], sid)
		return e, nil
	}
	a, err := netip.ParseAddrPort(s)
	if err != nil {
		return nil, err
	}
	return &Endpoint{Dst: netip.AddrPortFrom(a.Addr().Unmap(), a.Port())}, nil
}
