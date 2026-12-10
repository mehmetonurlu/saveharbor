// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package core

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"saveharbor/internal/i18n"
)

const metaName = "saveharbor.json"

// ErrTooBig save boyutu sınırı aşıldığında döner (yanlış kural koca klasörü yakalamasın diye).
var ErrTooBig = i18n.E("the save is over the size limit")

// FileItem yedeklenecek bir dosya.
type FileItem struct {
	Abs      string
	Portable string
	Size     int64
	Mod      time.Time
	Temp     bool // kayıt defteri dışa aktarımı gibi geçici dosya
}

// RegPrefix kayıt defteri kurallarının ön eki ("reg:HKEY_CURRENT_USER/Software/...").
const RegPrefix = "reg:"

// RegistryExport / RegistryImport Windows katmanı tarafından ayarlanır.
var (
	RegistryExport func(key, dst string) error
	RegistryImport func(src string) error
)

// Cleanup geçici dosyaları siler.
func Cleanup(items []FileItem) {
	for _, it := range items {
		if it.Temp {
			os.Remove(it.Abs)
		}
	}
}

func regFileName(key string) string {
	r := strings.NewReplacer("/", "_", `\`, "_", ":", "_", "*", "_", "?", "_", `"`, "_", "<", "_", ">", "_", "|", "_", " ", "_")
	return r.Replace(key) + ".reg"
}

// Meta yedek zip'inin içindeki bilgi dosyası.
type Meta struct {
	App     string    `json:"app"`
	Format  int       `json:"format"`
	Game    string    `json:"game"`
	GameKey string    `json:"gameKey"`
	Created time.Time `json:"created"`
	Machine string    `json:"machine"`
	Hash    string    `json:"hash"`
	Files   int       `json:"files"`
	Bytes   int64     `json:"bytes"`
	Reason  string    `json:"reason,omitempty"`
	// Save zaman çizelgesi (0.9.1): yedek alındığında oyunun toplam oynama süresi (saniye).
	PlaySeconds int64 `json:"playSeconds,omitempty"`
	// Sürüm ve dünya bazlı yedek (0.9.6, Minecraft): oyunun sürümü, dünyanın klasör adı ve oyunda görünen adı.
	// Boşsa yedek oyunun bütün save'ini kapsar.
	Version   string `json:"version,omitempty"`
	World     string `json:"world,omitempty"`
	WorldName string `json:"worldName,omitempty"`
	Seed      string `json:"seed,omitempty"` // dünya tohumunun kısa etiketi (WorldInfo.SeedTag)
}

// Collect kuralları bu bilgisayarda çözer ve yedeklenecek dosyaları toplar.
func Collect(rules []string, v Vars, maxBytes int64) ([]FileItem, error) {
	seen := map[string]bool{}
	var items []FileItem
	var total int64
	add := func(p string, info fs.FileInfo) error {
		k := strings.ToLower(p)
		if seen[k] {
			return nil
		}
		seen[k] = true
		items = append(items, FileItem{Abs: p, Portable: Contract(p, v), Size: info.Size(), Mod: info.ModTime()})
		total += info.Size()
		if maxBytes > 0 && total > maxBytes {
			return ErrTooBig
		}
		return nil
	}
	for _, rule := range rules {
		if strings.HasPrefix(rule, RegPrefix) {
			if RegistryExport == nil {
				continue
			}
			f, err := os.CreateTemp("", "saveharbor-reg-*.reg")
			if err != nil {
				continue
			}
			tmp := f.Name()
			f.Close()
			if err := RegistryExport(strings.TrimPrefix(rule, RegPrefix), tmp); err != nil {
				os.Remove(tmp)
				continue
			}
			if st, err := os.Stat(tmp); err == nil {
				items = append(items, FileItem{Abs: tmp, Portable: "<registry>/" + regFileName(strings.TrimPrefix(rule, RegPrefix)), Size: st.Size(), Temp: true})
			}
			continue
		}
		pat, ok := Expand(rule, v)
		if !ok {
			continue
		}
		for _, m := range Glob(pat) {
			info, err := os.Stat(m)
			if err != nil {
				continue
			}
			if !info.IsDir() {
				if err := add(m, info); err != nil {
					Cleanup(items)
					return nil, err
				}
				continue
			}
			err = filepath.WalkDir(m, func(p string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return nil
				}
				fi, err := d.Info()
				if err != nil || !fi.Mode().IsRegular() {
					return nil
				}
				return add(p, fi)
			})
			if err != nil {
				Cleanup(items)
				return nil, err
			}
		}
	}
	sort.Slice(items, func(i, j int) bool { return strings.ToLower(items[i].Portable) < strings.ToLower(items[j].Portable) })
	return items, nil
}

// Hash dosya içeriklerinden kararlı bir özet üretir (değişiklik var mı diye bakmak için).
func Hash(items []FileItem) (string, error) {
	h := sha256.New()
	for _, it := range items {
		f, err := os.Open(it.Abs)
		if err != nil {
			continue
		}
		fh := sha256.New()
		_, err = io.Copy(fh, f)
		f.Close()
		if err != nil {
			continue
		}
		fmt.Fprintf(h, "%s\x00%x\n", strings.ToLower(it.Portable), fh.Sum(nil))
	}
	return hex.EncodeToString(h.Sum(nil))[:32], nil
}

// Newest dosyaların en yeni değişiklik zamanı.
func Newest(items []FileItem) time.Time {
	var t time.Time
	for _, it := range items {
		if it.Mod.After(t) {
			t = it.Mod
		}
	}
	return t
}

