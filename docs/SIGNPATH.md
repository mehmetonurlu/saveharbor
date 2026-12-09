# Code signing with SignPath (one-time setup)

[← Back to DEVELOPMENT.md](DEVELOPMENT.md)

SaveHarbor's releases are signed through the [SignPath Foundation](https://signpath.org/) open-source
program: free, with a certificate issued to SignPath Foundation. The rules SaveHarbor follows are in
[CODE_SIGNING_POLICY.md](../CODE_SIGNING_POLICY.md); the build is [`.github/workflows/release.yml`](../.github/workflows/release.yml).

## 1. Before applying

- Turn on **two-factor authentication** on GitHub (and later on SignPath). The program requires it for
  everyone on the team.
- The repository already has what the program asks for: an OSI license (GPL v3), released versions,
  a documented download page, the "Code signing policy" link on the home page, the privacy policy,
  and the privacy summary in the setup wizard.

## 2. Apply

Apply at <https://signpath.org/apply> for the repository `https://github.com/mehmetonurlu/saveharbor`.
Mention honestly:

- Windows desktop app (Go), built by GitHub Actions on GitHub-hosted runners; one maintainer.
- Files to sign: `SaveHarbor.exe`, `saveharbor-net.exe` (Play Together service) and `SaveHarbor-Setup.exe`.
- Bundled upstream binaries that are **not** to be signed with the certificate: `wintun.dll`
  (WireGuard LLC, signed by them) and Microsoft's `WebView2Loader.dll`, which the open-source
  go-webview2 library embeds in `SaveHarbor.exe` and `SaveHarbor-Setup.exe`.
- What the network parts do: Play Together is a WireGuard virtual LAN between friends (like Hamachi).
  It uses STUN, UDP hole punching and UPnP/NAT-PMP only to connect the two players; it doesn't scan
  networks or look for vulnerabilities. The service is installed only after the user ticks it in setup
  and approves Windows' administrator prompt, and it can be uninstalled.

SignPath decides at its own discretion and checks the project's reputation for executable programs,
so an application from a young project may be asked to wait.

## 3. After approval

SignPath creates the organization and the project. Then:

1. **SignPath → Trusted build systems:** add the predefined **GitHub.com** system and link it to the project.
2. Install the **SignPath GitHub App** and give it access to `mehmetonurlu/saveharbor`.
3. **Project slug:** `saveharbor` (otherwise set the repository variable below).
4. **Artifact configurations:** create two, pasting the files from
   [`.signpath/artifact-configurations/`](../.signpath/artifact-configurations/):
   - slug `programs` ← `programs.xml`
   - slug `setup` ← `setup.xml`
5. **Signing policy:** the release policy (usually `release-signing`) with origin verification and
   **manual approval**; allow only tags `v*` (and `main`) as source.
6. Create an **API token** for a user that may submit signing requests (CI user).

## 4. GitHub repository settings

**Settings → Secrets and variables → Actions**

| Kind | Name | Value |
|---|---|---|
| Secret | `SIGNPATH_API_TOKEN` | the API token from step 3.6 |
| Variable | `SIGNPATH_ORGANIZATION_ID` | SignPath organization ID |
| Variable | `SIGNPATH_PROJECT_SLUG` | only if not `saveharbor` |
| Variable | `SIGNPATH_SIGNING_POLICY_SLUG` | only if not `release-signing` |
| Secret | `GOOGLE_CLIENT_JSON` | full contents of your `cmd/saveharbor/google_client.json` |
| Secret | `FIREBASE_CONFIG_JSON` | full contents of your `cmd/saveharbor/firebase_config.json` |
| Secret (optional) | `SH_SIGN_KEY` | contents of the Ed25519 update key. Leave it out to keep the key only on your PC and sign the update package there: `go run ./cmd/signupdate sign <key.txt> SaveHarbor-vX.Y.Z-Guncelleme.zip` |

Also protect `main` and the `v*` tags with a **branch/tag ruleset** (no force pushes, no deletions),
as the program asks.

## 5. A release

Bump the version (see [DEVELOPMENT.md](DEVELOPMENT.md)), commit, and push the tag:

```bash
git tag v0.9.6
git push origin v0.9.6
```

In the Actions run, two signing requests appear in SignPath (programs, then the installer): approve
both. The run then creates a **draft** release with `SaveHarbor-Setup.exe`, `SaveHarbor-Kurulum.exe`
and the update package. Write the notes, check the files, and publish.

Without the SignPath secrets the same workflow still builds everything, unsigned, so it can be
tried before the application is approved.
