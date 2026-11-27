package exporter

import (
	"strings"
	"testing"
)

func TestParseStatus(t *testing.T) {
	input := `Total Accesses: 42
ServerVersion: Apache/2.4: Debian
Scoreboard: _W.
`

	got, err := parseStatus(strings.NewReader(input))
	if err != nil {
		t.Fatalf("parseStatus() error = %v", err)
	}
	if got["Total Accesses"] != "42" {
		t.Errorf("Total Accesses = %q, want %q", got["Total Accesses"], "42")
	}
	if got["ServerVersion"] != "Apache/2.4: Debian" {
		t.Errorf("ServerVersion = %q", got["ServerVersion"])
	}
	if got["Scoreboard"] != "_W." {
		t.Errorf("Scoreboard = %q", got["Scoreboard"])
	}
}

func TestParseStatusRejectsNonStatusResponse(t *testing.T) {
	if _, err := parseStatus(strings.NewReader("not apache status\n")); err == nil {
		t.Fatal("parseStatus() error = nil, want invalid status response")
	}
}
