#!/usr/bin/env python3
# SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
# https://github.com/mehmetonurlu/saveharbor
# SPDX-License-Identifier: GPL-3.0-only
# Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
# and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.
"""UI preview server (for development).

Opens the interface in a browser with fake data, no Windows needed:
    python tools/ui_preview.py      ->  http://127.0.0.1:47900/?t=x   (Turkish: &lang=tr, Harbor theme: &theme=harbor)
Images are abstract placeholders drawn with Pillow (not real game art).
"""
import io
import json
import os
import random
import sys
from datetime import datetime, timedelta, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
WEB = os.path.join(ROOT, "cmd", "saveharbor", "web")
PORT = int(sys.argv[1]) if len(sys.argv) > 1 else 47900

now = datetime.now(timezone.utc)
iso = lambda d: d.isoformat().replace("+00:00", "Z")
ZERO = "0001-01-01T00:00:00Z"


def game(i, name, src, play, last, imgs, rules=1, cloud=0, **kw):
    g = dict(id="g%02d" % i, name=name, nameSource="steam", installDir="D:\\GOG Games\\" + name,
             exe="D:\\GOG Games\\%s\\%s.exe" % (name, name.split(":")[0].replace(" ", "")), args="", source=src,
             description="", developers=[], publishers=[], genres=[], release="", metacritic=0,
             images={k: True for k in imgs}, imgRev=1, metaSource="steam" if imgs else "",
             playSeconds=play, lastPlayed=iso(now - last) if last is not None else ZERO,
             addedAt=iso(now - timedelta(days=30 - i)), store={"gog": "gog"}.get(src, ""), launchUri="", playSource="", cloudRestore=False, favorite=False, hidden=False, missing=False,
             saveRules=["<home>/Saved Games/X"] * rules, userRules=[], ignoredRules=[], saveRulesSource="db",
             manifestName=name, autoBackup=True, lastBackupAt=iso(now - timedelta(hours=3)) if rules else ZERO,
             lastBackupHash="", lastBackupFile="", pendingUpload=False,
             lastUploadAt=iso(now - timedelta(hours=3)) if cloud else ZERO, cloudCount=cloud,
             cloudLatest=ZERO, cloudChecked=ZERO, modFolders=["archive\\pc\\mod"] if i == 1 else [])
    g.setdefault("store", "")
    g.update(kw)
    return g


GAMES = [
    game(1, "Cyberpunk 2077", "gog", 312 * 3600 + 1200, timedelta(hours=20), ["cover", "hero", "logo", "header"], cloud=4,
         developers=["CD PROJEKT RED"], publishers=["CD PROJEKT RED"], genres=["RPG"], release="10 Ara 2020", metacritic=86,
         description="Cyberpunk 2077, güç, lüks ve vücut modifikasyonuna takıntılı bir megalopol olan Night City'de geçen açık dünya bir aksiyon-macera RPG'sidir.",
         favorite=True),
    game(2, "The Witcher 3: Wild Hunt", "steam", 141 * 3600, timedelta(days=3), ["cover", "hero", "header"], cloud=2, store="steam", launchUri="steam://rungameid/292030", playSource="steam"),
    game(3, "Hollow Knight", "steam", 38 * 3600 + 600, timedelta(days=9), ["cover", "header"], cloud=1, pendingUpload=True, store="steam", playSource="steam"),
    game(4, "Disco Elysium", "epic", 22 * 3600, timedelta(days=40), ["cover", "header"], store="epic"),
    game(5, "Stardew Valley", "folder", 0, None, ["icon"], rules=0),
    game(6, "Kendi Oyunum", "manual", 1500, None, [], rules=0),
    game(7, "Baldur's Gate 3", "steam", 95 * 3600, timedelta(days=14), ["cover", "header"], cloud=3, store="steam", playSource="steam", cloudRestore=True),
    game(9, "Star Wars Jedi: Survivor", "registry", 31 * 3600, timedelta(days=60), ["cover"], store="ea"),
    game(10, "Assassin's Creed Mirage", "ubisoft", 18 * 3600, timedelta(days=90), ["cover"], store="ubisoft"),
    game(8, "Frostpunk", "gog", 12 * 3600, None, ["cover"], missing=True),
    # 0.9.6: Minecraft: yedekler sürüm ve dünya bazında
    game(11, "Minecraft", "minecraft", 64 * 3600, timedelta(hours=5), ["icon"], cloud=9, installDir="C:\\Users\\Mehmet\\AppData\\Roaming\\.minecraft",
         saveRules=["<base>/saves"]),
    # 1.2: Minecraft instance'ları: her biri ayrı kart, launcher rozetiyle
    game(12, "Minecraft · All the Mods 9", "minecraft", 27 * 3600, timedelta(days=1), ["icon"], cloud=3,
         installDir="C:\\Users\\Mehmet\\AppData\\Roaming\\PrismLauncher\\instances\\atm9\\minecraft", saveRules=["<base>/saves"],
         exe="C:\\Users\\Mehmet\\AppData\\Local\\Programs\\PrismLauncher\\prismlauncher.exe", args='--launch "atm9"',
         nameSource="minecraft", mcLauncher="prism", mcInstance="atm9", cloudKey="mc:prism:atm9"),
    game(13, "Minecraft · Better MC", "minecraft", 9 * 3600, timedelta(days=6), ["icon"], cloud=1,
         installDir="C:\\Users\\Mehmet\\curseforge\\minecraft\\Instances\\Better MC", saveRules=["<base>/saves"],
         exe="C:\\Users\\Mehmet\\AppData\\Local\\Programs\\CurseForge Windows\\CurseForge.exe",
         nameSource="minecraft", mcLauncher="curseforge", mcInstance="Better MC", cloudKey="mc:curseforge:better mc"),
]
# Minecraft: dünyalar (klasör, ad, sürüm) ve yedekleri. "My World" iki tane: ad aynı, klasör farklı.
MC_WORLDS = [("Benim Dunyam", "Benim Dunyam", "v1.21.4"), ("New World", "My World", "v1.21.4"), ("New World (1)", "My World", "v1.21.4"),
             ("Hardcore", "Hardcore", "v1.20.1")]
