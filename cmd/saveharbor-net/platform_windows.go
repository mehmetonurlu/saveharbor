// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

//go:build windows

package main

import (
	"net"
	"net/netip"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wireguard/tun"

	"saveharbor/internal/i18n"
	"saveharbor/internal/p2p"
)

// AdapterName sanal ağ kartının adı.
const AdapterName = "SaveHarbor"

// Sabit GUID: her açılışta aynı kart (Windows her seferinde "yeni ağ" sormasın).
var adapterGUID = windows.GUID{Data1: 0x5a4e4842, Data2: 0x7261, Data3: 0x626f, Data4: [8]byte{0x72, 0x4e, 0x65, 0x74, 0x08, 0x00, 0x00, 0x01}}

type platform struct {
	mu  sync.Mutex
	idx uint32
}

func newPlatform() *platform { return &platform{} }

func sysExe(name string) string {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		dir = `C:\Windows\System32`
	}
	return filepath.Join(dir, name)
}

// hidden pencere açmadan sistem aracı çalıştırır.
func hidden(name string, args ...string) error {
	c := exec.Command(sysExe(name), args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, err := c.CombinedOutput()
	if err != nil {
		logf("%s %v: %v %s", name, args, err, out)
	}
	return err
}

func (p *platform) CreateTUN(mtu int) (tun.Device, error) {
	d, err := tun.CreateTUNWithRequestedGUID(AdapterName, &adapterGUID, mtu)
	if err != nil {
		return nil, err
	}
	nt, ok := d.(*tun.NativeTun)
	if !ok {
		d.Close()
		return nil, i18n.E("unexpected adapter type")
	}
	idx, err := ifIndexForLUID(nt.LUID())
	if err != nil {
		d.Close()
		return nil, err
	}
	p.mu.Lock()
	p.idx = idx
	p.mu.Unlock()
	return d, nil
}

func (p *platform) index() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return strconv.Itoa(int(p.idx))
}

func (p *platform) Configure(self netip.Addr) error {
	idx := p.index()
	if !self.Is4() {
		return i18n.E("not IPv4")
	}
	if err := hidden("netsh.exe", "interface", "ipv4", "set", "address", "name="+idx, "source=static",
		"address="+self.String(), "mask=255.255.0.0", "gateway=none"); err != nil {
		return err
	}
	_ = hidden("netsh.exe", "interface", "ipv4", "set", "subinterface", idx, "mtu=1380", "store=active")
	// Windows yeni kartı "Ortak ağ" sayar; oyunların güvenlik duvarı izinleri çoğu zaman sadece
	// Özel ağda geçerli. Kart tanınana kadar birkaç kez dener.
	go func() {
		for i := 0; i < 6; i++ {
			time.Sleep(2 * time.Second)
			if hidden("WindowsPowerShell\\v1.0\\powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
				"Set-NetConnectionProfile -InterfaceIndex "+idx+" -NetworkCategory Private") == nil {
				return
			}
		}
	}()
	return nil
}

// SetActive: oturum varken metrik 1 → Windows 255.255.255.255 yayınlarını bu karttan yollar
// (oyunların LAN listesi). Oturum yokken 9000 → evdeki ağın yayınları etkilenmez.
func (p *platform) SetActive(active bool) error {
	p.mu.Lock()
	idx := p.idx
	p.mu.Unlock()
	if idx == 0 {
		return nil
	}
	m := "9000"
	if active {
		m = "1"
	}
	return hidden("netsh.exe", "interface", "ipv4", "set", "interface", strconv.Itoa(int(idx)), "metric="+m)
}

// RestoreMetric çökme sonrası kalmış bir SaveHarbor kartı varsa metriğini yükseltir.
func (p *platform) RestoreMetric() {
	if i, err := net.InterfaceByName(AdapterName); err == nil {
		_ = hidden("netsh.exe", "interface", "ipv4", "set", "interface", strconv.Itoa(i.Index), "metric=9000")
	}
}

// Conflict: başka bir kartta 10.77.0.0/16 adresi varsa (ev/iş ağı) o adres.
func (p *platform) Conflict() string {
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Name == AdapterName {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok {
				if ip, ok := netip.AddrFromSlice(n.IP); ok && p2p.VirtualNet.Contains(ip.Unmap()) {
					return ip.Unmap().String()
				}
			}
		}
	}
	return ""
}

func (p *platform) Gateway() netip.Addr      { return netip.Addr{} } // NAT-PMP yerine UPnP kullanılır
func (p *platform) LocalAddrs() []netip.Addr { return p2p.OSLocalAddrs() }

func ifIndexForLUID(luid uint64) (uint32, error) {
	size := uint32(15000)
	for i := 0; i < 3; i++ {
		buf := make([]byte, size)
		aa := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, windows.GAA_FLAG_SKIP_ANYCAST|windows.GAA_FLAG_SKIP_MULTICAST|windows.GAA_FLAG_SKIP_DNS_SERVER, 0, aa, &size)
		if err == windows.ERROR_BUFFER_OVERFLOW {
			continue
		}
		if err != nil {
			return 0, err
		}
		for a := aa; a != nil; a = a.Next {
			if a.Luid == luid {
				return a.IfIndex, nil
			}
		}
		return 0, i18n.E("virtual adapter not found")
	}
	return 0, i18n.E("couldn't get the adapter list")
}
