# Container image and clean-host verification

TODO 18's clean-host build, runtime, persistence, isolation, and scan procedure
have been verified on a clean Linux VM. Any vulnerability-gate findings remain
a mandatory pre-publication task under TODO 21. The verification creates an
isolated Compose project, fresh PostgreSQL and TLS volumes, temporary
credentials, and development-only certificates. It never uses or deletes the
normal project volumes.

Before startup, the script asks Docker to probe an unused subnet from its
verification-only candidate range, removes the probe network, and supplies the
selected subnet plus matching proxy/application addresses to Compose. This
allows verification to run while the normal `172.30.0.0/24` project network
still exists.

## Runtime posture

Every long-running container has a read-only root filesystem, drops all Linux
capabilities, and enables `no-new-privileges`.

| Service | Runtime identity | Writable locations |
| --- | --- | --- |
| Public Go service | `1000:1000` | None |
| Admin Go service | `1000:1000` | None |
| Nginx proxy | `101:101` | Bounded `/tmp` and generated-config `tmpfs` mounts |
| Admin Nginx proxy | `101:101` | Bounded `/tmp` and generated-config `tmpfs` mounts |
| PostgreSQL | `70:70` | `pgdata`, `/var/run/postgresql` and `/tmp` |

The short-lived `tls-init` helper is the only root container. It has no
network, a read-only root filesystem, and only `CHOWN` and `DAC_OVERRIDE`. It
copies exactly `tls.crt` and `tls.key` from the configured read-only host
directory into a private Docker volume, sets the proxy UID as owner, and exits.
This lets Nginx stay non-root without making the host TLS private key
world-readable.

Do not add writable application mounts merely to make debugging convenient.
Use logs, database queries, or an explicitly launched disposable diagnostic
container instead.

## Pinned image inputs

Readable patch tags document the selected release. The adjacent manifest-list
digest prevents the tag from silently changing the selected base or external
service image. Repository-built images must still be rebuilt and scanned for
each release because their Go modules and installed CA/timezone packages are
separate inputs.

| Purpose | Pinned image |
| --- | --- |
| Go builder | `golang:1.26.10-alpine3.23@sha256:107301490755aa2ea1b0b43788b6e62cff2faae45a538028b193becc06aaffba` |
| Go runtime/helper base | `alpine:3.23.6@sha256:85fe1e81d6758c208f3e1eed4338a1997e19d4be002d4dd32d3100c9a8c010a0` |
| Nginx base | `nginxinc/nginx-unprivileged:1.30.3-alpine3.23@sha256:b3f2436575bd5be7386518084d842dac414ab4962712afa31e99e0942a56e3b2` |
| PostgreSQL base | `postgres:16.15-alpine3.23@sha256:621a761097839bdb50207afd6b87a72f38e2d718dd46c3d744828d8917c4f1e0` |
| Trivy scanner | `aquasec/trivy:0.74.0@sha256:62b1e65e8869bc4b4c6aa4fa2b21595256c7c2f6018a9d9ad61caf87187c1969` |

The proxy and database are repository-built images layered on those pinned
bases. Their build targets apply current Alpine security updates. The database
target also replaces the official image's vulnerable Go-based `gosu` helper
with a statically linked C `su-exec` implementation and rewrites the inherited
entrypoint to invoke it. Verification records the final helper-path layout,
while the image scan remains the authoritative vulnerability gate. Both
derived images are included in the release vulnerability scan.

When updating an image, select a supported patch release, retrieve its
multi-platform manifest digest from the publisher registry, update every
reference and this table together, then run the complete clean-host check.
Never change only the digest while leaving a misleading patch tag. Digest
updates are deliberate maintenance and must be reviewed rather than performed
silently on the production host.

## Run on a Linux VM

The host needs Git, Bash, Docker Engine, the Docker Compose v2 plugin, internet
access to the pinned registries and Trivy vulnerability database, and enough
free disk space for uncached builds and image archives. Host ports 80, 443,
8081, and 8444 must be unused. Go, Node, Python, OpenSSL, and Trivy do not need to be
installed on the VM.

From a fresh repository checkout:

```text
bash ./scripts/verify_containers.sh
```

`make container-verify` is the equivalent convenience target when GNU Make is
installed.

The script performs these checks:

1. Validates Compose without rendering temporary secrets to the terminal.
2. Builds every repository image without cache and pulls exact external image
   digests.
3. Generates an isolated development certificate through the pinned Docker
   build, starts PostgreSQL, the public service and Nginx, and waits for health.
4. Bootstraps one temporary owner, starts the admin service and its separate
   HTTPS proxy, verifies public and loopback-only admin HTTPS health paths, and checks the HTTP to
   configured-host HTTPS redirect.
5. Proves the app and database ports are not published and both admin bindings
   are `127.0.0.1` only.
6. Inspects every long-running container for the expected user, read-only root
   filesystem, dropped capabilities, and `no-new-privileges`, then confirms a
   root-filesystem write fails.
7. Recreates PostgreSQL and confirms the bootstrapped database row survives in
   the named volume.
8. Scans every public, admin, helper, proxy, and database image.

The project name always starts with `timebank-verify-`. Cleanup refuses any
other project name before using `docker compose down --volumes`, which limits
deletion to the fresh verification volumes. Temporary secrets and certificate
keys are removed. Reports remain under ignored `artifacts/container-verification/`.

## Vulnerability policy

Run the scanner separately against the current Compose images with:

```text
make container-scan
```

The pinned Trivy container receives saved image archives rather than the
Docker socket. A complete JSON report, including unfixed findings, is written
under ignored `artifacts/container-scan/`. The release gate fails for:

- a supported package with a fixable `HIGH` or `CRITICAL` vulnerability; or
- an end-of-life base operating system.

`make container-scan` and clean-host verification apply this gate to every
image. The server release workflow uses `--gate-repository-images-only` so the
same gate blocks publication of the six images built by this repository.
Third-party monitoring images are still scanned, their findings appear as
workflow warnings, and every JSON report is attached to the workflow run and
release. Scanner execution failures remain fatal. Review external findings and
update their Compose tags when patched upstream images become available.

Trivy's vulnerability database and temporary downloads use the ignored,
disk-backed `artifacts/trivy-cache/` directory by default. This avoids putting
the database in the scanner container's small in-memory `/tmp` filesystem and
also lets later scans reuse the download. Set `TRIVY_CACHE_DIR` to use a
different host directory; the cache can be removed safely when no scan is
running.

An unfixed finding is not hidden: it remains in the complete report and must
be evaluated for reachability and deployment impact. A temporary exception
must record the CVE, image digest, reason, compensating control, owner, review
date, and expiry. Do not add an unexplained global ignore entry.

The scan is evidence for the exact image digest at that time, not a permanent
claim that the image remains vulnerability-free. Build and scan every release
image again before publishing it.

## Normal local certificate generation

Linux operators without Go installed may generate the ignored local
certificate files through Docker:

```text
docker compose --profile tools build certgen
docker compose --profile tools run --rm --no-deps --user "$(id -u):$(id -g)" certgen -out /output
```

The existing `go run ./scripts/generate_dev_tls.go` path remains available to
developers with Go installed. Neither path overwrites an existing certificate
unless the generator receives `-force` explicitly.

## Evidence and completion

Record the successful VM date, Linux distribution, kernel, Docker Engine and
Compose versions, Git commit, resolved image references, and retained report
directory here or in the release record. Do not mark TODO 18 complete merely
because the configuration was reviewed on a machine without Docker.

Current status: repository implementation complete; clean Linux VM execution
and recorded passing evidence are still pending.
