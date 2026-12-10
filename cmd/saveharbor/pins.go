// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"saveharbor/internal/core"
	"saveharbor/internal/gdrive"
	"saveharbor/internal/i18n"
	"saveharbor/internal/winx"
)

// Sabitleme, sınır değişikliği ve dışa aktarma (0.9.6).

func validBackupName(name string) bool {
	return validName(name) && strings.HasSuffix(strings.ToLower(name), ".zip")
}

// hPin bir yedeği sabitler ya da sabitlemesini kaldırır. Sabitleme bu bilgisayarda ve Drive'daki
// kopyada (appProperties shPin) tutulur; diğer bilgisayarlar Drive'dan öğrenir.
func (a *App) hPin(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Name    string `json:"name"`
		CloudID string `json:"cloudId"`
		Version string `json:"version"` // sürüm klasörü (yerelde olmayan Drive yedeği için)
		World   string `json:"world"`
		Pin     bool   `json:"pin"`
	}
	readBody(r, &b)
	id := r.PathValue("id")
	g, found := a.game(id)
	if !found {
		writeErr(w, errGameNotFound)
		return
	}
	if !validBackupName(b.Name) || (b.CloudID != "" && !reDriveID.MatchString(b.CloudID)) || (b.World != "" && !validName(b.World)) {
		writeErr(w, i18n.E("invalid backup"))
		return
	}
	bucket := ""
	if m, err := core.ReadMeta(filepath.Join(a.backupDir(id), b.Name)); err == nil {
		bucket = metaBucket(m)
	} else if b.World != "" {
		bucket = core.SlotKey(core.VersionFolder(b.Version), b.World)
	}
	limit := a.keepLimit(g)
	if b.Pin && !isPinned(g, b.Name) && !g.PinsOutside && pinCount(g, bucket) >= limit {
		writeErr(w, i18n.Errf("all %d backups here are already pinned. Unpin one, raise the limit or let pinned backups not count", limit))
		return
	}
	a.update(id, func(g *Game) {
		if b.Pin {
			if g.Pins == nil {
				g.Pins = map[string]string{}
			}
			g.Pins[b.Name] = bucket
		} else {
			delete(g.Pins, b.Name)
		}
	})
	a.save()
	driveErr := ""
	if a.drive.SignedIn() && a.drive.DriveGranted() {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		var ids []string
		if b.CloudID != "" {
			ids = []string{b.CloudID}
		} else if fs, err := a.drive.FindByName(ctx, b.Name); err == nil {
			for _, f := range fs {
				ids = append(ids, f.ID)
			}
		}
		val := "0"
		if b.Pin {
			val = "1"
		}
		for _, fid := range ids {
			if err := a.drive.SetProps(ctx, fid, map[string]string{"shPin": val}); err != nil {
				driveErr = i18n.T("Couldn't update the backup on Drive; try again in a moment.")
			}
		}
	}
	g, _ = a.game(id)
	n := pinCount(g, bucket)
	warn, full := core.LimitStatus(limit, n, g.PinsOutside)
	a.limitNote.Store(id+"|"+bucket, a.limitState(g, bucket)) // arayüz bu uyarıyı kendisi gösterir
	writeJSON(w, map[string]any{"ok": true, "pinned": b.Pin, "count": n, "limit": limit, "warn": warn, "full": full,
		"outside": g.PinsOutside, "driveErr": driveErr})
}

// applyLimit sınır ya da sabitleme kuralı değişince yedekleri hemen buna göre temizler (sabitliler kalır).
func (a *App) applyLimit(id string) {
	mu := a.jobMutex(id)
	mu.Lock()
	defer mu.Unlock()
	a.pruneLocal(id)
	g, ok := a.game(id)
	if !ok || !a.drive.SignedIn() || !a.drive.DriveGranted() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	files, root, err := a.cloudTree(ctx, g)
	if err != nil || root == "" {
		return
	}
	a.syncPins(ctx, id, files)
	g, _ = a.game(id)
	groups := map[string][]gdrive.File{}
	for _, f := range files {
		groups[f.Folder] = append(groups[f.Folder], f.File)
	}
	total := 0
	for _, grp := range groups {
		total += len(a.pruneCloudFiles(ctx, g, grp))
	}
	a.update(id, func(g *Game) { g.CloudCount, g.CloudChecked = total, time.Now() })
	a.save()
}

// hExport bir yedeği kullanıcının seçtiği klasöre kaydeder (Drive'daysa indirir). Sabitli yedekler
// sınıra yaklaşınca önerilen "elle yedek": Drive'dan ve SaveHarbor'dan bağımsız bir kopya.
func (a *App) hExport(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Source string `json:"source"` // local | cloud
		Ref    string `json:"ref"`
	}
	readBody(r, &b)
	id := r.PathValue("id")
	g, found := a.game(id)
	if !found {
		writeErr(w, errGameNotFound)
		return
	}
	if (b.Source == "local" && !validBackupName(b.Ref)) || (b.Source == "cloud" && !reDriveID.MatchString(b.Ref)) || (b.Source != "local" && b.Source != "cloud") {
		writeErr(w, i18n.E("invalid backup"))
		return
	}
	dir := winx.PickFolder(a.hwnd, i18n.Tf("Choose where to save the %s backup", g.Name), a.vars(g)["winDocuments"])
	if dir == "" {
		writeJSON(w, map[string]any{"cancelled": true})
		return
	}
	unique := func(name string) string {
		base := strings.TrimSuffix(name, ".zip")
		p := filepath.Join(dir, name)
		for i := 2; isFile(p); i++ {
			p = filepath.Join(dir, fmt.Sprintf("%s-%d.zip", base, i))
		}
		return p
	}
	var dst string
	if b.Source == "local" {
		src := filepath.Join(a.backupDir(id), b.Ref)
		if !isFile(src) {
			writeErr(w, i18n.E("backup not found"))
			return
		}
		dst = unique(b.Ref)
		if err := copyFile(src, dst); err != nil {
			os.Remove(dst)
			writeErr(w, err)
			return
		}
	} else {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Minute)
		defer cancel()
		f, err := a.drive.Get(ctx, b.Ref)
		if err != nil {
			writeErr(w, err)
			return
		}
		name := filepath.Base(f.Name)
		if !validBackupName(name) {
			name = core.SafeName(g.Name, "backup") + ".zip"
		}
		dst = unique(name)
		if _, err := a.drive.DownloadVerified(ctx, b.Ref, dst); err != nil {
			os.Remove(dst)
			writeErr(w, err)
			return
		}
	}
	writeJSON(w, map[string]any{"ok": true, "path": dst})
}
