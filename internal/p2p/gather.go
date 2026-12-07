// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package p2p

import (
	"context"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"
)

// Candidate bir bağlantı adayı. Kind: "lan", "v6", "stun", "upnp", "relay".
type Candidate struct {
	Kind string
	Addr netip.AddrPort
}

// String "kind|addr" (Firebase'de böyle saklanır).
func (c Candidate) String() string { return c.Kind + "|" + c.Addr.String() }

// ParseCandidate "kind|addr" çözer.
func ParseCandidate(s string) (Candidate, bool) {
	k, a, ok := strings.Cut(s, "|")
	if !ok {
		return Candidate{}, false
	}
	ap, err := netip.ParseAddrPort(a)
	if err != nil || !ap.IsValid() || ap.Port() == 0 {
		return Candidate{}, false
	}
	switch k {
	case "lan", "v6", "stun", "upnp":
	default:
		return Candidate{}, false
	}
	return Candidate{Kind: k, Addr: ap}, true
}

// NATInfo bağlantı testi sonucu. Kind: "acik", "orta", "siki".
type NATInfo struct {
	Mapped     netip.AddrPort `json:"mapped"`
	Symmetric  bool           `json:"symmetric"`
	HasV6      bool           `json:"hasV6"`
	PortMapped bool           `json:"portMapped"`
	Kind       string         `json:"kind"`
}

// PortMapper modemde UDP port açar (UPnP / NAT-PMP).
type PortMapper interface {
	Map(ctx context.Context, port uint16, life time.Duration) (ext netip.AddrPort, release func(), err error)
}

// GatherConfig aday toplama ayarları.
type GatherConfig struct {
	Stun       []netip.AddrPort
	PortMapper PortMapper          // nil olabilir
	LocalAddrs func() []netip.Addr // nil ise işletim sisteminden
}

// VirtualNet SaveHarbor sanal ağı; aday olamaz.
var VirtualNet = netip.MustParsePrefix("10.77.0.0/16")

// OSLocalAddrs makinedeki IP adresleri.
func OSLocalAddrs() []netip.Addr {
	var out []netip.Addr
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok {
				if ip, ok := netip.AddrFromSlice(n.IP); ok {
					out = append(out, ip.Unmap())
				}
			}
		}
	}
	return out
}

// Gather adayları toplar ve NAT tipini ölçer. Release, açılan modem portunu kapatır.
func Gather(ctx context.Context, m *MuxBind, cfg GatherConfig) (cands []Candidate, info NATInfo, release func()) {
	release = func() {}
	port := m.Port()
	local := cfg.LocalAddrs
	if local == nil {
		local = OSLocalAddrs
	}
	localSet := map[netip.Addr]bool{}
	for _, a := range local() {
		a = a.Unmap()
		if a.IsLoopback() || a.IsLinkLocalUnicast() || a.IsMulticast() || a.IsUnspecified() || VirtualNet.Contains(a) {
			continue
		}
		localSet[a] = true
		if a.Is4() {
			cands = append(cands, Candidate{"lan", netip.AddrPortFrom(a, port)})
		} else if m.HasV6() || cfg.LocalAddrs != nil {
			if a.IsPrivate() { // ULA
				cands = append(cands, Candidate{"lan", netip.AddrPortFrom(a, port)})
			} else if a.IsGlobalUnicast() {
				cands = append(cands, Candidate{"v6", netip.AddrPortFrom(a, port)})
				info.HasV6 = true
			}
		}
	}

	// STUN: hepsine aynı anda sor
	sctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	var mu sync.Mutex
	var mapped []netip.AddrPort
	var wg sync.WaitGroup
	for _, s := range cfg.Stun {
		if !s.Addr().Unmap().Is4() {
			continue
		}
		wg.Add(1)
		go func(s netip.AddrPort) {
			defer wg.Done()
			if a, err := m.Stun(sctx, s); err == nil {
				mu.Lock()
				mapped = append(mapped, a)
				mu.Unlock()
			}
		}(s)
	}
	wg.Wait()
	cancel()
	if len(mapped) > 0 {
		info.Mapped = mapped[0]
		for _, a := range mapped[1:] {
			if a != mapped[0] {
				info.Symmetric = true
			}
		}
		if !localSet[mapped[0].Addr()] {
			cands = append(cands, Candidate{"stun", mapped[0]})
		}
	}

	if cfg.PortMapper != nil {
		pctx, pcancel := context.WithTimeout(ctx, 2500*time.Millisecond)
		ext, rel, err := cfg.PortMapper.Map(pctx, port, 2*time.Hour)
		pcancel()
		if err == nil && ext.IsValid() {
			info.PortMapped = true
			release = rel
			if ext != info.Mapped {
				cands = append(cands, Candidate{"upnp", ext})
			}
		}
	}

	switch {
	case info.PortMapped || (info.Mapped.IsValid() && localSet[info.Mapped.Addr()]):
		info.Kind = "acik"
	case info.Symmetric || !info.Mapped.IsValid():
		info.Kind = "siki"
	default:
		info.Kind = "orta"
	}
	return cands, info, release
}
