// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package core

import "testing"

func TestNonGameName(t *testing.T) {
	programs := []string{"Microsoft 365 Apps for enterprise - tr-tr", "Microsoft OneDrive", "Microsoft GameInput",
		"Gaming Services", "Xbox Game Bar", "Microsoft Edge WebView2 Runtime", "Microsoft Teams", "Wallpaper Engine",
		"Lossless Scaling", "NVIDIA App", "Logitech G HUB", "Google Chrome", "Brave", "Discord", "Spotify",
		"Microsoft Visual C++ 2015-2022 Redistributable (x64)", "PowerToys (Preview)", "Medal", "steam", "  Zoom  "}
	for _, n := range programs {
		if !NonGameName(n) {
			t.Errorf("%q oyun dışı sayılmalı", n)
		}
	}
	games := []string{"Microsoft Flight Simulator", "Microsoft Solitaire Collection", "Age of Empires II: Definitive Edition",
		"Halo: The Master Chief Collection", "Forza Horizon 5", "Driver: San Francisco", "Medal of Honor: Allied Assault",
		"Brave Fencer Musashi", "Zoo Tycoon", "Overwatch 2", "Slacker Backer", "Opera Omnia", "The Witcher 3: Wild Hunt",
		"Grand Theft Auto V", "Minecraft", ""}
	for _, n := range games {
		if NonGameName(n) {
			t.Errorf("%q oyun olabilmeli", n)
		}
	}
}

// 1.0.1: sözlükte de geçen program adları yalnızca tam ad ya da "ad + sürüm" olarak eşleşir.
func TestNonGameLead(t *testing.T) {
	for _, n := range []string{"Copilot", "Microsoft Copilot", "Audacity 3.4.2", "Audacity(R) 3.4.2", "Parsec",
		"Postman x86_64 11.2.0", "Vivaldi", "Vivaldi (64-bit)", "Avast Free Antivirus", "Game Bar", "Postman v10"} {
		if !NonGameName(n) {
			t.Errorf("%q oyun dışı sayılmalı", n)
		}
	}
	for _, n := range []string{"Copilot Sim", "Audacity Island", "Parsec Remix", "Postman Simulator", "Vivaldi Four Seasons",
		"Avast Ye Pirates", "Game Bar Tycoon", "Space Copilot", "The Postman"} {
		if NonGameName(n) {
			t.Errorf("%q oyun olabilmeli", n)
		}
	}
}

func TestNonGamePublisher(t *testing.T) {
	for _, p := range []string{"Microsoft Corporation", "NVIDIA Corporation", "Google LLC", "Logitech", "Razer Inc."} {
		if !NonGamePublisher(p) {
			t.Errorf("%q oyun dışı yayıncı olmalı", p)
		}
	}
	for _, p := range []string{"Microsoft Studios", "Microsoft Game Studios", "Xbox Game Studios", "CD PROJEKT RED",
		"Valve", "Bethesda Softworks", ""} {
		if NonGamePublisher(p) {
			t.Errorf("%q oyun yayıncısı olabilmeli", p)
		}
	}
}

func TestNonGameStoreIDs(t *testing.T) {
	if !NonGameSteamApp("431960") || !NonGameSteamApp(" 228980 ") || NonGameSteamApp("1091500") {
		t.Error("Steam appid listesi hatalı")
	}
	for _, p := range []string{"Microsoft.GamingApp_8wekyb3d8bbwe", "Microsoft.XboxGamingOverlay_8wekyb3d8bbwe",
		"Microsoft.GamingServices_8wekyb3d8bbwe"} {
		if !NonGameXboxPackage(p) {
			t.Errorf("%s sistem paketi sayılmalı", p)
		}
	}
	for _, p := range []string{"Microsoft.254428597CFE2_8wekyb3d8bbwe", "Microsoft.MicrosoftSolitaireCollection_8wekyb3d8bbwe",
		"Microsoft.GamingAppFoo_8wekyb3d8bbwe"} {
		if NonGameXboxPackage(p) {
			t.Errorf("%s oyun olabilmeli", p)
		}
	}
}

func TestNeverGameProcessNew(t *testing.T) {
	for _, n := range []string{`C:\Program Files\Microsoft GameInput\x64\GameInputSvc.exe`, "wallpaper64.exe", "OneDrive.exe",
		"GamingServices.exe", "XboxPcApp.exe", "chrome.exe", "lghub.exe", "SomethingSvc.exe"} {
		if !NeverGameProcess(n) {
			t.Errorf("%s oyun sayılmamalı", n)
		}
	}
	for _, n := range []string{"ForzaHorizon5.exe", "FlightSimulator.exe", "AoE2DE_s.exe", "Solitaire.exe", "Cyberpunk2077.exe"} {
		if NeverGameProcess(n) {
			t.Errorf("%s oyun olabilmeli", n)
		}
	}
}
