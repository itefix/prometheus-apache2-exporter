package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/itefix/prometheus-apache2-exporter/internal/exporter"
)

var version = "dev"

func main() {
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Printf("prometheus-apache2-exporter %s\n", version)
		return
	}
	if flag.NArg() != 0 {
		log.Fatalf("unexpected arguments: %s", strings.Join(flag.Args(), " "))
	}

	cfg, err := loadConfig()
	if err != nil {
		log.Fatal(err)
	}

	client := &http.Client{Timeout: cfg.apacheTimeout}
	collector, err := exporter.NewCollector(client, cfg.apacheStatusURL, cfg.apacheUser, cfg.apachePassword)
	if err != nil {
		log.Fatal(err)
	}

	registry := prometheus.NewRegistry()
	registry.MustRegister(collector, collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	server := &http.Server{
		Addr:              net.JoinHostPort(cfg.listenAddress, cfg.listenPort),
		Handler:           newHandler(registry, collector),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErrors := make(chan error, 1)
	go func() {
		log.Printf("starting Apache2 exporter %s on %s", version, server.Addr)
		serverErrors <- server.ListenAndServe()
	}()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	case sig := <-signals:
		log.Printf("received %s, shutting down", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			log.Printf("graceful shutdown failed: %v", err)
			if closeErr := server.Close(); closeErr != nil {
				log.Printf("server close failed: %v", closeErr)
			}
		}
	}
}

func newHandler(registry *prometheus.Registry, collector *exporter.Collector) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(registry, promhttp.HandlerOpts{}))
	mux.HandleFunc("/health", methodHandler(http.MethodGet, func(w http.ResponseWriter, r *http.Request) {
		if err := collector.Check(r.Context()); err != nil {
			log.Printf("health check failed: %v", err)
			http.Error(w, "Apache server-status unavailable", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK\n"))
	}))
	mux.HandleFunc("/-/healthy", methodHandler(http.MethodGet, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK\n"))
	}))
	mux.HandleFunc("/", methodHandler(http.MethodGet, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Apache2 Exporter</title></head><body><h1>Apache2 Prometheus Exporter</h1><p><a href="/metrics">Metrics</a> | <a href="/health">Apache health</a></p></body></html>`))
	}))
	return mux
}

type config struct {
	apacheStatusURL string
	apacheTimeout   time.Duration
	apacheUser      string
	apachePassword  string
	listenAddress   string
	listenPort      string
}

func loadConfig() (config, error) {
	timeoutSeconds, err := positiveIntEnv("APACHE_TIMEOUT", 10)
	if err != nil {
		return config{}, err
	}
	if uint64(timeoutSeconds) > uint64((1<<63-1)/int64(time.Second)) {
		return config{}, fmt.Errorf("APACHE_TIMEOUT is too large")
	}
	port, err := positiveIntEnv("LISTEN_PORT", 9117)
	if err != nil {
		return config{}, err
	}
	if port > 65535 {
		return config{}, fmt.Errorf("LISTEN_PORT must be between 1 and 65535")
	}

	statusURL := env("APACHE_STATUS_URL", "http://localhost/server-status?auto")
	parsedURL, err := url.Parse(statusURL)
	if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") || parsedURL.Host == "" || parsedURL.User != nil {
		return config{}, fmt.Errorf("APACHE_STATUS_URL must be an HTTP(S) URL without embedded credentials")
	}

	authType := strings.ToLower(env("APACHE_AUTH_TYPE", "basic"))
	if authType != "basic" {
		return config{}, fmt.Errorf("APACHE_AUTH_TYPE=%q is unsupported; only basic authentication is supported", authType)
	}
	user := os.Getenv("APACHE_USER")
	password := os.Getenv("APACHE_PASSWORD")
	if user == "" && password != "" {
		return config{}, fmt.Errorf("APACHE_USER is required when APACHE_PASSWORD is set")
	}

	return config{
		apacheStatusURL: statusURL,
		apacheTimeout:   time.Duration(timeoutSeconds) * time.Second,
		apacheUser:      user,
		apachePassword:  password,
		listenAddress:   env("LISTEN_ADDRESS", "0.0.0.0"),
		listenPort:      strconv.Itoa(port),
	}, nil
}

func env(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}

func positiveIntEnv(key string, fallback int) (int, error) {
	value := env(key, strconv.Itoa(fallback))
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 {
		return 0, fmt.Errorf("%s must be a positive integer", key)
	}
	return parsed, nil
}

func methodHandler(method string, handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method {
			w.Header().Set("Allow", method)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		handler(w, r)
	}
}
