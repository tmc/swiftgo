package fixture

import (
	"os"
	"testing"
)

// Strict reports whether missing-toolchain conditions are failures rather than
// skips. It is true by default: a green run must mean the differentials
// executed. Set SWIFTGO_ALLOW_SKIP=1 to permit environment skips on a host
// without the Swift toolchain.
func Strict() bool { return os.Getenv("SWIFTGO_ALLOW_SKIP") == "" }

// SkipOrFail fails t when strict mode is on and skips t when it is off. The
// reason must name what was missing and where it was searched.
func SkipOrFail(t testing.TB, format string, args ...any) {
	t.Helper()
	if Strict() {
		t.Fatalf("swiftgo strict verification (set SWIFTGO_ALLOW_SKIP=1 to permit): "+format, args...)
		return
	}
	t.Skipf(format, args...)
}
