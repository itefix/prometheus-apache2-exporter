# Apache2 Prometheus Alert Rules

This file contains comprehensive Prometheus alert rules for monitoring Apache2 servers using the apache2-exporter metrics.

## Alert Groups

### 1. **apache2_availability** - Service Availability
Monitor the basic availability and reachability of Apache2 servers.

- **Apache2Down**: Triggers when the exporter cannot be reached (critical)
- **Apache2ExporterScrapeFailed**: Triggers when the exporter cannot read Apache server-status (`apache2_up == 0`) for 2 minutes (critical)

### 2. **apache2_workers** - Worker Management
Monitor Apache2 worker pool utilization and capacity.

- **Apache2HighWorkerUtilization**: Worker usage >80% for 5 minutes (warning)
- **Apache2CriticalWorkerUtilization**: Worker usage >95% for 2 minutes (critical)
- **Apache2NoIdleWorkers**: No idle workers available for 2 minutes (critical)
- **Apache2LowIdleWorkers**: Less than 5 idle workers for 5 minutes (warning)

### 3. **apache2_performance** - Performance Monitoring
Monitor request processing performance and server load.

- **Apache2HighRequestDuration**: Average request duration >5 seconds (warning)
- **Apache2VeryHighRequestDuration**: Average request duration >10 seconds (critical)
- **Apache2HighCPULoad**: CPU load >80% for 5 minutes (warning)
- **Apache2CriticalCPULoad**: CPU load >95% for 2 minutes (critical)

### 4. **apache2_traffic** - Traffic Analysis
Monitor request rates and detect anomalies.

- **Apache2HighRequestRate**: Request rate >1000 req/s for 5 minutes (warning)
- **Apache2RequestRateSpike**: Request rate 3x higher than historical average (warning)
- **Apache2LowRequestRate**: Request rate <1 req/s for 10 minutes (warning)
- **Apache2NoRequests**: No requests received for 10 minutes (critical)

### 5. **apache2_connections** - Connection Management
Monitor connection states and detect connection-related issues.

- **Apache2HighConnectionCount**: Total connections >500 (warning)
- **Apache2HighAsyncKeepAliveConnections**: Keep-alive connections >200 (warning)
- **Apache2HighAsyncClosingConnections**: Closing connections >100 (warning)

### 6. **apache2_system** - System Resources
Monitor system-level metrics like load average.

- **Apache2HighSystemLoad**: 1-minute load average >4 (warning)
- **Apache2CriticalSystemLoad**: 1-minute load average >8 (critical)
- **Apache2Restarted**: Server uptime <5 minutes (info)

### 7. **apache2_tls** - TLS/SSL Monitoring
Monitor TLS session cache performance (if mod_ssl is enabled).

- **Apache2TLSCacheHighUsage**: TLS cache usage >90% (warning)
- **Apache2TLSCacheFull**: TLS cache at 100% capacity (critical)
- **Apache2LowTLSCacheHitRate**: Cache hit rate <50% (warning)

### 8. **apache2_rate_anomalies** - Anomaly Detection
Detect unusual patterns in traffic and data transfer.

- **Apache2BytesSentDropped**: Bytes sent rate dropped to <30% of average (warning)
- **Apache2BytesSentSpike**: Bytes sent rate 5x higher than average (warning)

### 9. **apache2_health** - Overall Health
Monitor overall server health status.

- **Apache2ScoreboardFull**: All worker slots in use (critical)

## Installation

### 1. Add Alert Rules to Prometheus

Copy the alert rules to your Prometheus configuration directory:

```bash
sudo cp prometheus-alerts.yml /etc/prometheus/rules/apache2-alerts.yml
```

### 2. Update Prometheus Configuration

Edit your `prometheus.yml` to include the alert rules:

```yaml
# Alert rules
rule_files:
  - "rules/apache2-alerts.yml"

# Alertmanager configuration
alerting:
  alertmanagers:
    - static_configs:
        - targets:
            - localhost:9093
```

### 3. Reload Prometheus Configuration

```bash
# Using systemctl
sudo systemctl reload prometheus

# Or send SIGHUP
sudo killall -HUP prometheus

# Or use the API (requires Prometheus to run with --web.enable-lifecycle)
curl -X POST http://localhost:9090/-/reload
```

### 4. Verify Alert Rules

Check that the rules are loaded correctly:

```bash
# View all loaded rules
curl http://localhost:9090/api/v1/rules | jq

# Check for any rule loading errors
curl http://localhost:9090/api/v1/rules | jq '.data.groups[].rules[] | select(.health != "ok")'
```

## Customization

### Adjusting Thresholds

You can customize alert thresholds based on your environment. Common adjustments:

**Worker Utilization:**
```yaml
# Default: 80% for warning, 95% for critical
# For smaller servers, you might want lower thresholds:
expr: (apache2_workers_busy / (apache2_workers_busy + apache2_workers_idle)) * 100 > 70
```

