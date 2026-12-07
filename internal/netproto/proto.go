// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

// Package netproto, SaveHarbor uygulaması ile SaveHarbor ağ servisi (saveharbor-net.exe)
// arasındaki protokoldür (uygulama WireGuard'ı içermesin diye servis çekirdeğinden ayrı).
//
// Protokol: named pipe \\.\pipe\SaveHarborNet üzerinde JSON satırları, sıkı istek→cevap
// (servis kendiliğinden bir şey yollamaz; uygulama durumu saniyede bir Status ile sorar).
// Böylece eşzamanlı okuma/yazma gerekmez (Windows'ta senkron pipe tutamağında okuma
// yazmayı bekletir).
package netproto

import (
	"bufio"
	"encoding/json"

	"io"

	"saveharbor/internal/i18n"
)

// Proto protokol sürümü (servisin desteklediği).
//
//	1: 0.8.0 ilk sürüm
//	2: 0.9.4 röle bilet isteği şifreli (Relay.Keys); eski servis jetonu düz gönderirdi
const Proto = 2

// MinProto Birlikte Oyna'nın çalışması için gereken en düşük servis sürümü.
// Röle sadece RelayProto ve üstünde kullanılır.
const (
	MinProto   = 1
	RelayProto = 2
)

// PipeName servis borusu.
const PipeName = `\\.\pipe\SaveHarborNet`

// ServiceName Windows servis adı.
const ServiceName = "SaveHarborNet"

// Request bir istek. Op: hello, up, connect, disconnect, status, diag, rebind, update, down.
type Request struct {
	Op string `json:"op"`

	// up
	Self    string   `json:"self,omitempty"` // sanal IP (10.77.a.b)
	Stun    []string `json:"stun,omitempty"`
	PortMap bool     `json:"portMap,omitempty"`

	// connect / disconnect
	Sid   string    `json:"sid,omitempty"`
	Peer  *PeerWire `json:"peer,omitempty"`
	Relay *Relay    `json:"relay,omitempty"`

	// update
	Zip     string `json:"zip,omitempty"`
	Sig     string `json:"sig,omitempty"`
	Version string `json:"version,omitempty"`

	// Lang is the app's interface language, so the service answers in it (0.9.0).
	Lang string `json:"lang,omitempty"`
}

// PeerWire bir arkadaşın bağlantı bilgisi.
type PeerWire struct {
	UID   string   `json:"uid"`
	Name  string   `json:"name,omitempty"`
	Pub   string   `json:"pub"` // hex
	IP    string   `json:"ip"`
	Cands []string `json:"cands"`
}

// Relay röle bilgisi (Firebase kimlik jetonuyla bilet alınır).
type Relay struct {
	Addrs   []string `json:"addrs"`
	Keys    []string `json:"keys,omitempty"` // Addrs ile aynı sırada röle açık anahtarları (hex); anahtarı olmayana jeton gitmez
	IDToken string   `json:"idToken"`
	UID     string   `json:"uid"` // bizim uid (rölede eşleri uid ile tanırız)
}

// Response bir cevap.
type Response struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`

	// hello
	Proto    int    `json:"proto,omitempty"`
	Version  string `json:"version,omitempty"`
	Conflict string `json:"conflict,omitempty"` // fiziksel ağ 10.77.x.x ile çakışıyorsa o adres

	// up / rebind / diag
	Pub   string   `json:"pub,omitempty"`
	Port  uint16   `json:"port,omitempty"`
	Cands []string `json:"cands,omitempty"`
	NAT   *NATInfo `json:"nat,omitempty"`
	Relay string   `json:"relay,omitempty"` // diag: "ok 42ms", "yok", "erişilemedi"

	// status
	Self     string        `json:"self,omitempty"`
	Sessions []SessionInfo `json:"sessions,omitempty"`
}

// SessionInfo bir oturum.
type SessionInfo struct {
	Sid   string     `json:"sid"`
	Peers []PeerInfo `json:"peers"`
}

// PeerInfo bir eşin bağlantı durumu.
type PeerInfo struct {
	UID   string `json:"uid"`
	Name  string `json:"name,omitempty"`
	IP    string `json:"ip"`
	State string `json:"state"` // connecting, connected, reconnecting, failed
	Path  string `json:"path"`  // lan, v6, stun, upnp, relay
	RTTms int    `json:"rttMs"`
	Error string `json:"error,omitempty"`
}

// NATInfo bağlantı testi sonucu (p2p.NATInfo ile aynı alanlar). Kind: "acik", "orta", "siki".
type NATInfo struct {
	Mapped     string `json:"mapped"`
	Symmetric  bool   `json:"symmetric"`
	HasV6      bool   `json:"hasV6"`
	PortMapped bool   `json:"portMapped"`
	Kind       string `json:"kind"`
}

// MaxLine tek satır sınırı.
const MaxLine = 256 << 10

// Codec JSON satır okuyucu/yazıcı.
type Codec struct {
	r *bufio.Reader
	w io.Writer
}

// NewCodec rw üzerinde kodlayıcı.
func NewCodec(rw io.ReadWriter) *Codec {
	return &Codec{r: bufio.NewReaderSize(rw, 64<<10), w: rw}
}

// Write v'yi tek satır olarak yazar.
func (c *Codec) Write(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = c.w.Write(append(b, '\n'))
	return err
}

// Read bir satır okuyup v'ye çözer.
func (c *Codec) Read(v any) error {
	var line []byte
	for {
		part, isPrefix, err := c.r.ReadLine()
		if err != nil {
			return err
		}
		line = append(line, part...)
		if len(line) > MaxLine {
			return i18n.E("line too long")
		}
		if !isPrefix {
			break
		}
	}
	return json.Unmarshal(line, v)
}