MC_PINS = {"mc-0-0.zip", "mc-0-2.zip"}


def mc_backups(cloud=False):
    out = []
    for wi, (folder, name, ver) in enumerate(MC_WORLDS):
        for i in range(5 if wi == 0 else 2):
            nm = "mc-%d-%d.zip" % (wi, i)
            b = dict(name=nm, created=iso(now - timedelta(hours=1 + i * 7 + wi * 3)), size=31_000_000 - i * 400_000, hash="m%d-%d" % (wi, i),
                     machine="LAPTOP-WORK" if i else "DESKTOP-HOME", play=64 * 3600 - i * 7000, version=ver, world=folder, worldName=name, seed="a1b2c%d" % wi, pinned=nm in MC_PINS)
            if cloud:
                b["id"] = "cm%d%d" % (wi, i) + "x" * 10
            else:
                b.update(files=1840, reason="oyun-ici" if i % 2 else "auto", shot=False)
            out.append(b)
    # Benim Dunyam'ın eski sürümde (v1.20.1) oynandığı zamandan kalan yedekler
    for i in range(3):
        b = dict(name="mc-old-%d.zip" % i, created=iso(now - timedelta(days=20 + i)), size=22_000_000, hash="mo%d" % i, machine="LAPTOP-WORK",
                 play=30 * 3600, version="v1.20.1", world="Benim Dunyam", worldName="Benim Dunyam", seed="a1b2c0", pinned=False)
        if cloud:
            b["id"] = "cmo%d" % i + "x" * 10
        else:
            b.update(files=1200, reason="auto", shot=False)
        out.append(b)
    if cloud:  # başka bilgisayarda aynı klasör adlı ("New World") ama başka bir dünya
        out.append(dict(id="cnw" + "x" * 10, name="minecraft-v1.21.4-Kale-2026-12-09_21-00-00.zip", created=iso(now - timedelta(hours=14)), size=18_000_000, hash="nw",
                        machine="DESKTOP-HOME", play=12 * 3600, version="v1.21.4", world="New World", worldName="Kale", seed="ffee01", pinned=False))
    if cloud:  # 0.9.6'dan önceki, bütün dünyaları kapsayan yedek
        out.append(dict(id="cleg" + "x" * 10, name="Minecraft_2026-11-02_20-10-00.zip", created=iso(now - timedelta(days=38)), size=60_000_000, hash="leg", machine="LAPTOP-WORK", play=20 * 3600))
    return sorted(out, key=lambda b: b["created"], reverse=True)
if "conflict" in sys.argv:  # 0.9.1: Drive'da başka bilgisayardan daha yeni save
    GAMES[0]["conflict"] = dict(id="c9", name="Cyberpunk 2077_2026-12-05_22-10-04.zip", created=iso(now - timedelta(hours=5)), machine="DESKTOP-SALON",
                                size=47_000_000, hash="h9", localAt=iso(now - timedelta(minutes=40)), found=iso(now), notified=True)
STATE = dict(games=GAMES, settings=dict(libraryFolders=["D:\\Oyunlar"], keepBackups=10, autoBackup=True,
             checkCloudBeforePlay=True, onlineMeta=True, maxBackupMB=1024, googleClientId="", googleClientSecret="",
             trayHintShown=False, closeToTray=True, liveBackup=True, welcomeShown="welcome" not in sys.argv, manifestUpdated=iso(now - timedelta(days=2))),
             google=dict(configured=True, embedded=True, signedIn="out" not in sys.argv, driveOk="nodrive" not in sys.argv, email="mehmet@example.com", name="Mehmet Onurlu", photo="", folder="SaveHarbor-Don't Delete"),
             profile=dict(sub="1", email="mehmet@example.com", name="Mehmet Onurlu", given="Mehmet", photoUrl="", photoRev=0,
                          created=iso(now - timedelta(days=12)), lastLogin=iso(now), logins=3),
             rev=1, version="1.0.0", stores={"steam": "Steam", "epic": "Epic Games", "ea": "EA", "ubisoft": "Ubisoft", "gog": "GOG", "battlenet": "Battle.net", "xbox": "Xbox", "riot": "Riot Games"}, manifest=dict(count=19873, updated=iso(now - timedelta(days=2))), autostart=True,
             dataDir="C:\\Users\\Mehmet\\AppData\\Roaming\\SaveHarbor",
             launch="archive" if "archive" in sys.argv else "portable" if "portable" in sys.argv else "installed",  # 0.8.2
             setupUrl="https://github.com/mehmetonurlu/saveharbor/releases/latest/download/SaveHarbor-Setup.exe",
             crash=dict(file="crash-2026-12-05_23-11-02.txt", at=iso(now - timedelta(hours=4)), summary="panic: runtime error: index out of range [3] with length 3") if "crash" in sys.argv else None,
             sentry="sentry" in sys.argv)
