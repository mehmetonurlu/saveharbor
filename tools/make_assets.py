#!/usr/bin/env python3
# SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
# https://github.com/mehmetonurlu/saveharbor
# SPDX-License-Identifier: GPL-3.0-only
# Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
# and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.
"""SaveHarbor asset generator.

- assets/icon.png, assets/icon.ico  (çapa ikonu, CDPR tarzı köşesi kesik kare)
- cmd/saveharbor/rsrc_windows_amd64.syso  (ikon + manifest + sürüm bilgisi)
- cmd/setup/rsrc_windows_amd64.syso, cmd/setup/icon.png

Kullanım:  python tools/make_assets.py
Gerekli: Pillow (pip install pillow)
"""
import io
import math
import os
import struct

from PIL import Image, ImageDraw

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
VERSION = (1, 0, 0, 0)

RED = (228, 32, 42, 255)
DARK = (14, 14, 17, 255)
WHITE = (240, 237, 232, 255)


# ---------------------------------------------------------------- ikon çizimi
def draw_icon(size=1024):
    s = size
    img = Image.new("RGBA", (s, s), (0, 0, 0, 0))
    d = ImageDraw.Draw(img)
    cut = int(s * 0.20)
    m = int(s * 0.04)
    outer = [(m, m), (s - m - cut, m), (s - m, m + cut), (s - m, s - m), (m + cut, s - m), (m, s - m - cut)]
    d.polygon(outer, fill=RED)
    b = int(s * 0.055)
    inner = [(m + b, m + b), (s - m - cut - b * 0.4, m + b), (s - m - b, m + cut + b * 0.4),
             (s - m - b, s - m - b), (m + cut + b * 0.4, s - m - b), (m + b, s - m - cut - b * 0.4)]
    d.polygon(inner, fill=DARK)

    cx = s / 2
    w = s * 0.062  # çizgi kalınlığı
    # halka
    ry = s * 0.255
    rr = s * 0.075
    d.ellipse([cx - rr, ry - rr, cx + rr, ry + rr], outline=WHITE, width=int(w * 0.85))
    # gövde
    top = ry + rr - w * 0.2
    bottom = s * 0.80
    d.rectangle([cx - w / 2, top, cx + w / 2, bottom], fill=WHITE)
    # çapraz kol (kırmızı vurgu)
    cy = s * 0.43
    d.rectangle([cx - s * 0.19, cy - w * 0.45, cx + s * 0.19, cy + w * 0.45], fill=WHITE)
    # alt yay
    acy = s * 0.555
    ar = s * 0.245
    d.arc([cx - ar, acy - ar, cx + ar, acy + ar], start=18, end=162, fill=WHITE, width=int(w))
    # uçlar (kanca)
    for sign in (-1, 1):
        ang = math.radians(18 if sign == 1 else 162)
        ex = cx + ar * math.cos(ang)
        ey = acy + ar * math.sin(ang)
        tip = (ex + sign * s * 0.075, ey - s * 0.11)
        p1 = (ex - sign * s * 0.055, ey + s * 0.02)
        p2 = (ex + sign * s * 0.075, ey + s * 0.035)
        d.polygon([tip, p1, p2], fill=WHITE)
    # alt uç kırmızı nokta (save işareti)
    d.rectangle([cx - w * 0.9, bottom - w * 0.2, cx + w * 0.9, bottom + w * 0.9], fill=RED)
    return img


HARBOR_A = (44, 208, 192)   # sol üst: turkuaz
HARBOR_B = (37, 99, 235)    # sağ alt: deniz mavisi


