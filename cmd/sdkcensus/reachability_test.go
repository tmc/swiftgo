package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

func TestReachabilityFor(t *testing.T) {
	tests := []struct {
		reason string
		want   bool
	}{
		{"emit-into-client: body is emitted into the client; no ABI symbol exists to call", false},
		{"unavailable on macOS", false},
		{"deinitializer is not callable from Go", false},
		{"no-symbol: $s7SwiftUI4TextV", false},
		{"not a function; only functions are bound", false},
		{"noreturn result: a Never-typed getter does not return; no call plan can read a result", false},
		{"owned value property: getter symbol $s6Vision15NormalizedPointV1xSdvg did not probe: symbol not found", true},
		{"unsupported property type", true},
		{"generic-runtime: witness table", true},
		{"receiver method is ambiguous or unsupported", true},
		{"", true},
	}
	for _, tt := range tests {
		got, basis := reachabilityFor(tt.reason)
		if got != tt.want {
			t.Errorf("reachabilityFor(%q) = %v (%s), want %v", tt.reason, got, basis, tt.want)
		}
		if basis == "" {
			t.Errorf("reachabilityFor(%q): empty basis", tt.reason)
		}
	}
}

func TestDetailSignatureSerialization(t *testing.T) {
	d := swiftinterface.Decl{
		IsPublic:      true,
		Params:        []swiftinterface.Param{{Type: "Swift.Int"}, {Type: "Swift.String", InOut: true}},
		Results:       []string{"Widget"},
		IsStatic:      true,
		IsAsync:       true,
		IsThrows:      true,
		GenericParams: []swiftinterface.GenericParam{{Name: "T"}},
	}
	row := Detail{}
	addDetailFacts(&row, &d)

	data, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"signature_known":true`, `"public":true`,
		`"params":[{"type":"Swift.Int"},{"type":"Swift.String","inout":true}]`,
		`"results":["Widget"]`, `"static":true`, `"async":true`,
		`"throws":true`, `"generic":true`,
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("serialized Detail missing %s: %s", want, data)
		}
	}
}

// TestDifferentiallyExecutedCountReportsWithoutDrift verifies that committed
// packages with differential test execution report their verified accepted declarations
// and that this count does not silently drift downward.
func TestDifferentiallyExecutedCountReportsWithoutDrift(t *testing.T) {
	committedDirs := []string{
		"../../internal/cryptokit",
		"../../internal/coreaidelegates",
	}

	totalCommittedExecuted := 0
	for _, dir := range committedDirs {
		confPath := filepath.Join(dir, "conformance.json")
		data, err := os.ReadFile(confPath)
		if err != nil {
			t.Fatalf("read %s: %v", confPath, err)
		}
		var conf struct {
			Module   string `json:"module"`
			Accepted []struct {
				Identity string `json:"identity"`
			} `json:"accepted"`
		}
		if err := json.Unmarshal(data, &conf); err != nil {
			t.Fatalf("parse %s: %v", confPath, err)
		}
		if len(conf.Accepted) == 0 {
			t.Errorf("%s has 0 accepted declarations", confPath)
		}
		totalCommittedExecuted += len(conf.Accepted)
	}

	// CryptoKit has 115 accepted and CoreAIDelegates has 4 accepted (119 total).
	const wantFloor = 119
	if totalCommittedExecuted < wantFloor {
		t.Errorf("total committed executed declarations = %d, want at least %d", totalCommittedExecuted, wantFloor)
	}
	t.Logf("committed conformance packages report %d differentially verified declarations", totalCommittedExecuted)

	// Verify Detail field serialization
	d := Detail{
		Framework:              "CryptoKit",
		Identity:               "CryptoKit.SHA256.byteCount.getter",
		DifferentiallyExecuted: true,
	}
	data, err := json.Marshal(d)
	if err != nil {
		t.Fatalf("marshal Detail: %v", err)
	}
	if !strings.Contains(string(data), `"differentially_executed":true`) {
		t.Errorf("serialized Detail missing differentially_executed: %s", string(data))
	}
}
