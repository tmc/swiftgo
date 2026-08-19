//go:build darwin

package swiftgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNullControlRefusesWhatItMustRefuse is the tooth for the null control
// itself.
//
// [controlGatesAreGreen] is the thing every tree tooth rests on, so it needs its
// own teeth: a control that cannot fail proves nothing about the mutations it
// gates, and a control that passes without running the gate is worse than none
// at all, because it reports coverage that does not exist.
//
// It runs against a synthetic package with one passing and one failing test
// rather than against this repository. That keeps it fast, and it means the
// cases are not at the mercy of whatever else in ./swiftgen/ happens to be red
// -- which is the exact coupling this control was changed to remove.
func TestNullControlRefusesWhatItMustRefuse(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module teethcontrolfixture\n\ngo 1.25\n")
	write("fixture_test.go", `package fixture

import "testing"

func TestGreenGate(t *testing.T) {}

func TestRedGate(t *testing.T) { t.Fatal("this gate is red on purpose") }

func TestSkippedGate(t *testing.T) { t.Skip("skipped on purpose") }
`)

	tests := []struct {
		name      string
		mutations []treeMutation
		want      string
	}{
		{
			// The case that motivated the change: the gate a
			// mutation names is red before anything is mutated.
			name:      "a gate that is red in the unmutated copy",
			mutations: []treeMutation{{name: "x", gate: "TestRedGate"}},
			want:      "does not pass in an unmutated copy",
		},
		{
			// The tooth for the "did it run" half. A green that ran
			// nothing is the failure mode a whole-package control
			// could never detect.
			name:      "a gate name that matches nothing",
			mutations: []treeMutation{{name: "x", gate: "TestNoSuchGateExists"}},
			want:      "never ran in an unmutated copy",
		},
		{
			// A skip is not a pass. go test exits zero for a skipped
			// test, so without this the control would credit it.
			name:      "a gate that skips rather than runs",
			mutations: []treeMutation{{name: "x", gate: "TestSkippedGate"}},
			want:      "never ran in an unmutated copy",
		},
		{
			name:      "a mutation that names no gate at all",
			mutations: []treeMutation{{name: "x"}},
			want:      "names no gate",
		},
		{
			name:      "no mutations, so the control would check nothing",
			mutations: nil,
			want:      "would check nothing",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := controlGatesAreGreen(t, dir, ".", tt.mutations)
			if err == nil {
				t.Fatal("the null control accepted a copy it must refuse")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("refusal: %v\nwant it to mention %q", err, tt.want)
			}
		})
	}

	// Null control for the null control: a gate that is green and did run is
	// accepted, so the refusals above are refusals of what they name rather
	// than of everything.
	if err := controlGatesAreGreen(t, dir, ".", []treeMutation{{name: "x", gate: "TestGreenGate"}}); err != nil {
		t.Errorf("controlGatesAreGreen on a green gate = %v, want nil", err)
	}
	// And one red among several is still a refusal: the control checks every
	// gate the table names, not just the first.
	err := controlGatesAreGreen(t, dir, ".", []treeMutation{
		{name: "a", gate: "TestGreenGate"},
		{name: "b", gate: "TestRedGate"},
	})
	if err == nil || !strings.Contains(err.Error(), "TestRedGate") {
		t.Errorf("a table with one red gate = %v, want a refusal naming TestRedGate", err)
	}
}
