// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package p2p

import (
	"context"
	"crypto/rand"
	"encoding/binary"

	"net/netip"
	"sync"
	"time"

	"saveharbor/internal/i18n"
)

// Path seçilen yol.
type Path struct {
	Kind string // "lan", "v6", "stun", "upnp"
	Addr netip.AddrPort
	RTT  time.Duration
}

// ErrNoDirect doğrudan yol bulunamadı (röle gerekir).
var ErrNoDirect = i18n.E("couldn't connect directly")

// PunchTimeout delik açma süresi.
var PunchTimeout = 6 * time.Second

var kindPrio = map[string]int{"lan": 0, "v6": 1, "stun": 2, "upnp": 3}

const (
	probePing = 0
	probePong = 1
)

func probePacket(sid [16]byte, typ byte, nonce uint64) []byte {
	b := make([]byte, 0, 29)
	b = append(b, probeMagic...)
	b = append(b, sid[:]...)
	b = append(b, typ)
	return binary.BigEndian.AppendUint64(b, nonce)
}

type prober struct {
	mu   sync.Mutex
	sent map[uint64]sentProbe
	got  chan Path
	seen chan netip.AddrPort // ping gönderen adresler (peer-reflexive aday)
}

type sentProbe struct {
	at   time.Time
	kind string
	to   netip.AddrPort // cevap sadece buradan kabul edilir
}

// ServeProbes oturum boyunca sondalara cevap verir (Punch bitince de; karşı taraf
// hâlâ deniyor olabilir). StopProbes ile kapatılır.
func (m *MuxBind) ServeProbes(sid [16]byte) *prober {
	p := &prober{sent: map[uint64]sentProbe{}, got: make(chan Path, 16), seen: make(chan netip.AddrPort, 16)}
	m.OnProbe(sid, func(from netip.AddrPort, b []byte) {
		if len(b) < 29 {
			return
		}
		nonce := binary.BigEndian.Uint64(b[21:29])
		switch b[20] {
		case probePing:
			_ = m.SendRaw(from, probePacket(sid, probePong, nonce))
			select {
			case p.seen <- from:
			default:
			}
		case probePong:
			p.mu.Lock()
			s, ok := p.sent[nonce]
			p.mu.Unlock()
			// Nonce telde açık: yoldan gören biri cevabı kendi adresinden yollayıp yolu
			// kendine çekemesin. Sondanın gittiği adresten gelmeyen cevap sayılmaz.
			if ok && unmapAP(from) == unmapAP(s.to) {
				select {
				case p.got <- Path{Kind: s.kind, Addr: from, RTT: time.Since(s.at)}:
				default:
				}
			}
		}
	})
	return p
}

// StopProbes sonda dinleyicisini kaldırır.
func (m *MuxBind) StopProbes(sid [16]byte) { m.OnProbe(sid, nil) }

// Punch bütün adaylara aynı anda sonda yollar ve en iyi yolu seçer.
func (m *MuxBind) Punch(ctx context.Context, sid [16]byte, remote []Candidate) (Path, error) {
	p := m.ServeProbes(sid)
	var targets []Candidate
	for _, c := range remote {
		if _, ok := kindPrio[c.Kind]; ok && c.Addr.IsValid() {
			if c.Addr.Addr().Is6() && !m.HasV6() {
				continue
			}
			targets = append(targets, c)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, PunchTimeout)
	defer cancel()
	send := func() {
		for _, c := range targets {
			var nb [8]byte
			_, _ = rand.Read(nb[:])
			n := binary.BigEndian.Uint64(nb[:])
			p.mu.Lock()
			p.sent[n] = sentProbe{time.Now(), c.Kind, c.Addr}
			p.mu.Unlock()
			_ = m.SendRaw(c.Addr, probePacket(sid, probePing, n))
		}
	}
	send()
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	start := time.Now()
	var best Path
	var settle <-chan time.Time
	for {
		select {
		case got := <-p.got:
			got.Kind = classify(got, targets)
			if !best.Addr.IsValid() || kindPrio[got.Kind] < kindPrio[best.Kind] ||
				(kindPrio[got.Kind] == kindPrio[best.Kind] && got.RTT < best.RTT) {
				best = got
			}
			if best.Kind == "lan" {
				return best, nil
			}
			if settle == nil {
				settle = time.After(300 * time.Millisecond) // daha iyi bir yol gelir mi
			}
		case from := <-p.seen:
			known := false
			for _, c := range targets {
				known = known || c.Addr == from
			}
			if !known && len(targets) < 32 {
				targets = append(targets, Candidate{Kind: classify(Path{Addr: from}, nil), Addr: from})
				send()
			}
		case <-settle:
			return best, nil
		case <-tick.C:
			if time.Since(start) > time.Second && time.Since(start)%(200*time.Millisecond) >= 50*time.Millisecond {
				continue // ilk saniyeden sonra 200 ms'de bir
			}
			send()
		case <-ctx.Done():
			if best.Addr.IsValid() {
				return best, nil
			}
			return Path{}, ErrNoDirect
		}
	}
}

// classify yolun türünü cevabın geldiği adrese göre belirler.
func classify(p Path, targets []Candidate) string {
	for _, c := range targets {
		if c.Addr == p.Addr {
			return c.Kind
		}
	}
	a := p.Addr.Addr()
	switch {
	case a.IsPrivate() || a.IsLinkLocalUnicast():
		return "lan"
	case a.Is6():
		return "v6"
	}
	return "stun"
}

func unmapAP(a netip.AddrPort) netip.AddrPort { return netip.AddrPortFrom(a.Addr().Unmap(), a.Port()) }
