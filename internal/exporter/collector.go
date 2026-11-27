package exporter

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"

	"github.com/prometheus/client_golang/prometheus"
)

const maxStatusResponseBytes = 4 << 20

type metricDefinition struct {
	name   string
	help   string
	value  prometheus.ValueType
	source string
	scale  float64
}

var numericMetrics = []metricDefinition{
	{"accesses_total", "Total number of requests served.", prometheus.CounterValue, "Total Accesses", 1},
	{"sent_bytes_total", "Total bytes sent.", prometheus.CounterValue, "Total kBytes", 1024},
	{"cpu_load", "Apache CPU load percentage.", prometheus.GaugeValue, "CPULoad", 1},
	{"uptime_seconds_total", "Apache server uptime in seconds.", prometheus.GaugeValue, "Uptime", 1},
	{"requests_per_second", "Current requests per second.", prometheus.GaugeValue, "ReqPerSec", 1},
	{"bytes_per_second", "Current bytes sent per second.", prometheus.GaugeValue, "BytesPerSec", 1},
	{"bytes_per_request", "Average bytes sent per request.", prometheus.GaugeValue, "BytesPerReq", 1},
	{"load_1", "System load average over 1 minute.", prometheus.GaugeValue, "Load1", 1},
	{"load_5", "System load average over 5 minutes.", prometheus.GaugeValue, "Load5", 1},
	{"load_15", "System load average over 15 minutes.", prometheus.GaugeValue, "Load15", 1},
	{"cpu_user_seconds_total", "Parent server CPU user time in seconds.", prometheus.CounterValue, "CPUUser", 1},
	{"cpu_system_seconds_total", "Parent server CPU system time in seconds.", prometheus.CounterValue, "CPUSystem", 1},
	{"cpu_children_user_seconds_total", "Child server CPU user time in seconds.", prometheus.CounterValue, "CPUChildrenUser", 1},
	{"cpu_children_system_seconds_total", "Child server CPU system time in seconds.", prometheus.CounterValue, "CPUChildrenSystem", 1},
	{"total_duration_microseconds", "Cumulative duration of all requests in microseconds.", prometheus.CounterValue, "Total Duration", 1000},
	{"duration_per_request_microseconds", "Average request duration in microseconds.", prometheus.GaugeValue, "DurationPerReq", 1000},
	{"workers_busy", "Number of busy Apache workers.", prometheus.GaugeValue, "BusyWorkers", 1},
	{"workers_idle", "Number of idle Apache workers.", prometheus.GaugeValue, "IdleWorkers", 1},
	{"connections_total", "Total Apache connections.", prometheus.GaugeValue, "ConnsTotal", 1},
	{"connections_async_writing", "Connections in asynchronous writing state.", prometheus.GaugeValue, "ConnsAsyncWriting", 1},
	{"connections_async_keep_alive", "Connections in asynchronous keep-alive state.", prometheus.GaugeValue, "ConnsAsyncKeepAlive", 1},
	{"connections_async_closing", "Connections in asynchronous closing state.", prometheus.GaugeValue, "ConnsAsyncClosing", 1},
	{"tls_session_cache_shared_memory_bytes", "TLS session cache shared memory size in bytes.", prometheus.GaugeValue, "CacheSharedMemory", 1},
	{"tls_session_cache_current_entries", "Current TLS session cache entries.", prometheus.GaugeValue, "CacheCurrentEntries", 1},
	{"tls_session_cache_subcaches", "Number of TLS session cache subcaches.", prometheus.GaugeValue, "CacheSubcaches", 1},
	{"tls_session_cache_indexes_per_subcache", "TLS session cache indexes per subcache.", prometheus.GaugeValue, "CacheIndexesPerSubcaches", 1},
	{"tls_session_cache_time_left_oldest_avg_seconds", "Average seconds before the oldest TLS session expires.", prometheus.GaugeValue, "CacheTimeLeftOldestAvg", 1},
	{"tls_session_cache_time_left_oldest_min_seconds", "Minimum seconds before the oldest TLS session expires.", prometheus.GaugeValue, "CacheTimeLeftOldestMin", 1},
	{"tls_session_cache_time_left_oldest_max_seconds", "Maximum seconds before the oldest TLS session expires.", prometheus.GaugeValue, "CacheTimeLeftOldestMax", 1},
	{"tls_session_cache_index_usage_percent", "TLS session cache index usage percentage.", prometheus.GaugeValue, "CacheIndexUsage", 1},
	{"tls_session_cache_usage_percent", "TLS session cache usage percentage.", prometheus.GaugeValue, "CacheUsage", 1},
	{"tls_session_cache_store_total", "Total TLS sessions stored.", prometheus.CounterValue, "CacheStoreCount", 1},
	{"tls_session_cache_replace_total", "Total TLS sessions replaced.", prometheus.CounterValue, "CacheReplaceCount", 1},
	{"tls_session_cache_expire_total", "Total TLS sessions expired.", prometheus.CounterValue, "CacheExpireCount", 1},
	{"tls_session_cache_discard_total", "Total TLS sessions discarded.", prometheus.CounterValue, "CacheDiscardCount", 1},
	{"tls_session_cache_retrieve_hit_total", "Total TLS session cache retrieve hits.", prometheus.CounterValue, "CacheRetrieveHitCount", 1},
	{"tls_session_cache_retrieve_miss_total", "Total TLS session cache retrieve misses.", prometheus.CounterValue, "CacheRetrieveMissCount", 1},
	{"tls_session_cache_remove_hit_total", "Total TLS session cache remove hits.", prometheus.CounterValue, "CacheRemoveHitCount", 1},
	{"tls_session_cache_remove_miss_total", "Total TLS session cache remove misses.", prometheus.CounterValue, "CacheRemoveMissCount", 1},
}

