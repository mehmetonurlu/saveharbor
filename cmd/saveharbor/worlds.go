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
	"strconv"
	"strings"
	"time"

	"saveharbor/internal/core"
	"saveharbor/internal/gdrive"
	"saveharbor/internal/i18n"
)

// Sürüm ve dünya bazlı yedekler (0.9.6, şimdilik Minecraft Java).
//
// Minecraft'ta "save" tek bir şey değil: saves klasöründe her dünya ayrı bir klasör ve her dünya en son
// hangi sürümde açıldıysa o sürümün dünyasıdır. Bu yüzden her dünya ayrı yedeklenir ve Drive'da
// oyun / sürüm / dünya klasörlerinde tutulur:
//
//	SaveHarbor-Don't Delete/Minecraft/v1.21.4/Benim Dunyam/minecraft-v1.21.4-Benim Dunyam-2026-12-10_10-29-05.zip
//
// Dünyanın kimliği saves altındaki klasör adıdır (oyunda görünen ad aynı olabilir: "My World", "My World (1)").
// Yedek sınırı her sürümün her dünyası için ayrıdır (varsayılan 20). Dünya level.dat'ından ad ve sürüm okunur.
//
// Başka oyunlar için de aynı yapı kullanılabilir: slotGame'e oyunu, mcWorlds benzeri bir "dünya bulucu" eklemek yeter.

const (
	mcDefaultKeep = 20
	mcSavesRule   = "<base>/saves"
)

// slotGame oyunun yedekleri sürüm/dünya bazında mı tutuluyor?
func slotGame(g *Game) bool {
	if g == nil || g.Source != "minecraft" {
		return false
	}
	for _, r := range effectiveRules(g) {
		if r == mcSavesRule {
			return true
		}
	}
	return false
}

// defaultKeep oyunun varsayılan yedek sınırı.
func (a *App) defaultKeep(g *Game) int {
	if slotGame(g) {
		return mcDefaultKeep
	}
	if n := a.settings().KeepBackups; n > 0 {
		return n
	}
	return 10
}

// keepLimit oyunun yedek sınırı (Minecraft'ta her sürümün her dünyası için).
func (a *App) keepLimit(g *Game) int {
	if g.KeepBackups > 0 {
		return g.KeepBackups
	}
	return a.defaultKeep(g)
}

func pinCount(g *Game, bucket string) int {
	n := 0
	for _, b := range g.Pins {
		if b == bucket {
			n++
		}
	}
	return n
}

func isPinned(g *Game, name string) bool {
	_, ok := g.Pins[name]
	return ok
}

// metaBucket yedeğin kovası: dünya yedeğinde sürüm/dünya, yoksa "" (oyunun tamamı).
func metaBucket(m core.Meta) string {
	if m.World == "" {
		return ""
	}
	return core.SlotKey(core.VersionFolder(m.Version), m.World)
}

// ---------------------------------------------------------------- dünyalar

// mcWorld bu bilgisayardaki bir Minecraft dünyası.
type mcWorld struct {
	Folder  string    // saves altındaki klasör adı
	Name    string    // oyunda görünen ad
	Version string    // en son açıldığı sürüm ("" = okunamadı / çok eski)
	Seed    string    // tohum etiketi ("" = bilinmiyor)
	Dir     string    // tam yol
	Mod     time.Time // level.dat'ın son yazılışı (oyun her kayıtta yazar)
}

func (w mcWorld) bucket() string { return core.SlotKey(core.VersionFolder(w.Version), w.Folder) }

func (a *App) mcSavesDir(g *Game) string {
	pat, ok := core.Expand(mcSavesRule, a.vars(g))
	if !ok {
		return ""
	}
	return filepath.FromSlash(core.GlobUnescape(pat))
}

// mcWorlds saves klasöründeki dünyalar, en son oynanan önce.
func (a *App) mcWorlds(g *Game) []mcWorld {
	dir := a.mcSavesDir(g)
	if dir == "" {
		return nil
	}
	entries, _ := os.ReadDir(dir)
	var out []mcWorld
	for _, e := range entries {
		if !e.IsDir() || strings.Contains(e.Name(), ".saveharbor-old") {
			continue
		}
		d := filepath.Join(dir, e.Name())
		st, err := os.Stat(filepath.Join(d, "level.dat"))
		if err != nil {
			continue
		}
		w := mcWorld{Folder: e.Name(), Dir: d, Mod: st.ModTime()}
		info, err := core.ReadLevelDat(filepath.Join(d, "level.dat"))
		if err != nil { // oyun tam o an yazıyor olabilir: bir önceki kopyası
			info, err = core.ReadLevelDat(filepath.Join(d, "level.dat_old"))
		}
		if err == nil {
			w.Name, w.Version, w.Seed = info.Name, info.Version, info.SeedTag()
		} else if ws := g.Worlds[strings.ToLower(e.Name())]; ws != nil {
			w.Name, w.Version, w.Seed = ws.Name, ws.Version, ws.Seed // okunamadı: bilinen son hali
		}
		if strings.TrimSpace(w.Name) == "" {
			w.Name = e.Name()
		}
		out = append(out, w)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Mod.After(out[j].Mod) })
	return out
}

