// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package main

import (
	"bytes"
	"crypto/subtle"
	"image"
	"image/jpeg"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"saveharbor/internal/winx"
)

// Save zaman çizelgesi (0.9.1): her yedeğin yanına oyundan küçük bir ekran görüntüsü.
//
// Görüntü sadece oyunun penceresi öndeyken alınır (başka bir pencere ya da masaüstü
// yakalanmasın) ve sadece bu bilgisayarda, yedeğin yanında "<yedek>.zip.jpg" olarak durur;
// Drive'a yüklenmez. Ayarlar → Yedekleme'den kapatılabilir.

const (
	shotWidth    = 640              // küçük kare: zaman çizelgesinde tanımak için yeter
	shotEvery    = 90 * time.Second // oyun öndeyken en fazla bu sıklıkla yakalanır
	shotMaxAge   = 45 * time.Minute // oyun kapanınca alınan yedek için en eski kabul edilen görüntü
	shotQuality  = 78
	shotMinLight = 6 // ortalama parlaklık bunun altındaysa (siyah ekran) görüntü sayılmaz
)

type gameShot struct {
	jpg []byte
	at  time.Time
}

// noteRunPIDs izleme döngüsünden: hangi oyun hangi süreçlerle açık.
func (a *App) noteRunPIDs(m map[string]map[uint32]bool) {
	a.shotMu.Lock()
	a.runPIDs = m
	a.shotMu.Unlock()
}

// maybeShots izleme döngüsünden çağrılır: öndeki pencere açık oyunlardan birinin ise ara ara yakalar.
func (a *App) maybeShots() {
	if a.settings().NoShots {
		return
	}
	hwnd, pid := winx.ForegroundWindow()
	if hwnd == 0 || pid == 0 {
		return
	}
	a.shotMu.Lock()
	id := ""
	for gid, pids := range a.runPIDs {
		if pids[pid] {
			id = gid
			break
		}
	}
	last := a.shots[id]
	a.shotMu.Unlock()
	if id == "" || time.Since(last.at) < shotEvery {
		return
	}
	if g, ok := a.game(id); !ok || len(effectiveRules(g)) == 0 {
		return
	}
	a.captureInto(id, hwnd)
}

// captureInto pencereyi yakalar; işe yarar bir görüntüyse oyunun son görüntüsü yapar.
func (a *App) captureInto(id string, hwnd uintptr) bool {
	// Özel tam ekran (eski DirectX) oyunlarda GDI siyah verir; hiç denenmez.
	if winx.FullscreenBusy() {
		return false
	}
	img, err := winx.CaptureWindow(hwnd, shotWidth)
	if err != nil || tooDark(img) {
		return false
	}
	var buf bytes.Buffer
	if jpeg.Encode(&buf, img, &jpeg.Options{Quality: shotQuality}) != nil {
		return false
	}
	a.shotMu.Lock()
	a.shots[id] = gameShot{jpg: buf.Bytes(), at: time.Now()}
	a.shotMu.Unlock()
	return true
}

// tooDark yükleme ekranı / siyah kare mi (birkaç yüz noktadan örnekleyerek).
func tooDark(img *image.RGBA) bool {
	b := img.Bounds()
	if b.Dx() == 0 || b.Dy() == 0 {
		return true
	}
	var sum, n int
	for y := b.Min.Y; y < b.Max.Y; y += 1 + b.Dy()/24 {
		for x := b.Min.X; x < b.Max.X; x += 1 + b.Dx()/24 {
			i := img.PixOffset(x, y)
			sum += int(img.Pix[i])*3 + int(img.Pix[i+1])*6 + int(img.Pix[i+2])
			n++
		}
	}
	return n == 0 || sum/(n*10) < shotMinLight
}

// shotFor yedeğin yanına konacak görüntü: oyun öndeyse şimdi yakalanır, değilse
// bu oturumda en son yakalanan (çok eski değilse).
func (a *App) shotFor(id string) []byte {
	if a.settings().NoShots {
		return nil
	}
	if hwnd, pid := winx.ForegroundWindow(); hwnd != 0 {
		a.shotMu.Lock()
		mine := a.runPIDs[id][pid]
		a.shotMu.Unlock()
		if mine {
			a.captureInto(id, hwnd)
		}
	}
	a.shotMu.Lock()
	defer a.shotMu.Unlock()
	s := a.shots[id]
	if s.jpg == nil || time.Since(s.at) > shotMaxAge {
		return nil
	}
	return s.jpg
}

// forgetShot oturum bitince oyunun bellekteki görüntüsünü bırakır.
func (a *App) forgetShot(id string) {
	a.shotMu.Lock()
	delete(a.shots, id)
	a.shotMu.Unlock()
}

func shotPath(zip string) string { return zip + ".jpg" }

// removeBackupFile yerel yedeği ve yanındaki görüntüyü siler.
func removeBackupFile(zip string) {
	os.Remove(zip)
	os.Remove(shotPath(zip))
}

// hShot zaman çizelgesindeki küçük resim. <img> başlık gönderemediği için anahtar adreste.
func (a *App) hShot(w http.ResponseWriter, r *http.Request) {
	id, name := r.PathValue("id"), r.PathValue("name")
	if subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("t")), []byte(a.token)) != 1 || !validName(id) || name != filepath.Base(name) || !strings.HasSuffix(strings.ToLower(name), ".zip") {
		http.NotFound(w, r)
		return
	}
	b, err := os.ReadFile(shotPath(filepath.Join(a.backupDir(id), name)))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(b)
}
