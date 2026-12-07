// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package social

import (
	"crypto/rand"
	"encoding/json"
	"math/big"
	"strings"
	"sync"
	"time"
)

// Tree akıştan gelen verinin bellekteki kopyası.
type Tree struct {
	Root any
}

func splitPath(p string) []string {
	var out []string
	for _, s := range strings.Split(p, "/") {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// Apply bir akış olayını uygular.
func (t *Tree) Apply(ev Event) error {
	var v any
	if len(ev.Data) > 0 {
		if err := json.Unmarshal(ev.Data, &v); err != nil {
			return err
		}
	}
	switch ev.Type {
	case "put":
		t.Set(ev.Path, v)
	case "patch":
		m, _ := v.(map[string]any)
		base := strings.TrimRight(ev.Path, "/")
		for k, x := range m {
			t.Set(base+"/"+k, x)
		}
	}
	return nil
}

// Set yola değer koyar; nil siler (boşalan üst düğümler de silinir).
func (t *Tree) Set(path string, v any) {
	parts := splitPath(path)
	if len(parts) == 0 {
		t.Root = v
		return
	}
	if v == nil {
		t.Root = del(t.Root, parts)
		return
	}
	root, ok := t.Root.(map[string]any)
	if !ok {
		root = map[string]any{}
	}
	cur := root
	for _, p := range parts[:len(parts)-1] {
		nx, ok := cur[p].(map[string]any)
		if !ok {
			nx = map[string]any{}
			cur[p] = nx
		}
		cur = nx
	}
	cur[parts[len(parts)-1]] = v
	t.Root = root
}

func del(n any, parts []string) any {
	m, ok := n.(map[string]any)
	if !ok {
		return n
	}
	if len(parts) == 1 {
		delete(m, parts[0])
	} else if c, ok := m[parts[0]]; ok {
		r := del(c, parts[1:])
		if cm, ok := r.(map[string]any); ok && len(cm) == 0 {
			delete(m, parts[0])
		} else if r == nil {
			delete(m, parts[0])
		} else {
			m[parts[0]] = r
		}
	}
	if len(m) == 0 {
		return nil
	}
	return m
}

// Get yoldaki değeri döner (yoksa nil).
func (t *Tree) Get(path string) any {
	cur := t.Root
	for _, p := range splitPath(path) {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[p]
	}
	return cur
}

// Map yoldaki düğümü harita olarak döner (yoksa boş).
func (t *Tree) Map(path string) map[string]any {
	m, _ := t.Get(path).(map[string]any)
	if m == nil {
		return map[string]any{}
	}
	return m
}

// Clone derin kopya.
func (t *Tree) Clone() *Tree {
	b, _ := json.Marshal(t.Root)
	var v any
	_ = json.Unmarshal(b, &v)
	return &Tree{Root: v}
}

// Str haritadan metin alanı.
func Str(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return s
}

// Num haritadan sayı alanı.
func Num(m map[string]any, k string) int64 {
	switch v := m[k].(type) {
	case float64:
		return int64(v)
	case int64:
		return v
	case int:
		return int64(v)
	}
	return 0
}

// Sub haritadan alt harita.
func Sub(m map[string]any, k string) map[string]any {
	x, _ := m[k].(map[string]any)
	if x == nil {
		return map[string]any{}
	}
	return x
}

// ---------------------------------------------------------------- sıralı kimlik

const pushChars = "-0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ_abcdefghijklmnopqrstuvwxyz"

var pushMu sync.Mutex
var lastPush int64
var lastRand [12]int

// PushID Firebase'in "push" kimliği gibi zamana göre sıralanan 20 karakterlik kimlik üretir.
func PushID() string {
	pushMu.Lock()
	defer pushMu.Unlock()
	now := time.Now().UnixMilli()
	dup := now == lastPush
	lastPush = now
	var ts [8]byte
	for i := 7; i >= 0; i-- {
		ts[i] = pushChars[now%64]
		now /= 64
	}
	if !dup {
		for i := range lastRand {
			n, _ := rand.Int(rand.Reader, big.NewInt(64))
			lastRand[i] = int(n.Int64())
		}
	} else {
		i := 11
		for ; i >= 0 && lastRand[i] == 63; i-- {
			lastRand[i] = 0
		}
		if i >= 0 {
			lastRand[i]++
		}
	}
	var sb strings.Builder
	sb.Write(ts[:])
	for _, r := range lastRand {
		sb.WriteByte(pushChars[r])
	}
	return sb.String()
}

// RandCode karışmayan harflerden arkadaş kodu üretir (ör. 7K2QMX).
func RandCode(n int) string {
	const al = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	var sb strings.Builder
	for i := 0; i < n; i++ {
		x, _ := rand.Int(rand.Reader, big.NewInt(int64(len(al))))
		sb.WriteByte(al[x.Int64()])
	}
	return sb.String()
}
