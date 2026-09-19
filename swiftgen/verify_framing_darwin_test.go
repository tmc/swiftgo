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

// TestVerifyIgnoresOracleStderr requires the frames to be read from the
// oracle's stdout alone.
//
// The oracle links Foundation, and CoreFoundation writes to stderr on its own
// account -- a URL with no scheme makes it log once per call. When Verify read
// the two streams together, those lines landed in the frame stream: 26 of them
// in one run of the URL differential, one of them spliced inside a frame. The
// count guard caught that run. A splice that happens to leave the count intact
// would not be caught, and every expectation after it would be compared
// against the wrong case -- so the noise must never reach the parser at all.
//
// The noisy case is in the middle deliberately: a leaked stderr line shifts
// the cases after it, so the third case is what goes red if the streams are
// merged again and the count survives.
func TestVerifyIgnoresOracleStderr(t *testing.T) {
	noise := `{ () -> String in FileHandle.standardError.write("oracle noise\n".data(using: .utf8)!); return "quiet" }()`
	Verify(t, Config{Module: "Foundation"}, []Case{
		{Name: "before", Swift: `"one"`, Go: func() string { return "one" }},
		{Name: "noisy", Swift: noise, Go: func() string { return "quiet" }},
		{Name: "after", Swift: `"three"`, Go: func() string { return "three" }},
	})
}
