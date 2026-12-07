// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package social

import (
	"context"

	"net/netip"
	"regexp"
	"sort"
	"strings"
	"time"

	"saveharbor/internal/i18n"
)

// ---------------------------------------------------------------- Birlikte Oyna (0.8.0)
//
// Veri:
//   pub/<uid>/ip            = "10.77.a.b"  (kalıcı sanal IP)
//   ipc/<a-b>               = uid          (IP sahipliği; codes/ gibi ilk yazan alır)
//   u/<to>/co/<sid>/<from>  = Offer        (davet / cevap / aday güncellemesi / bitiş)
//   cfg/net                 = NetCfg       (röle ve STUN listesi; sadece konsoldan yazılır)
// Sadece arkadaş yazabilir, engellenen yazamaz (kurallar). Adaylar (genel IP'ler) sadece
// davet kabul edilince ve sadece o arkadaşa gider; oturum bitince silinir.

// Offer bir Birlikte Oyna mesajı.
type Offer struct {
	State    string   `json:"st"` // inv (davet), acc (kabul), rej (ret), upd (aday güncellemesi), end (bitti)
	Game     string   `json:"g,omitempty"`
	GameName string   `json:"gn,omitempty"`
	Pub      string   `json:"k,omitempty"`  // WireGuard açık anahtarı (hex)
	IP       string   `json:"ip,omitempty"` // gönderenin sanal IP'si
	Cands    []string `json:"c,omitempty"`  // "kind|addr"
	At       int64    `json:"t,omitempty"`  // sunucu zamanı (ms)
}

// CoopMsg bir arkadaştan gelen Birlikte Oyna mesajı.
type CoopMsg struct {
	Sid   string
	From  string
	Name  string
	Offer Offer
}

// InviteTTL davetin geçerlilik süresi.
const InviteTTL = 120 * time.Second

// Expired davet süresi geçti mi.
func (m CoopMsg) Expired(now time.Time) bool {
	return m.Offer.State == "inv" && m.Offer.At > 0 && now.UnixMilli()-m.Offer.At > InviteTTL.Milliseconds()
}

var (
	sidRe = regexp.MustCompile(`^[0-9a-f]{32}$`)
	ipRe  = regexp.MustCompile(`^10\.77\.\d{1,3}\.\d{1,3}$`)
)

// ValidSid oturum kimliği biçimi.
func ValidSid(s string) bool { return sidRe.MatchString(s) }

func offerFrom(m map[string]any) Offer {
	o := Offer{State: Str(m, "st"), Game: Str(m, "g"), GameName: Str(m, "gn"), Pub: Str(m, "k"), IP: Str(m, "ip"), At: Num(m, "t")}
	switch c := m["c"].(type) {
	case []any:
		for _, x := range c {
			if s, ok := x.(string); ok {
				o.Cands = append(o.Cands, s)
			}
		}
	case map[string]any: // Firebase diziyi bazen nesne olarak döner
		keys := make([]string, 0, len(c))
		for k := range c {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if s, ok := c[k].(string); ok {
				o.Cands = append(o.Cands, s)
			}
		}
	}
	if len(o.Cands) > 16 {
		o.Cands = o.Cands[:16]
	}
	return o
}

func (o Offer) obj() map[string]any {
	m := map[string]any{"st": o.State, "t": ServerTime}
	if o.Game != "" {
		m["g"] = trunc(o.Game, 80)
	}
	if o.GameName != "" {
		m["gn"] = trunc(o.GameName, 80)
	}
	if o.Pub != "" {
		m["k"] = o.Pub
	}
	if o.IP != "" {
		m["ip"] = o.IP
	}
	if len(o.Cands) > 0 {
		c := o.Cands
		if len(c) > 16 {
			c = c[:16]
		}
		m["c"] = c
	}
	return m
}

// coopDiff yeni ya da değişen Birlikte Oyna mesajlarını bildirime çevirir.
func coopDiff(old, cur *Tree) (out []Notice) {
	oCo, nCo := old.Map("co"), cur.Map("co")
	fr := cur.Map("fr")
	for sid, v := range nCo {
		froms, _ := v.(map[string]any)
		ofr := Sub(oCo, sid)
		for from, x := range froms {
			m, _ := x.(map[string]any)
			om := Sub(ofr, from)
			if m == nil || (om != nil && Num(om, "t") == Num(m, "t") && Str(om, "st") == Str(m, "st") && len(om) == len(m)) {
				continue
			}
			if _, ok := fr[from]; !ok {
				continue
			}
			name := nameOr(Str(Sub(fr, from), "n"))
			o := offerFrom(m)
			n := Notice{Kind: "coop", Who: name, From: from, Route: "#/friends",
				Coop: &CoopMsg{Sid: sid, From: from, Name: name, Offer: o}}
			if o.State == "inv" {
				n.Text = i18n.Tf("%s invites you to play %s together.", name, nameOr2(o.GameName))
				n.Body = nameOr2(o.GameName)
			}
			out = append(out, n)
		}
	}
	return
}

func nameOr2(g string) string {
	if strings.TrimSpace(g) == "" {
		return i18n.T("a game")
	}
	return g
}

// CoopInbox gelen kutusundaki bütün Birlikte Oyna mesajları (açılışta eski olanları temizlemek ve
// akış koptuktan sonra durumu toparlamak için).
func (s *Service) CoopInbox() []CoopMsg {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []CoopMsg
	fr := s.tree.Map("fr")
	for sid, v := range s.tree.Map("co") {
		froms, _ := v.(map[string]any)
		for from, x := range froms {
			m, _ := x.(map[string]any)
			out = append(out, CoopMsg{Sid: sid, From: from, Name: nameOr(Str(Sub(fr, from), "n")), Offer: offerFrom(m)})
		}
	}
	return out
}

