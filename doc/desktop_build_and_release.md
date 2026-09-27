# Desktop client build and release runbook

This runbook describes how to build the Windows Time Bank Tracker during local
development and how to turn that process into a production continuous-delivery
(CD) pipeline later. It also lists the cleanup required after development,
certificate rotation, installation testing, and production CI runs.

The desktop client and Linux server are separate release artifacts. Build the
desktop executable on Windows. Build and run the Go services, PostgreSQL, and
Nginx on Linux or in Linux CI. Do not build Windows releases on the live server
VM.

## Security boundaries

- `deploy/nginx/certs/tls.key` is the HTTPS server private key. It remains on
  the server and must never be copied to Windows, committed, or packaged.
- `deploy/nginx/certs/tls.crt` is the server certificate. Nginx serves it; the
  desktop build does not need a copy.
- `deploy/nginx/certs/dev-ca.crt` is the public development CA certificate. It
  may be copied to a Windows development machine and deliberately trusted for
  local testing only.
- A production server uses a publicly trusted HTTPS certificate. Production
  clients do not package or manually trust `dev-ca.crt`.
- A Windows Authenticode code-signing certificate signs the executable and
  installer. It is a separate credential from the server HTTPS certificate.

## Local development build

### Topology

The supported split development setup is:

```text
Windows browser and desktop client
             |
             | https://localhost
             v
Linux VM: Nginx :443 -> Go app :8080 -> PostgreSQL
```

The generated development server certificate is valid for `localhost`. If the
client connects directly to a VM IP address or a different hostname, certificate
hostname verification will fail. Use the configured localhost/VM forwarding
path or generate a deliberately reviewed certificate for the hostname in use.

### Requirements

Linux VM:

- Go, Docker, and Docker Compose;
- this repository checked out on the VM; and
- SSH access from Windows.

Windows build machine:

- 64-bit Windows;
- Python 3.12 or newer;
- GNU Make for the documented convenience targets;
- Windows OpenSSH Client or Git for Windows (`ssh.exe` and `scp.exe`); and
- this repository checked out on Windows.

The build script creates `desktop/.venv` when necessary and installs the
declared Python development dependencies. Package installation requires network
access when the dependencies are not already cached.

### First-time VM setup

From the VM repository root, generate the ignored development CA, server
certificate, and server private key only if they do not already exist:

```bash
make dev-cert
docker compose up -d --build
```

The certificate generator refuses to overwrite existing files unless rotation
is explicitly requested. Do not regenerate the CA on every startup: doing so
invalidates the CA already trusted on Windows.

Confirm the public endpoint from Windows at `https://localhost`. Ports 80 and
443 must be allowed through the VM and cloud firewall for the path being used.
Ports 8080, 8081, and 5432 remain non-public.

### First-time Windows setup and build

From the Windows repository root, confirm which SSH tools the setup script will
use:

```powershell
make desktop-dev-tools
```

For the current example VM and checkout, perform the public-CA copy, SHA-256
verification, current-user trust, desktop tests, and executable build in one
command:

```powershell
make desktop-dev-setup `
  VM_SSH=username@serverIP `
  VM_PROJECT_PATH=~/projects/go_server_template
```

The first connection may ask the operator to verify the VM SSH host fingerprint
and enter an SSH password. Verify the fingerprint through the cloud console or
another trusted channel before accepting it.

The setup script:

1. locates OpenSSH even when 32-bit Windows PowerShell redirects `System32`;
2. downloads only the VM's public `dev-ca.crt` into a temporary directory;
3. compares its SHA-256 hash with the VM file;
4. confirms the downloaded certificate is a CA certificate;
5. writes it to `deploy/nginx/certs/dev-ca.crt` in the Windows checkout;
6. imports it into the current user's Trusted Root store;
7. runs the desktop tests; and
8. builds `desktop/dist/TimeBankTracker.exe`.

It never requests or copies `tls.key`.

For a copy without changing the Windows trust store, use:

```powershell
make desktop-dev-ca `
  VM_SSH=username@serverIP `
  VM_PROJECT_PATH=~/projects/go_server_template
```

For a copy plus current-user trust without building, use
`desktop-dev-ca-trust` with the same variables.

