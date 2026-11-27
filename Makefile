VERSION ?= $(shell cat VERSION)

.PHONY: build test
build:
	go build -ldflags "-X main.version=$(VERSION)" -o prometheus-apache2-exporter ./cmd/prometheus-apache2-exporter

test:
	go test ./...
