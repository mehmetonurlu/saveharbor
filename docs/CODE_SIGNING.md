# Code signing policy

[← Back to the README](../README.md)

Windows release files of SaveHarbor are built on GitHub's own machines from this public repository and are meant to be Authenticode-signed through the free open-source program of the SignPath Foundation.

**Status:** applying to the SignPath Foundation program. Until the project is approved, release files are unsigned and Windows SmartScreen may show a warning (see the README).

Once approved: Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org).

## What is signed

| File | Where it comes from |
| --- | --- |
| `SaveHarbor.exe` | `cmd/saveharbor`, inside the setup and the update package |
| `saveharbor-net.exe` | `cmd/saveharbor-net` (Play Together network service), inside the setup and the update package |
| `SaveHarbor-Setup.exe` (and the same file as `SaveHarbor-Kurulum.exe`) | `cmd/setup` |

`wintun.dll` is WireGuard LLC's own signed driver library and is shipped unchanged. Third-party code bundled in `third_party/` is listed in [THIRD-PARTY-NOTICES.md](../THIRD-PARTY-NOTICES.md).

## How a release is built

1. The version is bumped in the source and the changes are committed to `main`.
2. A tag `vX.Y.Z` is pushed. The [Release build](../.github/workflows/release.yml) workflow runs on GitHub-hosted runners only: it runs the tests, builds the programs, sends `SaveHarbor.exe` and `saveharbor-net.exe` to SignPath, packs the signed programs into the setup, sends the setup to SignPath and attaches the results to a **draft** release.
3. Every signing request is approved by hand in SignPath by the approver below before anything is signed.
4. The owner checks the draft, adds the update package's own Ed25519 signature (`.zip.sig`, made on the owner's PC with a key that never leaves it) and publishes the release.

Nothing built on a personal computer is signed with the SignPath certificate.

## Team roles

| Role | Who |
| --- | --- |
| Committer and reviewer | [Mehmet Onurlu (@mehmetonurlu)](https://github.com/mehmetonurlu) |
| Approver (signing requests) | [Mehmet Onurlu (@mehmetonurlu)](https://github.com/mehmetonurlu) |

Outside contributions arrive as pull requests and are reviewed before they are merged. Everyone with these roles uses multi-factor authentication on GitHub and SignPath.

## Privacy

SaveHarbor connects to other systems only for the features described in the [privacy policy](https://mehmetonurlu.github.io/saveharbor/gizlilik.html#en):

- **Without signing in:** checking GitHub Releases for updates; reading public game information and covers from the Steam store; reading the public Ludusavi save-location list and PCGamingWiki's LAN information.
- **After the user signs in with Google:** uploading save backups to the user's own Google Drive (only files SaveHarbor created), and, for friends and chat, the user's display name, photo, friend list, current game and messages in SaveHarbor's Firebase database.
- **Play Together, when the user starts or accepts a session:** an encrypted connection to the friend, directly or through SaveHarbor's relay server.

SaveHarbor has no advertising or analytics. Crash reports are sent only when the user presses "Send report" or turns on automatic crash reports.

## SignPath setup (for the project owner)

Artifact configurations in the SignPath project (slug `saveharbor`):

`programs`:

```xml
<?xml version="1.0" encoding="utf-8" ?>
<artifact-configuration xmlns="http://signpath.io/artifact-configuration/v1">
  <zip-file>
    <pe-file path="SaveHarbor.exe"><authenticode-sign /></pe-file>
    <pe-file path="saveharbor-net.exe"><authenticode-sign /></pe-file>
  </zip-file>
</artifact-configuration>
```

`setup`:

```xml
<?xml version="1.0" encoding="utf-8" ?>
<artifact-configuration xmlns="http://signpath.io/artifact-configuration/v1">
  <zip-file>
    <pe-file path="SaveHarbor-Setup.exe"><authenticode-sign /></pe-file>
  </zip-file>
</artifact-configuration>
```

Signing policy slug: `release-signing`, linked to the predefined *GitHub.com* trusted build system, with manual approval.

GitHub repository → Settings → Secrets and variables → Actions:

- Secrets: `SIGNPATH_API_TOKEN`, `GOOGLE_CLIENT_JSON` (contents of `cmd/saveharbor/google_client.json`), `FIREBASE_CONFIG_JSON` (contents of `cmd/saveharbor/firebase_config.json`).
- Variables: `SIGNPATH_ORGANIZATION_ID`; `SIGNPATH_PROJECT_SLUG` and `SIGNPATH_POLICY_SLUG` only if they differ from `saveharbor` and `release-signing`.

While `SIGNPATH_API_TOKEN` or `SIGNPATH_ORGANIZATION_ID` is missing, the workflow builds unsigned files and says so in the draft release.
