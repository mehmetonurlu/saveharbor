// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package p2p

import (
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"

	"golang.org/x/crypto/blake2s"
	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/crypto/curve25519"

	"saveharbor/internal/i18n"
)

// Bilet isteği şifreli gider (0.9.4). Firebase kimlik jetonu bir saat boyunca kullanıcının
// veritabanı hesabıdır; düz UDP'de aynı ağdaki biri ya da sahte bir DNS cevabı onu yakalayabilirdi.
//
//   istemci → röle: "SHRS" + geçiciAçıkAnahtar(32) + AEAD(jeton)    (nonce 0)
//   röle → istemci: "SHRs" + nonce(12) + AEAD(bilet)              (rastgele nonce)
//
// Anahtar = BLAKE2s(etiket ‖ X25519(geçici, röle) ‖ geçiciAçık ‖ röleAçık). Röle açık anahtarı
// Firebase cfg/net'ten gelir (sadece konsoldan yazılır). Her istek yeni geçici anahtar kullanır,
// bu yüzden istekte sabit nonce güvenlidir. Cevap rastgele nonce kullanır: istemci aynı isteği
// yeniden yollarsa röle aynı anahtarla farklı bir bilet şifreler. Bilet de şifreli döner.

// RelayKey bir röle X25519 anahtarı.
type RelayKey [32]byte

const sealLabel = "SaveHarbor relay alloc v1"

var nonceReq = make([]byte, chacha20poly1305.NonceSize)

// ParseRelayKey 64 karakter hex açık anahtarı çözer.
func ParseRelayKey(s string) (RelayKey, error) {
	var k RelayKey
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 32 {
		return k, i18n.E("bad relay key")
	}
	copy(k[:], b)
	return k, nil
}

// GenerateRelayKey röle için anahtar çifti üretir.
func GenerateRelayKey() (priv, pub RelayKey, err error) {
	if _, err = rand.Read(priv[:]); err != nil {
		return
	}
	pub, err = RelayPublic(priv)
	return
}

// RelayPublic özel anahtardan açık anahtarı hesaplar.
func RelayPublic(priv RelayKey) (RelayKey, error) {
	var pub RelayKey
	p, err := curve25519.X25519(priv[:], curve25519.Basepoint)
	if err != nil {
		return pub, err
	}
	copy(pub[:], p)
	return pub, nil
}

func sealAEAD(shared, eph, relay []byte) (cipher.AEAD, error) {
	h, _ := blake2s.New256(nil)
	h.Write([]byte(sealLabel))
	h.Write(shared)
	h.Write(eph)
	h.Write(relay)
	return chacha20poly1305.New(h.Sum(nil))
}

// SealAlloc şifreli bilet isteği kurar; dönen open röle cevabını ("SHRs" gövdesi) çözer.
func SealAlloc(relay RelayKey, idToken string) (pkt []byte, open func(body []byte) ([]byte, error), err error) {
	var ephPriv RelayKey
	if _, err = rand.Read(ephPriv[:]); err != nil {
		return nil, nil, err
	}
	ephPub, err := RelayPublic(ephPriv)
	if err != nil {
		return nil, nil, err
	}
	shared, err := curve25519.X25519(ephPriv[:], relay[:])
	if err != nil {
		return nil, nil, err // düşük dereceli (geçersiz) röle anahtarı
	}
	aead, err := sealAEAD(shared, ephPub[:], relay[:])
	if err != nil {
		return nil, nil, err
	}
	hdr := []byte("SHRS")
	pkt = append(append(hdr, ephPub[:]...), aead.Seal(nil, nonceReq, []byte(idToken), hdr)...)
	open = func(body []byte) ([]byte, error) {
		if len(body) < chacha20poly1305.NonceSize {
			return nil, i18n.E("bad relay answer")
		}
		ns := chacha20poly1305.NonceSize
		t, err := aead.Open(nil, body[:ns], body[ns:], []byte("SHRs"))
		if err != nil {
			return nil, i18n.E("bad relay answer")
		}
		return t, nil
	}
	return pkt, open, nil
}

// OpenAlloc rölede "SHRS" gövdesini (geçiciAçık + şifreli jeton) çözer; dönen seal
// bileti cevap gövdesi olarak şifreler.
func OpenAlloc(priv RelayKey, body []byte) (idToken []byte, seal func(ticket []byte) []byte, err error) {
	if len(body) < 32+chacha20poly1305.Overhead {
		return nil, nil, i18n.E("short request")
	}
	eph := body[:32]
	shared, err := curve25519.X25519(priv[:], eph)
	if err != nil {
		return nil, nil, err
	}
	pub, err := RelayPublic(priv)
	if err != nil {
		return nil, nil, err
	}
	aead, err := sealAEAD(shared, eph, pub[:])
	if err != nil {
		return nil, nil, err
	}
	tok, err := aead.Open(nil, nonceReq, body[32:], []byte("SHRS"))
	if err != nil {
		return nil, nil, i18n.E("couldn't decrypt the request")
	}
	seal = func(ticket []byte) []byte {
		n := make([]byte, chacha20poly1305.NonceSize)
		_, _ = rand.Read(n)
		return aead.Seal(n, n, ticket, []byte("SHRs"))
	}
	return tok, seal, nil
}

// BindProof oturuma katılma kanıtı: bilet anahtarıyla (sadece sahibinde) çerezi imzalar.
func BindProof(ticketKey []byte, sid [8]byte, cookie []byte) []byte {
	m := hmac.New(sha256.New, ticketKey)
	m.Write([]byte("SaveHarbor bind"))
	m.Write(sid[:])
	m.Write(cookie)
	return m.Sum(nil)[:16]
}
