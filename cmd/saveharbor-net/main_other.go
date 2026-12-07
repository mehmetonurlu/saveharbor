// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

//go:build !windows

// saveharbor-net sadece Windows'ta çalışır (Wintun sanal ağ kartı).
package main

import "fmt"

func main() { fmt.Println("The SaveHarbor network service only runs on Windows.") }
