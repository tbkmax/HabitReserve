# HTTPS reverse proxy and trusted forwarding

The Docker Compose topology has one public entry point: host ports 80 and 443
map to an unprivileged Nginx process on container ports 8080 and 8443. The
public Go service listens on port 8080 only inside the Compose network.
PostgreSQL remains on the private database network. A separate unprivileged
Nginx container serves admin HTTPS on host loopback port 8444; the admin Go
service still binds to host loopback port 8081 for health and explicit direct
access.
The Go metrics listeners and monitoring exporters stay on the private Compose
network without published ports. Grafana and the local alert inbox bind to
host loopback only; neither is exposed through the public or admin proxy. See
[monitoring](monitoring.md).

```text
browser/desktop -> Nginx :80/:443 -> public Go service :8080 -> PostgreSQL
operator        -> 127.0.0.1:8444 -> admin Nginx -> admin service -> PostgreSQL
```

Port 80 redirects to HTTPS. Nginx terminates TLS, overwrites forwarding
headers, and sends the request to the public service. The public container
trusts forwarding metadata only when the direct socket peer is the fixed Nginx
container address `172.30.0.2`. The application setting is therefore
`TRUSTED_PROXY_CIDRS=172.30.0.2/32` inside the public container. Do not add a
general private-network range or an internet-facing load-balancer range
without first confirming that only trusted infrastructure can originate
connections from it.

The public Go container uses `172.30.0.3` on the same network. Docker assigns
dynamic public-network addresses only from `172.30.0.128/25`, leaving both
fixed addresses available even when monitoring containers start first.

If `172.30.0.0/24` conflicts with an existing Docker or host network, change
`PUBLIC_NETWORK_SUBNET`, `PUBLIC_PROXY_IP`, `PUBLIC_APP_IP`, and
`PUBLIC_DYNAMIC_IP_RANGE` together. Keep the dynamic range inside the subnet
and clear of both fixed addresses.
Compose derives `TRUSTED_PROXY_CIDRS` from `PUBLIC_PROXY_IP`; a mismatch
intentionally makes forwarded metadata untrusted. The clean-host verification
script probes for an unused temporary subnet automatically, so it can run
beside the normal Compose project without reusing `172.30.0.0/24`.

The admin proxy and Go service use a separate `admin-access` bridge with fixed
addresses `172.31.0.2` and `172.31.0.3`. The admin service trusts forwarded
HTTPS metadata only from `172.31.0.2/32`. If that bridge conflicts with a
host network, change `ADMIN_NETWORK_SUBNET`, `ADMIN_PROXY_IP`, and
`ADMIN_APP_IP` together. The clean-host verification uses a separate temporary
admin subnet.

Nginx runs as UID/GID 101 with a read-only root filesystem. Its generated
configuration and request temporary files use bounded `tmpfs` mounts. A
network-disabled one-shot helper copies only `tls.crt` and `tls.key` from
`TLS_CERTS_DIR` into a private Docker volume, restricts the key to the proxy
identity, and exits. This preserves a non-root proxy without making the host
private key world-readable. See
[`container_verification.md`](container_verification.md) for the complete
runtime posture and clean-host checks.

## Local Docker setup

Create a development-only certificate before starting Compose:

```text
python3 scripts/generate_env.py
go run ./scripts/generate_dev_tls.go
docker compose up -d --build
```

See [`production_configuration.md`](production_configuration.md) for the
configuration generator and automatic owner initialization.

If the development certificate is regenerated while Compose is already
running, re-import the certificate and recreate both proxies with
`docker compose up -d --force-recreate tls-init proxy admin-proxy`. Nginx
loads certificates at startup and otherwise continues serving the previous
certificate from its private volume and memory.

Open `https://localhost`. The development CA is self-signed, so a browser or
API client will report the server certificate as untrusted until
`deploy/nginx/certs/dev-ca.crt` is deliberately trusted locally. The generated
CA, server certificate, and private key are ignored by Git. Never use these
development certificates for a public deployment.

Passkey registration and recovery use this HTTPS origin. Keep
`WEBAUTHN_RP_ID=localhost` and `WEBAUTHN_ORIGIN=https://localhost` for local
Compose tests. The direct `http://localhost:8080` Go process cannot perform
passkey ceremonies. `PASSKEY_SIGNUP_REQUIRED` defaults to `true`; use the
configured HTTPS origin for new account registration and passkey sign-in.

