// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package winx

import "unsafe"

// SHELLEXECUTEINFOW amd64'te 112 bayttır; alan sırası/hizalaması bozulursa derleme durur.
var _ [112 - unsafe.Sizeof(shellExecuteInfo{})]struct{}
var _ [unsafe.Sizeof(shellExecuteInfo{}) - 112]struct{}
