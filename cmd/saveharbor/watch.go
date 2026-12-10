// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package main

import (
	"strings"
	"sync"
	"time"

	"saveharbor/internal/core"
	"saveharbor/internal/winx"
)

// Oyun içi save yakalama.
//
// Dakikada bir klasör taramak yerine Windows'un dosya bildirimleri (ReadDirectoryChangesW)
// kullanılır: oyun açılınca sadece o oyunun save klasörleri izlemeye alınır, oyun bir şey
// yazmadıkça SaveHarbor hiç iş yapmaz. Oyun kaydettiğinde:
//
//  1. Olay save'le ilgili mi diye süzülür (log/önbellek dosyaları sayılmaz).
//  2. Oyun yazmayı bitirsin diye kısa bir sessizlik beklenir (liveQuiet).
//  3. Dosyaların sadece adı/boyutu/tarihine bakılır (içerik okunmaz). Değiştiyse yedek alınır.
//  4. Yedek zip'lenir ve Drive'a yüklenir; aynı oturumun önceki oyun içi yedeğinin yerine geçer.
//
// Oyun kapanınca izleme biter ve her zamanki "kapanınca yedekle" çalışır.
const (
	liveQuiet   = 15 * time.Second // son değişiklikten sonra beklenen sessizlik
	liveMaxWait = 2 * time.Minute  // hiç susmayan oyunlarda en geç bu kadar sonra bakılır
	liveMinGap  = 3 * time.Minute  // iki oyun içi yedek arasında en az bu kadar
	liveRetry   = 5 * time.Minute  // save klasörü henüz yoksa ara ara tekrar bakılır
	liveMaxDirs = 16
)

type gameWatch struct {
	id      string
	mu      sync.Mutex
	dirs    []*winx.DirWatch
	first   time.Time // bu değişiklik dalgasının başı
	lastRun time.Time
	timer   *time.Timer
	stopped bool
	stopCh  chan struct{}
}

// startWatch oyun açılınca save klasörlerini izlemeye başlar.
func (a *App) startWatch(id string) {
	set := a.settings()
	g, ok := a.game(id)
	if !ok || !set.LiveBackup || !set.AutoBackup || !g.AutoBackup || len(effectiveRules(g)) == 0 {
		return
	}
	a.watchMu.Lock()
	if _, exists := a.watches[id]; exists {
		a.watchMu.Unlock()
		return
	}
	// Açılışta oyunlar ayar dosyası vb. yazar; ilk oyun içi yedek en erken bir dakika sonra.
	w := &gameWatch{id: id, stopCh: make(chan struct{}), lastRun: time.Now().Add(time.Minute - liveMinGap)}
	a.watches[id] = w
	a.watchMu.Unlock()

	// Oyun açılırken var olan save'in parmak izini al: ilk değişiklik ondan ayırt edilsin.
	go func() {
		if items, err := a.collect(g); err == nil {
			a.rememberPrint(id, items)
			core.Cleanup(items)
		}
	}()
	go func() { // klasör çözümleme izleme döngüsünü bekletmesin
		if a.attachWatch(w) == 0 {
			a.retryAttach(w)
		}
	}()
}

// attachWatch izleyicileri kurar; kaç klasör izlendiğini döndürür.
func (a *App) attachWatch(w *gameWatch) int {
	g, ok := a.game(w.id)
	if !ok {
		return 0
	}
	targets := core.WatchTargets(effectiveRules(g), a.vars(g), liveMaxDirs)
	var dirs []*winx.DirWatch
	for _, t := range targets {
		t := t
		dw, err := winx.WatchDir(t.Dir, t.Subtree, func(rel string) {
			if t.Relevant(rel) {
				a.saveTouched(w)
			}
		})
		if err == nil {
			dirs = append(dirs, dw)
		}
	}
	w.mu.Lock()
	if w.stopped {
		w.mu.Unlock()
		for _, d := range dirs {
			d.Close()
		}
		return 0
	}
	old := w.dirs
	w.dirs = dirs
	w.mu.Unlock()
	for _, d := range old {
		d.Close()
	}
	return len(dirs)
}

