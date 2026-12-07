// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package relaysrv

import (
	"bytes"
	"crypto/hmac"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"sync"
	"time"

	"saveharbor/internal/p2p"
)

// Config röle ayarları.
type Config struct {
	Secret       []byte       // bilet HMAC sırrı (≥32 bayt)
	Key          p2p.RelayKey // X25519 özel anahtar (bilet istekleri buna şifreli gelir)
	Verifier     Verifier     // Firebase jeton doğrulayıcı
	TicketLife   time.Duration
	SlotIdle     time.Duration
	MaxSlots     int // oturum başına
	MaxSessions  int // uid başına
	MaxTotal     int // rölede toplam oturum (bellek/bant sınırı)
	BytesPerSec  int // yuva başına (gönderen)
	AllocPerMin  int // IP başına bilet isteği
	Now          func() time.Time
	JanitorEvery time.Duration
}

// DefaultConfig plandaki değerler.
func DefaultConfig(secret []byte, key p2p.RelayKey, v Verifier) Config {
	return Config{Secret: secret, Key: key, Verifier: v, TicketLife: 12 * time.Hour, SlotIdle: 60 * time.Second,
		MaxSlots: 8, MaxSessions: 3, MaxTotal: 2000, BytesPerSec: 4_000_000 / 8, AllocPerMin: 10, JanitorEvery: 10 * time.Second}
}

type slot struct {
	uid    string
	addr   netip.AddrPort
	last   time.Time
	tokens float64
	refill time.Time
}

type session struct {
	slots map[byte]*slot
}

// Server röle sunucusu.
type Server struct {
	cfg Config
	mu  sync.Mutex
	pc  p2p.PacketConn
	ses map[[8]byte]*session
	ipA map[netip.Addr][]time.Time
}

// NewServer yeni röle.
func NewServer(cfg Config) *Server {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Server{cfg: cfg, ses: map[[8]byte]*session{}, ipA: map[netip.Addr][]time.Time{}}
}

// Serve paketleri işler (pc kapanınca döner).
func (s *Server) Serve(pc p2p.PacketConn) error {
	s.mu.Lock()
	s.pc = pc
	s.mu.Unlock()
	stop := make(chan struct{})
	defer close(stop)
	if s.cfg.JanitorEvery > 0 {
		go func() {
			t := time.NewTicker(s.cfg.JanitorEvery)
			defer t.Stop()
			for {
				select {
				case <-t.C:
					s.Janitor()
				case <-stop:
					return
				}
			}
		}()
	}
	buf := make([]byte, 65536)
	for {
		n, from, err := pc.ReadFromUDPAddrPort(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return err
			}
			continue
		}
		from = netip.AddrPortFrom(from.Addr().Unmap(), from.Port())
		s.handle(buf[:n], from)
	}
}

func (s *Server) send(to netip.AddrPort, b []byte) { s.pc.WriteToUDPAddrPort(b, to) }

func (s *Server) fail(to netip.AddrPort, code byte, msg string) {
	s.send(to, append([]byte{'S', 'H', 'R', 'e', code}, msg...))
}

func (s *Server) handle(b []byte, from netip.AddrPort) {
	if tx, ok := p2p.StunRequestTx(b); ok {
		s.send(from, p2p.StunResponse(tx, from))
		return
	}
	if len(b) < 4 || !bytes.Equal(b[:3], []byte("SHR")) {
		return
	}
	switch b[3] {
	case 'S':
		s.alloc(b[4:], from)
	case 'B':
		s.bind(b[4:], from)
	case 'D':
		s.data(b, from)
	}
}

