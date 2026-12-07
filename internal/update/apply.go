// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package update

import (
	"archive/zip"

	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"saveharbor/internal/i18n"
)

// Extract doğrulanmış paketi bir klasöre açar. Klasör dışına çıkan ya da şüpheli adlı
// dosyalar reddedilir. Pakette SaveHarbor.exe olmak zorunda.
func Extract(zipPath, dir string) ([]string, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, i18n.Errf("couldn't open the package: %v", err)
	}
	defer zr.Close()
	_ = os.RemoveAll(dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	root, _ := filepath.Abs(dir)
	var files []string
	hasExe := false
	for _, f := range zr.File {
		name := filepath.ToSlash(f.Name)
		if f.FileInfo().IsDir() {
			continue
		}
		if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, "..") || strings.Contains(name, ":") || strings.Contains(name, `\`) {
			return nil, i18n.Errf("invalid file name in package: %q", f.Name)
		}
		target := filepath.Join(root, filepath.FromSlash(name))
		if !strings.HasPrefix(target, root+string(os.PathSeparator)) {
			return nil, i18n.Errf("invalid file name in package: %q", f.Name)
		}
		if strings.EqualFold(name, "SaveHarbor.exe") {
			hasExe = true
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return nil, err
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		out, err := os.Create(target)
		if err != nil {
			rc.Close()
			return nil, err
		}
		_, err = io.Copy(out, io.LimitReader(rc, 1<<30))
		rc.Close()
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return nil, err
		}
		files = append(files, name)
	}
	if !hasExe {
		return nil, i18n.E("SaveHarbor.exe is missing from the package")
	}
	return files, nil
}

// OldSuffix yer değiştirmede eski dosyanın aldığı ek (kurulum sihirbazıyla aynı).
const OldSuffix = ".old"

// Swap staged klasördeki dosyaları installDir'e koyar. Her eski dosya önce "<ad>.old" olur
// (Windows çalışan exe'nin üzerine yazdırmaz ama adını değiştirtir). Bir adım bile
// başarısız olursa yapılan her şey geri alınır. Dönen undo, sonradan geri dönmek içindir.
func Swap(stagedDir, installDir string, files []string) (undo func() error, err error) {
	type step struct{ target, old string }
	var done []step
	rollback := func() error {
		var first error
		for i := len(done) - 1; i >= 0; i-- {
			s := done[i]
			if s.old != "" {
				os.Remove(s.target)
				if e := os.Rename(s.old, s.target); e != nil && first == nil {
					first = e
				}
			} else if e := os.Remove(s.target); e != nil && !os.IsNotExist(e) && first == nil {
				first = e
			}
		}
		return first
	}
	for _, name := range files {
		src := filepath.Join(stagedDir, filepath.FromSlash(name))
		target := filepath.Join(installDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			rollback()
			return nil, err
		}
		st := step{target: target}
		if _, e := os.Stat(target); e == nil {
			st.old = target + OldSuffix
			if os.Remove(st.old) != nil { // önceki güncellemeden kalan hâlâ kullanımdaysa başka ad
				if _, serr := os.Stat(st.old); serr == nil {
					st.old = fmt.Sprintf("%s.%d%s", target, time.Now().UnixNano(), OldSuffix)
				}
			}
			if e := os.Rename(target, st.old); e != nil {
				rollback()
				return nil, i18n.Errf("couldn't replace %s: %v", name, e)
			}
		}
		done = append(done, st)
		if e := copyFile(src, target); e != nil {
			rollback()
			return nil, i18n.Errf("couldn't write %s: %v", name, e)
		}
	}
	return rollback, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".new"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

// CleanupOld önceki güncellemeden kalan .old dosyalarını siler (kullanımdakiler kalır).
func CleanupOld(installDir string) {
	ents, _ := os.ReadDir(installDir)
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), OldSuffix) {
			os.Remove(filepath.Join(installDir, e.Name()))
		}
	}
}
