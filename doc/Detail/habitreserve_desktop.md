# HabitReserve (Windows)

The tracker is a small Windows client in the separate
[`HabitReserve_Clients` repository](https://github.com/tbkmax/HabitReserve_Clients). It intentionally contains
only browser-based sign-in, the work/play/stop controls, an always-on-top timer,
and local desktop preferences. Charts, friends, messages, announcements,
account editing, and automatic application tracking remain outside this app.

## Why Python and Qt 6

Qt 6 provides the Windows behavior this client needs: a frameless topmost
window, opacity, drag handling, system tray support, and integration with
global shortcuts. The desktop repository has its own dependencies, build script,
and release workflow. Keep its API contract aligned with this server repository.

## Sign-in and synchronization

The app opens the normal HabitReserve login in the default browser. After login,
the server sends a short-lived, single-use authorization code to a loopback
address on the user's computer. The exchange uses PKCE. The app stores only its
rotating refresh token in Windows Credential Manager through `keyring`; it does
not collect or save the user's password.

The server remains authoritative. The client reads and changes the same
`/api/time-bank` state as the website. It calculates the display between server
updates from the returned anchor, rather than writing once per second.
Start and Stop update the window and overlay at the click boundary while the
server request is pending; the server response then confirms the saved state.
Clicks made while another timer action is pending are shown immediately and
sent in order using their original click times.

Desktop refresh sessions last 30 days, rotate whenever used, can be revoked by
logging out, and are removed automatically when the owning account is deleted.

The desktop window starts on a dedicated account-access page. The timer,
shortcuts, overlay controls, and local settings remain unavailable until a
session is authenticated. “Create an account” opens the server's registration
page in the default browser; after registration, the user returns to the app
and chooses browser login. Logging out returns to this account-access page and
hides the overlay immediately.

## Run and build

The authoritative operational instructions, including the split VM/Windows
development workflow, production CD stages, signing requirements, and cleanup,
are in [the desktop build and release runbook](desktop_build_and_release.md).
The commands below are a summary.

Install Python 3.12 or newer, then from the `HabitReserve_Clients` checkout run:

```powershell
python -m pip install -e ".[dev]"
habitreserve
```

The development client defaults to the Compose reverse proxy at
`https://localhost`. Trust the generated `deploy/nginx/certs/dev-ca.crt` in the
current Windows user's certificate store for both the app and browser used for
PKCE login. The separate client checkout no longer discovers that CA file
through the server checkout automatically. Set `HABITRESERVE_TLS_CA_FILE` to
the reviewed CA file when an explicit additional trust anchor is needed.

A deployment can set `HABITRESERVE_SERVER_URL` to its authoritative public HTTPS
origin. Production domains use the normal system/Python trust store and must
have a publicly trusted certificate. `HABITRESERVE_TLS_CA_FILE` is an explicit
development or private-PKI override; it must never point at an unreviewed
certificate supplied by another user or server.

For upgrade compatibility, the client still accepts the former
`TIME_BANK_SERVER_URL` and `TIME_BANK_TLS_CA_FILE` names when the corresponding
HabitReserve variable is not set. New installations and operator instructions
should use the HabitReserve names.

Build the single-file Windows executable with:

```powershell
.\build.ps1
```

From the server repository root, the equivalent Make target is:

```powershell
make desktop-build
```

The server Makefile defaults `DESKTOP_REPO` to `../../HabitReserve_Clients`,
which matches the current sibling checkout layout. Override it if the client
repository is elsewhere.

The portable result is `dist/HabitReserve.exe` in the client checkout. When Inno Setup 6 is
installed, the same script also creates a versioned installer under
`installer/` in the client checkout with per-user install/uninstall support and an optional
desktop shortcut. The installer lets users select the program folder; refresh
tokens remain in Windows Credential Manager, and local preferences remain in
per-user Qt settings across upgrades. Build it on Windows; this is currently a Windows-only
application.

Signed production builds check the public GitHub Release `latest.json` asset at
startup, at most once per day, by default. Users can disable automatic checks
or choose **Check for updates** in the app's Settings tab or tray menu. A newer
version is offered for confirmation before download and installation. The
client verifies the downloaded installer's SHA-256 checksum and Windows
publisher signature before starting it. The website's `/download` page links
straight to GitHub Releases; the public Go server never serves installer bytes
or update metadata. The public repository name is embedded in release builds;
source builds default to `tbkmax/HabitReserve_Clients` for manual checks.
Unsigned development builds can open the release page but cannot
install an update inside the app.

### Production release

Build the desktop release on a clean Windows machine or, preferably, a Windows
CI runner. Do not build it on the live Linux server VM. PyInstaller creates an
artifact for the operating system on which it runs, while the Linux host should
only run the server deployment.

The production executable must use the application's real public HTTPS origin,
such as `https://time.example.com`. An ordinary development build defaults to
`https://localhost`; the release target requires and embeds the selected
production origin. `HABITRESERVE_SERVER_URL` remains a development and operator
override, so ordinary users do not need to set an environment variable.

Production releases rely on the public certificate served by the reverse proxy
and trusted by Windows. Do not include `deploy/nginx/certs/dev-ca.crt`, a
development CA, or any server private key in the production executable or
installer. The server TLS certificate and the Windows code-signing certificate
used to sign the executable are separate credentials.

A release flow for the separate public desktop repository is:

1. Create a version tag for the source being released.
2. Build and test the server container images in CI, then deploy those immutable
   images to the Linux host.
3. On a Windows CI runner, run the desktop tests and build the executable and
   installer for the same version tag and production server origin.
4. Authenticode-sign the executable and installer, publish checksums, and retain
   the build logs as release evidence.
5. Install the published artifact on a clean Windows machine and verify browser
   login/PKCE, timer operations, SSE reconnection, overlay, and hotkeys through
   the real HTTPS reverse proxy.
6. Publish the draft GitHub Release only after the clean-machine test. Its
   fixed-name `latest.json` asset then becomes available to the updater.

The server does not need to be running while the executable is compiled. A
reachable staging or production deployment is needed only for the final
end-to-end verification.

#### Development VM certificate automation

When Docker runs in a Linux VM and the tracker is built on Windows, first
generate the development certificate in the VM checkout:

```text
make dev-cert
docker compose up --build
```

Windows needs OpenSSH Client (`ssh.exe` and `scp.exe`) and SSH access to that
VM. From the Windows server repository root, copy and verify only the public VM CA:

```powershell
make desktop-dev-tools
```

This prints the exact SSH and SCP executable paths that the setup will use. The
script checks the current `PATH`, Windows' standard OpenSSH directories, and
Git for Windows' bundled OpenSSH directory. If neither implementation is
installed, enable **OpenSSH Client** under Windows Optional Features or run the
following in an Administrator PowerShell:

```powershell
Add-WindowsCapability -Online -Name OpenSSH.Client~~~~0.0.1.0
```

Then copy and verify the public VM CA:

```powershell
make desktop-dev-ca VM_SSH=user@server1 VM_PROJECT_PATH=~/projects/go_server_template
```

The script uses the normal SSH host-key check, downloads
`deploy/nginx/certs/dev-ca.crt` to a temporary file, compares its SHA-256 hash
with the VM file, confirms it is a CA certificate, and then places it in the
Windows checkout. It never reads or copies `tls.key`.

To also trust that CA in the current Windows user's certificate store for
Edge/Chrome browser login, use the explicit trust target:

```powershell
make desktop-dev-ca-trust VM_SSH=user@server1 VM_PROJECT_PATH=~/projects/go_server_template
```

To perform the copy, current-user trust, tests, and development executable
build in one command, use:

```powershell
make desktop-dev-setup VM_SSH=user@server1 VM_PROJECT_PATH=~/projects/go_server_template
```

Only use the trust target for a VM you control and after accepting its expected
SSH host fingerprint. Trusting a CA allows it to authenticate certificates to
that Windows user. Remove the development CA from the user's Trusted Root
Certification Authorities when the environment is retired:

```powershell
make desktop-dev-ca-untrust
```

Firefox may need its own CA import or removal depending on its trust-store
configuration.

These targets are development-only. Production uses a publicly trusted
certificate and does not copy or package a CA certificate.

#### Exact production build requirements

The Windows build machine or CI runner needs:

- 64-bit Windows;
- Python 3.12 or newer and network access to install the constrained desktop
  dependencies;
- Inno Setup 6, which is mandatory for a release installer;
- Windows SDK SignTool available as `signtool.exe` on `PATH`;
- a valid Windows code-signing certificate, including its private key, in an
  accessible Windows certificate store; and
- the real public HTTPS origin whose certificate is trusted normally by
  Windows.

List available code-signing certificates and copy the intended thumbprint:

```powershell
Get-ChildItem Cert:\CurrentUser\My -CodeSigningCert
```

Then build from the server repository root (or invoke `build.ps1` directly in
the client checkout):

```powershell
make desktop-release SERVER_URL=https://time.example.com VERSION=1.0.0 SIGNING_CERT_THUMBPRINT=0123456789ABCDEF
```

The release target rejects HTTP, URL paths, credentials, query strings,
fragments, and localhost. It runs the desktop tests, embeds the HTTPS origin,
builds the executable and installer, signs both with SHA-256 plus a trusted
timestamp, and creates `installer/SHA256SUMS-<version>.txt` in the client checkout.

For a private installation test before a code-signing certificate is
available, use the deliberately named unsigned target:

```powershell
make desktop-release-unsigned SERVER_URL=https://time.example.com VERSION=1.0.0
```

Unsigned artifacts must not be published. `HABITRESERVE_SERVER_URL` can still
override the embedded origin for an operator's diagnostic run, but ordinary
users do not need to set it. A production build neither includes nor uses
`HABITRESERVE_TLS_CA_FILE`.

## On-top timer

The overlay is enabled by default. Work is blue, play is red, and the three
unlabelled controls start work, stop, or start play. Work and play use colored
play icons; stop uses a square. Pressing the shortcut for the activity
already running stops it; pressing it again while idle restarts it. The default
shortcuts are `Ctrl+Alt+W` and `Ctrl+Alt+P`.

The main window uses a fixed-size frameless shell with subtly rounded corners
and precisely drawn in-app minimize and close controls. Dragging its blank top
area uses the operating system's native window movement when available.
Closing the window keeps the tracker available in the system tray.
`
Hovering without Ctrl makes the overlay click-through at the configured
opacity. Hold Ctrl at any time while the pointer is over it to click its
controls or drag it. The timer has no background or mode label; its color shows
the current or most recently stopped activity. It can display either the
current activity duration or the live total HabitReserve balance. Its controls
can be hidden, and its hour, minute, and second fields can be shown separately
(at least one remains visible). The On-top Timer tab also provides sliders for
the outline, timer, and icon sizes plus a button that restores the tab's
defaults. When stopped, the timer digits receive a configurable translucent
sunset-yellow tint while retaining their underlying work or play color. The
tint defaults to 24%; 0% leaves the activity color unchanged and 100% makes the
stopped timer fully yellow. The On-top Timer tab scrolls when its controls do
not fit in the available window. Visibility, display mode, opacity, appearance,
shortcuts, and the last overlay position are stored locally. The server URL
remains deployment-controlled.

The client keeps the server's time-bank event stream open while signed in, so a
change made in the website (including Stop) appears in the desktop timer without
waiting for the periodic fallback refresh.

The desktop client samples `sampled_at` during a short V2 state request to estimate
the difference between the server and device clocks. It converts the recorded
click time before submitting Start or Stop and uses the same offset to display
action responses without losing elapsed time during network delay. The
acknowledgement for its own Start retains the local click as the display anchor,
so a delayed response cannot restart the visible count. The window says
“Saving timer change…” while an action is pending. If no
reliable clock sample exists yet, it omits the click timestamp and the server
uses receive time. The longer-term timing protocol is specified in
[`habitreserve_timer_redesign.md`](habitreserve_timer_redesign.md).

Automatic application tracking and per-program totals are reserved for TODO
9.1 and TODO 10 and are not part of this release.
