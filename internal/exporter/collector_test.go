package exporter

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

func TestCollectorExportsApacheMetrics(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`Total Accesses: 12
Total kBytes: 2
Uptime: 42
BusyWorkers: 3
IdleWorkers: 1
Scoreboard: _WR.
ServerVersion: Apache/2.4.58
ServerUptime: 42 days
CacheRetrieveHitCount: 6
CacheRetrieveMissCount: 2
CacheIndexUsage: 12%
Total Duration: 2004
DurationPerReq: 1002
`))
	}))
	defer server.Close()

	collector, err := NewCollector(server.Client(), server.URL, "", "")
	if err != nil {
		t.Fatalf("NewCollector() error = %v", err)
	}
	registry := prometheus.NewRegistry()
	registry.MustRegister(collector)

	families, err := registry.Gather()
	if err != nil {
		t.Fatalf("Gather() error = %v", err)
	}
	got := make(map[string]float64, len(families))
	for _, family := range families {
		if len(family.Metric) == 0 {
			continue
		}
		got[family.GetName()] = metricValue(family)
	}

	for name, want := range map[string]float64{
		"apache2_up":                                    1,
		"apache2_accesses_total":                        12,
		"apache2_sent_bytes_total":                      2048,
		"apache2_uptime_seconds_total":                  42,
		"apache2_workers_total":                         4,
		"apache2_load_percentage":                       75,
		"apache2_exporter_scrapes_total":                1,
		"apache2_tls_session_cache_retrieve_hit_total":  6,
		"apache2_tls_session_cache_index_usage_percent": 12,
		"apache2_total_duration_microseconds":           2004000,
		"apache2_duration_per_request_microseconds":     1002000,
	} {
		if got[name] != want {
			t.Errorf("%s = %v, want %v", name, got[name], want)
		}
	}
	for _, family := range families {
		if family.GetName() != "apache2_uptime_formatted" {
			continue
		}
		// A label holding the uptime text would create a new series on each change.
		if labels := family.Metric[0].Label; len(labels) != 0 {
			t.Errorf("apache2_uptime_formatted has labels %v, want none", labels)
		}
		if got := metricValue(family); got != 42 {
			t.Errorf("apache2_uptime_formatted = %v, want 42", got)
		}
		return
	}
	t.Error("apache2_uptime_formatted metric was not emitted")
}

func TestCollectorSkipsInvalidFieldAndLogsItOnce(t *testing.T) {
	logs := captureLog(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("Total Accesses: 12\nCPULoad: unknown\nBusyWorkers: 3\n"))
	}))
	defer server.Close()

	collector, err := NewCollector(server.Client(), server.URL, "", "")
	if err != nil {
		t.Fatalf("NewCollector() error = %v", err)
	}
	registry := prometheus.NewRegistry()
	registry.MustRegister(collector)

	for scrape := 0; scrape < 2; scrape++ {
		families, err := registry.Gather()
		if err != nil {
			t.Fatalf("Gather() error = %v", err)
		}
		got := make(map[string]float64, len(families))
		for _, family := range families {
			got[family.GetName()] = metricValue(family)
		}
		if got["apache2_up"] != 1 || got["apache2_accesses_total"] != 12 || got["apache2_workers_busy"] != 3 {
			t.Errorf("valid metrics missing or wrong: %v", got)
		}
		if _, exists := got["apache2_cpu_load"]; exists {
			t.Error("apache2_cpu_load was emitted for an invalid value")
		}
	}
	if count := strings.Count(logs.String(), `invalid numeric value "unknown" for "CPULoad"`); count != 1 {
		t.Errorf("invalid field logged %d times, want 1: %s", count, logs)
	}
}

func TestCollectorRecordsScrapeFailure(t *testing.T) {
	logs := captureLog(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "unavailable", http.StatusBadGateway)
	}))
	defer server.Close()

	collector, err := NewCollector(server.Client(), server.URL, "", "")
	if err != nil {
		t.Fatalf("NewCollector() error = %v", err)
	}
	registry := prometheus.NewRegistry()
	registry.MustRegister(collector)

	families, err := registry.Gather()
	if err != nil {
		t.Fatalf("Gather() error = %v", err)
	}
	got := make(map[string]float64, len(families))
	for _, family := range families {
		if len(family.Metric) > 0 {
			got[family.GetName()] = metricValue(family)
		}
	}
	if got["apache2_up"] != 0 {
		t.Errorf("apache2_up = %v, want 0", got["apache2_up"])
	}
	if got["apache2_exporter_scrape_errors_total"] != 1 {
		t.Errorf("apache2_exporter_scrape_errors_total = %v, want 1", got["apache2_exporter_scrape_errors_total"])
	}
	if got["apache2_exporter_last_scrape_error"] != 1 {
		t.Errorf("apache2_exporter_last_scrape_error = %v, want 1", got["apache2_exporter_last_scrape_error"])
	}
	if want := "Apache status endpoint returned HTTP 502"; !strings.Contains(logs.String(), want) {
		t.Errorf("log = %q, want it to contain %q", logs, want)
	}
}

// captureLog redirects the standard logger for the duration of a test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	buffer := &bytes.Buffer{}
	previous := log.Writer()
	log.SetOutput(buffer)
	t.Cleanup(func() { log.SetOutput(previous) })
	return buffer
}

// The fixture is unmodified output from Apache 2.4.69 with mod_ssl and an shmcb
// session cache, captured after one two-second request and one status request.
func TestCollectorParsesApacheOutputWithTLSCache(t *testing.T) {
	body, err := os.ReadFile("testdata/server-status-tls.txt")
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(body)
	}))
	defer server.Close()

	collector, err := NewCollector(server.Client(), server.URL, "", "")
	if err != nil {
		t.Fatalf("NewCollector() error = %v", err)
	}
	registry := prometheus.NewRegistry()
	registry.MustRegister(collector)

	families, err := registry.Gather()
	if err != nil {
		t.Fatalf("Gather() error = %v", err)
	}
	got := make(map[string]float64, len(families))
	for _, family := range families {
		got[family.GetName()] = metricValue(family)
	}

	for name, want := range map[string]float64{
		"apache2_up":                                    1,
		"apache2_total_duration_microseconds":           2004000,
		"apache2_duration_per_request_microseconds":     1002000,
		"apache2_tls_session_cache_index_usage_percent": 0,
		"apache2_tls_session_cache_usage_percent":       0,
	} {
		value, exists := got[name]
		if !exists {
			t.Errorf("%s was not emitted", name)
		} else if value != want {
			t.Errorf("%s = %v, want %v", name, value, want)
		}
	}
}

func metricValue(family *dto.MetricFamily) float64 {
	if family.GetType() == dto.MetricType_COUNTER {
		return family.Metric[0].GetCounter().GetValue()
	}
	return family.Metric[0].GetGauge().GetValue()
}
