// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"unsafe"

	"golang.org/x/sys/windows"

	"saveharbor/internal/netproto"
	"saveharbor/internal/netsvc"
)

type config struct {
	AllowSID string `json:"allowSid"`
}

var sidRe = regexp.MustCompile(`^S-1-5-21-[0-9-]+$`)

func configPath() string { return filepath.Join(installDir(), "config.json") }

func loadConfig() config {
	var c config
	if b, err := os.ReadFile(configPath()); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	if !sidRe.MatchString(c.AllowSID) {
		c.AllowSID = ""
	}
	return c
}

type pipeServer struct {
	sa *windows.SecurityAttributes
}

func newPipeServer(allowSID string) (*pipeServer, error) {
	// SYSTEM tam yetki; kuran kullanıcı okuma/yazma; ağdan bağlanan (NU) hiç.
	sddl := "D:P(A;;GA;;;SY)(D;;GA;;;NU)"
	if allowSID != "" {
		sddl += "(A;;GRGW;;;" + allowSID + ")"
	} else {
		sddl += "(A;;GRGW;;;IU)" // yapılandırma yoksa: oturum açmış etkileşimli kullanıcı
	}
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return nil, err
	}
	sa := &windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(*sa))
	return &pipeServer{sa: sa}, nil
}

func (p *pipeServer) serve(h *netsvc.Host) {
	name, _ := windows.UTF16PtrFromString(netproto.PipeName)
	for {
		hp, err := windows.CreateNamedPipe(name,
			windows.PIPE_ACCESS_DUPLEX|windows.FILE_FLAG_FIRST_PIPE_INSTANCE,
			windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_WAIT|windows.PIPE_REJECT_REMOTE_CLIENTS,
			1, 64<<10, 64<<10, 0, p.sa)
		if err != nil {
			logf("CreateNamedPipe: %v", err)
			return
		}
		if err := windows.ConnectNamedPipe(hp, nil); err != nil && !errors.Is(err, windows.ERROR_PIPE_CONNECTED) {
			windows.CloseHandle(hp)
			continue
		}
		h.ClientBack()
		f := os.NewFile(uintptr(hp), netproto.PipeName)
		c := netproto.NewCodec(f)
		for {
			var req netproto.Request
			if err := c.Read(&req); err != nil {
				if !errors.Is(err, io.EOF) {
					logf("pipe read: %v", err)
				}
				break
			}
			if err := c.Write(h.Handle(req)); err != nil {
				break
			}
		}
		windows.DisconnectNamedPipe(hp)
		f.Close()
		h.ClientGone()
	}
}
