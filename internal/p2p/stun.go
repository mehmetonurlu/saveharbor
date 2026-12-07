// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

// Package p2p, SaveHarbor "Birlikte Oyna" için NAT delme katmanıdır: STUN, tek UDP
// soketi üzerinde paket ayırma (STUN + sonda + röle + WireGuard), aday toplama,
// delik açma ve röle istemcisi. Saf Go; Linux'ta test edilir.
package p2p

import (
	"crypto/rand"
	"encoding/binary"
	"net/netip"
)

const stunMagic = 0x2112A442

// NewTxID rastgele bir STUN işlem kimliği üretir.
func NewTxID() (tx [12]byte) {
	_, _ = rand.Read(tx[:])
	return
}

// StunRequest, RFC 5389 Binding isteği (özniteliksiz).
func StunRequest(tx [12]byte) []byte {
	b := make([]byte, 20)
	binary.BigEndian.PutUint16(b[0:], 0x0001)
	binary.BigEndian.PutUint16(b[2:], 0)
	binary.BigEndian.PutUint32(b[4:], stunMagic)
	copy(b[8:], tx[:])
	return b
}

// IsStun paketin bir STUN mesajı olup olmadığını söyler.
func IsStun(b []byte) bool {
	return len(b) >= 20 && b[0]&0xC0 == 0 && binary.BigEndian.Uint32(b[4:]) == stunMagic &&
		int(binary.BigEndian.Uint16(b[2:]))+20 <= len(b)
}

// ParseStun bir Binding başarı yanıtından işlem kimliğini ve dış adresi çıkarır.
func ParseStun(b []byte) (tx [12]byte, addr netip.AddrPort, ok bool) {
	if !IsStun(b) || binary.BigEndian.Uint16(b[0:]) != 0x0101 {
		return tx, addr, false
	}
	copy(tx[:], b[8:20])
	n := int(binary.BigEndian.Uint16(b[2:]))
	attrs := b[20 : 20+n]
	var plain netip.AddrPort
	for len(attrs) >= 4 {
		t := binary.BigEndian.Uint16(attrs[0:])
		l := int(binary.BigEndian.Uint16(attrs[2:]))
		if 4+l > len(attrs) {
			break
		}
		v := attrs[4 : 4+l]
		switch t {
		case 0x0020: // XOR-MAPPED-ADDRESS
			if a, ok2 := parseAddrAttr(v, true, b[4:20]); ok2 {
				return tx, a, true
			}
		case 0x0001: // MAPPED-ADDRESS
			if a, ok2 := parseAddrAttr(v, false, nil); ok2 {
				plain = a
			}
		}
		adv := 4 + l
		if adv%4 != 0 {
			adv += 4 - adv%4
		}
		if adv > len(attrs) {
			break
		}
		attrs = attrs[adv:]
	}
	if plain.IsValid() {
		return tx, plain, true
	}
	return tx, addr, false
}

func parseAddrAttr(v []byte, xor bool, cookieTx []byte) (netip.AddrPort, bool) {
	if len(v) < 8 {
		return netip.AddrPort{}, false
	}
	port := binary.BigEndian.Uint16(v[2:])
	if xor {
		port ^= uint16(stunMagic >> 16)
	}
	switch v[1] {
	case 1:
		var ip [4]byte
		copy(ip[:], v[4:8])
		if xor {
			for i := range ip {
				ip[i] ^= cookieTx[i]
			}
		}
		return netip.AddrPortFrom(netip.AddrFrom4(ip), port), true
	case 2:
		if len(v) < 20 {
			return netip.AddrPort{}, false
		}
		var ip [16]byte
		copy(ip[:], v[4:20])
		if xor {
			for i := range ip {
				ip[i] ^= cookieTx[i]
			}
		}
		return netip.AddrPortFrom(netip.AddrFrom16(ip), port), true
	}
	return netip.AddrPort{}, false
}

// StunResponse, verilen işlem için XOR-MAPPED-ADDRESS içeren yanıt üretir
// (röle sunucusu ve testler kullanır).
func StunResponse(tx [12]byte, addr netip.AddrPort) []byte {
	ip := addr.Addr().Unmap()
	alen := 8
	fam := byte(1)
	if ip.Is6() {
		alen = 20
		fam = 2
	}
	b := make([]byte, 20+4+alen)
	binary.BigEndian.PutUint16(b[0:], 0x0101)
	binary.BigEndian.PutUint16(b[2:], uint16(4+alen))
	binary.BigEndian.PutUint32(b[4:], stunMagic)
	copy(b[8:], tx[:])
	a := b[20:]
	binary.BigEndian.PutUint16(a[0:], 0x0020)
	binary.BigEndian.PutUint16(a[2:], uint16(alen))
	a[5] = fam
	binary.BigEndian.PutUint16(a[6:], addr.Port()^uint16(stunMagic>>16))
	raw := ip.AsSlice()
	for i := range raw {
		a[8+i] = raw[i] ^ b[4+i]
	}
	return b
}

// StunRequestTx, gelen bir Binding isteğinin işlem kimliğini verir.
func StunRequestTx(b []byte) (tx [12]byte, ok bool) {
	if !IsStun(b) || binary.BigEndian.Uint16(b[0:]) != 0x0001 {
		return tx, false
	}
	copy(tx[:], b[8:20])
	return tx, true
}
