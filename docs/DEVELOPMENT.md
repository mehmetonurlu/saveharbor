# Developing SaveHarbor

[← Back to the README](../README.md)

Everything needed to build SaveHarbor, set up its online services and publish a release.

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

## Themes (0.9.6)

- **Two looks, one interface:** `web/app.css` is the classic look; `web/theme-harbor.css` is the Harbor look, every rule under `:root[data-theme="harbor"]`. `index.html` loads app.css inside a cascade layer (`@import url("app.css") layer(base)`), so Harbor rules win without `!important` and never touch the classic look. Both themes render the same HTML from the same JS: never put a feature behind a theme.
- **`web/theme.js`** runs in `<head>` before anything paints: it reads the theme from the window address (`&theme=…`, built from Settings) and the colors from `localStorage`, then applies them. It holds the presets, the color math (each theme's surfaces are derived from its background), the Appearance panel and the switch animation. `SHMotion` adds the Harbor motion: `#view.sh-enter` / `.sh-swap` after navigation, the rail highlight (`.rail-pill`), the tab underline (`.tab-ink`) and the fading copy of a closing dialog. Only classes and decoration: no code waits for an animation.
- **Colors** are CSS variables (`--red` = accent, `--cyan` = secondary, `--bg` and the surfaces). Use the variables, not literal colors, in new CSS, and `var(--err)` for error text. An untouched theme writes no variables, so it looks exactly as designed.
- **Windows side** (`cmd/saveharbor/theme.go`, `internal/winx/theme_windows.go`): settings `theme` and `palettes`. Icon group 1 is classic, 2 is Harbor (`tools/make_assets.py`); shortcuts use `exe,0` / `exe,1`. Changing the theme updates the window and tray icon, title bar and notification cards right away, and the desktop / Start / pinned taskbar shortcuts and the uninstall entry in the background (PowerShell, only shortcuts that point to SaveHarbor.exe).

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
- The free Firebase plan allows at most 100 simultaneous connections. If that's exceeded, SaveHarbor switches from the live stream to polling every 60 seconds (20 while a chat is open) for 5 minutes, then tries again (1.1.0; it was 15 seconds, which could use up the monthly download quota).
- **Profiles (1.1.0)** live in `prof/<uid>` (bio and showcase; readable by anyone signed in, written only by the owner), not in `pub/<uid>`, because older versions rewrite `pub/<uid>` on every start. **Spam waits** of 5 minutes or more are written to `rl/<uid>` and the rules refuse messages until they end; the client never shortens one. An account listed under `ban/<uid>` (only the project owner can write it, e.g. from the Firebase console) can't send requests, messages, create groups or change its profile.

- The UI runs in **its own window**, opened with Windows' built-in **Microsoft Edge WebView2** component; no browser opens. It ships with Windows 11 and is usually installed on Windows 10. If it's missing, the program offers the download page.
- **Closing the window** sends the program to the tray, where it keeps watching games. This can be turned off in Settings. To exit completely, use **Exit** in the tray menu.
- **White-window protection:** If the UI doesn't load, the page is reloaded. If WebView2 crashes, the program restarts itself.
- **Single instance:** Starting it a second time brings the existing window to the front.
- **Security:** The API only listens on 127.0.0.1, checks the Host header and requires the session token on every request. Other websites can't touch the local API.
- **The setup wizard** (`cmd/setup`) was adapted from Hızlı İndir's installer: WebView2 window, step-by-step log, update mode (settings and backups are kept), confirmation against closing during setup, language picker.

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

## Crash reports with Sentry (optional)


1. Create a free account at https://sentry.io → **Create project** → platform **Go**.
2. Copy the project's **DSN** (`https://<key>@<org>.ingest.sentry.io/<project>`) into `cmd/saveharbor/sentry.json` and rebuild. The DSN is public by design; it only allows sending events.
3. Mention crash reports in the privacy policy. Nothing is sent unless the user presses "Send report" on the crash bar or turns on "Send crash reports automatically".

With an empty `sentry.json` (the default), crashes are only offered through "Report a problem" (GitHub issue / email).

## Publishing an update (every new version)


1. Bump the version number (`app.go`, `cmd/setup/main.go`, `cmd/saveharbor-net/main_windows.go`, `tools/make_assets.py`, `tools/ui_preview.py`, `docs/CHANGELOG.md`), run `python tools/make_assets.py`, then build with the signing key.
2. On GitHub: **mehmetonurlu/saveharbor → Releases → Draft a new release**:
   - **Tag:** `v0.9.0` (with a leading `v`, same as the version). **Title:** `SaveHarbor 0.9.0`.
   - **Description:** an English bullet list (`- Fixed this`). If it's urgent, put a single `[urgent]` line at the very top. Optional Turkish notes: after the English list, add a line `<!-- tr -->`, then `### Türkçe` and the Turkish list; the app shows the notes in the user's language. The app understands `## headings`, `- items` and `**bold**` only; links and images would show up as plain text in the update panel, so keep them out.
   - **Files (don't rename them):**
     - `SaveHarbor-Setup.exe` — the setup wizard for new users. No version in its name, so the link to give friends always stays the same and downloads the latest version: `https://github.com/mehmetonurlu/saveharbor/releases/latest/download/SaveHarbor-Setup.exe`
     - `SaveHarbor-Kurulum.exe` — the same file under its old name, until 0.8.x installs and old links are gone (0.8.x shows this name in its "Download installer" bar, and links shared before 0.9.0 point to it).
     - `SaveHarbor-v0.9.0-Guncelleme.zip` and `SaveHarbor-v0.9.0-Guncelleme.zip.sig` — for the silent automatic update of installed SaveHarbors (the name stays for compatibility with older versions). Users shouldn't download these; write "For a new install, download SaveHarbor-Setup.exe" in the description.
   - DON'T tick "Set as a pre-release"; keep "Set as the latest release" ticked. **Publish release**.
3. Everyone sees it within 15 minutes at most. To withdraw it, delete the release or turn it back into a draft; it won't reach those who haven't downloaded it yet.

Signature check: `go run ./cmd/signupdate verify dist/SaveHarbor-v0.9.0-Guncelleme.zip`.

**Since 1.1.1** the files can be built on GitHub instead: push the tag, or open Actions → Release build → Run workflow and tick "Create the tag and a draft release"; the workflow makes a draft release (signed through SignPath once that is set up; see [CODE_SIGNING.md](CODE_SIGNING.md)). Download the draft's `-Guncelleme.zip`, sign it on your PC with `go run ./cmd/signupdate sign <key.txt> <zip>`, upload the `.sig` to the draft and publish.

## Known limits


- The registry backup only covers HKEY_CURRENT_USER keys (writing HKLM needs administrator permission).
- Since the exe isn't code-signed, Windows SmartScreen may warn on first launch: "More info → Run anyway".
- Friends and chat need a working Firebase project and security rules (setup above). The free plan has a limit of 100 simultaneous connections.
- In Play Together with 3 or more people, guests connect only to the host (star): games where the host is the server work; old games where everyone connects to everyone (e.g. Warcraft III, the old Age of Empires II) may have trouble with 3+ people. While a session is open, discovering devices at home (Chromecast, printers) may not work.
- This version was built and tested for Windows on Linux: core tests, the UI preview, exe resource checks. We'll fix whatever comes up on real Windows together; the `run-dev.bat` console is very useful for debugging.
