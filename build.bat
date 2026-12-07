@echo off
chcp 65001 >nul
REM SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
REM https://github.com/mehmetonurlu/saveharbor
REM SPDX-License-Identifier: GPL-3.0-only
REM Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
REM and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.
REM SaveHarbor build (Windows). Needs Go 1.24+  (https://go.dev/dl/)
REM Output: dist\SaveHarbor-Setup.exe
cd /d "%~dp0"
set GOFLAGS=-mod=mod
set GOPROXY=off
set GOSUMDB=off
set CGO_ENABLED=0
if exist dist rmdir /s /q dist
mkdir dist\payload
echo == program
go build -trimpath -ldflags "-H windowsgui -s -w" -o dist\payload\SaveHarbor.exe .\cmd\saveharbor || goto :err
echo == network service (Play Together)
go build -trimpath -ldflags "-s -w" -o dist\payload\saveharbor-net.exe .\cmd\saveharbor-net || goto :err
copy /y assets\wintun\wintun.dll dist\payload\wintun.dll >nul || goto :err
echo == payload
go run .\cmd\mkpayload dist\payload cmd\setup\payload.zip || goto :err
echo == setup
go build -trimpath -ldflags "-H windowsgui -s -w" -o dist\SaveHarbor-Setup.exe .\cmd\setup || goto :err
echo == secret check
go run .\cmd\secretcheck dist || goto :err
echo == update package
go run .\cmd\signupdate package dist || goto :err
echo.
echo Done: dist\SaveHarbor-Setup.exe (+ update package)
pause
exit /b 0
:err
echo Build failed.
pause
exit /b 1
