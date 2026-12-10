// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

// Package lanfwd, sanal LAN üzerinde oyunların LAN listesi için gönderdiği
// yayın (255.255.255.255, 10.77.255.255) ve çoklu yayın (224.0.0.0/4) UDP
// paketlerini her arkadaşa taşır.
//
// WireGuard paketi hedef adrese göre eşe yollar; yayın adresinin bir eşi yoktur.
// Bu yüzden gönderen tarafta yayın paketi her eş için tekil pakete çevrilir ve asıl
// hedef bir IP seçeneğine (deneysel seçenek 30, RFC 4727) yazılır; alan tarafta
// seçenek görülünce paket asıl hedefine geri çevrilir. Paket tünelden hiç çıkmadığı
// için seçenek internette görünmez.
package lanfwd

import (
	"encoding/binary"
	"net/netip"
)

const (
	optOrigDst  = 0x1E // deneysel seçenek 30, kopyalanmaz
	optLen      = 8
	protoUDP    = 17
	EchoPort    = 47822
	echoMagic   = "SHE1"
	echoReq     = 0
	echoResp    = 1
	echoPayload = 4 + 1 + 8
)

// VirtualNet sanal ağ ve onun yayın adresi.
var (
	VirtualNet  = netip.MustParsePrefix("10.77.0.0/16")
	SubnetBcast = netip.MustParseAddr("10.77.255.255")
	LimitBcast  = netip.MustParseAddr("255.255.255.255")
	mcast       = netip.MustParsePrefix("224.0.0.0/4")
	mcastLocal  = netip.MustParsePrefix("224.0.0.0/24") // mDNS/LLMNR vb. Windows gevezeliği
	ssdp        = netip.MustParseAddr("239.255.255.250")
)

// Windows'un kendi yayınları (oyun değil): NetBIOS, DHCP, mDNS, LLMNR, SSDP, WS-Discovery.
var noisyPorts = map[uint16]bool{137: true, 138: true, 67: true, 68: true, 5353: true, 5355: true, 1900: true, 3702: true}

const protoTCP = 6

// Arkadaşlar oyun için bağlanır; Windows'un kendi hizmetlerine değil. Sanal kart "Özel ağ"
// olduğu için (oyunların güvenlik duvarı izinleri orada geçerli) bu hizmetler güvenlik
// duvarında açık olabilir: tünelden gelen paket hiç Windows'a verilmez.
var (
	// RPC, NetBIOS oturumu, SMB (dosya paylaşımı), uzak masaüstü, WSD, WinRM.
	// 1.1.0: oyunların kullanmadığı başka hizmetler de: FTP, SSH, Telnet, yazıcı (LPD, IPP, 9100),
	// UPnP aygıt sunucusu, Hyper-V konsolu, CDP, Windows Update dağıtımı (Teslim İyileştirme),
	// Media Player paylaşımı, VNC ve yaygın veritabanları (MSSQL, MySQL, PostgreSQL, Redis, MongoDB).
	// Hepsi Windows'un dinamik port aralığının (49152+) altında: bir oyunun bağlantısına verilen
	// cevaplarla çakışmaz.
	blockedTCP = map[uint16]bool{135: true, 139: true, 445: true, 3389: true, 5357: true, 5358: true, 5985: true, 5986: true,
		21: true, 22: true, 23: true, 515: true, 631: true, 9100: true, 2869: true, 2179: true, 5040: true, 7680: true, 10243: true,
		5800: true, 5900: true, 1433: true, 3306: true, 5432: true, 6379: true, 27017: true}
	// NetBIOS ad/datagram, uzak masaüstü (UDP), SSDP, WS-Discovery, mDNS, LLMNR.
	blockedUDP = map[uint16]bool{137: true, 138: true, 3389: true, 1900: true, 3702: true, 5353: true, 5355: true}
)

// Blocked eşten gelen paket Windows hizmetlerinden birine mi gidiyor (düşürülür).
// Bozuk IPv4 paketleri ve ilk parçası olmayan TCP parçaları da düşürülür (port okunamaz).
func Blocked(b []byte) bool {
	if len(b) == 0 || b[0]>>4 != 4 {
		return false // IPv6: WireGuard eşlere sadece 10.77.x.y/32 izin verir, zaten geçmez
	}
	h, ok := parse4(b)
	if !ok {
		return true
	}
	if h.proto != protoTCP && h.proto != protoUDP {
		return false
	}
	if binary.BigEndian.Uint16(b[6:])&0x1FFF != 0 { // devam parçası: port bilgisi yok
		return h.proto == protoTCP // TCP parçalanmaz; UDP'de büyük oyun paketleri parçalanabilir
	}
	tot := int(binary.BigEndian.Uint16(b[2:]))
	if tot < h.ihl+4 {
		return true
	}
	dp := binary.BigEndian.Uint16(b[h.ihl+2:])
	if h.proto == protoTCP {
		return blockedTCP[dp]
	}
	return blockedUDP[dp]
}

type ipv4 struct {
	ihl      int
	proto    byte
	src, dst netip.Addr
}

func parse4(b []byte) (ipv4, bool) {
	if len(b) < 20 || b[0]>>4 != 4 {
		return ipv4{}, false
	}
	ihl := int(b[0]&0x0F) * 4
	tot := int(binary.BigEndian.Uint16(b[2:]))
	if ihl < 20 || tot < ihl || tot > len(b) {
		return ipv4{}, false
	}
	return ipv4{ihl: ihl, proto: b[9], src: netip.AddrFrom4([4]byte(b[12:16])), dst: netip.AddrFrom4([4]byte(b[16:20]))}, true
}

