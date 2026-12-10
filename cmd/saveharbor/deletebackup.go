// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package main

import (
	"context"
	"net/http"
	"path/filepath"
	"time"

	"saveharbor/internal/i18n"
)

// Yedek silme (1.1.1): save zaman çizelgesindeki bir yedeği bu bilgisayardan, Drive'dan ya da ikisinden siler.
//
//   - Sabitlenmiş yedek silinmez: önce sabitlemenin kaldırılması gerekir (yanlışlıkla silinmesin).
//   - Drive'daki kopya kalıcı silinmez, Drive'ın çöp kutusuna gider (Drive onu 30 gün sonra kendisi siler).
//   - Drive'da yalnızca zaman çizelgesinin gösterdiği dosya (kimliği ve adı birlikte) silinir; adla arama yapılmaz.
//   - Yedeğin işi (yedekleme/yükleme) sürerken silinmesin diye oyunun iş kilidi tutulur.

// deleteWhere hangi kopyaların silineceği.
func deleteWhere(where string) (local, cloud, ok bool) {
	switch where {
	case "local":
		return true, false, true
	case "cloud":
		return false, true, true
	case "both":
		return true, true, true
	}
	return false, false, false
}

func (a *App) hDeleteBackup(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Name    string `json:"name"`    // yedeğin dosya adı (yerelde ve Drive'da aynı)
		CloudID string `json:"cloudId"` // Drive'daki kopyanın kimliği (varsa)
		Where   string `json:"where"`   // local | cloud | both
	}
	readBody(r, &b)
	id := r.PathValue("id")
	g, found := a.game(id)
	if !found {
		writeErr(w, errGameNotFound)
		return
	}
	delLocal, delCloud, okWhere := deleteWhere(b.Where)
	if !okWhere || !validBackupName(b.Name) || (b.CloudID != "" && !reDriveID.MatchString(b.CloudID)) || (delCloud && b.CloudID == "") {
		writeErr(w, i18n.E("invalid backup"))
		return
	}
	if isPinned(g, b.Name) {
		writeErr(w, i18n.E("this backup is pinned; unpin it first, then delete it"))
		return
	}

	mu := a.jobMutex(id)
	mu.Lock()
	defer mu.Unlock()

	localGone := false
	if delLocal {
		p := filepath.Join(a.backupDir(id), b.Name)
		if isFile(p) {
			removeBackupFile(p)
			localGone = !isFile(p)
			if !localGone {
				writeErr(w, i18n.E("couldn't delete the backup on this PC; it may be in use"))
				return
			}
		}
		a.update(id, func(g *Game) {
			g.UploadQueue = removeName(g.UploadQueue, b.Name) // silinen yedek sonradan Drive'a yüklenmesin
			if slotGame(g) {
				g.PendingUpload = len(g.UploadQueue) > 0
			}
		})
	}

	cloudGone := false
	if delCloud {
		if !a.drive.SignedIn() || !a.drive.DriveGranted() {
			a.save()
			writeErr(w, i18n.E("connect Google Drive to delete the copy there"))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		f, err := a.drive.Get(ctx, b.CloudID)
		if err != nil {
			a.save()
			writeErr(w, err)
			return
		}
		if filepath.Base(f.Name) != b.Name {
			a.save()
			writeErr(w, i18n.E("invalid backup"))
			return
		}
		if err := a.drive.Trash(ctx, b.CloudID); err != nil {
			a.save()
			writeErr(w, i18n.E("couldn't delete the backup on Drive; try again in a moment"))
			return
		}
		cloudGone = true
		a.update(id, func(g *Game) {
			if g.CloudCount > 0 {
				g.CloudCount--
			}
			g.CloudChecked = time.Time{} // sayı ve "en yeni" bilgisi bir sonraki listede yeniden okunur
		})
	}
	a.save()
	writeJSON(w, map[string]any{"ok": true, "local": localGone, "cloud": cloudGone})
}