// retryAttach oyun hiç kayıt almadığı için klasör yoksa birkaç dakikada bir tekrar dener.
func (a *App) retryAttach(w *gameWatch) {
	t := time.NewTicker(liveRetry)
	defer t.Stop()
	for {
		select {
		case <-w.stopCh:
			return
		case <-a.quitCh:
			return
		case <-t.C:
		}
		if a.attachWatch(w) > 0 {
			a.saveTouched(w) // klasör yeni oluştuysa içinde save olabilir
			return
		}
	}
}

// saveTouched bir save değişikliği geldiğinde zamanlayıcıyı kurar/erteler.
func (a *App) saveTouched(w *gameWatch) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stopped {
		return
	}
	now := time.Now()
	if w.first.IsZero() {
		w.first = now
	}
	due := now.Add(liveQuiet)
	if limit := w.first.Add(liveMaxWait); due.After(limit) {
		due = limit
	}
	if gap := w.lastRun.Add(liveMinGap); due.Before(gap) {
		due = gap
	}
	d := time.Until(due)
	if d < 0 {
		d = 0
	}
	if w.timer == nil {
		w.timer = time.AfterFunc(d, func() { a.watchFire(w) })
	} else {
		w.timer.Reset(d)
	}
}

func (a *App) watchFire(w *gameWatch) {
	w.mu.Lock()
	if w.stopped {
		w.mu.Unlock()
		return
	}
	w.first = time.Time{}
	w.lastRun = time.Now()
	w.mu.Unlock()
	a.liveBackup(w.id)
}

// liveBackup oyun açıkken yakalanan değişikliği yedekler (gerçekten değiştiyse).
func (a *App) liveBackup(id string) {
	g, ok := a.game(id)
	if !ok {
		return
	}
	items, err := a.collectAll(g) // Minecraft: boyut sınırı her dünyaya ayrı uygulanır
	if err != nil {
		return
	}
	pr := core.QuickPrint(items)
	core.Cleanup(items)
	if len(items) == 0 || pr == a.lastPrint(id) {
		return // sadece save dışı dosyalar (log vb.) değişmiş
	}
	// Hata olursa (ör. oyun save dosyasını o an kilitli tutuyorsa) bildirim gösterme:
	// bir sonraki kayıtta ya da oyun kapanınca alınan yedekte tekrar denenir.
	if err := a.backupGame(id, "oyun-ici"); err != nil && err != core.ErrTooBig {
		a.setBusy(id, "")
	}
}

// stopWatch oyun kapanınca izlemeyi bitirir (bekleyen yakalama varsa kapanış yedeği onu da kapsar).
func (a *App) stopWatch(id string) {
	a.watchMu.Lock()
	w := a.watches[id]
	delete(a.watches, id)
	a.watchMu.Unlock()
	if w == nil {
		return
	}
	w.mu.Lock()
	w.stopped = true
	if w.timer != nil {
		w.timer.Stop()
	}
	dirs := w.dirs
	w.dirs = nil
	w.mu.Unlock()
	close(w.stopCh)
	for _, d := range dirs {
		d.Close()
	}
}

// endSession oyun oturumunun oyun içi yedek kaydını kapatır (kapanış yedeğinden sonra).
func (a *App) endSession(id string) {
	a.watchMu.Lock()
	delete(a.session, id)
	for k := range a.session { // 0.9.6: Minecraft'ta her dünyanın kendi kaydı ("oyun|dünya")
		if strings.HasPrefix(k, id+"|") {
			delete(a.session, k)
		}
	}
	a.watchMu.Unlock()
}

func (a *App) stopAllWatches() {
	a.watchMu.Lock()
	ids := make([]string, 0, len(a.watches))
	for id := range a.watches {
		ids = append(ids, id)
	}
	a.watchMu.Unlock()
	for _, id := range ids {
		a.stopWatch(id)
	}
}

func (a *App) rememberPrint(id string, items []core.FileItem) {
	pr := core.QuickPrint(items)
	a.watchMu.Lock()
	a.prints[id] = pr
	a.watchMu.Unlock()
}

func (a *App) lastPrint(id string) string {
	a.watchMu.Lock()
	defer a.watchMu.Unlock()
	return a.prints[id]
}

// watchedDirs arayüz için: oyun şu an kaç klasörü izliyor.
func (a *App) watchedDirs(id string) (int, bool) {
	a.watchMu.Lock()
	w := a.watches[id]
	a.watchMu.Unlock()
	if w == nil {
		return 0, false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.dirs), true
}