// alloc şifreli bilet isteği ("SHRS"). Eski düz "SHRA" isteği 0.9.4'te kaldırıldı: jeton
// düz UDP'de gitmesin.
func (s *Server) alloc(body []byte, from netip.AddrPort) {
	now := s.cfg.Now()
	s.mu.Lock()
	var recent []time.Time
	for _, t := range s.ipA[from.Addr()] {
		if now.Sub(t) < time.Minute {
			recent = append(recent, t)
		}
	}
	if len(recent) >= s.cfg.AllocPerMin {
		s.ipA[from.Addr()] = recent
		s.mu.Unlock()
		s.fail(from, p2p.RelayErrLimit, "too many requests")
		return
	}
	s.ipA[from.Addr()] = append(recent, now)
	s.mu.Unlock()
	tok, seal, err := p2p.OpenAlloc(s.cfg.Key, body)
	if err != nil {
		s.fail(from, p2p.RelayErrToken, "couldn't verify identity")
		return
	}
	uid, err := s.cfg.Verifier.Verify(string(tok))
	if err != nil || len(uid) > 128 {
		s.fail(from, p2p.RelayErrToken, "couldn't verify identity")
		return
	}
	t := MakeTicket(s.cfg.Secret, uid, now.Add(s.cfg.TicketLife))
	// istemciye bilet anahtarı + bilet (şifreli): anahtar telde hiç açık görünmez
	s.send(from, append([]byte("SHRs"), seal(append(TicketKey(s.cfg.Secret, t), t...))...)) // cevap (≈80 bayt) istekten (≈1 KB) kısa: yansıtma saldırısına uygun değil
}

// bind oturuma katılma. İki adım (0.9.4):
//  1. "SHRB"+sid+biletUz+bilet          → röle: "SHRc"+sid+çerez (sadece isteğin geldiği adrese)
//  2. "SHRB"+sid+biletUz+bilet+çerez+kanıt → üyelik
//
// Çerez adresi doğrular (sahte kaynak adresle başkasına trafik yönlendirilemez); kanıt bilet
// anahtarıyla imzalanır (yoldan görülen bilet başka bir adresten kullanılamaz).
func (s *Server) bind(b []byte, from netip.AddrPort) {
	if len(b) < 10 {
		return
	}
	var sid [8]byte
	copy(sid[:], b[:8])
	tl := int(binary.BigEndian.Uint16(b[8:]))
	if len(b) < 10+tl {
		return
	}
	ticket, rest := b[10:10+tl], b[10+tl:]
	now := s.cfg.Now()
	uid, ok := CheckTicket(s.cfg.Secret, ticket, now)
	if !ok {
		s.fail(from, p2p.RelayErrTicket, "invalid ticket")
		return
	}
	sendCookie := func() {
		c := append(append([]byte("SHRc"), sid[:]...), Cookie(s.cfg.Secret, from, sid, ticket, now, 0)...)
		s.send(from, c) // 28 bayt: istekten kısa
	}
	if len(rest) != 32 {
		sendCookie()
		return
	}
	cookie, proof := rest[:16], rest[16:]
	if !hmac.Equal(cookie, Cookie(s.cfg.Secret, from, sid, ticket, now, 0)) &&
		!hmac.Equal(cookie, Cookie(s.cfg.Secret, from, sid, ticket, now, 1)) {
		sendCookie() // eskimiş ya da başka adresin çerezi
		return
	}
	if !hmac.Equal(proof, p2p.BindProof(TicketKey(s.cfg.Secret, ticket), sid, cookie)) {
		s.fail(from, p2p.RelayErrTicket, "invalid ticket")
		return
	}
	s.mu.Lock()
	se := s.ses[sid]
	if se == nil {
		n := 0
		for _, x := range s.ses {
			for _, sl := range x.slots {
				if sl.uid == uid {
					n++
					break
				}
			}
		}
		if n >= s.cfg.MaxSessions || (s.cfg.MaxTotal > 0 && len(s.ses) >= s.cfg.MaxTotal) {
			s.mu.Unlock()
			s.fail(from, p2p.RelayErrLimit, "session limit")
			return
		}
		se = &session{slots: map[byte]*slot{}}
		s.ses[sid] = se
	}
	var mine byte = 255
	for k, sl := range se.slots {
		if sl.uid == uid {
			mine = k
			sl.addr, sl.last = from, now // aynı kişi yeni adresten (ağ değişti)
		}
	}
	if mine == 255 {
		if len(se.slots) >= s.cfg.MaxSlots {
			s.mu.Unlock()
			s.fail(from, p2p.RelayErrSession, "oturum dolu")
			return
		}
		for k := byte(0); k < 255; k++ {
			if se.slots[k] == nil {
				mine = k
				break
			}
		}
		se.slots[mine] = &slot{uid: uid, addr: from, last: now, tokens: float64(s.cfg.BytesPerSec), refill: now}
	}
	reply, notify := s.membersLocked(sid, se, mine)
	s.mu.Unlock()
	s.send(from, reply)
	for _, n := range notify {
		s.send(n.to, n.b)
	}
}

