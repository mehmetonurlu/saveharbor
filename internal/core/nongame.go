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

// nongame.go (1.0.1): "asla oyun değil" listesi tek yerde. Eskiden detect.go (nonGameWords),
// gamepath.go (neverGameExact) ve stores.go (steamTools) içinde dağınıktı.
//
// Bu liste dört yerde kullanılır:
//   1. Tarama: kütüphaneye eklenmez (Steam, Xbox, kayıt defteri, klasör).
//   2. Süreç izleme: bu exe'ler hiçbir oyunu "açık" göstermez.
//   3. Yayın: arkadaşlara "oynuyor" diye gönderilmez.
//   4. Alıcı: eski sürümdeki arkadaştan gelen bu adlar "oynuyor" bildirimi olmaz.
//
// Kullanıcının kendi kararı (elle ekleme, "Geri getir") listeden önce gelir; o kontrol uygulamada yapılır.
//
// Eşleştirme türleri, güvenliden riskliye: exe adı (tam) > Steam appid > Xbox paket adı > yayıncı (oyun izi
// zayıfsa) > görünen ad (kelime olarak). Ad listesine bir oyunun adında geçebilecek tek kelime konmaz
// ("Driver: San Francisco", "Brave" gibi): öyleyse nonGameExact'e tam ad olarak, ya da ardından sürüm
// numarası gelebiliyorsa nonGameLead'e yazılır.

// nonGameWords görünen adda kelime olarak geçerse oyun değildir.
var nonGameWords = []string{
	// Mağaza istemcileri, oyun motorları, yapım araçları
	"unity hub", "unity editor", "unreal engine", "epic games launcher", "gog galaxy", "ubisoft connect",
	"riot client", "godot engine", "rpg maker", "gamemaker", "playnite", "ludusavi", "steam mover",
	"mod organizer", "curseforge", "overwolf", "saveharbor",
	// Microsoft sistem ve ofis yazılımları (Microsoft'un oyunları burada değil: Flight Simulator, Solitaire…)
	"microsoft edge", "webview2", "microsoft visual", "microsoft .net", "microsoft office", "microsoft 365",
	"office 16 click-to-run", "microsoft teams", "microsoft onedrive", "onedrive", "microsoft gameinput",
	"gameinput", "gaming services", "xbox game bar", "xbox console companion",
	"update health tools", "microsoft powertoys", "powertoys", "pc health check", "windows sdk",
	"windows app runtime", "windows terminal", "microsoft sql", "sql server", "microsoft azure", "power bi",
	"microsoft defender", "microsoft store", "microsoft to do", "microsoft whiteboard", "clipchamp",
	"microsoft copilot", "skype", "microsoft intune",
	// Bileşenler, sürücüler, donanım yazılımları
	"redistributable", "directx", "runtime", "driver package", "audio driver", "graphics driver", "display driver",
	"usb driver", "chipset driver", "printer driver", "realtek", "intel(r)", "synaptics", "nvidia", "geforce",
	"amd software", "amd chipset", "msi afterburner", "rivatuner", "msi center", "dragon center", "steelseries",
	"logitech g hub", "razer synapse", "razer cortex", "corsair icue", "armoury crate", "nzxt cam", "signalrgb",
	"openrgb", "hwinfo", "cpu-z", "gpu-z", "hwmonitor", "3dmark", "furmark", "cinebench", "unigine",
	// Oyun olmayan Steam/VR uygulamaları
	"wallpaper engine", "lossless scaling", "soundpad", "voicemod", "fpsvr", "ovr toolkit", "steamvr",
	"virtual desktop streamer",
	// Tarayıcılar, iletişim
	"google chrome", "mozilla firefox", "opera gx", "opera stable", "discord", "slack", "whatsapp",
	"telegram", "zoom workplace", "teamspeak", "notion",
	// Medya, yayın, kayıt
	"spotify", "vlc media", "itunes", "k-lite", "potplayer", "foobar2000", "obs studio",
	"streamlabs", "nvidia broadcast", "medal.tv",
	// Geliştirici araçları
	"visual studio", "python", "java(tm)", "java se", "node.js", "github desktop", "jetbrains", "intellij",
	"pycharm", "android studio", "docker desktop", "notepad++", "sublime text",
	// Ofis, PDF, sıkıştırma, indirme, uzak masaüstü
	"libreoffice", "openoffice", "wps office", "onlyoffice", "foxit", "acrobat reader", "winrar", "7-zip",
	"qbittorrent", "utorrent", "bittorrent", "internet download manager", "hızlı indir", "anydesk",
	"teamviewer", "rustdesk",
	// Güvenlik, bulut eşitleme
	"kaspersky", "avast free antivirus", "avast premium security", "avast one", "avast secure browser",
	"avast cleanup", "bitdefender", "malwarebytes", "mcafee", "norton security", "norton 360",
	"eset security", "google drive", "dropbox", "icloud", "megasync",
}

