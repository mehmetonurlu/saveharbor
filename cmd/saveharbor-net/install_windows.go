// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

//go:build windows

package main

import (
	"encoding/json"

	"io"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/eventlog"
	"golang.org/x/sys/windows/svc/mgr"

	"saveharbor/internal/i18n"
	"saveharbor/internal/netproto"
)

const fwRule = "SaveHarbor Ag Servisi"

// TargetDir servis dosyalarının yeri. Kullanıcının yazamadığı bir klasör olmalı:
// servis SYSTEM olarak çalışır; LOCALAPPDATA'da olsaydı yetki yükseltme açığı olurdu.
func TargetDir() (string, error) {
	pf, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return "", err
	}
	return filepath.Join(pf, "SaveHarbor", "Net"), nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(in, 64<<20+1))
	if err == nil && n > 64<<20 {
		err = io.ErrShortWrite // 64 MB üstü: sessizce kırpma, hata ver
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	hadOld := false
	if _, err := os.Stat(dst); err == nil {
		_ = os.Remove(dst + ".old")
		if err := os.Rename(dst, dst+".old"); err != nil {
			_ = os.Remove(tmp)
			return err
		}
		hadOld = true
	}
	if err := os.Rename(tmp, dst); err != nil {
		if hadOld {
			_ = os.Rename(dst+".old", dst) // eski dosyayı geri koy
		}
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func stopService(s *mgr.Service) {
	st, err := s.Query()
	if err != nil || st.State == svc.Stopped {
		return
	}
	_, _ = s.Control(svc.Stop)
	for i := 0; i < 50; i++ {
		time.Sleep(200 * time.Millisecond)
		if st, err := s.Query(); err != nil || st.State == svc.Stopped {
			return
		}
	}
}

// install servisi kurar ya da günceller (yönetici olarak çalışır).
func install(sid string) error {
	if sid != "" && !sidRe.MatchString(sid) {
		return i18n.E("invalid user id (SID)")
	}
	src := installDir()
	dst, err := TargetDir()
	if err != nil {
		return err
	}
	m, err := mgr.Connect()
	if err != nil {
		return i18n.Errf("service manager: %v", err)
	}
	defer m.Disconnect()
	if s, err := m.OpenService(netproto.ServiceName); err == nil {
		stopService(s)
		s.Close()
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	if filepath.Clean(src) != filepath.Clean(dst) {
		for _, f := range []string{"saveharbor-net.exe", "wintun.dll"} {
			if err := copyFile(filepath.Join(src, f), filepath.Join(dst, f)); err != nil {
				return i18n.Errf("couldn't copy %s: %v", f, err)
			}
		}
	}
	b, _ := json.Marshal(config{AllowSID: sid})
	if err := os.WriteFile(filepath.Join(dst, "config.json"), b, 0o644); err != nil {
		return err
	}
	_ = os.WriteFile(filepath.Join(dst, "version.txt"), []byte(Version), 0o644)
	exe := filepath.Join(dst, "saveharbor-net.exe")
	cfg := mgr.Config{StartType: mgr.StartManual, DisplayName: "SaveHarbor Network Service",
		Description:    "SaveHarbor Play Together: a virtual LAN with your friends. Runs only while you use SaveHarbor.",
		BinaryPathName: `"` + exe + `" service`}
	s, err := m.OpenService(netproto.ServiceName)
	if err == nil {
		// UpdateConfig verilen yapıyı olduğu gibi ChangeServiceConfig'e yollar: ServiceType 0 kalırsa
		// Windows "parametre hatalı" der (0.8.0'da yeniden kurulum bu yüzden başarısızdı). Önce mevcut
		// ayarları okuyup sadece değişenleri yazıyoruz.
		var cur mgr.Config
		if cur, err = s.Config(); err == nil {
			cur.BinaryPathName = cfg.BinaryPathName
			cur.DisplayName = cfg.DisplayName
			cur.Description = cfg.Description
			cur.StartType = cfg.StartType
			cur.ServiceStartName = "" // hesap değişmez (LocalSystem)
			cur.Password = ""
			err = s.UpdateConfig(cur)
		}
		if err != nil {
			s.Close()
		}
	} else {
		s, err = m.CreateService(netproto.ServiceName, exe, cfg, "service")
	}
	if err != nil {
		return i18n.Errf("couldn't register the service: %v", err)
	}
	s.Close()
	// Oturum açmış kullanıcılar (IU) servisi başlatıp durumunu sorabilsin (yönetici izni olmadan).
	_ = hidden("sc.exe", "sdset", netproto.ServiceName,
		"D:(A;;CCLCSWRPWPDTLOCRRC;;;SY)(A;;CCDCLCSWRPWPDTLOCRSDRCWDWO;;;BA)(A;;CCLCSWRPLOCRRC;;;IU)")
	_ = eventlog.InstallAsEventCreate(netproto.ServiceName, eventlog.Error|eventlog.Warning|eventlog.Info)
	_ = hidden("netsh.exe", "advfirewall", "firewall", "delete", "rule", "name="+fwRule)
	if err := hidden("netsh.exe", "advfirewall", "firewall", "add", "rule", "name="+fwRule, "dir=in", "action=allow",
		"program="+exe, "protocol=UDP", "enable=yes", "profile=any"); err != nil {
		return i18n.Errf("couldn't add the firewall rule: %v", err)
	}
	return nil
}

// uninstall servisi ve dosyalarını kaldırır.
func uninstall() error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	if s, err := m.OpenService(netproto.ServiceName); err == nil {
		stopService(s)
		_ = s.Delete()
		s.Close()
	}
	_ = eventlog.Remove(netproto.ServiceName)
	_ = hidden("netsh.exe", "advfirewall", "firewall", "delete", "rule", "name="+fwRule)
	dst, err := TargetDir()
	if err == nil {
		for i := 0; i < 10; i++ {
			if os.RemoveAll(dst) == nil {
				break
			}
			time.Sleep(300 * time.Millisecond)
		}
		_ = os.Remove(filepath.Dir(dst)) // boşsa SaveHarbor klasörü
	}
	return nil
}