// collectWorld bir dünyanın dosyaları. session.lock oyun açıkken kilitli ve save değil: alınmaz.
func (a *App) collectWorld(g *Game, w mcWorld, maxBytes int64) ([]core.FileItem, error) {
	items, err := core.Collect([]string{mcSavesRule + "/" + core.GlobEscape(w.Folder)}, a.vars(g), maxBytes)
	if err != nil {
		return nil, err
	}
	out := items[:0]
	for _, it := range items {
		if strings.EqualFold(filepath.Base(it.Abs), "session.lock") {
			continue
		}
		out = append(out, it)
	}
	return out, nil
}

// collectAll oyunun bütün save dosyaları, boyut sınırı olmadan (Minecraft'ta sınır her dünyaya ayrı uygulanır).
func (a *App) collectAll(g *Game) ([]core.FileItem, error) {
	if slotGame(g) {
		return core.Collect(effectiveRules(g), a.vars(g), 0)
	}
	return a.collect(g)
}

// uniqueBackupName aynı adlı yerel yedek varsa sonuna -2, -3… ekler.
func (a *App) uniqueBackupName(id, name string) string {
	base := strings.TrimSuffix(name, ".zip")
	for i := 2; isFile(filepath.Join(a.backupDir(id), name)); i++ {
		name = fmt.Sprintf("%s-%d.zip", base, i)
	}
	return name
}

// backupWorlds Minecraft dünyalarını ayrı ayrı yedekler (jobMutex tutulurken çağrılır).
// only boş değilse sadece o dünya yedeklenir (elle yedekte değişmemiş olsa bile).
func (a *App) backupWorlds(g *Game, reason, only string) error {
	id := g.ID
	worlds := a.mcWorlds(g)
	if len(worlds) == 0 {
		if reason == "manual" {
			return i18n.E("no Minecraft world found yet (create or open a world in the game first)")
		}
		return nil
	}
	a.setBusy(id, i18n.T("Backing up save…"))
	defer a.setBusy(id, "")
	maxBytes := int64(a.settings().MaxBackupMB) << 20
	limit := a.keepLimit(g)
	host, _ := os.Hostname()

	type job struct {
		w     mcWorld
		items []core.FileItem
		hash  string
	}
	var jobs []job
	var firstErr error
	found := false
	for _, w := range worlds {
		if only != "" && !strings.EqualFold(only, w.Folder) {
			continue
		}
		found = true
		items, err := a.collectWorld(g, w, maxBytes)
		if err == core.ErrTooBig {
			a.emit("error", id, i18n.Tf("%s: the world \"%s\" is over the size limit and wasn't backed up. You can raise the limit in Settings.", g.Name, w.Name))
			continue
		}
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if len(items) == 0 {
			continue
		}
		hash, _ := core.Hash(items)
		if ws := g.Worlds[strings.ToLower(w.Folder)]; ws != nil && ws.Hash == hash && only == "" {
			core.Cleanup(items)
			continue // bu dünya son yedekten beri değişmedi
		}
		jobs = append(jobs, job{w, items, hash})
	}
	if only != "" && !found {
		return i18n.E("this world isn't on this PC anymore")
	}

	var done []string
	var shot []byte
	shotTaken := false
	for _, j := range jobs {
		bucket := j.w.bucket()
		cur, _ := a.game(id)
		if _, full := core.LimitStatus(limit, pinCount(cur, bucket), cur.PinsOutside); full {
			core.Cleanup(j.items)
			a.noteLimit(cur, bucket, j.w.Name, true)
			if reason == "manual" && firstErr == nil {
				firstErr = i18n.Errf("all %d backups of \"%s\" are pinned, so no new backup was taken. Unpin one, raise the limit or let pinned backups not count, on the Saves tab", limit, j.w.Name)
			}
			continue
		}
		now := time.Now()
		name := a.uniqueBackupName(id, core.BackupName(g.Name, j.w.Version, j.w.Name, now))
		dst := filepath.Join(a.backupDir(id), name)
		err := core.WriteZip(dst, j.items, core.Meta{Game: g.Name, GameKey: cloudKeys(g)[0], Created: now, Machine: host, Hash: j.hash,
			Reason: reason, PlaySeconds: g.PlaySeconds, Version: j.w.Version, World: j.w.Folder, WorldName: j.w.Name, Seed: j.w.Seed})
		core.Cleanup(j.items)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if !shotTaken {
			shot, shotTaken = a.shotFor(id), true
		}
		if shot != nil {
			_ = os.WriteFile(shotPath(dst), shot, 0o644)
		}
		key, w, hash := strings.ToLower(j.w.Folder), j.w, j.hash
		a.update(id, func(g *Game) {
			st := worldState(g, w.Folder)
			st.Name, st.Version, st.Seed = w.Name, w.Version, w.Seed
			st.Hash, st.LastBackupAt, st.LastFile = hash, now, name
			g.LastBackupAt, g.LastBackupFile = now, name
			g.UploadQueue = append(g.UploadQueue, name)
			g.PendingUpload = true
		})
		a.rotateSession(id, id+"|"+key, name, reason)
		a.pruneLocal(id)
		cur, _ = a.game(id)
		a.noteLimit(cur, bucket, w.Name, false)
		done = append(done, w.Name)
	}
	// Oyun açıkken yakalanan değişiklik karşılaştırması bütün save'in parmak iziyle yapılır.
	if all, err := a.collectAll(g); err == nil {
		a.rememberPrint(id, all)
		core.Cleanup(all)
	}
	a.save()
	switch {
	case len(done) > 0 && reason == "oyun-ici":
		a.emit("success", id, i18n.Tf("%s saved; caught the new save (%s).", g.Name, strings.Join(done, ", ")))
	case len(done) > 0:
		a.emit("success", id, i18n.Tf("%s: %s backed up.", g.Name, strings.Join(done, ", ")))
	case reason == "manual" && firstErr == nil:
		return i18n.E("no world has changed since its last backup. To back one up anyway, pick it on the Saves tab and press Back up this world")
	}
	if len(done) > 0 && a.drive.SignedIn() {
		a.uploadPending(id)
	}
	if len(done) > 0 && reason != "manual" {
		return nil // bir dünyanın hatası (ör. kilitli dosya) diğerlerinin yedeğini boşa çıkarmaz; sonraki kayıtta tekrar denenir
	}
	return firstErr
}

