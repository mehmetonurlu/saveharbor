// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package lanfwd

import (
	"crypto/rand"
	"encoding/binary"

	"net/netip"
	"os"
	"sync"
	"time"

	"golang.zx2c4.com/wireguard/tun"

	"saveharbor/internal/i18n"
)

// TunWrap bir tun.Device'ı sarar: giden yayınları her eşe dağıtır, gelen işaretli
// paketleri yayına geri çevirir, 47822 yankısını kendisi cevaplar ve eşlerden Windows
// hizmetlerine (SMB, RDP…) giden paketleri düşürür (bkz. Blocked).
type TunWrap struct {
	inner tun.Device
	self  netip.Addr
	peers func() []netip.Addr

	out     chan []byte // wireguard'a (Read) verilecekler
	errc    chan error
	closed  chan struct{}
	once    sync.Once
	mu      sync.Mutex
	pending map[uint64]chan time.Duration
	sentAt  map[uint64]time.Time
}

// NewTunWrap sarmalayıcı kurar; peers o anki eş IP'lerini verir.
func NewTunWrap(inner tun.Device, self netip.Addr, peers func() []netip.Addr) *TunWrap {
	w := &TunWrap{inner: inner, self: self, peers: peers, out: make(chan []byte, 256), errc: make(chan error, 1),
		closed: make(chan struct{}), pending: map[uint64]chan time.Duration{}, sentAt: map[uint64]time.Time{}}
	go w.pump()
	return w
}

func (w *TunWrap) pump() {
	n := w.inner.BatchSize()
	bufs := make([][]byte, n)
	for i := range bufs {
		bufs[i] = make([]byte, 65535)
	}
	sizes := make([]int, n)
	for {
		k, err := w.inner.Read(bufs, sizes, 0)
		if err != nil {
			select {
			case w.errc <- err:
			default:
			}
			return
		}
		for i := 0; i < k; i++ {
			pkt := bufs[i][:sizes[i]]
			if IsFanout(pkt, w.self) {
				for _, p := range w.peers() {
					if c := AddOrigDst(pkt, p); c != nil {
						w.emit(c)
					}
				}
				continue
			}
			w.emit(append([]byte(nil), pkt...))
		}
	}
}

func (w *TunWrap) emit(b []byte) {
	select {
	case w.out <- b:
	case <-w.closed:
	}
}

func (w *TunWrap) File() *os.File           { return nil }
func (w *TunWrap) MTU() (int, error)        { return w.inner.MTU() }
func (w *TunWrap) Name() (string, error)    { return w.inner.Name() }
func (w *TunWrap) Events() <-chan tun.Event { return w.inner.Events() }
func (w *TunWrap) BatchSize() int           { return 1 }

func (w *TunWrap) Close() error {
	w.once.Do(func() { close(w.closed) })
	return w.inner.Close()
}

func (w *TunWrap) Read(bufs [][]byte, sizes []int, offset int) (int, error) {
	select {
	case b := <-w.out:
		sizes[0] = copy(bufs[0][offset:], b)
		return 1, nil
	case err := <-w.errc:
		return 0, err
	case <-w.closed:
		return 0, os.ErrClosed
	}
}

func (w *TunWrap) Write(bufs [][]byte, offset int) (int, error) {
	keep := bufs[:0]
	for _, full := range bufs {
		b := full[offset:]
		if w.handleEcho(b) {
			continue
		}
		if r, marked := StripOrigDst(b); marked {
			if r != nil && !Blocked(r) {
				nb := make([]byte, offset+len(r))
				copy(nb[offset:], r)
				keep = append(keep, nb)
			}
			continue
		}
		if Blocked(b) {
			continue
		}
		keep = append(keep, full)
	}
	if len(keep) == 0 {
		return len(bufs), nil
	}
	if _, err := w.inner.Write(keep, offset); err != nil {
		return 0, err
	}
	return len(bufs), nil
}

func (w *TunWrap) handleEcho(b []byte) bool {
	h, ok := parse4(b)
	if !ok || h.dst != w.self {
		return false
	}
	sp, dp, pl, ok := udpPorts(b, h)
	if !ok || dp != EchoPort || len(pl) != echoPayload || string(pl[:4]) != echoMagic {
		return false
	}
	nonce := binary.BigEndian.Uint64(pl[5:])
	switch pl[4] {
	case echoReq:
		resp := append([]byte(echoMagic), echoResp)
		resp = binary.BigEndian.AppendUint64(resp, nonce)
		w.emit(BuildUDP(w.self, h.src, EchoPort, sp, resp))
	case echoResp:
		w.mu.Lock()
		ch, at := w.pending[nonce], w.sentAt[nonce]
		delete(w.pending, nonce)
		delete(w.sentAt, nonce)
		w.mu.Unlock()
		if ch != nil {
			ch <- time.Since(at)
		}
	}
	return true
}

// ErrEchoTimeout yankı cevabı gelmedi.
var ErrEchoTimeout = i18n.E("echo timed out")

// Echo tünel içinden peer'e yankı yollar, gidiş-dönüş süresini ölçer
// (Windows güvenlik duvarına takılmaz: cevabı karşı tarafın sarmalayıcısı verir).
func (w *TunWrap) Echo(peer netip.Addr, timeout time.Duration) (time.Duration, error) {
	var nb [8]byte
	_, _ = rand.Read(nb[:])
	nonce := binary.BigEndian.Uint64(nb[:])
	ch := make(chan time.Duration, 1)
	w.mu.Lock()
	w.pending[nonce] = ch
	w.sentAt[nonce] = time.Now()
	w.mu.Unlock()
	req := append([]byte(echoMagic), echoReq)
	req = binary.BigEndian.AppendUint64(req, nonce)
	w.emit(BuildUDP(w.self, peer, EchoPort, EchoPort, req))
	select {
	case d := <-ch:
		return d, nil
	case <-time.After(timeout):
		w.mu.Lock()
		delete(w.pending, nonce)
		delete(w.sentAt, nonce)
		w.mu.Unlock()
		return 0, ErrEchoTimeout
	}
}
