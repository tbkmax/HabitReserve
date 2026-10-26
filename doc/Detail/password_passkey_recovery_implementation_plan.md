# Password login, passkey recovery, and account security plan

Status: proposed implementation plan (2026-10-10). No application behavior has changed.

## Product decision

HabitReserve will keep **password sign-in on every device**. A passkey is required
when an account is created and serves as a separate way to reset a forgotten
password and confirm sensitive account changes. The user receives saved,
single-use recovery codes as a fallback when the passkey is unavailable. The
public application will not send email or depend on a mail service.

This design does not verify ownership of an email address or establish that one
person has only one account. An email address must not be presented as verified
or used for recovery until an actual email-verification channel is added.

for any page design, should follow doc/DESIGN.txt

### Multiple-account and signup-abuse policy

Keep the existing short and daily registration limits, and apply them to both
pending-signup creation and completed registrations. Bound pending records per
client and expire abandoned ceremonies so they cannot reserve usernames or
consume storage indefinitely. Count successful new accounts separately from
attempts, monitor bursts, and preserve the existing friend/DM rate limits and
timer/leaderboard integrity checks. Review shared-network false positives;
one IP address must not be treated as one person. Add a challenge or manual
review only if measured abuse warrants it. Do not use browser fingerprinting,
email-shape checks, or a single passkey/device as a uniqueness guarantee.

But this is not to try to strict one-person-one-account enforcement

### Experience to ship

| Situation | User experience |
| --- | --- |
| Create account | Choose an account username and password, register a passkey, then save recovery codes before entering the signed-in app. Keep guest timer data until account creation finishes. |
| Log in on Windows, iPhone, or another device | Enter username and password. The ordinary login flow does not prompt for a passkey. |
| Forgot password | Enter username, then prove control with an enrolled passkey **or one unused recovery code**. Set and confirm a new password; sign in normally afterward. |
| Change password or manage passkeys | Require a recent passkey assertion. A recovery code can recover access to this security area if all passkeys are lost. |
| Change public profile, accent, or future avatar | Use the signed-in session and existing CSRF protection. Avoid a passkey prompt for every cosmetic edit. |
| Change the account's login username or request self-deletion | Require a recent passkey assertion in addition to the existing action confirmation and deletion permission checks. |

The first passkey may be saved locally in Windows Hello. It will not automatically
appear on an iPhone. During setup, explain that the user can add a second passkey
on the iPhone from a signed-in Windows browser, or use a synced credential
manager that works on both devices. Provide a clear way to add and name another
passkey later. Saved recovery codes cover the case where the original PC is
unavailable. If the password, every passkey, and every recovery code are all
lost, automatic recovery is **out of scope**; the product must say so plainly.

## Existing product contracts and necessary changes

- Public login currently uses the unique, required `users.email` column and
  `/api/login`. Registration immediately creates a full account and imports
  guest timer state. See `internal/handler/registration_handler.go`,
  `internal/handler/session_handler.go`, and
  `internal/database/user_registration_store.go`.
- The Settings page separates public profile edits from an account form that
  currently requires the password to change email or password. Its avatar is
  initials today; avatar upload is a separate future feature. See
  `web/pages/settings.html` and `internal/handler/profile_handler.go`.
- Public browser and desktop access tokens are signed and stateless. Changing
  `password_hash` currently does not revoke them. Desktop refresh sessions are
  stored separately. See `internal/auth/token.go` and
  `internal/handler/desktop_auth.go`.
- The Windows client signs in through the system browser and PKCE. It should
  keep that flow; WebAuthn happens in the browser, never in PySide6 or the
  desktop client token store.
- The private admin process and its owner-only `reset-password` command are
  separate. Do not route public recovery through admin sessions or weaken its
  existing authorization and audit requirements.

### Account identifier migration

To avoid making an unverified email address the account's login identity, add a
unique, stable `users.login_name` and use **username + password** for ordinary
login and recovery. Backfill each existing account from its current public
`user_settings.display_name`, which already has a case-insensitive unique index;
validate and resolve any migration anomalies before applying the constraint.
Use the current username as the initial display name for new accounts. Later
public display-name edits must not silently change `login_name`. Rename the UI
labels to distinguish **account username** from **display name**.

Allow `users.email` to be absent for new accounts. Retain existing addresses as
unverified legacy data, show that status in settings, and never use them for
reset, notification, or account proof. Update public and private SQL scans,
domain types, JSON, and admin views for a nullable email. During migration,
offer an explicitly labeled **existing account email** login path, mapped to
the old email lookup, until existing users have learned their account username;
keep the username and email inputs distinct so a value cannot resolve to two
different accounts. Announce and later remove that compatibility path.

## Delivery phases

### 1. Confirm and update the Go toolchain

