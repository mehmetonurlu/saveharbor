#!/usr/bin/env bash
# SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
# https://github.com/mehmetonurlu/saveharbor
# SPDX-License-Identifier: GPL-3.0-only
# Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
# and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.
# SaveHarbor build (for Windows, from Linux/macOS). Output: dist/SaveHarbor-Setup.exe
set -euo pipefail
cd "$(dirname "$0")"
export GOFLAGS=-mod=mod GOPROXY=off GOSUMDB=off CGO_ENABLED=0
rm -rf dist && mkdir -p dist/payload
echo "== program"
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui -s -w" -o dist/payload/SaveHarbor.exe ./cmd/saveharbor
echo "== network service (Play Together)"
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/payload/saveharbor-net.exe ./cmd/saveharbor-net
cp assets/wintun/wintun.dll dist/payload/wintun.dll
echo "== payload"
go run ./cmd/mkpayload dist/payload cmd/setup/payload.zip
echo "== setup"
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui -s -w" -o dist/SaveHarbor-Setup.exe ./cmd/setup
echo "== secret check"
go run ./cmd/secretcheck dist
echo "== update package"
go run ./cmd/signupdate package dist
ls -la dist/payload dist/SaveHarbor-Setup.exe dist/*-Guncelleme.zip*
