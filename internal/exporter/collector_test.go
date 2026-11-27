package exporter

import (
	"net/http"
	"net/http/httptest"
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
CacheIndexUsage: 12.5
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
		"apache2_tls_session_cache_index_usage_percent": 12.5,
	} {
		if got[name] != want {
			t.Errorf("%s = %v, want %v", name, got[name], want)
		}
	}
	for _, family := range families {
		if family.GetName() != "apache2_uptime_formatted" {
			continue
		}
		if got := family.Metric[0].Label[0].GetValue(); got != "42 days" {
			t.Errorf("apache2_uptime_formatted label = %q, want %q", got, "42 days")
		}
		return
	}
	t.Error("apache2_uptime_formatted metric was not emitted")
}

func TestCollectorRecordsScrapeFailure(t *testing.T) {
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
}

func metricValue(family *dto.MetricFamily) float64 {
	if family.GetType() == dto.MetricType_COUNTER {
		return family.Metric[0].GetCounter().GetValue()
	}
	return family.Metric[0].GetGauge().GetValue()
}
