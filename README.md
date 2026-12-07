# SaveHarbor v0.9.3

A personal game library for every game on your PC:

- **Automatic detection:**
  - Store libraries: **Steam** (all library folders), **Epic Games**, **EA app/Origin**, **Ubisoft Connect**, **GOG**, **Battle.net**, **Riot**, **Xbox/Game Pass** (packages with a MicrosoftGame.config).
  - Standalone installs: games in the "Apps" list, game folders (`C:\GOG Games`, `D:\Games`, `D:\Oyunlar`, etc. + your own) and picking an exe by hand.
- **Launching through the store:** Steam/Epic/Ubisoft/Xbox games open through their own store (`steam://`, `com.epicgames.launcher://`, `uplay://`, `shell:AppsFolder`), Riot games through the Riot Client, so copy protection never gets in the way.
- **Game info and covers:** With internet, cover, background, logo, description and genre come from the Steam store's public data. Offline, they're read from the game files: the GOG info file, Unity `app.info`, the exe's version info and the exe icon.
- **Play time:**
  - For **Steam** games, time is imported from Steam's own record (`userdata\<account>\config\localconfig.vdf`). SaveHarbor counts during a session; once Steam writes its time, the two are synced, so nothing is counted twice.
  - Epic, EA, Ubisoft and Xbox keep play time only on their own servers, so for those and for standalone games the time starts from zero in SaveHarbor.
  - Running processes are checked every 3 seconds; time is tracked even if you start the game outside SaveHarbor.
