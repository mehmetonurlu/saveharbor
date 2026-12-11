// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package main

import (
	"context"

	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"saveharbor/internal/core"
	"saveharbor/internal/gdrive"
	"saveharbor/internal/i18n"
)

// driveRootName kullanıcının Drive'ında açılan ana klasör. Eski sürümlerin klasörü
// ("SaveHarbor saves - don't delete") bulunursa bu ada çevrilir, içindekiler yerinde kalır.
const driveRootName = "SaveHarbor-Don't Delete"

// sessionFiles bir oyun oturumunda alınan son "oyun içi" yedek. Oyun her kaydettiğinde yeni
// yedek bunun yerine geçer; böylece uzun bir oturum Drive'ı onlarca yedekle doldurmaz ve
// her oturumdan geriye tek (en güncel) yedek kalır.
type sessionFiles struct {
	local   string // yerel zip adı
	driveID string // Drive'a yüklendiyse dosya kimliği
}

func effectiveRules(g *Game) []string {
	ign := map[string]bool{}
	for _, r := range g.IgnoredRules {
		ign[r] = true
	}
	var out []string
	for _, r := range g.SaveRules {
		if !ign[r] {
			out = append(out, r)
		}
	}
	return append(out, g.UserRules...)
}

func safeName(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`\/:*?"<>|`, r) || r < 32 {
			return '_'
		}
		return r
	}, s)
	s = strings.TrimSpace(strings.Trim(s, ". "))
	if s == "" {
		s = "Oyun"
	}
	return s
}

func fmtSize(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

func (a *App) backupDir(id string) string { return a.path("backups", id) }

// collect oyunun şu anki yerel save dosyaları.
func (a *App) collect(g *Game) ([]core.FileItem, error) {
	set := a.settings()
	return core.Collect(effectiveRules(g), a.vars(g), int64(set.MaxBackupMB)<<20)
}

// LocalBackup yerel yedek bilgisi.
type LocalBackup struct {
	Name    string    `json:"name"`
	Created time.Time `json:"created"`
	Size    int64     `json:"size"`
	Files   int       `json:"files"`
	Reason  string    `json:"reason"`
	Hash    string    `json:"hash"`
	Machine string    `json:"machine,omitempty"`
	Play    int64     `json:"play,omitempty"` // yedek alındığında toplam oynama süresi (sn)
	Shot    bool      `json:"shot,omitempty"` // yanında ekran görüntüsü var
	// 0.9.6: sürüm/dünya bazlı yedek (Minecraft) ve sabitleme
	Version   string `json:"version,omitempty"` // sürüm klasörü ("v1.21.4")
	World     string `json:"world,omitempty"`   // dünya klasörü
	WorldName string `json:"worldName,omitempty"`
	Seed      string `json:"seed,omitempty"`
	Pinned    bool   `json:"pinned,omitempty"`
}

func (b LocalBackup) bucket() string {
	if b.World == "" {
		return ""
	}
	return core.SlotKey(b.Version, b.World)
}

func (a *App) localBackups(id string) []LocalBackup {
	g, _ := a.game(id)
	entries, _ := os.ReadDir(a.backupDir(id))
	var out []LocalBackup
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".zip") {
			continue
		}
		p := filepath.Join(a.backupDir(id), e.Name())
		info, _ := e.Info()
		lb := LocalBackup{Name: e.Name()}
		if info != nil {
			lb.Size, lb.Created = info.Size(), info.ModTime()
		}
		if m, err := core.ReadMeta(p); err == nil {
			lb.Created, lb.Files, lb.Reason, lb.Hash, lb.Machine, lb.Play = m.Created, m.Files, m.Reason, m.Hash, m.Machine, m.PlaySeconds
			if m.World != "" {
				lb.Version, lb.World, lb.WorldName, lb.Seed = core.VersionFolder(m.Version), m.World, m.WorldName, m.Seed
			}
		}
		lb.Pinned = g != nil && isPinned(g, lb.Name)
		lb.Shot = isFile(shotPath(p))
		out = append(out, lb)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created.After(out[j].Created) })
	return out
}