def draw_icon_harbor(size=1024, mark_only=False):
    """Liman teması ikonu: yuvarlak köşeli, turkuazdan maviye geçişli kare içinde beyaz çapa.
    mark_only: kare olmadan sadece beyaz çapa (uygulamanın sol şeridindeki logo)."""
    s = size
    ss = 4  # kenarlar pürüzsüz olsun diye büyük çizip küçült
    S = s * ss
    img = Image.new("RGBA", (S, S), (0, 0, 0, 0))
    if not mark_only:
        grad = Image.new("RGBA", (S, S))
        gp = grad.load()
        for y in range(0, S, ss):
            for x in range(0, S, ss):
                t = (x + y) / (2 * S)
                t = t * t * (3 - 2 * t)
                c = tuple(int(HARBOR_A[i] + (HARBOR_B[i] - HARBOR_A[i]) * t) for i in range(3)) + (255,)
                for dy in range(ss):
                    for dx in range(ss):
                        gp[x + dx, y + dy] = c
        mask = Image.new("L", (S, S), 0)
        m = int(S * 0.035)
        ImageDraw.Draw(mask).rounded_rectangle([m, m, S - m, S - m], radius=int(S * 0.235), fill=255)
        img.paste(grad, (0, 0), mask)
    d = ImageDraw.Draw(img)
    W = (255, 255, 255, 255)
    cx = S / 2
    k = 1.18 if mark_only else 1.0  # sadece çapa çizilirken biraz daha büyük ve kalın
    w = S * 0.058 * k
    # halka
    ry, rr = S * (0.245 if not mark_only else 0.19), S * 0.062 * k
    d.ellipse([cx - rr, ry - rr, cx + rr, ry + rr], outline=W, width=int(w * 0.9))
    # gövde
    top = ry + rr - w * 0.3
    bottom = S * (0.76 if not mark_only else 0.82)
    d.rounded_rectangle([cx - w / 2, top, cx + w / 2, bottom], radius=int(w / 2), fill=W)
    # çapraz kol
    cy = top + (bottom - top) * 0.2
    arm = S * 0.15 * k
    d.rounded_rectangle([cx - arm, cy - w / 2, cx + arm, cy + w / 2], radius=int(w / 2), fill=W)
    # alt yay
    ar = S * 0.235 * k
    acy = bottom - ar
    d.arc([cx - ar, acy - ar, cx + ar, acy + ar], start=12, end=168, fill=W, width=int(w))
    # ok uçları: yayın iki ucunda yukarı-dışarı bakan ok başı
    def seg(p, q):
        d.line([p, q], fill=W, width=int(w))
        for x, y in (p, q):
            d.ellipse([x - w / 2, y - w / 2, x + w / 2, y + w / 2], fill=W)
    for sign in (-1, 1):
        th = math.radians(12 if sign == 1 else 168)
        ex, ey = cx + ar * math.cos(th), acy + ar * math.sin(th)
        dx, dy = (math.sin(th), -math.cos(th)) if sign == 1 else (-math.sin(th), math.cos(th))
        n = math.hypot(dx, dy)
        dx, dy = dx / n, dy / n
        L = S * 0.075 * k
        apex = (ex + dx * L * 0.25, ey + dy * L * 0.25)
        seg((ex, ey), apex)
        for rot in (math.radians(140), math.radians(-140)):
            ux = dx * math.cos(rot) - dy * math.sin(rot)
            uy = dx * math.sin(rot) + dy * math.cos(rot)
            seg(apex, (apex[0] + ux * L, apex[1] + uy * L))
    return img.resize((s, s), Image.LANCZOS)


