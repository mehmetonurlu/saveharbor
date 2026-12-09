# Code signing policy

[← Back to the README](README.md)

**Free code signing provided by [SignPath.io](https://about.signpath.io/), certificate by [SignPath Foundation](https://signpath.org/).**

> **Status:** SaveHarbor is applying to the SignPath Foundation open-source program. Until the
> application is approved, releases are not code-signed and Windows SmartScreen may warn on first
> launch. This page describes how signed releases are made once signing is active.

## What is signed

Every official release on [GitHub Releases](https://github.com/mehmetonurlu/saveharbor/releases) is built
from this repository and signed with the certificate issued to SignPath Foundation:

| File | What it is |
|---|---|
| `SaveHarbor-Setup.exe` (and the same file as `SaveHarbor-Kurulum.exe`) | the setup wizard |
| `SaveHarbor.exe` | the program, inside the installer and the update package |
| `saveharbor-net.exe` | the Play Together network service, inside the installer and the update package |

Product name `SaveHarbor` and the release's product version are set in every signed file.

**Not signed by us:** `wintun.dll` is an unmodified upstream library by WireGuard LLC and keeps
WireGuard LLC's own signature. `SaveHarbor.exe` and `SaveHarbor-Setup.exe` contain Microsoft's
WebView2 loader through the open-source [go-webview2](https://github.com/jchv/go-webview2) library
(see [`THIRD-PARTY-NOTICES.md`](THIRD-PARTY-NOTICES.md)).

The silent update package (`SaveHarbor-vX.Y.Z-Guncelleme.zip`) contains the signed programs and is
additionally signed with SaveHarbor's own Ed25519 update key (`.sig` file), which installed copies
check before updating.

## How releases are built and signed

1. A version tag (`v0.9.6`) is pushed to this public repository.
2. [`.github/workflows/release.yml`](.github/workflows/release.yml) builds everything from source on
   **GitHub-hosted runners** and submits the files to SignPath with origin verification, in two rounds:
   first the programs, then the installer that carries the signed programs.
3. **Every signing request is approved by hand** by an approver (below) in SignPath.
4. The workflow creates a **draft** release; it's published only after the approver has checked it.

Nothing is signed that wasn't built by this workflow from this repository. The SignPath artifact
configurations are kept in [`.signpath/artifact-configurations/`](.signpath/artifact-configurations/).

## Team roles

SaveHarbor is maintained by one person.

| Role | Members |
|---|---|
| Committers and reviewers | [Mehmet Onurlu (@mehmetonurlu)](https://github.com/mehmetonurlu) |
| Approvers | [Mehmet Onurlu (@mehmetonurlu)](https://github.com/mehmetonurlu) |

Contributions from anyone else come in as pull requests and are reviewed by a reviewer before they
are merged. All team members use multi-factor authentication on GitHub and SignPath.

## Privacy

SaveHarbor's [privacy policy](https://mehmetonurlu.github.io/saveharbor/gizlilik.html) (English and
Turkish) lists everything the program sends and where: your own Google Drive for save backups,
SaveHarbor's Firebase database for friends and chat after you sign in with Google, the Steam store
for game info, GitHub for updates and the LAN game list, and SaveHarbor's relay server for Play
Together when a direct connection isn't possible. The setup wizard shows a summary before
installing, and the program can be used without signing in.

## Check a signature

In PowerShell:

```powershell
Get-AuthenticodeSignature .\SaveHarbor-Setup.exe | Format-List Status, SignerCertificate
```

A signed SaveHarbor release shows `Status: Valid` and a certificate issued to **SignPath Foundation**.

## Reporting a problem

If you find a signed file that you think wasn't built from this repository, or anything else wrong
with a release, open an issue on [GitHub](https://github.com/mehmetonurlu/saveharbor/issues) or write
to the address on the [website](https://mehmetonurlu.github.io/saveharbor/).
