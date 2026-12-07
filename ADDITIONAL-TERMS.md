# SaveHarbor — License and additional terms

**SaveHarbor**
Copyright (C) 2026 Mehmet Onurlu
<https://github.com/mehmetonurlu/saveharbor>

SaveHarbor is free software: you can redistribute it and/or modify it under the terms of the
**GNU General Public License version 3** (the full text is in [`LICENSE`](LICENSE)), together with
the additional terms and the additional permission in this file, which are added under
**Section 7** of that license.

SaveHarbor is distributed in the hope that it will be useful, but WITHOUT ANY WARRANTY; without
even the implied warranty of MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU
General Public License for more details.

These terms apply to all material in this repository that carries the SaveHarbor copyright
notice, and to any work based on it. Third-party code under `third_party/` and `assets/wintun/`
keeps its own license (see [`THIRD-PARTY-NOTICES.md`](THIRD-PARTY-NOTICES.md)).

---

## Additional terms (GPL v3, Section 7)

### 1. Author attribution — Section 7(b)

If you convey SaveHarbor or any work based on it, in source or object form, modified or not:

1. **Keep the notices in the source.** Every source file must keep its copyright and license
   notice, including the line `SaveHarbor — Copyright (C) 2026 Mehmet Onurlu` and the address
   `https://github.com/mehmetonurlu/saveharbor`. `LICENSE` and this file must be included unchanged.
2. **Keep the attribution in the program.** A work with an interactive user interface must
   include, in its Appropriate Legal Notices (for example an "About" screen, as SaveHarbor's
   Settings → About does), this notice or a faithful translation of it:

   > Based on SaveHarbor by Mehmet Onurlu — https://github.com/mehmetonurlu/saveharbor

   together with the copyright line above and a statement that the work is licensed under the
   GNU GPL v3 with these additional terms.
3. **Keep the attribution in the documentation.** The README or other main documentation
   conveyed with the work must contain the same notice.

### 2. No misrepresentation of origin — Section 7(c)

1. You may not present SaveHarbor or a work based on it as your own original work, and you may
   not remove, hide or change the attribution to Mehmet Onurlu.
2. A modified version must be clearly marked as modified: it must state that it is a modified
   version of SaveHarbor, that it is **not** the official SaveHarbor, and that it is not made or
   endorsed by Mehmet Onurlu.

### 3. Name and logo — Section 7(e)

1. This license grants **no rights under trademark law** to the name **"SaveHarbor"** or to the
   SaveHarbor logo and icons (the anchor icon in `assets/icon.png`, `assets/icon.ico`,
   `cmd/saveharbor/web/icon.png`, `cmd/setup/icon.png` and `icon.png`).
2. A modified version that you convey must use a **different name and a different icon**. You
   may say that it is "based on SaveHarbor" to give the attribution required by term 1.
3. Unmodified copies of an official SaveHarbor release may be passed on under their own name.

---

## Additional permission (GPL v3, Section 7)

As an additional permission under Section 7 of the GNU GPL v3, Mehmet Onurlu gives you
permission to combine or link SaveHarbor with the **Wintun** driver library (`wintun.dll`, by
WireGuard LLC) and with the **Microsoft Edge WebView2 Runtime**, and to convey the resulting
work, even though those components are not licensed under the GPL. The terms of the GPL v3
and of this file continue to apply to SaveHarbor's own code, but not to those components. If
you modify SaveHarbor, you may extend this permission to your version, but you are not
obliged to.

---

## Good to know (summary, not part of the license)

- **The GPL v3 allows commercial use.** Anyone may use, change, share or sell SaveHarbor. But
  anyone who distributes it, or a version based on it, must give the recipients the **complete
  source code under these same terms**, keep the notices above, mark their changes, and may not
  add restrictions of their own. Closed-source copies are not allowed.
- **SaveHarbor's online services are not part of the code license.** The license does not give
  access to SaveHarbor's Google sign-in client, Firebase project, relay servers, update channel
  (GitHub Releases and its Ed25519 signing key) or LAN list. A fork must set up its own (see
  the README). SaveHarbor's own `google_client.json` and `firebase_config.json` are deliberately
  not in this repository.
- **Want to use the name or logo, or license SaveHarbor on other terms?** Contact Mehmet Onurlu
  through <https://github.com/mehmetonurlu>.

---

## Türkçe özet

*Bu bölüm bilgi amaçlıdır. Bağlayıcı olan, yukarıdaki İngilizce metin ve `LICENSE` dosyasındaki
GNU GPL v3'tür.*

**SaveHarbor — Telif Hakkı (C) 2026 Mehmet Onurlu.** SaveHarbor, GNU Genel Kamu Lisansı sürüm 3
(GPL v3) ve bu dosyadaki ek şartlarla lisanslanmış özgür bir yazılımdır. Hiçbir garanti verilmez.

**Ek şartlar (GPL v3, 7. bölüm):**

1. **Atıf (7b):** SaveHarbor'u ya da ondan türetilen bir programı dağıtan herkes:
   - Kaynak dosyalardaki telif ve lisans bildirimlerini (`SaveHarbor — Copyright (C) 2026 Mehmet
     Onurlu` ve depo adresi) korumalı, `LICENSE` ve bu dosyayı değiştirmeden eklemelidir.
   - Programın "Hakkında" ekranında "Based on SaveHarbor by Mehmet Onurlu —
     https://github.com/mehmetonurlu/saveharbor" bildirimini (ya da sadık bir çevirisini)
     göstermelidir.
   - Aynı bildirimi README'de ya da ana belgelerde de vermelidir.
2. **Kökeni saklamamak (7c):** Kimse SaveHarbor'u kendi özgün eseri gibi gösteremez ve Mehmet
   Onurlu'ya yapılan atfı silemez. Değiştirilmiş sürümler, SaveHarbor'un değiştirilmiş bir sürümü
   olduklarını, resmî SaveHarbor olmadıklarını ve Mehmet Onurlu tarafından yapılmadıklarını ya da
   onaylanmadıklarını açıkça belirtmelidir.
3. **İsim ve logo (7e):** Lisans, "SaveHarbor" adı ve çapa logosu üzerinde marka hakkı vermez.
   Değiştirilmiş bir sürümü dağıtan kişi farklı bir isim ve ikon kullanmalıdır. Atıf için
   "SaveHarbor tabanlı" demek serbesttir.

**Ek izin:** SaveHarbor, GPL'li olmayan `wintun.dll` (WireGuard LLC) ve Microsoft Edge WebView2
Runtime ile birlikte kullanılıp dağıtılabilir.

**Bilinmesi gerekenler:** GPL v3 ticari kullanıma ve satışa izin verir. Ancak SaveHarbor'u ya da
türetilmiş bir sürümünü dağıtan herkes, kaynak kodunun tamamını aynı şartlarla vermek zorundadır.
Kapalı kaynak kopya yapılamaz. SaveHarbor'un çevrim içi hizmetleri (Google girişi, Firebase,
relay sunucusu, güncelleme kanalı) bu lisansa dahil değildir. Fork yapanlar kendi hizmetlerini
kurmalıdır.