- **Profile with Google:** Click "Sign in with Google" and your SaveHarbor profile is created automatically with your name, email and profile photo; no sign-up form or password. The profile page shows your game count, total play time, games backed up on Drive and your most played. Sign in with the same account on another PC and you get the same profile and saves; sign in with another account and a new profile is created, with saves going to that account's Drive.
- **Save management:** Save locations are found automatically from the Ludusavi community database (PCGamingWiki). You can also point to a folder yourself, so offline GOG games, Steam games or any game you added by hand get backed up.
- **Catching saves the moment the game writes them (smart watching):** No once-a-minute scanning. When a game starts, only its save folders are watched with Windows file notifications (`ReadDirectoryChangesW`); SaveHarbor uses no CPU while the game isn't writing. After the game saves, it waits ~15 s of quiet (so the write finishes), compares only file names/sizes/dates, and if something really changed, zips it and uploads it to Drive. It uploads at most every 3 minutes and replaces the previous "in-game" backup from the same session, so each session leaves one up-to-date backup on Drive. One more backup is taken when the game closes. Games that save to the registry are backed up when they close.
- **Google Drive cloud saves:**
  - **Uploads are automatic for every game:** Saves go to the `SaveHarbor-Don't Delete / <Game name>/` folder; old backups go to the trash. If an older version's `SaveHarbor saves - don't delete` folder exists, it's renamed and its contents are kept.
  - **Downloads are always manual, with the Save button:** The game page has **[Play] [☁ Save]** buttons under the cover and title. Pressing Save compares the latest save on Drive with the one on the PC (date, which PC it came from, size). If Drive's is newer: "Download" or "Download and play"; if the PC's is newer, a clear warning appears. When Drive has a newer save, the button shows a **NEW** badge. Nothing is ever downloaded automatically, so saves never clash. The current save is always backed up separately before downloading.
- **Save safety (0.9.1):**
  - **Conflict check:** Before uploading, SaveHarbor looks at the newest backup on Drive. If it came from another PC and this PC has never seen it (you played on the laptop without downloading the desktop's save), nothing is uploaded; the game page asks "Drive has a newer save from DESKTOP… which one should continue?" Both saves are kept either way.
  - **Undo before restore:** The current save is zipped into a "before restore" backup first; if that backup can't be made, the restore doesn't happen at all. "Undo restore" appears on the save timeline for a day.
  - **Integrity:** Every zip is read back and CRC-checked before it counts as a backup; uploads and downloads are compared with Drive's MD5 checksum (a damaged upload goes to the trash and is retried); a damaged backup is never restored.
- **Save timeline (0.9.1):** The Saves tab lists every backup on this PC and on Drive in one timeline: date, how much you had played by then, why it was taken (in-game, game closed, by hand, before restore), which PC, and a small screenshot of the game. Pick any point and go back to it. Screenshots are taken only while the game's window is in front, stay on this PC (`<backup>.zip.jpg`) and can be turned off in Settings → Backup.
- **Mod management:** Mod folders (known folders are suggested), turning mods on/off, installing mods from zip/7z/rar, deleting to the Recycle Bin.
- **Registry saves:** For games that save to the registry (HKCU), the keys are backed up and restored as `.reg` files.
- **Removing games (0.9.1):** Right-click a game in the library → Remove from library (also on the game page). Removed games are listed in Settings, where they can be brought back; since 0.9.2 the game's record (play time, save folders, favorite) is kept in `data.json` (`removedGames`) and comes back with it, and a brought-back game is marked `keep` so automatic clean-ups leave it alone. Programs that aren't games (Adobe, Autodesk/AutoCAD, Blender, Cinema 4D, DaVinci Resolve, music software, Wallpaper Engine, benchmarks…) are recognized by name, publisher or exe and left out automatically; ones an older version had added go to the same "Removed from the library" list. Short exe names that games also use (`Audition.exe`, `Unity.exe`, `Maya.exe`, `Vegas.exe`…) only count inside the vendor's folder (`…\Adobe\…`, `…\Autodesk\…`, `…\Unity\Hub\…`).
- **Building the library (0.9.3):** The setup wizard asks how the library should be built: **Add all games to my library automatically** (every game found goes straight in, as before) or **I'll build my library myself** (recommended, picked by default). In the second mode the scan still finds every game, but they wait under **Add game** ("Found on this PC"), where you tick the ones you want; nothing lands in the library on its own. The choice is handed to the app as `%APPDATA%\SaveHarbor\library-mode.txt` (`settings.libraryMode` in `data.json`) and can be changed in Settings → Game folders. Updates don't ask; installs from before 0.9.3 keep adding games automatically. UI preview: `python tools/ui_preview.py 47900 manual` (add `empty` for an empty library).
- **Problem reports (0.9.1):** A log is kept in `%APPDATA%\SaveHarbor\logs`. If SaveHarbor crashes, a bar offers to report it on the next start. Settings → About → **Report a problem** builds a report (log + crash + what you write) with your email, user name, PC name and Google keys removed, copies it to the clipboard and opens a GitHub issue. Optional Sentry: see below.
- **Library view:** Sorted by most played by default. Filter by store, or group under Steam/Epic/EA… headings with the "By store" view. Choices are remembered.
- **Friends and chat:**
  - **Adding friends:** Everyone has their own friend code like `SH-7K2QMX`. Friends are found by code or by the Gmail address they use in SaveHarbor. Nobody gets on anyone's list without the request being accepted. Mutual requests count as accepted.
  - **Who's playing what:** Friends are grouped as "In game / Online / Offline". For those in a game you see which game, for how long, and its Steam cover. A Windows notification arrives when a friend starts a game.
  - **Chat:** One-on-one and group chat (up to 20 people), unread counts, day separators, loading older messages. Messages that arrive while SaveHarbor is in the tray become clickable Windows notifications.
  - **Groups:** The group's owner adds and removes members, renames and deletes the group. If the owner leaves, ownership passes to another member.
  - **Blocking and privacy:** A blocked person can't send requests or message you one-on-one, and their messages in shared groups are hidden. Invisible mode, turning off being found by email, and turning notifications off one by one (Settings → Friends).
- **Play Together (virtual LAN, 0.8.0):** Right-click a friend playing the same LAN-capable game → **Play Together**. When they accept, SaveHarbor connects you both to a free virtual LAN (like Hamachi); go to LAN in the game and you'll see each other.
  - **Connection:** Same home network, IPv6, direct via STUN (UDP hole punching) and UPnP/NAT-PMP port opening on the router are all tried at once; if none works, our own relay server (if available). Even if it starts on the relay, it switches to a direct path as soon as one is found, without dropping the game. The tunnel is WireGuard (encrypted).
  - **LAN list:** The games' broadcast (255.255.255.255) and multicast (e.g. Minecraft Java 224.0.2.60) packets are carried to your friend; if the list stays empty, your friend's virtual IP (10.77.x.x) can be copied.
  - **In-game panel:** While playing, **Shift+Tab** (Shift+F1 in Steam games) opens the friends list and the connection card. No DLL injection (so no trouble with anti-cheat); the game must be in borderless window or windowed mode.
  - **Network service:** The only part that needs administrator permission is `saveharbor-net.exe`; it's installed once on the first Play Together (`%ProgramFiles%\SaveHarbor\Net`), only runs while a session is open, and renews itself with updates after verifying the signature.
  - **LAN support info:** Your own mark > SaveHarbor LAN list (`lan-oyunlar.json`, GitHub Pages) > PCGamingWiki.
- **Self-updating:** New versions come from GitHub Releases (`github.com/mehmetonurlu/saveharbor/releases`). SaveHarbor checks at startup and every 15 minutes.
  - **Automatic (default):** Downloads in the background. Installs quietly on the next start, or after 10 minutes in the tray with no game running. If the window is open, a "v0.9.x ready · Restart now" bar appears at the top.
  - **Manual:** Only lets you know: version, size and what's new are shown; "Download and install" or "Skip this version".
  - **Urgent versions:** If the first line of the release notes is `[urgent]` (or `[acil]`), a red bar appears, it installs right away when in the tray, and manual mode asks immediately too. No update is ever installed while a game is running; it installs when the game closes.
  - **Security:** Every package is signed with Ed25519; a package with a bad signature, or a signature for another version, is never installed. The GitHub connection is HTTPS (post-quantum key exchange enabled in Go 1.24).
  - **Rollback:** The old exe becomes `SaveHarbor.exe.old`; if the new version doesn't start within 90 s or quits right away, it goes back to the old version, and that version is never tried automatically again on this PC.
- **Languages (0.9.0):** English and Turkish. Chosen in the setup wizard and in Settings → General → Language.
- **Other:** Its own window (WebView2), system tray (keeps running when closed), clickable notifications, start with Windows, Windows' own folder/file pickers, finding a moved game again, setup wizard, uninstall from Settings → Apps.

Made by Mehmet Onurlu with Claude.

## License

**SaveHarbor — Copyright (C) 2026 Mehmet Onurlu**

SaveHarbor is free software, licensed under the **GNU General Public License v3** ([`LICENSE`](LICENSE)) with **additional terms** under Section 7 ([`ADDITIONAL-TERMS.md`](ADDITIONAL-TERMS.md)). In short:

- You may use, study, change and share SaveHarbor, including commercially.
- If you distribute it or a version based on it, you must give the **complete source code under the same terms**. Closed-source copies are not allowed.
- You must **keep the attribution**: the copyright notices in the source, and *"Based on SaveHarbor by Mehmet Onurlu — https://github.com/mehmetonurlu/saveharbor"* in the program's About screen and in its documentation.
- A modified version must say it is modified and not the official SaveHarbor, and must use **its own name and icon**. The license gives no rights to the SaveHarbor name or logo.

Bundled third-party code keeps its own license: see [`THIRD-PARTY-NOTICES.md`](THIRD-PARTY-NOTICES.md).

**Türkçe:** SaveHarbor, GNU GPL v3 ve ek şartlarla lisanslı özgür yazılımdır. Dağıtan herkes kaynak kodunun tamamını aynı şartlarla vermeli, Mehmet Onurlu ve SaveHarbor atfını korumalı, değiştirdiği sürüme başka bir isim ve ikon vermelidir. Ayrıntılar: [`ADDITIONAL-TERMS.md`](ADDITIONAL-TERMS.md).

## Building

All you need is **Go 1.24+** (https://go.dev/dl/). All dependencies are in `third_party\`, so it builds offline.

**Before the first build**, create the two config files that are not in the repository:

```bat
copy cmd\saveharbor\google_client.example.json cmd\saveharbor\google_client.json
copy cmd\saveharbor\firebase_config.example.json cmd\saveharbor\firebase_config.json
```

Left empty, the Google and Firebase details can be entered by hand in Settings. To build them in, set up your own Google and Firebase projects as described below.

```bat
build.bat
```

Output: **`dist\SaveHarbor-Setup.exe`**. The program is built as `dist\payload\SaveHarbor.exe`, zipped and embedded in the installer.
To cross-compile from Linux/macOS: `./build.sh`

- **To try it without installing:** `run-dev.bat`. The program is built with a console into `dev\` and started; error messages show in the terminal. If an installed SaveHarbor is open, choose **Exit** from the tray first (only one copy runs at a time).
- **To work on the UI without Windows:** `python tools/ui_preview.py`, then open `http://127.0.0.1:47900/?t=x` in a browser (Turkish: `?t=x&lang=tr`). It runs with fake data; just edit the files in `cmd/saveharbor/web/` and refresh.
- **Update package:** The build also produces `dist\SaveHarbor-vX.Y.Z-Guncelleme.zip`. If the `SH_SIGN_KEY` environment variable points to the secret key file, a `.sig` signature is written next to it (`SH_SIGN_KEY=/path/key.txt ./build.sh`). The secret key is NOT in the source code or on GitHub; it's in Mehmet's SaveHarbor project.
- **If you change the icon or version info:** `python tools/make_assets.py` (needs Pillow). It regenerates the `.syso` files embedded in the exe.

