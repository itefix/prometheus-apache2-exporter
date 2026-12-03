# Changelog

Notable changes to this project are documented here. This changelog follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and release versions
follow [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [1.0.1] - 2026-12-03

### Added

- Security policy.
- Monthly rebuild of the newest release image, which can also be started manually.
- Weekly removal of untagged container images older than 30 days.

### Changed

- The container image is now the only supported way to run the exporter. The
  systemd unit and environment file are removed.
- GitHub Actions workflows use action versions that run on Node.js 24.

### Fixed

- The Grafana "Worker States Distribution" panel no longer counts each worker
  twice, and leaves out unused slots.

## [1.0.0] - 2026-11-27

### Added

- Prometheus exporter for Apache HTTP Server `mod_status`, written in Go, with
  `/metrics`, `/health` and `/-/healthy` endpoints.
- Optional HTTP Basic authentication, and HTTP or HTTPS status endpoints.
- Exporter scrape status metrics, and logging of scrape failures and invalid
  status fields.
- Grafana dashboard, Prometheus alert rules, sample configuration and a systemd
  unit.
- Container images for `linux/amd64` and `linux/arm64`, published as
  `ghcr.io/itefix/prometheus-apache2-exporter`.
- Go tests, and GitHub Actions checks including a vulnerability scan.

### Upgrading from the shell-based exporter

- The `apache2_*` metric names are unchanged.
- Request-duration metrics are now in microseconds, as named. They were
  previously milliseconds, so multiply custom thresholds on them by 1000.
- `apache2_uptime_formatted` no longer has a `formatted` label. Its value is the
  uptime in seconds, and it is deprecated in favour of
  `apache2_uptime_seconds_total`.

## Versioning

`VERSION` is the current build version and is injected into the binary by
`make build`. Release tags use the `v` prefix (for example, `v1.0.0`). When
making a release, move the corresponding changes from **Unreleased** into a
dated version section before creating the tag.
