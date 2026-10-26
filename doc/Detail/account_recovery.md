# Password sign-in and passkey recovery

Browser sign-in accepts an account username with either a password or a passkey. Passkeys also recover a forgotten password and confirm sensitive account actions. The Windows client keeps its browser/PKCE flow; the browser performs WebAuthn and the client stores only its rotating refresh token.

## Account identity and deployment

`PASSKEY_SIGNUP_REQUIRED` now defaults to `true`: the registration page always enrolls a passkey, and the old `POST /api/register` direct signup and existing-email login routes reject requests. The flag can be set to `false` only for an explicit rollback. Existing password-only accounts can still log in with their account username and add a first passkey after re-entering their password. Email is unverified and unused for recovery.

`WEBAUTHN_RP_ID` is the exact hostname, without scheme or port. `WEBAUTHN_ORIGIN` is the exact HTTPS origin, including a nonstandard port if used. Production and `https://localhost` passkeys are distinct. Keep the production RP ID stable across deployments. A trusted TLS certificate and same-origin pages/API are required.

If a passkey prompt succeeds but login or a settings security check reports failure, inspect the public service log for `passkey assertion failed` from that attempt. The `stage` field separates challenge lookup, response parsing, WebAuthn verification, and credential persistence. A verification failure includes the library's error type and reason. Keep the browser response generic and do not collect assertion payloads or recovery codes in support logs.

The browser passes `userVerification: required` to the authenticator, and the server checks the signed UV flag on every assertion. A PIN prompt alone does not prove that the assertion set that flag. If the flag is absent, password sign-in and saved recovery codes remain available; do not treat an unsigned UI prompt as equivalent to verified authenticator data.

Before applying migration `000021`, check old accounts whose display name cannot become an account username:

```sql
SELECT u.id, u.email, s.display_name
FROM users AS u LEFT JOIN user_settings AS s ON s.user_id = u.id
WHERE s.display_name IS NULL OR char_length(btrim(s.display_name)) < 2
   OR s.display_name <> btrim(s.display_name);
```

For an installation that has not yet applied migration `000021`, resolve any rows before deployment; the migration aborts without partial changes if they remain. Existing display names have a case-insensitive unique index, and the migration checks that constraint again before adding the account-username index.

## New account

`POST /api/register/begin` validates the 2–40 character account username, password, and bounded guest timer import. It stores a bcrypt password hash, random WebAuthn user handle, ceremony session, and import in a short-lived PostgreSQL pending row. The row is bound to the initiating client address and does not reserve the username. A per-client limit of three live rows and existing short/daily request limits apply to begin and finish separately, so two people on one connection can complete their ceremonies. Expired signup and security-challenge rows are pruned at startup and hourly, independently of the optional inactive-account deletion runner.

For repeated local tests on an isolated deployment, `LOCAL_DEV_DISABLE_RATE_LIMITS=true` bypasses public request throttles, login cooldowns, and the three-live-pending-signup cap. It defaults to `false` and public startup rejects it unless the passkey RP ID and origin are `localhost` and `https://localhost`. Compose binds the public proxy to all host interfaces by default, so restrict access before enabling this override. It does not bypass password checks, CSRF, or passkey verification. Restart the public service after changing it.

The browser calls `navigator.credentials.create()` with the server's options. `POST /api/register/finish` checks challenge, RP ID, exact origin, user verification, credential ownership and signature through `go-webauthn`. The pending row is locked and can finish once. One transaction creates the user, initial display name, timer state/history, passkey, security events, and ten recovery-code hashes. If the response is lost, sign in and regenerate codes; plaintext cannot be recovered from storage.

For passkey sign-in, `POST /api/login/passkey/begin` starts an account-bound assertion using the username. Missing accounts receive a generic challenge response. `POST /api/login/passkey/finish` consumes that challenge once, verifies the passkey and user verification at the configured origin, and issues the same session cookie, CSRF cookie, and token as password sign-in. Login rate limits apply to both methods.

Recovery codes are 128-bit random values, shown once with copy, download, and print actions. Store them separate from the PC. Existing password-only accounts also receive codes when they enroll their first passkey. The database stores only SHA-256 hashes and marks used codes; regeneration replaces all earlier codes.
The saved file and “Copy all for backup” contain ten codes. Recovery and passkey replacement accept exactly one 22-character code line at a time; each displayed line has its own copy button. Pasting the full backup is rejected before an API request.

## Recovery and security actions

The forgot-password page asks for an account username. Passkey recovery begins an account-bound WebAuthn assertion and returns a short-lived reset grant after verification. A saved recovery code may instead be submitted with the new password. The reset transaction changes the bcrypt hash, consumes the grant or code once, invalidates other recovery challenges, increments `users.auth_version`, deletes desktop refresh sessions, and records a security event. The user signs in normally afterward. Public cookie/Bearer tokens are checked against the current auth version on each protected request; pending desktop PKCE codes and rotating refresh sessions carry that version too, including in-flight exchanges. Missing accounts and invalid proofs receive generic responses.

Password and account-username changes, passkey addition/removal, recovery-code regeneration, and permitted self-deletion require a fresh passkey assertion. The resulting one-use proof is bound to the browser session and one operation, and expires after five minutes. A saved recovery code can issue a passkey-add proof when all passkeys are unavailable. Password-only login cannot use that path. The final passkey cannot be removed until another has been enrolled and successfully asserted. Profile edits keep ordinary session and CSRF checks without a passkey prompt.

If password, every passkey, and every recovery code are lost, automatic recovery is unavailable. Email cannot substitute for these proofs. Admin owner password reset is a separate private operation and does not act as public self-service recovery.
