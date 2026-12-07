// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package winx

import (
	"errors"
	"image"
	"unsafe"
)

// Save zaman çizelgesi (0.9.1): yedeğin yanına oyunun o anki görüntüsünden küçük bir kare.
// Sadece ekranda görünen alan kopyalanır (GDI). Oyuna DLL sokulmaz, oyunun kendisine dokunulmaz.

var (
	procShGetDC             = user32.NewProc("GetDC")
	procShReleaseDC         = user32.NewProc("ReleaseDC")
	procShIsIconic          = user32.NewProc("IsIconic")
	procShStretchBlt        = gdi32.NewProc("StretchBlt")
	procShSetStretchBltMode = gdi32.NewProc("SetStretchBltMode")
	procShSetBrushOrgEx     = gdi32.NewProc("SetBrushOrgEx")
	procShGetDIBits         = gdi32.NewProc("GetDIBits")
)

type shBitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

// shBitmapInfo BITMAPINFO: başlık + (32 bit için kullanılmayan) renk tablosu yeri.
type shBitmapInfo struct {
	Header shBitmapInfoHeader
	Colors [4]uint32
}

var errNoShot = errors.New("no screenshot")

// CaptureWindow pencerenin ekranda kapladığı alanı yakalar ve en fazla maxW genişliğe küçültür.
// Program DPI farkında (PerMonitorV2) olduğu için koordinatlar gerçek piksel.
func CaptureWindow(hwnd uintptr, maxW int) (*image.RGBA, error) {
	if hwnd == 0 || maxW < 16 {
		return nil, errNoShot
	}
	if ic, _, _ := procShIsIconic.Call(hwnd); ic != 0 {
		return nil, errNoShot
	}
	var r popRect
	if ok, _, _ := procFsGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r))); ok == 0 {
		return nil, errNoShot
	}
	w, h := int(r.Right-r.Left), int(r.Bottom-r.Top)
	if w < 160 || h < 120 {
		return nil, errNoShot
	}
	tw, th := w, h
	if tw > maxW {
		tw, th = maxW, h*maxW/w
	}
	if th < 1 {
		return nil, errNoShot
	}
	sdc, _, _ := procShGetDC.Call(0)
	if sdc == 0 {
		return nil, errNoShot
	}
	defer procShReleaseDC.Call(0, sdc)
	mdc, _, _ := procPopCreateCompatibleDC.Call(sdc)
	if mdc == 0 {
		return nil, errNoShot
	}
	defer procPopDeleteDC.Call(mdc)
	bmp, _, _ := procPopCreateCompatibleBitmap.Call(sdc, uintptr(tw), uintptr(th))
	if bmp == 0 {
		return nil, errNoShot
	}
	defer procPopDeleteObject.Call(bmp)
	old, _, _ := procPopSelectObject.Call(mdc, bmp)
	procShSetStretchBltMode.Call(mdc, 4) // HALFTONE: küçültürken yumuşak
	procShSetBrushOrgEx.Call(mdc, 0, 0, 0)
	ok, _, _ := procShStretchBlt.Call(mdc, 0, 0, uintptr(tw), uintptr(th), sdc,
		uintptr(int(r.Left)), uintptr(int(r.Top)), uintptr(w), uintptr(h), 0x00CC0020) // SRCCOPY
	procPopSelectObject.Call(mdc, old) // GetDIBits için bitmap DC'de seçili olmamalı
	if ok == 0 {
		return nil, errNoShot
	}
	bi := shBitmapInfo{Header: shBitmapInfoHeader{Width: int32(tw), Height: -int32(th), Planes: 1, BitCount: 32}}
	bi.Header.Size = uint32(unsafe.Sizeof(bi.Header))
	buf := make([]byte, tw*th*4)
	n, _, _ := procShGetDIBits.Call(mdc, bmp, 0, uintptr(th), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&bi)), 0)
	if int(n) != th {
		return nil, errNoShot
	}
	img := image.NewRGBA(image.Rect(0, 0, tw, th))
	for i := 0; i < len(buf); i += 4 { // BGRA -> RGBA
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = buf[i+2], buf[i+1], buf[i], 255
	}
	return img, nil
}