// pruneLocal bilgisayardaki yedekleri oyunun sınırına göre temizler (0.9.6: her kova ayrı, sabitliler kalır).
func (a *App) pruneLocal(id string) {
	g, ok := a.game(id)
	if !ok {
		return
	}
	limit := a.keepLimit(g)
	list := a.localBackups(id)
	groups := map[string][]LocalBackup{}
	safety := map[string]int{}
	var gone []string
	for _, b := range list {
		if b.Reason == "geri-yukleme-oncesi" {
			// geri yükleme öncesi güvenlik kopyalarından (her kovada) son 3'ü kalsın
			safety[b.bucket()]++
			if safety[b.bucket()] > 3 && !b.Pinned {
				removeBackupFile(filepath.Join(a.backupDir(id), b.Name))
				gone = append(gone, b.Name)
			}
			continue
		}
		groups[b.bucket()] = append(groups[b.bucket()], b)
	}
	for _, grp := range groups {
		pinned := make([]bool, len(grp))
		for i, b := range grp {
			pinned[i] = b.Pinned
		}
		for _, i := range core.PruneList(pinned, limit, g.PinsOutside) {
			removeBackupFile(filepath.Join(a.backupDir(id), grp[i].Name))
			gone = append(gone, grp[i].Name)
		}
	}
	if len(gone) > 0 && len(g.UploadQueue) > 0 {
		a.update(id, func(g *Game) {
			for _, n := range gone {
				g.UploadQueue = removeName(g.UploadQueue, n)
			}
			if slotGame(g) {
				g.PendingUpload = len(g.UploadQueue) > 0
			}
		})
	}
}

// backupGame oyunun save'lerini zip'ler; değişiklik yoksa (otomatikte) atlar. Sonra Drive'a yükler.
func (a *App) backupGame(id, reason string) error { return a.backupGameOnly(id, reason, "") }

// backupGameOnly backupGame; world boş değilse (Minecraft) sadece o dünya yedeklenir.
func (a *App) backupGameOnly(id, reason, world string) error {
	mu := a.jobMutex(id)
	mu.Lock()
	defer mu.Unlock()
	g, ok := a.game(id)
	if !ok {
		return errGameNotFound
	}
	if len(effectiveRules(g)) == 0 {
		if reason == "manual" {
			return i18n.E("this game's save location is unknown; you can point to the save folder on the Saves tab")
		}
		return nil
	}
	if slotGame(g) {
		return a.backupWorlds(g, reason, world)
	}
	// 0.9.6: sabitlenenler sınıra dahilse ve hepsi sabitliyse yeni yedek alınmaz.
	if _, full := core.LimitStatus(a.keepLimit(g), pinCount(g, ""), g.PinsOutside); full {
		a.noteLimit(g, "", "", true)
		if reason == "manual" {
			return i18n.Errf("all %d backups are pinned, so no new backup was taken. Unpin one, raise the limit or let pinned backups not count, on the Saves tab", a.keepLimit(g))
		}
		return nil
	}
	a.setBusy(id, i18n.T("Backing up save…"))
	defer a.setBusy(id, "")
	items, err := a.collect(g)
	if err == core.ErrTooBig {
		a.emit("error", id, i18n.Tf("%s: the save folder is too big and wasn't backed up. You can raise the limit in Settings or fix the save location.", g.Name))
		return err
	}
	if err != nil {
		return err
	}
	defer core.Cleanup(items)
	if len(items) == 0 {
		if reason == "manual" {
			return i18n.E("no save file found (you may not have saved in the game yet)")
		}
		return nil
	}
	hash, _ := core.Hash(items)
	a.rememberPrint(id, items)
	if hash == g.LastBackupHash && reason != "manual" {
		if g.PendingUpload {
			a.uploadPending(id)
		}
		return nil
	}
	now := time.Now()
	name := fmt.Sprintf("%s_%s.zip", safeName(g.Name), now.Format("2006-01-02_15-04-05"))
	host, _ := os.Hostname()
	dst := filepath.Join(a.backupDir(id), name)
	if err := core.WriteZip(dst, items, core.Meta{Game: g.Name, GameKey: cloudKeys(g)[0], Created: now, Machine: host, Hash: hash, Reason: reason, PlaySeconds: g.PlaySeconds}); err != nil {
		return err
	}
	if jpg := a.shotFor(id); jpg != nil {
		_ = os.WriteFile(shotPath(dst), jpg, 0o644)
	}
	a.update(id, func(g *Game) {
		g.LastBackupAt, g.LastBackupHash, g.LastBackupFile, g.PendingUpload = now, hash, name, true
	})
	a.rotateSession(id, id, name, reason)
	a.pruneLocal(id)
	if cur, ok := a.game(id); ok {
		a.noteLimit(cur, "", "", false)
	}
	a.save()
	if reason == "oyun-ici" {
		a.emit("success", id, i18n.Tf("%s saved; caught the new save (%d files, %s).", g.Name, len(items), fmtSize(core.TotalSize(items))))
	} else {
		a.emit("success", id, i18n.Tf("%s save backed up (%d files, %s).", g.Name, len(items), fmtSize(core.TotalSize(items))))
	}
	if a.drive.SignedIn() {
		a.uploadPending(id)
	}
	return nil
}

