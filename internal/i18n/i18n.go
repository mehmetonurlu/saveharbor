// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

// Package i18n holds SaveHarbor's user interface languages.
// English is the source language: every user-facing string in the code is written in English
// and wrapped with T / Tf / E / Errf. Turkish translations live in tr.go, keyed by the English text.
package i18n

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"unicode"
)

// Supported languages, in the order they are offered to the user.
var Supported = []string{"en", "tr"}

var cur atomic.Value // string

func init() { cur.Store("en") }

// Normalize maps any input to a supported language code ("" for unknown).
func Normalize(l string) string {
	l = strings.ToLower(strings.TrimSpace(l))
	if i := strings.IndexAny(l, "-_"); i > 0 {
		l = l[:i]
	}
	for _, s := range Supported {
		if l == s {
			return s
		}
	}
	return ""
}

// Set changes the current language. Unknown values fall back to English.
func Set(l string) {
	if l = Normalize(l); l == "" {
		l = "en"
	}
	cur.Store(l)
}

// Lang returns the current language code.
func Lang() string { return cur.Load().(string) }

// For returns the translation of s in language l.
func For(l, s string) string {
	if l == "tr" {
		if v, ok := tr[s]; ok {
			return v
		}
	}
	return s
}

// T translates s into the current language.
func T(s string) string { return For(Lang(), s) }

// Tf translates a format string and formats it.
func Tf(format string, a ...any) string { return fmt.Sprintf(T(format), a...) }

// Errf is fmt.Errorf with a translated format (supports %w).
func Errf(format string, a ...any) error { return fmt.Errorf(T(format), a...) }

// E returns an error whose message is translated each time it is read, so package-level
// sentinel errors (created before the language is known) still show in the user's language.
func E(s string) error { return lazyErr(s) }

type lazyErr string

func (e lazyErr) Error() string { return T(string(e)) }

// FromDataFile reads the "language" setting from SaveHarbor's data.json ("" if missing).
func FromDataFile(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var d struct {
		Settings struct {
			Language string `json:"language"`
		} `json:"settings"`
	}
	if json.Unmarshal(b, &d) != nil {
		return ""
	}
	return Normalize(d.Settings.Language)
}

// Name is the language's own name, as shown in language pickers.
func Name(l string) string {
	switch l {
	case "tr":
		return "Türkçe"
	default:
		return "English"
	}
}

// Key marks an English text that is translated later, where it is shown (returns s unchanged).
func Key(s string) string { return s }

// Upper upper-cases s with the current language's rules (Turkish i → İ).
func Upper(s string) string {
	if Lang() == "tr" {
		return strings.ToUpperSpecial(unicode.TurkishCase, s)
	}
	return strings.ToUpper(s)
}
