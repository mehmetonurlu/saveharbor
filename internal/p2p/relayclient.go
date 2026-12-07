// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package p2p

import (
	"context"
	"encoding/binary"
	"encoding/hex"

	"net/netip"
	"strings"
	"time"

	"saveharbor/internal/i18n"
)

// Röle protokolü (UDP, tek port). Bütün mesajlar "SHR" + tür harfi ile başlar.
//   istemci → röle: "SHRS"+geçiciAnahtar+şifreliJeton  (bilet iste; bkz. relayseal.go)
//   röle → istemci: "SHRs"+şifreliBilet  |  "SHRe"+kod+mesaj
//   istemci → röle: "SHRB"+sid(8)+biletUzunluğu(2)+bilet  (oturuma katıl, 1. adım)
//   röle → istemci: "SHRc"+sid(8)+çerez(16)               (sadece isteğin geldiği adrese)
//   istemci → röle: "SHRB"+sid+biletUz+bilet+çerez+kanıt(16) (2. adım; kanıt = BindProof)
//   röle → istemci: "SHRb"+sid(8)+benimYuvam(1)+üyeler   (üyeler: [yuva(1) uidUz(1) uid]...)
//   röle → istemci: "SHRm"+sid(8)+benimYuvam(1)+üyeler   (biri katılınca/ayrılınca)
//   veri (iki yön):  "SHRD"+sid(8)+yuva(1)+WireGuard paketi
//     istemci→röle: yuva = hedef; röle→istemci: yuva = gönderen.

// RelayError röle sunucusunun reddi.
type RelayError struct {
	Code byte
	Msg  string
}

func (e *RelayError) Error() string { return i18n.T("relay: ") + e.Msg }

// Röle hata kodları.
const (
	RelayErrToken   = 1
	RelayErrTicket  = 2
	RelayErrLimit   = 3
	RelayErrSession = 4
)

func relayKey(kind byte, relay netip.AddrPort, sid []byte) string {
	k := string(kind) + "|" + relay.String()
	if sid != nil {
		k += "|" + hex.EncodeToString(sid)
	}
	return k
}

func (m *MuxBind) relayReply(b []byte, from netip.AddrPort) {
	var key string
	switch b[3] {
	case 's':
		key = relayKey('a', from, nil)
	case 'c':
		if len(b) < 28 {
			return
		}
		key = relayKey('b', from, b[4:12])
	case 'b', 'm':
		if len(b) < 13 {
			return
		}
		m.storeMembers(b, from)
		if b[3] == 'm' {
			return
		}
		key = relayKey('b', from, b[4:12])
	case 'e':
		// hata: bekleyen her isteğe ilet
		m.mu.Lock()
		for k, ch := range m.relayWait {
			if len(k) > 2 && strings.HasPrefix(k[2:], from.String()) {
				select {
				case ch <- append([]byte(nil), b...):
				default:
				}
			}
		}
		m.mu.Unlock()
		return
	default:
		return
	}
	m.mu.Lock()
	ch := m.relayWait[key]
	m.mu.Unlock()
	if ch != nil {
		select {
		case ch <- append([]byte(nil), b...):
		default:
		}
	}
}

// RelayMember bir röle oturumundaki üye.
type RelayMember struct {
	Slot byte
	UID  string
}

// ParseMembers "SHRb"/"SHRm" gövdesini çözer.
func ParseMembers(b []byte) (sid [8]byte, self byte, ms []RelayMember, ok bool) {
	if len(b) < 13 {
		return
	}
	copy(sid[:], b[4:12])
	self = b[12]
	r := b[13:]
	for len(r) >= 2 {
		l := int(r[1])
		if 2+l > len(r) {
			return sid, self, ms, false
		}
		ms = append(ms, RelayMember{Slot: r[0], UID: string(r[2 : 2+l])})
		r = r[2+l:]
	}
	return sid, self, ms, true
}

// EncodeMembers üyelik mesajı üretir (sunucu kullanır).
func EncodeMembers(kind byte, sid [8]byte, self byte, ms []RelayMember) []byte {
	b := append([]byte("SHR"), kind)
	b = append(b, sid[:]...)
	b = append(b, self)
	for _, x := range ms {
		b = append(b, x.Slot, byte(len(x.UID)))
		b = append(b, x.UID...)
	}
	return b
}

