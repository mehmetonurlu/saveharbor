// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package main

import (
	"archive/zip"
	"bufio"

	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"saveharbor/internal/i18n"
	"saveharbor/internal/winx"
)

const disabledSuffix = "_SaveHarbor_Kapali"

// Bilinen mod klasörleri (oyun klasörüne göre).
var knownModDirs = []string{
	`archive\pc\mod`, `r6\scripts`, `r6\tweaks`, `red4ext\plugins`, `bin\x64\plugins\cyber_engine_tweaks\mods`,
	`BepInEx\plugins`, `Mods`, `mods`, `Data`, `Content\Paks\~mods`, `MelonLoader\Mods`, `UserLibs`,
}

func (a *App) modDirAbs(g *Game, f string) string {
	if filepath.IsAbs(f) {
		return f
	}
	return filepath.Join(g.InstallDir, f)
}

func disabledDir(modDir string) string {
	return filepath.Join(filepath.Dir(modDir), filepath.Base(modDir)+disabledSuffix)
}

// ModEntry mod klasöründeki bir öğe.
type ModEntry struct {
	Name    string    `json:"name"`
	IsDir   bool      `json:"isDir"`
	Size    int64     `json:"size"`
	Enabled bool      `json:"enabled"`
	Mod     time.Time `json:"mod"`
}

// ModFolderView arayüze giden mod klasörü.
type ModFolderView struct {
	Key     string     `json:"key"`
	Path    string     `json:"path"`
	Exists  bool       `json:"exists"`
	Entries []ModEntry `json:"entries"`
}

func dirSize(p string) int64 {
	var n int64
	c := 0
	_ = filepath.Walk(p, func(_ string, info os.FileInfo, err error) error {
		c++
		if err != nil || c > 5000 {
			return filepath.SkipDir
		}
		if !info.IsDir() {
			n += info.Size()
		}
		return nil
	})
	return n
}

func listModDir(dir string, enabled bool) []ModEntry {
	entries, _ := os.ReadDir(dir)
	var out []ModEntry
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), disabledSuffix) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		me := ModEntry{Name: e.Name(), IsDir: e.IsDir(), Enabled: enabled, Mod: info.ModTime()}
		if e.IsDir() {
			me.Size = dirSize(filepath.Join(dir, e.Name()))
		} else {
			me.Size = info.Size()
		}
		out = append(out, me)
	}
	return out
}

func (a *App) modsView(id string) ([]ModFolderView, []string, error) {
	g, ok := a.game(id)
	if !ok {
		return nil, nil, errGameNotFound
	}
	var views []ModFolderView
	have := map[string]bool{}
	for _, f := range g.ModFolders {
		p := a.modDirAbs(g, f)
		have[strings.ToLower(p)] = true
		v := ModFolderView{Key: f, Path: p, Exists: isDir(p)}
		v.Entries = append(listModDir(p, true), listModDir(disabledDir(p), false)...)
		sort.Slice(v.Entries, func(i, j int) bool {
			return strings.ToLower(v.Entries[i].Name) < strings.ToLower(v.Entries[j].Name)
		})
		views = append(views, v)
	}
	var sugg []string
	for _, k := range knownModDirs {
		p := filepath.Join(g.InstallDir, k)
		if isDir(p) && !have[strings.ToLower(p)] {
			if k == "Data" && !isFile(filepath.Join(g.InstallDir, "Data", "Skyrim.esm")) && !isFile(filepath.Join(g.InstallDir, "Data", "Fallout4.esm")) {
				continue
			}
			sugg = append(sugg, k)
		}
	}
	return views, sugg, nil
}

func (a *App) addModFolder(id, path string) error {
	g, ok := a.game(id)
	if !ok {
		return errGameNotFound
	}
	key := path
	if filepath.IsAbs(path) {
		if rel, err := filepath.Rel(g.InstallDir, path); err == nil && !escapesDir(rel) {
			key = rel
		}
	}
	if !isDir(a.modDirAbs(g, key)) {
		if err := os.MkdirAll(a.modDirAbs(g, key), 0o755); err != nil {
			return err
		}
	}
	a.update(id, func(g *Game) {
		for _, f := range g.ModFolders {
			if strings.EqualFold(f, key) {
				return
			}
		}
		g.ModFolders = append(g.ModFolders, key)
	})
	a.save()
	return nil
}

