// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Prism'in Windows'taki gerçek komut satırı biçimi: --gameDir yok, oyun parametreleri stdin'den gider.
// Boşluklu yol QProcess tarafından argümanın tamamı tırnaklanarak verilir.
const (
	prismCmd = `"C:\Users\Mehmet\AppData\Roaming\PrismLauncher\java\java-runtime-gamma\bin\javaw.exe" -Xms512m -Xmx8192m ` +
		`-Duser.language=en "-Djava.library.path=C:/Users/Mehmet/AppData/Roaming/PrismLauncher/instances/All the Mods 9/natives" ` +
		`-cp C:/Users/Mehmet/AppData/Roaming/PrismLauncher/libraries/org/prismlauncher/NewLaunch.jar org.prismlauncher.EntryPoint`
	prismCmdNoSpace = `C:\Java\bin\javaw.exe -Xmx4G -Djava.library.path=C:/Users/Mehmet/AppData/Roaming/PrismLauncher/instances/Fabric-1.21/natives ` +
		`-cp C:/x/NewLaunch.jar org.prismlauncher.EntryPoint`
	multimcCmd = `"C:\Java\javaw.exe" -Djava.library.path=D:\MultiMC\instances\SkyFactory\natives -cp D:\MultiMC\jars\NewLaunch.jar org.multimc.EntryPoint`
	// CurseForge kendi kurulumuyla, Mojang biçiminde açar: --gameDir instance klasörüdür.
	curseCmd = `"C:\Users\Mehmet\curseforge\minecraft\Install\runtime\java-runtime-gamma\windows-x64\java-runtime-gamma\bin\javaw.exe" ` +
		`-Xss1M -Djava.library.path=C:\Users\Mehmet\curseforge\minecraft\Install\bin\5e4a3b -cp C:\x.jar cpw.mods.bootstraplauncher.BootstrapLauncher ` +
		`--username Mehmet --version forge-47.2.0 --gameDir "C:\Users\Mehmet\curseforge\minecraft\Instances\All the Mods 9" ` +
		`--assetsDir C:\Users\Mehmet\curseforge\minecraft\Install\assets --assetIndex 5`
)

