package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/itefixnet/prometheus-apache2-exporter/internal/exporter"
)

func TestHandlerRoutes(t *testing.T) {
	statusServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("Total Accesses: 17\n"))
	}))
	defer statusServer.Close()

	collector, err := exporter.NewCollector(statusServer.Client(), statusServer.URL, "", "")
	if err != nil {
		t.Fatalf("NewCollector() error = %v", err)
	}
	registry := prometheus.NewRegistry()
	registry.MustRegister(collector, prometheus.NewGoCollector(), prometheus.NewProcessCollector(prometheus.ProcessCollectorOpts{}))
	handler := newHandler(registry, collector)

	tests := []struct {
		method string
		path   string
		status int
		body   string
	}{
		{http.MethodGet, "/", http.StatusOK, "Apache2 Prometheus Exporter"},
		{http.MethodGet, "/metrics", http.StatusOK, "apache2_accesses_total 17"},
		{http.MethodGet, "/health", http.StatusOK, "OK"},
		{http.MethodGet, "/-/healthy", http.StatusOK, "OK"},
		{http.MethodGet, "/missing", http.StatusNotFound, "404"},
		{http.MethodPost, "/health", http.StatusMethodNotAllowed, "method not allowed"},
	}
	for _, test := range tests {
		t.Run(test.method+" "+test.path, func(t *testing.T) {
			request := httptest.NewRequest(test.method, test.path, nil)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.status {
				t.Fatalf("status = %d, want %d", response.Code, test.status)
			}
			if !strings.Contains(response.Body.String(), test.body) {
				t.Errorf("body %q does not contain %q", response.Body.String(), test.body)
			}
		})
	}
}