// worldState oyunun dünya kaydı (yoksa oluşturur); a.mu altında (a.update içinde) çağrılır.
func worldState(g *Game, folder string) *WorldState {
	if g.Worlds == nil {
		g.Worlds = map[string]*WorldState{}
	}
	key := strings.ToLower(folder)
	st := g.Worlds[key]
	if st == nil {
		st = &WorldState{Folder: folder}
		g.Worlds[key] = st
	}
	return st
}

func removeName(list []string, name string) []string {
	out := list[:0]
	for _, x := range list {
		if x != name {
			out = append(out, x)
		}
	}
	return out
}

// ---------------------------------------------------------------- sınır uyarıları

// limitState bir kovanın sınır durumu: 0 sorun yok, 1 doluyor, 2 dolu.
func (a *App) limitState(g *Game, bucket string) int {
	warn, full := core.LimitStatus(a.keepLimit(g), pinCount(g, bucket), g.PinsOutside)
	switch {
	case full:
		return 2
	case warn:
		return 1
	}
	return 0
}

// noteLimit sabitli yedek sayısı sınıra yaklaşınca, dolunca ve dolu olduğu için yedek alınmayınca haber verir.
// Aynı durum bir kez bildirilir; sabitleme kaldırılıp durum düşünce sessizce sıfırlanır.
func (a *App) noteLimit(g *Game, bucket, label string, refused bool) {
	if g == nil {
		return
	}
	state := a.limitState(g, bucket)
	if refused {
		state = 3
	}
	prev, _ := a.limitNote.Swap(g.ID+"|"+bucket, state)
	if p, _ := prev.(int); state <= p {
		return
	}
	limit := a.keepLimit(g)
	switch {
	case refused && label == "":
		a.emit("error", g.ID, i18n.Tf("%s: all %d backups are pinned, so no new backup was taken. Unpin one, raise the limit or let pinned backups not count, on the Saves tab.", g.Name, limit))
	case state >= 1 && label == "":
		a.emit("info", g.ID, i18n.Tf("%s: %d of %d backups are pinned. When all are pinned no new backup can be taken. Keep a copy of the important ones on your PC too (Saves tab → Export).", g.Name, pinCount(g, bucket), limit))
	case refused:
		a.emit("error", g.ID, i18n.Tf("%s: all %d backups of \"%s\" are pinned, so no new backup was taken. Unpin one, raise the limit or let pinned backups not count, on the Saves tab.", g.Name, limit, label))
	case state >= 1:
		a.emit("info", g.ID, i18n.Tf("%s: %d of %d backups of \"%s\" are pinned. When all are pinned no new backup can be taken. Keep a copy of the important ones on your PC too (Saves tab → Export).", g.Name, pinCount(g, bucket), limit, label))
	}
}

// LimitView arayüz için bir kovanın sınır durumu.
type LimitView struct {
	Bucket string `json:"bucket"`
	Pinned int    `json:"pinned"`
	Warn   bool   `json:"warn"`
	Full   bool   `json:"full"`
}

func (a *App) limitInfo(g *Game) map[string]any {
	limit := a.keepLimit(g)
	buckets := map[string]bool{}
	for _, b := range g.Pins {
		buckets[b] = true
	}
	var views []LimitView
	for b := range buckets {
		n := pinCount(g, b)
		warn, full := core.LimitStatus(limit, n, g.PinsOutside)
		views = append(views, LimitView{Bucket: b, Pinned: n, Warn: warn, Full: full})
	}
	sort.Slice(views, func(i, j int) bool { return views[i].Bucket < views[j].Bucket })
	return map[string]any{"limit": limit, "custom": g.KeepBackups, "default": a.defaultKeep(g), "pinsOutside": g.PinsOutside,
		"slots": slotGame(g), "buckets": views, "warnMargin": core.WarnMargin}
}

// ---------------------------------------------------------------- Drive: sürüm ve dünya klasörleri

