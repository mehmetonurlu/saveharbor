# SaveHarbor release notes

[← Back to the README](../README.md)


**Next version (not released yet)** — games inside emulators
- **Every game you played in an emulator is its own card:** Eden, Citron, Sudachi, yuzu, Ryujinx (Switch), RPCS3 (PS3), PPSSPP (PSP), Vita3K (PS Vita), shadPS4 (PS4), Cemu (Wii U), Azahar / Citra / Lime3DS (3DS), Xenia (Xbox 360), Dolphin (GameCube/Wii), RetroArch, DuckStation (PS1), mGBA, melonDS and Project64. Only games with a save are added. Names come from the game's own data where there is one (PARAM.SFO, Wii banner, GameCube save comment, Cemu's title list, Ryujinx's game list) or from the ROM file name (Switch `Name [TitleID].nsp`, RetroArch, mGBA, melonDS); otherwise the card is named "<console> · <title ID>" and can be renamed.
- **One card for emulators that keep every game in one file:** PCSX2 memory cards, DuckStation's shared card, Dolphin's `.raw` cards and the xemu hard disk (automatic backup starts off for xemu: the disk can be large).
- **Playing:** the emulator's window title picks the card (game name or code); a shared card counts while its emulator is open. Portable emulators (RPCS3, RetroArch zip…) are learned the first time they run (`settings.emuExes`). When an emulator closes, only the emulators are scanned again, so a game you just started appears without a full scan.
- **Drive:** each game has its own key, `emu:<emulator>:<code>`. Switch, Ryujinx and other per-game save folders are restored into this PC's own folder for that game, even if the profile ID or save slot number is different here.
- **Play:** Switch emulators, Ryujinx, mGBA and melonDS open the game directly when the ROM is known; the rest open the emulator.