type note struct {
	to netip.AddrPort
	b  []byte
}

func (s *Server) membersLocked(sid [8]byte, se *session, mine byte) ([]byte, []note) {
	var ms []p2p.RelayMember
	for k := byte(0); k < 255; k++ {
		if sl := se.slots[k]; sl != nil {
			ms = append(ms, p2p.RelayMember{Slot: k, UID: sl.uid})
		}
	}
	var notify []note
	for k, sl := range se.slots {
		if k != mine {
			notify = append(notify, note{sl.addr, p2p.EncodeMembers('m', sid, k, ms)})
		}
	}
	return p2p.EncodeMembers('b', sid, mine, ms), notify
}

func (s *Server) data(b []byte, from netip.AddrPort) {
	if len(b) < 13 {
		return
	}
	var sid [8]byte
	copy(sid[:], b[4:12])
	to := b[12]
	now := s.cfg.Now()
	s.mu.Lock()
	se := s.ses[sid]
	if se == nil {
		s.mu.Unlock()
		return
	}
	var src byte = 255
	var ss *slot
	for k, sl := range se.slots {
		if sl.addr == from {
			src, ss = k, sl
		}
	}
	dst := se.slots[to]
	if ss == nil || dst == nil || to == src {
		s.mu.Unlock()
		return
	}
	// jeton kovası
	ss.tokens += now.Sub(ss.refill).Seconds() * float64(s.cfg.BytesPerSec)
	if max := float64(s.cfg.BytesPerSec); ss.tokens > max {
		ss.tokens = max
	}
	ss.refill = now
	if ss.tokens < float64(len(b)) {
		s.mu.Unlock()
		return // sınır aşıldı: düşür
	}
	ss.tokens -= float64(len(b))
	ss.last = now
	addr := dst.addr
	s.mu.Unlock()
	out := append([]byte(nil), b...)
	out[12] = src
	s.send(addr, out)
}

// Janitor sessiz yuvaları ve boş oturumları siler.
func (s *Server) Janitor() {
	now := s.cfg.Now()
	type upd struct {
		sid [8]byte
		se  *session
	}
	var changed []upd
	s.mu.Lock()
	for sid, se := range s.ses {
		removed := false
		for k, sl := range se.slots {
			if now.Sub(sl.last) > s.cfg.SlotIdle {
				delete(se.slots, k)
				removed = true
			}
		}
		if len(se.slots) == 0 {
			delete(s.ses, sid)
		} else if removed {
			changed = append(changed, upd{sid, se})
		}
	}
	for ip, ts := range s.ipA {
		if len(ts) == 0 || now.Sub(ts[len(ts)-1]) > time.Minute {
			delete(s.ipA, ip)
		}
	}
	var notes []note
	for _, u := range changed {
		_, n := s.membersLocked(u.sid, u.se, 255)
		notes = append(notes, n...)
	}
	s.mu.Unlock()
	for _, n := range notes {
		s.send(n.to, n.b)
	}
}

// Sessions açık oturum sayısı (izleme/test).
func (s *Server) Sessions() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.ses)
}
