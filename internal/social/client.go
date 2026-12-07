// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

// Package social: SaveHarbor'un arkadaşlık ve sohbet altyapısı için Firebase istemcisi.
//
// Ayrı bir sunucu kodu yoktur. Kullanıcı SaveHarbor'a zaten Google ile giriş yaptığı için aynı
// Google anahtarıyla Firebase Authentication'a girilir (signInWithIdp), sonra Firebase Realtime
// Database'in REST arayüzü kullanılır. Değişiklikler tek bir "server-sent events" akışıyla anında
// gelir. Kimin neyi okuyup yazabileceğine Firebase'deki güvenlik kuralları karar verir
// (firebase/database.rules.json).
package social

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"saveharbor/internal/i18n"
)

// Config Firebase projesinin herkese açık istemci bilgileri (gizli değildir).
type Config struct {
	APIKey      string `json:"apiKey"`
	DatabaseURL string `json:"databaseURL"`
}

// Valid iki bilgi de girilmiş mi?
func (c Config) Valid() bool {
	u := strings.TrimSpace(c.DatabaseURL)
	return strings.TrimSpace(c.APIKey) != "" && (strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://127.0.0.1:"))
}

// TokenSource Google'dan geçerli bir erişim anahtarı ve (varsa) kimlik anahtarı verir.
type TokenSource func(ctx context.Context) (access, idToken string, err error)

// ErrNotConfigured Firebase bilgileri yok.
var ErrNotConfigured = i18n.E("social server isn't set up")

// Error veritabanından dönen hata.
type Error struct {
	Status int
	Msg    string
}

func (e *Error) Error() string { return i18n.Tf("server error (%d): %s", e.Status, e.Msg) }

// IsPermission güvenlik kuralları isteği reddetti mi?
func IsPermission(err error) bool {
	var e *Error
	return errors.As(err, &e) && (e.Status == 401 || e.Status == 403) && !strings.Contains(strings.ToLower(e.Msg), "token")
}

// Client Firebase istemcisi.
type Client struct {
	HTTP       *http.Client // kısa istekler
	StreamHTTP *http.Client // akış (zaman aşımı yok)

	// Testlerde değiştirilebilir.
	AuthURL string

	mu    sync.Mutex
	cfg   Config
	src   TokenSource
	idTok string
	uid   string
	exp   time.Time

	// Sunucu saati - bu bilgisayarın saati (0.8.1). Firebase cevaplarının Date başlığından ölçülür.
	// Davet süresi (120 sn) ve "çevrimiçi" penceresi sunucu zamanıyla yazılan değerlere bakar;
	// bilgisayarın saati yanlışsa (ör. birkaç dakika/saat ileri) davetler sessizce "süresi dolmuş"
	// sayılıyor, arkadaşlar çevrimdışı görünüyordu.
	skewMu sync.Mutex
	skew   time.Duration
	skewOK bool
}

// ServerNow sunucu saatine göre şimdiki zaman (ölçüm yoksa bilgisayarın saati).
func (c *Client) ServerNow() time.Time {
	c.skewMu.Lock()
	d := c.skew
	c.skewMu.Unlock()
	return time.Now().Add(d)
}

// noteDate bir cevabın Date başlığından saat farkını günceller. sent: isteğin yollandığı an.
func (c *Client) noteDate(h http.Header, sent time.Time) {
	t, err := http.ParseTime(h.Get("Date"))
	if err != nil {
		return
	}
	recv := time.Now()
	mid := sent.Add(recv.Sub(sent) / 2)
	d := t.Add(500 * time.Millisecond).Sub(mid) // Date saniyeye yuvarlanır: ortalama +0,5 sn
	if d > -1500*time.Millisecond && d < 1500*time.Millisecond {
		d = 0 // ölçüm hassasiyetinin altında: saat doğru kabul
	}
	c.skewMu.Lock()
	if !c.skewOK || d-c.skew > 5*time.Second || c.skew-d > 5*time.Second {
		c.skew = d // ilk ölçüm ya da saat elle değiştirildi
	} else {
		c.skew += (d - c.skew) / 4
	}
	c.skewOK = true
	c.skewMu.Unlock()
}

// New istemci oluşturur.
func New(cfg Config, src TokenSource) *Client {
	c := &Client{
		src:        src,
		HTTP:       &http.Client{Timeout: 25 * time.Second},
		StreamHTTP: &http.Client{},
		AuthURL:    "https://identitytoolkit.googleapis.com/v1/accounts:signInWithIdp",
	}
	c.SetConfig(cfg)
	return c
}

// SetConfig ayarları değiştirir (oturum sıfırlanır).
func (c *Client) SetConfig(cfg Config) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cfg.APIKey, cfg.DatabaseURL = strings.TrimSpace(cfg.APIKey), strings.TrimRight(strings.TrimSpace(cfg.DatabaseURL), "/")
	if cfg != c.cfg {
		c.cfg, c.idTok, c.uid, c.exp = cfg, "", "", time.Time{}
	}
}