// subFolder Drive'da parent altındaki alt klasörü bulur ya da oluşturur; kimliği DriveSub'da saklanır.
func (a *App) subFolder(ctx context.Context, id, cacheKey, parent, name, propKey, propVal string, extra map[string]string, create bool) (string, error) {
	g, _ := a.game(id)
	if g != nil && g.DriveSub[cacheKey] != "" {
		if f, err := a.drive.Get(ctx, g.DriveSub[cacheKey]); err == nil && f.ID != "" && !f.Trashed && (len(f.Parents) == 0 || f.Parents[0] == parent) {
			return f.ID, nil
		}
	}
	f, err := a.drive.FindFolder(ctx, name, parent, propKey, propVal)
	if err != nil {
		return "", err
	}
	if f == nil {
		if !create {
			return "", nil
		}
		props := map[string]string{propKey: propVal}
		for k, v := range extra {
			props[k] = v
		}
		if f, err = a.drive.CreateFolder(ctx, name, parent, props); err != nil {
			return "", err
		}
	}
	a.update(id, func(g *Game) {
		if g.DriveSub == nil {
			g.DriveSub = map[string]string{}
		}
		g.DriveSub[cacheKey] = f.ID
	})
	return f.ID, nil
}

// worldFolder Drive'daki oyun / sürüm / dünya klasörü. Dünya klasör adı ve tohumuyla tanınır: iki bilgisayarda
// aynı adlı ("New World") ama ayrı dünyalar ayrı klasörlere gider ("New World", "New World (2)"); böylece
// birinin yedek temizliği diğerinin yedeklerine dokunmaz.
func (a *App) worldFolder(ctx context.Context, g *Game, version, world, worldName, seed string, create bool) (string, error) {
	root, err := a.gameFolder(ctx, g, create)
	if err != nil || root == "" {
		return "", err
	}
	vf := core.VersionFolder(version)
	vid, err := a.subFolder(ctx, g.ID, "v:"+strings.ToLower(vf), root, vf, "shVer", core.PropValue("shVer", vf), nil, create)
	if err != nil || vid == "" {
		return "", err
	}
	cacheKey := "w:" + core.SlotKey(vf, world) + "#" + seed
	if cur, _ := a.game(g.ID); cur != nil && cur.DriveSub[cacheKey] != "" {
		if f, err := a.drive.Get(ctx, cur.DriveSub[cacheKey]); err == nil && f.ID != "" && !f.Trashed && (len(f.Parents) == 0 || f.Parents[0] == vid) {
			return f.ID, nil
		}
	}
	folders, err := a.drive.ListIn(ctx, []string{vid}, true)
	if err != nil {
		return "", err
	}
	key := core.PropValue("shWorld", strings.ToLower(world))
	taken := map[string]bool{}
	var exact, loose *gdrive.File
	for i := range folders {
		f := &folders[i]
		taken[strings.ToLower(f.Name)] = true
		if f.AppProperties["shWorld"] != key && !(f.AppProperties["shWorld"] == "" && strings.EqualFold(f.Name, world)) {
			continue
		}
		fs := f.AppProperties["shSeed"]
		switch {
		case fs == seed && exact == nil:
			exact = f
		case (fs == "" || seed == "") && loose == nil:
			loose = f // tohumu bilinmeyen klasör (ya da bu dünyanın tohumu okunamadı): aynı dünya say
		}
	}
	pick := exact
	if pick == nil && loose != nil {
		pick = loose
		if seed != "" {
			_ = a.drive.SetProps(ctx, pick.ID, map[string]string{"shSeed": seed})
		}
	}
	if pick == nil {
		if !create {
			return "", nil
		}
		base := core.SafeName(world, "world")
		name := base
		for i := 2; taken[strings.ToLower(name)]; i++ {
			name = fmt.Sprintf("%s (%d)", base, i)
		}
		props := map[string]string{"shWorld": key, "shFolder": core.PropValue("shFolder", world), "shWorldName": core.PropValue("shWorldName", worldName)}
		if seed != "" {
			props["shSeed"] = seed
		}
		if pick, err = a.drive.CreateFolder(ctx, name, vid, props); err != nil {
			return "", err
		}
	}
	id := pick.ID
	a.update(g.ID, func(g *Game) {
		if g.DriveSub == nil {
			g.DriveSub = map[string]string{}
		}
		g.DriveSub[cacheKey] = id
	})
	return id, nil
}

// cloudFile Drive'daki bir yedek ve bulunduğu sürüm/dünya.
type cloudFile struct {
	gdrive.File
	Version   string // sürüm klasörü ("v1.21.4"); oyunun kök klasöründeyse ""
	World     string // dünyanın bilgisayardaki klasör adı
	WorldName string
	Seed      string // dünyanın tohum etiketi
	Folder    string // dosyanın bulunduğu Drive klasörü
}

func (c cloudFile) bucket() string {
	if c.World == "" {
		return ""
	}
	return core.SlotKey(c.Version, c.World)
}