// driveRoot ana klasörü bulur/oluşturur.
func (a *App) driveRoot(ctx context.Context) (string, error) {
	set := a.settings()
	if set.DriveRootID != "" {
		if f, err := a.drive.Get(ctx, set.DriveRootID); err == nil && f.ID != "" && !f.Trashed {
			if f.Name != driveRootName {
				_ = a.drive.Rename(ctx, f.ID, driveRootName)
			}
			return f.ID, nil
		}
	}
	f, err := a.drive.FindFolder(ctx, driveRootName, "root", "shRoot", "1")
	if err != nil {
		return "", err
	}
	if f != nil && f.Name != driveRootName {
		_ = a.drive.Rename(ctx, f.ID, driveRootName) // eski sürümün klasörü: adını güncelle
	}
	if f == nil {
		f, err = a.drive.CreateFolder(ctx, driveRootName, "root", map[string]string{"shRoot": "1"})
		if err != nil {
			return "", err
		}
	}
	a.mu.Lock()
	a.data.Settings.DriveRootID = f.ID
	a.touch()
	a.mu.Unlock()
	return f.ID, nil
}

// gameFolder oyunun Drive klasörünü bulur; create=true ise yoksa oluşturur.
func (a *App) gameFolder(ctx context.Context, g *Game, create bool) (string, error) {
	root, err := a.driveRoot(ctx)
	if err != nil {
		return "", err
	}
	if g.DriveFolderID != "" {
		if f, err := a.drive.Get(ctx, g.DriveFolderID); err == nil && f.ID != "" && !f.Trashed {
			return f.ID, nil
		}
	}
	keys := cloudKeys(g)
	var found *gdrive.File
	for _, k := range keys {
		if found, err = a.drive.FindFolder(ctx, "", root, "shKey", k); err != nil {
			return "", err
		} else if found != nil {
			break
		}
	}
	if found == nil && g.CloudKey == "" { // 1.2: anahtarlı oyun (instance) başka bir oyunun aynı adlı klasörüne düşmesin
		if found, err = a.drive.FindFolder(ctx, safeName(g.Name), root, "", ""); err != nil {
			return "", err
		}
	}
	if found == nil {
		if !create {
			return "", nil
		}
		found, err = a.drive.CreateFolder(ctx, safeName(g.Name), root, map[string]string{"shKey": keys[0]})
		if err != nil {
			return "", err
		}
	}
	a.update(g.ID, func(gg *Game) { gg.DriveFolderID = found.ID })
	return found.ID, nil
}

