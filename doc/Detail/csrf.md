# Public CSRF policy

The public HabitReserve web application and its cookie-authenticated API are
same-origin only. The browser uses an HTTP-only JWT session cookie plus a
signed CSRF token for every state-changing request. Desktop and other API
clients that explicitly authenticate with `Authorization: Bearer` do not use
CSRF tokens because browsers do not attach that header automatically.

The private admin service has a separate server-side session and CSRF design.
Its token and cookie must not be shared with the public service.

## Browser session flow

Successful public login sets two host-only cookies:

- `timebank_session` contains the signed JWT. It is HTTP-only, `SameSite=Lax`,
  and JavaScript cannot read it.
- `timebank_csrf` contains an HMAC value derived from the exact session JWT.
  It is readable by same-origin JavaScript, `SameSite=Strict`, and contains no
  account data or reusable authentication credential.

Both cookies use `Path=/`, have the same lifetime, omit `Domain`, and use
`Secure` when the request is HTTPS. Logout and account deletion clear both.
No CSRF state or image of the session token is stored in PostgreSQL.

For `POST`, `PUT`, `PATCH`, and `DELETE`, `account-nav.js` reads
`timebank_csrf` and sends it as `X-CSRF-Token`. The server requires both the
cookie and header values to be valid HMACs for the presented session JWT. It
uses constant-time HMAC comparison and returns the normal JSON error shape
with HTTP 403 when validation fails. `Sec-Fetch-Site: cross-site` is rejected
as an additional browser signal; the signed token remains the primary check.

`GET`, `HEAD`, and `OPTIONS` do not require a token and must not change durable
application state. EventSource connections therefore remain ordinary
authenticated GET requests.

## Credential separation

Authentication gives an explicit Bearer header precedence over the cookie. A
malformed Bearer header fails authentication and never falls back to a valid
browser cookie.

- Cookie plus unsafe method: require the session-bound CSRF token.
- Bearer token plus unsafe method: do not require a CSRF token.
- Cookie plus safe method: do not require a CSRF token.

This preserves the Windows desktop client's API and SSE behavior. The desktop
token exchange and refresh-token logout endpoints are not browser-cookie
operations and remain outside the public CSRF middleware.

## Login and registration

Login and registration happen before an authenticated CSRF token exists. The
same-origin browser sends `X-TimeBank-Browser: 1` on those JSON requests. A
cross-origin HTML form cannot add that custom header, and this server does not
enable credentialed CORS. Requests identified by Fetch Metadata as cross-site
are also rejected.

The header is not a secret. Non-browser tools may set it when intentionally
calling registration or login. All decoded request bodies must use
`Content-Type: application/json`.

The `/desktop/authorize` navigation is an intentional exception to the unsafe
method rule. It is a GET-based browser authorization redirect that requires an
explicit login and is protected by its validated loopback redirect, caller
state, short-lived one-time code, and PKCE challenge.

## Adding or changing routes

New authenticated public routes must remain behind `AuthHandler.Authenticate`.
State changes must use `POST`, `PUT`, `PATCH`, or `DELETE`; the shared
authentication middleware then applies CSRF only when the request used the
session cookie. Browser code should call `TimeBankAuth.api` instead of raw
`fetch`, so the marker and CSRF header are attached consistently.

Do not put CSRF tokens in URLs, browser local storage, logs, audit records, or
error responses. Do not add credentialed cross-origin browser access without
an explicit allowed-origin design, preflight tests, and a review of this
policy. The HTTPS and forwarded-host trust boundary is defined in
[`reverse_proxy.md`](reverse_proxy.md). Only a configured trusted proxy may use
`X-Forwarded-Proto` to cause Secure cookies; a direct client cannot spoof it.
