//go:build darwin

package swiftgen

import (
	"fmt"
	"strings"
	"testing"
)

// fakeReporter records what Balance said instead of failing the test that
// called it.
type fakeReporter struct {
	fatal []string
	errs  []string
	skip  []string
}

func (f *fakeReporter) Helper() {}
func (f *fakeReporter) Errorf(format string, args ...any) {
	f.errs = append(f.errs, fmt.Sprintf(format, args...))
}
func (f *fakeReporter) Fatalf(format string, args ...any) {
	f.fatal = append(f.fatal, fmt.Sprintf(format, args...))
}
func (f *fakeReporter) Skipf(format string, args ...any) {
	f.skip = append(f.skip, fmt.Sprintf(format, args...))
}

// TestBalanceRequiresACalibration gives [Balance]'s control its teeth. A
// footprint measurement that cannot see a leak it was handed cannot report
// the absence of one, so a leaking loop that does not leak must stop the
// comparison rather than let the balanced loop pass against it.
func TestBalanceRequiresACalibration(t *testing.T) {
	nothing := func(int) {}
	var r fakeReporter
	Balance(&r, 1000, nothing, nothing)
	if len(r.skip) > 0 {
		t.Skipf("live block count unavailable: %s", r.skip[0])
	}
	if len(r.fatal) != 1 || !strings.Contains(r.fatal[0], "cannot see a leak it was handed") {
		t.Fatalf("Balance accepted a control that leaks nothing: fatal=%q errs=%q", r.fatal, r.errs)
	}
}
