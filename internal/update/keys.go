// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package update

// PublicKeys güncelleme imzasını doğrulayan AÇIK anahtarlar. Gizli anahtar sadece Mehmet'in
// SaveHarbor projesindedir; bu listede olmayan bir anahtarla imzalanmış paket kurulmaz.
// Anahtar değiştirilecekse yenisi eklenir, eskisi bir süre daha listede kalır.
// (0.8.0: SaveHarbor ve SaveHarbor ağ servisi aynı listeyi kullanır.)
var PublicKeys = []string{
	"ed25519:J5i/IPXpmfOgthQ7JJVHw3NKtX1seQacFgB50tHk3TI=",
}