# 0.9.3: "manual" = the user builds the library (found games wait under "Add game"); "empty" = no games yet.
FOUND = [dict(id="f1", name="Baldur's Gate 3", store="steam", dir="D:\\SteamLibrary\\steamapps\\common\\Baldurs Gate 3"),
         dict(id="f2", name="Hades II", store="epic", dir="C:\\Program Files\\Epic Games\\Hades2"),
         dict(id="f3", name="Disco Elysium", store="gog", dir="C:\\GOG Games\\Disco Elysium"),
         dict(id="f4", name="Hollow Knight", store="", dir="D:\\Oyunlar\\Hollow Knight"),
         dict(id="f5", name="Forza Horizon 5", store="xbox", dir="C:\\XboxGames\\Forza Horizon 5\\Content"),
         # 0.9.5: a game set aside when the library was started over keeps its record
         dict(id="f6", name="Counter-Strike 2", store="steam", dir="D:\\SteamLibrary\\steamapps\\common\\Counter-Strike Global Offensive", playSeconds=410 * 3600, saves=False),
         dict(id="f7", name="Battlefield 1", store="ea", dir="C:\\Program Files\\EA Games\\Battlefield 1", playSeconds=52 * 3600 + 1200, saves=True),
         # 1.2: a Minecraft instance waits here in a manual library
         dict(id="f8", name="Minecraft · Fabulously Optimized", store="", dir="C:\\Users\\Mehmet\\AppData\\Roaming\\ModrinthApp\\profiles\\Fabulously Optimized", mcLauncher="modrinth")] if "manual" in sys.argv or "ask" in sys.argv else []
# "ask": the library was never set up (updated from before 0.9.5), so the app asks once
STATE["settings"]["libraryMode"] = "manual" if "manual" in sys.argv else "" if "ask" in sys.argv else "auto"
if "empty" in sys.argv:
    STATE["games"] = []
STATE["found"] = len(FOUND)
REMOVED = [dict(dir="C:\\Program Files\\Adobe\\Adobe Photoshop 2024", name="Adobe Photoshop 2024"), dict(dir="D:\\SteamLibrary\\steamapps\\common\\Blender", name="Blender")]

PALETTES = [((200, 30, 50), (20, 220, 230)), ((40, 60, 90), (200, 170, 90)), ((20, 30, 60), (120, 160, 220)),
            ((90, 40, 30), (230, 140, 60)), ((30, 80, 40), (200, 220, 120)), ((60, 20, 70), (230, 90, 160))]


