// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package core

import (
	"regexp"
	"strings"
)

// gamepath.go: oyun klasörü / çalışan süreç eşleştirmesi için Windows yolu yardımcıları.
// Saf metin işlemleri; Linux'ta da test edilebilsin diye filepath kullanılmaz.

// WinKey Windows yolunu karşılaştırma anahtarına çevirir: küçük harf, "\" ayraç, sonda ayraç yok.
// "C:\" -> "c:".
func WinKey(p string) string {
	p = strings.ToLower(strings.TrimSpace(strings.ReplaceAll(p, "/", `\`)))
	for strings.Contains(p, `\\`) && !strings.HasPrefix(p, `\\`) {
		p = strings.ReplaceAll(p, `\\`, `\`)
	}
	return strings.TrimRight(p, `\`)
}

// genericDirNames tek bir oyunun klasörü olamayacak genel klasör adları.
var genericDirNames = map[string]bool{
	"program files": true, "program files (x86)": true, "programs": true, "local": true, "roaming": true,
	"locallow": true, "appdata": true, "users": true, "games": true, "oyunlar": true,
	"steamapps": true, "common": true, "windows": true, "programdata": true, "desktop": true, "masaüstü": true,
	"downloads": true, "indirilenler": true, "documents": true, "belgeler": true, "my games": true,
	"steam": true, "steamlibrary": true, "epic games": true, "gog games": true, "gog galaxy": true, "xboxgames": true,
	"ea games": true, "origin games": true, "ubisoft": true, "ubisoft game launcher": true, "riot games": true,
	"battle.net": true, "public": true, "repacks": true, "torrent": true, "torrents": true,
}

// GenericGameDir yol tek bir oyunun kurulum klasörü olamayacak kadar genel mi?
// (sürücü kökü, Program Files, kullanıcı klasörü, AppData, Games gibi toplama klasörleri)
// Böyle bir klasör oyun sanılırsa içindeki HER program "o oyun oynanıyor" diye sayılır.
func GenericGameDir(p string) bool {
	k := WinKey(p)
	if k == "" {
		return true
	}
	parts := strings.Split(k, `\`)
	if len(parts) <= 1 { // "c:" sürücü kökü
		return true
	}
	if genericDirNames[parts[len(parts)-1]] {
		return true
	}
	// C:\Users\<kullanıcı>
	if len(parts) == 3 && parts[1] == "users" {
		return true
	}
	return false
}

// InsideDir child, parent'ın İÇİNDE mi (aynısı değil)?
func InsideDir(parent, child string) bool {
	p, c := WinKey(parent), WinKey(child)
	return p != "" && len(c) > len(p) && strings.HasPrefix(c, p+`\`)
}

// OwnerDir bir exe yolunun hangi oyun klasörüne ait olduğunu bulur: en UZUN eşleşen klasör kazanır
// (iç içe klasörlerde dıştaki oyun yanlışlıkla "oynanıyor" görünmesin). dirs: oyun kimliği -> klasör.
func OwnerDir(exe string, dirs map[string]string) string {
	e := WinKey(exe)
	best, bestLen := "", 0
	for id, d := range dirs {
		k := WinKey(d)
		if k == "" || !strings.HasPrefix(e, k+`\`) {
			continue
		}
		if len(k) > bestLen || (len(k) == bestLen && id < best) {
			best, bestLen = id, len(k)
		}
	}
	return best
}

// IsJavaExe süreç adı java.exe / javaw.exe mi?
func IsJavaExe(name string) bool {
	n := strings.ToLower(name)
	if i := strings.LastIndexAny(n, `\/`); i >= 0 {
		n = n[i+1:]
	}
	return n == "javaw.exe" || n == "java.exe"
}

// IsMinecraftClient komut satırı bir Minecraft OYUN istemcisi mi? (TLauncher, resmi launcher, Prism vb.
// hepsi oyunu bu argümanlarla açar.) Launcher'ın kendisi (TLauncher da Java'dır) sayılmaz.
func IsMinecraftClient(cmdline string) bool {
	l := strings.ToLower(cmdline)
	if l == "" {
		return false
	}
	if strings.Contains(l, "--assetsdir") && (strings.Contains(l, "--gamedir") || strings.Contains(l, "--version") || strings.Contains(l, "--accesstoken")) {
		return true
	}
	for _, k := range []string{"net.minecraft.client.main.main", "net.fabricmc.loader.impl.launch.knot.knotclient",
		"net.fabricmc.loader.launch.knot.knotclient", "org.quiltmc.loader.impl.launch.knot.knotclient",
		"cpw.mods.bootstraplauncher.bootstraplauncher", "net.minecraft.launchwrapper.launch", "cpw.mods.modlauncher.launcher"} {
		if strings.Contains(l, k) {
			return true
		}
	}
	return false
}

// MinecraftGameDir Minecraft istemcisinin komut satırındaki --gameDir değeri ("" = yok).
func MinecraftGameDir(cmdline string) string {
	i := strings.Index(strings.ToLower(cmdline), "--gamedir")
	if i < 0 {
		return ""
	}
	rest := strings.TrimLeft(cmdline[i+len("--gamedir"):], " \t=")
	if strings.HasPrefix(rest, `"`) {
		rest = rest[1:]
		if j := strings.IndexByte(rest, '"'); j >= 0 {
			return strings.TrimRight(rest[:j], `\/`)
		}
		return ""
	}
	if j := strings.IndexAny(rest, " \t"); j >= 0 {
		rest = rest[:j]
	}
	return strings.TrimRight(rest, `\/`)
}

// Yama / çeviri kurulumları kayıt defterine kendi adlarıyla girer ("Fallout New Vegas Türkçe Yama 1.0") ve çoğu zaman
// oyunun klasörünü gösterir. Oyunun adı bunlardan temizlenir.
var (
	rePatchTail = regexp.MustCompile(`(?i)^(.{3,}?)[\s\-–—:(\[]+(?:türkçe|turkce|turkish|tr)?\s*(?:yaması|yamasi|yama|patch|çevirisi|cevirisi|çeviri|ceviri|translation|dil paketi|language pack|yerelleştirme|yerellestirme|localization)(?:[^\p{L}\p{N}].*)?$`)
	rePatchHead = regexp.MustCompile(`(?i)^(?:türkçe|turkce|turkish)?\s*(?:yama|çeviri|ceviri|patch|translation)\s*[\-–—:]\s*(.{3,})$`)
	reTrailTR   = regexp.MustCompile(`(?i)[\s\-–—]+(?:türkçe|turkce|turkish)$`)
	reTrailVer  = regexp.MustCompile(`(?i)[\s\-–—]+(?:v(?:er(?:sion)?)?\.?\s*)?\d+(?:\.\d+)+[a-z]?$|[\s\-–—]+v\d+$`)
)

// CleanGameName kayıt defterindeki program adından yama/çeviri ekini ve sondaki sürüm numarasını atar.
// Değiştirecek bir şey yoksa adı aynen döndürür.
func CleanGameName(name string) string {
	n := strings.TrimSpace(name)
	orig := n
	if m := rePatchHead.FindStringSubmatch(n); m != nil {
		n = m[1]
	}
	if m := rePatchTail.FindStringSubmatch(n); m != nil {
		n = m[1]
	}
	n = reTrailTR.ReplaceAllString(n, "")
	if n != orig { // sürüm numarasını sadece yama/çeviri adı temizlendiyse at (ör. "Half-Life 2" dokunulmaz)
		n = reTrailVer.ReplaceAllString(n, "")
	}
	n = strings.TrimSpace(strings.Trim(n, " -–—:([)]"))
	if len([]rune(n)) < 2 {
		return strings.TrimSpace(name)
	}
	return n
}

// IsPatchName ad bir yama/çeviri kurulumuna mı ait?
func IsPatchName(name string) bool { return CleanGameName(name) != strings.TrimSpace(name) }

// neverGameExe hiçbir zaman "oyun oynanıyor" sayılmayacak programlar: mağaza istemcileri, yardımcılar,
// çökme bildiricileri, güncelleyiciler, kaldırıcılar… Bir oyun klasörü yanlış/genel olsa bile bunlar
// oyunu "açık" göstermesin.
var neverGameExact = map[string]bool{
	"steam.exe": true, "steamwebhelper.exe": true, "steamservice.exe": true, "steamerrorreporter.exe": true,
	"steamerrorreporter64.exe": true, "gameoverlayui.exe": true, "gameoverlayui64.exe": true,
	"epicgameslauncher.exe": true, "epicwebhelper.exe": true, "eadesktop.exe": true, "eabackgroundservice.exe": true,
	"eaconnect_microsoft.exe": true, "origin.exe": true, "originwebhelperservice.exe": true, "galaxyclient.exe": true,
	"galaxyclient helper.exe": true, "galaxycommunication.exe": true, "gogalaxynotifications.exe": true,
	"ubisoftconnect.exe": true, "upc.exe": true, "uplaywebcore.exe": true, "ubisoftgamelauncher.exe": true,
	"battle.net.exe": true, "agent.exe": true, "riotclientservices.exe": true, "riotclientux.exe": true,
	"riotclientuxrender.exe": true, "riotclientcrashhandler.exe": true, "vgc.exe": true, "vgtray.exe": true,
	"msedgewebview2.exe": true, "msedge.exe": true, "cefsharp.browsersubprocess.exe": true,
	"discord.exe": true, "obs64.exe": true, "nvcontainer.exe": true, "nvidia share.exe": true,
	"tlauncher.exe": true, "minecraftlauncher.exe": true, "saveharbor.exe": true,
	"explorer.exe": true, "cmd.exe": true, "conhost.exe": true, "powershell.exe": true,
}

var reNeverGame = regexp.MustCompile(`(?i)(crash|reporter|errorreport|bugsplat|updater|update|uninst|unins\d*|redist|vcredist|dxsetup|directx|dotnet|setup|install|helper|service|overlay|anticheat|easyanticheat|beservice|battleye|launcherpatcher|webhelper|cefprocess|subprocess|notifier|^tray|[_.-]tray$|trayicon)`)

// NeverGameProcess exe adı (yol ya da sadece ad) asla oyun sayılmayacak bir program mı?
func NeverGameProcess(exe string) bool {
	n := strings.ToLower(exe)
	if i := strings.LastIndexAny(n, `\/`); i >= 0 {
		n = n[i+1:]
	}
	if neverGameExact[n] {
		return true
	}
	return reNeverGame.MatchString(strings.TrimSuffix(n, ".exe"))
}
