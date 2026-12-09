<p align="center">
  <img src="docs/img/banner.webp" alt="SaveHarbor" width="860">
</p>

<p align="center">
  <b>A free game library for Windows that keeps your saves safe.</b><br>
  SaveHarbor finds every game on your PC, tracks your play time and backs up your save files to your own Google Drive,
  so a reinstall, a new PC or a dead disk never costs you your progress.
</p>

<p align="center">
  <a href="https://github.com/mehmetonurlu/saveharbor/releases/latest/download/SaveHarbor-Setup.exe"><img src="docs/img/btn-download.png" height="52" alt="Download SaveHarbor for Windows"></a>
  &nbsp;
  <a href="https://mehmetonurlu.github.io/saveharbor/"><img src="docs/img/btn-website.png" height="52" alt="Website"></a>
  &nbsp;
  <a href="https://github.com/mehmetonurlu/saveharbor/releases"><img src="docs/img/btn-releases.png" height="52" alt="All releases"></a>
</p>

<p align="center">Windows 10/11, 64-bit. Free, no ads, no account of its own.</p>

<p align="center">
  <img src="docs/img/library-en.webp" alt="SaveHarbor library: the last played game, recent games and the game grid with store and cloud badges">
</p>

## What it does

<table>
<tr>
<td width="50%"><img src="docs/img/game-en.webp" alt="A game page with Play and Save buttons, play time, last backup and Google Drive status"></td>
<td>

### One library for every store
Steam, Epic Games, EA app, Ubisoft Connect, GOG, Battle.net, Riot, Xbox / Game Pass, Minecraft (Java) and games you add yourself. Covers and game info come from the Steam store. Games launch through their own store, so nothing gets in the way of copy protection.

**Play time** is counted even if you start a game outside SaveHarbor, and Steam's own play time is imported.

</td>
</tr>
<tr>
<td width="50%"><img src="docs/img/saves-en.webp" alt="The save timeline: every backup on this PC and on Drive, with play time, reason and a screenshot"></td>
<td>

### Saves, caught the moment the game writes them
SaveHarbor finds each game's save folder and watches it only while the game runs. When the game saves, the folder is zipped, checked and uploaded to **your own Google Drive**.

The **save timeline** lists every backup with the play time at that point and a small screenshot. Go back to any of them; your current save is backed up first, and a restore can be undone for a day.

Downloads from Drive are never automatic. If another PC has a newer save, SaveHarbor asks which one should continue.

</td>
</tr>
<tr>
<td width="50%"><img src="docs/img/friends-en.webp" alt="Friends: who is in game and for how long, chats and group chats"></td>
<td>

### Friends, chat and Play Together
Add friends by code or email, see who is playing what, and chat one-on-one or in groups.

**Play Together** *(beta)* connects you and a friend over an encrypted virtual LAN, like Hamachi, so LAN games see each other.

</td>
</tr>
</table>

Also: **mod management** (turn mods on and off, install from zip/7z/rar), backups for games that **save to the registry**, **self-updates** that are signed and never install while you play, and an **English and Turkish** interface.

<sub>Screenshots show invented sample games with original artwork. In the app, covers come from each game's Steam store page.</sub>

The full feature list is in **[docs/FEATURES.md](docs/FEATURES.md)**.

## Install

1. Download [**SaveHarbor-Setup.exe**](https://github.com/mehmetonurlu/saveharbor/releases/latest/download/SaveHarbor-Setup.exe) and run it. The setup wizard asks for your language and how your library should be built.
2. The app isn't code-signed yet, so Windows SmartScreen may warn you: click **More info → Run anyway**. Code signing through SignPath Foundation is being set up; see the [Code signing policy](CODE_SIGNING_POLICY.md).
3. In SaveHarbor, click **Sign in with Google** to turn on Drive backups and friends. Without signing in, saves are still backed up on your PC.

Installed copies update themselves. Installing over an older version keeps your library, settings and backups.

## Your data

- **On your PC:** your game list, play time, settings and local backups, in `%APPDATA%\SaveHarbor`. Your Google sign-in is encrypted with Windows' own DPAPI.
- **In your Google Drive:** your save backups, in a folder named `SaveHarbor-Don't Delete`. SaveHarbor can only see the files it created; the rest of your Drive is off limits.
- **In SaveHarbor's Firebase database:** only what friends and chat need (display name, profile photo, friend code, friend list, the game you're playing, messages), and only after you sign in.