func TestMinecraftLauncherCmdlines(t *testing.T) {
	for _, c := range []string{prismCmd, prismCmdNoSpace, multimcCmd, curseCmd} {
		if !IsMinecraftClient(c) {
			t.Errorf("Minecraft sayılmadı: %s", c)
		}
	}
	if IsMinecraftClient(`javaw -jar TLauncher.jar`) {
		t.Error("TLauncher'ın kendisi oyun sayıldı")
	}
	cases := []struct{ cmd, gameDir, root string }{
		{prismCmd, "", "C:/Users/Mehmet/AppData/Roaming/PrismLauncher/instances/All the Mods 9"},
		{prismCmdNoSpace, "", "C:/Users/Mehmet/AppData/Roaming/PrismLauncher/instances/Fabric-1.21"},
		{multimcCmd, "", `D:\MultiMC\instances\SkyFactory`},
		{curseCmd, `C:\Users\Mehmet\curseforge\minecraft\Instances\All the Mods 9`, ""}, // natives değil: bin\<hash>
	}
	for _, c := range cases {
		if got := MinecraftGameDir(c.cmd); got != c.gameDir {
			t.Errorf("gameDir: got %q want %q", got, c.gameDir)
		}
		if got := MinecraftNativesRoot(c.cmd); got != c.root {
			t.Errorf("natives: got %q want %q", got, c.root)
		}
	}
	if !MinecraftEntryPoint(prismCmd) || MinecraftEntryPoint(curseCmd) {
		t.Error("EntryPoint tanıma yanlış")
	}
}

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScanPrismInstances(t *testing.T) {
	data := filepath.Join(t.TempDir(), "PrismLauncher")
	inst := filepath.Join(data, "instances")
	write(t, filepath.Join(data, "prismlauncher.cfg"), "[General]\nInstanceDir=instances\n")
	// oynanmış (lastLaunchTime), .minecraft alt klasörlü
	write(t, filepath.Join(inst, "atm9", "instance.cfg"), "[General]\nname=All the Mods 9\nlastLaunchTime=1733900000000\ntotalTimePlayed=7200\n")
	os.MkdirAll(filepath.Join(inst, "atm9", ".minecraft", "saves"), 0o755)
	// hiç oynanmamış
	write(t, filepath.Join(inst, "fresh", "instance.cfg"), "name=Yeni\nlastLaunchTime=0\n")
	// cfg'de iz yok ama dünyası var: oynanmış
	write(t, filepath.Join(inst, "old", "instance.cfg"), "name=Eski Paket\n")
	write(t, filepath.Join(inst, "old", "minecraft", "saves", "Dunya", "level.dat"), "x")
	// geçici klasör ve cfg'siz klasör atlanır
	write(t, filepath.Join(inst, "_MMC_TEMP", "instance.cfg"), "name=tmp\n")
	os.MkdirAll(filepath.Join(inst, "bozuk"), 0o755)

	if got := PrismInstanceDir(data); got != inst {
		t.Fatalf("InstanceDir: %s", got)
	}
	list := ScanMCInstances(MCPrism, inst)
	if len(list) != 3 {
		t.Fatalf("3 instance bekleniyordu: %+v", list)
	}
	byID := map[string]MCInstance{}
	for _, m := range list {
		byID[m.ID] = m
	}
	a := byID["atm9"]
	if a.Name != "All the Mods 9" || !a.Played || a.GameDir != filepath.Join(inst, "atm9", ".minecraft") {
		t.Errorf("atm9: %+v", a)
	}
	if a.CardName() != "Minecraft · All the Mods 9" || a.CloudKey() != "mc:prism:atm9" {
		t.Errorf("ad/anahtar: %q %q", a.CardName(), a.CloudKey())
	}
	if MCLaunchArgs(a) != `--launch "atm9"` {
		t.Errorf("args: %s", MCLaunchArgs(a))
	}
	if byID["fresh"].Played {
		t.Error("oynanmamış instance oynanmış sayıldı")
	}
	if o := byID["old"]; !o.Played || o.GameDir != filepath.Join(inst, "old", "minecraft") {
		t.Errorf("old: %+v", o)
	}
	// oyun açıkken görülen klasörden geri tanıma
	if m := MCInstanceAt(filepath.Join(inst, "atm9", ".minecraft")); m.Launcher != MCPrism || m.ID != "atm9" || m.Name != "All the Mods 9" {
		t.Errorf("MCInstanceAt: %+v", m)
	}
}

func TestPrismCustomInstanceDir(t *testing.T) {
	data := t.TempDir()
	custom := filepath.Join(t.TempDir(), "Oyunlar", "MC")
	write(t, filepath.Join(data, "prismlauncher.cfg"), "InstanceDir="+filepath.ToSlash(custom)+"\n")
	if got := PrismInstanceDir(data); got != filepath.Clean(custom) {
		t.Errorf("got %s", got)
	}
}

func TestMultiMCFamily(t *testing.T) {
	data := filepath.Join(t.TempDir(), "Araclar", "MMC")
	write(t, filepath.Join(data, "multimc.cfg"), "Language=tr\n")
	write(t, filepath.Join(data, "instances", "SkyFactory", "instance.cfg"), "name=Sky Factory 4\ntotalTimePlayed=60\n")
	m := MCInstanceAt(filepath.Join(data, "instances", "SkyFactory", "minecraft"))
	if m.Launcher != MCMultiMC || m.Name != "Sky Factory 4" || !m.Played {
		t.Fatalf("%+v", m)
	}
	if m.InstancesDir() != filepath.Join(data, "instances") || MCLaunchArgs(m) != `-l "SkyFactory"` {
		t.Errorf("%s %s", m.InstancesDir(), MCLaunchArgs(m))
	}
	exes := MCLauncherExes(m, func(string) string { return "" })
	if len(exes) != 1 || exes[0] != filepath.Join(data, "MultiMC.exe") {
		t.Errorf("exe: %v", exes)
	}
}

