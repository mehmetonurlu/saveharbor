// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

// Package vnet, SaveHarbor sanal LAN'ının tünel motorudur: wireguard-go cihazı +
// p2p.MuxBind (tek UDP soketi) + lanfwd.TunWrap (LAN yayınları, yankı).
// Platformdan bağımsızdır; Windows'ta tun.Device Wintun, testlerde ChannelTUN.
package vnet

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"

	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/curve25519"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun"

	"saveharbor/internal/i18n"
	"saveharbor/internal/lanfwd"
	"saveharbor/internal/p2p"
	"saveharbor/internal/vip"
)

// MTU sanal kartın MTU'su (IPv6 + röle başlığına yer kalsın).
const MTU = 1380

// Key bir WireGuard anahtarı.
type Key [32]byte

func (k Key) Hex() string { return hex.EncodeToString(k[:]) }

// ParseKey hex ya da base64 değil, sadece hex (64 karakter).
func ParseKey(s string) (Key, error) {
	var k Key
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 32 {
		return k, i18n.E("bad key")
	}
	copy(k[:], b)
	return k, nil
}

// GenerateKey oturumluk anahtar çifti üretir (özel anahtar servisten çıkmaz).
func GenerateKey() (priv, pub Key) {
	_, _ = rand.Read(priv[:])
	priv[0] &= 248
	priv[31] = (priv[31] & 127) | 64
	p, _ := curve25519.X25519(priv[:], curve25519.Basepoint)
	copy(pub[:], p)
	return
}

// IPForUID kullanıcının kalıcı sanal IP'si (bkz. vip.ForUID).
func IPForUID(uid string, attempt int) netip.Addr { return vip.ForUID(uid, attempt) }

// PeerSpec bir eş.
type PeerSpec struct {
	Pub Key
	IP  netip.Addr
}

// PeerStat eş durumu.
type PeerStat struct {
	Pub           Key
	IP            netip.Addr
	Endpoint      string
	LastHandshake time.Time
	Rx, Tx        int64
}

// Engine bir sanal ağ cihazı.
type Engine struct {
	dev  *device.Device
	bind *p2p.MuxBind
	wrap *lanfwd.TunWrap
	self netip.Addr
	pub  Key

	mu    sync.Mutex
	peers map[Key]netip.Addr
}

// NewEngine cihazı kurar ve açar.
func NewEngine(t tun.Device, m *p2p.MuxBind, self netip.Addr, priv Key, logf func(string, ...any)) (*Engine, error) {
	if !lanfwd.VirtualNet.Contains(self) {
		return nil, i18n.E("virtual IP outside 10.77.0.0/16")
	}
	e := &Engine{bind: m, self: self, peers: map[Key]netip.Addr{}}
	p, _ := curve25519.X25519(priv[:], curve25519.Basepoint)
	copy(e.pub[:], p)
	e.wrap = lanfwd.NewTunWrap(t, self, e.peerIPs)
	lg := device.NewLogger(device.LogLevelSilent, "")
	if logf != nil {
		lg = &device.Logger{Verbosef: device.DiscardLogf, Errorf: logf}
	}
	e.dev = device.NewDevice(e.wrap, m, lg)
	if err := e.dev.IpcSet(fmt.Sprintf("private_key=%s\nlisten_port=%d\n", priv.Hex(), m.Port())); err != nil {
		e.dev.Close()
		return nil, err
	}
	if err := e.dev.Up(); err != nil {
		e.dev.Close()
		return nil, err
	}
	return e, nil
}

func (e *Engine) peerIPs() []netip.Addr {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]netip.Addr, 0, len(e.peers))
	for _, ip := range e.peers {
		out = append(out, ip)
	}
	return out
}

// Self kendi sanal IP'miz.
func (e *Engine) Self() netip.Addr { return e.self }

// AddPeer eş ekler (AllowedIPs = IP/32; sanal ağ dışı ya da kendimiz reddedilir).
func (e *Engine) AddPeer(p PeerSpec) error {
	if !lanfwd.VirtualNet.Contains(p.IP) || p.IP == e.self || p.IP == lanfwd.SubnetBcast {
		return i18n.E("invalid peer IP")
	}
	e.mu.Lock()
	for k, ip := range e.peers {
		if ip == p.IP && k != p.Pub {
			e.mu.Unlock()
			return i18n.E("this IP belongs to another peer")
		}
	}
	e.peers[p.Pub] = p.IP
	e.mu.Unlock()
	// keepalive burada açılmaz: uç yokken el sıkışma denenirse WireGuard 5 sn bekler
	return e.dev.IpcSet(fmt.Sprintf("public_key=%s\nreplace_allowed_ips=true\nallowed_ip=%s/32\n", p.Pub.Hex(), p.IP))
}

