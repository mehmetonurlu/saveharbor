// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package main

// SaveHarbor ağ servisi (saveharbor-net.exe) ile konuşan boru istemcisi (Birlikte Oyna, 0.8.0).

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"

	"saveharbor/internal/coop"
	"saveharbor/internal/i18n"
	"saveharbor/internal/netproto"
	"saveharbor/internal/winx"
)

type netClient struct {
	mu sync.Mutex
	f  *os.File
	c  *netproto.Codec
}

func opTimeout(op string) time.Duration {
	switch op {
	case "up", "rebind", "diag":
		return 25 * time.Second
	case "update":
		return 60 * time.Second
	}
	return 10 * time.Second
}

// Call bir istek yollar. Servis kurulu değilse coop.ErrNotInstalled; kapalıysa başlatır.
func (n *netClient) Call(req netproto.Request) (netproto.Response, error) {
	n.mu.Lock()
	req.Lang = i18n.Lang()
	defer n.mu.Unlock()
	for attempt := 0; attempt < 2; attempt++ {
		if n.f == nil {
			if err := n.open(); err != nil {
				return netproto.Response{}, err
			}
		}
		resp, err := n.roundTrip(req)
		if err == nil {
			return resp, nil
		}
		n.closeLocked() // servis yeniden başlamış olabilir: bir kez daha dene
		if attempt == 1 {
			return resp, i18n.Errf("couldn't reach the network service: %v", err)
		}
	}
	return netproto.Response{}, i18n.E("couldn't reach the network service")
}

func (n *netClient) roundTrip(req netproto.Request) (netproto.Response, error) {
	var resp netproto.Response
	if err := n.c.Write(req); err != nil {
		return resp, err
	}
	done := make(chan error, 1)
	go func() { done <- n.c.Read(&resp) }()
	select {
	case err := <-done:
		return resp, err
	case <-time.After(opTimeout(req.Op)):
		n.f.Close() // okumayı çözer
		<-done
		return resp, i18n.E("the network service didn't answer")
	}
}

func (n *netClient) closeLocked() {
	if n.f != nil {
		n.f.Close()
		n.f, n.c = nil, nil
	}
}

// Close bağlantıyı kapatır (servis 5 sn sonra oturumları kapatır).
func (n *netClient) Close() {
	n.mu.Lock()
	n.closeLocked()
	n.mu.Unlock()
}

func dialPipe() (*os.File, error) {
	name, _ := windows.UTF16PtrFromString(netproto.PipeName)
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING,
		windows.SECURITY_SQOS_PRESENT|windows.SECURITY_IDENTIFICATION, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), netproto.PipeName), nil
}

func (n *netClient) open() error {
	f, err := dialPipe()
	if err != nil {
		if !serviceInstalled() {
			return coop.ErrNotInstalled
		}
		if err := startService(); err != nil {
			return i18n.Errf("couldn't start the network service: %v", err)
		}
		deadline := time.Now().Add(15 * time.Second)
		for {
			if f, err = dialPipe(); err == nil {
				break
			}
			if time.Now().After(deadline) {
				return i18n.E("the network service didn't start")
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
	n.f, n.c = f, netproto.NewCodec(f)
	return nil
}

func openSvc(access uint32) (windows.Handle, windows.Handle, error) {
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return 0, 0, err
	}
	name, _ := windows.UTF16PtrFromString(netproto.ServiceName)
	s, err := windows.OpenService(m, name, access)
	if err != nil {
		windows.CloseServiceHandle(m)
		return 0, 0, err
	}
	return m, s, nil
}

func serviceInstalled() bool {
	m, s, err := openSvc(windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return errors.Is(err, windows.ERROR_ACCESS_DENIED) // var ama sorma iznimiz yok
	}
	windows.CloseServiceHandle(s)
	windows.CloseServiceHandle(m)
	return true
}

func startService() error {
	m, s, err := openSvc(windows.SERVICE_START | windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return err
	}
	defer windows.CloseServiceHandle(m)
	defer windows.CloseServiceHandle(s)
	if err := windows.StartService(s, 0, nil); err != nil && !errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
		return err
	}
	return nil
}

// netServiceVersion kurulu ağ servisinin sürümü, servisi başlatmadan (0.8.1).
// Servis kurulu değilse "". 0.8.0 servisi sürüm dosyası yazmaz: kuruluysa "0.8.0" sayılır.
func netServiceVersion() string {
	if !serviceInstalled() {
		return ""
	}
	pf, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return "0.8.0"
	}
	b, err := os.ReadFile(filepath.Join(pf, "SaveHarbor", "Net", "version.txt"))
	if v := strings.TrimSpace(string(b)); err == nil && len(v) > 0 && len(v) < 20 {
		return v
	}
	return "0.8.0"
}

func currentUserSID() string {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return ""
	}
	return u.User.Sid.String()
}

// runNetElevated saveharbor-net.exe'yi yönetici izniyle çalıştırır ve BİTMESİNİ bekler (0.8.1).
// 0.8.0 sadece servisin kaydını görmeyi bekliyordu: servis izinleri (sc sdset) ve güvenlik duvarı
// kuralı daha yazılmadan devam edebiliyor, kurulum hataları da hiç görünmüyordu.
func runNetElevated(op string, args ...string) error {
	exe := filepath.Join(winx.ExeDir(), "saveharbor-net.exe")
	if _, err := os.Stat(exe); err != nil {
		return i18n.E("saveharbor-net.exe wasn't found next to SaveHarbor.exe. Install SaveHarbor with the setup wizard (\"Download installer\" at the top); Play Together is installed along with it")
	}
	res := filepath.Join(os.TempDir(), fmt.Sprintf("saveharbor-net-%d.txt", time.Now().UnixNano()))
	defer os.Remove(res)
	params := op
	for _, a := range args {
		params += " " + a
	}
	params += ` "--result=` + res + `"`
	code, err := winx.ShellExecuteWait("runas", exe, params, winx.ExeDir(), 3*time.Minute)
	if errors.Is(err, winx.ErrCancelled) {
		return i18n.E("Windows administrator permission wasn't granted.")
	}
	if err != nil {
		return i18n.Errf("Couldn't run with administrator permission: %v", err)
	}
	msg := ""
	if b, rerr := os.ReadFile(res); rerr == nil {
		msg = strings.TrimSpace(string(b))
	}
	if code != 0 {
		if msg == "" || msg == "ok" {
			msg = i18n.Tf("error code %d", code)
		}
		return errors.New(msg)
	}
	return nil
}

// installNet sanal ağ servisini kurar (Windows yönetici izni sorar) ve bitmesini bekler.
func (a *App) installNet() error {
	if inArchive() {
		return errInArchive // exe geçici klasörde tek başına: servis dosyaları yanında yok (0.8.2)
	}
	if err := runNetElevated("install", currentUserSID()); err != nil {
		return i18n.Errf("Couldn't install the virtual network: %v", err)
	}
	if !serviceInstalled() {
		return i18n.E("Couldn't install the virtual network (service registration not found).")
	}
	return nil
}

// uninstallNet servisi kaldırır (yönetici izni sorar).
func (a *App) uninstallNet() error {
	a.net.Close()
	if err := runNetElevated("uninstall"); err != nil {
		return i18n.Errf("Couldn't remove the virtual network: %v", err)
	}
	for i := 0; i < 20 && serviceInstalled(); i++ { // silme, servis tamamen durunca kesinleşir
		time.Sleep(250 * time.Millisecond)
	}
	if serviceInstalled() {
		return i18n.E("Couldn't remove the virtual network.")
	}
	return nil
}