var workerStates = []struct {
	code string
	name string
}{
	{"_", "waiting_for_connection"},
	{"S", "starting_up"},
	{"R", "reading_request"},
	{"W", "sending_reply"},
	{"K", "keepalive"},
	{"D", "dns_lookup"},
	{"C", "closing_connection"},
	{"L", "logging"},
	{"G", "gracefully_finishing"},
	{"I", "idle_cleanup"},
	{".", "open_slot"},
}

type Collector struct {
	client   *http.Client
	endpoint *url.URL
	username string
	password string

	descriptors map[string]*prometheus.Desc
	scrapes     atomic.Uint64
	errors      atomic.Uint64
	lastError   atomic.Uint64

	// loggedFields holds the status fields already reported as invalid.
	loggedFields sync.Map
}

func NewCollector(client *http.Client, endpoint, username, password string) (*Collector, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
		return nil, fmt.Errorf("Apache status endpoint must be an HTTP(S) URL without embedded credentials")
	}
	if client == nil {
		client = http.DefaultClient
	}

	c := &Collector{
		client:   client,
		endpoint: parsed,
		username: username,
		password: password,
	}
	c.descriptors = make(map[string]*prometheus.Desc)
	for _, definition := range numericMetrics {
		c.descriptors[definition.name] = prometheus.NewDesc(
			"apache2_"+definition.name,
			definition.help,
			nil,
			nil,
		)
	}
	c.descriptors["up"] = prometheus.NewDesc("apache2_up", "Whether the Apache server-status endpoint is reachable.", nil, nil)
	c.descriptors["worker_state_count"] = prometheus.NewDesc("apache2_worker_state_count", "Number of Apache workers by scoreboard state.", []string{"state"}, nil)
	c.descriptors["workers_total"] = prometheus.NewDesc("apache2_workers_total", "Total number of busy and idle Apache workers.", nil, nil)
	c.descriptors["load_percentage"] = prometheus.NewDesc("apache2_load_percentage", "Apache worker utilization percentage.", nil, nil)
	c.descriptors["version_info"] = prometheus.NewDesc("apache2_version_info", "Apache server version information.", []string{"version"}, nil)
	c.descriptors["info"] = prometheus.NewDesc("apache2_info", "Apache server information.", []string{"version"}, nil)
	c.descriptors["uptime_formatted"] = prometheus.NewDesc("apache2_uptime_formatted", "Deprecated: Apache server uptime in seconds. Use apache2_uptime_seconds_total.", nil, nil)
	c.descriptors["tls_session_cache_info"] = prometheus.NewDesc("apache2_tls_session_cache_info", "TLS session cache configuration information.", []string{"type"}, nil)
	c.descriptors["scrapes_total"] = prometheus.NewDesc("apache2_exporter_scrapes_total", "Total number of Apache status scrapes.", nil, nil)
	c.descriptors["scrape_errors_total"] = prometheus.NewDesc("apache2_exporter_scrape_errors_total", "Total number of failed Apache status scrapes.", nil, nil)
	c.descriptors["last_scrape_error"] = prometheus.NewDesc("apache2_exporter_last_scrape_error", "Whether the most recent Apache status scrape failed.", nil, nil)
	return c, nil
}

func (c *Collector) Describe(ch chan<- *prometheus.Desc) {
	for _, descriptor := range c.descriptors {
		ch <- descriptor
	}
}