// cloudTree oyunun Drive klasöründeki bütün yedekler: kökteki (eski, bütün save) ve sürüm/dünya klasörlerindekiler.
// Üç sorgu: sürüm klasörleri, dünya klasörleri, dosyalar.
func (a *App) cloudTree(ctx context.Context, g *Game) ([]cloudFile, string, error) {
	root, err := a.gameFolder(ctx, g, false)
	if err != nil || root == "" {
		return nil, root, err
	}
	vers, err := a.drive.ListIn(ctx, []string{root}, true)
	if err != nil {
		return nil, root, err
	}
	verName := map[string]string{}
	var vids []string
	for _, f := range vers {
		verName[f.ID] = f.Name
		vids = append(vids, f.ID)
	}
	type wl struct{ version, world, name, seed string }
	worldOf := map[string]wl{}
	parents := []string{root}
	if len(vids) > 0 {
		ws, err := a.drive.ListIn(ctx, vids, true)
		if err != nil {
			return nil, root, err
		}
		for _, f := range ws {
			if len(f.Parents) == 0 {
				continue
			}
			name, folder := f.AppProperties["shWorldName"], f.AppProperties["shFolder"]
			if folder == "" {
				folder = f.Name
			}
			if name == "" {
				name = folder
			}
			worldOf[f.ID] = wl{verName[f.Parents[0]], folder, name, f.AppProperties["shSeed"]}
			parents = append(parents, f.ID)
		}
	}
	files, err := a.drive.ListIn(ctx, parents, false)
	if err != nil {
		return nil, root, err
	}
	var out []cloudFile
	for _, f := range files {
		if !strings.HasSuffix(strings.ToLower(f.Name), ".zip") {
			continue
		}
		cf := cloudFile{File: f, Folder: root}
		if len(f.Parents) > 0 {
			cf.Folder = f.Parents[0]
			if w, ok := worldOf[f.Parents[0]]; ok {
				cf.Version, cf.World, cf.WorldName, cf.Seed = w.version, w.world, w.name, w.seed
			}
		}
		out = append(out, cf)
	}
	sort.SliceStable(out, func(i, j int) bool { return cloudTime(out[i].File).After(cloudTime(out[j].File)) })
	return out, root, nil
}

// cloudPinned Drive'daki yedek sabitli mi? Drive'daki işaret ("1"/"0") başka bir bilgisayarda değiştirilmiş
// olabilir ve önceliklidir; hiç işaretlenmemişse bu bilgisayarın bildiği geçerlidir.
func cloudPinned(g *Game, f gdrive.File) bool {
	switch f.AppProperties["shPin"] {
	case "1":
		return true
	case "0":
		return false
	}
	return isPinned(g, f.Name)
}

// syncPins Drive listesine göre bu bilgisayarın sabitleme kaydını günceller ve artık hiçbir yerde olmayan
// yedeklerin sabitlemesini kaldırır. Bu bilgisayarda sabitlenip Drive'a işlenmemişler Drive'a yazılır.
func (a *App) syncPins(ctx context.Context, id string, files []cloudFile) {
	local := map[string]bool{}
	for _, b := range a.localBackups(id) {
		local[b.Name] = true
	}
	onDrive := map[string]bool{}
	var push []string
	a.update(id, func(g *Game) {
		for _, f := range files {
			onDrive[f.Name] = true
			switch f.AppProperties["shPin"] {
			case "1":
				if g.Pins == nil {
					g.Pins = map[string]string{}
				}
				g.Pins[f.Name] = f.bucket()
			case "0":
				delete(g.Pins, f.Name)
			default:
				if isPinned(g, f.Name) {
					push = append(push, f.ID)
				}
			}
		}
		for name := range g.Pins {
			if !local[name] && !onDrive[name] {
				delete(g.Pins, name)
			}
		}
	})
	for _, fid := range push {
		_ = a.drive.SetProps(ctx, fid, map[string]string{"shPin": "1"})
	}
}

// pruneCloudFiles bir kovanın Drive yedeklerini sınıra göre temizler; kalanları döndürür.
func (a *App) pruneCloudFiles(ctx context.Context, g *Game, files []gdrive.File) []gdrive.File {
	sort.SliceStable(files, func(i, j int) bool { return cloudTime(files[i]).After(cloudTime(files[j])) })
	pinned := make([]bool, len(files))
	for i, f := range files {
		pinned[i] = cloudPinned(g, f)
	}
	del := map[int]bool{}
	for _, i := range core.PruneList(pinned, a.keepLimit(g), g.PinsOutside) {
		if a.drive.Trash(ctx, files[i].ID) == nil {
			del[i] = true
		}
	}
	var kept []gdrive.File
	for i, f := range files {
		if !del[i] {
			kept = append(kept, f)
		}
	}
	return kept
}