// uploadPending son yerel yedeği Drive'a yükler ve eski bulut yedeklerini temizler.
func (a *App) uploadPending(id string) {
	if !a.drive.SignedIn() || !a.drive.DriveGranted() {
		return // Drive izni yoksa arayüz zaten uyarıyor; her denemede hata yağdırma
	}
	um, _ := a.uploadLock.LoadOrStore(id, &sync.Mutex{})
	um.(*sync.Mutex).Lock()
	defer um.(*sync.Mutex).Unlock()
	g, ok := a.game(id) // kilitten sonra oku: başka bir yükleme az önce bitirmiş olabilir
	if ok && (slotGame(g) || len(g.UploadQueue) > 0) {
		a.uploadWorlds(id) // 0.9.6: dünya yedekleri kendi sürüm/dünya klasörlerine
		return
	}
	if !ok || !g.PendingUpload || g.LastBackupFile == "" {
		return
	}
	local := filepath.Join(a.backupDir(id), g.LastBackupFile)
	if !isFile(local) {
		a.update(id, func(g *Game) { g.PendingUpload = false })
		return
	}
	a.setBusy(id, i18n.T("Uploading to Drive…"))
	defer a.setBusy(id, "")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	host, _ := os.Hostname()
	var conflict *CloudConflict
	try := func() error {
		folder, err := a.gameFolder(ctx, g, true)
		if err != nil {
			return err
		}
		// Çakışma kontrolü: Drive'daki en yeni save başka bir bilgisayardan geldiyse ve bu bilgisayar
		// onu hiç görmediyse üzerine sormadan yükleme yapılmaz.
		if c, err := a.findConflict(ctx, folder, g, host); err != nil {
			return err
		} else if c != nil {
			conflict = c
			return errConflict
		}
		props := map[string]string{
			"shHash": g.LastBackupHash, "shCreated": g.LastBackupAt.UTC().Format(time.RFC3339), "shMachine": host,
			"shPlay": fmt.Sprint(g.PlaySeconds), "shKey": core.PropValue("shKey", cloudKeys(g)[0]),
		}
		if isPinned(g, g.LastBackupFile) {
			props["shPin"] = "1"
		}
		up, err := a.drive.Upload(ctx, folder, g.LastBackupFile, local, "application/zip", props)
		if err == nil && up != nil {
			a.sessionUploaded(id, g.LastBackupFile, up.ID)
		}
		return err
	}
	err := try()
	if gdrive.IsNotFound(err) { // klasör silinmiş olabilir
		a.mu.Lock()
		a.data.Settings.DriveRootID = ""
		a.mu.Unlock()
		a.update(id, func(gg *Game) { gg.DriveFolderID = "" })
		g.DriveFolderID = ""
		err = try()
	}
	// Aynı oyunun yükleme hatası bir kez bildirilir; 10 dk'da bir yapılan yeni denemeler (ör. internet
	// yokken) her seferinde bildirim yağdırmaz, sadece uygulama içi listede görünür. Başarınca sıfırlanır.
	errKind := func() string {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.upErrShown == nil {
			a.upErrShown = map[string]bool{}
		}
		if a.upErrShown[id] {
			return "info"
		}
		a.upErrShown[id] = true
		return "error"
	}
	if err == errConflict {
		a.setConflict(id, conflict)
		return
	}
	if err == gdrive.ErrNoDriveScope {
		a.mu.Lock()
		a.touch()
		a.mu.Unlock()
		a.emit(errKind(), id, i18n.Tf("%s: couldn't upload to Drive. %s. The backup is on your PC and will upload once you grant access.", g.Name, err.Error()))
		return
	}
	if err != nil {
		a.emit(errKind(), id, i18n.Tf("%s: couldn't upload to Drive; will try again later. (%s)", g.Name, err.Error()))
		return
	}
	a.mu.Lock()
	delete(a.upErrShown, id)
	a.mu.Unlock()
	uploaded := g.LastBackupFile
	a.update(id, func(gg *Game) {
		if gg.LastBackupFile == uploaded { // bu arada yeni yedek alındıysa o da yüklenecek
			gg.PendingUpload = false
		}
		gg.LastUploadAt = time.Now()
		gg.CloudBaseHash, gg.CloudBaseAt = g.LastBackupHash, g.LastBackupAt // Drive artık bu yedekte
		gg.Conflict = nil
	})
	a.trashReplaced(ctx, id)
	a.pruneCloud(ctx, id)
	a.save()
	a.emit("cloud", id, i18n.Tf("%s save uploaded to Google Drive.", g.Name))
	a.checkQuota(ctx, id)
}