// nonGameExact sadece tam bu adla eşleşir (bir oyun adının parçası olabildikleri için).
var nonGameExact = map[string]bool{
	"steam": true, "origin": true, "ea app": true, "ea desktop": true, "battle.net": true, "uplay": true,
	"xbox": true, "riot vanguard": true, "ea": true, "gog galaxy 2.0": true, "brave": true, "opera": true,
	"zoom": true, "medal": true, "git": true, "avg antivirus": true, "eset": true, "yandex": true,
	"fan control": true, "outplayed": true, "game bar": true,
}

// nonGameLead sözlükte de geçen program adları ("Copilot", "Audacity", "Parsec"…): ancak ad tam buysa ya da
// ardından yalnızca sürüm/mimari geliyorsa ("Audacity 3.4.2", "Postman x86_64 11.2.0", "Vivaldi (64-bit)")
// eşleşir. "Copilot Sim", "Audacity Island" gibi oyun adları eşleşmez (1.0.1).
var nonGameLead = []string{"copilot", "parsec", "vivaldi", "audacity", "postman"}

var trademarks = strings.NewReplacer("(r)", " ", "®", " ", "(tm)", " ", "™", " ")

// leadWithVersion l tam olarak w mi, ya da "w <sürüm>" biçiminde mi?
func leadWithVersion(l, w string) bool {
	if l == w {
		return true
	}
	if !strings.HasPrefix(l, w+" ") {
		return false
	}
	next := strings.Fields(l[len(w):])
	if len(next) == 0 {
		return true
	}
	t := next[0]
	switch {
	case t[0] >= '0' && t[0] <= '9', t[0] == '(':
		return true
	case t == "x64" || t == "x86" || t == "x86_64" || t == "arm64":
		return true
	case len(t) > 1 && t[0] == 'v' && t[1] >= '0' && t[1] <= '9':
		return true
	}
	return false
}

// NonGameName görünen ad oyun olmayan bilinen bir programı mı gösteriyor?
func NonGameName(name string) bool {
	l := strings.ToLower(strings.TrimSpace(name))
	if l == "" {
		return false
	}
	if nonGameExact[l] {
		return true
	}
	bare := strings.Join(strings.Fields(trademarks.Replace(l)), " ") // "Audacity(R) 3.4.2" → "audacity 3.4.2"
	for _, w := range nonGameLead {
		if leadWithVersion(bare, w) {
			return true
		}
	}
	for _, w := range nonGameWords {
		if containsWordFold(l, w) {
			return true
		}
	}
	return false
}

// nonGamePublishers kayıt defterindeki "Publisher" alanında kelime olarak geçerse program büyük ihtimalle
// oyun değildir. Microsoft'un da oyunları olduğu için tek başına yetmez: NonGamePublisher'a bakın.
var nonGamePublishers = []string{
	"microsoft corporation", "microsoft", "nvidia corporation", "advanced micro devices", "intel corporation",
	"realtek", "logitech", "razer inc", "corsair", "steelseries", "asustek", "micro-star", "nzxt",
	"google llc", "google inc", "mozilla", "oracle", "python software foundation", "discord inc", "spotify ab",
	"zoom video", "dropbox", "teamviewer", "anydesk", "malwarebytes", "kaspersky", "avast", "eset",
	"bitdefender", "jetbrains", "github", "docker", "videolan", "win.rar", "igor pavlov", "obs project",
	"overwolf", "wallpaper engine team",
}

