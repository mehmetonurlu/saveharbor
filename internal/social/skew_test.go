// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package social

import (
	"net/http"
	"testing"
	"time"
)

// 0.8.1: bilgisayar saati yanlışsa sunucu zamanı Date başlığından düzeltilir.
func TestServerNowSkew(t *testing.T) {
	c := &Client{}
	if d := c.ServerNow().Sub(time.Now()); d > time.Second || d < -time.Second {
		t.Fatalf("ölçüm yokken fark %v", d)
	}
	h := http.Header{}
	h.Set("Date", time.Now().Add(time.Hour).UTC().Format(http.TimeFormat))
	c.noteDate(h, time.Now())
	if d := c.ServerNow().Sub(time.Now()); d < time.Hour-2*time.Second || d > time.Hour+2*time.Second {
		t.Fatalf("1 sa ileri sunucu: fark %v", d)
	}
	// Saat düzeltildi (fark sıfıra döndü): büyük sıçrama hemen kabul edilir.
	h.Set("Date", time.Now().UTC().Format(http.TimeFormat))
	c.noteDate(h, time.Now())
	if d := c.ServerNow().Sub(time.Now()); d > 2*time.Second || d < -2*time.Second {
		t.Fatalf("saat düzelince fark %v", d)
	}
	// Bozuk başlık hiçbir şeyi değiştirmez.
	h.Set("Date", "yok")
	c.noteDate(h, time.Now())
	if d := c.ServerNow().Sub(time.Now()); d > 2*time.Second || d < -2*time.Second {
		t.Fatalf("bozuk başlıkta fark %v", d)
	}
}

// Saati 3 dk ileri olan alıcı daveti "süresi dolmuş" saymamalı (sunucu saatiyle bakılır).
func TestInviteNotExpiredWithSkewedClock(t *testing.T) {
	c := &Client{}
	h := http.Header{}
	h.Set("Date", time.Now().Add(-3*time.Minute).UTC().Format(http.TimeFormat)) // sunucu, bizden 3 dk geride
	c.noteDate(h, time.Now())
	sent := c.ServerNow().Add(-10 * time.Second).UnixMilli() // davet sunucu saatiyle 10 sn önce yazıldı
	m := CoopMsg{Offer: Offer{State: "inv", At: sent}}
	if m.Expired(c.ServerNow()) {
		t.Fatal("sunucu saatiyle 10 sn'lik davet süresi dolmuş sayıldı")
	}
	if !m.Expired(time.Now()) {
		t.Fatal("test kurgusu: yerel saatle süresi dolmuş görünmeliydi")
	}
}
