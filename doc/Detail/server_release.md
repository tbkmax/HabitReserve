# Server container releases

Pushing a version tag such as `v1.2.3` runs
[`server-release.yml`](../../.github/workflows/server-release.yml). The workflow
tests the Go services and browser JavaScript, validates Compose, builds all six
repository Docker targets, audits dependencies and Git history, and scans those
images plus the monitoring images.
The Git history scan uses exact fingerprints in `.gitleaksignore` for reviewed
documentation and test false positives; investigate any new finding before
adding an ignore entry.
It then publishes versioned public, admin, proxy, database, TLS initializer,
and certificate-generator images to GitHub Container Registry (GHCR), and
creates a GitHub Release. A failing test, build, or vulnerability gate on a
repository-built image prevents release creation. Third-party monitoring image
findings are reported as workflow warnings and retained for operator review;
their upstream release cadence is outside this repository's control. A scanner
execution error still fails the release. The workflow does not deploy to a server.

The release includes:

- `habitreserve-deploy-VERSION.tar.gz`: Compose configuration, tracked deploy
  files, `.env.example`, environment generator, this release guide,
  `release-images.env`, and the digest list;
- `habitreserve-images-VERSION.tar.gz.part-00` and any later numbered parts:
  a compressed `docker save` archive containing all six project images and the
  pinned third-party images used by the default Compose stack;
- `image-digests.txt`: GHCR digests for the six published project images;
- `habitreserve-scans-VERSION.tar.gz`: JSON vulnerability reports for every
  scanned image, including third-party monitoring images;
- `SHA256SUMS`: checksums for the other release assets.

The archive is built for `linux/amd64`. It contains no database contents,
credentials, TLS private keys, or Windows desktop installer. The Windows client
is released from the separate HabitReserve_Clients repository. GHCR package
visibility and download permissions follow the repository's package settings;
the image archive is available as a GitHub Release asset. Review the scan
reports and replace affected third-party images with fixed upstream releases
before exposing monitoring interfaces beyond the documented loopback/private
networks.

## Create a version

Merge and review the intended commit, then push a new semantic version tag:

```bash
git tag -a v1.2.3 -m "HabitReserve server v1.2.3"
git push origin v1.2.3
```

The workflow does not replace an existing release. Create a new version to
correct a released build. For a release with forward-only migrations, complete
the backup, compatibility, and isolated restore checks in
[`database_backup_and_recovery.md`](database_backup_and_recovery.md) before
deploying it. Keep the release's image digests with the backup inventory.

## Transfer and run on a Linux host

For initial Oracle Always Free provisioning, use the separate
[manual bootstrap workflow](oracle_bootstrap.md). It supports private release
assets and Vault-backed private GHCR pulls. The release workflow itself remains
publication-only; bootstrap does not perform updates or continuous deployment.

Download every asset for one version into a directory. Verify and load the
archives before starting Compose:

```bash
sha256sum -c SHA256SUMS
cat habitreserve-images-v1.2.3.tar.gz.part-* | gunzip | docker load
mkdir habitreserve-release
tar -xzf habitreserve-deploy-v1.2.3.tar.gz -C habitreserve-release
cd habitreserve-release
python3 scripts/generate_env.py
```

Set the production hostname and WebAuthn origin in the generated `.env`, and
provide the TLS certificate files and external alert receiver described in
[`production_configuration.md`](production_configuration.md). On an existing
deployment, retain its protected `.env`, TLS files, volumes, and database.
From the extracted release directory, start the approved images without
rebuilding them:

```bash
docker compose --env-file .env --env-file release-images.env config --quiet
docker compose --env-file .env --env-file release-images.env up -d --no-build --pull never
```

For a connected host, the same deployment bundle can pull the six GHCR images
after `docker login ghcr.io`; the third-party images come from their configured
registries. Omit `--pull never` to let Compose pull missing images. The final
`release-images.env` overrides only image names. The operator's `.env` still
supplies database credentials, JWT secret, hostnames, TLS location, and other
deployment settings. Review the deployment and health checks before directing
production traffic to a new release.
