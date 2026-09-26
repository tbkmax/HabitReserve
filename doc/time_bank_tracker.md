# Time Bank Tracker (Windows)

The tracker is a small Windows client in `desktop/`. It intentionally contains
only browser-based sign-in, the work/play/stop controls, an always-on-top timer,
and local desktop preferences. Charts, friends, messages, announcements,
account editing, and automatic application tracking remain outside this app.

## Why Python and Qt 6

Qt 6 provides the Windows behavior this client needs: a frameless topmost
window, opacity, drag handling, system tray support, and integration with
global shortcuts. The desktop package has its own dependency and build files,
so it can be split into a separate repository later. Keeping it here for the
first release makes the server/API contract and tests easier to change safely.

## Sign-in and synchronization

The app opens the normal Time Bank login in the default browser. After login,
the server sends a short-lived, single-use authorization code to a loopback
address on the user's computer. The exchange uses PKCE. The app stores only its
rotating refresh token in Windows Credential Manager through `keyring`; it does
not collect or save the user's password.

The server remains authoritative. The client reads and changes the same
`/api/time-bank` state as the website. It calculates the display between server
updates from the returned anchor, rather than writing once per second.

Desktop refresh sessions last 30 days, rotate whenever used, can be revoked by
logging out, and are removed automatically when the owning account is deleted.

The desktop window starts on a dedicated account-access page. The timer,
shortcuts, overlay controls, and local settings remain unavailable until a
session is authenticated. “Create an account” opens the server's registration
page in the default browser; after registration, the user returns to the app
and chooses browser login. Logging out returns to this account-access page and
hides the overlay immediately.

## Run and build

Install Python 3.12 or newer, then from `desktop/` run:

```powershell
python -m pip install -e ".[dev]"
time-bank-tracker
```

The development client defaults to the Compose reverse proxy at
`https://localhost`. When run from this source checkout, it automatically adds
the generated `deploy/nginx/certs/dev-ca.crt` to Python's normal TLS trust
context without disabling certificate verification. The browser used for
PKCE login must also trust that development CA.

A deployment can set `TIME_BANK_SERVER_URL` to its authoritative public HTTPS
origin. Production domains use the normal system/Python trust store and must
have a publicly trusted certificate. `TIME_BANK_TLS_CA_FILE` is an explicit
development or private-PKI override; it must never point at an unreviewed
certificate supplied by another user or server.

Build the single-file Windows executable with:

```powershell
.\build.ps1
```

The portable result is `desktop/dist/TimeBankTracker.exe`. When Inno Setup 6 is
installed, the same script also creates
`desktop/installer/TimeBankTracker-Setup.exe` with per-user install/uninstall
support and optional desktop shortcut. Build it on Windows; this is currently a
Windows-only application.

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
current activity duration or the live total Time Bank balance. Its controls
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

Automatic application tracking and per-program totals are reserved for TODO
9.1 and TODO 10 and are not part of this release.