**Request Rate:**
```yaml
# Default: 1000 req/s
# Adjust based on your server capacity:
expr: rate(apache2_accesses_total[5m]) > 500  # For smaller sites
expr: rate(apache2_accesses_total[5m]) > 5000  # For high-traffic sites
```

**System Load:**
```yaml
# Default: 4 for warning, 8 for critical
# Adjust based on CPU count (rule of thumb: 1 per CPU core):
expr: apache2_load_1 > 8  # For 8-core systems
```

### Adding Labels

Add custom labels to route alerts to specific teams:

```yaml
labels:
  severity: warning
  component: apache2
  team: infrastructure
  oncall: web-team
```

### Changing Alert Timing

Adjust the `for` duration to reduce alert fatigue:

```yaml
# More aggressive alerting for critical services
for: 1m

# Less aggressive for non-critical alerts
for: 15m
```

## Integration with Alertmanager

### Example Alertmanager Configuration

```yaml
route:
  group_by: ['alertname', 'instance']
  group_wait: 10s
  group_interval: 10s
  repeat_interval: 12h
  receiver: 'default'
  routes:
    - match:
        severity: critical
        component: apache2
      receiver: 'pagerduty'
      continue: true
    - match:
        severity: warning
        component: apache2
      receiver: 'slack'
    - match:
        severity: info
        component: apache2
      receiver: 'slack'

receivers:
  - name: 'default'
    email_configs:
      - to: 'team@example.com'
  
  - name: 'slack'
    slack_configs:
      - api_url: 'https://hooks.slack.com/services/YOUR/WEBHOOK/URL'
        channel: '#alerts'
        title: 'Apache2 Alert'
        text: '{{ range .Alerts }}{{ .Annotations.summary }}\n{{ .Annotations.description }}{{ end }}'
  
  - name: 'pagerduty'
    pagerduty_configs:
      - service_key: 'YOUR_PAGERDUTY_KEY'
```

## Testing Alerts

### 1. Check Alert Status

View active alerts in Prometheus:
```bash
curl http://localhost:9090/api/v1/alerts | jq
```

### 2. Simulate Conditions

Test specific alerts by simulating conditions:

```bash
# Simulate high worker utilization by increasing Apache load
ab -n 100000 -c 100 http://localhost/

# Simulate service down by stopping Apache
sudo systemctl stop apache2

# Check which alerts fire
curl http://localhost:9090/api/v1/alerts | jq '.data.alerts[] | select(.state == "firing")'
```

### 3. Test Alertmanager Integration

Send a test alert:
```bash
curl -XPOST http://localhost:9093/api/v2/alerts -H 'Content-Type: application/json' -d '[{
  "labels": {
    "alertname": "TestAlert",
    "severity": "warning"
  },
  "annotations": {
    "summary": "Test alert"
  }
}]'
```

## Best Practices

1. **Start Conservative**: Begin with higher thresholds and adjust based on your baseline
2. **Use Recording Rules**: For complex expressions, create recording rules to improve performance
3. **Add Runbooks**: Include runbook URLs in annotations for faster incident response
4. **Monitor Alert Fatigue**: Track alert frequency and adjust thresholds if too noisy
5. **Test Regularly**: Periodically test alerts to ensure they work as expected
6. **Document Baselines**: Document normal operating ranges for your servers

## Recording Rules (Optional)

For better performance, create recording rules for commonly used expressions:

```yaml
groups:
  - name: apache2_recordings
    interval: 30s
    rules:
      - record: apache2:worker_utilization:percent
        expr: |
          (apache2_workers_busy / (apache2_workers_busy + apache2_workers_idle)) * 100
      
      - record: apache2:tls_cache_hit_rate:ratio
        expr: |
          rate(apache2_tls_session_cache_retrieve_hit_total[5m]) /
          (rate(apache2_tls_session_cache_retrieve_hit_total[5m]) +
           rate(apache2_tls_session_cache_retrieve_miss_total[5m]))
```

Then use these in your alerts:
```yaml
- alert: Apache2HighWorkerUtilization
  expr: apache2:worker_utilization:percent > 80
```

## Troubleshooting

### Alerts Not Firing

1. Check that Prometheus is scraping the exporter successfully
2. Verify the metric names match your exporter's output
3. Check the Prometheus logs for rule evaluation errors
4. Ensure the `for` duration hasn't prevented the alert from firing yet

### Too Many Alerts

1. Increase thresholds or `for` durations
2. Use inhibition rules in Alertmanager to suppress related alerts
3. Review and adjust anomaly detection sensitivity

### Missing Metrics

Some metrics, such as the TLS session cache metrics, are only available if Apache reports them (for example, with `mod_ssl` and a session cache enabled). Alerts on missing metrics do not fire, so no change to the rules is needed.

## Support

For issues or questions:
- Check the main README.md for exporter configuration
- Review Prometheus documentation: https://prometheus.io/docs/
- Check Apache mod_status documentation for available metrics