// uploadWorlds sıradaki dünya yedeklerini Drive'daki sürüm/dünya klasörlerine yükler (uploadLock tutulurken).
func (a *App) uploadWorlds(id string) {
	g, ok := a.game(id)
	if !ok {
		return
	}
	if len(g.UploadQueue) == 0 {
		a.update(id, func(g *Game) { g.PendingUpload = false })
		return
	}
	a.setBusy(id, i18n.T("Uploading to Drive…"))
	defer a.setBusy(id, "")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	host, _ := os.Hostname()
	uploaded := 0
	var upErr error
	var names []string
	for _, name := range g.UploadQueue {
		local := filepath.Join(a.backupDir(id), name)
		m, err := core.ReadMeta(local)
		if err != nil || m.World == "" { // silinmiş ya da dünya yedeği değil
			a.update(id, func(g *Game) { g.UploadQueue = removeName(g.UploadQueue, name) })
			continue
		}
		cur, _ := a.game(id)
		if cur.Conflict != nil && cur.Conflict.World != "" && !strings.EqualFold(cur.Conflict.World, m.World) {
			continue // başka bir dünyanın çakışması kullanıcının kararını bekliyor; o dünya sırada kalır
		}
		st := cur.Worlds[strings.ToLower(m.World)]
		if st == nil {
			st = &WorldState{}
		}
		folder, err := a.worldFolder(ctx, cur, m.Version, m.World, m.WorldName, m.Seed, true)
		if gdrive.IsNotFound(err) { // klasörler silinmiş olabilir
			a.mu.Lock()
			a.data.Settings.DriveRootID = ""
			a.mu.Unlock()
			a.update(id, func(g *Game) { g.DriveFolderID, g.DriveSub = "", nil })
			cur, _ = a.game(id)
			folder, err = a.worldFolder(ctx, cur, m.Version, m.World, m.WorldName, m.Seed, true)
		}
		if err != nil {
			upErr = err
			break
		}
		c, err := a.findConflictIn(ctx, folder, core.SyncState{Host: host, LocalHash: m.Hash, BaseHash: st.CloudBaseHash, BaseAt: st.CloudBaseAt, LastUploadAt: st.LastUploadAt}, m.Created)
		if err != nil {
			upErr = err
			break
		}
		if c != nil {
			c.Version, c.World, c.WorldName = core.VersionFolder(m.Version), m.World, m.WorldName
			a.setConflict(id, c)
			continue
		}
		props := map[string]string{
			"shHash": m.Hash, "shCreated": m.Created.UTC().Format(time.RFC3339), "shMachine": host, "shPlay": fmt.Sprint(m.PlaySeconds),
			"shKey": core.PropValue("shKey", cloudKeys(cur)[0]), "shVer": core.PropValue("shVer", core.VersionFolder(m.Version)),
			"shWorld": core.PropValue("shWorld", strings.ToLower(m.World)),
		}
		if isPinned(cur, name) {
			props["shPin"] = "1"
		}
		up, err := a.drive.Upload(ctx, folder, name, local, "application/zip", props)
		if err != nil {
			upErr = err
			break
		}
		key := strings.ToLower(m.World)
		a.sessionUploaded(id+"|"+key, name, up.ID)
		a.update(id, func(g *Game) {
			g.UploadQueue = removeName(g.UploadQueue, name)
			st := worldState(g, m.World)
			st.LastUploadAt = time.Now()
			st.CloudBaseHash, st.CloudBaseAt = m.Hash, m.Created
			g.LastUploadAt = time.Now()
			if g.Conflict != nil && strings.EqualFold(g.Conflict.World, m.World) {
				g.Conflict = nil
			}
		})
		uploaded++
		names = append(names, m.WorldName)
		if files, err := a.drive.List(ctx, folder); err == nil {
			var zips []gdrive.File
			for _, f := range files {
				if strings.HasSuffix(strings.ToLower(f.Name), ".zip") {
					zips = append(zips, f)
				}
			}
			cur, _ = a.game(id)
			a.pruneCloudFiles(ctx, cur, zips)
		}
	}
	a.update(id, func(g *Game) { g.PendingUpload = len(g.UploadQueue) > 0 })
	if upErr != nil {
		kind := "error"
		a.mu.Lock()
		if a.upErrShown == nil {
			a.upErrShown = map[string]bool{}
		}
		if a.upErrShown[id] {
			kind = "info"
		}
		a.upErrShown[id] = true
		a.mu.Unlock()
		if upErr == gdrive.ErrNoDriveScope {
			a.emit(kind, id, i18n.Tf("%s: couldn't upload to Drive. %s. The backup is on your PC and will upload once you grant access.", g.Name, upErr.Error()))
		} else {
			a.emit(kind, id, i18n.Tf("%s: couldn't upload to Drive; will try again later. (%s)", g.Name, upErr.Error()))
		}
	}
	if uploaded == 0 {
		a.save()
		return
	}
	a.mu.Lock()
	delete(a.upErrShown, id)
	a.mu.Unlock()
	a.trashReplaced(ctx, id)
	a.save()
	a.emit("cloud", id, i18n.Tf("%s: %s uploaded to Google Drive.", g.Name, strings.Join(dedupe(names), ", ")))
	a.checkQuota(ctx, id)
}

