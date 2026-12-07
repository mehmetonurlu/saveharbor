// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package p2p

import (
	"net/netip"
	"testing"
)

// RFC 5769 2.2 — IPv4 örnek yanıtı.
var rfc5769v4 = []byte{
	0x01, 0x01, 0x00, 0x3c, 0x21, 0x12, 0xa4, 0x42, 0xb7, 0xe7, 0xa7, 0x01, 0xbc, 0x34, 0xd6, 0x86, 0xfa, 0x87, 0xdf, 0xae,
	0x80, 0x22, 0x00, 0x0b, 0x74, 0x65, 0x73, 0x74, 0x20, 0x76, 0x65, 0x63, 0x74, 0x6f, 0x72, 0x20,
	0x00, 0x20, 0x00, 0x08, 0x00, 0x01, 0xa1, 0x47, 0xe1, 0x12, 0xa6, 0x43,
	0x00, 0x08, 0x00, 0x14, 0x2b, 0x91, 0xf5, 0x99, 0xfd, 0x9e, 0x90, 0xc3, 0x8c, 0x74, 0x89, 0xf9, 0x2a, 0xf9, 0xba, 0x53, 0xf0, 0x6b, 0xe7, 0xd7,
	0x80, 0x28, 0x00, 0x04, 0xc0, 0x7d, 0x4c, 0x96,
}

func TestStunRoundTrip(t *testing.T) {
	tx, addr, ok := ParseStun(rfc5769v4)
	if !ok || addr != netip.MustParseAddrPort("192.0.2.1:32853") {
		t.Fatalf("got %v %v", addr, ok)
	}
	if tx[0] != 0xb7 || tx[11] != 0xae {
		t.Fatalf("tx %x", tx)
	}
	for _, bad := range [][]byte{nil, rfc5769v4[:19], rfc5769v4[:30], StunRequest(tx)} {
		if _, _, ok := ParseStun(bad); ok {
			t.Fatalf("bozuk paket kabul edildi: %x", bad)
		}
	}
	for _, a := range []string{"203.0.113.7:4000", "[2001:db8::1]:47830"} {
		ap := netip.MustParseAddrPort(a)
		tx2 := NewTxID()
		gtx, got, ok := ParseStun(StunResponse(tx2, ap))
		if !ok || got != ap || gtx != tx2 {
			t.Fatalf("%s: %v %v", a, got, ok)
		}
	}
	if rtx, ok := StunRequestTx(StunRequest(tx)); !ok || rtx != tx {
		t.Fatal("istek kimliği")
	}
}