def make_image(gid, kind):
    from PIL import Image, ImageDraw, ImageFilter
    random.seed(gid + kind)
    a, b = PALETTES[int(gid[1:]) % len(PALETTES)]
    size = {"cover": (600, 900), "hero": (1920, 620), "header": (460, 215), "logo": (640, 200), "icon": (64, 64)}[kind]
    if kind == "logo":
        im = Image.new("RGBA", size, (0, 0, 0, 0))
        d = ImageDraw.Draw(im)
        d.rectangle([0, 60, 520, 140], fill=(*b, 255))
        d.rectangle([0, 150, 380, 170], fill=(*a, 255))
    elif kind == "icon":
        im = Image.new("RGBA", size, (0, 0, 0, 0))
        d = ImageDraw.Draw(im)
        d.ellipse([6, 6, 58, 58], fill=(*b, 255))
        d.rectangle([24, 20, 40, 44], fill=(*a, 255))
    else:
        im = Image.new("RGB", size)
        d = ImageDraw.Draw(im)
        w, h = size
        for y in range(h):
            t = y / h
            d.line([(0, y), (w, y)], fill=tuple(int(a[i] * (1 - t) * 0.6 + 10 * t) for i in range(3)))
        for _ in range(18):
            x, y, r = random.randint(0, w), random.randint(0, h), random.randint(w // 20, w // 4)
            c = tuple(min(255, int(v * random.uniform(0.4, 1.1))) for v in (b if random.random() > .5 else a))
            d.ellipse([x - r, y - r, x + r, y + r], fill=c)
        im = im.filter(ImageFilter.GaussianBlur(radius=max(4, w // 60)))
    buf = io.BytesIO()
    im.save(buf, "PNG")
    return buf.getvalue()


def detail(gid):
    g = next(x for x in GAMES if x["id"] == gid)
    if g["source"] == "minecraft":
        pins = 20 if "full" in sys.argv else 17
        return dict(game=g, rules=[dict(rule="<base>/saves", source="db", ignored=False, display=g["installDir"] + "\\saves", resolved=[g["installDir"] + "\\saves"])],
                    backups=mc_backups(), local=dict(files=8120, size=310_000_000, newest=iso(now - timedelta(hours=5))), watch=dict(active=False, dirs=0),
                    worlds=[dict(folder=f, name=n, version=v, seed="a1b2c%d" % i, mod=iso(now - timedelta(hours=5 + i))) for i, (f, n, v) in enumerate(MC_WORLDS)],
                    limits=dict(limit=20, custom=0, default=20, pinsOutside=False, slots=True, warnMargin=3,
                                buckets=[dict(bucket="v1.21.4/benim dunyam", pinned=pins if "warn" in sys.argv or "full" in sys.argv else 2,
                                              warn="warn" in sys.argv or "full" in sys.argv, full="full" in sys.argv)]))
    rules = [dict(rule=r, source="db", ignored=False, display="C:\\Users\\Mehmet\\Saved Games\\CD Projekt Red\\Cyberpunk 2077",
                  resolved=["C:\\Users\\Mehmet\\Saved Games\\CD Projekt Red\\Cyberpunk 2077"]) for r in g["saveRules"]]
    reasons = ["geri-yukleme-oncesi", "oyun-ici", "auto", "oyun-ici", "auto", "manual"] if "undo" in sys.argv else ["oyun-ici", "auto", "oyun-ici", "auto", "manual", "auto"]
    backups = [dict(name="b%d.zip" % i, created=iso(now - timedelta(days=(i // 2) * 2 + (1 if i > 3 else 0), hours=1 + i * 2, minutes=13 * i)), size=48_000_000 - i * 900_000,
                    files=212, reason=reasons[i], hash="h%d" % i if i < 3 else "", machine="LAPTOP-OFIS", play=g["playSeconds"] - i * 9000, shot=i != 2)
               for i in range(6)] if g["saveRules"] else []
    return dict(game=g, rules=rules, backups=backups, local=dict(files=214, size=49_100_000, newest=iso(now - timedelta(hours=20))),
                watch=dict(active="run" in sys.argv and gid == "g07", dirs=2), worlds=[],
                limits=dict(limit=10, custom=0, default=10, pinsOutside=False, slots=False, warnMargin=3, buckets=[]))


def compare(gid):
    g = next(x for x in GAMES if x["id"] == gid)
    if g["source"] == "minecraft":
        ws, seen = [], set()
        for b in mc_backups(True):
            if not b.get("world") or (b["version"], b["world"], b["seed"]) in seen:
                continue
            seen.add((b["version"], b["world"], b["seed"]))
            local = next((w for w in MC_WORLDS if w[0] == b["world"]), None)
            st = "noLocal" if not local else "otherWorld" if b["seed"] == "ffee01" else "otherVersion" if local[2] != b["version"] else "cloudNewer" if b["world"] == "New World" else "same"
            ws.append(dict(version=b["version"], world=b["world"], worldName=b["worldName"], seed=b["seed"], latest=b, count=2,
                           localVersion=local[2] if local else "", localName=local[1] if local else "", localNewest=iso(now - timedelta(hours=6)), state=st))
        return dict(signedIn=True, hasRules=True, slots=True, worlds=ws, state="cloudNewer", localFiles=0, localNewest=ZERO)
    if not g["saveRules"]:
        return dict(signedIn=True, hasRules=False, state="none", localFiles=0, localNewest=ZERO)
    if not g["cloudCount"]:
        return dict(signedIn=True, hasRules=True, state="none", localFiles=12, localNewest=iso(now - timedelta(days=1)))
    state = {"g01": "cloudNewer", "g02": "same", "g03": "localNewer"}.get(gid, "cloudNewer")
    latest = dict(id="c0", name=g["name"] + "_2026-12-03.zip", created=iso(now - timedelta(hours=2)), size=47_000_000, hash="", machine="LAPTOP-OFIS")
    return dict(signedIn=True, hasRules=True, latest=latest, localFiles=214, localNewest=iso(now - timedelta(hours=20 if state != "localNewer" else 0, minutes=10)), state=state)


ms = lambda d: int((now - d).timestamp() * 1000)
ME = "uMehmet"
FRIENDS = [
    dict(uid="uAhmet", name="Ahmet Kaya", photo="", since=ms(timedelta(days=40)), state="game", game="Cyberpunk 2077", appId=1091500, gameSince=ms(timedelta(minutes=72)), lastSeen=ms(timedelta(minutes=1))),
    dict(uid="uAyse", name="Ayşe Demir", photo="", since=ms(timedelta(days=12)), state="online", game="", appId=0, gameSince=0, lastSeen=ms(timedelta(minutes=2))),
    dict(uid="uCan", name="Can Yıldız", photo="", since=ms(timedelta(days=5)), state="game", game="Albion Online", appId=761890, gameSince=ms(timedelta(minutes=8)), lastSeen=ms(timedelta(minutes=1))),
    dict(uid="uBurak", name="Burak", photo="", since=ms(timedelta(days=90)), state="offline", game="", appId=0, gameSince=0, lastSeen=ms(timedelta(hours=2))),
    dict(uid="uZeynep", name="Zeynep", photo="", since=ms(timedelta(days=3)), state="offline", game="", appId=0, gameSince=0, lastSeen=0),
]
# Birlikte Oyna (0.8.0) senaryoları: "coop" (davet edilebilir), "coop-invite", "coop-on", "coop-relay", "coop-failed", "overlay"
COOP_ARGS = [a for a in sys.argv if a.startswith("coop") or a == "overlay"]
if COOP_ARGS:
    FRIENDS.insert(0, dict(uid="uDeniz", name="Deniz Arslan", photo="", since=ms(timedelta(days=20)), state="game", game="Divinity: Original Sin 2",
                           appId=435150, gameSince=ms(timedelta(minutes=12)), lastSeen=ms(timedelta(minutes=1)), gameKey="divinity original sin 2", lan="1", store="gog"))
SID = "0123456789abcdef0123456789abcdef"
COOP_SESS = []
if "coop-invite" in sys.argv:
    COOP_SESS = [dict(sid=SID, host=False, hostUid="uDeniz", hostName="Deniz Arslan", game="divinity original sin 2", gameName="Divinity: Original Sin 2",
                      state="pending", at=int(datetime.now(timezone.utc).timestamp() * 1000) - 25000, peers=[])]
for k, st, path, err in (("coop-on", "connected", "stun", ""), ("coop-relay", "connected", "relay", ""),
                         ("coop-failed", "failed", "", "Doğrudan bağlantı kurulamadı ve röle sunucusu yok (iki taraf da sıkı NAT arkasında olabilir).")):
    if k in sys.argv or ("overlay" in sys.argv and k == "coop-on"):
        COOP_SESS = [dict(sid=SID, host=True, hostUid=ME, hostName="Mehmet Onurlu", game="divinity original sin 2", gameName="Divinity: Original Sin 2",
                          state="active", at=ms(timedelta(minutes=3)), peers=[dict(uid="uDeniz", name="Deniz Arslan", state=st, path=path,
                          rttMs=0 if err else (38 if path == "stun" else 71), ip="10.77.142.9", error=err)])]
COOP = dict(rev=1, view=dict(installed=True, myIp="10.77.23.188", nat="orta", sessions=COOP_SESS),
            game=dict(key="divinity original sin 2", name="Divinity: Original Sin 2", lan="1", store="gog") if COOP_ARGS else dict(key="", name="", lan="", store=""),
            friends={"uDeniz": dict(ok=True), "uAhmet": dict(ok=False, reason="Aynı oyunu oynamıyorsunuz."), "uCan": dict(ok=False, reason="Aynı oyunu oynamıyorsunuz.")},
            overlayKey="shift+tab", overlaySetting="auto", hotkey="shift+tab" if "overlay" in sys.argv else "", overlay="overlay" in sys.argv, installed=True)
DM = "dm-uAhmet-uMehmet"
GRP = "g-OKx3cJ1mA0bq3zP9tW8e"
SOCIAL = dict(state="online", ready=True, uid=ME, name="Mehmet Onurlu", photo="", code="7K2QMX", invisible=False, emailFind=True,
              game="", friends=FRIENDS,
              incoming=[dict(uid="uEmre", name="Emre Şahin", photo="", at=ms(timedelta(minutes=25)))],
              outgoing=[dict(uid="uSelin", name="Selin", photo="", at=ms(timedelta(days=1)))],
              blocked=[], unread=3, requests=1, rev=1,
              chats=[dict(id=DM, type="d", name="Ahmet Kaya", other="uAhmet", last="akşam Night City'de buluşuyoruz", lastFrom="uAhmet", lastFromName="Ahmet Kaya", at=ms(timedelta(minutes=4)), unread=2),
                     dict(id=GRP, type="g", name="Gece Ekibi", other="", last="ben 10'da girerim", lastFrom="uCan", lastFromName="Can Yıldız", at=ms(timedelta(hours=1)), unread=1),
                     dict(id="dm-uAyse-uMehmet", type="d", name="Ayşe Demir", other="uAyse", last="tamamdır", lastFrom=ME, lastFromName="Mehmet Onurlu", at=ms(timedelta(days=1)), unread=0)],
              configured=True, embedded=True, signedIn="out" not in sys.argv, notifyGame=True, notifyMsg=True, notifySound=True, inGame="show")
if "nofriends" in sys.argv:
    SOCIAL.update(friends=[], chats=[], incoming=[], outgoing=[], unread=0, requests=0)
# 1.1.0: herkese açık profil (bio + vitrin); "mute" spam cezası geri sayımını gösterir
SHOWCASE = [dict(id="a1b2c3d4e5f60718", name="Baldur's Gate 3", key="baldur s gate 3", appId=0, seconds=95 * 3600, order=1),
            dict(id="b1b2c3d4e5f60718", name="Minecraft", key="minecraft", appId=0, seconds=64 * 3600, order=2)]
SOCIAL.update(bio="Co-op sever, çoğunlukla gece oynar.", showcase=SHOWCASE, showcaseGames=["g07", "g11"])
if "mute" in sys.argv:
    SOCIAL["mutedUntil"] = ms(timedelta(seconds=-300))
PROFILES = {"uAhmet": dict(uid="uAhmet", name="Ahmet Kaya", photo="", bio="Night City'de yaşıyorum. Akşam 9'dan sonra buradayım.",
                           showcase=[dict(id="c1b2c3d4e5f60718", name="Cyberpunk 2077", key="cyberpunk 2077", appId=0, seconds=420 * 3600, order=1),
                                     dict(id="d1b2c3d4e5f60718", name="Terraria", key="terraria", appId=0, seconds=88 * 3600 + 1800, order=2),
                                     dict(id="e1b2c3d4e5f60718", name="Left 4 Dead 2", key="left 4 dead 2", appId=0, seconds=12 * 3600, order=3)])}
MSGS = {
    DM: [dict(id="m%02d" % i, **m) for i, m in enumerate([
        dict(**{"from": "uAhmet"}, fromName="Ahmet Kaya", photo="", text="selam! akşam boş musun?", at=ms(timedelta(days=1, minutes=30))),
        dict(**{"from": ME}, fromName="Mehmet Onurlu", photo="", text="iş 6'da bitiyor, sonra evdeyim", at=ms(timedelta(days=1, minutes=28))),
        dict(**{"from": "uAhmet"}, fromName="Ahmet Kaya", photo="", text="süper, Phantom Liberty'ye başladım\nsave'i SaveHarbor'a yedekledim bu arada 😄", at=ms(timedelta(minutes=6))),
        dict(**{"from": "uAhmet"}, fromName="Ahmet Kaya", photo="", text="akşam Night City'de buluşuyoruz", at=ms(timedelta(minutes=4))),
    ])],
    GRP: [dict(id="g%02d" % i, **m) for i, m in enumerate([
        dict(**{"from": ME}, fromName="Mehmet Onurlu", photo="", text="Mehmet Onurlu grubu kurdu.", at=ms(timedelta(hours=3)), sys=True),
        dict(**{"from": "uAyse"}, fromName="Ayşe Demir", photo="", text="bu akşam dungeon var mı?", at=ms(timedelta(hours=2))),
        dict(**{"from": "uCan"}, fromName="Can Yıldız", photo="", text="var, set hazır", at=ms(timedelta(hours=1, minutes=5))),
        dict(**{"from": "uCan"}, fromName="Can Yıldız", photo="", text="ben 10'da girerim", at=ms(timedelta(hours=1))),
    ])],
}


# Güncelleme senaryoları: "upd-manual", "upd-ready", "upd-urgent", "upd-dl", "upd-new", "upd-failed"
NOTES = "- Ayarlar'a **Güncellemeler** bölümü geldi: otomatik ya da manuel\n- Kütüphanede sıralama hatası düzeltildi\n- Arkadaş listesinde çevrimiçi durumu daha hızlı güncelleniyor"
AVAIL = dict(version="0.7.7", notes=NOTES, urgent=False, size=4_404_019, published=iso(now - timedelta(hours=2)), page="", skipped=False, bad=False)
UPD = dict(current="0.9.2", mode="auto", phase="", err="", done=0, total=0, userWants=False, failed="",
           repo="https://github.com/mehmetonurlu/saveharbor/releases", lastCheck=iso(now - timedelta(minutes=3)),
           currentNotes="- Güncelleme sistemi: SaveHarbor artık kendini güncelliyor\n- Ayarlar → Güncellemeler: otomatik ya da manuel", gameRunning="run" in sys.argv)
if "upd-manual" in sys.argv:
    UPD.update(mode="manual", avail=AVAIL)
if "upd-ready" in sys.argv:
    UPD.update(avail=AVAIL, phase="ready", ready=dict(version="0.7.7", notes=NOTES, urgent=False, size=4_404_019))
if "upd-urgent" in sys.argv:
    un = "- Drive'a save yüklerken bazı dosyaların atlanmasına yol açan hata düzeltildi"
    UPD.update(avail=dict(AVAIL, urgent=True, notes=un, version="0.7.7"), phase="ready", ready=dict(version="0.7.7", notes=un, urgent=True, size=4_410_112))
if "upd-dl" in sys.argv:
    UPD.update(mode="manual", avail=AVAIL, phase="downloading", userWants=True, done=1_900_000, total=4_404_019)
if "upd-new" in sys.argv:
    UPD.update(justUpdated=dict(**{"from": "0.6.0"}, notes=UPD["currentNotes"]))
if "upd-failed" in sys.argv:
    UPD.update(failed="0.7.7")


class H(BaseHTTPRequestHandler):
    def log_message(self, *a):
        pass

    def send(self, code, body, ctype="application/json"):
        if not isinstance(body, (bytes, bytearray)):
            body = json.dumps(body).encode()
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        p = self.path.split("?")[0]
        if p.startswith("/shot/"):  # 0.9.1: zaman çizelgesi küçük resmi
            _, _, gid, name = p.split("/")
            return self.send(200, make_image("g0" + str(int(name[1]) + 1), "hero"), "image/png")
        if p == "/api/removed":
            return self.send(200, REMOVED)
        if p == "/api/found":
            return self.send(200, FOUND)
        if p.startswith("/img/"):
            _, _, gid, kind = p.split("/")
            return self.send(200, make_image(gid, kind), "image/png")
        if p == "/api/state":
            return self.send(200, STATE)
        if p == "/api/status":
            return self.send(200, dict(rev=STATE["rev"], running={"g07": 4380} if "run" in sys.argv else {}, runExe={"g07": "UnityHelperTool.exe"} if "run" in sys.argv else {}, busy={}, events=[], lastEvent=0, scanning=False, social=1, coop=1, update=UPD))
        if p == "/api/social":
            return self.send(200, SOCIAL)
        if p.startswith("/api/social/profile/"):
            uid = p.split("/")[4]
            if uid == ME:
                return self.send(200, dict(profile=dict(uid=ME, name="Mehmet Onurlu", photo="", bio=SOCIAL["bio"], showcase=SHOWCASE), relation="me"))
            pr = PROFILES.get(uid) or dict(uid=uid, name=next((f["name"] for f in FRIENDS if f["uid"] == uid), "Emre Şahin"), photo="", bio="", showcase=[])
            rel = "friend" if any(f["uid"] == uid for f in FRIENDS) else ("incoming" if uid == "uEmre" else "")
            return self.send(200, dict(profile=pr, relation=rel))
        if p == "/api/coop":
            return self.send(200, COOP)
        if p.startswith("/api/games/") and p.endswith("/lan"):
            return self.send(200, dict(state="yes", players=4, source="list"))
        if p.startswith("/api/social/chat/"):
            cid = p.split("/")[4]
            return self.send(200, dict(messages=MSGS.get(cid, []), more=False))
        if p.startswith("/api/social/group/"):
            return self.send(200, dict(id=GRP, name="Gece Ekibi", owner=ME, members=[
                dict(uid=ME, name="Mehmet Onurlu", photo=""), dict(uid="uAyse", name="Ayşe Demir", photo=""), dict(uid="uCan", name="Can Yıldız", photo="")]))
        if p.startswith("/api/games/"):
            parts = p.split("/")
            gid = parts[3]
            if len(parts) == 4:
                return self.send(200, detail(gid))
            if parts[4] == "cloud-compare":
                return self.send(200, compare(gid))
            if parts[4] == "cloud" and gid == "g11":
                return self.send(200, dict(signedIn=True, backups=mc_backups(True)))
            if parts[4] == "cloud":
                cl = [dict(id="c%d" % i, name="Cyberpunk 2077_2026-11-%02d.zip" % (30 - i), created=iso(now - timedelta(days=(i // 2) * 2, hours=1 + i * 2, minutes=13 * i)),
                           size=47_000_000, hash="h%d" % i, machine="LAPTOP-OFIS", play=0) for i in range(3)]
                cl.insert(0, dict(id="c9", name="Cyberpunk 2077_2026-12-05.zip", created=iso(now - timedelta(minutes=30)), size=47_100_000, hash="h9", machine="DESKTOP-SALON", play=312 * 3600 + 4000))
                cl.append(dict(id="c7", name="Cyberpunk 2077_2026-11-20.zip", created=iso(now - timedelta(days=16)), size=46_000_000, hash="h7", machine="DESKTOP-SALON", play=250 * 3600))
                return self.send(200, dict(signedIn=True, backups=cl))
            if parts[4] == "mods":
                return self.send(200, dict(folders=[dict(key="archive\\pc\\mod", path="D:\\GOG Games\\Cyberpunk 2077\\archive\\pc\\mod", exists=True,
                                      entries=[dict(name="NightCityLights.archive", isDir=False, size=12_400_000, enabled=True, mod=iso(now - timedelta(days=5))),
                                               dict(name="BetterVehicleHandling.archive", isDir=False, size=820_000, enabled=False, mod=iso(now - timedelta(days=12))),
                                               dict(name="appearance-menu-mod", isDir=True, size=3_100_000, enabled=True, mod=iso(now - timedelta(days=2)))])],
                                           suggestions=["r6\\scripts", "bin\\x64\\plugins\\cyber_engine_tweaks\\mods"]))
        f = os.path.join(WEB, "index.html" if p == "/" else p.lstrip("/"))
        if os.path.isfile(f):
            ct = {"html": "text/html; charset=utf-8", "css": "text/css", "js": "application/javascript", "png": "image/png",
                  "svg": "image/svg+xml", "woff2": "font/woff2"}[f.rsplit(".", 1)[1]]
            return self.send(200, open(f, "rb").read(), ct)
        self.send(404, {"error": "yok"})

    def do_POST(self):
        if self.path == "/api/settings":  # 0.9.6: tema ve renkler önizlemede de kalsın
            n = int(self.headers.get("Content-Length") or 0)
            b = json.loads(self.rfile.read(n) or b"{}")
            st = STATE["settings"]
            if b.get("theme") in ("classic", "harbor"):
                st["theme"] = b["theme"]
            if isinstance(b.get("palette"), dict):
                p = dict(b["palette"])
                t = p.pop("theme", "")
                st.setdefault("palettes", {})
                if p:
                    st["palettes"][t] = p
                else:
                    st["palettes"].pop(t, None)
            STATE["rev"] += 1
            return self.send(200, {"ok": True})
        if self.path == "/api/library-mode":
            n = int(self.headers.get("Content-Length") or 0)
            b = json.loads(self.rfile.read(n) or b"{}")
            STATE["settings"]["libraryMode"] = b.get("mode", "")
            return self.send(200, dict(shelved=8 if b.get("reset") else 0))
        if self.path == "/api/update/check":
            return self.send(200, UPD)
        if self.path == "/api/update/install":
            return self.send(200, dict(waiting="game") if UPD["gameRunning"] else dict(restarting=True))
        if self.path == "/api/social/find":
            return self.send(200, dict(person=dict(uid="uDeniz", name="Deniz Arslan", photo=""), relation=""))
        if self.path == "/api/social/dm":
            return self.send(200, dict(id=DM))
        if self.path == "/api/social/bio":
            n = int(self.headers.get("Content-Length") or 0)
            SOCIAL["bio"] = " ".join(json.loads(self.rfile.read(n) or b"{}").get("bio", "").split())
            return self.send(200, dict(ok=True, bio=SOCIAL["bio"]))
        if self.path == "/api/social/showcase":
            n = int(self.headers.get("Content-Length") or 0)
            b = json.loads(self.rfile.read(n) or b"{}")
            gid = b.get("game", "")
            if b.get("on") and gid not in SOCIAL["showcaseGames"]:
                g = next(x for x in GAMES if x["id"] == gid)
                SOCIAL["showcaseGames"].append(gid)
                SHOWCASE.append(dict(id="f%015d" % len(SHOWCASE), name=g["name"], key=g["name"].lower(), appId=0, seconds=g["playSeconds"], order=len(SHOWCASE) + 1))
                return self.send(200, dict(ok=True, message="%s profilinde sergilenecek." % g["name"]))
            if gid in SOCIAL["showcaseGames"]:
                SOCIAL["showcaseGames"].remove(gid)
            return self.send(200, dict(ok=True, message="Profilinden kaldırıldı."))
        if self.path.startswith("/api/social/chat/") and self.path.endswith("/send") and "mute" in sys.argv:
            until = ms(timedelta(seconds=-30))
            SOCIAL["mutedUntil"] = until
            return self.send(429, dict(error="Çok hızlı mesaj gönderiyorsun.", mutedUntil=until))
        if self.path.endswith("/pin"):  # 0.9.6
            n = int(self.headers.get("Content-Length") or 0)
            b = json.loads(self.rfile.read(n) or b"{}")
            (MC_PINS.add if b.get("pin") else MC_PINS.discard)(b.get("name"))
            c = len(MC_PINS)
            return self.send(200, dict(ok=True, pinned=b.get("pin"), count=c, limit=20, warn=c >= 17, full=c >= 20, outside=False, driveErr=""))
        if self.path.endswith("/delete-backup"):  # 1.1.1
            n = int(self.headers.get("Content-Length") or 0)
            b = json.loads(self.rfile.read(n) or b"{}")
            if b.get("name") in MC_PINS:
                return self.send(400, dict(error="bu yedek sabitlenmiş; önce sabitlemeyi kaldır, sonra sil"))
            return self.send(200, dict(ok=True, local=b.get("where") != "cloud", cloud=b.get("where") != "local"))
        if self.path == "/api/coop/diag":
            return self.send(200, dict(nat="orta", ipv6=True, upnp=False, relay="ok 41ms", conflict="", myIp="10.77.23.188"))
        if self.path == "/api/coop/invite":
            return self.send(200, dict(sid=SID))
        if self.path == "/api/diag/report":
            rep = "SaveHarbor problem report\n\n- Version: 0.9.2\n- Windows: Windows 11 Pro 24H2 (26100)\n\n## Log (last lines)\n\n```\n[info] Playing Cyberpunk 2077\n```"
            return self.send(200, dict(report=rep, file="C:\\Users\\<user>\\AppData\\Roaming\\SaveHarbor\\logs\\report.txt", issueUrl="https://github.com/mehmetonurlu/saveharbor/issues/new", sentry=False))
        self.send(200, {"ok": True, "action": "launch"})


if __name__ == "__main__":
    print("http://127.0.0.1:%d/?t=x" % PORT)
    ThreadingHTTPServer(("127.0.0.1", PORT), H).serve_forever()
