// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package relaysrv

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/netip"
	"sync"
	"testing"
	"time"

	"golang.zx2c4.com/wireguard/conn"

	"saveharbor/internal/p2p"
	"saveharbor/internal/p2p/memnet"
)

const proj = "plucky-tract-516617-i2"

var testKey, _ = rsa.GenerateKey(rand.Reader, 2048)

func jwt(t *testing.T, kid string, key *rsa.PrivateKey, claims map[string]any) string {
	h, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": kid, "typ": "JWT"})
	p, _ := json.Marshal(claims)
	enc := base64.RawURLEncoding.EncodeToString
	si := enc(h) + "." + enc(p)
	sum := sha256.Sum256([]byte(si))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return si + "." + enc(sig)
}

func verifier() *FirebaseVerifier {
	return &FirebaseVerifier{ProjectID: proj, Keys: func() (map[string]*rsa.PublicKey, error) {
		return map[string]*rsa.PublicKey{"k1": &testKey.PublicKey}, nil
	}}
}

func claims(uid string, exp time.Time) map[string]any {
	return map[string]any{"iss": "https://securetoken.google.com/" + proj, "aud": proj, "sub": uid,
		"exp": exp.Unix(), "iat": time.Now().Unix() - 10}
}

func TestFirebaseVerifier(t *testing.T) {
	v := verifier()
	good := jwt(t, "k1", testKey, claims("uidA", time.Now().Add(time.Hour)))
	if uid, err := v.Verify(good); err != nil || uid != "uidA" {
		t.Fatal(uid, err)
	}
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	bad := map[string]string{
		"imza":  jwt(t, "k1", other, claims("uidA", time.Now().Add(time.Hour))),
		"süre":  jwt(t, "k1", testKey, claims("uidA", time.Now().Add(-time.Minute))),
		"kid":   jwt(t, "k2", testKey, claims("uidA", time.Now().Add(time.Hour))),
		"bozuk": "a.b.c",
		"boş":   "",
	}
	c := claims("uidA", time.Now().Add(time.Hour))
	c["aud"] = "baska-proje"
	bad["aud"] = jwt(t, "k1", testKey, c)
	for name, tok := range bad {
		if _, err := v.Verify(tok); err == nil {
			t.Fatal("kabul edildi:", name)
		}
	}
}