### Routine development builds

After the VM CA has been copied and trusted, ordinary code changes only require:

```powershell
make desktop-build
```

The build script:

- creates or reuses `desktop/.venv`;
- installs the declared development dependencies;
- runs the desktop test suite;
- embeds the development origin `https://localhost`;
- builds the single-file executable with PyInstaller; and
- builds a versioned installer too when Inno Setup 6 is installed.

The main development output is:

```text
desktop/dist/TimeBankTracker.exe
```

The server does not need to be running while this executable is compiled. It
must be reachable when browser login, API calls, and SSE behavior are tested.

### Development CA rotation

Rotate the development CA only when it is compromised, expired, or the
development environment is deliberately being replaced.

The safe order is:

1. On Windows, remove trust for the old CA while the old local
   `dev-ca.crt` is still present:

   ```powershell
   make desktop-dev-ca-untrust
   ```

2. On the VM, generate the replacement files explicitly:

   ```bash
   go run ./scripts/generate_dev_tls.go -force
   docker compose up -d --force-recreate proxy
   ```

3. On Windows, copy, trust, and build against the replacement CA:

   ```powershell
   make desktop-dev-setup `
     VM_SSH=username@serverIP `
     VM_PROJECT_PATH=~/projects/go_server_template
   ```

If the Windows CA file was overwritten before the old CA was removed, open the
current user's certificate manager and remove the obsolete certificate named
`Time Bank local development CA` by its old thumbprint. Do not remove unrelated
trusted roots with a similar display name.

## Local development cleanup

Perform the applicable steps when retiring the VM, rotating its CA, handing the
machine to another user, or finishing an installation test.

### Revoke the desktop login

Use **Log out** in Time Bank Tracker before uninstalling or deleting a test
build. This revokes the rotating refresh token on the server and removes it
from Windows Credential Manager. If the client is no longer accessible, revoke
the session through an available account/admin recovery path.

### Remove the development CA trust

Run this before deleting or replacing the local CA file:

```powershell
make desktop-dev-ca-untrust
```

This removes only the certificate matching the thumbprint of the checkout's
current `deploy/nginx/certs/dev-ca.crt` from the current user's Root store.
Firefox may use a separate certificate store; remove the same CA there if it
was imported manually.

### Remove generated Windows build files

From the repository root, these directories can be removed when their artifacts
are no longer needed:

```powershell
Remove-Item -Recurse -Force `
  .\desktop\build, `
  .\desktop\dist, `
  .\desktop\installer `
  -ErrorAction SilentlyContinue
```

The virtual environment is reusable. To reclaim its disk space or force a clean
dependency environment, remove it separately:

```powershell
Remove-Item -Recurse -Force .\desktop\.venv -ErrorAction SilentlyContinue
```

These paths are ignored by Git. Never substitute a repository root, home
directory, variable, or wildcard for the explicit paths above.

Clear diagnostic overrides from the current PowerShell session if they were
set manually:

```powershell
Remove-Item Env:\TIME_BANK_SERVER_URL -ErrorAction SilentlyContinue
Remove-Item Env:\TIME_BANK_TLS_CA_FILE -ErrorAction SilentlyContinue
```

Uninstall a test installer through **Windows Settings > Apps > Installed apps**.

### Retire the VM development certificates

Stop the proxy before removing its certificate files. `docker compose down`
stops the Compose services without deleting the PostgreSQL volume; do not add
`--volumes` unless destroying the database is separately intended and backed
up. When the development environment is permanently retired, remove these
three ignored files from the VM checkout individually:

```text
deploy/nginx/certs/dev-ca.crt
deploy/nginx/certs/tls.crt
deploy/nginx/certs/tls.key
```

Do not run `scripts/resetDb.sh` as part of desktop cleanup.

## Production continuous-delivery process

Production uses a real public HTTPS origin such as
`https://time.example.com`. The release build embeds that origin, while
`TIME_BANK_SERVER_URL` remains an operator-only diagnostic override.

### Decisions required before enabling CD

Decide and record:

1. the final public HTTPS origin;
2. the CI/CD provider and whether Windows runners are hosted/ephemeral or
   self-hosted;