// ClaimIP kalıcı sanal IP'yi alır (yoksa gen(attempt) ile sırayla dener).
func (s *Service) ClaimIP(ctx context.Context, gen func(attempt int) netip.Addr) (netip.Addr, error) {
	me, err := s.need()
	if err != nil {
		return netip.Addr{}, err
	}
	// 0.9.4: herkes en fazla bir IP tutar; hangisi olduğu ipu/<uid>'de yazar (kurallar). Böylece
	// biri bütün sanal IP'leri kapatıp yeni kullanıcıların Birlikte Oyna'sını bozamaz.
	var held string
	_ = s.C.Get(ctx, "ipu/"+me, nil, &held)
	owns := func(k string) bool {
		var o string
		return ipKeyRe.MatchString(k) && s.C.Get(ctx, "ipc/"+k, nil, &o) == nil && o == me
	}
	use := func(k string) (netip.Addr, error) {
		ip, err := netip.ParseAddr("10.77." + strings.Replace(k, "-", ".", 1))
		if err != nil {
			return netip.Addr{}, err
		}
		if held != k {
			if err := s.C.Put(ctx, "ipu/"+me, k); err != nil {
				return netip.Addr{}, err
			}
			held = k
		}
		var cur string
		if s.C.Get(ctx, "pub/"+me+"/ip", nil, &cur); cur != ip.String() {
			if err := s.C.Put(ctx, "pub/"+me+"/ip", ip.String()); err != nil {
				return netip.Addr{}, err
			}
		}
		return ip, nil
	}
	if owns(held) {
		return use(held)
	}
	// 0.9.3 ve öncesinde alınmış IP (ipu kaydı yok): onu kaydet
	var cur string
	if err := s.C.Get(ctx, "pub/"+me+"/ip", nil, &cur); err == nil && ipRe.MatchString(cur) && owns(ipKey(cur)) {
		return use(ipKey(cur))
	}
	for attempt := 0; attempt < 24; attempt++ {
		ip := gen(attempt)
		k := ipKey(ip.String())
		var owner string
		if err := s.C.Get(ctx, "ipc/"+k, nil, &owner); err != nil {
			return netip.Addr{}, err
		}
		if owner != "" && owner != me {
			continue
		}
		if owner == "" {
			// IP ve "benim IP'm" kaydı aynı yazıda (kurallar ikisini birlikte ister)
			if err := s.C.Update(ctx, "", map[string]any{"ipc/" + k: me, "ipu/" + me: k}); err != nil {
				if IsPermission(err) {
					continue // biri az önce aldı
				}
				return netip.Addr{}, err
			}
			held = k
			if s.C.Get(ctx, "ipc/"+k, nil, &owner); owner != me {
				continue
			}
		}
		return use(k)
	}
	return netip.Addr{}, i18n.E("no free virtual IP found")
}

var ipKeyRe = regexp.MustCompile(`^[0-9]{1,3}-[0-9]{1,3}$`)

func ipKey(ip string) string {
	p := strings.Split(ip, ".")
	if len(p) != 4 {
		return "x"
	}
	return p[2] + "-" + p[3]
}

func (s *Service) isFriend(uid string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.tree.Map("fr")[uid]
	return ok
}

// SendCoop bir arkadaşa Birlikte Oyna mesajı yollar (davet, kabul, ret, güncelleme, bitiş).
func (s *Service) SendCoop(ctx context.Context, to, sid string, o Offer) error {
	me, err := s.need()
	if err != nil {
		return err
	}
	if !ValidSid(sid) {
		return i18n.E("invalid session id")
	}
	if !s.isFriend(to) || s.IsBlocked(to) {
		return i18n.E("you can only play together with your friends")
	}
	switch o.State {
	case "inv", "acc", "rej", "upd", "end":
	default:
		return i18n.Errf("unknown state %q", o.State)
	}
	if o.State == "rej" || o.State == "end" {
		o = Offer{State: o.State} // bitişte aday/anahtar gitmez
	}
	return s.C.Put(ctx, "u/"+to+"/co/"+sid+"/"+me, o.obj())
}

// ForgetCoop kendi gelen kutumuzdan bir oturumu siler.
func (s *Service) ForgetCoop(ctx context.Context, sid string) error {
	me, err := s.need()
	if err != nil {
		return err
	}
	if !ValidSid(sid) {
		return i18n.E("invalid session id")
	}
	return s.C.Delete(ctx, "u/"+me+"/co/"+sid)
}

// NetCfg sunucu tarafı ağ ayarları (Firebase cfg/net).
type NetCfg struct {
	Relays []RelayCfg `json:"relays"`
	Stun   []string   `json:"stun"`
	LanURL string     `json:"lanUrl"`
}

// RelayCfg bir röle sunucusu.
type RelayCfg struct {
	Host   string `json:"h"`
	Port   int    `json:"p"`
	Region string `json:"r"`
	Key    string `json:"k"` // rölenin X25519 açık anahtarı (64 hex); yoksa röle kullanılmaz
}

// NetConfig cfg/net okur (yoksa boş).
func (s *Service) NetConfig(ctx context.Context) (NetCfg, error) {
	var c NetCfg
	err := s.C.Get(ctx, "cfg/net", nil, &c)
	return c, err
}