For the admin dashboard, the full Compose startup initializes the owner as
described in [`admin_operations.md`](admin_operations.md). Open
`https://localhost:8444/login`. The admin proxy
uses the same local certificate. Port 8444 is bound to host loopback only and
must be forwarded through an SSH tunnel when Docker runs on another host.

The public container is intentionally unavailable at `localhost:8080` in the
Compose topology. Run `go run ./cmd/server` separately only when a focused,
direct HTTP development path is useful. Direct execution should leave
`TRUSTED_PROXY_CIDRS` empty.

The Windows tracker defaults to `https://localhost`. When it runs from this
source checkout—or as `desktop/dist/HabitReserve.exe` built inside the
checkout—it automatically adds `deploy/nginx/certs/dev-ca.crt` to its verified
TLS context. `HABITRESERVE_TLS_CA_FILE` can provide an explicit path after the
executable is moved or installed elsewhere. For example, from the repository
root in PowerShell:

```powershell
$env:HABITRESERVE_SERVER_URL = "https://localhost"
$env:HABITRESERVE_TLS_CA_FILE = (Resolve-Path "deploy/nginx/certs/dev-ca.crt")
```

The browser used for PKCE login must also trust that local CA or have the local
certificate warning accepted deliberately.

### Docker in a VM, desktop client on Windows

Generate the certificate in the checkout where Docker Compose actually runs.
If Docker runs in a Linux VM but the desktop client is built from a separate
Windows checkout, those checkouts otherwise create different development CAs.
The desktop client must trust the CA that signed the certificate served by the
VM's Nginx container.

Copy only the public `deploy/nginx/certs/dev-ca.crt` from the VM to Windows over
the trusted SSH connection. Never copy `tls.key`. Either replace the Windows
checkout's development CA with that public VM CA before building/running the
client, or save it elsewhere and set `HABITRESERVE_TLS_CA_FILE` to its Windows
path before starting the client. The browser and desktop client must both use
that same VM CA.

From the Windows repository root, the automated copy-and-verification target
is:

```powershell
make desktop-dev-ca VM_SSH=user@server1 VM_PROJECT_PATH=~/projects/go_server_template
```

Use `desktop-dev-ca-trust` with the same arguments to additionally import the
CA into the current Windows user's Trusted Root store for Edge/Chrome. The
trust action is deliberately separate because it changes the user's trust
store. Run `make desktop-dev-ca-untrust` when retiring the environment. The
script never transfers the server certificate private key. See
`doc/habitreserve_desktop.md` for prerequisites and the production build target.
The complete build, certificate-rotation, cleanup, and production CD procedure
is in [the desktop build and release runbook](desktop_build_and_release.md).

On Linux, compare the certificate file mounted into Nginx with the host file
using `sha256sum`:

```text
sha256sum deploy/nginx/certs/tls.crt
sudo docker compose exec proxy sha256sum /etc/nginx/tls/tls.crt
```

These hashes must match. The `certutil -hashfile` syntax is for Windows
Certificate Services; Linux distributions often provide a different NSS tool
with the same name.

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
   Set `WEBAUTHN_RP_ID` to that hostname and `WEBAUTHN_ORIGIN` to the exact
   `https://` origin. Keep these stable; changing an RP ID makes existing
   passkeys unusable at the new domain.
2. Replace `deploy/nginx/certs/tls.crt` and `tls.key` with a publicly trusted
   certificate and private key for that hostname. Keep both out of Git and
   restrict access to the private key.
3. Give the VM an intentional public route/address and allow inbound TCP 80
   and 443 in both the cloud firewall/security group and any operating-system
   firewall. Docker's published ports do not bypass those outer controls.
4. Do not allow public inbound traffic to 8080, 8081, or 5432. Restrict SSH to
   a known operator address or use the cloud provider's managed access path.
5. Keep admin access behind an SSH tunnel or private network.
6. Verify the result from a different network, not only with a request made
   inside the VM. Check both the HTTPS site and that private ports are closed.
7. Verify certificate renewal before the first expiry.
8. Complete every smoke test in TODO 21 through the real public hostname.

For the initial single-host deployment, the simplest topology is a public VM
running this Nginx container directly. If a cloud load balancer or CDN is later
placed in front of Nginx, its addresses become another proxy trust layer. Do
not simply trust all cloud/private ranges: define the load balancer-to-Nginx
header contract and update the client-IP chain tests before relying on those
headers for rate limiting.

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
docker compose up --build proxy
```

Before treating the container path as release-ready, run `make
container-verify` on a clean Linux Docker host. That isolated procedure also
checks published ports, non-root/read-only enforcement, volume persistence,
and vulnerability results for the exact image inputs.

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
