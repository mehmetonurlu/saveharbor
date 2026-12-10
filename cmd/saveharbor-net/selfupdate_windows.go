// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

//go:build windows

package main

import (
	"archive/zip"

	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"saveharbor/internal/i18n"
	"saveharbor/internal/netproto"
	"saveharbor/internal/netsvc"
	"saveharbor/internal/update"
)

var updateExit = make(chan struct{})

// selfUpdate SaveHarbor'un indirdiği güncelleme paketinden servisi yeniler — UAC'sız.
// Paketi kendi (kullanıcının yazamadığı) klasörüne kopyalar, imzayı KENDİSİ doğrular
// (uygulamaya güvenmez), sadece saveharbor-net.exe ve wintun.dll'yi alır, sonra kapanır;
// SaveHarbor servisi bir sonraki istekte yeniden başlatır.
//
// Güvenlik (0.8.1): servis SYSTEM olarak çalışır; kullanıcının verdiği yolu okumak, normalde
// kullanıcının açamadığı bir dosyayı okumak demek olabilir. Bu yüzden:
//   - sadece yerel diskte (C:\...) normal dosya kabul edilir: \\sunucu\paylaşım yolu SYSTEM'i
//     bilgisayar hesabıyla dışarıya bağlatırdı (NTLM aktarma saldırısı), \\.\ aygıt/boru yolları da reddedilir;
//   - kopya, sadece SYSTEM ve yöneticilerin girebildiği upd\ klasörüne yazılır;
//   - herhangi bir hatada upd\ hemen silinir (0.8.0'da imzası tutmayan kopya kullanıcıların okuyabildiği yerde kalıyordu).
func selfUpdate(h *netsvc.Host, r netproto.Request) (err error) {
	if update.Compare(r.Version, Version) <= 0 {
		return i18n.E("the service is already up to date")
	}
	if err := checkLocalFile(r.Zip, 64<<20); err != nil {
		return err
	}
	if err := checkLocalFile(r.Sig, 64<<10); err != nil {
		return err
	}
	dir := filepath.Join(installDir(), "upd")
	_ = os.RemoveAll(dir)
	if err := makePrivateDir(dir); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(dir)
		}
	}()
	pkg := filepath.Join(dir, "paket.zip")
	if err := copyFile(r.Zip, pkg); err != nil {
		return i18n.E("couldn't read the package")
	}
	f, err := os.Open(r.Sig)
	if err != nil {
		return i18n.E("couldn't read the signature file")
	}
	sig, err := io.ReadAll(io.LimitReader(f, 64<<10))
	f.Close()
	if err != nil {
		return i18n.E("couldn't read the signature file")
	}
	if err := update.Verify(pkg, sig, r.Version, update.ParsePublicKeys(update.PublicKeys)); err != nil {
		return err
	}
	got, err := extractNet(pkg, dir)
	if err != nil {
		return err
	}
	if !got["saveharbor-net.exe"] {
		return i18n.E("saveharbor-net.exe is missing from the package")
	}
	for name := range got {
		dst := filepath.Join(installDir(), name)
		_ = os.Remove(dst + ".old")
		if _, err := os.Stat(dst); err == nil {
			if err := os.Rename(dst, dst+".old"); err != nil { // çalışan exe/dll yeniden adlandırılabilir
				return err
			}
		}
		if err := os.Rename(filepath.Join(dir, name), dst); err != nil {
			_ = os.Rename(dst+".old", dst)
			return err
		}
	}
	go func() {
		time.Sleep(500 * time.Millisecond) // önce cevap gitsin
		close(updateExit)
	}()
	return nil
}

func extractNet(pkg, dir string) (map[string]bool, error) {
	zr, err := zip.OpenReader(pkg)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	got := map[string]bool{}
	for _, f := range zr.File {
		name := strings.ToLower(filepath.Base(filepath.ToSlash(f.Name)))
		if name != "saveharbor-net.exe" && name != "wintun.dll" {
			continue
		}
		if f.UncompressedSize64 > 64<<20 { // sessizce kırpılmış bir exe kurulmasın
			return nil, io.ErrUnexpectedEOF
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		dst := filepath.Join(dir, name)
		out, err := os.Create(dst)
		if err != nil {
			rc.Close()
			return nil, err
		}
		_, err = io.Copy(out, rc)
		rc.Close()
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(dst)
			return nil, err
		}
		got[name] = true
	}
	return got, nil
}

// makePrivateDir sadece SYSTEM ve yöneticilerin erişebildiği bir klasör oluşturur
// (Program Files'tan devralınan "Users: okuma" izni yok).
func makePrivateDir(dir string) error {
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;GA;;;SY)(A;OICI;GA;;;BA)")
	if err != nil {
		return err
	}
	sa := &windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(*sa))
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	return windows.CreateDirectory(p, sa)
}

// cleanOld önceki güncellemeden kalanları siler.
func cleanOld() {
	d := installDir()
	_ = os.RemoveAll(filepath.Join(d, "upd"))
	for _, n := range []string{"saveharbor-net.exe.old", "wintun.dll.old"} {
		_ = os.Remove(filepath.Join(d, n))
	}
}
