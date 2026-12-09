# Third-party notices

SaveHarbor's own code is licensed under the GNU GPL v3 with additional terms (see `LICENSE` and
`ADDITIONAL-TERMS.md`). The components below are bundled so the program builds offline. Each
keeps its own license, and its license file is kept next to it.

| Component | Folder | License |
|---|---|---|
| Go extended libraries: `golang.org/x/crypto`, `x/net`, `x/sys` (subsets) | `third_party/crypto`, `third_party/net`, `third_party/sys` | BSD-3-Clause, Copyright The Go Authors (+ `PATENTS`) |
| wireguard-go (subset) | `third_party/wireguard` | MIT, Copyright WireGuard LLC |
| go-webview2 | `third_party/go-webview2` | MIT, Copyright John Chadwick, portions Serge Zaitsev |
| Microsoft Edge WebView2 loader (`WebView2Loader.dll`, unmodified binary embedded by go-webview2) | `third_party/go-webview2/webviewloader/sdk` | BSD-3-Clause-style license, Copyright Microsoft Corporation (`sdk/LICENSE.txt`). Combining it with SaveHarbor is allowed by the additional permission in `ADDITIONAL-TERMS.md`. |
| go-winloader | `third_party/go-winloader` | ISC, Copyright John Chadwick |
| Wintun Go binding | `third_party/wintun` | SaveHarbor's own minimal binding, written against the API of `wintun.h`. The upstream API license text is included in that folder for reference. |
| Wintun driver library (`wintun.dll`, unmodified binary) | `assets/wintun` | WireGuard LLC "Prebuilt Binaries License" (`assets/wintun/LICENSE.txt`). Redistributed unmodified, alongside software that uses it only through the `wintun.h` API. Combining it with SaveHarbor is allowed by the additional permission in `ADDITIONAL-TERMS.md`. |
| Roboto font, Latin and Turkish subset (website fallback when Bahnschrift isn't installed) | `fonts/` | SIL Open Font License 1.1 (`fonts/OFL.txt`), Copyright The Roboto Project Authors |
| Empty stand-in modules (`btree`, `gvisor`, `x/term`, `x/text`, `x/time`) | `third_party/stubs` | Placeholders written for SaveHarbor so the build needs no downloads. |

Data used at run time and not stored in this repository: the Ludusavi save-location database
(PCGamingWiki) and public Steam store data.
