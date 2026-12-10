// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package core

import "testing"

func TestGenericGameDir(t *testing.T) {
	generic := []string{`C:\`, `D:`, `C:\Program Files`, `C:\Program Files (x86)\`, `C:\Users\Veli`,
		`C:\Users\Veli\AppData\Roaming`, `D:\Games`, `E:\Oyunlar`, `D:\SteamLibrary`, `C:\Users\Veli\Desktop`, ``}
	for _, p := range generic {
		if !GenericGameDir(p) {
			t.Errorf("%q genel klasör sayılmalıydı", p)
		}
	}
	games := []string{`C:\Program Files (x86)\Fallout New Vegas`, `D:\Games\Fallout New Vegas`,
		`C:\Users\Veli\AppData\Roaming\.minecraft`, `D:\GOG Games\Witcher 3`, `C:\Users\Veli\Games\Hollow Knight`}
	for _, p := range games {
		if GenericGameDir(p) {
			t.Errorf("%q oyun klasörü olabilmeli", p)
		}
	}
}

func TestOwnerDirLongestWins(t *testing.T) {
	dirs := map[string]string{
		"fnv":  `C:\Games\Fallout New Vegas`,
		"wide": `C:\Games\Fallout New Vegas\Mods`,
	}
	if got := OwnerDir(`c:\games\fallout new vegas\FalloutNV.exe`, dirs); got != "fnv" {
		t.Fatalf("got %q", got)
	}
	if got := OwnerDir(`C:\Games\Fallout New Vegas\Mods\tool.exe`, dirs); got != "wide" {
		t.Fatalf("iç klasör kazanmalı, got %q", got)
	}
	if got := OwnerDir(`C:\Games\Fallout New Vegas 2\x.exe`, dirs); got != "" {
		t.Fatalf("benzer adlı klasör eşleşmemeli, got %q", got)
	}
	if got := OwnerDir(`C:\Program Files\Java\jre\bin\javaw.exe`, dirs); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestInsideDir(t *testing.T) {
	if !InsideDir(`D:\Games`, `d:\games\Fallout New Vegas`) {
		t.Fatal("içinde olmalı")
	}
	if InsideDir(`D:\Games\Fallout`, `D:\Games\Fallout New Vegas`) || InsideDir(`D:\Games`, `D:\Games\`) {
		t.Fatal("içinde olmamalı")
	}
}

func TestIsMinecraftClient(t *testing.T) {
	yes := []string{
		`"C:\Program Files\Java\jre1.8.0_401\bin\javaw.exe" -Xmx2G -Djava.library.path=C:\Users\v\AppData\Roaming\.minecraft\versions\1.20.1\natives -cp ... net.minecraft.client.main.Main --username Veli --version 1.20.1 --gameDir C:\Users\v\AppData\Roaming\.minecraft --assetsDir C:\Users\v\AppData\Roaming\.minecraft\assets`,
		`javaw.exe -cp x.jar net.fabricmc.loader.impl.launch.knot.KnotClient --gameDir x`,
		`javaw -cp a cpw.mods.bootstraplauncher.BootstrapLauncher --launchTarget forgeclient`,
	}
	for _, c := range yes {
		if !IsMinecraftClient(c) {
			t.Errorf("istemci sayılmalıydı: %s", c)
		}
	}
	no := []string{
		`"C:\Program Files\Java\jre\bin\javaw.exe" -jar "C:\Users\v\AppData\Roaming\.minecraft\TLauncher.jar"`,
		`javaw.exe -Xmx1G -jar server.jar nogui`,
		``,
	}
	for _, c := range no {
		if IsMinecraftClient(c) {
			t.Errorf("istemci sayılmamalıydı: %s", c)
		}
	}
	if !IsJavaExe(`C:\x\bin\JAVAW.EXE`) || !IsJavaExe("java.exe") || IsJavaExe("javascript.exe") {
		t.Fatal("IsJavaExe")
	}
}

func TestMinecraftGameDir(t *testing.T) {
	cases := map[string]string{
		`javaw -cp x net.minecraft.client.main.Main --gameDir C:\Users\v\AppData\Roaming\.minecraft --assetsDir y`: `C:\Users\v\AppData\Roaming\.minecraft`,
		`javaw --version 1.20 --gameDir "D:\Oyun Dosyaları\mc\" --assetsDir y`:                                     `D:\Oyun Dosyaları\mc`,
		`javaw -jar TLauncher.jar`: ``,
	}
	for in, want := range cases {
		if got := MinecraftGameDir(in); got != want {
			t.Errorf("%s: got %q want %q", in, got, want)
		}
	}
}

