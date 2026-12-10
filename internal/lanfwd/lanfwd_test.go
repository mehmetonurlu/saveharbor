// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package lanfwd

import (
	"encoding/binary"
	"net/netip"
	"testing"
	"time"

	"golang.zx2c4.com/wireguard/tun/tuntest"
)

var (
	self  = netip.MustParseAddr("10.77.1.2")
	peerA = netip.MustParseAddr("10.77.3.4")
	peerB = netip.MustParseAddr("10.77.5.6")
)

func validChecksums(t *testing.T, b []byte) {
	t.Helper()
	h, ok := parse4(b)
	if !ok {
		t.Fatal("IPv4 değil")
	}
	if csum(b[:h.ihl], 0) != 0 {
		t.Fatal("IP sağlama hatalı")
	}
	tot := int(binary.BigEndian.Uint16(b[2:]))
	u := b[h.ihl:tot]
	var ps uint32
	for i := 12; i < 20; i += 2 {
		ps += uint32(binary.BigEndian.Uint16(b[i:]))
	}
	ps += protoUDP + uint32(len(u))
	if csum(u, ps) != 0 {
		t.Fatal("UDP sağlama hatalı")
	}
}

func newWrap(t *testing.T) (*tuntest.ChannelTUN, *TunWrap) {
	ct := tuntest.NewChannelTUN()
	w := NewTunWrap(ct.TUN(), self, func() []netip.Addr { return []netip.Addr{peerA, peerB} })
	t.Cleanup(func() { w.Close() })
	return ct, w
}

func readN(t *testing.T, w *TunWrap, n int) [][]byte {
	t.Helper()
	var out [][]byte
	for i := 0; i < n; i++ {
		done := make(chan []byte, 1)
		go func() {
			b := [][]byte{make([]byte, 2000)}
			s := []int{0}
			if _, err := w.Read(b, s, 0); err == nil {
				done <- b[0][:s[0]]
			}
		}()
		select {
		case b := <-done:
			out = append(out, b)
		case <-time.After(time.Second):
			t.Fatalf("%d. paket gelmedi", i)
		}
	}
	return out
}

func testFanout(t *testing.T, dst string, port uint16) {
	ct, w := newWrap(t)
	orig := BuildUDP(self, netip.MustParseAddr(dst), 51000, port, []byte("DOS2 LAN?"))
	ct.Outbound <- orig
	got := readN(t, w, 2)
	for i, want := range []netip.Addr{peerA, peerB} {
		h, _ := parse4(got[i])
		if h.dst != want || got[i][20] != optOrigDst {
			t.Fatalf("%d: hedef %v", i, h.dst)
		}
		validChecksums(t, got[i])
		// alıcı tarafta geri çevir
		r, marked := StripOrigDst(got[i])
		if !marked || string(r) != string(orig) {
			t.Fatalf("geri çevrilen paket aslıyla aynı değil\n%x\n%x", r, orig)
		}
		validChecksums(t, r)
	}
}

func TestBroadcastFanout(t *testing.T) { testFanout(t, "255.255.255.255", 23243) }
func TestSubnetBroadcast(t *testing.T) { testFanout(t, "10.77.255.255", 23243) }

// Minecraft Java "LAN'a aç".
func TestMulticastFanout(t *testing.T) { testFanout(t, "224.0.2.60", 4445) }

func TestMarkedRestoredThroughWrite(t *testing.T) {
	ct, w := newWrap(t)
	orig := BuildUDP(peerA, LimitBcast, 51000, 23243, []byte("merhaba"))
	marked := AddOrigDst(orig, self)
	go w.Write([][]byte{marked}, 0)
	select {
	case got := <-ct.Inbound:
		if string(got) != string(orig) {
			t.Fatal("yayına geri çevrilmedi")
		}
	case <-time.After(time.Second):
		t.Fatal("Windows'a ulaşmadı")
	}
}

func TestUnicastUntouched(t *testing.T) {
	ct, w := newWrap(t)
	u := BuildUDP(self, peerA, 1, 2, []byte("x"))
	ct.Outbound <- u
	if got := readN(t, w, 1)[0]; string(got) != string(u) {
		t.Fatal("tekil paket değişti")
	}
	// gürültü (NetBIOS) dağıtılmaz, olduğu gibi geçer (WireGuard eşsiz diye düşürür)
	nb := BuildUDP(self, SubnetBcast, 137, 137, []byte("nb"))
	if IsFanout(nb, self) {
		t.Fatal("NetBIOS dağıtıldı")
	}
	// başkasının kaynağıyla yayın dağıtılmaz
	if IsFanout(BuildUDP(peerA, LimitBcast, 1, 2, nil), self) {
		t.Fatal("yabancı kaynak dağıtıldı")
	}
}

func TestStripRejectsNonBroadcastMark(t *testing.T) {
	evil := AddOrigDst(BuildUDP(peerA, netip.MustParseAddr("8.8.8.8"), 1, 2, nil), self)
	if r, marked := StripOrigDst(evil); !marked || r != nil {
		t.Fatal("yayın olmayan hedef geri çevrildi")
	}
}