func (c *Collector) Collect(ch chan<- prometheus.Metric) {
	c.scrapes.Add(1)
	values, labels, err := c.scrape(context.Background())
	if err != nil {
		log.Printf("Apache status scrape failed: %v", err)
		c.errors.Add(1)
		c.lastError.Store(1)
		c.emit(ch, "up", prometheus.GaugeValue, 0)
	} else {
		c.lastError.Store(0)
		c.emit(ch, "up", prometheus.GaugeValue, 1)
		for name, value := range values {
			c.emit(ch, name, metricType(name), value)
		}
		for state, value := range labels.workerStates {
			c.emit(ch, "worker_state_count", prometheus.GaugeValue, value, state)
		}
		if labels.workersTotal != nil {
			c.emit(ch, "workers_total", prometheus.GaugeValue, *labels.workersTotal)
			c.emit(ch, "load_percentage", prometheus.GaugeValue, *labels.loadPercentage)
		}
		if labels.version != "" {
			c.emit(ch, "version_info", prometheus.GaugeValue, 1, labels.version)
			c.emit(ch, "info", prometheus.GaugeValue, 1, labels.version)
		}
		if uptime, exists := values["uptime_seconds_total"]; exists {
			c.emit(ch, "uptime_formatted", prometheus.GaugeValue, uptime)
		}
		if labels.cacheType != "" {
			c.emit(ch, "tls_session_cache_info", prometheus.GaugeValue, 1, labels.cacheType)
		}
	}
	c.emit(ch, "scrapes_total", prometheus.CounterValue, float64(c.scrapes.Load()))
	c.emit(ch, "scrape_errors_total", prometheus.CounterValue, float64(c.errors.Load()))
	c.emit(ch, "last_scrape_error", prometheus.GaugeValue, float64(c.lastError.Load()))
}

type extraLabels struct {
	workerStates   map[string]float64
	workersTotal   *float64
	loadPercentage *float64
	version        string
	cacheType      string
}

func (c *Collector) Check(ctx context.Context) error {
	_, _, err := c.scrape(ctx)
	return err
}

func (c *Collector) scrape(ctx context.Context) (map[string]float64, extraLabels, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint.String(), nil)
	if err != nil {
		return nil, extraLabels{}, fmt.Errorf("create Apache status request: %w", err)
	}
	if c.username != "" {
		request.SetBasicAuth(c.username, c.password)
	}

	response, err := c.client.Do(request)
	if err != nil {
		return nil, extraLabels{}, fmt.Errorf("request Apache status: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, extraLabels{}, fmt.Errorf("Apache status endpoint returned HTTP %d", response.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, maxStatusResponseBytes+1))
	if err != nil {
		return nil, extraLabels{}, fmt.Errorf("read Apache status response: %w", err)
	}
	if len(body) > maxStatusResponseBytes {
		return nil, extraLabels{}, fmt.Errorf("Apache status response exceeds size limit")
	}
	parsed, err := parseStatus(bytes.NewReader(body))
	if err != nil {
		return nil, extraLabels{}, err
	}

	values := make(map[string]float64)
	for _, definition := range numericMetrics {
		source := definition.source
		if source == "Uptime" {
			if _, exists := parsed[source]; !exists {
				source = "ServerUptimeSeconds"
			}
		}
		value, exists, err := parsed.number(source)
		if err != nil {
			// Omit only this metric, and report each bad field once.
			if _, logged := c.loggedFields.LoadOrStore(source, true); !logged {
				log.Printf("skipping Apache status field: %v", err)
			}
			continue
		}
		if exists {
			values[definition.name] = value * definition.scale
		}
	}

	labels := extraLabels{workerStates: make(map[string]float64)}
	if scoreboard, exists := parsed["Scoreboard"]; exists {
		for _, state := range workerStates {
			labels.workerStates[state.name] = 0
		}
		for _, character := range scoreboard {
			code := string(character)
			for _, state := range workerStates {
				if code == state.code {
					labels.workerStates[state.name]++
					break
				}
			}
		}
	}
	busy, hasBusy := values["workers_busy"]
	idle, hasIdle := values["workers_idle"]
	if hasBusy && hasIdle {
		total := busy + idle
		labels.workersTotal = &total
		load := 0.0
		if total > 0 {
			load = busy / total * 100
		}
		labels.loadPercentage = &load
	}
	labels.version = parsed["ServerVersion"]
	labels.cacheType = parsed["CacheType"]
	return values, labels, nil
}

func metricType(name string) prometheus.ValueType {
	for _, definition := range numericMetrics {
		if definition.name == name {
			return definition.value
		}
	}
	return prometheus.GaugeValue
}

func (c *Collector) emit(ch chan<- prometheus.Metric, name string, valueType prometheus.ValueType, value float64, labels ...string) {
	ch <- prometheus.MustNewConstMetric(c.descriptors[name], valueType, value, labels...)
}

var _ prometheus.Collector = (*Collector)(nil)
