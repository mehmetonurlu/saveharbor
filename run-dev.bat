@echo off
chcp 65001 >nul
REM SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
REM https://github.com/mehmetonurlu/saveharbor
REM SPDX-License-Identifier: GPL-3.0-only
REM Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
REM and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.
REM Development: builds the program with a console and runs it without installing (errors show here).
cd /d "%~dp0"
set GOFLAGS=-mod=mod
set GOPROXY=off
set GOSUMDB=off
set CGO_ENABLED=0
if not exist dev mkdir dev
go build -o dev\SaveHarbor.exe .\cmd\saveharbor || (pause & exit /b 1)
dev\SaveHarbor.exe
