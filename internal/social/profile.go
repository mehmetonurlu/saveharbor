// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package social

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"saveharbor/internal/i18n"
)

// Herkese açık profil (1.1.0): bio ve vitrin.
//
//	prof/<uid>              {b, at, sc}   giriş yapmış herkes okuyabilir, sadece sahibi yazar
//	prof/<uid>/sc/<id>      {n, k, a, h, o}  vitrindeki oyun: ad, oyun anahtarı, Steam appid, saniye, sıra
//
// pub/<uid> yerine ayrı bir düğüm: eski sürümler (1.0.x) her açılışta pub/<uid>'yi baştan yazıyor,
// bio ve vitrin orada olsaydı silinirdi.

// MaxBio bio en fazla bu kadar harf.
const MaxBio = 100

// MaxShowcase vitrinde en fazla bu kadar oyun.
const MaxShowcase = 6

// ShowItem vitrindeki bir oyun.
type ShowItem struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Key     string `json:"key"`
	AppID   int    `json:"appId"`
	Seconds int64  `json:"seconds"`
	Order   int64  `json:"order"`
}

// PublicProfile birinin herkese açık profili.
type PublicProfile struct {
	Person
	Bio      string     `json:"bio"`
	Showcase []ShowItem `json:"showcase"`
}

// ShowID oyun anahtarından veritabanı anahtarı (Firebase anahtarında . # $ [ ] / olamaz).
func ShowID(key string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(key))))
	return hex.EncodeToString(sum[:8])
}

var linkRe = regexp.MustCompile(`(?i)(https?:|://|www\.|\.(com|net|org|gg|io|ru|tk|xyz|link|ly|me)(/|\b))`)

// ErrBioLink bio'da bağlantı var.
var ErrBioLink = i18n.E("links aren't allowed in the bio")

// CleanBio bio'yu tek satıra indirir ve denetler (en fazla MaxBio harf, bağlantı yok).
func CleanBio(s string) (string, error) {
	var b strings.Builder
	space := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			space = true
			continue
		}
		if unicode.IsControl(r) || r == '​' || r == '‮' || r == '‭' {
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteRune(r)
	}
	out := b.String()
	if utf8.RuneCountInString(out) > MaxBio {
		return "", i18n.E("the bio can be at most 100 characters")
	}
	if linkRe.MatchString(out) {
		return "", ErrBioLink
	}
	return out, nil
}