// NonGamePublisher yayıncı oyun dışı yazılım üreticisi mi? Tarama bunu, klasörde güçlü bir oyun izi
// yoksa kullanır: eski kutulu Microsoft oyunları (Age of Empires, Halo PC) böylece yine bulunur.
func NonGamePublisher(pub string) bool {
	l := strings.ToLower(strings.TrimSpace(pub))
	if l == "" || containsWordFold(l, "studios") || containsWordFold(l, "game studios") || containsWordFold(l, "games") {
		return false // Microsoft Studios, Microsoft Game Studios, Xbox Game Studios… oyun yayıncılarıdır
	}
	for _, w := range nonGamePublishers {
		if containsWordFold(l, w) {
			return true
		}
	}
	return false
}

// nonGameSteamApps Steam'de "oyun" gibi kurulan ama oyun olmayan uygulamalar (appid).
var nonGameSteamApps = map[string]bool{
	"228980": true, "250820": true, "1070560": true, "1391110": true, "1628350": true, "1493710": true,
	"2180100": true, "1826330": true, "961940": true, // eski liste: redist, SteamVR, Linux runtime'ları…
	"431960":  true, // Wallpaper Engine
	"993090":  true, // Lossless Scaling
	"629520":  true, // Soundpad
	"1905180": true, // OBS Studio
	"223850":  true, // 3DMark
	"365670":  true, // Blender
}

// NonGameSteamApp Steam appid'i oyun olmayan bir uygulamanın mı?
func NonGameSteamApp(appid string) bool { return nonGameSteamApps[strings.TrimSpace(appid)] }

// nonGameXboxPrefixes oyun olarak işaretli görünebilen Microsoft Store sistem paketleri (paket aile adının
// "_" öncesi, küçük harf).
var nonGameXboxPrefixes = []string{
	"microsoft.gamingapp", "microsoft.xboxapp", "microsoft.xboxgamingoverlay", "microsoft.gamingservices",
	"microsoft.xboxidentityprovider", "microsoft.xbox.tcui", "microsoft.xboxspeechtotextoverlay",
	"microsoft.xboxgamecallableui", "microsoft.windowsstore", "microsoft.microsoftedge", "microsoft.gameinput",
}

// NonGameXboxPackage paket aile adı (PFN) bir Xbox/Windows sistem uygulamasının mı?
func NonGameXboxPackage(pfn string) bool {
	n := strings.ToLower(strings.TrimSpace(pfn))
	if i := strings.IndexByte(n, '_'); i >= 0 {
		n = n[:i]
	}
	for _, p := range nonGameXboxPrefixes {
		if n == p || strings.HasPrefix(n, p+".") {
			return true
		}
	}
	return false
}