**1.2.0** — Minecraft instances from Prism, MultiMC, CurseForge and other launchers
- **Every played instance is its own card:** instances from Prism Launcher (`%APPDATA%\PrismLauncher\instances`, or the folder set in Prism's settings), CurseForge (`%USERPROFILE%\curseforge\minecraft\Instances`), Modrinth App (`%APPDATA%\ModrinthApp\profiles`, formerly `com.modrinth.theseus`), ATLauncher and GDLauncher are found by the scan; MultiMC, portable Prism and launchers that aren't listed are learned the first time their game runs and remembered (`settings.mcRoots`, `settings.mcDirs`). Only instances that were played at least once are added (Prism/MultiMC `lastLaunchTime`/`totalTimePlayed`, CurseForge `lastPlayed`, or a `logs/latest.log` or world in the game folder). Cards are named "Minecraft · <instance name>" and show a launcher badge. The `.minecraft` card is unchanged; the old "only one Minecraft" rule now only applies to cards without a launcher.
- **Playing:** the game's `--gameDir` picks the card. Prism and MultiMC don't pass it (they hand the game its arguments through stdin), so the instance is taken from `-Djava.library.path=<instance>/natives` (8.3 short paths are expanded) and `org.prismlauncher.EntryPoint` / `org.multimc.EntryPoint` count as the Minecraft client. A folder that doesn't match a card is added and then gets the time; the default card only gets time when the game folder can't be read at all.
- **Drive:** each instance has its own key, `mc:<launcher>:<instance folder>` (`Game.cloudKey`), and its folder is only looked up by that key (not by name). Everything else (per-world backups, version folders, the 20-backup limit, pinning, conflict checks) is the same as for `.minecraft`.
- **Play:** Prism `--launch <id>`, MultiMC `-l <id>`; other launchers are opened as they are.
- **Moving from 1.1.1:** a card 1.1.1 added as "Minecraft" for an instance (because there was no `.minecraft`) is renamed after the instance and keeps its old Drive key, so its folder and backups stay. If a `.minecraft` card is added later it gets the key `mc:default` so the two never share a folder. Play time 1.1.1 counted for instances stays on the Minecraft card.

**1.1.1** — Minecraft launchers don't count as playing, delete backups from the timeline, signed builds on GitHub
- **Minecraft: only the game counts, not the launcher.** Play time starts when the Java game opens and stops when it closes; the official Minecraft Launcher (including the Xbox app / Microsoft Store one), TLauncher, SKlauncher, Prism Launcher, MultiMC, Modrinth App, Lunar Client and other launchers never count as playing on their own.
- **Minecraft is found more reliably:** if the game's command line can't be read the moment it starts, SaveHarbor tries again on the next checks instead of ignoring that game until it closes. As a fallback, a window titled like "Minecraft 26.4" or "Minecraft* 1.21.4 - Singleplayer" also counts, so a game started some other way isn't missed. "Minecraft Launcher" and Bedrock's "Minecraft" window don't match.
- **Delete a backup from the save timeline:** a trash button on every row. If the backup is on this PC and on Drive, choose **From this PC**, **From Drive** or **From both**. The Drive copy goes to Drive's trash (you can bring it back from there for 30 days); the copy on this PC is deleted for good. Pinned backups can't be deleted until they're unpinned, and deleting the newest backup on Drive warns that your other PCs will see the one before it as the newest.
- **Builds on GitHub Actions:** pushing a `v*` tag builds SaveHarbor on GitHub's own machines, runs the tests and attaches the setup and update package to a draft release. Windows code signing through the SignPath Foundation's free open-source program is built in and switches on once the project is approved (see `docs/CODE_SIGNING.md`).

**1.1.0** — profiles, a showcase of your games, click-to-chat, spam protection and calmer motion
- **Profiles:** everyone has a public profile with a one-line bio (up to 100 characters, no links) and up to 6 showcased games with their play time. Open someone's profile from the ⋯ menu, by clicking the name or photo at the top of a chat, or from a friend request. Your own profile and bio are edited on the Profile page; "See how others see it" opens it as others see it. Profiles are visible to anyone signed in to SaveHarbor. Stored in their own place (`prof/<uid>`) so older versions can't overwrite them.
- **Showcase from the library:** hover over a game and press **Showcase** (or right-click → Showcase on your profile); the button then reads "On your profile" and a small badge stays on the card. A showcased game's time is updated on your profile when you close it (only ever upward, so a second PC with less time doesn't lower it). Hidden games can't be showcased.
- **Click a friend to chat:** a left click anywhere on a friend's row opens your chat with them; the buttons on the row and the right-click menu work as before.
- **Message limit and spam protection:** messages can be up to 500 characters (a counter appears near the limit). Sending more than 8 messages in 10 seconds, or the same message 3 times in a row, means a short wait that grows each time: 5 s → 30 s → 5 min → 1 h → 24 h. 30 minutes without hitting the limit resets it. Normal fast chatting never hits it. Waits of 5 minutes or more are also stored on the server (`rl/<uid>`): the database rules refuse messages until they end, and they survive a restart.
- **Account bans:** the database rules refuse requests, messages, groups and profile changes from an account listed under `ban/<uid>` (set by the project owner).
- **Lighter on the free Firebase plan:** when the live connection can't be opened (for example the free plan's 100-connection limit is full), SaveHarbor now checks every 60 seconds (20 while a chat is open) instead of every 15. Each check downloads the whole friends list, so the old pace could use up the monthly download quota.
- **Play Together:** more services that games never use are blocked through the tunnel (FTP, SSH, Telnet, printers, VNC, common databases, UPnP host, Hyper-V console, Delivery Optimization). Game ports are untouched. The invite card reminds you to only play with people you trust and never to run a file someone sent you.
- **Calmer motion in the Harbor theme:** shorter, quieter page transitions without pieces sliding in from every side, no more pulsing "Playing" badge or glowing play button, cards lift less on hover, dialogs and toasts appear faster.
- **Library cards without a cover:** the game's name moves up when you hover, so the Play button no longer covers it.
- Includes 1.0.1 (programs that aren't games stay out of "playing", hidden games stay private), which wasn't released separately.

**1.0.1** — programs that aren't games stay out of "playing", hidden games stay private
- **One list of programs that aren't games** (`internal/core/nongame.go`): exe names, Steam appids (Wallpaper Engine, Lossless Scaling, Soundpad, OBS Studio, 3DMark, Blender), Xbox system packages (Xbox app, Game Bar, Gaming Services, Microsoft Store), publishers (Microsoft, NVIDIA, Google… only when the folder shows no strong sign of a game) and display names (Microsoft 365, OneDrive, GameInput, browsers, chat, office, antivirus, cloud, developer tools). It's used when scanning, when deciding whether a game is running, when telling friends what you play and when a friend's status arrives.
- Names that are also everyday words (Copilot, Audacity, Parsec, Postman, Vivaldi, Game Bar) only match on their own or followed by a version number, so a game called "Copilot Sim" is still a game.
- `\Microsoft …` folders (Office, OneDrive, GameInput…) are no longer scanned; Microsoft Games, Microsoft Studios and Flight Simulator still are. Services whose exe ends in "Svc" never count as a running game.
- Entries added by mistake earlier move to Settings → Removed from the library with their playtime and can be brought back. Games you added yourself, brought back, favorited, renamed or gave a save folder are never touched; a game you brought back keeps being updated by scans.
- **Hidden games:** playtime still counts, but friends don't see you playing them and Play Together doesn't use them. Hiding a running game updates your status right away. The hide menu and message say so.
- **Friends on an older version:** if they broadcast one of these programs as "playing", you get no notification and they show as online.
- Xbox games whose name can't be read use the Start menu name instead of a package ID.

**1.0.0** — Harbor theme, colors of your own, and everything from 0.9.6
- **Harbor theme:** Settings → Appearance switches SaveHarbor to a navy-and-teal look with rounded cards, the Inter font, an icon-only rail with a gliding highlight, your account in the top bar and thin sea lines at the bottom of the window. Motion is calm: pages and side panels slide in once, dialogs and toasts fade, the tab underline glides. Windows' "Show animations" setting turns motion off. Switching shows a short curtain with the new logo.
- **The program changes, not just the page:** window and tray icon, title bar colors, notification cards (rounded in Harbor) and SaveHarbor's icon on the desktop, Start menu, a pinned taskbar shortcut and Settings → Apps follow the theme. The exe carries both icons; the setup wizard keeps the chosen one, and SaveHarbor restores it at start if a shortcut was rewritten.
- **Colors in both themes:** six presets per theme, or pick the accent, secondary and background colors by hand with a live preview. Each theme keeps its own colors; backgrounds stay dark, light accents get dark button text, error messages stay red.
- Classic looks exactly as before unless you change its colors. Nothing about features, data or saves depends on the theme.
- `tools/make_assets.py` draws the Harbor icon too (second icon group in the exe), `tools/ui_preview.py` remembers the theme (`&theme=harbor`).
- Includes all of 0.9.6 (Minecraft worlds by version, pinned backups, a limit per game, reliability fixes). The Harbor theme was tried out as a separate 0.9.6 build that never went public; 1.0.0 brings both together.

**0.9.6** — Minecraft worlds by version, pinned backups, a limit per game
- **Every Minecraft world on its own:** worlds are backed up separately and kept on Drive in a folder for the game version they were last played in (`Minecraft / v1.21.4 / My World /`), with the version, the world's name and the date and time in the file name (`minecraft-v1.21.4-My World-2026-12-10_10-29-05.zip`). Two worlds both called "My World" never mix, not even when two PCs each have a different "New World": a world is known by its folder and its seed.
- **Pick the version, then the world:** the Save button asks which version, which world and which backup to download; the save timeline has the same filters, and a single world can be backed up by hand. Restoring replaces only that world, after backing up its current state; your other worlds aren't touched.
- **Pin backups:** a pinned backup is never deleted automatically, on this PC or on Drive, and other PCs see the pin.
- **A backup limit for each game:** Minecraft keeps 20 per world in each version, other games the number in Settings (10); every game can have its own. Pinned backups count toward the limit by default: you're warned when they get within 3 of it, and once all are pinned no new backup is taken. Or let pinned backups not count and pin as many as you like (SaveHarbor then warns when Drive is nearly full).
- **Export:** save a copy of any backup to a folder on your PC.

**0.9.5** — The library choice reaches everyone
- **Asked on updates too:** 0.9.3 asked how the library should be built only on new installs, so most people (who update in the app or run setup over an existing install) never saw it and their library kept filling up with every program found. The setup wizard now shows the Library step on updates as well, with the current setting picked (the recommended "I'll build my library myself" when it was never chosen), and a SaveHarbor that updated itself asks once on its next start.
- **Start your library over:** picking "I'll build my library myself" over a library that filled up on its own moves its games to the **Add game** list instead of deleting them. Each keeps its play time, save folders, backups and Drive folder, and comes back exactly as it was when ticked. Favorites, games added by hand and a game that's running stay in the library. The list shows each game's play time and whether its saves are backed up.
- **Settings → Game folders:** switching to "I'll build my library myself" asks whether to keep the current games or move them to the list, **Pick my games again** starts over any time, and switching to automatic brings every game back.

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
