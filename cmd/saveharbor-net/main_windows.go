// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

//go:build windows

// saveharbor-net.exe — SaveHarbor ağ servisi (Birlikte Oyna). Sanal ağ kartını (Wintun),
// WireGuard tünelini ve oyuncular arasındaki UDP bağlantısını yönetir. Yönetici izni
// gerektiren tek parça budur; bir kez kurulur (ilk "Birlikte Oyna"da UAC ile) ve
// %ProgramFiles%\SaveHarbor\Net\ içinde durur. SaveHarbor ile \\.\pipe\SaveHarborNet
// borusundan konuşur; borudan sadece kuran kullanıcı ve SYSTEM bağlanabilir.
//
//	saveharbor-net.exe install <kullanıcı SID>   (yönetici) kur / güncelle
//	saveharbor-net.exe uninstall                 (yönetici) kaldır
//	saveharbor-net.exe debug                     konsolda çalıştır (geliştirme)
package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/eventlog"

	"saveharbor/internal/i18n"
	"saveharbor/internal/netproto"
	"saveharbor/internal/netsvc"
	"saveharbor/internal/p2p"
)

// Version SaveHarbor sürümüyle aynı (derlemede değiştirilmez; sürüm artırılırken güncellenir).
const Version = "1.0.1"

// IdleExit SaveHarbor bağlantısı ve oturum yokken servisin kapanma süresi.
const IdleExit = 60 * time.Second

var logf = func(f string, a ...any) {}

func main() {
	// Messages the service shows itself are in the user's SaveHarbor language (else Windows' language);
	// requests from the app carry the app's language (netproto.Request.Lang).
	if l := i18n.FromDataFile(filepath.Join(os.Getenv("APPDATA"), "SaveHarbor", "data.json")); l != "" {
		i18n.Set(l)
	} else {
		i18n.Set(i18n.Detect())
	}
	if len(os.Args) >= 2 {
		switch os.Args[1] {
		case "install":
			sid, result := "", ""
			for _, a := range os.Args[2:] {
				if strings.HasPrefix(a, "--result=") {
					result = strings.TrimPrefix(a, "--result=")
				} else if sid == "" {
					sid = a
				}
			}
			exitResult(install(sid), result)
		case "uninstall":
			result := ""
			if len(os.Args) >= 3 && strings.HasPrefix(os.Args[2], "--result=") {
				result = strings.TrimPrefix(os.Args[2], "--result=")
			}
			exitResult(uninstall(), result)
		case "debug":
			logf = log.Printf
			run(nil)
			return
		}
	}
	isSvc, err := svc.IsWindowsService()
	if err != nil || !isSvc {
		msg := i18n.T("This file doesn't open on its own: it's the Play Together part of SaveHarbor.\n\nInstall SaveHarbor with the setup wizard (SaveHarbor-Setup.exe); Play Together is installed along with it. If it's already installed: SaveHarbor → Settings → Play Together.")
		fmt.Println(strings.ReplaceAll(msg, "\n\n", "\n"))
		if len(os.Args) < 2 { // çift tıklanmış (0.8.2: eskiden sadece konsol bir an yanıp sönüyordu)
			t, _ := windows.UTF16PtrFromString("SaveHarbor")
			m, _ := windows.UTF16PtrFromString(msg)
			_, _ = windows.MessageBox(0, m, t, windows.MB_OK|windows.MB_ICONINFORMATION)
		}
		os.Exit(2)
	}
	if el, err := eventlog.Open(netproto.ServiceName); err == nil {
		logf = func(f string, a ...any) { el.Info(1, fmt.Sprintf(f, a...)) }
	}
	_ = svc.Run(netproto.ServiceName, handler{})
}

// exitResult (0.8.1) sonucu SaveHarbor'un beklediği dosyaya da yazar: yönetici olarak açılan bu
// pencere gizli olduğu için hata mesajı başka türlü kullanıcıya ulaşmıyordu.
func exitResult(err error, result string) {
	if result != "" && filepath.IsAbs(result) && strings.EqualFold(filepath.Ext(result), ".txt") {
		msg := "ok"
		if err != nil {
			msg = err.Error()
		}
		_ = os.WriteFile(result, []byte(msg), 0o644)
	}
	exit(err)
}

func exit(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

type handler struct{}

func (handler) Execute(args []string, req <-chan svc.ChangeRequest, st chan<- svc.Status) (bool, uint32) {
	st <- svc.Status{State: svc.StartPending}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() { run(stop); close(done) }()
	st <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case c := <-req:
			switch c.Cmd {
			case svc.Interrogate:
				st <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				st <- svc.Status{State: svc.StopPending}
				close(stop)
				select {
				case <-done:
				case <-time.After(5 * time.Second):
				}
				return false, 0
			}
		case <-done:
			return false, 0
		}
	}
}

// writeVersionFile servis sürümünü klasörüne yazar (0.8.1). SaveHarbor bunu servisi başlatmadan
// okur: Kurulum.exe ile güncellenen bir SaveHarbor, servisin eski kaldığını böyle anlar.
func writeVersionFile() {
	_ = os.WriteFile(filepath.Join(installDir(), "version.txt"), []byte(Version), 0o644)
}

func installDir() string {
	exe, _ := os.Executable()
	return filepath.Dir(exe)
}

// run servisi çalıştırır; stop kapanınca ya da 60 sn boşta kalınca döner.
func run(stop chan struct{}) {
	cleanOld()
	writeVersionFile()
	plat := newPlatform()
	plat.RestoreMetric() // çökme sonrası kalan bir kart varsa metriği geri al
	h := &netsvc.Host{P: plat, Listen: p2p.OSListener, Version: Version, Logf: logf}
	h.Update = func(r netproto.Request) error { return selfUpdate(h, r) }
	h.Start()
	defer h.Close()
	cfg := loadConfig()
	ps, err := newPipeServer(cfg.AllowSID)
	if err != nil {
		logf("couldn't open the pipe: %v", err)
		return
	}
	go ps.serve(h)
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-updateExit:
			logf("updated; closing to restart")
			return
		case <-t.C:
			if h.IdleFor() > IdleExit {
				logf("idle: closing")
				return
			}
		}
	}
}