func TestTicket(t *testing.T) {
	sec := []byte("0123456789abcdef0123456789abcdef")
	now := time.Now()
	tk := MakeTicket(sec, "uidA", now.Add(time.Hour))
	if uid, ok := CheckTicket(sec, tk, now); !ok || uid != "uidA" {
		t.Fatal(uid)
	}
	if _, ok := CheckTicket(sec, tk, now.Add(2*time.Hour)); ok {
		t.Fatal("süresi geçmiş bilet")
	}
	tk[3] ^= 1
	if _, ok := CheckTicket(sec, tk, now); ok {
		t.Fatal("değiştirilmiş bilet")
	}
	if _, ok := CheckTicket([]byte("baska"), MakeTicket(sec, "u", now.Add(time.Hour)), now); ok {
		t.Fatal("başka sır")
	}
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time      { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) add(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

var relayPriv, relayPub = func() (p2p.RelayKey, p2p.RelayKey) {
	priv, pub, err := p2p.GenerateRelayKey()
	if err != nil {
		panic(err)
	}
	return priv, pub
}()

type env struct {
	n     *memnet.Net
	srv   *Server
	relay netip.AddrPort
	clk   *clock
}

func newEnv(t *testing.T) *env {
	n := memnet.New()
	clk := &clock{t: time.Now()}
	cfg := DefaultConfig([]byte("0123456789abcdef0123456789abcdef"), relayPriv, verifier())
	cfg.Now = clk.now
	cfg.JanitorEvery = 0
	srv := NewServer(cfg)
	pc, _ := n.Listen(netip.MustParseAddrPort("198.51.100.50:47840"))
	go srv.Serve(pc)
	t.Cleanup(func() { pc.Close() })
	return &env{n, srv, pc.LocalAddrPort(), clk}
}

func (e *env) client(t *testing.T, ip string) *p2p.MuxBind {
	m := p2p.NewMuxBind(func(network string, port uint16) (p2p.PacketConn, error) {
		if network == "udp6" {
			return nil, errors.New("v6 yok")
		}
		return e.n.Listen(netip.AddrPortFrom(netip.MustParseAddr(ip), port))
	})
	m.Listen(47830)
	t.Cleanup(m.Shutdown)
	return m
}

func ctx(t *testing.T) context.Context {
	c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	t.Cleanup(cancel)
	return c
}

func TestRelayRejectsBadToken(t *testing.T) {
	e := newEnv(t)
	a := e.client(t, "203.0.113.1")
	_, err := a.RelayAlloc(ctx(t), e.relay, relayPub, "a.b.c")
	var re *p2p.RelayError
	if !errors.As(err, &re) || re.Code != p2p.RelayErrToken {
		t.Fatal(err)
	}
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	if _, err := a.RelayAlloc(ctx(t), e.relay, relayPub, jwt(t, "k1", other, claims("x", time.Now().Add(time.Hour)))); err == nil {
		t.Fatal("yanlış imza kabul edildi")
	}
	var sid [8]byte
	if _, _, err := a.RelayBind(ctx(t), e.relay, []byte("sahte-anahtar-sahte-anahtar-xxxxsahte-bilet-sahte-bilet-xxxxx"), sid); err == nil {
		t.Fatal("sahte bilet kabul edildi")
	}
}

func joinBoth(t *testing.T, e *env) (*p2p.MuxBind, *p2p.MuxBind, [8]byte) {
	a := e.client(t, "203.0.113.1")
	b := e.client(t, "203.0.113.2")
	var sid [8]byte
	copy(sid[:], "oturum01")
	ta, err := a.RelayAlloc(ctx(t), e.relay, relayPub, jwt(t, "k1", testKey, claims("uidA", time.Now().Add(time.Hour))))
	if err != nil {
		t.Fatal(err)
	}
	tb, err := b.RelayAlloc(ctx(t), e.relay, relayPub, jwt(t, "k1", testKey, claims("uidB", time.Now().Add(time.Hour))))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.RelayBind(ctx(t), e.relay, ta, sid); err != nil {
		t.Fatal(err)
	}
	if _, ms, err := b.RelayBind(ctx(t), e.relay, tb, sid); err != nil || len(ms) != 2 {
		t.Fatal(ms, err)
	}
	// a, b'nin katıldığını "SHRm" ile öğrenmeli
	deadline := time.Now().Add(2 * time.Second)
	for a.RelayEndpoint(sid, "uidB") == nil {
		if time.Now().After(deadline) {
			t.Fatal("üyelik bildirimi gelmedi")
		}
		time.Sleep(10 * time.Millisecond)
	}
	return a, b, sid
}

func recvOne(t *testing.T, fn conn.ReceiveFunc) ([]byte, conn.Endpoint) {
	got := make(chan []byte, 1)
	var ep conn.Endpoint
	go func() {
		pk := [][]byte{make([]byte, 2000)}
		sz := []int{0}
		eps := []conn.Endpoint{nil}
		if _, err := fn(pk, sz, eps); err == nil {
			ep = eps[0]
			got <- pk[0][:sz[0]]
		}
	}()
	select {
	case b := <-got:
		return b, ep
	case <-time.After(2 * time.Second):
		return nil, nil
	}
}

func TestRelayForwardsBetweenSlots(t *testing.T) {
	e := newEnv(t)
	a, b, sid := joinBoth(t, e)
	fnB, _, _ := b.Open(0)
	wg := []byte{4, 0, 0, 0, 1, 2, 3}
	if err := a.Send([][]byte{wg}, a.RelayEndpoint(sid, "uidB")); err != nil {
		t.Fatal(err)
	}
	got, ep := recvOne(t, fnB[0])
	if string(got) != string(wg) {
		t.Fatalf("%x", got)
	}
	// b cevabı aynı uca yollayabilmeli (röle yuvası = a)
	fnA, _, _ := a.Open(0)
	if err := b.Send([][]byte{wg}, ep); err != nil {
		t.Fatal(err)
	}
	if got, _ := recvOne(t, fnA[0]); string(got) != string(wg) {
		t.Fatal("geri dönüş")
	}
}

func TestRelayRateLimit(t *testing.T) {
	e := newEnv(t)
	a, b, sid := joinBoth(t, e)
	fnB, _, _ := b.Open(0)
	ep := a.RelayEndpoint(sid, "uidB")
	big := make([]byte, 1400)
	big[0] = 4
	// saat ilerlemiyor: ~500 KB'lık kova dolunca gerisi düşmeli
	for i := 0; i < 600; i++ {
		a.Send([][]byte{big}, ep)
	}
	n := 0
	for {
		if b, _ := recvOne(t, fnB[0]); b == nil {
			break
		}
		n++
	}
	if n == 0 || n > 360 {
		t.Fatal("iletilen paket:", n)
	}
}

func TestRelayDropsIdleSlot(t *testing.T) {
	e := newEnv(t)
	joinBoth(t, e)
	e.srv.Janitor()
	if e.srv.Sessions() != 1 {
		t.Fatal("erken silindi")
	}
	e.clk.add(61 * time.Second)
	e.srv.Janitor()
	if e.srv.Sessions() != 0 {
		t.Fatal("sessiz oturum silinmedi")
	}
}

func TestRelayAnswersStun(t *testing.T) {
	e := newEnv(t)
	a := e.client(t, "203.0.113.1")
	got, err := a.Stun(ctx(t), e.relay)
	if err != nil || got.String() != "203.0.113.1:47830" {
		t.Fatal(got, err)
	}
}

// Jeton telde düz görünmez; eski düz istek cevapsız kalır; yanlış anahtar reddedilir.
func TestRelayAllocSealed(t *testing.T) {
	e := newEnv(t)
	tok := jwt(t, "k1", testKey, claims("uidA", time.Now().Add(time.Hour)))
	pkt, open, err := p2p.SealAlloc(relayPub, tok)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(pkt, []byte(tok)) || bytes.Contains(pkt, []byte("uidA")) {
		t.Fatal("jeton şifrelenmemiş")
	}
	body, seal, err := p2p.OpenAlloc(relayPriv, pkt[4:])
	if err != nil || string(body) != tok {
		t.Fatal("röle çözemedi", err)
	}
	if got, err := open(seal([]byte("bilet"))); err != nil || string(got) != "bilet" {
		t.Fatal("cevap çözülemedi", err)
	}
	// başka bir röle anahtarıyla şifrelenen istek açılamaz
	_, wrong, _ := p2p.GenerateRelayKey()
	if pw, _, _ := p2p.SealAlloc(wrong, tok); pw != nil {
		if _, _, err := p2p.OpenAlloc(relayPriv, pw[4:]); err == nil {
			t.Fatal("yanlış anahtar kabul edildi")
		}
	}
	a := e.client(t, "203.0.113.1")
	if _, err := a.RelayAlloc(ctx(t), e.relay, wrong, tok); err == nil {
		t.Fatal("yanlış anahtarla bilet verildi")
	}
	// eski düz "SHRA" isteğine bilet verilmez
	pc, _ := e.n.Listen(netip.MustParseAddrPort("203.0.113.7:5000"))
	defer pc.Close()
	got := make(chan []byte, 1)
	go func() {
		buf := make([]byte, 2048)
		if k, _, err := pc.ReadFromUDPAddrPort(buf); err == nil {
			got <- buf[:k]
		}
	}()
	pc.WriteToUDPAddrPort(append([]byte("SHRA"), tok...), e.relay)
	select {
	case b := <-got:
		if len(b) >= 4 && string(b[:4]) == "SHRa" {
			t.Fatal("düz isteğe bilet verildi")
		}
	case <-time.After(300 * time.Millisecond):
	}
}

// rawBind röleye elle bind yollar, ilk cevabı döner.
func rawBind(t *testing.T, e *env, from string, msg []byte) []byte {
	t.Helper()
	pc, err := e.n.Listen(netip.MustParseAddrPort(from))
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	got := make(chan []byte, 1)
	go func() {
		buf := make([]byte, 2048)
		if k, _, err := pc.ReadFromUDPAddrPort(buf); err == nil {
			got <- append([]byte(nil), buf[:k]...)
		}
	}()
	pc.WriteToUDPAddrPort(msg, e.relay)
	select {
	case b := <-got:
		return b
	case <-time.After(500 * time.Millisecond):
		return nil
	}
}

// Yoldan görülen bilet (anahtarı olmadan) ya da başka adresin çerezi işe yaramaz.
func TestRelayBindNeedsProofAndCookie(t *testing.T) {
	e := newEnv(t)
	a := e.client(t, "203.0.113.1")
	full, err := a.RelayAlloc(ctx(t), e.relay, relayPub, jwt(t, "k1", testKey, claims("uidA", time.Now().Add(time.Hour))))
	if err != nil {
		t.Fatal(err)
	}
	tkey, raw := full[:32], full[32:]
	var sid [8]byte
	copy(sid[:], "oturum09")
	base := append([]byte("SHRB"), sid[:]...)
	base = binary.BigEndian.AppendUint16(base, uint16(len(raw)))
	base = append(base, raw...)

	// 1) sadece bilet: üyelik değil çerez gelir
	c1 := rawBind(t, e, "203.0.113.66:4000", base)
	if len(c1) != 28 || string(c1[:4]) != "SHRc" {
		t.Fatalf("çerez gelmedi: %q", c1)
	}
	cookie := c1[12:28]
	// 2) anahtarsız (yanlış kanıt): reddedilir
	bad := append(append(append([]byte(nil), base...), cookie...), make([]byte, 16)...)
	if r := rawBind(t, e, "203.0.113.66:4000", bad); len(r) < 4 || string(r[:4]) != "SHRe" {
		t.Fatalf("kanıtsız katıldı: %q", r)
	}
	// 3) doğru kanıt ama çerez başka adresin: yeni çerez gelir, üyelik yok
	good := append(append(append([]byte(nil), base...), cookie...), p2p.BindProof(tkey, sid, cookie)...)
	if r := rawBind(t, e, "203.0.113.77:4000", good); len(r) < 4 || string(r[:4]) != "SHRc" {
		t.Fatalf("başka adresin çereziyle katıldı: %q", r)
	}
	if e.srv.Sessions() != 0 {
		t.Fatal("oturum açıldı")
	}
	// 4) aynı adres + doğru kanıt: katılır
	if r := rawBind(t, e, "203.0.113.66:4000", good); len(r) < 4 || string(r[:4]) != "SHRb" {
		t.Fatalf("doğru kanıtla katılamadı: %q", r)
	}
}

func TestRelayTotalSessionCap(t *testing.T) {
	e := newEnv(t)
	e.srv.cfg.MaxTotal = 1
	a := e.client(t, "203.0.113.1")
	b := e.client(t, "203.0.113.2")
	ta, _ := a.RelayAlloc(ctx(t), e.relay, relayPub, jwt(t, "k1", testKey, claims("uidA", time.Now().Add(time.Hour))))
	tb, _ := b.RelayAlloc(ctx(t), e.relay, relayPub, jwt(t, "k1", testKey, claims("uidB", time.Now().Add(time.Hour))))
	var s1, s2 [8]byte
	copy(s1[:], "oturum01")
	copy(s2[:], "oturum02")
	if _, _, err := a.RelayBind(ctx(t), e.relay, ta, s1); err != nil {
		t.Fatal(err)
	}
	var re *p2p.RelayError
	if _, _, err := b.RelayBind(ctx(t), e.relay, tb, s2); !errors.As(err, &re) || re.Code != p2p.RelayErrLimit {
		t.Fatal("toplam sınır işlemedi", err)
	}
}
