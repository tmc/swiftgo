//go:build darwin && arm64

package swiftgen

import (
	"fmt"
	"testing"
)

func TestVerifyFramesMultilineAndEmptyResults(t *testing.T) {
	Verify(t, Config{Module: "Swift"}, []Case{
		{Name: "multiline", Swift: `"first\nsecond"`, Go: func() string { return "first\nsecond" }},
		{Name: "empty one", Swift: `""`, Go: func() string { return "" }},
		{Name: "empty two", Swift: `""`, Go: func() string { return "" }},
	})
}

func TestVerifyFramingStillDetectsMismatch(t *testing.T) {
	r := new(verifyTestReporter)
	Verify(r, Config{Module: "Swift"}, []Case{
		{Name: "different", Swift: `"Swift"`, Go: func() string { return "Go" }},
	})
	if len(r.errors) != 1 {
		t.Fatalf("mismatch errors = %q, want exactly one", r.errors)
	}
}

type verifyTestReporter struct {
	errors []string
}

func (*verifyTestReporter) Helper() {}

func (r *verifyTestReporter) Errorf(format string, args ...any) {
	r.errors = append(r.errors, fmt.Sprintf(format, args...))
}

func (*verifyTestReporter) Fatalf(format string, args ...any) {
	panic(fmt.Sprintf(format, args...))
}

func (*verifyTestReporter) Skipf(format string, args ...any) {
	panic(fmt.Sprintf(format, args...))
}