3. the code-signing method: a certificate installed in the runner's Windows
   certificate store, a hardware-backed key, or a managed signing service;
4. the installer publishing location and access policy;
5. the application update channel and rollback policy; and
6. which production deployment requires a manual approval.

The current build script supports SignTool with a certificate accessible by
thumbprint in the Windows certificate store. A managed cloud-signing service
may require adapting the signing step before CD is enabled.

The repository does not yet have one authoritative version source. Before
tagging a release, keep the version in `desktop/pyproject.toml` and
`desktop/src/time_bank_tracker/__init__.py` aligned with the version passed to
the build. The build parameter currently controls the installer metadata,
artifact filenames, and packaged build configuration; a future version-system
task should remove this manual synchronization and add Windows executable
version resources.

### Windows release-runner requirements

- 64-bit Windows with Python 3.12 or newer;
- Inno Setup 6;
- Windows SDK SignTool available as `signtool.exe` on `PATH`;
- the selected code-signing identity and private-key access;
- network access to the Python package source and timestamp service; and
- access to upload artifacts to the controlled release store.

GNU Make is optional in CI. Calling `desktop/build.ps1` directly avoids adding
Make as a runner dependency.

### Recommended delivery stages

#### 1. Select and validate a release

- Merge reviewed changes.
- Update and verify the version values.
- Create an immutable Git tag such as `v1.0.0`.
- Trigger both server and Windows jobs from that same tag/commit.
- Reject a pipeline when its requested version does not match the tag.

Do not rebuild and replace an already published version number. Correct the
source and publish a new version.

#### 2. Test and build the server artifacts

On Linux CI:

- run `go test ./...` and `go vet ./...`;
- run the browser JavaScript tests;
- validate `docker compose config`;
- build the public and admin images;
- scan dependencies, source, secrets, and images; and
- push immutable images identified by version and digest.

Before TODO 20 moves these checks into CI, run `make container-verify` on the
clean Linux verification VM. The exact image pins, read-only/non-root
assertions, vulnerability gate, and retained evidence are defined in
[`container_verification.md`](container_verification.md).

The production VM should pull the approved images. Avoid compiling releases on
the live VM. Back up and verify restore procedures before deploying a release
that contains forward-only database migrations.

Use the migration compatibility and isolated restore procedure in
[`database_backup_and_recovery.md`](database_backup_and_recovery.md) before
releasing such a server image; an older binary must not be started against an
untested newer schema.

#### 3. Deploy and verify staging

- Deploy the exact server image digests to a staging environment.
- Use a staging HTTPS hostname with a publicly trusted certificate.
- Keep staging secrets separate from production.
- Verify health, login, PKCE exchange, timer APIs, and SSE reconnect behavior.

An internal staging desktop build can use a prerelease version and the staging
origin. Do not publish it as the production artifact.

#### 4. Build and sign the Windows release

Import or expose the signing identity using the CI provider's protected secret
or signing integration. Never place a PFX file, password, private key, or token
in the repository or command log.

With Make installed:

```powershell
make desktop-release `
  SERVER_URL=https://time.example.com `
  VERSION=1.0.0 `
  SIGNING_CERT_THUMBPRINT=0123456789ABCDEF0123456789ABCDEF01234567
```

The direct CI invocation is:

```powershell
.\desktop\build.ps1 `
  -Release `
  -ServerUrl "https://time.example.com" `
  -Version "1.0.0" `
  -SigningCertificateThumbprint "0123456789ABCDEF0123456789ABCDEF01234567"
```

The release build rejects HTTP, localhost, URL credentials, paths, query
strings, and fragments. It runs desktop tests, embeds the production origin,
builds and signs the portable executable, builds and signs the installer, and
writes SHA-256 checksums.

Expected artifacts:

```text
desktop/installer/TimeBankTracker-1.0.0.exe
desktop/installer/TimeBankTracker-Setup-1.0.0.exe
desktop/installer/SHA256SUMS-1.0.0.txt
```

For a private installation test before signing is configured:

```powershell
make desktop-release-unsigned `
  SERVER_URL=https://time.example.com `
  VERSION=1.0.0