func TestScanCurseForgeAndOthers(t *testing.T) {
	home := t.TempDir()
	cf := filepath.Join(home, "curseforge", "minecraft", "Instances")
	write(t, filepath.Join(cf, "All the Mods 9", "minecraftinstance.json"), `{"name":"All the Mods 9","lastPlayed":"2026-12-01T20:15:00.123Z"}`)
	write(t, filepath.Join(cf, "Hic", "minecraftinstance.json"), `{"name":"Hiç oynanmadı","lastPlayed":"0001-01-01T00:00:00"}`)
	list := ScanMCInstances(MCCurseForge, cf)
	if len(list) != 2 {
		t.Fatalf("%+v", list)
	}
	var atm MCInstance
	for _, m := range list {
		if m.ID == "All the Mods 9" {
			atm = m
		} else if m.Played {
			t.Errorf("oynanmamış: %+v", m)
		}
	}
	if !atm.Played || atm.GameDir != filepath.Join(cf, "All the Mods 9") || atm.CloudKey() != "mc:curseforge:all the mods 9" {
		t.Errorf("%+v", atm)
	}
	// --gameDir'den CurseForge tanıma
	if m := MCInstanceAt(filepath.Join(cf, "All the Mods 9")); m.Launcher != MCCurseForge || m.Name != "All the Mods 9" {
		t.Errorf("%+v", m)
	}

	appdata := filepath.Join(home, "AppData", "Roaming")
	mr := filepath.Join(appdata, "ModrinthApp", "profiles", "Fabulously Optimized")
	write(t, filepath.Join(mr, "logs", "latest.log"), "x")
	os.MkdirAll(filepath.Join(appdata, "ModrinthApp", "profiles", "Bos"), 0o755)
	if l := ScanMCInstances(MCModrinth, filepath.Dir(mr)); len(l) != 2 || l[1].Played == l[0].Played {
		t.Errorf("modrinth: %+v", l)
	}
	if m := MCInstanceAt(mr); m.Launcher != MCModrinth || m.Name != "Fabulously Optimized" {
		t.Errorf("%+v", m)
	}
	at := filepath.Join(appdata, "ATLauncher", "instances", "Vanilla121")
	write(t, filepath.Join(at, "instance.json"), `{"launcher":{"name":"Vanilla 1.21"}}`)
	if m := MCInstanceAt(at); m.Launcher != MCATLauncher || m.Name != "Vanilla 1.21" {
		t.Errorf("%+v", m)
	}
	gd := filepath.Join(appdata, "gdlauncher_carbon", "data", "instances", "Create")
	write(t, filepath.Join(gd, "instance.json"), `{"name":"Create Mod"}`)
	os.MkdirAll(filepath.Join(gd, "instance", "saves"), 0o755)
	if m := MCInstanceAt(filepath.Join(gd, "instance")); m.Launcher != MCGDLauncher || m.Name != "Create Mod" || m.GameDir != filepath.Join(gd, "instance") {
		t.Errorf("%+v", m)
	}

	env := func(k string) string {
		return map[string]string{"APPDATA": appdata, "USERPROFILE": home}[k]
	}
	roots := MCKnownRoots(env)
	want := map[string]bool{cf: false, filepath.Dir(mr): false, filepath.Join(appdata, "PrismLauncher", "instances"): false}
	for _, r := range roots {
		if _, ok := want[r.Dir]; ok {
			want[r.Dir] = true
		}
	}
	for d, ok := range want {
		if !ok {
			t.Errorf("bilinen yerlerde yok: %s", d)
		}
	}
}

func TestMCInstanceAtOther(t *testing.T) {
	d := filepath.Join(t.TempDir(), "Oyunlar", "Benim Paketim", ".minecraft")
	os.MkdirAll(d, 0o755)
	m := MCInstanceAt(d)
	if m.Launcher != MCOther || m.Name != "Benim Paketim" || m.InstancesDir() != "" || !strings.HasPrefix(m.CloudKey(), "mc:other:") {
		t.Errorf("%+v", m)
	}
}