func (a *App) pruneCloud(ctx context.Context, id string) {
	g, _ := a.game(id)
	if g == nil || g.DriveFolderID == "" {
		return
	}
	files, err := a.drive.List(ctx, g.DriveFolderID)
	if err != nil {
		return
	}
	var zips []gdrive.File
	for _, f := range files {
		if strings.HasSuffix(strings.ToLower(f.Name), ".zip") {
			zips = append(zips, f)
		}
	}
	// 0.9.2: zaman çizelgesi ve çakışma kontrolüyle aynı sıra: yedeğin alındığı an (shCreated).
	// Drive'a yüklenme sırası farklı olabilir (ör. internetsizken alınıp sonra yüklenen yedek).
	// 0.9.6: oyunun kendi sınırı; sabitli yedekler silinmez.
	zips = a.pruneCloudFiles(ctx, g, zips)
	a.update(id, func(g *Game) {
		g.CloudCount = len(zips)
		if len(zips) > 0 {
			g.CloudLatest = cloudTime(zips[0])
		}
		g.CloudChecked = time.Now()
	})
}

// cloudTime Drive'daki yedeğin alındığı an: SaveHarbor'un yazdığı shCreated, yoksa Drive'a yüklendiği an.
func cloudTime(f gdrive.File) time.Time {
	if t, err := time.Parse(time.RFC3339, f.AppProperties["shCreated"]); err == nil {
		return t
	}
	return f.CreatedTime
}

// CloudBackup arayüze giden bulut yedeği.
type CloudBackup struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Created time.Time `json:"created"`
	Size    int64     `json:"size"`
	Hash    string    `json:"hash"`
	Machine string    `json:"machine,omitempty"`
	Play    int64     `json:"play,omitempty"`
	// 0.9.6
	Version   string `json:"version,omitempty"` // sürüm klasörü ("v1.21.4"); oyunun kök klasöründeyse ""
	World     string `json:"world,omitempty"`
	WorldName string `json:"worldName,omitempty"`
	Seed      string `json:"seed,omitempty"`
	Pinned    bool   `json:"pinned,omitempty"`
}

func (a *App) cloudBackups(ctx context.Context, id string) ([]CloudBackup, error) {
	g, ok := a.game(id)
	if !ok {
		return nil, errGameNotFound
	}
	if !a.drive.SignedIn() {
		return nil, gdrive.ErrNotSignedIn
	}
	// 0.9.6: kökteki yedekler ve (Minecraft) sürüm/dünya klasörlerindekiler birlikte.
	files, folder, err := a.cloudTree(ctx, g)
	if err != nil || folder == "" {
		return nil, err
	}
	a.syncPins(ctx, id, files)
	g, _ = a.game(id)
	var out []CloudBackup
	for _, f := range files {
		out = append(out, cloudBackupOf(g, f))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created.After(out[j].Created) })
	a.update(id, func(g *Game) {
		g.CloudCount = len(out)
		g.CloudChecked = time.Now()
		if len(out) > 0 {
			g.CloudLatest = out[0].Created
		}
	})
	return out, nil
}

// safetyCopy geri yüklemeden önce mevcut yerel save'leri saklar ("geri al" yedeği).
// Save varsa ve kopyası alınamıyorsa hata döner: o zaman geri yükleme hiç yapılmaz.
func (a *App) safetyCopy(g *Game) error {
	items, err := a.collect(g)
	defer core.Cleanup(items)
	if err == core.ErrTooBig {
		return i18n.E("your current save is over the size limit, so it couldn't be backed up first; nothing was changed")
	}
	if err != nil {
		return i18n.Errf("couldn't back up your current save first, so nothing was changed: %w", err)
	}
	if len(items) == 0 {
		return nil // bu bilgisayarda save yok: kaybedilecek bir şey yok
	}
	hash, _ := core.Hash(items)
	now := time.Now()
	host, _ := os.Hostname()
	name := fmt.Sprintf("%s_%s_geri-yukleme-oncesi.zip", safeName(g.Name), now.Format("2006-01-02_15-04-05"))
	if err := core.WriteZip(filepath.Join(a.backupDir(g.ID), name), items, core.Meta{Game: g.Name, GameKey: cloudKeys(g)[0], Created: now, Machine: host, Hash: hash, Reason: "geri-yukleme-oncesi", PlaySeconds: g.PlaySeconds}); err != nil {
		return i18n.Errf("couldn't back up your current save first, so nothing was changed: %w", err)
	}
	return nil
}