def dib_entry(im):
    """32 bit BGRA DIB (ICO içi) üret."""
    w, h = im.size
    header = struct.pack("<IiiHHIIiiII", 40, w, h * 2, 1, 32, 0, 0, 0, 0, 0, 0)
    px = im.load()
    rows = []
    for y in range(h - 1, -1, -1):
        row = bytearray()
        for x in range(w):
            r, g, b, a = px[x, y]
            row += bytes((b, g, r, a))
        rows.append(bytes(row))
    mask_row = ((w + 31) // 32) * 4
    mask = b"\x00" * (mask_row * h)
    return header + b"".join(rows) + mask


def write_ico(img, path):
    sizes = [16, 20, 24, 32, 40, 48, 64, 128, 256]
    datas = []
    for sz in sizes:
        im = img.resize((sz, sz), Image.LANCZOS)
        if sz >= 128:
            buf = io.BytesIO()
            im.save(buf, "PNG")
            datas.append((sz, buf.getvalue()))
        else:
            datas.append((sz, dib_entry(im)))
    out = bytearray(struct.pack("<HHH", 0, 1, len(datas)))
    offset = 6 + 16 * len(datas)
    for sz, data in datas:
        b = 0 if sz >= 256 else sz
        out += struct.pack("<BBBBHHII", b, b, 0, 0, 1, 32, len(data), offset)
        offset += len(data)
    for _, data in datas:
        out += data
    with open(path, "wb") as f:
        f.write(out)
    return datas


# ---------------------------------------------------------------- .syso (COFF .rsrc)
def u16z(s):
    return s.encode("utf-16-le") + b"\x00\x00"


def pad4(b):
    return b + b"\x00" * ((4 - len(b) % 4) % 4)


def vs_node(key, value=b"", children=(), wtype=0, value_len=None):
    body = struct.pack("<HHH", 0, 0, wtype) + u16z(key)
    body = pad4(body)
    body += value
    if children:
        body = pad4(body)
        for i, c in enumerate(children):
            body += c if i == len(children) - 1 else pad4(c)
    if value_len is None:
        value_len = len(value) // 2 if wtype == 1 else len(value)
    return struct.pack("<HHH", len(body), value_len, wtype) + body[6:]


def version_info(desc, internal, original):
    v = VERSION
    ver_str = "%d.%d.%d.%d" % v
    fixed = struct.pack("<IIIIIIIIIIIII", 0xFEEF04BD, 0x00010000,
                        (v[0] << 16) | v[1], (v[2] << 16) | v[3],
                        (v[0] << 16) | v[1], (v[2] << 16) | v[3],
                        0x3F, 0, 0x00040004, 1, 0, 0, 0)
    strings = [
        ("CompanyName", "Mehmet Onurlu"),
        ("FileDescription", desc),
        ("FileVersion", ver_str),
        ("InternalName", internal),
        ("LegalCopyright", "Mehmet Onurlu - made with Claude"),
        ("OriginalFilename", original),
        ("ProductName", "SaveHarbor"),
        ("ProductVersion", ver_str),
    ]
    str_nodes = [vs_node(k, u16z(val), wtype=1) for k, val in strings]
    table = vs_node("040904B0", children=str_nodes, wtype=1, value_len=0)
    sfi = vs_node("StringFileInfo", children=[table], wtype=1, value_len=0)
    var = vs_node("Translation", struct.pack("<HH", 0x0409, 0x04B0), wtype=0)
    vfi = vs_node("VarFileInfo", children=[var], wtype=1, value_len=0)
    return vs_node("VS_VERSION_INFO", fixed, children=[sfi, vfi], wtype=0, value_len=len(fixed))


MANIFEST = """<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0" xmlns:asmv3="urn:schemas-microsoft-com:asm.v3">
  <assemblyIdentity type="win32" name="SaveHarbor.%s" version="1.0.0.0" processorArchitecture="amd64"/>
  <description>%s</description>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3">
    <security><requestedPrivileges><requestedExecutionLevel level="asInvoker" uiAccess="false"/></requestedPrivileges></security>
  </trustInfo>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1">
    <application><supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/></application>
  </compatibility>
  <asmv3:application>
    <asmv3:windowsSettings>
      <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
      <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2</dpiAwareness>
    </asmv3:windowsSettings>
  </asmv3:application>
  <dependency><dependentAssembly>
    <assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/>
  </dependentAssembly></dependency>
</assembly>
"""


def build_syso(path, icon_sets, desc, internal, original):
    """icon_sets: ikon grupları sırayla (grup kimliği 1, 2, …). Program 1'i klasik, 2'yi Liman teması için kullanır;
    kısayolda "exe,0" ilk grubu, "exe,1" ikinci grubu gösterir."""
    LANG = 0x0409
    # (type, [(id, data)])
    icons, groups, n = [], [], 0
    for gi, icon_datas in enumerate(icon_sets):
        grp = bytearray(struct.pack("<HHH", 0, 1, len(icon_datas)))
        for sz, d in icon_datas:
            n += 1
            icons.append((n, d))
            b = 0 if sz >= 256 else sz
            grp += struct.pack("<BBBBHHIH", b, b, 0, 0, 1, 32, len(d), n)
        groups.append((gi + 1, bytes(grp)))
    resources = [
        (3, icons),
        (14, groups),
        (16, [(1, version_info(desc, internal, original))]),
        (24, [(1, (MANIFEST % (internal, desc)).encode("utf-8"))]),
    ]
    resources.sort(key=lambda r: r[0])

    # Dizin ağacı yerleşimi: kök, tip dizinleri, isim dizinleri, dil dizinleri, data entry'ler, veri.
    def dir_size(n):
        return 16 + 8 * n

    off = dir_size(len(resources))
    type_dir_off = []
    for t, items in resources:
        type_dir_off.append(off)
        off += dir_size(len(items))
    name_dir_off = []
    for t, items in resources:
        lst = []
        for _ in items:
            lst.append(off)
            off += dir_size(1)
        name_dir_off.append(lst)
    data_entry_off = []
    for t, items in resources:
        lst = []
        for _ in items:
            lst.append(off)
            off += 16
        data_entry_off.append(lst)
    data_off = []
    for t, items in resources:
        lst = []
        for _, d in items:
            off = (off + 7) & ~7
            lst.append(off)
            off += len(d)
        data_off.append(lst)
    total = (off + 7) & ~7

    buf = bytearray(total)
    relocs = []

    def put_dir(at, entries):
        struct.pack_into("<IIHHHH", buf, at, 0, 0, 0, 0, 0, len(entries))
        for i, (ident, target, is_dir) in enumerate(entries):
            struct.pack_into("<II", buf, at + 16 + 8 * i, ident, target | (0x80000000 if is_dir else 0))

    put_dir(0, [(t, type_dir_off[i], True) for i, (t, _) in enumerate(resources)])
    for i, (t, items) in enumerate(resources):
        put_dir(type_dir_off[i], [(rid, name_dir_off[i][j], True) for j, (rid, _) in enumerate(items)])
        for j, (rid, d) in enumerate(items):
            put_dir(name_dir_off[i][j], [(LANG, data_entry_off[i][j], False)])
            de = data_entry_off[i][j]
            struct.pack_into("<IIII", buf, de, data_off[i][j], len(d), 0, 0)
            relocs.append(de)
            buf[data_off[i][j]:data_off[i][j] + len(d)] = d

    raw_ptr = 20 + 40
    reloc_ptr = raw_ptr + len(buf)
    sym_ptr = reloc_ptr + 10 * len(relocs)
    out = bytearray()
    out += struct.pack("<HHIIIHH", 0x8664, 1, 0, sym_ptr, 1, 0, 0)
    out += struct.pack("<8sIIIIIIHHI", b".rsrc", 0, 0, len(buf), raw_ptr, reloc_ptr, 0, len(relocs), 0, 0x40000040)
    out += buf
    for r in relocs:
        out += struct.pack("<IIH", r, 0, 3)  # IMAGE_REL_AMD64_ADDR32NB
    out += struct.pack("<8sIhHBB", b".rsrc", 0, 1, 0, 3, 0)
    out += struct.pack("<I", 4)  # boş string tablosu
    with open(path, "wb") as f:
        f.write(out)


def main():
    img = draw_icon(1024)
    os.makedirs(os.path.join(ROOT, "assets"), exist_ok=True)
    png = img.resize((256, 256), Image.LANCZOS)
    png.save(os.path.join(ROOT, "assets", "icon.png"))
    png.save(os.path.join(ROOT, "cmd", "saveharbor", "web", "icon.png"))
    png.save(os.path.join(ROOT, "cmd", "setup", "icon.png"))
    datas = write_ico(img, os.path.join(ROOT, "assets", "icon.ico"))
    # Liman teması (0.9.6): ikinci ikon grubu, arayüzdeki logo ve şeritteki çapa
    himg = draw_icon_harbor(1024)
    hpng = himg.resize((256, 256), Image.LANCZOS)
    hpng.save(os.path.join(ROOT, "assets", "icon-harbor.png"))
    hpng.save(os.path.join(ROOT, "cmd", "saveharbor", "web", "icon-harbor.png"))
    draw_icon_harbor(256, mark_only=True).resize((128, 128), Image.LANCZOS).save(
        os.path.join(ROOT, "cmd", "saveharbor", "web", "anchor.png"))
    hdatas = write_ico(himg, os.path.join(ROOT, "assets", "icon-harbor.ico"))
    build_syso(os.path.join(ROOT, "cmd", "saveharbor", "rsrc_windows_amd64.syso"), [datas, hdatas],
               "SaveHarbor", "SaveHarbor", "SaveHarbor.exe")
    build_syso(os.path.join(ROOT, "cmd", "setup", "rsrc_windows_amd64.syso"), [datas],
               "SaveHarbor Setup", "SaveHarborSetup", "SaveHarbor-Setup.exe")
    print("ok")


if __name__ == "__main__":
    main()