type relayState struct {
	server  netip.AddrPort
	self    byte
	members []RelayMember
}

func (m *MuxBind) storeMembers(b []byte, from netip.AddrPort) {
	sid, self, ms, ok := ParseMembers(b)
	if !ok {
		return
	}
	m.mu.Lock()
	if m.relays == nil {
		m.relays = map[[8]byte]*relayState{}
	}
	m.relays[sid] = &relayState{server: from, self: self, members: ms}
	m.mu.Unlock()
}

func (m *MuxBind) relayRequest(ctx context.Context, relay netip.AddrPort, key string, req []byte) ([]byte, error) {
	ch := make(chan []byte, 1)
	m.mu.Lock()
	m.relayWait[key] = ch
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.relayWait, key)
		m.mu.Unlock()
	}()
	t := time.NewTicker(700 * time.Millisecond)
	defer t.Stop()
	for {
		if err := m.SendRaw(relay, req); err != nil {
			return nil, err
		}
		select {
		case b := <-ch:
			if b[3] == 'e' {
				e := &RelayError{Msg: "reddedildi"}
				if len(b) > 4 {
					e.Code = b[4]
					e.Msg = string(b[5:])
				}
				return nil, e
			}
			return b, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-t.C:
		}
	}
}

// RelayAlloc Firebase kimlik jetonuyla röle bileti alır. Jeton rölenin açık anahtarıyla
// şifrelenir; anahtarı bilinmeyen bir röleye jeton hiç gönderilmez.
func (m *MuxBind) RelayAlloc(ctx context.Context, relay netip.AddrPort, key RelayKey, idToken string) ([]byte, error) {
	req, open, err := SealAlloc(key, idToken)
	if err != nil {
		return nil, err
	}
	b, err := m.relayRequest(ctx, relay, relayKey('a', relay, nil), req)
	if err != nil {
		return nil, err
	}
	return open(b[4:])
}

// RelayBind oturuma katılır; kendi yuvamızı ve üyeleri döner. ticket RelayAlloc'un
// döndürdüğüdür: bilet anahtarı (32) + bilet.
func (m *MuxBind) RelayBind(ctx context.Context, relay netip.AddrPort, ticket []byte, sid [8]byte) (self byte, ms []RelayMember, err error) {
	if len(ticket) <= 32 || len(ticket) > 1000 {
		return 0, nil, i18n.E("bad ticket")
	}
	tkey, raw := ticket[:32], ticket[32:]
	base := append([]byte("SHRB"), sid[:]...)
	base = binary.BigEndian.AppendUint16(base, uint16(len(raw)))
	base = append(base, raw...)
	req := base
	for try := 0; try < 4; try++ {
		b, err := m.relayRequest(ctx, relay, relayKey('b', relay, sid[:]), req)
		if err != nil {
			return 0, nil, err
		}
		if b[3] == 'c' {
			cookie := b[12:28]
			req = append(append(append([]byte(nil), base...), cookie...), BindProof(tkey, sid, cookie)...)
			continue
		}
		_, self, ms, ok := ParseMembers(b)
		if !ok {
			return 0, nil, i18n.E("bad relay answer")
		}
		return self, ms, nil
	}
	return 0, nil, i18n.E("bad relay answer")
}

// RelayEndpoint, bir üyenin röle üzerinden ucu (yoksa nil).
func (m *MuxBind) RelayEndpoint(sid [8]byte, uid string) *Endpoint {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.relays[sid]
	if st == nil {
		return nil
	}
	for _, x := range st.members {
		if x.UID == uid && x.Slot != st.self {
			return &Endpoint{Dst: st.server, Relay: true, Sid: sid, Slot: x.Slot}
		}
	}
	return nil
}

// RelayForget oturumun röle bilgisini siler.
func (m *MuxBind) RelayForget(sid [8]byte) {
	m.mu.Lock()
	delete(m.relays, sid)
	m.mu.Unlock()
}