func TestEchoAnsweredInternally(t *testing.T) {
	ctA, wA := newWrap(t)
	_ = ctA
	ctB := tuntest.NewChannelTUN()
	wB := NewTunWrap(ctB.TUN(), peerA, func() []netip.Addr { return []netip.Addr{self} })
	defer wB.Close()
	// A → B ve B → A arasında "tünel": birinin Read'i diğerinin Write'ı
	pipe := func(from, to *TunWrap) {
		for {
			b := [][]byte{make([]byte, 2000)}
			s := []int{0}
			if _, err := from.Read(b, s, 0); err != nil {
				return
			}
			to.Write([][]byte{b[0][:s[0]]}, 0)
		}
	}
	go pipe(wA, wB)
	go pipe(wB, wA)
	d, err := wA.Echo(peerA, time.Second)
	if err != nil || d <= 0 {
		t.Fatal(d, err)
	}
	select {
	case <-ctB.Inbound:
		t.Fatal("yankı Windows'a ulaştı")
	default:
	}
}

// buildTCP sadece port alanları olan basit bir IPv4/TCP paketi (sağlama önemsiz).
func buildTCP(src, dst netip.Addr, sp, dp uint16) []byte {
	b := make([]byte, 40)
	b[0] = 0x45
	binary.BigEndian.PutUint16(b[2:], 40)
	b[8] = 64
	b[9] = protoTCP
	s, d := src.As4(), dst.As4()
	copy(b[12:], s[:])
	copy(b[16:], d[:])
	binary.BigEndian.PutUint16(b[20:], sp)
	binary.BigEndian.PutUint16(b[22:], dp)
	b[32] = 0x50
	return b
}

func TestBlockedWindowsServices(t *testing.T) {
	for _, p := range []uint16{135, 139, 445, 3389, 5985} {
		if !Blocked(buildTCP(peerA, self, 50000, p)) {
			t.Fatalf("TCP %d engellenmedi", p)
		}
	}
	for _, p := range []uint16{137, 138, 5355} {
		if !Blocked(BuildUDP(peerA, self, 50000, p, []byte("x"))) {
			t.Fatalf("UDP %d engellenmedi", p)
		}
	}
	// oyunlar ve cevaplar geçer
	if Blocked(buildTCP(peerA, self, 50000, 25565)) || Blocked(BuildUDP(peerA, self, 50000, 7777, []byte("x"))) {
		t.Fatal("oyun portu engellendi")
	}
	// 1.1.0: oyunların kullanmadığı hizmetler de kapalı, bilinen LAN oyunlarının portları açık
	// (Minecraft, Terraria, Source/L4D2, Stardew, Divinity/BG3, Payday, Bedrock).
	for _, p := range []uint16{22, 3306, 5900, 7680, 9100} {
		if !Blocked(buildTCP(peerA, self, 50000, p)) {
			t.Fatalf("TCP %d should be blocked", p)
		}
	}
	for _, p := range []uint16{25565, 7777, 27015, 27016, 24642, 23253, 9899, 19132, 49200, 50000, 60000} {
		if Blocked(buildTCP(peerA, self, 50000, p)) || Blocked(BuildUDP(peerA, self, 50000, p, []byte("x"))) {
			t.Fatalf("game port %d blocked", p)
		}
	}
	if Blocked(buildTCP(peerA, self, 445, 50000)) {
		t.Fatal("bizim başlattığımız bağlantının cevabı engellendi")
	}
	// TCP devam parçası (port okunamaz) düşer, UDP devam parçası (büyük oyun paketi) geçer
	tf := buildTCP(peerA, self, 50000, 25565)
	binary.BigEndian.PutUint16(tf[6:], 1)
	uf := BuildUDP(peerA, self, 50000, 7777, make([]byte, 64))
	binary.BigEndian.PutUint16(uf[6:], 1)
	if !Blocked(tf) || Blocked(uf) {
		t.Fatal("parça kuralı yanlış")
	}
	if !Blocked([]byte{0x45, 0, 0}) {
		t.Fatal("bozuk paket geçti")
	}
}

func TestWriteDropsBlocked(t *testing.T) {
	ct, w := newWrap(t)
	// işaretli yayın da olsa NetBIOS Windows'a verilmez
	nb := AddOrigDst(BuildUDP(peerA, SubnetBcast, 137, 137, []byte("nb")), self)
	go w.Write([][]byte{buildTCP(peerA, self, 50000, 445), nb}, 0)
	game := BuildUDP(peerA, self, 50000, 7777, []byte("oyun"))
	go w.Write([][]byte{game}, 0)
	select {
	case got := <-ct.Inbound:
		if string(got) != string(game) {
			t.Fatalf("engellenmesi gereken paket Windows'a ulaştı: %x", got)
		}
	case <-time.After(time.Second):
		t.Fatal("oyun paketi ulaşmadı")
	}
	select {
	case got := <-ct.Inbound:
		t.Fatalf("fazladan paket: %x", got)
	case <-time.After(100 * time.Millisecond):
	}
}
