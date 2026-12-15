# SaveHarbor kod haritası (Claude için)

Önce burayı oku, sonra yalnızca işle ilgili dosyaları aç. Güncel sürüm: 1.2.0 (bkz. "Sürüm numarası").
Satır sayıları yaklaşıktır; dosya adlarını `grep -n "^func "` ile doğrula.

## 1. Genel bakış
- Windows masaüstü uygulaması (Go): oyun kütüphanesi + oyun kayıtlarını (save) Google Drive'a yedekleme, arkadaş/sohbet/profil (Firebase), "Birlikte Oyna" (sanal LAN, WireGuard).
- Ana program: `cmd/saveharbor` (modül adı `saveharbor`). Arayüz: WebView2 penceresi (`third_party/go-webview2`) içinde yerel HTTP sunucusu (`server.go`, `//go:embed web`) üzerinden çalışan HTML/JS (`cmd/saveharbor/web/`). Go tarafı `/api/...` uçlarını sunar; web tarafı `app.js` + `social.js` + `coop.js`.
- Tepsi, bildirim, kayıt defteri, süreç listesi vb. `internal/winx` (sadece Windows, `_windows.go`).
- Derleme: `build.bat` (Windows) / `build.sh` (Linux->Windows çapraz); çıktı `dist/SaveHarbor-Setup.exe` + imzasız güncelleme paketi. `run-dev.bat` konsollu geliştirme çalıştırması.
- Test: `go test ./...` (CI: `go test ./internal/...`; ana paket Windows'a bağlı, linux'ta `GOOS=windows go vet` ile denetlenir). Arayüz önizleme: `python tools/ui_preview.py 47900 [warn|full|manual|empty|ask]` (sahte veriyle tarayıcıda).
- Yayın: `.github/workflows/release.yml` (tag `vX.Y.Z` veya elle çalıştırma) GitHub'da derler, taslak Release oluşturur; güncelleme imzası (.zip.sig) CI'da YAPILMAZ.
- Dil: İngilizce + Türkçe (`internal/i18n/tr.go` Go tarafı, `web/i18n-tr.js` + `web/i18n.js` arayüz). Kod yorumları çoğunlukla Türkçe.