// restoreZip bir yedeği bu bilgisayara açar.
func (a *App) restoreZip(id, zipPath, label string) error {
	g, ok := a.game(id)
	if !ok {
		return errGameNotFound
	}
	a.setBusy(id, i18n.T("Restoring save…"))
	defer a.setBusy(id, "")
	if err := core.VerifyZip(zipPath); err != nil { // bozuk yedek: mevcut save'e hiç dokunma
		return err
	}
	if m, err := core.ReadMeta(zipPath); err == nil && m.World != "" && slotGame(g) {
		return a.restoreWorld(g, zipPath, m, label) // 0.9.6: sadece o dünya değişir
	}
	if err := a.safetyCopy(g); err != nil {
		return err
	}
	res, err := core.Restore(zipPath, a.vars(g), effectiveRules(g))
	if err != nil {
		return err
	}
	m, merr := core.ReadMeta(zipPath)
	a.update(id, func(g *Game) {
		if merr == nil {
			g.LastBackupHash = m.Hash
		}
		// 0.9.2: geri yüklemeden önce alınmış ama henüz Drive'a gitmemiş yedek artık bu bilgisayarın
		// save'i değil (kullanıcı başka bir noktaya döndü). Sonradan yüklenirse Drive'da "en yeni" olup
		// diğer bilgisayarlara terk edilen save'i önerirdi. Yerelde, zaman çizelgesinde durmaya devam eder.
		g.PendingUpload = false
	})
	a.pruneLocal(id)
	a.save()
	msg := i18n.Tf("%s: save restored %s (%d files).", g.Name, label, res.Written)
	if res.Skipped > 0 {
		msg += i18n.Tf(" %d files couldn't be placed on this PC.", res.Skipped)
	}
	a.emit("success", id, msg)
	return nil
}

func (a *App) restoreCloud(id, fileID string) error {
	mu := a.jobMutex(id)
	mu.Lock()
	defer mu.Unlock()
	a.setBusy(id, i18n.T("Downloading from Drive…"))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	tmp := filepath.Join(os.TempDir(), "saveharbor-"+fileID+".zip")
	defer os.Remove(tmp)
	f, err := a.drive.DownloadVerified(ctx, fileID, tmp)
	if err != nil {
		a.setBusy(id, "")
		return err
	}
	label := i18n.T("from Drive")
	m, merr := core.ReadMeta(tmp)
	if merr == nil {
		label = i18n.Tf("from Drive (%s)", m.Created.Local().Format(i18n.T("Jan 2, 2006 15:04")))
	}
	if err := a.restoreZip(id, tmp, label); err != nil {
		return err
	}
	// Bu bilgisayar artık Drive'daki bu yedekte: sonraki yüklemede çakışma sayılmaz.
	base, at := m.Hash, m.Created
	if f != nil {
		if h := f.AppProperties["shHash"]; h != "" {
			base = h
		}
		if t, err := time.Parse(time.RFC3339, f.AppProperties["shCreated"]); err == nil {
			at = t
		}
	}
	a.update(id, func(g *Game) {
		if merr == nil && m.World != "" && slotGame(g) { // 0.9.6: bu dünya artık Drive'daki bu yedekte
			if st := g.Worlds[strings.ToLower(m.World)]; st != nil && st.Seed != "" && m.Seed != "" && st.Seed != m.Seed {
				return // başka bir dünyaydı; yanına yeni klasör olarak açıldı (restoreWorld)
			}
			st := worldState(g, m.World)
			st.CloudBaseHash, st.CloudBaseAt = base, at
			if g.Conflict != nil && strings.EqualFold(g.Conflict.World, m.World) {
				g.Conflict = nil
			}
			return
		}
		g.CloudBaseHash, g.CloudBaseAt = base, at
		if g.Conflict != nil && g.Conflict.ID == fileID {
			g.Conflict = nil
			g.PendingUpload = false // bu bilgisayarın bekleyen yedeği yerelde kalır, Drive'ın üstüne yazılmaz
		}
	})
	a.save()
	return nil
}

func (a *App) restoreLocal(id, name string) error {
	mu := a.jobMutex(id)
	mu.Lock()
	defer mu.Unlock()
	name = filepath.Base(name)
	p := filepath.Join(a.backupDir(id), name)
	if !isFile(p) {
		return i18n.E("backup not found")
	}
	// safetyCopy bu klasöre yazacağı için önce geçici kopya
	tmp := filepath.Join(os.TempDir(), "saveharbor-local-"+name)
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	defer os.Remove(tmp)
	return a.restoreZip(id, tmp, i18n.T("from this PC's backup"))
}

