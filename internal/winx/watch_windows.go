// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package winx

import (
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// DirWatch bir klasörü Windows'un dosya değişikliği bildirimleriyle (ReadDirectoryChangesW) izler.
// Klasörde bir şey değişmedikçe hiç işlemci kullanmaz: iş parçacığı çekirdekte bekler,
// Windows değişiklik olunca uyandırır. Tarama ya da zamanlayıcı yoktur.
type DirWatch struct {
	h      windows.Handle
	ev     windows.Handle
	ov     *windows.Overlapped // çekirdek bu adrese yazar; yığında değil, öbekte durmalı
	buf    []byte
	closed atomic.Bool
	done   chan struct{}
	once   sync.Once
	hmu    sync.Mutex // h kapatılırken CancelIoEx'in kapanmış (başka şeye verilmiş) tutamağa gitmesin
	hgone  bool
}

const watchMask = windows.FILE_NOTIFY_CHANGE_FILE_NAME | windows.FILE_NOTIFY_CHANGE_DIR_NAME |
	windows.FILE_NOTIFY_CHANGE_SIZE | windows.FILE_NOTIFY_CHANGE_LAST_WRITE | windows.FILE_NOTIFY_CHANGE_CREATION

// WatchDir klasörü izlemeye başlar. fn her değişiklikte klasöre göre göreli yolla çağrılır;
// bildirimler sığmayıp taştığında (çok fazla değişiklik) rel boş gelir.
func WatchDir(dir string, subtree bool, fn func(rel string)) (*DirWatch, error) {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p, windows.FILE_LIST_DIRECTORY,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return nil, err
	}
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	w := &DirWatch{h: h, ev: ev, ov: new(windows.Overlapped), buf: make([]byte, 64*1024), done: make(chan struct{})}
	go w.loop(subtree, fn)
	return w, nil
}

func (w *DirWatch) loop(subtree bool, fn func(string)) {
	defer close(w.done)
	defer windows.CloseHandle(w.ev)
	defer func() {
		w.hmu.Lock()
		w.hgone = true
		windows.CloseHandle(w.h)
		w.hmu.Unlock()
	}()
	for !w.closed.Load() {
		*w.ov = windows.Overlapped{HEvent: w.ev}
		_ = windows.ResetEvent(w.ev)
		if err := windows.ReadDirectoryChanges(w.h, &w.buf[0], uint32(len(w.buf)), subtree, watchMask, nil, w.ov, 0); err != nil {
			return // klasör silindi ya da erişim kalmadı
		}
		var n uint32
		if err := windows.GetOverlappedResult(w.h, w.ov, &n, true); err != nil {
			return // Close() ile iptal edildi (ERROR_OPERATION_ABORTED) ya da klasör gitti
		}
		if w.closed.Load() {
			return
		}
		if n == 0 { // tampon taştı: ne değiştiğini bilmiyoruz, "bir şey değişti" de
			fn("")
			continue
		}
		off := uint32(0)
		for {
			if off+12 > n {
				break
			}
			info := (*windows.FileNotifyInformation)(unsafe.Pointer(&w.buf[off]))
			nameLen := info.FileNameLength / 2
			if off+12+info.FileNameLength <= n && nameLen > 0 {
				name := unsafe.Slice(&info.FileName, nameLen)
				fn(windows.UTF16ToString(name))
			}
			if info.NextEntryOffset == 0 {
				break
			}
			off += info.NextEntryOffset
		}
	}
}

// Close izlemeyi bitirir.
func (w *DirWatch) Close() {
	w.once.Do(func() {
		w.closed.Store(true)
		for i := 0; i < 20; i++ {
			w.hmu.Lock()
			if !w.hgone {
				_ = windows.CancelIoEx(w.h, nil)
			}
			w.hmu.Unlock()
			select {
			case <-w.done:
				return
			case <-time.After(100 * time.Millisecond):
			}
		}
	})
}