## Languages

English is the source language. Every user-facing text is written in English in the code and wrapped:

- **Go:** `i18n.T("…")`, `i18n.Tf("… %s", x)`, `i18n.E("…")` (errors), `i18n.Errf("… %w", err)` — package `internal/i18n`.
- **UI (JS):** `tx('…')`, `tx('{0} games', n)`, `txn(n, '{0} game', '{0} games')` — `cmd/saveharbor/web/i18n.js`. Static texts in `index.html` carry `data-l` / `data-lt` / `data-lp`.
- **Turkish texts:** `internal/i18n/tr.go` (Go) and `cmd/saveharbor/web/i18n-tr.js` (UI), keyed by the English text. The setup wizard keeps its own small dictionary inside `cmd/setup/setup.html`. A missing translation simply shows the English text.
- **Where the language comes from:** Settings → General → Language (`settings.language` in `data.json`). The setup wizard writes the chosen language to `%APPDATA%\SaveHarbor\language.txt`, which the app picks up on its next start. Installs from before 0.9.0 start in the Windows display language (Turkish Windows → Turkish, otherwise English). The window address carries the language (`&lang=tr`); changing it reloads the window. The network service answers in the app's language (`netproto.Request.Lang`).
- **Not translated on purpose (compatibility):** Firebase database paths and rules, data values like the backup reason `oyun-ici`, the `_SaveHarbor_Kapali` / `_SaveHarbor_ModYedek` mod folders, the `lan-oyunlar.json` file name, the update package name `-Guncelleme.zip`, and the signature file format.

## How it works

```
WebView2 window (web/)  ──fetch──►  local API 127.0.0.1:47821 (session token)
                                           │
              process watching · scanning · backup · Google Drive · Steam store
                                           │
                             friends/chat ──HTTPS──► Firebase Realtime Database
```

- **Friends and chat** have no server code of their own. Since the user already signs in with Google, the same Google key is used to sign in to Firebase Authentication, then Firebase Realtime Database's REST interface is used (`internal/social`). Each SaveHarbor listens to its own `u/<uid>` node with **a single live stream** (server-sent events). Friends' statuses and new-message notices are written there by the writer too, so each user opens a single connection to the server. `firebase/database.rules.json` decides who can read and write what.
- Status (online / in game) refreshes every 4 minutes. A friend not heard from for 10 minutes counts as offline. SaveHarbor writes "offline" to your friends when it closes.
- The free Firebase plan allows at most 100 simultaneous connections. If that's exceeded, SaveHarbor switches from the live stream to polling every 15 seconds, then tries again.

- The UI runs in **its own window**, opened with Windows' built-in **Microsoft Edge WebView2** component; no browser opens. It ships with Windows 11 and is usually installed on Windows 10. If it's missing, the program offers the download page.
- **Closing the window** sends the program to the tray, where it keeps watching games. This can be turned off in Settings. To exit completely, use **Exit** in the tray menu.
- **White-window protection:** If the UI doesn't load, the page is reloaded. If WebView2 crashes, the program restarts itself.
- **Single instance:** Starting it a second time brings the existing window to the front.
- **Security:** The API only listens on 127.0.0.1, checks the Host header and requires the session token on every request. Other websites can't touch the local API.
- **The setup wizard** (`cmd/setup`) was adapted from Hızlı İndir's installer: WebView2 window, step-by-step log, update mode (settings and backups are kept), confirmation against closing during setup, language picker.

## Crash reports with Sentry (optional)

1. Create a free account at https://sentry.io → **Create project** → platform **Go**.
2. Copy the project's **DSN** (`https://<key>@<org>.ingest.sentry.io/<project>`) into `cmd/saveharbor/sentry.json` and rebuild. The DSN is public by design; it only allows sending events.
3. Mention crash reports in the privacy policy. Nothing is sent unless the user presses "Send report" on the crash bar or turns on "Send crash reports automatically".

With an empty `sentry.json` (the default), crashes are only offered through "Report a problem" (GitHub issue / email).

## Google Drive setup (one time)

1. Create a project at https://console.cloud.google.com.
2. Enable the **Google Drive API** under **APIs & Services → Library**.
3. **OAuth consent screen**: type External; add the scopes `openid`, `email`, `profile` (for the profile) and `https://www.googleapis.com/auth/drive.file`. All four are "non-sensitive" scopes; no Google verification needed. Then click **Publish app**; in test mode sign-in expires every 7 days.
4. **Credentials → Create credentials → OAuth client ID → Desktop app**.
5. Write the client ID and secret to `cmd/saveharbor/google_client.json` and rebuild. Users then just click "Sign in with Google" and the client ID section never appears in Settings. (If this file is left empty, the ID can be entered by hand in Settings → Google Drive.)

Official SaveHarbor builds embed SaveHarbor's own ID (the Google project is published; home page and privacy policy: https://mehmetonurlu.github.io/saveharbor/). That file is kept out of this repository; forks must use their own Google project.

