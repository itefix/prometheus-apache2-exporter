# Security Policy

## Supported versions

Security fixes are made for the latest release only. Upgrade to it before
reporting a problem, if you can.

## Reporting a vulnerability

Please do not open a public issue for a security problem.

Report it privately through
[GitHub's vulnerability reporting form](https://github.com/itefix/prometheus-apache2-exporter/security/advisories/new).
Include:

- the exporter version (`prometheus-apache2-exporter -version`) or image tag;
- how it is deployed and configured, with passwords and other secrets removed;
- steps to reproduce the problem, and its impact.

Please allow time for a fix to be released before disclosing the problem
publicly.

## Deploying securely

- The exporter's own endpoints have no authentication or TLS. It listens on all
  interfaces by default, so set `LISTEN_ADDRESS` or use a firewall to allow only
  your Prometheus server. The metrics include the Apache version string, and
  every `/health` or `/metrics` request makes the exporter query Apache.
- Allow access to Apache's `server-status` page only from the exporter.
- Use an HTTPS status URL if Basic authentication crosses an untrusted network.
  The exporter verifies TLS certificates.
- Pass credentials in `APACHE_USER` and `APACHE_PASSWORD`, and restrict who can
  read the configuration. Do not put secrets in `APACHE_STATUS_URL`, because the
  URL can appear in error logs.
