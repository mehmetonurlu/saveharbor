// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package social

import (
	"net/netip"
	"testing"
	"time"
)

func befriend(t *testing.T, a, b *user, buid string, auid string) {
	t.Helper()
	if _, err := a.s.SendRequest(bg, buid); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "istek", func() bool { return len(b.s.View().Incoming) == 1 })
	if err := b.s.Accept(bg, auid); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "arkadaşlık", func() bool { return len(a.s.View().Friends) == 1 && len(b.s.View().Friends) == 1 })
}

func (u *user) coop() []CoopMsg {
	u.mu.Lock()
	defer u.mu.Unlock()
	var out []CoopMsg
	for _, n := range u.notices {
		if n.Kind == "coop" && n.Coop != nil {
			out = append(out, *n.Coop)
		}
	}
	return out
}

const sid1 = "0123456789abcdef0123456789abcdef"

func TestInviteRoundTrip(t *testing.T) {
	_, srv := newFake(t)
	a := newUser(t, srv, "alice", "Ayşe", "a@example.com")
	b := newUser(t, srv, "bob", "Burak", "b@example.com")
	befriend(t, a, b, "bob", "alice")

	// Oyun anahtarı ve LAN bilgisi duruma gider
	a.mu.Lock()
	a.game = Status{Game: "Divinity: Original Sin 2", Since: 1, GameKey: "divinity original sin 2", Lan: "1", Store: "gog"}
	a.mu.Unlock()
	a.s.Kick()
	waitFor(t, "oyun anahtarı", func() bool {
		f := b.s.View().Friends
		return len(f) == 1 && f[0].GameKey == "divinity original sin 2" && f[0].Lan == "1" && f[0].Store == "gog"
	})

	inv := Offer{State: "inv", Game: "divinity original sin 2", GameName: "Divinity: Original Sin 2", Pub: "ab12", IP: "10.77.1.2"}
	if err := a.s.SendCoop(bg, "bob", sid1, inv); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "B daveti görsün", func() bool {
		c := b.coop()
		return len(c) == 1 && c[0].Sid == sid1 && c[0].From == "alice" && c[0].Offer.State == "inv" && c[0].Offer.IP == "10.77.1.2" && c[0].Name == "Ayşe"
	})
	if !b.has("coop", "Ayşe seni Divinity: Original Sin 2 için") {
		t.Fatal("davet metni")
	}
	acc := Offer{State: "acc", Pub: "cd34", IP: "10.77.3.4", Cands: []string{"stun|203.0.113.2:47830", "lan|192.168.1.7:47830"}}
	if err := b.s.SendCoop(bg, "alice", sid1, acc); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "A kabulü ve adayları görsün", func() bool {
		c := a.coop()
		return len(c) == 1 && c[0].Offer.State == "acc" && len(c[0].Offer.Cands) == 2 && c[0].Offer.Cands[1] == "lan|192.168.1.7:47830"
	})
	if len(b.s.CoopInbox()) != 1 || len(a.s.CoopInbox()) != 1 {
		t.Fatal("gelen kutusu")
	}
}

func TestInviteToNonFriendRefused(t *testing.T) {
	_, srv := newFake(t)
	a := newUser(t, srv, "alice", "Ayşe", "a@example.com")
	newUser(t, srv, "bob", "Burak", "b@example.com")
	if err := a.s.SendCoop(bg, "bob", sid1, Offer{State: "inv"}); err == nil {
		t.Fatal("arkadaş olmayana davet gitti")
	}
	if err := a.s.SendCoop(bg, "bob", "../../pub", Offer{State: "inv"}); err == nil {
		t.Fatal("bozuk sid kabul edildi")
	}
}

// İnceleme odağı 4: eski davet.
func TestInviteExpires(t *testing.T) {
	m := CoopMsg{Offer: Offer{State: "inv", At: time.Now().Add(-121 * time.Second).UnixMilli()}}
	if !m.Expired(time.Now()) {
		t.Fatal("120 sn geçmiş davet süresi dolmamış sayıldı")
	}
	m.Offer.At = time.Now().Add(-30 * time.Second).UnixMilli()
	if m.Expired(time.Now()) {
		t.Fatal("taze davet")
	}
	m.Offer.State = "acc"
	m.Offer.At = 1
	if m.Expired(time.Now()) {
		t.Fatal("kabulün süresi dolmaz")
	}
}