```

Unsigned artifacts are not production releases and must not be published.

#### 5. Verify the release artifacts

Before upload, require successful Authenticode signatures:

```powershell
Get-AuthenticodeSignature `
  .\desktop\installer\TimeBankTracker-1.0.0.exe, `
  .\desktop\installer\TimeBankTracker-Setup-1.0.0.exe
```

Both results must be `Valid`, and the signer must match the approved publisher.
Compare freshly calculated SHA-256 values with the generated checksum file.
Archive the checksums, signature results, dependency/security reports, source
commit, image digests, and build logs as release evidence.

#### 6. Smoke-test the installed client

Install the exact signed artifact on a clean Windows test machine. Verify:

- the installer name, publisher, version, install/uninstall behavior, and icon;
- browser login and the PKCE callback;
- token refresh after restarting the client;
- work, play, and stop actions;
- authoritative synchronization with the browser;
- SSE disconnect/reconnect behavior;
- overlay, global hotkeys, and system tray behavior;
- logout and refresh-token revocation; and
- the real HTTPS certificate chain without `TIME_BANK_TLS_CA_FILE` or a
  development CA.

#### 7. Approve production and publish

- Deploy the compatible server release before publishing a client that depends
  on its API changes.
- Complete the real-domain, firewall, TLS-renewal, cookie, CSRF, and PKCE checks
  in TODO 21.
- Require a manual production approval for the first deployment process.
- Publish the immutable installer, portable executable, checksums, release
  notes, and supported-version information.
- Keep previous signed releases available according to the rollback and
  support policy.

## Production CI cleanup

Prefer an ephemeral hosted Windows runner. Destroying the runner after the job
removes its workspace, virtual environment, imported certificate, and transient
credentials. The published artifacts and release evidence must already be in
controlled external storage before runner disposal.

`desktop/build.ps1` already removes its temporary packaged-configuration file,
restores its temporary environment override, and restores the caller's working
directory even when the build fails.

For a self-hosted runner, use a guaranteed post-job/finally step to:

1. upload and verify the intended artifacts before deletion;
2. remove any temporarily imported code-signing certificate and private key;
3. securely delete any temporary PFX and password material;
4. clear provider access tokens and temporary environment variables;
5. remove `desktop/build`, `desktop/dist`, and `desktop/installer` from the CI
   workspace;
6. clean or recreate the job workspace without touching unrelated repositories;
   and
7. retain only deliberately configured dependency caches that contain no
   credentials or release artifacts.

Do not remove a signing identity from a shared machine unless the pipeline
installed that exact identity for the job and recorded its thumbprint. Managed
signing or an ephemeral runner is preferred over placing an exportable signing
private key on a long-lived host.

## Rollback notes

- Server rollback redeploys a previously approved image digest. Confirm schema
  compatibility because migrations are forward-only.
- A published desktop executable cannot be recalled from installed machines.
  Publish a corrected, higher version and preserve server API compatibility
  across the supported client versions.
- Do not silently replace files for an existing version; signatures and
  checksums would no longer represent one immutable release.
- If a signing key is compromised, stop releases, revoke the certificate,
  rotate CI credentials, preserve incident evidence, and publish recovery
  guidance through a trusted channel.

## Quick checklists

Local development:

- [ ] VM development certificate exists and Nginx serves it.
- [ ] `make desktop-dev-tools` finds SSH and SCP.
- [ ] The expected SSH host fingerprint was verified.
- [ ] Only `dev-ca.crt` was copied to Windows.
- [ ] `make desktop-dev-setup ...` completed.
- [ ] Browser login, timer actions, SSE, overlay, and hotkeys work.
- [ ] Logout and `make desktop-dev-ca-untrust` are performed when retiring the
      environment.

Production delivery:

- [ ] Source tag, desktop version, server images, and build version agree.
- [ ] Server images are immutable and identified by digest.
- [ ] The embedded origin is the real public HTTPS origin.
- [ ] No development CA or server private key is in an artifact.
- [ ] Executable and installer signatures are valid and timestamped.
- [ ] SHA-256 checksums and release evidence are retained.
- [ ] A clean-machine installation and end-to-end smoke test passed.
- [ ] TODO 21 real-domain checks passed.
- [ ] Temporary signing material and runner workspace were cleaned safely.