// TotalSize toplam bayt.
func TotalSize(items []FileItem) int64 {
	var n int64
	for _, it := range items {
		n += it.Size
	}
	return n
}

// WriteZip yedeği oluşturur.
func WriteZip(dst string, items []FileItem, meta Meta) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	meta.App = "SaveHarbor"
	meta.Format = 1
	meta.Files = len(items)
	meta.Bytes = TotalSize(items)
	mb, _ := json.MarshalIndent(meta, "", "  ")
	w, err := zw.CreateHeader(&zip.FileHeader{Name: metaName, Method: zip.Deflate, Modified: meta.Created})
	if err == nil {
		_, err = w.Write(mb)
	}
	for _, it := range items {
		if err != nil {
			break
		}
		var src *os.File
		src, err = os.Open(it.Abs)
		if err != nil {
			break
		}
		hdr := &zip.FileHeader{Name: PortableToZip(it.Portable), Method: zip.Deflate, Modified: it.Mod}
		var dw io.Writer
		dw, err = zw.CreateHeader(hdr)
		if err == nil {
			_, err = io.Copy(dw, src)
		}
		src.Close()
	}
	if cerr := zw.Close(); err == nil {
		err = cerr
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		// Bütünlük (0.9.1): yarım kalmış ya da bozuk bir zip "yedek" gibi görünmesin.
		err = VerifyZip(tmp)
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

// ErrBadZip yedek zip'i açılamıyor ya da içi bozuk.
var ErrBadZip = i18n.E("the backup file is damaged")

// VerifyZip yedeği baştan sona okur: her dosyanın CRC32'si tutuyor mu ve bilgi dosyası var mı.
// Bozuk bir yedekten geri yükleme yapılmasın, yarım yazılmış bir zip yedek sayılmasın diye.
func VerifyZip(p string) error {
	zr, err := zip.OpenReader(p)
	if err != nil {
		return ErrBadZip
	}
	defer zr.Close()
	hasMeta := false
	for _, f := range zr.File {
		if f.Name == metaName {
			hasMeta = true
		}
		if strings.HasSuffix(f.Name, "/") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return ErrBadZip
		}
		_, err = io.Copy(io.Discard, rc) // archive/zip sonda CRC32'yi denetler
		rc.Close()
		if err != nil {
			return ErrBadZip
		}
	}
	if !hasMeta {
		return ErrBadZip
	}
	return nil
}

// ReadMeta zip içindeki bilgi dosyasını okur.
func ReadMeta(zipPath string) (Meta, error) {
	var m Meta
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return m, err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name == metaName {
			rc, err := f.Open()
			if err != nil {
				return m, err
			}
			defer rc.Close()
			err = json.NewDecoder(rc).Decode(&m)
			return m, err
		}
	}
	return m, i18n.E("not a SaveHarbor backup")
}

// RestoreResult geri yükleme özeti.
type RestoreResult struct {
	Written int
	Skipped int
}

// Restore yedeği bu bilgisayardaki gerçek konumlara açar. Fazla dosyaları silmez.
// 0.9.3: sadece oyunun save kurallarının (rules) kapsadığı yerlere ve kayıt defteri anahtarlarına yazar;
// kuralların dışına çıkan girdiler atlanır (Skipped).
func Restore(zipPath string, v Vars, rules []string) (RestoreResult, error) {
	var res RestoreResult
	// Önce tamamını doğrula: bozuk bir yedek save'in yarısını değiştirip yarısını bırakmasın.
	if err := VerifyZip(zipPath); err != nil {
		return res, err
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return res, err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name == metaName || strings.HasSuffix(f.Name, "/") {
			continue
		}
		if strings.HasPrefix(f.Name, "[registry]/") {
			key := regAllowedKey(f.Name, rules)
			if RegistryImport == nil || key == "" {
				res.Skipped++
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return res, err
			}
			data, err := io.ReadAll(io.LimitReader(rc, 64<<20))
			rc.Close()
			if err != nil {
				return res, err
			}
			if !RegFileAllowed(data, key) { // içinde kuralın dışında bir anahtar var: hiç içe aktarma
				res.Skipped++
				continue
			}
			tmp, err := os.CreateTemp("", "saveharbor-imp-*.reg")
			if err != nil {
				return res, err
			}
			_, err = tmp.Write(data)
			tmp.Close()
			if err == nil {
				err = RegistryImport(tmp.Name())
			}
			os.Remove(tmp.Name())
			if err != nil {
				res.Skipped++
				continue
			}
			res.Written++
			continue
		}
		target, ok := ZipToPath(f.Name, v)
		if !ok || !PathAllowed(target, rules, v) {
			res.Skipped++
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return res, err
		}
		rc, err := f.Open()
		if err != nil {
			return res, err
		}
		tmp := target + ".shtmp"
		out, err := os.Create(tmp)
		if err != nil {
			rc.Close()
			return res, err
		}
		_, err = io.Copy(out, rc)
		rc.Close()
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(tmp)
			return res, err
		}
		// Önce silinmez: Rename üzerine yazar; yazamazsa eski save yerinde kalır.
		if err := os.Rename(tmp, target); err != nil {
			os.Remove(tmp)
			return res, err
		}
		if !f.Modified.IsZero() {
			_ = os.Chtimes(target, f.Modified, f.Modified)
		}
		res.Written++
	}
	return res, nil
}