func (a *App) removeModFolder(id, key string) {
	a.update(id, func(g *Game) {
		var out []string
		for _, f := range g.ModFolders {
			if f != key {
				out = append(out, f)
			}
		}
		g.ModFolders = out
	})
	a.save()
}

func (a *App) checkModFolder(g *Game, key string) (string, error) {
	for _, f := range g.ModFolders {
		if f == key {
			return a.modDirAbs(g, f), nil
		}
	}
	return "", i18n.E("mod folder not found")
}

// escapesDir göreli yol bulunduğu klasörün dışına çıkıyor mu ("..", `..\x`)? "..yedek" gibi adlar çıkmaz (0.9.3).
func escapesDir(rel string) bool {
	rel = filepath.Clean(rel)
	return rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || hasDotDotPart(rel)
}

// hasDotDotPart yolun bir parçası üst klasör anlamına geliyor mu? Windows sondaki nokta ve boşlukları
// attığı için "... " gibi parçalar da sayılır; "Mods..v2" gibi adlar sayılmaz (0.9.3).
func hasDotDotPart(p string) bool {
	for _, part := range strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' }) {
		if strings.Trim(part, ". ") == "" && strings.Contains(part, "..") {
			return true
		}
	}
	return false
}

func validName(name string) bool {
	return name != "" && name == filepath.Base(name) && name != "." && name != ".."
}

// toggleMod modu açar/kapatır (kapalı modlar yan klasöre taşınır, oyun onları görmez).
func (a *App) toggleMod(id, key, name string) error {
	g, ok := a.game(id)
	if !ok {
		return errGameNotFound
	}
	if _, running := a.isRunning(id); running {
		return i18n.E("mods can't be changed while the game is running")
	}
	dir, err := a.checkModFolder(g, key)
	if err != nil || !validName(name) {
		return i18n.E("invalid mod")
	}
	on, off := filepath.Join(dir, name), filepath.Join(disabledDir(dir), name)
	if _, err := os.Stat(on); err == nil {
		_ = os.MkdirAll(disabledDir(dir), 0o755)
		return os.Rename(on, off)
	}
	if _, err := os.Stat(off); err == nil {
		return os.Rename(off, on)
	}
	return i18n.E("mod not found")
}

func (a *App) deleteMod(id, key, name string) error {
	g, ok := a.game(id)
	if !ok {
		return errGameNotFound
	}
	dir, err := a.checkModFolder(g, key)
	if err != nil || !validName(name) {
		return i18n.E("invalid mod")
	}
	for _, p := range []string{filepath.Join(dir, name), filepath.Join(disabledDir(dir), name)} {
		if st, err := os.Stat(p); err == nil {
			return winx.Recycle(p, st.IsDir())
		}
	}
	return i18n.E("mod not found")
}

