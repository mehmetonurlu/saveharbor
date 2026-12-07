// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

// Package relaysrv SaveHarbor röle sunucusunun mantığıdır: Firebase kimlik
// jetonu doğrulama, bilet, oturum yuvaları, iletme, sınırlar ve STUN cevabı.
// Röle şifreli WireGuard paketlerini körlemesine iletir; içlerini göremez.
package relaysrv

import (
	"crypto"
	"crypto/hmac"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Verifier bir Firebase kimlik jetonunu doğrulayıp uid döner.
type Verifier interface {
	Verify(token string) (uid string, err error)
}

// FirebaseVerifier Firebase Authentication jetonlarını (RS256) doğrular.
type FirebaseVerifier struct {
	ProjectID string
	// Keys kid → açık anahtar; nil ise Google'dan indirilir (önbellekli).
	Keys func() (map[string]*rsa.PublicKey, error)
	Now  func() time.Time
}

// GoogleCertURL Firebase jeton imza sertifikaları.
const GoogleCertURL = "https://www.googleapis.com/robot/v1/metadata/x509/securetoken@system.gserviceaccount.com"

var errToken = errors.New("invalid token")

func b64(s string) ([]byte, error) { return base64.RawURLEncoding.DecodeString(s) }

func (v *FirebaseVerifier) Verify(tok string) (string, error) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return "", errToken
	}
	hb, err1 := b64(parts[0])
	pb, err2 := b64(parts[1])
	sig, err3 := b64(parts[2])
	if err1 != nil || err2 != nil || err3 != nil {
		return "", errToken
	}
	var h struct{ Alg, Kid string }
	if json.Unmarshal(hb, &h) != nil || h.Alg != "RS256" {
		return "", errToken
	}
	keys, err := v.keys()
	if err != nil {
		return "", err
	}
	pub := keys[h.Kid]
	if pub == nil {
		return "", errToken
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if rsa.VerifyPKCS1v15(pub, crypto.SHA256, sum[:], sig) != nil {
		return "", errToken
	}
	var c struct {
		Iss string  `json:"iss"`
		Aud string  `json:"aud"`
		Sub string  `json:"sub"`
		Exp float64 `json:"exp"`
		Iat float64 `json:"iat"`
	}
	if json.Unmarshal(pb, &c) != nil {
		return "", errToken
	}
	now := time.Now
	if v.Now != nil {
		now = v.Now
	}
	t := float64(now().Unix())
	if c.Aud != v.ProjectID || c.Iss != "https://securetoken.google.com/"+v.ProjectID ||
		c.Sub == "" || len(c.Sub) > 128 || c.Exp < t || c.Iat > t+300 {
		return "", errToken
	}
	return c.Sub, nil
}

var (
	certMu    sync.Mutex
	certCache map[string]*rsa.PublicKey
	certUntil time.Time
)

func (v *FirebaseVerifier) keys() (map[string]*rsa.PublicKey, error) {
	if v.Keys != nil {
		return v.Keys()
	}
	certMu.Lock()
	defer certMu.Unlock()
	if certCache != nil && time.Now().Before(certUntil) {
		return certCache, nil
	}
	cl := &http.Client{Timeout: 10 * time.Second}
	resp, err := cl.Get(GoogleCertURL)
	if err != nil {
		if certCache != nil {
			return certCache, nil
		}
		return nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	m, err := ParseCertMap(b)
	if err != nil {
		return nil, err
	}
	certCache = m
	certUntil = time.Now().Add(time.Hour)
	if cc := resp.Header.Get("Cache-Control"); strings.Contains(cc, "max-age=") {
		s := cc[strings.Index(cc, "max-age=")+8:]
		if i := strings.IndexAny(s, ", "); i >= 0 {
			s = s[:i]
		}
		if n, err := strconv.Atoi(s); err == nil && n > 60 {
			certUntil = time.Now().Add(time.Duration(n) * time.Second)
		}
	}
	return m, nil
}

// ParseCertMap {"kid": "-----BEGIN CERTIFICATE-----..."} JSON'unu çözer.
func ParseCertMap(b []byte) (map[string]*rsa.PublicKey, error) {
	var raw map[string]string
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, err
	}
	out := map[string]*rsa.PublicKey{}
	for kid, p := range raw {
		blk, _ := pem.Decode([]byte(p))
		if blk == nil {
			continue
		}
		c, err := x509.ParseCertificate(blk.Bytes)
		if err != nil {
			continue
		}
		if k, ok := c.PublicKey.(*rsa.PublicKey); ok {
			out[kid] = k
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no certificate")
	}
	return out, nil
}

// --- bilet: [uidUz(1) uid][bitiş unix(8)][HMAC-SHA256 ilk 16 bayt] ---

// MakeTicket sunucu sırrıyla bilet üretir.
func MakeTicket(secret []byte, uid string, exp time.Time) []byte {
	b := []byte{byte(len(uid))}
	b = append(b, uid...)
	b = binary.BigEndian.AppendUint64(b, uint64(exp.Unix()))
	mac := hmac.New(sha256.New, secret)
	mac.Write(b)
	return append(b, mac.Sum(nil)[:16]...)
}

// CheckTicket bileti doğrular, uid döner.
func CheckTicket(secret, t []byte, now time.Time) (string, bool) {
	if len(t) < 1+8+16 {
		return "", false
	}
	l := int(t[0])
	if len(t) != 1+l+8+16 || l == 0 {
		return "", false
	}
	body := t[:1+l+8]
	mac := hmac.New(sha256.New, secret)
	mac.Write(body)
	if !hmac.Equal(mac.Sum(nil)[:16], t[1+l+8:]) {
		return "", false
	}
	if int64(binary.BigEndian.Uint64(t[1+l:])) < now.Unix() {
		return "", false
	}
	return string(t[1 : 1+l]), true
}

// TicketKey biletin sahiplik anahtarı: bilet şifreli cevapla birlikte sadece sahibine gider.
// Bind isteği bu anahtarla imzalanır; yoldan bileti gören biri onu başka bir adresten kullanamaz.
func TicketKey(secret, ticket []byte) []byte {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("SaveHarbor ticket key"))
	mac.Write(ticket)
	return mac.Sum(nil)
}

// CookieLife adres çerezinin geçerlilik aralığı (iki pencere kabul edilir).
const CookieLife = 30 * time.Second

// Cookie isteğin geldiği adrese bağlı çerez (adres sahteciliğine karşı; DTLS/QUIC'teki gibi).
func Cookie(secret []byte, from netip.AddrPort, sid [8]byte, ticket []byte, now time.Time, back int) []byte {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("SaveHarbor cookie"))
	a, _ := from.MarshalBinary()
	mac.Write(a)
	mac.Write(sid[:])
	mac.Write(ticket)
	mac.Write(binary.BigEndian.AppendUint64(nil, uint64(now.Unix()/int64(CookieLife/time.Second)-int64(back))))
	return mac.Sum(nil)[:16]
}