// SetEndpoint eşin ucunu ayarlar ("ip:port" ya da p2p röle ucu).
//
// İki taraf aynı anda el sıkışmaya başlarsa el sıkışmalar çakışır ve WireGuard
// ancak 5 sn sonra düzelir. Bu yüzden ilk bağlantıda sadece açık anahtarı küçük
// olan taraf ("başlatan") ucu hemen ayarlar; diğer taraf ucu, başlatanın el sıkışma
// paketinden kendiliğinden öğrenir (WireGuard dolaşımı). Yine de 3 sn içinde el
// sıkışma olmadıysa (ör. tek yönlü delik) ucu kendisi ayarlar. El sıkışma bir kez
// olduktan sonra (röle → doğrudan geçiş gibi) uç iki tarafta da hemen değişir.
func (e *Engine) SetEndpoint(pub Key, ep string) error {
	if strings.ContainsAny(ep, "\n=") {
		return i18n.E("bad endpoint")
	}
	set := fmt.Sprintf("public_key=%s\nupdate_only=true\nendpoint=%s\npersistent_keepalive_interval=15\n", pub.Hex(), ep)
	if bytes.Compare(e.pub[:], pub[:]) < 0 || e.handshaked(pub) {
		return e.dev.IpcSet(set)
	}
	if _, err := e.bind.ParseEndpoint(ep); err != nil {
		return err
	}
	time.AfterFunc(3*time.Second, func() {
		if !e.handshaked(pub) {
			_ = e.dev.IpcSet(set)
			return
		}
		_ = e.dev.IpcSet(fmt.Sprintf("public_key=%s\nupdate_only=true\npersistent_keepalive_interval=15\n", pub.Hex()))
	})
	return nil
}

func (e *Engine) handshaked(pub Key) bool {
	for _, st := range e.Stats() {
		if st.Pub == pub {
			return !st.LastHandshake.IsZero()
		}
	}
	return false
}

// RemovePeer eşi çıkarır.
func (e *Engine) RemovePeer(pub Key) {
	e.mu.Lock()
	delete(e.peers, pub)
	e.mu.Unlock()
	_ = e.dev.IpcSet(fmt.Sprintf("public_key=%s\nremove=true\n", pub.Hex()))
}

// Ping tünel içinden yankı (ms ölçümü).
func (e *Engine) Ping(ip netip.Addr, timeout time.Duration) (time.Duration, error) {
	return e.wrap.Echo(ip, timeout)
}

// Stats eşlerin durumu.
func (e *Engine) Stats() []PeerStat {
	s, err := e.dev.IpcGet()
	if err != nil {
		return nil
	}
	e.mu.Lock()
	ips := map[Key]netip.Addr{}
	for k, v := range e.peers {
		ips[k] = v
	}
	e.mu.Unlock()
	var out []PeerStat
	var cur *PeerStat
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		switch k {
		case "public_key":
			pk, err := ParseKey(v)
			if err != nil {
				cur = nil
				continue
			}
			out = append(out, PeerStat{Pub: pk, IP: ips[pk]})
			cur = &out[len(out)-1]
		case "endpoint":
			if cur != nil {
				cur.Endpoint = v
			}
		case "last_handshake_time_sec":
			if cur != nil {
				if n, _ := strconv.ParseInt(v, 10, 64); n > 0 {
					cur.LastHandshake = time.Unix(n, 0)
				}
			}
		case "rx_bytes":
			if cur != nil {
				cur.Rx, _ = strconv.ParseInt(v, 10, 64)
			}
		case "tx_bytes":
			if cur != nil {
				cur.Tx, _ = strconv.ParseInt(v, 10, 64)
			}
		}
	}
	return out
}

// Close cihazı kapatır (MuxBind soketleri açık kalır; sahibi kapatır).
func (e *Engine) Close() {
	e.dev.Close()
}