// installMods seçilen dosyaları mod klasörüne kurar. Zip'in içi oyun klasörü yapısındaysa
// (ör. archive/..., bin/..., r6/...) oyun klasörüne açar; üzerine yazılan dosyaların yedeği alınır.
func (a *App) installMods(id, key string, files []string) (string, error) {
	g, ok := a.game(id)
	if !ok {
		return "", errGameNotFound
	}
	dir, err := a.checkModFolder(g, key)
	if err != nil {
		return "", err
	}
	_ = os.MkdirAll(dir, 0o755)
	var notes []string
	for _, f := range files {
		ext := strings.ToLower(filepath.Ext(f))
		switch ext {
		case ".zip":
			target, err := a.extractZipMod(g, dir, f)
			if err != nil {
				return "", fmt.Errorf("%s: %w", filepath.Base(f), err)
			}
			notes = append(notes, filepath.Base(f)+" → "+target)
		case ".7z", ".rar":
			target, err := a.extractTarMod(g, dir, f)
			if err != nil {
				return "", fmt.Errorf("%s: %w", filepath.Base(f), err)
			}
			notes = append(notes, filepath.Base(f)+" → "+target)
		default:
			if err := copyFile(f, filepath.Join(dir, filepath.Base(f))); err != nil {
				return "", err
			}
			notes = append(notes, filepath.Base(f)+" → "+i18n.T("mod folder"))
		}
	}
	return strings.Join(notes, "\n"), nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

// rootStyle arşivin en üst klasörleri oyun klasöründe zaten var mı?
func rootStyle(g *Game, tops []string) bool {
	for _, t := range tops {
		if t == "" {
			continue
		}
		if isDir(filepath.Join(g.InstallDir, t)) && !strings.EqualFold(t, filepath.Base(g.InstallDir)) {
			return true
		}
	}
	return false
}

func topLevel(names []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, n := range names {
		n = strings.TrimPrefix(strings.ReplaceAll(n, `\`, "/"), "./")
		i := strings.Index(n, "/")
		if i <= 0 {
			continue
		}
		t := n[:i]
		if !seen[strings.ToLower(t)] {
			seen[strings.ToLower(t)] = true
			out = append(out, t)
		}
	}
	return out
}

func (a *App) extractZipMod(g *Game, modDir, zipPath string) (string, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", err
	}
	defer zr.Close()
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	dest, label := modDir, i18n.T("mod folder")
	if rootStyle(g, topLevel(names)) {
		dest, label = g.InstallDir, i18n.T("game folder")
	}
	backup := filepath.Join(g.InstallDir, "_SaveHarbor_ModYedek", time.Now().Format("2006-01-02_15-04-05"))
	for _, f := range zr.File {
		name := strings.ReplaceAll(f.Name, `\`, "/")
		if strings.HasSuffix(name, "/") {
			continue
		}
		clean := filepath.Clean(filepath.FromSlash(name))
		// "C:x" gibi sürücülü adlar Windows'ta hedef klasörün dışına (ya da dosya akışına) yazabilir.
		if hasDotDotPart(clean) || filepath.IsAbs(clean) || filepath.VolumeName(clean) != "" || strings.Contains(clean, ":") {
			continue
		}
		target := filepath.Join(dest, clean)
		if dest == g.InstallDir && isFile(target) {
			bk := filepath.Join(backup, clean)
			_ = os.MkdirAll(filepath.Dir(bk), 0o755)
			_ = copyFile(target, bk)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return "", err
		}
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		out, err := os.Create(target)
		if err != nil {
			rc.Close()
			return "", err
		}
		_, err = io.Copy(out, rc)
		rc.Close()
		out.Close()
		if err != nil {
			return "", err
		}
	}
	return label, nil
}

// extractTarMod .7z/.rar için Windows'un yerleşik tar.exe'sini kullanır (Windows 11).
func (a *App) extractTarMod(g *Game, modDir, archive string) (string, error) {
	tarExe := filepath.Join(os.Getenv("WINDIR"), "System32", "tar.exe")
	list := winx.HiddenCmd(tarExe, "-tf", archive)
	out, err := list.Output()
	if err != nil {
		return "", i18n.E("this archive type couldn't be opened (Windows 10 doesn't support .7z/.rar; convert it to zip and try again)")
	}
	var names []string
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		names = append(names, sc.Text())
	}
	dest, label := modDir, i18n.T("mod folder")
	if rootStyle(g, topLevel(names)) {
		dest, label = g.InstallDir, i18n.T("game folder")
		// zip'teki gibi: oyun klasöründe üzerine yazılacak dosyaların yedeği alınır (.7z/.rar'da eksikti).
		backup := filepath.Join(g.InstallDir, "_SaveHarbor_ModYedek", time.Now().Format("2006-01-02_15-04-05"))
		for _, n := range names {
			n = strings.ReplaceAll(strings.TrimSpace(n), `\`, "/")
			if n == "" || strings.HasSuffix(n, "/") {
				continue
			}
			clean := filepath.Clean(filepath.FromSlash(n))
			if hasDotDotPart(clean) || filepath.IsAbs(clean) || filepath.VolumeName(clean) != "" || strings.Contains(clean, ":") {
				continue
			}
			if target := filepath.Join(dest, clean); isFile(target) {
				bk := filepath.Join(backup, clean)
				_ = os.MkdirAll(filepath.Dir(bk), 0o755)
				_ = copyFile(target, bk)
			}
		}
	}
	x := winx.HiddenCmd(tarExe, "-xf", archive, "-C", dest)
	if b, err := x.CombinedOutput(); err != nil {
		return "", i18n.Errf("couldn't extract: %s", strings.TrimSpace(string(b)))
	}
	return label, nil
}

func (a *App) isRunning(id string) (time.Time, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	t, ok := a.running[id]
	return t, ok
}
