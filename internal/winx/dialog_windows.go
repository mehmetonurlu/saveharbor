// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package winx

import (
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"saveharbor/internal/i18n"
)

var (
	clsidFileOpenDialog = GUID{0xDC1C5A9C, 0xE88A, 0x4DDE, [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7}}
	iidIFileOpenDialog  = GUID{0xD57C7288, 0xD4AD, 0x4768, [8]byte{0xBE, 0x02, 0x9D, 0x96, 0x95, 0x32, 0xD9, 0x60}}
	iidIShellItem       = GUID{0x43826D1E, 0xE718, 0x42EE, [8]byte{0xBC, 0x55, 0xA1, 0xE2, 0x61, 0xC3, 0x7B, 0xFE}}
)

type comObj struct{ vtbl *[32]uintptr }

func (o *comObj) call(i int, args ...uintptr) uintptr {
	a := append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)
	r, _, _ := syscall.SyscallN(o.vtbl[i], a...)
	return r
}

func (o *comObj) release() { o.call(2) }

func (o *comObj) path() string {
	var p *uint16
	if hr := o.call(5, 0x80058000, uintptr(unsafe.Pointer(&p))); int32(hr) < 0 || p == nil { // GetDisplayName(FILESYSPATH)
		return ""
	}
	defer procCoTaskMemFree.Call(uintptr(unsafe.Pointer(p)))
	return UTF16PtrToString(p)
}

// Filter dosya türü filtresi, ör. {"Oyun", "*.exe"}.
type Filter struct{ Name, Spec string }

type filterSpec struct{ name, spec *uint16 }

// openDialog Windows'un modern aç penceresini gösterir. ok=false: COM kullanılamadı.
func openDialog(owner uintptr, title, start string, folder, multi bool, filters []Filter) (paths []string, ok bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if hr, _, _ := procCoInitializeEx.Call(0, 0x2|0x4); int32(hr) >= 0 {
		defer procCoUninitialize.Call()
	}
	var dlg *comObj
	hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidFileOpenDialog)), 0, 1,
		uintptr(unsafe.Pointer(&iidIFileOpenDialog)), uintptr(unsafe.Pointer(&dlg)))
	if int32(hr) < 0 || dlg == nil {
		return nil, false
	}
	defer dlg.release()
	var opts uint32
	dlg.call(10, uintptr(unsafe.Pointer(&opts))) // GetOptions
	opts |= 0x40 | 0x800                         // FORCEFILESYSTEM | PATHMUSTEXIST
	if folder {
		opts |= 0x20 // PICKFOLDERS
	} else {
		opts |= 0x1000 // FILEMUSTEXIST
	}
	if multi {
		opts |= 0x200 // ALLOWMULTISELECT
	}
	dlg.call(9, uintptr(opts)) // SetOptions
	var specs []filterSpec
	if !folder && len(filters) > 0 {
		for _, f := range filters {
			specs = append(specs, filterSpec{ptr(f.Name), ptr(f.Spec)})
		}
		dlg.call(4, uintptr(len(specs)), uintptr(unsafe.Pointer(&specs[0]))) // SetFileTypes
	}
	dlg.call(17, uintptr(unsafe.Pointer(ptr(title)))) // SetTitle
	if folder {
		dlg.call(18, uintptr(unsafe.Pointer(ptr(i18n.T("Select folder"))))) // SetOkButtonLabel
	}
	if start != "" {
		var item *comObj
		hr, _, _ := procSHCreateItemFromParsing.Call(uintptr(unsafe.Pointer(ptr(start))), 0, uintptr(unsafe.Pointer(&iidIShellItem)), uintptr(unsafe.Pointer(&item)))
		if int32(hr) >= 0 && item != nil {
			dlg.call(12, uintptr(unsafe.Pointer(item))) // SetFolder
			item.release()
		}
	}
	runtime.KeepAlive(specs)
	if hr := dlg.call(3, owner); int32(hr) < 0 { // Show (iptal dahil)
		return nil, true
	}
	if multi {
		var arr *comObj
		if hr := dlg.call(27, uintptr(unsafe.Pointer(&arr))); int32(hr) < 0 || arr == nil { // GetResults
			return nil, true
		}
		defer arr.release()
		var n uint32
		arr.call(7, uintptr(unsafe.Pointer(&n))) // GetCount
		for i := uint32(0); i < n; i++ {
			var it *comObj
			if hr := arr.call(8, uintptr(i), uintptr(unsafe.Pointer(&it))); int32(hr) >= 0 && it != nil { // GetItemAt
				if p := it.path(); p != "" {
					paths = append(paths, p)
				}
				it.release()
			}
		}
		return paths, true
	}
	var res *comObj
	if hr := dlg.call(20, uintptr(unsafe.Pointer(&res))); int32(hr) < 0 || res == nil { // GetResult
		return nil, true
	}
	defer res.release()
	if p := res.path(); p != "" {
		paths = append(paths, p)
	}
	return paths, true
}

// PickFolder klasör seçme penceresi (owner pencereye bağlı). İptal: "".
func PickFolder(owner uintptr, title, start string) string {
	if p, ok := openDialog(owner, title, start, true, false, nil); ok {
		if len(p) > 0 {
			return p[0]
		}
		return ""
	}
	return pickFolderPS(title, start)
}

// PickFiles dosya seçme penceresi. İptal: nil.
func PickFiles(owner uintptr, title string, filters []Filter, multi bool) []string {
	if p, ok := openDialog(owner, title, "", false, multi, filters); ok {
		return p
	}
	var fs []string
	for _, f := range filters {
		fs = append(fs, f.Name+"|"+f.Spec)
	}
	return pickFilesPS(title, strings.Join(fs, "|"), multi)
}