Go 1.26 is released. As of this plan, the current 1.26 patch is **1.26.9**;
the official `golang:1.26.9-alpine3.23` tag exists. The current repository
declares Go 1.25, CI runs 1.25.13, and the Docker builder is pinned to
1.25.13. The local Windows `go` executable reports 1.26.4, which is useful
for an initial compatibility check but is not the desired release patch.

1. Test the unchanged repository with a Go 1.26.9 toolchain and
   `GOTOOLCHAIN=local`: `go test ./...`, `go vet ./...`, `go mod verify`, and
   `make build`. Record and fix actual regressions before adding WebAuthn.
2. Update `go.mod` to `go 1.26.0`; pin CI's Go setup to 1.26.9. Refresh the
   Dockerfile builder to `golang:1.26.9-alpine3.23` with its verified
   **multi-platform manifest digest**, not an architecture-specific layer
   digest. Update `README.md`, `doc/container_verification.md`, and any other
   Go-version references together.
3. Build both Go services for the Linux AMD64 and ARM64 deployment targets;
   run the existing container, Compose, recovery, and vulnerability gates. Do
   not change the Alpine, PostgreSQL, or Nginx bases solely to change Go.
4. Evaluate the maintained `github.com/go-webauthn/webauthn` release against
   Go 1.26. Its v0.18.2 `go.mod` requires Go 1.26. Pin a reviewed release,
   inspect its transitive minimum Go versions and security advisories, and
   rerun `go mod verify` and `govulncheck`. Use the library for protocol and
   signature verification; do not implement WebAuthn cryptography by hand.

### 2. Add forward-only schema and domain contracts

Create new numbered `*.up.sql` migrations; never edit an applied migration.
Add `login_name`, a stable random WebAuthn user handle, a public auth-session
version or `tokens_valid_after` field, and nullable legacy email handling.
Add a `user_passkeys` table with user ID, unique credential ID, public key,
sign counter and required library metadata, optional friendly name, and
created/last-used timestamps. Add hashed `user_recovery_codes` with consumed
time and generation number. Add short-lived registration/authentication
challenge state and bounded pending-registration records in PostgreSQL so a
server restart cannot turn a partially completed signup into an active account.
Avoid a new Redis dependency.

Extend `internal/user` with narrow passkey/recovery capabilities and update the
in-memory store in `internal/handler/auth_test.go`. Keep password hashes,
passkey ceremony state, and recovery-code hashes out of JSON responses and
ordinary logs. Add security-event records for passkey enrollment/removal,
password reset, and code regeneration; retain account-deletion and admin audit
boundaries. Ensure foreign keys cascade on account deletion and do not interfere
with the existing due-deletion worker or inactivity cleanup.

### 3. Make signup complete only after passkey registration

Implement an HTTPS-only, same-origin WebAuthn begin/finish ceremony using the
browser's built-in `navigator.credentials.create()` and the Go library. Bind
the random challenge to the pending signup, exact RP ID, allowed origin,
requested user verification, and short expiry. Use one-time consumption and
rate limits; keep the production RP ID/domain stable. `https://localhost`
development credentials and production-domain credentials are distinct.

Validate username, password, and bounded guest time-bank import before begin.
Store only short-lived pending state, including the password **hash**. Do not
create an active user yet. On successful WebAuthn finish, atomically create the
user, settings, imported timer state, passkey record, and recovery-code hashes.
Handle a repeated finish request without creating a second account. Expire and
delete abandoned pending signups. Extend the registration abuse guard to cover
begin, finish, pending-record volume, and completed-account creation without
blocking a shared household merely because one account already exists. If the
response is lost after commit, let the user sign in with the password and
registered passkey and regenerate codes;
never try to redisplay code plaintext from storage.

Show recovery codes **once**, with copy, download, and print affordances and a
clear warning to keep them separate from the PC. Use cryptographically random
codes of at least 128 bits, store only hashes, throttle attempts, and consume
one code atomically. Explain device choice on the signup screen: Windows Hello
stays on that PC; an iPhone passkey can be used on Windows through the browser's
nearby-phone QR flow. The app must not implement its own QR sign-in protocol.

### 4. Keep password login and add recovery

Ordinary login continues to issue the existing cookie/Bearer session after
username and password validation; preserve generic invalid-credential errors,
browser CSRF rules, and rate limits. Provide a separate **Forgot password**
page. It asks for the account username and offers a passkey check with
`navigator.credentials.get()` or a recovery-code entry. Bind each challenge to
one account and purpose; verify origin, RP ID, challenge, user presence and
user verification, credential status, and signature through the library.
Return generic account-existence and invalid-recovery responses.

After valid proof, accept and validate the new password in a short-lived reset
transaction. Change the password hash, consume any used recovery code,
invalidate pending recovery challenges, increment the public auth-session
version, and delete all desktop refresh sessions for that user. Make public
cookie and Bearer authorization compare the token's version with the current
user record so previously issued tokens stop working immediately; do not rely
only on clearing the current browser's cookies. Recheck the desktop PKCE and
refresh paths after revocation. Finish on the normal login page rather than
silently signing in from the reset flow.

