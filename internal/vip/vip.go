// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

// Package vip SaveHarbor sanal IP'lerinin (10.77.a.b) hesaplanması; uygulama da servis de kullanır.
package vip

import (
	"fmt"
	"hash/fnv"
	"net/netip"
)

// Net sanal ağ.
var Net = netip.MustParsePrefix("10.77.0.0/16")

// ForUID kullanıcının kalıcı sanal IP'si (10.77.a.b). attempt çakışmada artırılır.
// 10.77.0.x ve 10.77.255.x ile .0/.255 sonlar kimseye verilmez.
func ForUID(uid string, attempt int) netip.Addr {
	for salt := 0; ; salt++ {
		h := fnv.New32a()
		fmt.Fprintf(h, "%s#%d#%d", uid, attempt, salt)
		v := h.Sum32()
		a, b := byte(v>>8), byte(v)
		if a == 0 || a == 255 || b == 0 || b == 255 {
			continue
		}
		return netip.AddrFrom4([4]byte{10, 77, a, b})
	}
}