// neverGameExact hiçbir zaman "oyun oynanıyor" sayılmayacak programlar: mağaza istemcileri, yardımcılar,
// arka planda hep açık duran uygulamalar… Bir oyun klasörü yanlış/genel olsa bile bunlar oyunu "açık"
// göstermesin.
var neverGameExact = map[string]bool{
	// Mağaza istemcileri ve yardımcıları
	"steam.exe": true, "steamwebhelper.exe": true, "steamservice.exe": true, "steamerrorreporter.exe": true,
	"steamerrorreporter64.exe": true, "gameoverlayui.exe": true, "gameoverlayui64.exe": true,
	"epicgameslauncher.exe": true, "epicwebhelper.exe": true, "eadesktop.exe": true, "eabackgroundservice.exe": true,
	"eaconnect_microsoft.exe": true, "origin.exe": true, "originwebhelperservice.exe": true, "galaxyclient.exe": true,
	"galaxyclient helper.exe": true, "galaxycommunication.exe": true, "gogalaxynotifications.exe": true,
	"ubisoftconnect.exe": true, "upc.exe": true, "uplaywebcore.exe": true, "ubisoftgamelauncher.exe": true,
	"battle.net.exe": true, "agent.exe": true, "riotclientservices.exe": true, "riotclientux.exe": true,
	"riotclientuxrender.exe": true, "riotclientcrashhandler.exe": true, "vgc.exe": true, "vgtray.exe": true,
	"tlauncher.exe": true, "minecraftlauncher.exe": true,
	// Minecraft launcher'ları (1.1.1): oyunu açan program, oyunun kendisi değil. Oyun Java ile ayrı açılır.
	"minecraft.exe": true, "minecraftlauncher.windows.exe": true, "sklauncher.exe": true, "prismlauncher.exe": true,
	"multimc.exe": true, "atlauncher.exe": true, "modrinth app.exe": true, "modrinthapp.exe": true, "gdlauncher.exe": true,
	"gdlauncher carbon.exe": true, "lunar client.exe": true, "badlion client.exe": true, "feather launcher.exe": true,
	"polymc.exe": true, "ftb app.exe": true, "technic launcher.exe": true, "tlauncher legacy.exe": true, "saveharbor.exe": true, "overwolf.exe": true,
	"curseforge.exe": true, "playnite.desktopapp.exe": true, "playnite.fullscreenapp.exe": true,
	// Microsoft / Xbox / Windows
	"msedgewebview2.exe": true, "msedge.exe": true, "explorer.exe": true, "cmd.exe": true, "conhost.exe": true,
	"powershell.exe": true, "pwsh.exe": true, "onedrive.exe": true, "teams.exe": true, "ms-teams.exe": true,
	"outlook.exe": true, "olk.exe": true, "winword.exe": true, "excel.exe": true, "powerpnt.exe": true,
	"onenote.exe": true, "officeclicktorun.exe": true, "gameinputsvc.exe": true, "gamingservices.exe": true,
	"gamingservicesnet.exe": true, "xboxpcapp.exe": true, "xboxappservices.exe": true, "xboxpcappft.exe": true,
	"gamebar.exe": true, "gamebarftserver.exe": true, "xboxgamebarwidgets.exe": true, "gamebarpresencewriter.exe": true,
	"powertoys.exe": true, "copilot.exe": true, "windowsterminal.exe": true,
	// Tarayıcılar, iletişim
	"chrome.exe": true, "firefox.exe": true, "brave.exe": true, "opera.exe": true, "vivaldi.exe": true,
	"discord.exe": true, "slack.exe": true, "zoom.exe": true, "whatsapp.exe": true, "telegram.exe": true,
	"ts3client_win64.exe": true, "teamspeak.exe": true, "skype.exe": true, "notion.exe": true,
	// Medya, yayın, kayıt
	"spotify.exe": true, "vlc.exe": true, "obs64.exe": true, "obs32.exe": true, "streamlabs obs.exe": true,
	"medal.exe": true, "nvidia broadcast.exe": true, "voicemod.exe": true, "soundpad.exe": true,
	// Donanım yazılımları, ekran/performans araçları
	"nvcontainer.exe": true, "nvidia share.exe": true, "nvidia app.exe": true, "radeonsoftware.exe": true,
	"amdrsserv.exe": true, "lghub.exe": true, "lghub_agent.exe": true, "icue.exe": true, "steelseriesgg.exe": true,
	"steelseriesengine.exe": true, "razer synapse 3.exe": true, "razercortex.exe": true, "armourycrate.exe": true,
	"msiafterburner.exe": true, "rtss.exe": true, "hwinfo64.exe": true, "signalrgb.exe": true, "openrgb.exe": true,
	"wallpaper32.exe": true, "wallpaper64.exe": true, "webwallpaper32.exe": true, "losslessscaling.exe": true,
	"vrserver.exe": true, "vrmonitor.exe": true, "vrdashboard.exe": true, "vrcompositor.exe": true,
	// Geliştirici araçları, bulut, uzak masaüstü
	"code.exe": true, "devenv.exe": true, "googledrivefs.exe": true, "dropbox.exe": true, "anydesk.exe": true,
	"teamviewer.exe": true, "parsecd.exe": true, "qbittorrent.exe": true, "idman.exe": true,
}

var reNeverGame = regexp.MustCompile(`(?i)(crash|reporter|errorreport|bugsplat|updater|update|uninst|unins\d*|redist|vcredist|dxsetup|directx|dotnet|setup|install|helper|service|svc$|overlay|anticheat|easyanticheat|beservice|battleye|launcherpatcher|webhelper|cefprocess|subprocess|notifier|^tray|[_.-]tray$|trayicon)`)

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
