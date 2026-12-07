// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package core

import "strings"

// VDF Steam'in metin tabanlı KeyValues biçimi (.vdf/.acf) için küçük bir okuyucu.
// Değerler string ya da VDF (iç içe) olur. Anahtarlar büyük/küçük harf duyarsız aranır.
type VDF map[string]any

// ParseVDF metni okur. Bozuk girdide okuyabildiği kadarını döndürür.
func ParseVDF(src string) VDF {
	p := &vdfParser{s: src}
	return p.object(false)
}

type vdfParser struct {
	s string
	i int
}

func (p *vdfParser) skip() {
	for p.i < len(p.s) {
		c := p.s[p.i]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			p.i++
		case c == '/' && p.i+1 < len(p.s) && p.s[p.i+1] == '/':
			for p.i < len(p.s) && p.s[p.i] != '\n' {
				p.i++
			}
		default:
			return
		}
	}
}

// token bir sonraki öğeyi okur: "{" , "}" ya da metin. ok=false: dosya bitti.
func (p *vdfParser) token() (tok string, brace byte, ok bool) {
	p.skip()
	if p.i >= len(p.s) {
		return "", 0, false
	}
	c := p.s[p.i]
	if c == '{' || c == '}' {
		p.i++
		return "", c, true
	}
	if c == '"' {
		p.i++
		var b strings.Builder
		for p.i < len(p.s) {
			c := p.s[p.i]
			if c == '\\' && p.i+1 < len(p.s) {
				n := p.s[p.i+1]
				switch n {
				case 'n':
					b.WriteByte('\n')
				case 't':
					b.WriteByte('\t')
				default:
					b.WriteByte(n)
				}
				p.i += 2
				continue
			}
			if c == '"' {
				p.i++
				break
			}
			b.WriteByte(c)
			p.i++
		}
		return b.String(), 0, true
	}
	start := p.i
	for p.i < len(p.s) {
		c := p.s[p.i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '{' || c == '}' || c == '"' {
			break
		}
		p.i++
	}
	return p.s[start:p.i], 0, true
}

func (p *vdfParser) object(nested bool) VDF {
	out := VDF{}
	for {
		key, brace, ok := p.token()
		if !ok || brace == '}' {
			return out
		}
		if brace == '{' { // anahtarsız blok: atla
			p.object(true)
			continue
		}
		// koşul etiketleri ([$WIN32] gibi) değerden sonra gelebilir; basitçe yok sayılır
		val, vb, ok := p.token()
		if !ok {
			return out
		}
		if vb == '{' {
			out[key] = p.object(true)
		} else if vb == '}' {
			out[key] = ""
			return out
		} else {
			out[key] = val
		}
		p.skip()
		if p.i < len(p.s) && p.s[p.i] == '[' {
			for p.i < len(p.s) && p.s[p.i] != ']' {
				p.i++
			}
			p.i++
		}
		_ = nested
	}
}

// Get iç içe anahtar yolunu büyük/küçük harf duyarsız izler.
func (v VDF) Get(path ...string) any {
	var cur any = v
	for _, k := range path {
		m, ok := cur.(VDF)
		if !ok {
			return nil
		}
		var next any
		if x, ok := m[k]; ok {
			next = x
		} else {
			for mk, mv := range m {
				if strings.EqualFold(mk, k) {
					next = mv
					break
				}
			}
		}
		if next == nil {
			return nil
		}
		cur = next
	}
	return cur
}

// Str metin değeri.
func (v VDF) Str(path ...string) string {
	s, _ := v.Get(path...).(string)
	return s
}

// Obj alt nesne.
func (v VDF) Obj(path ...string) VDF {
	o, _ := v.Get(path...).(VDF)
	return o
}
