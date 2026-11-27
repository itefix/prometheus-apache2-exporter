# Changelog

Notable changes to this project are documented here. This changelog follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and release versions
follow [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Go implementation of the Apache2 Prometheus exporter and HTTP endpoints.
- Exporter scrape status metrics and systemd service integration.
- Go tests and GitHub Actions checks.

### Changed

- Replaced the Bash and socat runtime with a compiled Go binary.
- Preserved the existing `apache2_*` metrics and corrected TLS cache alert metric references.

## Versioning

`VERSION` is the current build version and is injected into the binary by
`make build`. It is set to `1.0.0`, matching the version reported by the
previous exporter. Release tags use the `v` prefix (for example, `v1.0.0`).
When making a release, move the corresponding changes from **Unreleased** into
a dated version section before creating the tag.
