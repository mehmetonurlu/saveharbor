// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package social

import (
	"context"
	"strings"
	"time"

	"saveharbor/internal/i18n"
)

// Kademeli spam cezası (1.1.0).
//
// İhlal: sendWindow içinde sendBurst'ten fazla mesaj ya da aynı metni repeatWindow içinde
// repeatMax kez üst üste göndermek. Her ihlal bir sonraki basamağın cezasını getirir:
// 5 sn → 30 sn → 5 dk → 1 saat → 24 saat. Son ihlalin cezası bittikten sonra resetAfter boyunca
// ihlal olmazsa basamak başa döner. Ceza sürerken gönderme denemeleri reddedilir ama yeni ihlal
// sayılmaz (sabırsızca Enter'a basan biri cezasını büyütmesin).
//
// 5 dakika ve üstü cezalar rl/<uid> düğümüne de yazılır: program yeniden açılınca sürer ve
// Firebase kuralı ceza bitene kadar mesajı reddeder (kural cezanın kısaltılmasına izin vermez).
// Yönetici rl/<uid>/u'yu silerek ya da ileri bir zamana çekerek cezayı kaldırır/verir.

var penalties = []time.Duration{5 * time.Second, 30 * time.Second, 5 * time.Minute, time.Hour, 24 * time.Hour}

const (
	repeatMax    = 3
	repeatWindow = 2 * time.Minute
	resetAfter   = 30 * time.Minute
	persistFrom  = 5 * time.Minute // bu süreden uzun cezalar sunucuya yazılır
)

// MutedError mesaj gönderme geçici olarak kapalı.
type MutedError struct {
	Until time.Time
	New   bool // bu gönderim cezayı başlattı
}

func (e *MutedError) Error() string {
	left := time.Until(e.Until)
	return i18n.Tf("You're sending messages too fast. You can write again in %s.", fmtLeft(left))
}

// fmtLeft "12 sn", "4 dk", "3 sa 20 dk".
func fmtLeft(d time.Duration) string {
	if d < time.Second {
		d = time.Second
	}
	switch {
	case d < time.Minute:
		return i18n.Tf("%d s", int((d+time.Second-1)/time.Second))
	case d < time.Hour:
		return i18n.Tf("%d min", int((d+time.Minute-1)/time.Minute))
	default:
		h := int(d / time.Hour)
		m := int((d % time.Hour) / time.Minute)
		if m == 0 {
			return i18n.Tf("%d h", h)
		}
		return i18n.Tf("%d h %d min", h, m)
	}
}

// spamState gönderim geçmişi ve ceza basamağı.
type spamState struct {
	times    []time.Time // son gönderimler (sendWindow içinde)
	lastText string
	repeat   int
	repeatAt time.Time
	level    int       // verilen ceza sayısı (bir sonraki ceza penalties[level])
	until    time.Time // ceza bitişi
}

func normText(t string) string { return strings.ToLower(strings.Join(strings.Fields(t), " ")) }

// check bir gönderim denemesini değerlendirir. Ceza varsa (ya da bu deneme başlattıysa) bitişini döner.
func (st *spamState) check(now time.Time, text string) (until time.Time, started bool) {
	if now.Before(st.until) {
		return st.until, false
	}
	if st.level > 0 && !st.until.IsZero() && now.Sub(st.until) > resetAfter {
		st.level = 0
	}
	keep := st.times[:0]
	for _, t := range st.times {
		if now.Sub(t) < sendWindow {
			keep = append(keep, t)
		}
	}
	st.times = keep
	n := normText(text)
	rep := 1
	if n != "" && n == st.lastText && now.Sub(st.repeatAt) < repeatWindow {
		rep = st.repeat + 1
	}
	if len(st.times) >= sendBurst || rep >= repeatMax {
		d := penalties[min(st.level, len(penalties)-1)]
		st.level = min(st.level+1, len(penalties))
		st.until = now.Add(d)
		st.times = st.times[:0]
		st.lastText, st.repeat = "", 0
		return st.until, true
	}
	st.times = append(st.times, now)
	st.lastText, st.repeat, st.repeatAt = n, rep, now
	return time.Time{}, false
}

// allowSend gönderime izin verir ya da *MutedError döner.
func (s *Service) allowSend(now time.Time, text string) error {
	s.sendMu.Lock()
	until, started := s.spam.check(now, text)
	level := s.spam.level
	s.sendMu.Unlock()
	if until.IsZero() {
		return nil
	}
	if started {
		s.changed()
		if until.Sub(now) >= persistFrom {
			go s.persistMute(until, level, now)
		}
	}
	return &MutedError{Until: until, New: started}
}

// MutedUntil cezanın bitişi (ceza yoksa sıfır).
func (s *Service) MutedUntil() time.Time {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	if time.Now().Before(s.spam.until) {
		return s.spam.until
	}
	return time.Time{}
}

// persistMute uzun cezayı sunucuya yazar (sunucu saatine göre).
func (s *Service) persistMute(until time.Time, level int, now time.Time) {
	uid := s.UID()
	if uid == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	srvUntil := s.C.ServerNow().Add(until.Sub(now)).UnixMilli()
	_ = s.C.Put(ctx, "rl/"+uid, map[string]any{"u": srvUntil, "l": level, "v": ServerTime})
}

// loadMute sunucudaki cezayı alır (bağlanınca). Yönetici kaldırdıysa yereldeki de kalkar.
func (s *Service) loadMute(ctx context.Context) {
	uid := s.UID()
	if uid == "" {
		return
	}
	var m map[string]any
	if err := s.C.Get(ctx, "rl/"+uid, nil, &m); err != nil {
		return
	}
	srvUntil := Num(m, "u")
	left := time.Duration(srvUntil-s.C.ServerNow().UnixMilli()) * time.Millisecond
	s.sendMu.Lock()
	if left > 0 {
		s.spam.until = time.Now().Add(left)
		s.spam.level = max(s.spam.level, min(int(Num(m, "l")), len(penalties)))
	} else if m == nil && s.spam.until.Sub(time.Now()) >= persistFrom {
		s.spam.until = time.Time{} // yönetici kaldırmış
	}
	s.sendMu.Unlock()
	s.changed()
}
