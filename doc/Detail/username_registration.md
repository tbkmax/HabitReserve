# Account username and registration

Each account has a case-insensitively unique `users.login_name` of 2–40 Unicode characters. Existing accounts were backfilled from their public display name. New passkey accounts use the chosen account username as their initial display name. Later profile edits change only `user_settings.display_name`; an account username changes only through a passkey-protected account action.

The registration page always creates a passkey. `POST /api/register/begin` validates username, password, and bounded guest timer state, and stores a short-lived pending registration with a password hash. `POST /api/register/finish` verifies the WebAuthn response and atomically creates the user, settings, timer import, passkey, and hashed recovery codes. No email is required. `PASSKEY_SIGNUP_REQUIRED` defaults to `true`, which closes the old direct `POST /api/register` route; setting it to `false` explicitly reopens that route for rollback.

Pending records do not reserve account usernames. They expire after the WebAuthn ceremony timeout, and at most three active pending records are kept per client address. A second finish cannot create a second account. Recovery codes are returned only in the successful finish response; a user whose response is lost can sign in and regenerate codes after a passkey check.

Browser login offers account username plus password or passkey. Existing-email API login is rejected under the default configuration and is absent from the browser form. An explicit rollback override restores the old API path. Email is unverified, is not proof of account ownership, and is never used for recovery. See [`account_recovery.md`](account_recovery.md).