Thanks to the `drive.file` scope, SaveHarbor can **only see the files it created** in your Drive. `openid email profile` is only for reading your name, email and profile photo.

## Friends and chat server (Firebase, one time)

1. https://console.firebase.google.com → **Add project** → choose the existing Google Cloud project (the one used for Google sign-in).
2. **Authentication → Sign-in method → Google → Enable**. In the Google row, add the desktop client ID under **Safelist client IDs from external projects**.
3. **Realtime Database → Create Database** (e.g. Belgium), **locked mode**.
4. **Realtime Database → Rules**: paste the contents of `firebase/database.rules.json`, **Publish**.
5. **Project settings → Your apps → Web (</>)**: add a web app. Write the `apiKey` and `databaseURL` values to `cmd/saveharbor/firebase_config.json` and rebuild. (If left empty, they can be entered by hand in Settings → Friends.)

Official SaveHarbor builds embed SaveHarbor's own Firebase details; that file is kept out of this repository, and forks must use their own Firebase project. The `apiKey` isn't secret; the rules provide the security.

What the rules guarantee: everyone reads only their own `u/<uid>` node and only the chats they're a member of; nobody can write as someone else. Since 0.9.1 a message is also rejected if the sender's same chat had a message less than 0.5 s earlier (the message and the chat's `at` must both be the server time). Older versions already write messages that way, so the 0.9.1 rules can be published any time. Since 0.9.4 a friend request can be used only once, another member can only add a message notice (as themselves) to your chat list, each account holds one virtual IP, and photos must be Google profile photos; see the 0.9.4 notes for what that means for older versions.

## Publishing an update (every new version)

1. Bump the version number (`app.go`, `cmd/setup/main.go`, `cmd/saveharbor-net/main_windows.go`, `tools/make_assets.py`, `tools/ui_preview.py`, README), run `python tools/make_assets.py`, then build with the signing key.
2. On GitHub: **mehmetonurlu/saveharbor → Releases → Draft a new release**:
   - **Tag:** `v0.9.0` (with a leading `v`, same as the version). **Title:** `SaveHarbor 0.9.0`.
   - **Description:** an English bullet list (`- Fixed this`). If it's urgent, put a single `[urgent]` line at the very top. Optional Turkish notes: after the English list, add a line `<!-- tr -->`, then `### Türkçe` and the Turkish list; the app shows the notes in the user's language.
   - **Files (don't rename them):**
     - `SaveHarbor-Setup.exe` — the setup wizard for new users. No version in its name, so the link to give friends always stays the same and downloads the latest version: `https://github.com/mehmetonurlu/saveharbor/releases/latest/download/SaveHarbor-Setup.exe`
     - `SaveHarbor-Kurulum.exe` — the same file under its old name, until 0.8.x installs and old links are gone (0.8.x shows this name in its "Download installer" bar, and links shared before 0.9.0 point to it).
     - `SaveHarbor-v0.9.0-Guncelleme.zip` and `SaveHarbor-v0.9.0-Guncelleme.zip.sig` — for the silent automatic update of installed SaveHarbors (the name stays for compatibility with older versions). Users shouldn't download these; write "For a new install, download SaveHarbor-Setup.exe" in the description.
   - DON'T tick "Set as a pre-release"; keep "Set as the latest release" ticked. **Publish release**.
3. Everyone sees it within 15 minutes at most. To withdraw it, delete the release or turn it back into a draft; it won't reach those who haven't downloaded it yet.

Signature check: `go run ./cmd/signupdate verify dist/SaveHarbor-v0.9.0-Guncelleme.zip`.

## Folder layout

```
cmd/saveharbor/     the app (backend + web/ UI; coop_app.go + netclient.go = Play Together)
cmd/saveharbor-net/ Play Together network service (Windows service: Wintun + WireGuard, pipe \\.\pipe\SaveHarborNet)
cmd/relay/          relay server (Linux; setup: cmd/relay/SETUP.txt)
internal/p2p        STUN, single-socket multiplexing, candidate gathering, UPnP/NAT-PMP, hole punching, relay client (+ memnet NAT simulator)
internal/vnet       tunnel engine (wireguard-go); internal/lanfwd LAN broadcast forwarding; internal/netsvc service core
internal/coop       invite/accept/connect flow; internal/netproto app↔service protocol; internal/vip virtual IPs
internal/i18n       interface languages (English source texts, Turkish in tr.go)
  main.go           startup, single instance, tray, uninstall
  detect.go         game detection (GOG, registry, folders, exe picking)
  meta.go           offline/online game info, save database
  saves.go          backup, Drive upload, restore, Save button comparison
  monitor.go        process watching, play time, automatic backup
  watch.go          save folder watching while a game runs (file notifications, waiting, session backup)
  profile.go        automatic profile with Google, profile photo
  social.go         friends/chat: wiring into the app, local API, notifications, game status
  mods.go           mod folders, on/off, installing
  server.go         local HTTP API (127.0.0.1, session token)
  updater.go        self-update: checks every 15 min, download, install timing, rollback, /api/update/*
  update_key.go     update repo and the signing PUBLIC key
  conflict.go       Drive save conflict check and the "which one should continue?" choice (0.9.1)
  shots.go          screenshots for the save timeline (0.9.1)
  diag.go           log file, crash capture, problem reports, optional Sentry (0.9.1)
  web/              UI (HTML/CSS/JS; social.js = Friends page and chat; i18n.js + i18n-tr.js = languages)
cmd/setup/          setup wizard (setup.html UI, main.go steps)
cmd/mkpayload/      prepares the zip that goes inside the installer
cmd/signupdate/     prepares, signs and checks the update package (keygen/package/sign/verify)
cmd/secretcheck/    runs during the build: no secret key in the embedded configs, the source or the built exes (0.9.1)
internal/core       save database reader, path resolution, zip backup, folders to watch (+ tests)
internal/update     GitHub Releases check, download, Ed25519 signature, unpacking, file replacement and rollback (+ tests with a fake GitHub)
internal/gdrive     Google OAuth (PKCE) + Drive v3
internal/social     Firebase sign-in, Realtime Database REST + live stream, friendship/chat/group operations (+ tests with a fake server)
firebase/           database security rules
internal/steammeta  Steam store search/details/images
internal/winx       Windows API: window, tray, registry, processes, DPAPI, COM folder/file pickers, folder watching
third_party/        go-webview2 (with the fixes from Hızlı İndir), go-winloader, x/sys
tools/              icon/resource generator, UI preview server
```

Data is kept under `%APPDATA%\SaveHarbor`: `data.json`, local backups, image cache. The Google session is stored encrypted with Windows DPAPI.

## Known limits

- The registry backup only covers HKEY_CURRENT_USER keys (writing HKLM needs administrator permission).
- Since the exe isn't code-signed, Windows SmartScreen may warn on first launch: "More info → Run anyway".
- Friends and chat need a working Firebase project and security rules (setup above). The free plan has a limit of 100 simultaneous connections.
- In Play Together with 3 or more people, guests connect only to the host (star): games where the host is the server work; old games where everyone connects to everyone (e.g. Warcraft III, the old Age of Empires II) may have trouble with 3+ people. While a session is open, discovering devices at home (Chromecast, printers) may not work.
- This version was built and tested for Windows on Linux: core tests, the UI preview, exe resource checks. We'll fix whatever comes up on real Windows together; the `run-dev.bat` console is very useful for debugging.

## Release notes

**0.9.4** — Security fixes
- **Play Together no longer exposes Windows services:** packets that come through the tunnel to file sharing (SMB 445/139), RPC (135), Remote Desktop (3389), WinRM, NetBIOS, LLMNR/mDNS, SSDP and WS-Discovery are dropped before they reach Windows. The virtual adapter stays a "Private" network so games' firewall permissions keep working, but a friend in a session can no longer reach your shared folders or Remote Desktop.
- **The relay never sees your sign-in in the clear:** the Firebase sign-in token used to get a relay ticket used to travel as plain UDP, so someone on the same Wi-Fi (or a fake DNS answer) could catch it and use your account for an hour. It's now encrypted with the relay's public key (X25519 + ChaCha20-Poly1305), and the ticket comes back encrypted too. The key is published in `cfg/net/relays/N/k`; a relay without a key isn't used, and an older network service (0.9.3 and before) is never given the token. Relay setup: `cmd/relay/SETUP.txt` (new `-genkey`, `-key-file`).
- **Relay can't be abused:** joining a relay session takes two steps: the relay first sends a cookie to the address the request came from, then the client proves it holds the ticket's key (sent only inside the encrypted answer). A spoofed source address can't point relay traffic at someone else, and a ticket seen on the wire is useless from another address. The relay also caps the total number of sessions.
- **Hole punching:** an answer is accepted only from the address the probe went to, so someone who sees the probes can't pull the connection to their own address.
- **Unfriending is final:** someone who accepted your request but kept it could add themselves back after you removed them. Unfriending now deletes old requests too, and the rules allow a request to be used only once (it must be deleted in the same write) and never for someone you blocked.
- **Fake system lines and blocks:** group system lines ("X left the group") show who wrote them when the text doesn't start with their name, are allowed only in groups, and a blocked person's system lines are hidden like their messages. Messages from blocked people no longer pop up as notifications.
- **Chat list can't be tampered with:** another member can only add a message notice to your chat list (as themselves, unread +1); only the group owner can remove it. The "last message from" name comes from your own friend list.
- **Virtual IPs:** everyone holds at most one virtual IP (`ipu/<uid>`), so nobody can take all of them and lock new players out of Play Together; an invite must carry the sender's own virtual IP.
- **Profile photos:** only Google profile photos (`lh*.googleusercontent.com`) are shown or stored; a photo on any other server would tell the sender your IP address when you open their request.
- **Firebase rules must be updated** (`firebase/database.rules.json`). Older versions keep working, except that a 0.9.3-or-older SaveHarbor that has never used Play Together can't get a virtual IP until it updates.

**0.9.3** — Choose how your library is built, safer restores
- **Build your library yourself:** the setup wizard asks whether every game found should go straight into the library or wait under "Add game" → "Found on this PC" so you add only the ones you want (recommended). Change it any time in Settings → Game folders. Updates keep the old automatic behaviour.
- **Restores stay inside the game's save folders:** a backup (from Drive or anywhere else) can only write files where the game's save rules point, and registry backups are imported only if every key in them is under the game's own registry key. Before, a crafted backup could write anywhere on the disk (e.g. the Startup folder) or into any HKCU key (e.g. Run). Files outside the rules are skipped and counted in the "couldn't be placed" message.
- **Mod folders with dots in the name:** folder names like `Mods..v2` are no longer rejected; real `..` path steps still are.
- The local app server compares its session token in constant time.

**0.9.2** — Fixes for save safety and the library
- **"Keep this PC's save" really makes it the newest on Drive:** a fresh backup of this PC's current save is uploaded. Before, an older pending backup could be uploaded, Drive's newest stayed the other PC's save and the next Play offered to download it again.
- **A restore cancels the pending upload:** after you go back to another save, a backup taken before the restore (not yet uploaded, e.g. while offline) is no longer uploaded later as "newest on Drive". It stays in the timeline.
- **Drive keeps the right backups:** old Drive backups are cleaned up by when the backup was made (the same order as the timeline), not by upload time.
- **Brought-back games keep their play time:** removing a game keeps its record (play time, save folders, favorite); "Bring back" restores it, also for games added by hand.
- **Fewer false "not a game" hits:** Audition Online (`Audition.exe`) and other games with short exe names shared with creative software are no longer removed. Programs that are taken out go to "Removed from the library" and can be brought back with their play time.
- **Problem reports:** user names in paths like `C:/Users/…` and `C:\\Users\\…` and the PC name in any case are removed; long reports no longer make the GitHub link too long.
- A small data race in the save-conflict info was fixed.

**0.9.1** — Save safety, save timeline, problem reports
- **Save conflicts are caught:** If Drive has a newer save from another PC that this PC never downloaded, SaveHarbor no longer uploads over it. The game page asks which save should continue; both are kept.
- **Safer restores:** Your current save is always backed up first, and if that fails nothing is changed. "Undo restore" is offered for a day.
- **Integrity checks:** Backups are verified after zipping, uploads and downloads are compared with Drive's checksum, and a damaged backup is never restored.
- **Save timeline:** Every backup on this PC and on Drive in one list, with date, play time at that moment, the PC it came from and a small screenshot. Go back to any point.
- **Remove games from the library:** Right-click a game → Remove from library. Removed games can be brought back in Settings.
- **Creative software is no longer taken for games:** Adobe, AutoCAD and other Autodesk apps, Blender, Cinema 4D, DaVinci Resolve, music software, Wallpaper Engine and similar programs are left out (and removed if an older version added them). Add one with "Add game" if you really want it (0.9.2: or bring it back from Settings).
- **Report a problem:** Settings → About. A log file is kept; after a crash, a bar offers to send a report. Personal details are removed from reports.
- **Security:** Chat messages are rate-limited (in the app and in the server rules); the build checks that no secret key ends up in the program.

**0.9.0** — English and Turkish
- **SaveHarbor speaks English:** The whole program is now in English: the app, notifications, tray menu, setup wizard, error messages and the network service. Turkish stays as the second language.
- **Language picker:** In the setup wizard (top right of the welcome page) and in Settings → General → Language. Changing it reloads the window in the new language.
- **Existing installs** start in the Windows display language: on Turkish Windows nothing changes; everyone else gets English. You can switch any time in Settings.
- **The installer is now `SaveHarbor-Setup.exe`.** The old name `SaveHarbor-Kurulum.exe` is still attached to releases so older links keep working.
- **Bilingual release notes:** If a release's notes contain a `<!-- tr -->` section, the app shows the notes in your language.
- Also includes the fixes prepared after 0.8.2: Play Together no longer opens a new LAN-info request every second while offline (it waits an hour after a failure), and the setup wizard no longer accepts an empty or relative install folder.
- Fixes from the 5 December review:
  - Setup wizard: "Change" opens the folder picker in the current install folder (it opened in the folder setup was started from), and the window title follows the wizard's language.
  - Turkish capitalization: error messages starting with "i", "ç", "ş"… are no longer garbled ("Istek" → "İstek"), the library card tag shows "ELLE EKLENDİ", game names in the Play Together card stay "DIVINITY", not "DİVİNİTY"; initials of English names no longer get "İ".
  - Friends: pressing "Add friend" twice quickly no longer sends the request twice; the request shows under Sent right away.
  - Google sign-in: a stray request to the sign-in page (browser preload, another tab) no longer cancels the sign-in; the page escapes the error text.
  - Mods: installing a .7z/.rar into the game folder now backs up the files it overwrites (as zip already did); archive entries with a drive name ("C:x") are skipped.
  - Play Together: if another program owns the overlay hotkey, SaveHarbor no longer retries it three times a second.
  - Removing the same database save location twice no longer adds duplicate entries.

**0.8.2** — The setup wizard installs Play Together too
- **Play Together during setup:** The setup wizard has an "Install the Play Together component" option (on by default). The program still installs into your own folder without administrator permission; Windows asks for permission only once, for the network service. If it's not granted, setup still finishes and it can be installed later from Settings → Play Together. If the service is installed and outdated, the wizard updates it too; if it's current, it doesn't ask at all.
- **Updates stay silent:** SaveHarbor updates itself in the background, and the network service renews itself from the signed package without asking. The wizard is only for the first install.
- **Installer in the GitHub release:** `SaveHarbor-Kurulum.exe` is attached to every release; the `…/releases/latest/download/SaveHarbor-Kurulum.exe` link always downloads the latest installer.
- **Copy running without being installed:** If SaveHarbor's update zip was extracted to a folder and opened, a "Download installer" bar appears at the top (it can be hidden).
- **Opened from inside an archive (WinRAR/7-Zip/zip, without extracting):** since the exe runs alone in a temporary folder, a red warning bar appears; this copy doesn't download/install updates (so it doesn't install into the temp folder and get marked as "failed to start"), doesn't write autostart, and Play Together says "install first" instead of "not found". An autostart entry pointing to an old archive copy's deleted exe is cleaned up.
- Double-clicking `saveharbor-net.exe` opens a window explaining what it is and how to install.

**0.8.1** — Play Together fixes (0.8.0 review)
- **Invites aren't lost when the PC clock is wrong:** The invite's 2-minute window and friends' "online" status are now calculated from server time. Previously a PC whose clock was a few minutes ahead never showed the invite, and on a PC with a badly wrong clock friends could appear offline.
- **The invite card stays until it expires:** It used to vanish after 2.5 seconds when the mouse passed over it.
- **Virtual network setup:** SaveHarbor now waits for the setup started with Windows permission to finish and says what went wrong if it fails (removes the "access denied" risk on the first Accept). Reinstalling while the service is installed now works (the "parameter is incorrect" error is fixed).
- **Update service:** For those who updated SaveHarbor with Kurulum.exe, the network service stayed old; now an "Update service" button appears in Settings → Play Together (with automatic updates the service still renews itself without permission).
- **Security:** The network service reads the update package only from the local disk and keeps its temporary copy only in a folder that only administrators can enter, deleting it right away on error (in the previous version another user's file could become readable).
- The service shuts itself down after 60 s even if SaveHarbor never connects or the connection fails.

**0.8.0** — Play Together
- **Play Together:** Right-click a friend playing the same LAN-capable game (or press the green *Play Together* button) → an invite is sent; when they accept, you both connect to a virtual LAN and see each other when you go to LAN in the game. Free; game traffic goes straight to your friend, encrypted.
- **Smart connection:** same home network, IPv6, direct (UDP hole punching), router port opening (UPnP) are all tried at once; otherwise a relay. Reconnects by itself when Wi-Fi changes or the PC wakes from sleep.
- **In-game panel (Shift+Tab):** While playing: friends list, who's playing what, connection status and ping. Shift+F1 in Steam games. Can be changed in Settings → Play Together.
- **Invite card:** A card at the bottom right with [Accept] [Decline] buttons and a 2-minute countdown; invites arrive right away even when "show after the game" is selected.
- **Settings → Play Together:** install/remove the virtual network, hotkey, **Connection test** (NAT type, IPv6, UPnP, relay).
- **Game page:** LAN support (yes/no/unknown) and marking it by hand.
- The game's shared key and LAN info are also sent in friend status (people playing the same game from different stores are matched).

**0.7.6**
- **Notifications never minimize the game:** While a full-screen game (or full-screen video) is in front, clicking a notification card no longer brings SaveHarbor forward; the card says "This will be waiting for you when you open SaveHarbor" and that chat opens the next time. The card never takes focus.
- **Settings → Friends → While playing:** *Show* (like Steam, default), *Show quietly* (no sound) or *After the game* (nothing appears during the game; when you close it, a summary in a single card).
- **Less annoying:** Back-to-back messages from the same chat merge into one card ("NEW MESSAGE · 3"), the sound plays at most every 4 seconds, during a game the card stays 5 s and disappears after 30 s at the latest even if the cursor stays on it. The same friend starting the same game is notified once every 30 minutes (not again when the game crashes and restarts or the connection drops and returns). While a card is shown it wakes up 5 times a second instead of 66.
- **No Windows notifications while playing:** In-game save capture and Drive uploads showed a Windows notification every 3 minutes; now ordinary notifications don't appear at all while a game is running (they stay in the in-app list), and errors are collected and shown as a single notification when the game ends. Outside games, ordinary notifications appear at most every 15 s.
- **Restarts don't jump in front of the game:** When WebView crashes and SaveHarbor restarts itself or an update installs, if the window was open but in the background (e.g. while playing), the new window opens in the background without taking focus.
- With no internet, the "couldn't upload to Drive" notification repeated every 10 minutes; now once per game.
- If you press Play with the Save (download from cloud) option while the game is running, the running game's save isn't overwritten.
- On restore the old file was deleted first and then the new one was put in place; if the new one can't be placed, the old save stays. Names like `..\` in a backup zip can't write outside the target folder.
- When "Locate" merges a copy of the same folder, the play time accumulated in that copy isn't lost.

**0.7.5** (urgent)
- **Patch/translation installs don't become game names:** Registry names like "Fallout New Vegas Türkçe Yama 1.0" are cleaned to "Fallout New Vegas"; games added earlier under such names go back to their real name on the next scan and their cover info is looked up again.
- **Programs that never count as games:** Steam/Epic/EA/GOG/Ubisoft/Battle.net/Riot clients and helpers, crash reporters, updaters, uninstallers, setup and service programs no longer show the game as "running", even if they sit in a game folder.
- **"Not playing" button:** If a game looks open, the game page shows the program that makes it look open. If that program isn't the game itself, "Not playing" ignores that program for this game and undoes the wrong session's time; it can be undone from the "Ignored" row on the General tab.
- **"Install now anyway":** An update waited while a game looked open; a wrongly detected game could hold the update forever. Now the update bar and Settings → Updates have "Install now anyway" (only SaveHarbor restarts; the game isn't touched).
- Also includes all fixes from 0.7.4 (0.7.4 wasn't released).

**0.7.4**
- **Wrong "playing" fixed:** Some installs (especially repacks) write a general folder like `C:\Program Files (x86)` or a drive root to the registry instead of the game folder. When SaveHarbor took that folder for a game, EVERY program running inside it (e.g. Java, Steam) counted as that game "playing" (e.g. Fallout: New Vegas showing while playing Minecraft).
  - General folders (drive roots, Program Files, the user folder, AppData, Games/Oyunlar…) and container folders with other games inside no longer count as games; if the registry points to such a place, the real game folder (the icon's folder or a sub-folder with the same name) is found. Bad entries added this way by older versions are cleaned up automatically on the next scan.
  - If a running program matches more than one game folder, the game of the innermost (longest) folder counts.
  - When Windows reuses process IDs, an old program's path could stick to a new program; now the path is read again when the program name changes.
  - The "X is playing" notification also names the exe that triggered it (e.g. "Playing Fallout New Vegas (FalloutNV.exe)"), so a wrong detection is spotted right away.
- **Minecraft (Java) is recognized:** TLauncher, the official Minecraft Launcher, SKlauncher… are found from the `%APPDATA%\.minecraft` folder. The Play button opens the installed launcher. Since Minecraft runs on Java, "playing" is detected from `javaw.exe`'s command line: time is tracked only while the game itself is open, not the launcher. Saves (the `saves` folder = worlds) are backed up to Drive. If TLauncher installed the game to another folder, Minecraft is added to the library automatically the first time the game opens.
- Words in the never-a-game program list are now matched as whole words: games like "Driver: San Francisco" were being removed because of "driver".
- When a scan removes a wrongly added game, its save watcher is closed too.
- If a manually added exe is in a general folder (e.g. `D:\Oyunlar\oyun.exe`), it isn't mixed up with other exes in that folder; for a game without a store, the manually chosen exe takes precedence over the store address.

**0.7.3**
- **Steam-like notification cards:** When a friend messages you, starts a game or sends a friend request, a SaveHarbor notification card appears at the bottom right (the person's initials, the message or game name, a sound). Clicking the card opens that chat, right-clicking closes it; it doesn't disappear while hovered.
  - Previously notifications only came while SaveHarbor was in the tray; they never came while the window was open but behind another window or a game. Now they always come when the window **isn't in front**.
  - A chat left open while the window was in the background counted as "being read" and its notification was suppressed; fixed.
  - Since Windows' own notifications are muted while gaming (Focus assist), we use our own cards: they appear over windowed and borderless full-screen games. In old-style (exclusive) full-screen games they wait so they don't break the game, and when you leave the game they're shown as "N new notifications while you were playing".
  - Settings → Friends: **Notification sound** option and **Test notification** button.
- In the friends list, the dot and "… playing" text of a friend in a game are no longer red but light green like Steam (with a slight glow); online stays green.

**0.7.2**
- General review and debugging:
  - The settings file (data.json) could be corrupted when written from two places at once; if it was, play times and settings were lost. Writes are now done one at a time, the previous state is kept as `data.json.bak` at every start, and if the file is corrupt it falls back to it automatically.
  - On slow internet, an update being downloaded could be deleted by the cleanup 30 s after startup and that version marked as "failed to start". Cleanup now runs in the same order as the update check and not during a download.
  - Finding friends by email: in the old record format someone could register another person's email as their own. The new record (`em/`) can only be written by that email's verified owner; old records are deleted. The Firebase rules must be updated (`firebase/database.rules.json`); until they're published, it keeps working the old way.
  - While closing, the in-game save watcher could, at a very rare moment, cancel another connection's operation; fixed.
  - The file ID is checked when restoring from Drive.

**0.7.1**
- First automatic update: this version arrives from GitHub by itself. Released to test the update system on a real PC; no other changes.

**0.7.0**
- **Update system:** SaveHarbor now updates itself. Settings → **Updates**: Automatic or Manual, "Check now", installed version and last check time.
- When a new version is found, its version number, download size and what's new are shown (bar at the top + card in Settings + "What's new?" window). A dot lights up on the Settings icon.
- `[acil]` (urgent) versions stand out with a red bar; no update is ever installed while a game is running.
- Signed packages (Ed25519), automatic rollback to the old version if a version doesn't start.
- On the first start after an update, a "Updated to v0.7.x · What's new?" bar; "Install update" in the tray menu.
- This version is installed once by hand; later versions arrive by themselves.

**0.6.0**
- **Friends and chat:** A new **Friends** page in the left menu.
  - Adding friends by friend code or Gmail address, accepting/declining/withdrawing requests, unfriending, blocking.
  - Seeing live what friends are playing. A notification when a friend starts a game.
  - One-on-one and group chat, adding/removing group members, renaming groups, leaving groups, deleting groups.
  - Unread message and request counts show in the menu badge and the tray menu. Messages and requests arriving while in the tray become clickable Windows notifications.
  - Settings → Friends: invisible mode, being found by email, notification preferences.
- Built on Firebase (Google). Users don't need an extra account; the same Google sign-in is used.

**0.5.1**
- The "Client ID" section in Settings was removed: the ID is embedded in the program and isn't shown to the user. The embedded ID always takes precedence.
- General review fixes:
  - For someone signed in from an old version (with only the Drive permission), when profile info couldn't be read the Drive permission could wrongly be considered "missing"; now only Drive requests decide that.
  - The same game's backup could be uploaded from two places at once (duplicate files on Drive). Now each game's uploads happen one at a time.
  - If a new backup was taken while an upload was running, the new backup's "to upload" mark was cleared; fixed.
  - Without Drive permission an error notification appeared every 10 minutes; now only a yellow warning shows, and pending backups upload once permission is granted.
  - When a game kept its save file locked at that moment, the in-game backup could flood error notifications; now it quietly retries at the next save/close.
  - A possible crash when creating a profile for a Google account with an empty name was fixed.
  - Without Drive permission the Save button shows a clear "Grant Drive access" window; the Drive box on the game page says "No Drive permission".

**0.5.0**
- **Profile photo fix when switching accounts:** Since the new account's photo was written to the old address, the window showed the old account's photo from cache. Now every photo comes with a new address, the old photo is deleted when the account changes, and the photo isn't cached. A wrong photo left by an old version fixes itself when the program opens.
- **Drive permission check:** If you sign in without ticking the Drive box on Google's permission screen, a yellow "Grant Drive access" warning appears; meanwhile saves are backed up on the PC and uploaded once permission is granted.
- **Google client ID embedded in the program:** Anyone can click "Sign in with Google" without any setup.

**0.4.0**
- **Automatic profile with Google:** Signing in creates your profile automatically with your name, email and photo. New Profile page (click the photo at the bottom left): game count, total time, games backed up on Drive, most played, switch account. A welcome window suggesting Google sign-in on first launch (once).
- **Drive folder:** `SaveHarbor-Don't Delete`. If the old folder exists, it's renamed and backups stay in place.
- **[Play] [☁ Save] buttons:** Downloading from Drive now happens only with the Save button, through a comparison confirmation window. If Drive has a newer save, the button shows a NEW badge. The old "Download save from cloud" switch was removed.
- **In-game save capture:** While a game runs, its save folders are watched with Windows file notifications (no scanning). A save is caught ~15 s after it's written, uploaded at most every 3 minutes, and replaces the previous in-game backup of the same session. Can be turned off in Settings → Backup.
- Each backup uploaded to Drive records which PC it came from (shown in the Save window).
- Google client ID embedded in the program: anyone can click "Sign in with Google" without any setup.
- If you sign in without ticking the Drive box on Google's permission screen, this is shown clearly ("Grant Drive access" button); meanwhile saves keep being backed up on the PC and are uploaded once permission is granted.

**0.3.0**
- **All stores:** Steam, Epic, EA, Ubisoft, Battle.net, Riot and Xbox games are in the library too. Each game launches through its own store.
- **Steam time:** Steam play times and last-played dates are imported.
- **Steam covers offline:** Covers are taken from Steam's own cache.
- **Store-specific save rules:** Store-specific save locations like the Steam Cloud folder are backed up too.
- **Per-game "Download save from cloud" switch:** Nothing is downloaded from Drive for any game without permission anymore.
- **View:** Most-played sorting, store filter and grouped-by-store view; store badges on cards.
- **Wrong-detection fix (after testing on a real PC):** Chromium/Electron-based apps (Brave, Obsidian, SteelSeries GG…) are no longer taken for games; leftovers from earlier scans are cleaned up automatically. Unity games are recognized correctly even with data folders of thousands of files. When the registry points to a "launcher" sub-folder, the real game folder is found (like Albion Online).

**0.2.0**
- **Its own window** with WebView2 instead of a browser window. Dark title bar, minimize to tray, single instance, white-window and crash protection.
- New setup wizard: step log, percentage indicator, update mode, WebView2 check.
- Windows' own folder/file pickers. PowerShell windows are no longer used; pickers open in front of the window.
- Backup/restore for games that save to the registry.
- Steam's current image service for covers of newly released games (the old addresses returned 404 for new games).
- Reconnecting a moved or reinstalled game with "Locate". Play time and backups are kept.
- Notifications that open the related game's page when clicked. The tray tooltip shows the game being played and for how long.
- Search with Ctrl+F. Browser shortcuts like F5/Ctrl+R are disabled.