func dedupe(list []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range list {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// checkQuota sabitlenenler sınırın dışındaysa (yedekler sınırsız birikebilir) Drive alanına en fazla
// 12 saatte bir bakar; %90'ı geçince uyarır.
func (a *App) checkQuota(ctx context.Context, id string) {
	g, ok := a.game(id)
	if !ok || !g.PinsOutside {
		return
	}
	a.mu.Lock()
	if time.Since(a.quotaAt) < 12*time.Hour {
		a.mu.Unlock()
		return
	}
	a.quotaAt = time.Now()
	a.mu.Unlock()
	q, err := a.drive.StorageQuota(ctx)
	if err != nil || q.Limit <= 0 {
		return
	}
	if pct := q.Usage * 100 / q.Limit; pct >= 90 {
		a.emit("error", id, i18n.Tf("Your Google Drive is %d%% full (%s of %s). Pinned backups of %s are kept outside the backup limit, so they pile up: unpin the ones you no longer need.", pct, fmtSize(q.Usage), fmtSize(q.Limit), g.Name))
	}
}

// ---------------------------------------------------------------- geri yükleme

// restoreWorld bir dünya yedeğini geri yükler: sadece o dünyanın klasörü değişir. Dünyanın şu anki hali
// önce yedeklenir, eski klasör kenara alınır ve yedek açılır; bir şey ters giderse eski klasör geri konur.
// Böylece yedekten sonra oluşmuş bölge dosyaları geri yüklenen dünyaya karışmaz.
func (a *App) restoreWorld(g *Game, zipPath string, m core.Meta, label string) error {
	id := g.ID
	if !validName(m.World) || strings.ContainsAny(m.World, `\/:`) {
		return i18n.E("invalid backup")
	}
	saves := a.mcSavesDir(g)
	if saves == "" {
		return i18n.E("the Minecraft folder wasn't found on this PC")
	}
	if err := core.VerifyZip(zipPath); err != nil {
		return err
	}
	folder := m.World
	dir := filepath.Join(saves, folder)
	worldName := m.WorldName
	var here *mcWorld
	for _, x := range a.mcWorlds(g) {
		if strings.EqualFold(x.Folder, m.World) {
			x := x
			here = &x
		}
	}
	// Bu bilgisayardaki aynı adlı klasör başka bir dünyaysa (tohumu farklı) üzerine yazılmaz: yedek yanına,
	// Minecraft'ın yaptığı gibi "(2)" eklenmiş yeni bir klasöre açılır.
	asNew := here != nil && here.Seed != "" && m.Seed != "" && here.Seed != m.Seed
	if asNew {
		for i := 2; ; i++ {
			folder = fmt.Sprintf("%s (%d)", m.World, i)
			if dir = filepath.Join(saves, folder); !isDir(dir) {
				break
			}
		}
	} else if here != nil {
		if err := a.worldSafetyCopy(g, *here); err != nil {
			return err
		}
	} else if isDir(dir) { // level.dat'ı olmayan yarım bir klasör
		if err := a.worldSafetyCopy(g, mcWorld{Folder: m.World, Dir: dir}); err != nil {
			return err
		}
	}
	// Yedekteki dosyalar "saves/<m.World>" altına açılır. Önce o klasör (varsa) kenara alınır; yeni klasöre
	// açılacaksa açıldıktan sonra yeni adına taşınır ve kenardaki geri konur.
	orig := filepath.Join(saves, m.World)
	old := ""
	if isDir(orig) {
		old = orig + ".saveharbor-old-" + time.Now().Format("20060102150405")
		if err := os.Rename(orig, old); err != nil {
			return i18n.E("couldn't replace the world; close Minecraft (or leave the world) and try again")
		}
	}
	rollback := func() {
		_ = os.RemoveAll(orig)
		if old != "" {
			_ = os.Rename(old, orig)
		}
	}
	res, err := core.Restore(zipPath, a.vars(g), []string{mcSavesRule + "/" + core.GlobEscape(m.World)})
	if err == nil && res.Written == 0 {
		err = i18n.E("the backup has no files for this world")
	}
	if err == nil && asNew {
		if err = os.Rename(orig, dir); err == nil && old != "" {
			err = os.Rename(old, orig)
			old = ""
			if err != nil { // olmaması gerekir; yine de bu dünyayı kaybetme
				err = i18n.E("couldn't replace the world; close Minecraft (or leave the world) and try again")
			}
		}
	}
	if err != nil {
		rollback()
		return err
	}
	if old != "" {
		_ = os.RemoveAll(old)
	}
	// Geri yüklemeden önce alınmış ama yüklenmemiş yedekler artık bu dünyanın save'i değil (0.9.2 ile aynı).
	drop := map[string]bool{}
	if cur, ok := a.game(id); ok && !asNew {
		for _, n := range cur.UploadQueue {
			if mm, err := core.ReadMeta(filepath.Join(a.backupDir(id), n)); err == nil && strings.EqualFold(mm.World, m.World) && mm.Reason != "geri-yukleme-oncesi" {
				drop[n] = true
			}
		}
	}
	a.update(id, func(g *Game) {
		st := worldState(g, folder)
		st.Hash, st.Name, st.Version, st.Seed = m.Hash, m.WorldName, m.Version, m.Seed
		if asNew {
			st.Hash = "" // yeni klasör: ilk yedeğinde kendi adıyla yeniden yedeklensin
		}
		var keep []string
		for _, n := range g.UploadQueue {
			if !drop[n] {
				keep = append(keep, n)
			}
		}
		g.UploadQueue = keep
		g.PendingUpload = len(keep) > 0
	})
	a.pruneLocal(id)
	a.save()
	msg := i18n.Tf("%s: world \"%s\" (%s) restored %s (%d files).", g.Name, worldName, core.VersionFolder(m.Version), label, res.Written)
	if asNew {
		msg = i18n.Tf("%s: this PC already has a different world in the folder \"%s\", so the backup was added next to it as \"%s\" (%d files).", g.Name, m.World, folder, res.Written)
	}
	if res.Skipped > 0 {
		msg += i18n.Tf(" %d files couldn't be placed on this PC.", res.Skipped)
	}
	a.emit("success", id, msg)
	return nil
}

// worldSafetyCopy geri yüklemeden önce dünyanın şu anki halini saklar ("geri al" yedeği).
func (a *App) worldSafetyCopy(g *Game, w mcWorld) error {
	items, err := a.collectWorld(g, w, 0)
	defer core.Cleanup(items)
	if err != nil {
		return i18n.Errf("couldn't back up your current save first, so nothing was changed: %w", err)
	}
	if len(items) == 0 {
		return nil
	}
	hash, _ := core.Hash(items)
	now := time.Now()
	host, _ := os.Hostname()
	name := a.uniqueBackupName(g.ID, strings.TrimSuffix(core.BackupName(g.Name, w.Version, w.Name, now), ".zip")+"_geri-yukleme-oncesi.zip")
	if err := core.WriteZip(filepath.Join(a.backupDir(g.ID), name), items, core.Meta{Game: g.Name, GameKey: cloudKeys(g)[0], Created: now, Machine: host,
		Hash: hash, Reason: "geri-yukleme-oncesi", PlaySeconds: g.PlaySeconds, Version: w.Version, World: w.Folder, WorldName: w.Name}); err != nil {
		return i18n.Errf("couldn't back up your current save first, so nothing was changed: %w", err)
	}
	return nil
}

// ---------------------------------------------------------------- "Save" düğmesi: dünya dünya karşılaştırma

// WorldCompare Drive'daki bir sürüm/dünya ile bu bilgisayardaki dünyanın karşılaştırması.
type WorldCompare struct {
	Version      string       `json:"version"` // sürüm klasörü ("v1.21.4")
	World        string       `json:"world"`
	WorldName    string       `json:"worldName"`
	Seed         string       `json:"seed,omitempty"`
	Latest       *CloudBackup `json:"latest"`
	Count        int          `json:"count"`
	LocalVersion string       `json:"localVersion,omitempty"` // bu bilgisayardaki dünyanın sürümü ("" = dünya yok)
	LocalName    string       `json:"localName,omitempty"`    // bu bilgisayardaki dünyanın adı
	LocalNewest  time.Time    `json:"localNewest"`
	State        string       `json:"state"` // same | cloudNewer | localNewer | noLocal | otherVersion | otherWorld
}

func (a *App) worldCompare(g *Game, list []CloudBackup) ([]WorldCompare, string) {
	local := map[string]mcWorld{}
	for _, w := range a.mcWorlds(g) {
		local[strings.ToLower(w.Folder)] = w
	}
	byBucket := map[string]*WorldCompare{}
	var order []string
	for i := range list {
		c := list[i]
		if c.World == "" {
			continue
		}
		b := core.SlotKey(c.Version, c.World) + "#" + c.Seed
		wc := byBucket[b]
		if wc == nil {
			cp := c
			wc = &WorldCompare{Version: c.Version, World: c.World, WorldName: c.WorldName, Seed: c.Seed, Latest: &cp}
			byBucket[b] = wc
			order = append(order, b)
		}
		wc.Count++
	}
	overall := "same"
	var out []WorldCompare
	for _, b := range order {
		wc := byBucket[b]
		st := g.Worlds[strings.ToLower(wc.World)]
		lw, has := local[strings.ToLower(wc.World)]
		switch {
		case !has:
			wc.State = "noLocal"
		default:
			wc.LocalVersion, wc.LocalNewest, wc.LocalName = core.VersionFolder(lw.Version), lw.Mod, lw.Name
			switch {
			case lw.Seed != "" && wc.Seed != "" && lw.Seed != wc.Seed:
				wc.State = "otherWorld" // bu bilgisayardaki aynı adlı klasör başka bir dünya
			case !strings.EqualFold(wc.LocalVersion, wc.Version):
				wc.State = "otherVersion"
			case st != nil && wc.Latest.Hash != "" && (wc.Latest.Hash == st.Hash || wc.Latest.Hash == st.CloudBaseHash):
				wc.State = "same"
			case wc.Latest.Created.After(lw.Mod.Add(time.Minute)):
				wc.State = "cloudNewer"
				overall = "cloudNewer"
			default:
				wc.State = "localNewer"
			}
		}
		out = append(out, *wc)
	}
	if len(out) == 0 {
		overall = "none"
	}
	return out, overall
}

// cloudBackupOf Drive dosyasını arayüzün yedek kaydına çevirir.
func cloudBackupOf(g *Game, f cloudFile) CloudBackup {
	play, _ := strconv.ParseInt(f.AppProperties["shPlay"], 10, 64)
	return CloudBackup{ID: f.ID, Name: f.Name, Created: cloudTime(f.File), Size: f.Size(), Hash: f.AppProperties["shHash"],
		Machine: f.AppProperties["shMachine"], Play: play, Version: f.Version, World: f.World, WorldName: f.WorldName, Seed: f.Seed,
		Pinned: cloudPinned(g, f.File)}
}