func TestEndCleansCandidates(t *testing.T) {
	f, srv := newFake(t)
	a := newUser(t, srv, "alice", "Ayşe", "a@example.com")
	b := newUser(t, srv, "bob", "Burak", "b@example.com")
	befriend(t, a, b, "bob", "alice")
	a.s.SendCoop(bg, "bob", sid1, Offer{State: "inv", Pub: "ab", IP: "10.77.1.2", Cands: []string{"stun|1.2.3.4:5"}})
	if err := a.s.SendCoop(bg, "bob", sid1, Offer{State: "end", Pub: "ab", Cands: []string{"stun|1.2.3.4:5"}}); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	m, _ := f.tree.Get("u/bob/co/" + sid1 + "/alice").(map[string]any)
	f.mu.Unlock()
	if m["st"] != "end" || m["c"] != nil || m["k"] != nil {
		t.Fatalf("bitişte aday kaldı: %v", m)
	}
	waitFor(t, "B görsün", func() bool { return len(b.s.CoopInbox()) == 1 })
	if err := b.s.ForgetCoop(bg, sid1); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "silinsin", func() bool { return len(b.s.CoopInbox()) == 0 })
}

func TestClaimIPCollision(t *testing.T) {
	f, srv := newFake(t)
	a := newUser(t, srv, "alice", "Ayşe", "a@example.com")
	gen := func(attempt int) netip.Addr { return netip.AddrFrom4([4]byte{10, 77, 5, byte(10 + attempt)}) }
	f.mu.Lock()
	f.tree.Set("ipc/5-10", "someoneelse")
	f.mu.Unlock()
	ip, err := a.s.ClaimIP(bg, gen)
	if err != nil || ip.String() != "10.77.5.11" {
		t.Fatal(ip, err)
	}
	// ikinci çağrı aynı IP'yi döner (kalıcı)
	ip2, err := a.s.ClaimIP(bg, func(int) netip.Addr { return netip.MustParseAddr("10.77.9.9") })
	if err != nil || ip2 != ip {
		t.Fatal(ip2, err)
	}
	f.mu.Lock()
	owner := f.tree.Get("ipc/5-11")
	pubip := f.tree.Get("pub/alice/ip")
	f.mu.Unlock()
	if owner != "alice" || pubip != "10.77.5.11" {
		t.Fatal(owner, pubip)
	}
}

// Kurallar yayınlanmadıysa (k/l/m reddedilir) durum eski biçimle yine gider.
func TestStatusFallsBackWithoutNewRules(t *testing.T) {
	f, srv := newFake(t)
	a := newUser(t, srv, "alice", "Ayşe", "a@example.com")
	b := newUser(t, srv, "bob", "Burak", "b@example.com")
	befriend(t, a, b, "bob", "alice")
	f.mu.Lock()
	f.denyKeys = []string{"k", "l", "m"}
	f.mu.Unlock()
	a.mu.Lock()
	a.game = Status{Game: "Terraria", Since: 1, GameKey: "terraria", Lan: "1"}
	a.mu.Unlock()
	a.s.Kick()
	waitFor(t, "B oyunu yine görsün", func() bool {
		fr := b.s.View().Friends
		return len(fr) == 1 && fr[0].Game == "Terraria" && fr[0].GameKey == ""
	})
}

// 0.9.4: IP ile birlikte ipu/<uid> yazılır; eski sürümde alınmış IP'ye de ipu eklenir.
func TestClaimIPRecordsOwnership(t *testing.T) {
	f, srv := newFake(t)
	a := newUser(t, srv, "alice", "Ayşe", "a@example.com")
	ip, err := a.s.ClaimIP(bg, func(int) netip.Addr { return netip.MustParseAddr("10.77.3.4") })
	if err != nil || ip.String() != "10.77.3.4" {
		t.Fatal(ip, err)
	}
	f.mu.Lock()
	ipu := f.tree.Get("ipu/alice")
	f.mu.Unlock()
	if ipu != "3-4" {
		t.Fatal("ipu yazılmadı:", ipu)
	}
	// eski kullanıcı: ipc ve pub/ip var, ipu yok
	b := newUser(t, srv, "bob", "Burak", "b@example.com")
	f.mu.Lock()
	f.tree.Set("ipc/8-8", "bob")
	f.tree.Set("pub/bob/ip", "10.77.8.8")
	f.mu.Unlock()
	ip, err = b.s.ClaimIP(bg, func(int) netip.Addr { return netip.MustParseAddr("10.77.1.1") })
	if err != nil || ip.String() != "10.77.8.8" {
		t.Fatal(ip, err)
	}
	f.mu.Lock()
	ipu, other := f.tree.Get("ipu/bob"), f.tree.Get("ipc/1-1")
	f.mu.Unlock()
	if ipu != "8-8" || other != nil {
		t.Fatal("eski IP kaydedilmedi ya da yenisi alındı:", ipu, other)
	}
}
