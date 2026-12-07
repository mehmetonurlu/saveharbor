// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package core

import (
	"strings"
	"time"
)

// CloudState Drive'daki en yeni yedeğin özeti.
type CloudState struct {
	Machine string    // yükleyen bilgisayar
	Hash    string    // save özeti
	Created time.Time // yedeğin alındığı an
}

// SyncState bu bilgisayarın bildiği.
type SyncState struct {
	Host         string    // bu bilgisayarın adı
	LocalHash    string    // yüklenmeyi bekleyen yerel yedeğin özeti
	BaseHash     string    // Drive ile en son aynı olunan yedek
	BaseAt       time.Time // o yedeğin zamanı
	LastUploadAt time.Time // bu bilgisayarın en son yüklediği an
}

// CloudConflict (0.9.1) Drive'daki en yeni yedek, bu bilgisayarın hiç görmediği, başka bir bilgisayardan
// gelmiş daha yeni bir save mi? Öyleyse üzerine sormadan yükleme yapılmamalı.
func CloudConflict(c CloudState, s SyncState) bool {
	if c.Machine == "" || strings.EqualFold(c.Machine, s.Host) {
		return false // bu bilgisayarın kendi yedeği (ya da makine bilgisi olmayan çok eski bir yedek)
	}
	if c.Hash != "" && (c.Hash == s.LocalHash || c.Hash == s.BaseHash) {
		return false // aynı save
	}
	base := s.BaseAt
	if s.LastUploadAt.After(base) {
		base = s.LastUploadAt
	}
	// Bir dakikalık pay: saatleri biraz farklı iki bilgisayar.
	if !base.IsZero() && !c.Created.After(base.Add(time.Minute)) {
		return false // bu bilgisayar o yedekten sonra zaten yüklemiş ya da indirmiş
	}
	return true
}