// PlayCheck oyna'ya basınca bulut kontrolünün sonucu.
type PlayCheck struct {
	Action   string       `json:"action"` // launch | ask
	Mode     string       `json:"mode,omitempty"`
	Cloud    *CloudBackup `json:"cloud,omitempty"`
	LocalMod time.Time    `json:"localMod,omitempty"`
}

func (a *App) playCheck(id string) PlayCheck {
	g, ok := a.game(id)
	// Drive'dan indirme sadece oyunun kendi "Buluttan save indir" anahtarı açıksa yapılır.
	// 0.9.6: Minecraft'ta hangi dünyanın ineceğini kullanıcı Save düğmesinde seçer.
	if !ok || !g.CloudRestore || !a.drive.SignedIn() || len(effectiveRules(g)) == 0 || slotGame(g) {
		return PlayCheck{Action: "launch"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	list, err := a.cloudBackups(ctx, id)
	if err != nil || len(list) == 0 {
		return PlayCheck{Action: "launch"}
	}
	latest := list[0]
	items, _ := a.collect(g)
	defer core.Cleanup(items)
	if len(items) == 0 {
		return PlayCheck{Action: "restore", Mode: "noLocal", Cloud: &latest}
	}
	localHash, _ := core.Hash(items)
	if latest.Hash != "" && (latest.Hash == localHash || latest.Hash == g.LastBackupHash) {
		return PlayCheck{Action: "launch"}
	}
	newest := core.Newest(items)
	if latest.Created.After(newest.Add(time.Minute)) {
		return PlayCheck{Action: "restore", Mode: "cloudNewer", Cloud: &latest, LocalMod: newest}
	}
	return PlayCheck{Action: "launch"}
}

// cloudCheck oyun (yeniden) bulunduğunda Drive'a bakar. Bilgisayarda hiç save yoksa ve
// Drive'da varsa haber verir.
func (a *App) cloudCheck(id string, autoRestore bool) {
	g, ok := a.game(id)
	if !ok || g.Missing || !a.drive.SignedIn() || len(effectiveRules(g)) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	list, err := a.cloudBackups(ctx, id)
	if err != nil || len(list) == 0 {
		return
	}
	items, _ := a.collect(g)
	core.Cleanup(items)
	if len(items) > 0 || !autoRestore {
		return
	}
	// 0.4.0'dan itibaren Drive'dan indirme hiç kendiliğinden yapılmaz (save çakışması olmasın);
	// sadece haber verilir, kullanıcı oyun sayfasındaki Save düğmesiyle indirir.
	a.emit("cloud", id, i18n.Tf("Drive has a save for %s from %s. You can download it with the Save button on the game's page.", g.Name, list[0].Created.Local().Format(i18n.T("Jan 2, 2006"))))
}

// launch oyunu başlatır (istenirse önce save geri yükler).
func (a *App) launch(id, restoreCloudID string) error {
	g, ok := a.game(id)
	if !ok {
		return errGameNotFound
	}
	if restoreCloudID != "" {
		if _, running := a.isRunning(id); running { // açık oyunun save'inin üstüne yazılmasın
			return i18n.E("the game is already running; close it first to download the save")
		}
		if err := a.restoreCloud(id, restoreCloudID); err != nil {
			return i18n.Errf("couldn't download the save: %w", err)
		}
	}
	if err := launchGame(g); err != nil {
		return err
	}
	a.update(id, func(g *Game) { g.LastPlayed = time.Now() })
	if g.LaunchURI != "" && g.Store != "" {
		a.emit("info", id, i18n.Tf("Starting %s through %s…", g.Name, storeNames[g.Store]))
	} else {
		a.emit("info", id, i18n.Tf("Starting %s…", g.Name))
	}
	return nil
}

// CloudCompare oyun sayfasındaki "Save" (buluttan indir) düğmesi için Drive ile bilgisayardaki save'in karşılaştırması.
type CloudCompare struct {
	SignedIn    bool         `json:"signedIn"`
	HasRules    bool         `json:"hasRules"`
	Latest      *CloudBackup `json:"latest,omitempty"`
	LocalFiles  int          `json:"localFiles"`
	LocalNewest time.Time    `json:"localNewest"`
	State       string       `json:"state"` // none | same | cloudNewer | localNewer | noLocal
	// 0.9.6 (Minecraft): Drive'daki her sürüm/dünya ayrı karşılaştırılır; kullanıcı sürümü ve dünyayı seçer.
	Slots  bool           `json:"slots,omitempty"`
	Worlds []WorldCompare `json:"worlds,omitempty"`
}

func (a *App) cloudCompare(ctx context.Context, id string) (CloudCompare, error) {
	g, ok := a.game(id)
	if !ok {
		return CloudCompare{}, errGameNotFound
	}
	out := CloudCompare{SignedIn: a.drive.SignedIn(), HasRules: len(effectiveRules(g)) > 0}
	if !out.SignedIn {
		return out, nil
	}
	list, err := a.cloudBackups(ctx, id)
	if err != nil {
		return out, err
	}
	if slotGame(g) {
		out.Slots = true
		g, _ = a.game(id)
		out.Worlds, out.State = a.worldCompare(g, list)
		return out, nil
	}
	items, _ := a.collect(g)
	defer core.Cleanup(items)
	out.LocalFiles = len(items)
	if len(items) > 0 {
		out.LocalNewest = core.Newest(items)
	}
	if len(list) == 0 {
		out.State = "none"
		return out, nil
	}
	out.Latest = &list[0]
	if len(items) == 0 {
		out.State = "noLocal"
		return out, nil
	}
	if out.Latest.Hash != "" {
		if h, err := core.Hash(items); err == nil && h == out.Latest.Hash {
			out.State = "same"
			if g.CloudBaseHash != h { // bilgisayar ile Drive aynı: eşitlenmiş say
				lt := out.Latest.Created
				a.update(id, func(gg *Game) { gg.CloudBaseHash, gg.CloudBaseAt = h, lt })
			}
			return out, nil
		}
	}
	// Yedeğin oluşturulma anı, içindeki en yeni dosyadan birkaç saniye sonradır; bir dakikalık pay bırak.
	if out.Latest.Created.After(out.LocalNewest.Add(time.Minute)) {
		out.State = "cloudNewer"
	} else {
		out.State = "localNewer"
	}
	return out, nil
}

// rotateSession oyun içi yedeği oturumun önceki oyun içi yedeğiyle değiştirir.
// Oyun kapanınca alınan son yedek ("auto") da oturumun son oyun içi yedeğinin yerine geçer.
// key oturum kaydının anahtarı: oyun kimliği, Minecraft'ta "oyun|dünya" (0.9.6). Sabitlenmiş yedek değiştirilmez.
func (a *App) rotateSession(id, key, name, reason string) {
	if reason != "oyun-ici" && reason != "auto" {
		return
	}
	g, _ := a.game(id)
	a.watchMu.Lock()
	prev := a.session[key]
	if reason == "oyun-ici" {
		a.session[key] = &sessionFiles{local: name}
	} else {
		delete(a.session, key)
	}
	if prev != nil && g != nil && isPinned(g, prev.local) {
		prev = nil // kullanıcı bu yedeği sabitledi: yerinde kalsın
	}
	if prev != nil && prev.driveID != "" {
		a.replaced[id] = append(a.replaced[id], prev.driveID)
	}
	a.watchMu.Unlock()
	if prev != nil && prev.local != "" && prev.local != name {
		removeBackupFile(filepath.Join(a.backupDir(id), prev.local))
		a.update(id, func(g *Game) { g.UploadQueue = removeName(g.UploadQueue, prev.local) })
	}
}

func (a *App) sessionUploaded(key, local, driveID string) {
	a.watchMu.Lock()
	if s := a.session[key]; s != nil && s.local == local {
		s.driveID = driveID
	}
	a.watchMu.Unlock()
}

// trashReplaced yerine yenisi yüklenmiş oyun içi yedekleri Drive'da çöp kutusuna taşır.
func (a *App) trashReplaced(ctx context.Context, id string) {
	a.watchMu.Lock()
	ids := a.replaced[id]
	delete(a.replaced, id)
	a.watchMu.Unlock()
	for _, fid := range ids {
		_ = a.drive.Trash(ctx, fid)
	}
}
