# Apache2 Prometheus Exporter

A Go-based Prometheus exporter for Apache HTTP Server `mod_status`. It serves Apache metrics on port `9117` by default and includes a Grafana dashboard, alert rules, and a systemd unit.

![Grafana dashboard showing request rate, server load, throughput, connection status, and totals for two Apache instances](grafana-dashboard-apache2.png)

## Features

- Scrapes Apache's `/server-status?auto` endpoint on each Prometheus scrape.
- Exposes metrics using the Prometheus client library and preserves the `apache2_*` metric names used by the included dashboard and alert rules.
- Provides `/metrics`, `/health`, and `/-/healthy` endpoints.
- Reports upstream scrape failures as `apache2_up 0` and exporter error metrics.
- Supports HTTP Basic authentication and HTTP or HTTPS status endpoints.
- Uses only Go at runtime; no shell, `curl`, or `socat` dependency.

## Requirements

- Go 1.26 or later to build. Older Go releases (1.21 and up) download a suitable toolchain automatically unless `GOTOOLCHAIN=local` is set.
- Apache HTTP Server with `mod_status` enabled.
- Prometheus to scrape the exporter.

## Build and run

```sh
git clone https://github.com/itefix/prometheus-apache2-exporter.git
cd prometheus-apache2-exporter
make build
./prometheus-apache2-exporter
```

By default, the exporter listens on `0.0.0.0:9117` and reads `http://localhost/server-status?auto`. Check `http://localhost:9117/metrics` and `http://localhost:9117/health`.

### Docker

Images for `linux/amd64` and `linux/arm64` are published to GitHub Container Registry for each release:

```sh
docker run -d --name apache2-exporter \
  --network host --read-only --cap-drop ALL \
  -e APACHE_STATUS_URL='http://127.0.0.1/server-status?auto' \
  -e LISTEN_ADDRESS=127.0.0.1 \
  ghcr.io/itefix/prometheus-apache2-exporter:1.0.0
```

The images of the newest release are rebuilt on the first of each month to pick up Go patch releases and CA certificate updates, so the same tag can point to a newer image over time. Pull the tag again to get it.

Host networking lets the exporter reach a status page that only allows local requests. Set `LISTEN_ADDRESS` to an address your Prometheus server can reach. To build the image yourself, run `docker build -t prometheus-apache2-exporter .`.

### Configuration

Configuration is provided through environment variables. See [apache2-exporter.conf](apache2-exporter.conf) for an example suitable for systemd.

| Variable | Default | Description |
| --- | --- | --- |
| `APACHE_STATUS_URL` | `http://localhost/server-status?auto` | Apache `mod_status` URL (HTTP or HTTPS). |
| `APACHE_TIMEOUT` | `10` | Upstream request timeout in seconds. |
| `APACHE_USER` | unset | Username for optional HTTP Basic authentication. |
| `APACHE_PASSWORD` | unset | Password for optional HTTP Basic authentication. |
| `APACHE_AUTH_TYPE` | `basic` | Authentication type; only `basic` is supported. |
| `LISTEN_ADDRESS` | `0.0.0.0` | HTTP bind address. |
| `LISTEN_PORT` | `9117` | HTTP port (1–65535). |

Use HTTPS when sending Basic authentication over an untrusted network. TLS certificate verification is enabled by default.

### Apache configuration

Enable `mod_status` and permit the exporter host to access server-status. For a local exporter on Debian or Ubuntu:

```sh
sudo a2enmod status
```

Add a location to an Apache configuration file:

```apache
ExtendedStatus On
<Location "/server-status">
    SetHandler server-status
    Require local
</Location>
```

Restart Apache and verify that the configured URL returns the automatic status output:

```sh
sudo systemctl restart apache2
curl 'http://localhost/server-status?auto'
```

For remote monitoring, configure `Require ip` for the exporter host or network instead of exposing the endpoint publicly.

## Prometheus

Add a scrape job to `prometheus.yml`:

```yaml
scrape_configs:
  - job_name: apache2
    static_configs:
      - targets: ['localhost:9117']
    scrape_interval: 30s
```

The supplied [prometheus-alerts.yml](prometheus-alerts.yml) contains alert rules, and [grafana-dashboard.json](grafana-dashboard.json) is a ready-to-import dashboard.

## Metrics and endpoints

The exporter retains the established metric names consumed by the dashboard and alerts, including:

- Traffic and timing: `apache2_accesses_total`, `apache2_sent_bytes_total`, `apache2_requests_per_second`, `apache2_bytes_per_second`, `apache2_duration_per_request_microseconds`.
- Workers and connections: `apache2_workers_busy`, `apache2_workers_idle`, `apache2_workers_total`, `apache2_load_percentage`, `apache2_worker_state_count`, and `apache2_connections_*`.
- CPU and host load: `apache2_cpu_*`, `apache2_cpu_load`, and `apache2_load_{1,5,15}`.
- TLS session cache: `apache2_tls_session_cache_*`.
- Server information: `apache2_info`, `apache2_version_info`, and `apache2_uptime_seconds_total`. `apache2_uptime_formatted` is deprecated: it repeats the uptime in seconds and will be kept only for compatibility.

Optional metrics are emitted when the corresponding field is present in Apache's response. A field with an invalid value is skipped and logged once; failed scrapes are logged with their cause. Total kBytes are converted to bytes, and request durations are converted from the milliseconds Apache reports to microseconds.

| Path | Behavior |
| --- | --- |
| `/metrics` | Prometheus metrics, including Go/process metrics. A failed Apache scrape still returns exporter metrics and reports `apache2_up 0`. |
| `/health` | Returns 200 when Apache status can be fetched and parsed, otherwise 503. |
| `/-/healthy` | Returns 200 while the exporter HTTP process is serving requests. |
| `/` | Small status page linking to the metrics and health endpoints. |

Exporter-specific metrics include `apache2_exporter_scrapes_total`, `apache2_exporter_scrape_errors_total`, and `apache2_exporter_last_scrape_error`.

## systemd installation

Build the binary, then install it alongside the supplied environment file and service unit:

```sh
make build
sudo useradd --system --no-create-home --shell /usr/sbin/nologin apache2-exporter
sudo install -d -o root -g root /opt/apache2-exporter
sudo install -m 0755 prometheus-apache2-exporter /opt/apache2-exporter/
sudo install -m 0640 apache2-exporter.conf /opt/apache2-exporter/
sudo install -m 0644 apache2-exporter.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now apache2-exporter
```

Edit `/opt/apache2-exporter/apache2-exporter.conf` before starting the service if the default endpoint or listener needs to change. View logs with:

```sh
journalctl -u apache2-exporter -f
```

## Development

```sh
make test
make build
go vet ./...
```

## Versioning

The current build version is in [VERSION](VERSION). `make build` injects it
into the binary; override it with `make build VERSION=1.2.3` when preparing a
release build. This project follows Semantic Versioning and uses `v`-prefixed
Git tags. Update [CHANGELOG.md](CHANGELOG.md) for each change, then move the
released entries from **Unreleased** into a dated version section before
tagging. Pushing a tag that matches `VERSION` builds and publishes the container
image.

Contributions and issues are welcome; report security problems as described in
[SECURITY.md](SECURITY.md). This project is licensed under the BSD 2-Clause License; see [LICENSE](LICENSE).