func TestCleanGameName(t *testing.T) {
	cases := map[string]string{
		"Fallout New Vegas Türkçe Yama 1.0":  "Fallout New Vegas",
		"Fallout: New Vegas - Türkçe Yaması": "Fallout: New Vegas",
		"The Witcher 3 Türkçe Çeviri v1.2":   "The Witcher 3",
		"Skyrim Turkish Translation":         "Skyrim",
		"Türkçe Yama - Mass Effect 2":        "Mass Effect 2",
		"Half-Life 2":                        "Half-Life 2",
		"Euro Truck Simulator 2 1.49":        "Euro Truck Simulator 2 1.49",
		"Patch Quest":                        "Patch Quest",
		"Fallout New Vegas":                  "Fallout New Vegas",
		"GTA San Andreas Türkçe":             "GTA San Andreas",
		"Batman Arkham City (Türkçe Yama)":   "Batman Arkham City",
	}
	for in, want := range cases {
		if got := CleanGameName(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
	if !IsPatchName("Fallout New Vegas Türkçe Yama 1.0") || IsPatchName("Half-Life 2") {
		t.Fatal("IsPatchName")
	}
}

func TestNeverGameProcess(t *testing.T) {
	never := []string{`C:\Program Files (x86)\Steam\steam.exe`, "steamwebhelper.exe", "UnityCrashHandler64.exe",
		"CrashReportClient.exe", "unins000.exe", "EasyAntiCheat_EOS.exe", "vcredist_x64.exe", "Battle.net.exe", "BEService.exe"}
	for _, n := range never {
		if !NeverGameProcess(n) {
			t.Errorf("%s oyun sayılmamalı", n)
		}
	}
	games := []string{"FalloutNV.exe", "Astray.exe", "eldenring.exe", "javaw.exe", "Witcher3.exe", "hl2.exe", "GTA5.exe"}
	for _, n := range games {
		if NeverGameProcess(n) {
			t.Errorf("%s oyun olabilmeli", n)
		}
	}
}

// 1.1.1: launcher'ın penceresi oyun sayılmaz, oyunun penceresi sayılır.
func TestIsMinecraftWindowTitle(t *testing.T) {
	game := []string{"Minecraft 26.4", "Minecraft* 1.21.4 - Singleplayer", "Minecraft 1.20.1 - Multiplayer (3rd-party Server)",
		"Minecraft 25w14a", "Minecraft* 26.1.2", " Minecraft 1.8.9", "Minecraft* 1.21.4 - Minecraft Realms"}
	for _, s := range game {
		if !IsMinecraftWindowTitle(s, true) || !IsMinecraftWindowTitle(s, false) {
			t.Errorf("%q oyun penceresi sayılmalı", s)
		}
	}
	never := []string{"Minecraft Launcher", "Minecraft", "Minecraft: Java Edition", "Minecraft Dungeons", "TLauncher 2.9",
		"Minecraft Legends", ""}
	for _, s := range never {
		if IsMinecraftWindowTitle(s, true) || IsMinecraftWindowTitle(s, false) {
			t.Errorf("%q oyun penceresi sayılmamalı", s)
		}
	}
	// Java olmayan bir programın başlığında sürüm geçmesi (not dosyası, video) oyun sayılmaz.
	for _, s := range []string{"Minecraft 1.21 notlar.txt - Not Defteri", "Minecraft 26.4 inceleme.mp4 - PotPlayer"} {
		if IsMinecraftWindowTitle(s, false) {
			t.Errorf("%q Java değilken oyun sayılmamalı", s)
		}
	}
	// Modlu oyunlar başlığa ek yazabilir: Java sürecinde kabul edilir.
	if !IsMinecraftWindowTitle("Minecraft* 1.20.1 - Fabric", true) {
		t.Error("Java sürecindeki modlu başlık sayılmalı")
	}
}

// 1.1.1: Minecraft launcher'ları asla oyun sayılmaz (oyun Java ile ayrı açılır).
func TestMinecraftLaunchersNeverGame(t *testing.T) {
	for _, n := range []string{`C:\XboxGames\Minecraft Launcher\Content\Minecraft.exe`, `C:\Program Files (x86)\Minecraft Launcher\MinecraftLauncher.exe`,
		"TLauncher.exe", "SKlauncher.exe", "PrismLauncher.exe", "MultiMC.exe", "Modrinth App.exe", "Lunar Client.exe"} {
		if !NeverGameProcess(n) {
			t.Errorf("%s oyun sayılmamalı", n)
		}
	}
	for _, n := range []string{"javaw.exe", "java.exe", "Dungeons.exe", "Minecraft.Windows.exe"} {
		if NeverGameProcess(n) {
			t.Errorf("%s oyun olabilmeli", n)
		}
	}
}