func csum(b []byte, init uint32) uint16 {
	s := init
	for len(b) >= 2 {
		s += uint32(binary.BigEndian.Uint16(b))
		b = b[2:]
	}
	if len(b) == 1 {
		s += uint32(b[0]) << 8
	}
	for s>>16 != 0 {
		s = s&0xFFFF + s>>16
	}
	return ^uint16(s)
}

// fixChecksums IP başlığı ve (UDP ise) UDP sağlama toplamını yeniden hesaplar.
func fixChecksums(b []byte) {
	h, ok := parse4(b)
	if !ok {
		return
	}
	b[10], b[11] = 0, 0
	binary.BigEndian.PutUint16(b[10:], csum(b[:h.ihl], 0))
	tot := int(binary.BigEndian.Uint16(b[2:]))
	if h.proto != protoUDP || tot < h.ihl+8 {
		return
	}
	u := b[h.ihl:tot]
	u[6], u[7] = 0, 0
	var ps uint32
	for i := 12; i < 20; i += 2 {
		ps += uint32(binary.BigEndian.Uint16(b[i:]))
	}
	ps += protoUDP + uint32(len(u))
	c := csum(u, ps)
	if c == 0 {
		c = 0xFFFF
	}
	binary.BigEndian.PutUint16(u[6:], c)
}

func udpPorts(b []byte, h ipv4) (sp, dp uint16, payload []byte, ok bool) {
	tot := int(binary.BigEndian.Uint16(b[2:]))
	if h.proto != protoUDP || tot < h.ihl+8 {
		return 0, 0, nil, false
	}
	u := b[h.ihl:tot]
	return binary.BigEndian.Uint16(u), binary.BigEndian.Uint16(u[2:]), u[8:], true
}

// IsFanout paket arkadaşlara dağıtılacak bir LAN yayını mı (sadece bizden çıkan UDP).
func IsFanout(b []byte, self netip.Addr) bool {
	h, ok := parse4(b)
	if !ok || h.src != self || h.proto != protoUDP {
		return false
	}
	_, dp, _, ok := udpPorts(b, h)
	if !ok || noisyPorts[dp] {
		return false
	}
	switch {
	case h.dst == LimitBcast || h.dst == SubnetBcast:
		return true
	case mcast.Contains(h.dst) && !mcastLocal.Contains(h.dst) && h.dst != ssdp:
		return true
	}
	return false
}

// AddOrigDst paketi peer'e tekil yapar, asıl hedefi IP seçeneğine yazar (yeni dilim).
func AddOrigDst(b []byte, peer netip.Addr) []byte {
	h, ok := parse4(b)
	if !ok || h.ihl+optLen > 60 {
		return nil
	}
	tot := int(binary.BigEndian.Uint16(b[2:]))
	out := make([]byte, 0, tot+optLen)
	out = append(out, b[:h.ihl]...)
	d := h.dst.As4()
	out = append(out, optOrigDst, optLen, 0, 0, d[0], d[1], d[2], d[3])
	out = append(out, b[h.ihl:tot]...)
	out[0] = 0x40 | byte((h.ihl+optLen)/4)
	binary.BigEndian.PutUint16(out[2:], uint16(tot+optLen))
	p := peer.As4()
	copy(out[16:20], p[:])
	fixChecksums(out)
	return out
}

// StripOrigDst işaretli paketi asıl yayın/çoklu yayın hedefine geri çevirir.
func StripOrigDst(b []byte) ([]byte, bool) {
	h, ok := parse4(b)
	if !ok || h.ihl < 20+optLen || b[20] != optOrigDst || b[21] != optLen {
		return b, false
	}
	orig := netip.AddrFrom4([4]byte(b[24:28]))
	if !(orig == LimitBcast || orig == SubnetBcast || mcast.Contains(orig)) || !VirtualNet.Contains(h.src) {
		return nil, true // işaretli ama hedef yayın değil: düşür
	}
	tot := int(binary.BigEndian.Uint16(b[2:]))
	out := make([]byte, 0, tot-optLen)
	out = append(out, b[:20]...)
	out = append(out, b[20+optLen:tot]...)
	out[0] = 0x40 | byte((h.ihl-optLen)/4)
	binary.BigEndian.PutUint16(out[2:], uint16(tot-optLen))
	o := orig.As4()
	copy(out[16:20], o[:])
	fixChecksums(out)
	return out, true
}

// BuildUDP basit bir IPv4/UDP paketi kurar (yankı ve testler).
func BuildUDP(src, dst netip.Addr, sp, dp uint16, payload []byte) []byte {
	b := make([]byte, 28+len(payload))
	b[0] = 0x45
	binary.BigEndian.PutUint16(b[2:], uint16(len(b)))
	b[8] = 64
	b[9] = protoUDP
	s, d := src.As4(), dst.As4()
	copy(b[12:], s[:])
	copy(b[16:], d[:])
	binary.BigEndian.PutUint16(b[20:], sp)
	binary.BigEndian.PutUint16(b[22:], dp)
	binary.BigEndian.PutUint16(b[24:], uint16(8+len(payload)))
	copy(b[28:], payload)
	fixChecksums(b)
	return b
}
