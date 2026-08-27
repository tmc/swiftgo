package main

import (
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/runtimematrix"
)

// TestChecklistCoversEveryPhysicalField pins the checklist against the fields
// Validate requires, in both directions.
//
// The two lists are written independently -- one is prose for an operator, the
// other is a struct -- and nothing else connects them. A field added to
// PhysicalObservation with no checklist step would leave the operator with no
// prompt for it, and the command would write an empty string into a record
// whose whole purpose is that the field was observed.
func TestChecklistCoversEveryPhysicalField(t *testing.T) {
	// The names Validate reports, taken from its own error text.
	want := []string{"add", "reset", "add_after_reset", "quit", "final_teardown", "observed_by"}

	got := make(map[string]bool)
	for _, s := range checklist {
		if got[s.Field] {
			t.Errorf("checklist asks for %q twice", s.Field)
		}
		got[s.Field] = true
	}
	for _, w := range want {
		if !got[w] {
			t.Errorf("Validate requires physical.%s and the checklist never asks for it", w)
		}
		delete(got, w)
	}
	for extra := range got {
		t.Errorf("checklist asks for %q, which is not a field Validate reads", extra)
	}

	// A step that says nothing cannot be answered, and an operator asked to
	// confirm rather than report will confirm.
	for _, s := range checklist {
		if strings.TrimSpace(s.Do) == "" || strings.TrimSpace(s.Observe) == "" {
			t.Errorf("step %q has an empty instruction", s.Field)
		}
	}
}

// TestEmptyAnswerIsRefused checks that a blank line re-prompts rather than
// being stored. An empty observation would be caught by Validate afterwards,
// but only after the operator had walked the whole checklist and lost the run.
func TestEmptyAnswerIsRefused(t *testing.T) {
	// One blank line, then a real answer, then answers for the rest.
	lines := []string{"", "three, and yes it changed on each press"}
	for i := 1; i < len(checklist); i++ {
		lines = append(lines, "observed")
	}
	got, err := ask(strings.NewReader(strings.Join(lines, "\n") + "\n"))
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	if got["add"] != "three, and yes it changed on each press" {
		t.Errorf("blank line was stored as the answer to add: %q", got["add"])
	}
	if len(got) != len(checklist) {
		t.Errorf("got %d answers, want %d", len(got), len(checklist))
	}
}

// TestTruncatedInputWritesNothing checks that input ending mid-checklist is an
// error rather than a short record. A partial walk must not produce a row: the
// missing fields would be empty strings, which is exactly what Validate refuses,
// but the failure should name the step the operator stopped at.
func TestTruncatedInputWritesNothing(t *testing.T) {
	_, err := ask(strings.NewReader("first\nsecond\n"))
	if err == nil {
		t.Fatal("truncated input was accepted")
	}
	if !strings.Contains(err.Error(), "step 3") {
		t.Errorf("error does not name the step reached: %v", err)
	}
}

// TestAttestedRecordDirectoryIsRefused pins the refusal to write where the
// attested rows live. Moving a completed row into place is a person's decision
// with the file in front of them, not a side effect of answering six prompts.
func TestAttestedRecordDirectoryIsRefused(t *testing.T) {
	err := run("some-row.json", "docs/specs/runtime-matrix/m4max.json")
	if err == nil {
		t.Fatal("writing into the attested record directory was accepted")
	}
	if !strings.Contains(err.Error(), "refusing to write") {
		t.Errorf("refused for the wrong reason: %v", err)
	}
}

// TestOnlyPhysicalErrorsAreTolerated is the guard on the pre-flight check.
//
// Before asking anything, run calls Validate and continues only if the sole
// complaint is the observations it is about to collect. If isPhysicalOnly were
// to answer true for anything else, the command would walk an operator through
// six prompts and then fail on a row that could never have been completed --
// or worse, write one whose commands never ran.
func TestOnlyPhysicalErrorsAreTolerated(t *testing.T) {
	for _, tt := range []struct {
		name string
		err  error
		want bool
	}{
		{"the awaited state", errString("runtime-matrix record: empty physical.add; automated tests cannot replace a physical observation"), true},
		{"a missing command", errString("runtime-matrix record: missing required command \"go vet ./swiftui/\""), false},
		{"an empty test run", errString("runtime-matrix record: command \"go test -count=1 ./...\" exited 0 but reported on no packages"), false},
		{"an unnamed host", errString("runtime-matrix record: empty product_version"), false},
		{"a short artifact", errString("runtime-matrix record: artifact covers 19 operations, want 48"), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := isPhysicalOnly(tt.err); got != tt.want {
				t.Errorf("isPhysicalOnly(%q) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}

// TestPhysicalFieldsAreNotWhitespace checks that ask stores trimmed answers, so
// a space bar cannot stand in for an observation. Validate compares against the
// empty string and " " is not empty.
func TestPhysicalFieldsAreNotWhitespace(t *testing.T) {
	lines := []string{"   ", "\t", "a real observation"}
	for i := 1; i < len(checklist); i++ {
		lines = append(lines, "observed")
	}
	got, err := ask(strings.NewReader(strings.Join(lines, "\n") + "\n"))
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	if got["add"] != "a real observation" {
		t.Errorf("whitespace was accepted as an observation: %q", got["add"])
	}

	// The record this would produce must survive Validate's empty check.
	var r runtimematrix.Record
	r.Physical.Add = got["add"]
	if strings.TrimSpace(r.Physical.Add) == "" {
		t.Error("stored answer is blank after trimming")
	}
}

type errString string

func (e errString) Error() string { return string(e) }