### 5. Add step-up checks and passkey management

Require a fresh, purpose-bound passkey assertion for password changes,
account-username changes, adding/removing passkeys, recovery-code regeneration,
and any allowed self-deletion. Keep the existing owner permission, typed
username, and demo-account protection for deletion. Store a short-lived proof
of the completed assertion server-side and bind it to the user, browser
session, purpose, and operation; consume it once. A recovery code can restore
access to the passkey-management flow when every passkey is unavailable, but
password-only login must not permit removing all passkeys or enrolling a
replacement, or a stolen password would bypass this protection. Do not remove
the final usable passkey until a replacement has been enrolled and tested,
except through the explicit recovery-code replacement flow.

For existing password-only accounts, allow ordinary login during rollout and
show a clear passkey-enrollment task. Require enrollment before the new
passkey-protected security actions and only enforce mandatory signup for new
accounts after migration and cross-device testing pass. Do not lock existing
users out merely because they have not yet enrolled.

### 6. Update UI, docs, and release checks

Use the existing plain HTML/CSS/JavaScript pages and `doc/DESIGN.txt`. Update
`web/pages/register.html`, `login.html`, `settings.html`, their scripts and
cache versions, routes/page allowlist, shared navigation only if needed, and
handler/browser tests. Provide states for unsupported WebAuthn, user cancel,
expired challenge, lost device, exhausted codes, and interrupted signup. Keep
the normal profile form free of routine passkey prompts. Review CSP and
Permissions-Policy only for changes actually required by WebAuthn.

Update `README.md`, `doc/backend.md`, `doc/ranking_and_settings.md`,
`doc/username_registration.md`, `doc/reverse_proxy.md`, and the focused
account-recovery contract. Document that email is unverified and unused for
recovery. Keep `TODO.md` and `doc/Completed_TODO.md` untouched unless this task
is explicitly about those files.

## Verification and acceptance

- Go: focused store and handler tests for signup begin/finish, duplicate and
  expired challenges, wrong RP ID/origin, cancellation, replay, suspended or
  deleted users, method/JSON/CSRF errors, recovery-code reuse, concurrent
  consumption, passkey removal, password reset, and immediate public/desktop
  token revocation. Then `go test ./...`, `go vet ./...`, `go mod verify`,
  `govulncheck`, `make test`, and `make build` under Go 1.26.9.
- PostgreSQL: migration/backfill tests with old accounts and the demo account;
  transactional signup/import and reset/revocation tests; account-deletion
  cascade and cleanup compatibility. Preserve data on rollback. Check that
  abandoned signups expire and signup throttles still allow legitimate users
  behind a shared IP address.
- Browser: manually test Windows Hello, iPhone passkey, nearby-iPhone QR on a
  Windows browser, password login on both devices, an iPhone trying to recover
  with only a Windows Hello passkey, saved-code fallback, guest timer import,
  and unsupported/cancelled WebAuthn. Run the public JavaScript tests.
- Desktop: verify browser login, PKCE callback, token refresh, reset-triggered
  refresh revocation, timer API/SSE reconnect, and existing client TLS checks.
- Deployment: validate Compose, build AMD64/ARM64 images, run the repository's
  container/recovery/security gates, and test the actual HTTPS production
  origin before requiring passkeys for all new registrations.

Done means a new user can create a password-and-passkey account without email,
log in with a password on either device, reset a forgotten password using an
available passkey or one recovery code, manage security settings with a fresh
passkey check, and see old public/desktop sessions revoked after reset.

## Source checks for implementation

- [Go 1.26 release notes](https://go.dev/doc/go1.26) and
  [Go patch release history](https://go.dev/doc/devel/release).
- [Official Go Docker image tags](https://hub.docker.com/_/golang/tags?name=alpine&page=1)
  and the repository's `doc/container_verification.md` digest policy.
- [`go-webauthn/webauthn` package documentation](https://pkg.go.dev/github.com/go-webauthn/webauthn/webauthn)
  and [v0.18.2 module requirements](https://raw.githubusercontent.com/go-webauthn/webauthn/v0.18.2/go.mod).
- [W3C WebAuthn Level 3](https://www.w3.org/TR/webauthn-3/) and
  [NIST SP 800-63B account recovery](https://pages.nist.gov/800-63-4/sp800-63b.html).
- [OWASP email ownership and temporary-address guidance](https://cheatsheetseries.owasp.org/cheatsheets/Email_Validation_and_Verification_Cheat_Sheet.html)
  and [NIST identity proofing](https://pages.nist.gov/800-63-4/sp800-63a.html).
- [Apple passkey use across devices](https://support.apple.com/guide/iphone/use-passkeys-to-sign-in-to-websites-and-apps-iphf538ea8d0/27/ios/27)
  and [Microsoft passkey storage choices](https://support.microsoft.com/en-gb/accounts-billing/security/create-save-passkey).
