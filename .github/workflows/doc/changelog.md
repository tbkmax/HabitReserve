# Workflow changelog

## Changed

### 2026-10-20 - Kept upstream image findings visible during release

- The release blocks on vulnerabilities in repository-built images. It records
  third-party monitoring findings as warnings and publishes all JSON scan
  reports as a workflow artifact and release asset for review.
- Pull request CI checks both image gate modes and scanner failure handling.

## Added

### 2026-10-20 - Published versioned server container releases

- Version tags now trigger tests, Compose validation, image builds, vulnerability
  scans, GHCR publication, and a GitHub Release with checksummed transfer assets.
- The archive includes every image used by the default Compose stack for
  `linux/amd64` transfer.

## Migration and upgrade notes

- Push a new `vMAJOR.MINOR.PATCH` tag to publish. Check backups and migration
  compatibility before deploying; the workflow does not update a live server.
