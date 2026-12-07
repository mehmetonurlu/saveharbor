// Package wintun, Wintun sürücüsünün (wintun.dll) en küçük Go bağlamasıdır.
//
// golang.zx2c4.com/wintun ile aynı dışa açık API'yi sunar (wireguard-go'nun tun
// paketi bunu kullanır). Asıl paket bu ortamdan indirilemediği için wintun.h'deki
// (github.com/WireGuard/wintun, api/wintun.h) işlev imzalarından SaveHarbor için
// yeniden yazıldı. wintun.dll SADECE bu programın klasöründen yüklenir.
package wintun

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

type lazyProc struct {
	name string
	addr uintptr
}

var (
	loadOnce sync.Once
	loadErr  error
	procs    = map[string]*lazyProc{}
)

const (
	pCreateAdapter        = "WintunCreateAdapter"
	pOpenAdapter          = "WintunOpenAdapter"
	pCloseAdapter         = "WintunCloseAdapter"
	pDeleteDriver         = "WintunDeleteDriver"
	pGetAdapterLUID       = "WintunGetAdapterLUID"
	pRunningVersion       = "WintunGetRunningDriverVersion"
	pStartSession         = "WintunStartSession"
	pEndSession           = "WintunEndSession"
	pGetReadWaitEvent     = "WintunGetReadWaitEvent"
	pReceivePacket        = "WintunReceivePacket"
	pReleaseReceivePacket = "WintunReleaseReceivePacket"
	pAllocateSendPacket   = "WintunAllocateSendPacket"
	pSendPacket           = "WintunSendPacket"
)

// DLLPath, wintun.dll'nin yolu. Boşsa çalışan exe'nin klasörü kullanılır.
var DLLPath string

func load() error {
	loadOnce.Do(func() {
		p := DLLPath
		if p == "" {
			exe, err := os.Executable()
			if err != nil {
				loadErr = err
				return
			}
			p = filepath.Join(filepath.Dir(exe), "wintun.dll")
		}
		h, err := windows.LoadLibraryEx(p, 0, windows.LOAD_WITH_ALTERED_SEARCH_PATH)
		if err != nil {
			loadErr = errors.New("wintun.dll yüklenemedi: " + err.Error())
			return
		}
		for _, n := range []string{pCreateAdapter, pOpenAdapter, pCloseAdapter, pDeleteDriver, pGetAdapterLUID,
			pRunningVersion, pStartSession, pEndSession, pGetReadWaitEvent, pReceivePacket,
			pReleaseReceivePacket, pAllocateSendPacket, pSendPacket} {
			a, err := windows.GetProcAddress(h, n)
			if err != nil {
				loadErr = errors.New("wintun.dll: " + n + " bulunamadı")
				return
			}
			procs[n] = &lazyProc{name: n, addr: a}
		}
	})
	return loadErr
}

func call(name string, args ...uintptr) (uintptr, syscall.Errno) {
	r1, _, e1 := syscall.SyscallN(procs[name].addr, args...)
	return r1, e1
}

// Adapter, bir Wintun ağ kartı.
type Adapter struct{ handle uintptr }

// Session, bir adaptörün paket halkası oturumu.
type Session struct{ handle uintptr }

func errOr(e syscall.Errno) error {
	if e != 0 {
		return e
	}
	return syscall.EINVAL
}

// CreateAdapter yeni bir Wintun kartı oluşturur (yönetici izni gerekir).
func CreateAdapter(name, tunnelType string, requestedGUID *windows.GUID) (*Adapter, error) {
	if err := load(); err != nil {
		return nil, err
	}
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	t, err := windows.UTF16PtrFromString(tunnelType)
	if err != nil {
		return nil, err
	}
	r, e := call(pCreateAdapter, uintptr(unsafe.Pointer(n)), uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(requestedGUID)))
	if r == 0 {
		return nil, errOr(e)
	}
	return &Adapter{handle: r}, nil
}

// OpenAdapter var olan kartı adıyla açar.
func OpenAdapter(name string) (*Adapter, error) {
	if err := load(); err != nil {
		return nil, err
	}
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	r, e := call(pOpenAdapter, uintptr(unsafe.Pointer(n)))
	if r == 0 {
		return nil, errOr(e)
	}
	return &Adapter{handle: r}, nil
}

// Close kartı kapatır (Wintun kartı kaldırır).
func (a *Adapter) Close() error {
	if a == nil || a.handle == 0 {
		return nil
	}
	call(pCloseAdapter, a.handle)
	a.handle = 0
	return nil
}

// Uninstall, hiçbir kart kalmadıysa sürücüyü sistemden kaldırır.
func Uninstall() error {
	if err := load(); err != nil {
		return err
	}
	r, e := call(pDeleteDriver)
	if r == 0 {
		return errOr(e)
	}
	return nil
}

// RunningVersion yüklü sürücü sürümünü verir.
func RunningVersion() (uint32, error) {
	if err := load(); err != nil {
		return 0, err
	}
	r, e := call(pRunningVersion)
	if r == 0 {
		return 0, errOr(e)
	}
	return uint32(r), nil
}

// LUID kartın NET_LUID değeri.
func (a *Adapter) LUID() uint64 {
	var luid uint64
	call(pGetAdapterLUID, a.handle, uintptr(unsafe.Pointer(&luid)))
	return luid
}

// StartSession paket oturumu başlatır (capacity 2^17..2^26, iki kuvveti).
func (a *Adapter) StartSession(capacity uint32) (Session, error) {
	r, e := call(pStartSession, a.handle, uintptr(capacity))
	if r == 0 {
		return Session{}, errOr(e)
	}
	return Session{handle: r}, nil
}

// End oturumu bitirir.
func (s Session) End() { call(pEndSession, s.handle) }

// ReadWaitEvent, okunacak paket gelince işaretlenen olay.
func (s Session) ReadWaitEvent() windows.Handle {
	r, _ := call(pGetReadWaitEvent, s.handle)
	return windows.Handle(r)
}

// ReceivePacket sıradaki paketi verir; yoksa ERROR_NO_MORE_ITEMS döner.
func (s Session) ReceivePacket() ([]byte, error) {
	var size uint32
	r, e := call(pReceivePacket, s.handle, uintptr(unsafe.Pointer(&size)))
	if r == 0 {
		return nil, errOr(e)
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(r)), size), nil
}

// ReleaseReceivePacket okunan paketi geri verir.
func (s Session) ReleaseReceivePacket(packet []byte) {
	call(pReleaseReceivePacket, s.handle, uintptr(unsafe.Pointer(&packet[0])))
}

// AllocateSendPacket gönderilecek paket için yer ayırır.
func (s Session) AllocateSendPacket(size int) ([]byte, error) {
	r, e := call(pAllocateSendPacket, s.handle, uintptr(size))
	if r == 0 {
		return nil, errOr(e)
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(r)), size), nil
}

// SendPacket ayrılan paketi gönderir.
func (s Session) SendPacket(packet []byte) {
	call(pSendPacket, s.handle, uintptr(unsafe.Pointer(&packet[0])))
}