// Configured Firebase bilgileri var mı?
func (c *Client) Configured() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg.Valid()
}

// UID son girişteki Firebase kullanıcı kimliği.
func (c *Client) UID() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.uid
}

// Reset oturumu unutur (Google çıkışında).
func (c *Client) Reset() {
	c.mu.Lock()
	c.idTok, c.uid, c.exp = "", "", time.Time{}
	c.mu.Unlock()
}

type idpResp struct {
	IDToken   string `json:"idToken"`
	LocalID   string `json:"localId"`
	ExpiresIn string `json:"expiresIn"`
	Error     struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// SignIn Google anahtarıyla Firebase'e girer ve kullanıcı kimliğini döner.
func (c *Client) SignIn(ctx context.Context) (string, error) {
	c.mu.Lock()
	cfg := c.cfg
	c.mu.Unlock()
	if !cfg.Valid() {
		return "", ErrNotConfigured
	}
	access, idt, err := c.src(ctx)
	if err != nil {
		return "", err
	}
	// Önce Google kimlik anahtarı (id_token), olmazsa erişim anahtarı denenir.
	var bodies []string
	if idt != "" {
		bodies = append(bodies, "id_token="+url.QueryEscape(idt)+"&providerId=google.com")
	}
	if access != "" {
		bodies = append(bodies, "access_token="+url.QueryEscape(access)+"&providerId=google.com")
	}
	var lastErr error = i18n.E("no Google key")
	for _, pb := range bodies {
		body, _ := json.Marshal(map[string]any{"postBody": pb, "requestUri": "http://localhost", "returnSecureToken": true, "returnIdpCredential": false})
		req, _ := http.NewRequestWithContext(ctx, "POST", c.AuthURL+"?key="+url.QueryEscape(cfg.APIKey), bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := c.HTTP.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		var r idpResp
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r)
		resp.Body.Close()
		if resp.StatusCode != 200 || r.IDToken == "" {
			msg := r.Error.Message
			if msg == "" {
				msg = resp.Status
			}
			lastErr = i18n.Errf("Firebase sign-in failed: %s", msg)
			continue
		}
		secs := 3600
		_, _ = fmt.Sscanf(r.ExpiresIn, "%d", &secs)
		c.mu.Lock()
		c.idTok, c.uid, c.exp = r.IDToken, r.LocalID, time.Now().Add(time.Duration(secs)*time.Second)
		c.mu.Unlock()
		return r.LocalID, nil
	}
	return "", lastErr
}

func (c *Client) token(ctx context.Context, force bool) (string, string, error) {
	c.mu.Lock()
	tok, exp, base := c.idTok, c.exp, c.cfg.DatabaseURL
	c.mu.Unlock()
	if !force && tok != "" && time.Until(exp) > 2*time.Minute {
		return tok, base, nil
	}
	if _, err := c.SignIn(ctx); err != nil {
		return "", "", err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.idTok, c.cfg.DatabaseURL, nil
}

// IDToken geçerli Firebase kimlik jetonu (röle sunucusu bununla bilet verir).
func (c *Client) IDToken(ctx context.Context) (string, error) {
	tok, _, err := c.token(ctx, false)
	return tok, err
}

func dbURL(base, path, tok string, q url.Values) string {
	var segs []string
	for _, s := range strings.Split(strings.Trim(path, "/"), "/") {
		if s != "" {
			segs = append(segs, url.PathEscape(s))
		}
	}
	if q == nil {
		q = url.Values{}
	}
	q.Set("auth", tok)
	return base + "/" + strings.Join(segs, "/") + ".json?" + q.Encode()
}

func (c *Client) do(ctx context.Context, method, path string, q url.Values, body any, out any) error {
	var raw []byte
	if body != nil {
		var err error
		if raw, err = json.Marshal(body); err != nil {
			return err
		}
	}
	for attempt := 0; attempt < 2; attempt++ {
		tok, base, err := c.token(ctx, attempt > 0)
		if err != nil {
			return err
		}
		var qq url.Values
		if q != nil {
			qq = url.Values{}
			for k, v := range q {
				qq[k] = v
			}
		}
		var rd io.Reader
		if raw != nil {
			rd = bytes.NewReader(raw)
		}
		req, err := http.NewRequestWithContext(ctx, method, dbURL(base, path, tok, qq), rd)
		if err != nil {
			return err
		}
		if raw != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		sent := time.Now()
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return err
		}
		c.noteDate(resp.Header, sent)
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if resp.StatusCode == 401 && attempt == 0 && strings.Contains(strings.ToLower(string(b)), "token") {
			continue // anahtarın süresi dolmuş: yeniden gir
		}
		if resp.StatusCode >= 300 {
			var e struct {
				Error string `json:"error"`
			}
			_ = json.Unmarshal(b, &e)
			if e.Error == "" {
				e.Error = resp.Status
			}
			return &Error{Status: resp.StatusCode, Msg: e.Error}
		}
		if out != nil {
			return json.Unmarshal(b, out)
		}
		return nil
	}
	return &Error{Status: 401, Msg: "token"}
}

// Get yoldaki veriyi okur. Yol yoksa out değişmez (JSON null).
func (c *Client) Get(ctx context.Context, path string, q url.Values, out any) error {
	return c.do(ctx, "GET", path, q, nil, out)
}

// Put yola yazar.
func (c *Client) Put(ctx context.Context, path string, v any) error {
	return c.do(ctx, "PUT", path, nil, v, nil)
}

// Update birden çok yolu tek seferde (hepsi ya da hiçbiri) günceller. nil değer siler.
func (c *Client) Update(ctx context.Context, path string, v map[string]any) error {
	if len(v) == 0 {
		return nil
	}
	return c.do(ctx, "PATCH", path, nil, v, nil)
}

// Delete yolu siler.
func (c *Client) Delete(ctx context.Context, path string) error {
	return c.do(ctx, "DELETE", path, nil, nil, nil)
}

// ServerTime yazılırken sunucu saatiyle doldurulan değer.
var ServerTime = map[string]string{".sv": "timestamp"}

// Increment sayıyı sunucuda artırır.
func Increment(n int) map[string]any { return map[string]any{".sv": map[string]int{"increment": n}} }

// Event akıştan gelen değişiklik.
type Event struct {
	Type string          // put, patch
	Path string          // "/" ile başlar
	Data json.RawMessage // yeni veri
}

// ErrAuthRevoked akış, anahtarın süresi dolduğu için kapandı (yeniden bağlanılmalı).
var ErrAuthRevoked = i18n.E("session expired")

// Stream yolu dinler; her değişiklikte fn çağrılır. Bağlantı kopunca hatayla döner.
func (c *Client) Stream(ctx context.Context, path string, fn func(Event)) error {
	tok, base, err := c.token(ctx, false)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "GET", dbURL(base, path, tok, nil), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	sent := time.Now()
	resp, err := c.StreamHTTP.Do(req)
	if err != nil {
		return err
	}
	c.noteDate(resp.Header, sent)
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(b, &e)
		if e.Error == "" {
			e.Error = resp.Status
		}
		return &Error{Status: resp.StatusCode, Msg: e.Error}
	}
	// Sunucu en geç ~30 sn'de bir "keep-alive" yollar; uzun sessizlik kopmuş bağlantı demektir.
	alive := make(chan struct{}, 1)
	done := make(chan struct{})
	defer close(done)
	go func() {
		t := time.NewTimer(90 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-alive:
				if !t.Stop() {
					select {
					case <-t.C:
					default:
					}
				}
				t.Reset(90 * time.Second)
			case <-t.C:
				resp.Body.Close()
				return
			}
		}
	}()
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64*1024), 16<<20)
	var evType string
	var data strings.Builder
	for sc.Scan() {
		select {
		case alive <- struct{}{}:
		default:
		}
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "event:"):
			evType = strings.TrimSpace(line[6:])
		case strings.HasPrefix(line, "data:"):
			data.WriteString(strings.TrimSpace(line[5:]))
		case line == "":
			t, d := evType, data.String()
			evType = ""
			data.Reset()
			switch t {
			case "put", "patch":
				var ev struct {
					Path string          `json:"path"`
					Data json.RawMessage `json:"data"`
				}
				if json.Unmarshal([]byte(d), &ev) == nil {
					fn(Event{Type: t, Path: ev.Path, Data: ev.Data})
				}
			case "auth_revoked":
				c.mu.Lock()
				c.exp = time.Time{}
				c.mu.Unlock()
				return ErrAuthRevoked
			case "cancel":
				return &Error{Status: 403, Msg: i18n.T("no permission to listen: ") + d}
			}
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := sc.Err(); err != nil {
		return err
	}
	return io.ErrUnexpectedEOF
}