func showItems(m map[string]any) []ShowItem {
	out := []ShowItem{}
	for id, x := range m {
		v, _ := x.(map[string]any)
		if v == nil || Str(v, "n") == "" {
			continue
		}
		out = append(out, ShowItem{ID: id, Name: trunc(Str(v, "n"), 80), Key: Str(v, "k"), AppID: int(Num(v, "a")), Seconds: Num(v, "h"), Order: Num(v, "o")})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > MaxShowcase {
		out = out[:MaxShowcase]
	}
	return out
}

func parseProf(m map[string]any) (bio string, sc []ShowItem) {
	bio = Str(m, "b")
	if utf8.RuneCountInString(bio) > MaxBio {
		bio = trunc(bio, MaxBio)
	}
	return bio, showItems(Sub(m, "sc"))
}

// loadMine kendi profilimizi sunucudan okur (bağlanınca bir kez ve değişikliklerden sonra).
func (s *Service) loadMine(ctx context.Context) error {
	uid := s.UID()
	if uid == "" {
		return nil
	}
	var m map[string]any
	if err := s.C.Get(ctx, "prof/"+uid, nil, &m); err != nil {
		if IsPermission(err) { // kurallar henüz yüklenmemiş: boş profil
			m = nil
		} else {
			return err
		}
	}
	bio, sc := parseProf(m)
	s.mu.Lock()
	s.myBio, s.mySC, s.mineAt = bio, sc, time.Now()
	s.mu.Unlock()
	s.changed()
	return nil
}

// Mine kendi bio ve vitrinimiz (önbellekten).
func (s *Service) Mine() (string, []ShowItem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.myBio, append([]ShowItem{}, s.mySC...)
}

// Showcased oyun anahtarı vitrinde mi?
func (s *Service) Showcased(key string) bool {
	id := ShowID(key)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range s.mySC {
		if x.ID == id {
			return true
		}
	}
	return false
}

// Profile birinin herkese açık profili (her açılışta taze okunur; iki küçük istek).
func (s *Service) Profile(ctx context.Context, uid string) (PublicProfile, error) {
	me, err := s.need()
	if err != nil {
		return PublicProfile{}, err
	}
	if uid == me {
		if err := s.loadMine(ctx); err != nil {
			return PublicProfile{}, err
		}
		p, _ := s.person(ctx, uid, false)
		bio, sc := s.Mine()
		return PublicProfile{Person: p, Bio: bio, Showcase: sc}, nil
	}
	p, err := s.person(ctx, uid, true)
	if err != nil {
		return PublicProfile{}, err
	}
	var m map[string]any
	if err := s.C.Get(ctx, "prof/"+uid, nil, &m); err != nil && !IsPermission(err) {
		return PublicProfile{}, err
	}
	bio, sc := parseProf(m)
	return PublicProfile{Person: p, Bio: bio, Showcase: sc}, nil
}

// SetBio bio'yu kaydeder ("" siler).
func (s *Service) SetBio(ctx context.Context, bio string) error {
	me, err := s.need()
	if err != nil {
		return err
	}
	bio, err = CleanBio(bio)
	if err != nil {
		return err
	}
	if bio == "" {
		err = s.C.Delete(ctx, "prof/"+me+"/b")
	} else {
		err = s.C.Update(ctx, "prof/"+me, map[string]any{"b": bio, "at": ServerTime})
	}
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.myBio = bio
	s.mu.Unlock()
	s.changed()
	return nil
}

// ErrShowcaseFull vitrin dolu.
var ErrShowcaseFull = i18n.E("you can showcase up to 6 games; remove one from your profile first")

// AddShowcase oyunu vitrine ekler (zaten varsa süresini tazeler).
func (s *Service) AddShowcase(ctx context.Context, it ShowItem) error {
	me, err := s.need()
	if err != nil {
		return err
	}
	if strings.TrimSpace(it.Key) == "" || strings.TrimSpace(it.Name) == "" {
		return i18n.E("invalid game")
	}
	if err := s.loadMine(ctx); err != nil {
		return err
	}
	id := ShowID(it.Key)
	_, sc := s.Mine()
	var order int64
	for _, x := range sc {
		if x.ID == id {
			return s.put(ctx, me, id, it, x.Order)
		}
		order = max(order, x.Order)
	}
	if len(sc) >= MaxShowcase {
		return ErrShowcaseFull
	}
	return s.put(ctx, me, id, it, order+1)
}

func (s *Service) put(ctx context.Context, me, id string, it ShowItem, order int64) error {
	v := map[string]any{"n": trunc(it.Name, 80), "k": trunc(it.Key, 80), "h": max(0, it.Seconds), "o": order}
	if it.AppID > 0 {
		v["a"] = it.AppID
	}
	if err := s.C.Update(ctx, "prof/"+me, map[string]any{"sc/" + id: v, "at": ServerTime}); err != nil {
		return err
	}
	return s.loadMine(ctx)
}

// RemoveShowcase oyunu vitrinden çıkarır.
func (s *Service) RemoveShowcase(ctx context.Context, id string) error {
	me, err := s.need()
	if err != nil {
		return err
	}
	if !showIDRe.MatchString(id) {
		return i18n.E("invalid game")
	}
	if err := s.C.Delete(ctx, "prof/"+me+"/sc/"+id); err != nil {
		return err
	}
	return s.loadMine(ctx)
}

var showIDRe = regexp.MustCompile(`^[0-9a-f]{16}$`)

// ShowcaseTime vitrindeki bir oyunun süresini tazeler (oyun kapanınca). Başka bilgisayardaki
// daha uzun süre ezilmesin diye sadece artırır. Vitrinde değilse hiçbir şey yapmaz (istek yok).
func (s *Service) ShowcaseTime(ctx context.Context, key string, sec int64) {
	me := s.UID()
	if me == "" || key == "" {
		return
	}
	id := ShowID(key)
	s.mu.Lock()
	idx := -1
	for i, x := range s.mySC {
		if x.ID == id {
			idx = i
		}
	}
	if idx < 0 || s.mySC[idx].Seconds >= sec {
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	var cur int64
	if s.C.Get(ctx, "prof/"+me+"/sc/"+id+"/h", nil, &cur) != nil || cur >= sec {
		return // başka bilgisayar daha uzun süre yazmış (ya da okunamadı)
	}
	if s.C.Put(ctx, "prof/"+me+"/sc/"+id+"/h", sec) == nil {
		s.mu.Lock()
		for i := range s.mySC {
			if s.mySC[i].ID == id {
				s.mySC[i].Seconds = sec
			}
		}
		s.mu.Unlock()
		s.changed()
	}
}
