// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package main

import "saveharbor/internal/update"

// Güncellemeler GitHub Releases'tan gelir: https://github.com/mehmetonurlu/saveharbor/releases
const updateRepo = "mehmetonurlu/saveharbor"

// updatePublicKeys: bkz. internal/update/keys.go (ağ servisi de aynı anahtarları kullanır).
var updatePublicKeys = update.PublicKeys
