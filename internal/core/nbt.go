// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package core

import (
	"bufio"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"strconv"
)

// Minecraft Java dünyalarının level.dat dosyası (0.9.6): gzip'li NBT. Sadece dünyanın adı ve en son
// oynandığı sürüm okunur; geri kalanı atlanır.

// WorldInfo level.dat'tan okunan bilgiler.
type WorldInfo struct {
	Name        string // Data.LevelName: oyunda görünen dünya adı
	Version     string // Data.Version.Name: dünyanın en son açıldığı sürüm ("1.21.4"); 1.9'dan eski dünyalarda yok
	DataVersion int32  // Data.DataVersion
	Seed        int64  // Data.WorldGenSettings.seed (1.16+) ya da Data.RandomSeed (eski)
	HasSeed     bool
}

// SeedTag dünyanın tohumundan kısa bir etiket: farklı bilgisayarlarda aynı klasör adlı ("New World")
// iki ayrı dünyayı ayırmak için. Tohumun kendisi Drive'a yazılmaz. Tohum bilinmiyorsa "".
func (w WorldInfo) SeedTag() string {
	if !w.HasSeed {
		return ""
	}
	sum := sha256.Sum256([]byte(strconv.FormatInt(w.Seed, 10)))
	return hex.EncodeToString(sum[:3])
}

var errNBT = errors.New("level.dat could not be read")

// NBT etiket türleri.
const (
	tagEnd = iota
	tagByte
	tagShort
	tagInt
	tagLong
	tagFloat
	tagDouble
	tagByteArray
	tagString
	tagList
	tagCompound
	tagIntArray
	tagLongArray
)

// ReadLevelDat bir dünya klasöründeki level.dat'ı okur.
func ReadLevelDat(path string) (WorldInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return WorldInfo{}, err
	}
	defer f.Close()
	return ParseLevelDat(f)
}

// ParseLevelDat gzip'li (ya da sıkıştırılmamış) level.dat içeriğini çözer.
func ParseLevelDat(r io.Reader) (WorldInfo, error) {
	br := bufio.NewReader(r)
	var src io.Reader = br
	if head, err := br.Peek(2); err == nil && head[0] == 0x1f && head[1] == 0x8b {
		zr, err := gzip.NewReader(br)
		if err != nil {
			return WorldInfo{}, errNBT
		}
		defer zr.Close()
		src = zr
	}
	// Bozuk ya da kötü niyetli bir dosya belleği doldurmasın.
	d := &nbtReader{r: bufio.NewReader(io.LimitReader(src, 32<<20))}
	t, err := d.u8()
	if err != nil || t != tagCompound {
		return WorldInfo{}, errNBT
	}
	if _, err := d.str(); err != nil { // kök adı (genelde boş)
		return WorldInfo{}, errNBT
	}
	var info WorldInfo
	found := false
	err = d.compound(0, func(name string, t byte) (bool, error) {
		if name != "Data" || t != tagCompound {
			return false, nil
		}
		found = true
		return true, d.compound(1, func(name string, t byte) (bool, error) {
			switch {
			case name == "LevelName" && t == tagString:
				s, err := d.str()
				info.Name = s
				return true, err
			case name == "DataVersion" && t == tagInt:
				n, err := d.i32()
				info.DataVersion = n
				return true, err
			case name == "RandomSeed" && t == tagLong && !info.HasSeed:
				n, err := d.i64()
				info.Seed, info.HasSeed = n, true
				return true, err
			case name == "WorldGenSettings" && t == tagCompound:
				return true, d.compound(2, func(name string, t byte) (bool, error) {
					if name == "seed" && t == tagLong {
						n, err := d.i64()
						info.Seed, info.HasSeed = n, true
						return true, err
					}
					return false, nil
				})
			case name == "Version" && t == tagCompound:
				return true, d.compound(2, func(name string, t byte) (bool, error) {
					if name == "Name" && t == tagString {
						s, err := d.str()
						info.Version = s
						return true, err
					}
					return false, nil
				})
			}
			return false, nil
		})
	})
	if err != nil || !found {
		return WorldInfo{}, errNBT
	}
	return info, nil
}

type nbtReader struct{ r *bufio.Reader }

func (d *nbtReader) u8() (byte, error) { return d.r.ReadByte() }

func (d *nbtReader) i16() (int16, error) {
	var b [2]byte
	_, err := io.ReadFull(d.r, b[:])
	return int16(binary.BigEndian.Uint16(b[:])), err
}

func (d *nbtReader) i32() (int32, error) {
	var b [4]byte
	_, err := io.ReadFull(d.r, b[:])
	return int32(binary.BigEndian.Uint32(b[:])), err
}

func (d *nbtReader) i64() (int64, error) {
	var b [8]byte
	_, err := io.ReadFull(d.r, b[:])
	return int64(binary.BigEndian.Uint64(b[:])), err
}

func (d *nbtReader) str() (string, error) {
	n, err := d.i16()
	if err != nil {
		return "", err
	}
	b := make([]byte, uint16(n))
	if _, err := io.ReadFull(d.r, b); err != nil {
		return "", err
	}
	return string(b), nil // Java'nın "modified UTF-8"i dünya adlarında pratikte UTF-8 ile aynı
}

func (d *nbtReader) discard(n int64) error {
	if n < 0 {
		return errNBT
	}
	_, err := io.CopyN(io.Discard, d.r, n)
	return err
}

// compound bir bileşik etiketin girdilerini sırayla verir. fn girdinin değerini kendisi okuduysa
// true döner; okumadıysa değer atlanır.
func (d *nbtReader) compound(depth int, fn func(name string, t byte) (bool, error)) error {
	if depth > 64 {
		return errNBT
	}
	for {
		t, err := d.u8()
		if err != nil {
			return err
		}
		if t == tagEnd {
			return nil
		}
		name, err := d.str()
		if err != nil {
			return err
		}
		read := false
		if fn != nil {
			if read, err = fn(name, t); err != nil {
				return err
			}
		}
		if !read {
			if err := d.skip(t, depth+1); err != nil {
				return err
			}
		}
	}
}

// skip bir değeri okumadan geçer.
func (d *nbtReader) skip(t byte, depth int) error {
	if depth > 64 {
		return errNBT
	}
	switch t {
	case tagByte:
		return d.discard(1)
	case tagShort:
		return d.discard(2)
	case tagInt, tagFloat:
		return d.discard(4)
	case tagLong, tagDouble:
		return d.discard(8)
	case tagString:
		n, err := d.i16()
		if err != nil {
			return err
		}
		return d.discard(int64(uint16(n)))
	case tagByteArray, tagIntArray, tagLongArray:
		n, err := d.i32()
		if err != nil {
			return err
		}
		size := int64(1)
		if t == tagIntArray {
			size = 4
		} else if t == tagLongArray {
			size = 8
		}
		return d.discard(int64(n) * size)
	case tagList:
		et, err := d.u8()
		if err != nil {
			return err
		}
		n, err := d.i32()
		if err != nil || n < 0 {
			return errNBT
		}
		if et == tagEnd {
			return nil
		}
		for i := int32(0); i < n; i++ {
			if err := d.skip(et, depth+1); err != nil {
				return err
			}
		}
		return nil
	case tagCompound:
		return d.compound(depth, nil)
	}
	return errNBT
}
