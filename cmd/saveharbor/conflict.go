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
	"strings"
	"time"

	"saveharbor/internal/core"
	"saveharbor/internal/gdrive"
	"saveharbor/internal/i18n"
)

// Save çakışması (0.9.1).
//
// Örnek: Masaüstünde oynadın, save Drive'a gitti. Sonra dizüstünde Drive'dan indirmeden oynadın.
// Dizüstü kendi (daha eski ilerlemeli) save'ini yüklemek istediğinde, Drive'da onun hiç görmediği,
// başka bir bilgisayardan gelmiş daha yeni bir save olduğunu fark eder ve sormadan yüklemez.
// İki save de kaybolmaz: biri Drive'da, diğeri bu bilgisayarın yedeklerinde durur.

var errConflict = i18n.E("Drive has a newer save from another PC")

// findConflict Drive klasöründeki en yeni yedek başka bir bilgisayardan gelmiş ve bu bilgisayarın
// eşitlendiği andan daha yeniyse onu döndürür.
func (a *App) findConflict(ctx context.Context, folder string, g *Game, host string) (*CloudConflict, error) {
	return a.findConflictIn(ctx, folder, core.SyncState{Host: host, LocalHash: g.LastBackupHash, BaseHash: g.CloudBaseHash,
		BaseAt: g.CloudBaseAt, LastUploadAt: g.LastUploadAt}, g.LastBackupAt)
}

// findConflictIn findConflict'in herhangi bir Drive klasörü için olanı (0.9.6: Minecraft'ta her dünya klasörü).
func (a *App) findConflictIn(ctx context.Context, folder string, st core.SyncState, localAt time.Time) (*CloudConflict, error) {
	files, err := a.drive.List(ctx, folder)
	if err != nil {
		return nil, err
	}
	var latest *gdrive.File
	var latestAt time.Time
	for i := range files {
		f := &files[i]
		if !strings.HasSuffix(strings.ToLower(f.Name), ".zip") {
			continue
		}
		at := cloudTime(*f)
		if latest == nil || at.After(latestAt) {
			latest, latestAt = f, at
		}
	}
	if latest == nil {
		return nil, nil
	}
	machine, hash := latest.AppProperties["shMachine"], latest.AppProperties["shHash"]
	if !core.CloudConflict(core.CloudState{Machine: machine, Hash: hash, Created: latestAt}, st) {
		return nil, nil
	}
	return &CloudConflict{ID: latest.ID, Name: latest.Name, Created: latestAt, Machine: machine,
		Size: latest.Size(), Hash: hash, LocalAt: localAt}, nil
}

// setConflict çakışmayı oyuna yazar ve (bu çakışma için bir kez) haber verir.
func (a *App) setConflict(id string, c *CloudConflict) {
	if c == nil {
		return
	}
	notify := false
	var name string
	a.update(id, func(g *Game) {
		name = g.Name
		if g.Conflict == nil || g.Conflict.ID != c.ID {
			c.Found = time.Now()
			g.Conflict = c
		}
		if !g.Conflict.Notified {
			g.Conflict.Notified, notify = true, true
		}
	})
	a.save()
	if notify && c.World != "" {
		a.emit("error", id, i18n.Tf("%s: Drive has a newer save of the world \"%s\" (%s) from another PC (%s, %s). Nothing was overwritten. Open the game's page to choose which save to keep.",
			name, c.WorldName, c.Version, c.Machine, c.Created.Local().Format(i18n.T("Jan 2, 2006 15:04"))))
	} else if notify {
		a.emit("error", id, i18n.Tf("%s: Drive has a newer save from another PC (%s, %s). Nothing was overwritten. Open the game's page to choose which save to keep.",
			name, c.Machine, c.Created.Local().Format(i18n.T("Jan 2, 2006 15:04"))))
	}
}

// hConflict kullanıcının seçimi: "pc" bu bilgisayardakini yükle, "drive" Drive'dakini indir.
func (a *App) hConflict(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Keep string `json:"keep"`
	}
	readBody(r, &b)
	id := r.PathValue("id")
	g, found := a.game(id)
	if !found {
		writeErr(w, errGameNotFound)
		return
	}
	c := g.Conflict
	if c == nil {
		writeJSON(w, ok())
		return
	}
	switch {
	case b.Keep == "pc" && c.World != "":
		// 0.9.6 (Minecraft): sadece o dünya. Bu bilgisayardaki dünyanın şu anki halinden yeni bir yedek alınıp
		// yüklenir; dünya bu bilgisayarda yoksa bekleyen yedeği yüklenir.
		a.update(id, func(g *Game) {
			st := worldState(g, c.World)
			st.CloudBaseHash, st.CloudBaseAt = c.Hash, c.Created
			g.Conflict = nil
		})
		a.save()
		go func() {
			if err := a.backupGameOnly(id, "manual", c.World); err != nil {
				a.uploadPending(id)
			}
		}()
	case b.Keep == "pc":
		// Drive'daki yedek silinmez; zaman çizelgesinde eski bir yedek olarak durur.
		a.update(id, func(g *Game) {
			g.CloudBaseHash, g.CloudBaseAt = c.Hash, c.Created
			g.Conflict = nil
		})
		a.save()
		// 0.9.2: bekleyen yedek, Drive'daki diğer save'den ESKİ tarihli olabilir; öyle yüklenirse Drive'da
		// "en yeni" yine diğer bilgisayarınki kalır ve bir sonraki Oyna'da onu indirmeyi önerir. Bu yüzden
		// bu bilgisayarın şu anki save'inden yeni bir yedek alınır (tarihi şimdi); save bulunamazsa
		// bekleyen yedek yüklenir.
		go func() {
			err := a.backupGame(id, "manual")
			if err == nil {
				return
			}
			if g.LastBackupFile != "" && isFile(filepath.Join(a.backupDir(id), g.LastBackupFile)) {
				a.update(id, func(g *Game) { g.PendingUpload = true })
				a.uploadPending(id)
				return
			}
			a.emit("error", id, err.Error())
		}()
	case b.Keep == "drive":
		if _, running := a.isRunning(id); running {
			writeErr(w, i18n.E("can't restore a save while the game is running; close the game first"))
			return
		}
		if !reDriveID.MatchString(c.ID) {
			writeErr(w, i18n.E("invalid backup"))
			return
		}
		if err := a.restoreCloud(id, c.ID); err != nil { // önce mevcut save "geri al" yedeğine alınır
			writeErr(w, err)
			return
		}
	default:
		writeErr(w, i18n.E("invalid choice"))
		return
	}
	writeJSON(w, ok())
}
