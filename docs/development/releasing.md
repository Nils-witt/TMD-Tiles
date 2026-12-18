# Releasing

Push a `v*` tag (for example `v1.4.0`). The Docker workflow builds the image, scans it with Trivy (fixable HIGH and
CRITICAL findings stop it) and pushes it to `ghcr.io/nils-witt/tmd-tiles` with the semver tags and `latest`. Pushes to
`main` publish the `main` tag. The Release workflow runs GoReleaser, which attaches the `tiles` binaries (project
`tmd-tiles`) for Linux, macOS and Windows to a GitHub release. Changes an operator has to act on go into
[Upgrading](../operations/upgrading.md) and the release notes.