## 2. Dizin yapısı
| Dizin | Sorumluluk |
|---|---|
| `cmd/saveharbor` | Ana program (kütüphane, yedek, Drive, sosyal, güncelleme, UI sunucusu) |
| `cmd/saveharbor/web` | Arayüz: index.html, app.js, social.js, coop.js, theme.js, app.css, theme-harbor.css, i18n*.js |
| `cmd/saveharbor-net` | Yönetici izinli Windows servisi (Birlikte Oyna ağı); named pipe ile ana programla konuşur, kendi kendini günceller |
| `cmd/setup` | Kurulum sihirbazı (`setup.html` + `main.go`); `payload.zip` (gitignore) içine SaveHarbor.exe/net.exe/wintun.dll gömer |
| `cmd/mkpayload` | dist/payload -> `cmd/setup/payload.zip` üretir |
| `cmd/signupdate` | Güncelleme paketini (`*-Guncelleme.zip`) üretir; Ed25519 imzalar (özel anahtar sadece Mehmet'te) |
| `cmd/secretcheck` | dist çıktısında sızmış gizli anahtar/dosya var mı denetler |
| `cmd/relay` | Birlikte Oyna röle sunucusu (UDP) ana programı; mantık `internal/relaysrv` |
| `internal/core` | Platformdan bağımsız çekirdek: yedek zip, manifest (Ludusavi), yol açma, çakışma, limit/sabitleme, NBT, LAN bilgisi |
| `internal/gdrive` | Google Drive istemcisi + OAuth (REST, kütüphanesiz) |
| `internal/social` | Firebase RTDB/Auth istemcisi: profil, arkadaş, sohbet, grup, spam, coop daveti |
| `internal/coop` | Birlikte Oyna oturum yöneticisi (davet, kabul, ağ kurulumu) |
| `internal/netsvc` | `saveharbor-net` servis mantığı (host, oturum, eş yönetimi) |
| `internal/netproto` | Ana program <-> servis pipe protokolü (Request/Response) |
| `internal/p2p` | NAT geçişi: STUN, UDP hole punching, UPnP/NAT-PMP, röle istemcisi |
| `internal/vnet` | WireGuard sanal ağ motoru (anahtar, IP, eş) |
| `internal/lanfwd` | LAN broadcast/multicast paketlerini tünele taşır |
| `internal/vip` | UID -> sanal IP (10.77.x.x) |
| `internal/relaysrv` | Röle sunucusu + Firebase token/ticket doğrulama |
| `internal/steammeta` | Steam mağaza verisi (kapak, açıklama, tür) |
| `internal/update` | GitHub Releases'ten güncelleme: sürüm karşılaştırma, indirme, Ed25519 doğrulama, takas |
| `internal/i18n` | Çeviri (`T`, `Tf`, `Detect`) |
| `internal/winx` | Windows API: pencere, tepsi, popup, sayfa/dosya seçici, kayıt defteri, süreç, ekran görüntüsü, kısayol |
| `third_party/` | Yerel kopya bağımlılıklar (webview2, wintun, wireguard, crypto, net, sys) — dokunma |
| `firebase/database.rules.json` | Firebase RTDB güvenlik kuralları (spam bekleme dahil) |
| `tools/` | `ui_preview.py` (arayüz önizleme sunucusu), `make_assets.py` (ikon/manifest/rsrc üretir) |
| `docs/` | CHANGELOG, FEATURES, DEVELOPMENT, CODE_SIGNING, `release-notes/vX.Y.Z.md`, img |
| kökte | `index.html`, `site.js`, `style.css`, `gizlilik.html`, `kosullar.html` = GitHub Pages sitesi; `assets/` ikonlar+wintun.dll |

## 3. Dosya tabloları

### cmd/saveharbor (paket main)
| Dosya | Ne yapar | Anahtar isimler |
|---|---|---|
| app.go | Ana durum ve veri modeli, `data.json` yükle/kaydet, `AppVersion` | `App`, `Settings`, `Game`, `WorldState`, `CloudConflict`, `newApp`, `loadData`, `save`, `touch`, `googleCreds` |
| main.go | Giriş: tek örnek, pencere/tepsi, açılış modları, çıkış | `main`, `show/hide`, `openGame`, `trayMenu`, `relaunch`, `quit` |
| server.go | Yerel HTTP sunucusu, tüm `/api/...` kayıtları (`handler()`), kimlik denetimi | `handler`, `hState`, `hAddGame`, `hFoundAdd`, `hLibraryMode`, `hGame`, `hBackup`, `hCloud`, `hCloudCompare`, `hRestore`, `embeddedGoogle` |
| detect.go | Oyun tarama: klasör/exe puanlama, GOG/uninstall kayıt defteri | `gameScore`, `analyzeDir`, `inspectDir`, `pickExe`, `folderCandidates`, `defaultLibraryFolders`, `newGameFrom`, `buildExclusions` |
| stores.go | Mağaza kütüphaneleri: Steam/Epic/Ubisoft/Xbox/Minecraft, Steam süre içe aktarma, oyun başlatma | `steamGames`, `epicGames`, `ubisoftGames`, `xboxGames`, `minecraftGames`, `minecraftLauncher`, `launchGame`, `importSteamPlaytime` |
| library.go | Kütüphane modu (otomatik / "ben oluşturacağım"), raf (`shelved`) | `setLibraryMode`, `initLibraryMode`, `unshelveAllLocked`, `shelvedFoundLocked`, `keepOnReset` |
| monitor.go | 3 sn'de bir süreç taraması: oynanıyor tespiti, süre sayma, Minecraft (komut satırı/pencere başlığı), bekleyen yükleme yeniden deneme | `monitorLoop`, `retryLoop`, `retryPending`, `hNotPlaying`, `minecraftSeen` |
| watch.go | Oyun açıkken kayıt klasörü izleme (ReadDirectoryChangesW), canlı yedek | `startWatch`, `watchFire`, `liveBackup`, `endSession`, `lastPrint` |
| saves.go | Yedek alma, yerel/Drive yedek listesi, yükleme, geri yükleme, sürüm-öncesi güvenlik kopyası, oturum yedeği döndürme | `backupGame`, `backupGameOnly`, `collect`, `localBackups`, `uploadPending`, `cloudBackups`, `safetyCopy`, `restoreZip`, `restoreCloud`, `restoreLocal`, `launch`, `cloudCheck`, `cloudCompare`, `playCheck`, `gameFolder`, `driveRoot` |
| emulators.go | Emülatör oyunları (1.3): aday üretme, kart, yenileme, `gamePresent`, oynanıyor eşlemesi (pencere başlığı), emülatör kapanınca kısa tarama | `emuCandidates`, `emuEnv`, `emuCandidate`, `newEmuGame`, `refreshEmuLocked`, `gamePresent`, `emuRefresh`, `emuMatch`, `emuWatch`, `rememberEmuExeLocked` |
| mcinstances.go | Minecraft instance'ları (1.2): tarama adayı, oynanıyor eşlemesi, öğrenilen yerler, 1.1.1 geçişi, `addMinecraft` | `mcInstanceCandidates`, `mcCandidate`, `mcLauncherExe`, `mcGameDirFromRoot`, `rememberMCLocked`, `migrateMCLocked`, `plainMCLocked`, `addMinecraft`, `defaultMCDir` |
| worlds.go | Minecraft dünya bazlı yedek, sürüm/dünya Drive klasörleri, limit/sabit durumu | `mcWorlds`, `mcSavesDir`, `backupWorlds`, `collectWorld`, `keepLimit`, `defaultKeep`, `limitState`, `limitInfo`, `subFolder`, `worldFolder`, `pinCount`, `isPinned` |
| pins.go | Yedek sabitleme (`shPin`), limit uygulama, dışa aktarma | `hPin`, `applyLimit`, `hExport`, `validBackupName` |
| deletebackup.go | Yedek silme (PC / Drive / ikisi) (1.1.1) | `hDeleteBackup`, `deleteWhere` |
| conflict.go | Drive'daki yeni kayıt başka PC'den mi? çakışma denetimi | `findConflict`, `findConflictIn`, `setConflict`, `hConflict` |
| shots.go | Yedek ekran görüntüleri (`<yedek>.zip.jpg`) | `maybeShots`, `captureInto`, `shotFor`, `removeBackupFile` |
| mods.go | Mod klasörleri, aç/kapat, zip/7z/rar kurulum | `modsView`, `toggleMod`, `installMods`, `extractZipMod` |
| meta.go | Kapak/arka plan/bilgi (Steam + çevrimdışı), Ludusavi manifest güncelleme | `queueMeta`, `metaWorker`, `fetchOnline`, `matchManifest`, `updateManifest`, `setCustomImage` |
| pathview.go | Kayıt kuralı yollarını arayüz için açma/daraltma | `contractRule`, `expandForView`, `globView` |
| social.go | Arkadaş/sohbet/profil katmanı köprüsü, bildirimler, `/api/social` | `initSocial`, `startSocial`, `playStatus`, `onSocialNotice`, `hSocial`, `showcaseGames`, `embeddedFirebase` |
| profile.go | Google profil senkronu, avatar | `syncProfile`, `profileView`, `hAvatar` |
| coop_app.go | Birlikte Oyna: ana program tarafı, LAN bilgisi, servis güncelleme | `initCoop`, `coopLoop`, `coopAccept`, `lanFor`, `refreshLanList`, `checkPCGW`, `netUpdateMaybe`; gömülü `lan-oyunlar.json` |
| netclient.go | `saveharbor-net` servisine pipe istemcisi, kur/kaldır | `netClient.Call`, `installNet`, `uninstallNet`, `serviceInstalled` |
| updater.go | Kendini güncelleme: kontrol, indirme, imza doğrulama, takas, geri alma | `checkUpdate`, `downloadUpdate`, `fetchVerified`, `runUpdate`, `waitBoot`, `markBad`, `updateLoop` |
| update_key.go | Genel anahtarı `update.PublicKeys`'ten alır | — |
| portable.go | Kurulu/taşınabilir/arşivden açılış ayrımı | `launchKind`, `inArchive` |
| theme.go | Klasik/Harbor tema, renk paleti, native renkler, kısayol ikonları | `Palette`, `cleanPalette`, `applyThemeUI`, `applyThemeNative`, `syncThemeShortcuts` |
| diag.go | Log, çökme raporu, sorun bildirme, Sentry | `initDiag`, `buildReport`, `hReport`, `redact`, `sendSentry` |
| Diğer | `lan-oyunlar.json` (gömülü LAN listesi), `sentry.json`, `*.example.json`, `rsrc_windows_amd64.syso` | |

### internal/core
| Dosya | Ne yapar | Anahtar |
|---|---|---|
| backup.go | Zip yazma + CRC okuma doğrulama, hash, meta | `Collect`, `WriteZip`, `Hash`, `Meta`, `FileItem`, `Newest` |
| manifest.go | Ludusavi/PCGamingWiki manifest YAML ayrıştırma, oyun eşleştirme | `Index`, `Entry`, `Rule` |
| paths.go | Kayıt yolu değişkenleri, glob, portable<->zip yol | `Vars`, `Expand`, `Glob`, `Contract`, `PortableToZip` |
| gamepath.go | Oyun klasörü/Java/Minecraft tespiti | `IsMinecraftClient`, `IsMinecraftWindowTitle`, `MinecraftGameDir` (--gameDir), `IsJavaExe`, `GenericGameDir`, `CleanGameName` |
| mcinstance.go | Launcher instance'ları (1.2): Prism/MultiMC/CurseForge/Modrinth/ATLauncher/GDLauncher okuma, natives yolundan instance, exe/argüman | `MCInstance`, `ScanMCInstances`, `ReadMCInstance`, `MCInstanceAt`, `MCKnownRoots`, `PrismInstanceDir`, `MinecraftNativesRoot`, `MinecraftEntryPoint`, `MCLauncherExes`, `MCLaunchArgs` |
| emulators.go | Emülatör kayıtları (1.3): 20 emülatörün listesi, kayıt klasörü tarayıcıları (Switch ailesi, Ryujinx, RPCS3, PPSSPP, Vita3K, shadPS4, Cemu, 3DS, Xenia, Dolphin, RetroArch, DuckStation, mGBA, melonDS, Project64, PCSX2, xemu), PARAM.SFO/GCI/Wii banner okuma, başlık eşleme | `Emulators`, `EmulatorForExe`, `EmuGame`, `EmuEnv`, `ScanEmulators`, `KnownEmuExes`, `ReadSFO`, `RomTitle`, `EmuTitleMatch`, `SwitchSystemTitle` |
| nbt.go | Minecraft `level.dat` okuma (dünya adı, sürüm, seed) | `ReadLevelDat`, `ParseLevelDat`, `WorldInfo` |
| keep.go | Yedek sınırı, budama, sabitli sayımı, adlandırma, slot anahtarı | `LimitStatus`, `PruneList`, `BackupName`, `SlotKey`, `VersionFolder`, `PropValue`, `SafeName` |
| conflict.go | Çakışma kararı | `SyncState`, `CloudState`, `CloudConflict` |
| restoreguard.go | Geri yüklemede izinli yol/kayıt anahtarı koruması | `PathAllowed`, `RegFileAllowed` |
| watch.go | İzlenecek klasörler, hızlı parmak izi | `WatchTargets`, `Relevant`, `QuickPrint` |
| nongame.go | Oyun olmayan program listesi (Adobe vb.), launcher'lar | `NonGameName`, `NonGamePublisher`, `NeverGameProcess` |
| creative.go | Yaratıcı yazılım exe/klasör tanıma | `CreativeApp`, `CreativeExe`, `CreativeDir` |
| lan.go | Oyunun LAN desteği (liste + PCGW) | `ParseLanList`, `ParsePCGW`, `ResolveLan`, `LanInfo` |
| vdf.go | Steam VDF ayrıştırıcı | `ParseVDF`, `VDF` |

### Diğer internal paketleri
| Dosya | Ne yapar | Anahtar |
|---|---|---|
| gdrive/gdrive.go | OAuth + Drive REST: klasör bul/oluştur (appProperties), yükle/indir, MD5, çöp | `Client`, `File`, `Token`, `FindFolder`, `SetProps`, `FileMD5` |
| social/client.go | Firebase REST istemcisi, `Config` | `Config`, `Client`, `ServerNow` |
| social/service.go | Arkadaş/sohbet/grup/durum servisi (en büyük dosya) | `Service`, `Profile`, `Notice`, `Friend`, `Message`, `GroupInfo` |
| social/profile.go | Genel profil, bio (100 krk), vitrin (6 oyun) | `PublicProfile`, `ShowItem`, `CleanBio` |
| social/spam.go | Mesaj hız sınırı / artan bekleme | `spamState`, `MutedError`, `allowSend` |
| social/coop.go | Birlikte Oyna davet mesajları | `Offer`, `CoopMsg`, `CoopInbox` |
| social/tree.go | RTDB ağaç önbelleği | `Tree` |
| coop/coop.go | Oturum yöneticisi | `Manager`, `Session`, `Game`, `Social`, `Net` |
| netsvc/host.go | Servis çekirdeği: oturum, eş, platform arayüzü | `Host`, `Platform`, `Start` |
| netproto/proto.go | Pipe protokolü | `Request`, `Response`, `Codec` |
| p2p/{gather,stun,punch,portmap,relayclient,relayseal,mux}.go | Aday toplama, STUN, delik açma, UPnP/NAT-PMP, röle, mux | `Gather`, `Punch`, `NewPortMapper`, `StunRequest` |
| vnet/engine.go | WireGuard motoru | `Engine`, `PeerSpec`, `GenerateKey` |
| lanfwd/{packet,wrap}.go | LAN paketi yönlendirme | `TunWrap`, `Blocked`, `IsFanout` |
| relaysrv/{server,token}.go | Röle + Firebase token doğrulama | `Server`, `FirebaseVerifier`, `MakeTicket` |
| steammeta/steammeta.go | Steam mağaza arama/detay/görsel | `Search`, `AppDetails`, `DownloadFirst` |
| update/update.go | Sürüm ayrıştırma/karşılaştırma, `[acil]` notu | `ParseVersion`, `Compare`, `ParseNotes`, `AssetName` |
| update/github.go | GitHub Releases API | `Source`, `LatestTag`, `Fetch`, `Release` |
| update/sign.go | Ed25519 imza/doğrulama | `Sign`, `Verify`, `ParsePublicKeys`, `FileSHA256` |
| update/keys.go | Gömülü GENEL anahtarlar | `PublicKeys` |
| update/apply.go, install.go | Zip açma, exe takası, taşınabilir tespiti, kurulum URL | `Extract`, `Swap`, `LaunchKind`, `InstallerURL` |
| i18n/{i18n,tr}.go | Çeviri tablosu (tr.go) | `T`, `Tf`, `Set`, `Detect` |
| vip/vip.go | UID -> IP | `ForUID` |
| winx/*_windows.go | Windows API sarmalayıcıları | `ListProcesses`, `ProcessCommandLine`, `WindowTitles`, `NewTray`, `ShowPopup`, `WatchDir`, `PickFolder`, `CaptureWindow`, `RegString`, `RunPS`, `RegisterOverlayHotkey` |

### Diğer cmd'ler
`cmd/setup/main.go` (kurulum, `saveLibraryMode`, `saveLanguage`, `currentLibrary`) + `net.go` (servis kurulumu); `cmd/saveharbor-net/` (`main_windows.go`, `install_windows.go`, `selfupdate_windows.go`, `pipe_windows.go`, `platform_windows.go`); `cmd/signupdate/main.go`; `cmd/secretcheck/main.go`; `cmd/mkpayload/main.go`; `cmd/relay/main.go`.

## 4. Şu iş için şuraya bak
- **Oyun tarama / kütüphane**: `detect.go` (puanlama, klasör), `stores.go` (mağazalar), `core/nongame.go` (oyun olmayanlar), `library.go` (otomatik/manuel mod, raf), `server.go` (`hAddGame`, `hFoundAdd`, `hLibraryMode`), `web/app.js` (Oyun ekle sayfası).
- **Minecraft**: tespit `core/gamepath.go` (`MinecraftGameDir`, `IsMinecraftWindowTitle`), `monitor.go` (komut satırı/pencere başlığı, `mcTries`, `mcPlain`), `mcinstances.go:addMinecraft`, `stores.go:minecraftGames`; instance'lar (1.2) `core/mcinstance.go` + `mcinstances.go`, alanlar `Game.MCLauncher/MCInstance/CloudKey`, öğrenilen yerler `Settings.MCRoots/MCDirs`, arayüz rozeti `web/app.js:mcBadge`; dünya bazlı yedek `worlds.go` (`mcWorlds`, `backupWorlds`, `worldFolder`), seviye okuma `core/nbt.go`, Drive düzeni `core/keep.go` (`SlotKey`, `VersionFolder`, `BackupName`), `saves.go`. Oyunun Drive klasör anahtarları: `app.go:cloudKeys` (`gog:`, `steam:`, `db:`, `name:`); `Game.CloudKey` doluysa yalnızca o (instance'larda `mc:<launcher>:<klasör>`, 1.1.1'den geçen kartta eski anahtar, sonradan gelen .minecraft'ta `mc:default`) ve `saves.go:gameFolder` ada göre aramaz.
- **Emülatörler (1.3)**: kayıt okuma `core/emulators.go` (yeni emülatör = `Emulators` listesine satır + `scanX` fonksiyonu + `ScanEmulators` listesi + test), uygulama `emulators.go`; taramaya giriş `detect.go:scan` (`emuCandidates`), kart `newGameFrom` → `newEmuGame`; oynanıyor `monitor.go` (`EmulatorForExe` + `emuMatch`). Kart alanları `Game.Emu/EmuCode/EmuShared`, `Source "emulator"`, `CloudKey "emu:<emülatör>:<kod>"`, `SaveRulesSource "emulator"`; kuralda `<base>` = kartın klasörü (B/C grubunda sadece kimlik olabilir, varlığa `gamePresent` → `StoreRoot` ile bakılır), `<root>` = `StoreRoot`. Öğrenilen exe'ler `Settings.EmuExes`. Manifest eşleme ve Steam kapağı emülatör kartlarında yapılmaz.
- **Oynanıyor tespiti / süre takibi**: `monitor.go` (`monitorLoop`), `winx/proc_windows.go`, `core/gamepath.go`, `stores.go:importSteamPlaytime`, "oyun değil"/yoksay: `hNotPlaying`, `hUnignoreExe`.
- **Yedekleme ve geri yükleme**: `saves.go`, `watch.go` (canlı), `core/backup.go`, `core/restoreguard.go`, `deletebackup.go`, `shots.go`; arayüz `web/app.js` (Saves sekmesi/zaman çizelgesi).
- **Drive senkron ve klasör anahtarları**: `internal/gdrive`, `saves.go:driveRoot/gameFolder`, `worlds.go:subFolder/worldFolder` (appProperties `shWorld`, `shFolder`, `shWorldName`, `shPin`; değer üretimi `core.PropValue`).
- **Sabitleme ve 20'lik sınır**: `worlds.go` (`mcDefaultKeep = 20`, `defaultKeep`, `keepLimit`, `limitState`, `limitInfo`), `pins.go` (`hPin`, `applyLimit`), `core/keep.go` (`LimitStatus`, `PruneList`); ayarlar `Settings` (app.go) içinde.
- **Çakışma kontrolü**: `conflict.go`, `core/conflict.go`, `saves.go` (`cloudCheck`, `playCheck`, `cloudCompare`), per-dünya için `worlds.go`.
- **Sosyal / profil / sohbet**: `internal/social/*`, `cmd/saveharbor/social.go`, `profile.go`, `web/social.js`, `firebase/database.rules.json`, spam: `social/spam.go`.
- **Birlikte Oyna**: `internal/coop`, `coop_app.go`, `netclient.go`, `cmd/saveharbor-net`, `internal/netsvc`, `netproto`, `p2p`, `vnet`, `lanfwd`, `relaysrv`, `cmd/relay`, `web/coop.js`, `core/lan.go`.
- **Ayarlar ve kurulum sihirbazı ("Kütüphanemi ben oluşturacağım")**: sihirbaz `cmd/setup/setup.html` + `cmd/setup/main.go` (`saveLibraryMode` -> `%APPDATA%\SaveHarbor\library-mode.txt`); uygulama tarafı `library.go:initLibraryMode`, `Settings.LibraryMode` ("manual"/"auto", `manualLibrary()`), `server.go:hLibraryMode`; ayarlar arayüzü `web/app.js`, tema `theme.go`+`web/theme.js`.
- **Güncelleme ve imza doğrulama**: `updater.go`, `internal/update/{sign,github,apply,update,keys}.go`, `cmd/signupdate`, servis tarafı `saveharbor-net/selfupdate_windows.go` + `coop_app.go:keepNetUpdate`. Özel anahtar repoda yok (bkz. Gizli dosyalar).
- **ui_preview**: `tools/ui_preview.py` (sahte API; yeni bir `/api/...` ucu eklenirse buraya da eklenmeli, örn. `/delete-backup`). Örnek: `python tools/ui_preview.py 47900 warn`.
- **Firebase**: `internal/social/client.go` (`Config`), `social.go:embeddedFirebase` (`//go:embed firebase_config.json`), `firebase/database.rules.json`, `relaysrv/token.go` (token doğrulama).
- **Tema / çeviri**: `theme.go`, `web/theme.js`, `web/theme-harbor.css`; `internal/i18n/tr.go`, `web/i18n-tr.js`.
- **Sorun raporu / çökme**: `diag.go`.

### Sürüm numarası (1.2.0) geçtiği yerler — sürüm artırırken hepsini güncelle
1. `cmd/saveharbor/app.go:33` — `const AppVersion = "1.2.0"` (asıl kaynak; release tag'i bundan türer)
2. `cmd/saveharbor-net/main_windows.go:39` — `const Version = "1.2.0"`
3. `cmd/setup/main.go:42` — `version = "1.2.0"`
4. `tools/make_assets.py:233` — manifest `version="1.2.0.0"` (4 parçalı; değiştirince `python3 tools/make_assets.py` çalıştır: `cmd/saveharbor` ve `cmd/setup` altındaki `rsrc_windows_amd64.syso` yeniden üretilir)
5. `.github/workflows/release.yml:5` — yorumda "Release build (1.2.0)"
Ayrıca: `docs/release-notes/vX.Y.Z.md` (yeni dosya), `docs/CHANGELOG.md`, `docs/FEATURES.md` (sürüm etiketli maddeler). Kod yorumlarındaki "(1.1.1)", "(1.2)" etiketleri yalnızca açıklamadır.

## 5. Gizli dosyalar
- Asla commit'lenmez (`.gitignore`): `cmd/saveharbor/google_client.json`, `cmd/saveharbor/firebase_config.json`, `*anahtar*.txt`, `*.key`, `cmd/setup/payload.zip`, `dist/`, `dev/`. `firebase-adminsdk*` dosyaları da asla repoya girmez (`.gitignore`'da açık satırı yok; `*adminsdk*` eklemeyi öner, ama istenmeden değiştirme).
- Bu iki json `//go:embed` ile derlemeye gömülüdür (`server.go`, `social.go`); yoksa derleme hata verir. Yerelde `*.example.json` dosyalarını kopyala.
- CI: `release.yml` GitHub Secrets'tan `GOOGLE_CLIENT_JSON` ve `FIREBASE_CONFIG_JSON` değerlerini bu dosyalara yazar (tag derlemesinde zorunlu); gizli yoksa (elle test derlemesi) `*.example.json` kopyalanır ve çıktı paylaşılmamalı. `SIGNPATH_API_TOKEN` + `vars.SIGNPATH_*` kod imzalama içindir.
- Güncelleme imza özel anahtarı ("imza anahtarı.txt") yalnızca Mehmet'in bilgisayarındaki "Gizli anahtarlar" klasöründedir; GitHub'a/başka yere yükleme. Repoda yalnızca genel anahtar var (`internal/update/keys.go`). `cmd/secretcheck` derleme çıktısında sızıntı arar.
