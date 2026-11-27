package exporter

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

type status map[string]string

func parseStatus(reader io.Reader) (status, error) {
	values := make(status)
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	for scanner.Scan() {
		key, value, found := strings.Cut(scanner.Text(), ":")
		if !found {
			continue
		}
		key = strings.TrimSpace(key)
		if key != "" {
			values[key] = strings.TrimSpace(value)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read Apache server-status: %w", err)
	}
	if _, ok := values["Total Accesses"]; !ok {
		if _, ok := values["ServerUptimeSeconds"]; !ok {
			return nil, fmt.Errorf("response is not Apache server-status data")
		}
	}
	return values, nil
}

func (s status) number(key string) (float64, bool, error) {
	raw, exists := s[key]
	if !exists {
		return 0, false, nil
	}
	// mod_ssl appends "%" to its session cache usage values.
	value, err := strconv.ParseFloat(strings.TrimSuffix(raw, "%"), 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, false, fmt.Errorf("invalid numeric value %q for %q", raw, key)
	}
	return value, true, nil
}
