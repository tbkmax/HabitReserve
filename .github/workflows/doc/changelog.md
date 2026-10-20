# Workflow changelog

## Added

### 2026-10-20 - Published versioned server container releases

- Version tags now trigger tests, Compose validation, image builds, vulnerability
  scans, GHCR publication, and a GitHub Release with checksummed transfer assets.
- The archive includes every image used by the default Compose stack for
  `linux/amd64` transfer.

## Migration and upgrade notes

- Push a new `vMAJOR.MINOR.PATCH` tag to publish. Check backups and migration
  compatibility before deploying; the workflow does not update a live server.