SaveHarbor has no servers of its own and sells no data. Details: [Privacy Policy](https://mehmetonurlu.github.io/saveharbor/gizlilik.html#en) · [Terms of Service](https://mehmetonurlu.github.io/saveharbor/kosullar.html#en).

## Build from source

All you need is [Go](https://go.dev/dl/) 1.24 or newer. Every dependency is in `third_party/`, so it builds offline.

```bat
git clone https://github.com/mehmetonurlu/saveharbor.git
cd saveharbor
copy cmd\saveharbor\google_client.example.json cmd\saveharbor\google_client.json
copy cmd\saveharbor\firebase_config.example.json cmd\saveharbor\firebase_config.json
build.bat
```

The installer appears in `dist\SaveHarbor-Setup.exe`. On Linux or macOS use `./build.sh`. Run the tests with `go test ./internal/...`.

Setting up your own Google and Firebase projects, the folder layout, how it works, working on the UI in a browser and publishing a release: **[docs/DEVELOPMENT.md](docs/DEVELOPMENT.md)**. Release notes: **[docs/CHANGELOG.md](docs/CHANGELOG.md)**.

## Code signing policy

Free code signing provided by [SignPath.io](https://about.signpath.io/), certificate by [SignPath Foundation](https://signpath.org/) (being set up). Releases are built from this repository by GitHub Actions and every signing is approved by hand. Committers, reviewers and approvers: [Mehmet Onurlu](https://github.com/mehmetonurlu). What's signed, how and the privacy policy: **[CODE_SIGNING_POLICY.md](CODE_SIGNING_POLICY.md)**.

## Reporting problems

Open an [issue](https://github.com/mehmetonurlu/saveharbor/issues), or use **Settings → About → Report a problem** in the app: it prepares a report with your user name, PC name and email removed.

## License

Copyright © 2026 Mehmet Onurlu. SaveHarbor is free software under the [GNU General Public License v3.0](LICENSE), with the additional terms in [ADDITIONAL-TERMS.md](ADDITIONAL-TERMS.md): anyone who distributes it or a version based on it must share the full source under the same terms, keep the credit *"Based on SaveHarbor by Mehmet Onurlu"*, mark their version as modified, and use their own name and logo. Bundled open-source components and their licenses: [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md).

---

<p align="center"><b>Türkçe</b></p>

**SaveHarbor**, Windows için ücretsiz bir oyun kütüphanesi. Bilgisayarındaki bütün oyunları bulur, oynama süreni tutar ve save dosyalarını **kendi Google Drive'ına** yedekler; oyunu silsen ya da bilgisayar değiştirsen bile save'in seni bekler. Arkadaşlarını ekleyip kimin ne oynadığını görebilir, sohbet edebilirsin.

[**SaveHarbor-Setup.exe'yi indir**](https://github.com/mehmetonurlu/saveharbor/releases/latest/download/SaveHarbor-Setup.exe) · [Türkçe site](https://mehmetonurlu.github.io/saveharbor/?lang=tr) · [Gizlilik Politikası](https://mehmetonurlu.github.io/saveharbor/gizlilik.html)

Lisans: GNU GPL v3 ve [ek şartlar](ADDITIONAL-TERMS.md#türkçe-özet). Dağıtan herkes kaynak kodunu aynı şartlarla vermeli, Mehmet Onurlu ve SaveHarbor atfını korumalı, değiştirdiği sürüme kendi adını ve logosunu vermelidir.
