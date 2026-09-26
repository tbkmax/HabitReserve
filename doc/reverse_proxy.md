# HTTPS reverse proxy and trusted forwarding

The Docker Compose topology has one public entry point: Nginx on ports 80 and
443. The public Go service listens on port 8080 only inside the Compose
network. PostgreSQL remains on the private database network, and the admin
service remains bound to host loopback on port 8081.

```text
browser/desktop -> Nginx :80/:443 -> public Go service :8080 -> PostgreSQL
operator        -> 127.0.0.1:8081 -> admin service       -> PostgreSQL
```

Port 80 redirects to HTTPS. Nginx terminates TLS, overwrites forwarding
headers, and sends the request to the public service. The public container
trusts forwarding metadata only when the direct socket peer is the fixed Nginx
container address `172.30.0.2`. The application setting is therefore
`TRUSTED_PROXY_CIDRS=172.30.0.2/32` inside the public container. Do not add a
general private-network range or an internet-facing load-balancer range
without first confirming that only trusted infrastructure can originate
connections from it.

The public Go container uses `172.30.0.3` on the same network. Both addresses
are explicit so Docker cannot dynamically assign the proxy's trusted `.2`
address to the application while the proxy is waiting for its health check.

If `172.30.0.0/24` conflicts with an existing Docker or host network, change
the Compose subnet, the proxy's static address, and
`TRUSTED_PROXY_CIDRS` together. A mismatch intentionally makes forwarded
metadata untrusted.

## Local Docker setup

Create a development-only certificate before starting Compose:

```text
go run ./scripts/generate_dev_tls.go
docker compose up --build
```

Open `https://localhost`. The development CA is self-signed, so a browser or
API client will report the server certificate as untrusted until
`deploy/nginx/certs/dev-ca.crt` is deliberately trusted locally. The generated
CA, server certificate, and private key are ignored by Git. Never use these
development certificates for a public deployment.

The public container is intentionally unavailable at `localhost:8080` in the
Compose topology. Run `go run ./cmd/server` separately only when a focused,
direct HTTP development path is useful. Direct execution should leave
`TRUSTED_PROXY_CIDRS` empty.

The Windows tracker still defaults to the focused direct-development address.
To test it against Compose, launch it with
`TIME_BANK_SERVER_URL=https://localhost`. Python/OpenSSL can trust the local CA
for that process through `SSL_CERT_FILE`. For example, from the repository root
in PowerShell:

```powershell
$env:TIME_BANK_SERVER_URL = "https://localhost"
$env:SSL_CERT_FILE = (Resolve-Path "deploy/nginx/certs/dev-ca.crt")
```

The browser used for PKCE login must also trust that local CA or have the local
certificate warning accepted deliberately.

## Forwarded-header contract

Nginx overwrites these values at the public trust boundary:

```text
Host:              validated Nginx host
X-Forwarded-Host:  validated Nginx host
X-Forwarded-Proto: http or https from the Nginx connection
X-Forwarded-For:   direct Nginx client address
Forwarded:         removed
```

Nginx deliberately uses `$remote_addr`, not `$proxy_add_x_forwarded_for`, so a
public client cannot prepend an address selected to bypass a rate limit. The
application still supports a bounded forwarding chain for a future trusted
load balancer. It walks that chain from right to left and stops at the first
untrusted address.

If the direct peer is not configured as trusted, all forwarding headers are
removed before handlers run. If a trusted peer supplies a malformed or overly
long forwarding value, that value is ignored and the security decision falls
back to direct connection data. An invalid `TRUSTED_PROXY_CIDRS` value prevents
the service from starting.

This resolved request information is used for:

- public and admin cookie `Secure` attributes;
- per-client application rate limits;
- request logging;
- any future use of the original external scheme or host.

The host is currently used only as normalized request metadata. Nginx rejects
an HTTPS host other than `PUBLIC_HOST`, and the HTTP redirect uses the configured
host instead of reflecting an untrusted `Host` header.

## SSE, CSRF, and caching

The four public event-stream routes disable Nginx response buffering, use a
one-hour upstream read timeout, and disable proxy caching. Ordinary proxy
responses also have proxy caching disabled. Nginx explicitly preserves
`X-CSRF-Token`, `X-TimeBank-Browser`, and the browser Fetch Metadata headers
used by the application CSRF policy.

The external browser origin must remain the same for pages and `/api/`: the
same scheme, hostname, and port. Do not add broad or credentialed CORS as part
of a deployment shortcut.

## Real deployment

For a real host:

1. Set `PUBLIC_HOST` in `.env` to the exact public hostname.
2. Replace `deploy/nginx/certs/tls.crt` and `tls.key` with a publicly trusted
   certificate and private key for that hostname. Keep both out of Git and
   restrict access to the private key.
3. Allow inbound TCP 80 and 443 only. Do not open 8080, 8081, or 5432.
4. Keep admin access behind an SSH tunnel or private network.
5. Verify certificate renewal before the first expiry.
6. Complete every smoke test in TODO 21 through the real public hostname.

HSTS is deliberately not set by the repository Nginx configuration yet. Add
it only after the real hostname, redirects, certificate renewal, and all
required subdomains have been verified. An incorrect HSTS policy can make a
site inaccessible until the browser policy expires.

## Verification

Run the application checks and validate the rendered Compose configuration:

```text
gofmt -w <changed Go files>
go test ./...
go vet ./...
docker compose config
docker compose up --build
```

Then verify through `https://localhost`, not the internal application port:

- `/health` returns `OK`;
- HTTP redirects to the configured HTTPS hostname;
- login produces `Secure`, `HttpOnly`, and SameSite session attributes;
- normal browser writes succeed and invalid CSRF writes fail;
- event streams deliver messages without buffering;
- different forwarded client addresses from the trusted proxy receive
  separate rate-limit identities;
- forwarding headers sent directly to a non-proxied Go process are ignored.

These local checks complete the repository implementation for TODO 16. They do
not complete TODO 21. TODO 21 is the later deployment acceptance step requiring
the real HTTPS hostname, real certificate, firewall boundary, desktop PKCE
flow, browser cookie inspection, and production smoke-test record.
