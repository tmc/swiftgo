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

// Foreign abstains because the evidence names an environment other than this
// host's. Unlike [SkipOrFail] it always skips, and SWIFTGO_ALLOW_SKIP does not
// affect it.
//
// The two conditions look alike and are opposites. A missing toolchain means
// the check could not run and its result is unknown, so strict mode makes it
// fatal: a green run must mean the differentials executed. A foreign toolchain
// means the check ran fine and the corpus describes a different machine --
// SDK 26.5's interface hashes are not wrong on SDK 27.0, they are about
// something else. No amount of strictness makes another host's bytes
// reproducible here, so a failure is not a stricter reading of the evidence,
// it is a false one.
//
// It matters because of what depends on it. The roadmap's release gate wants
// two hosts with distinct identities; three corpora frozen against one SDK
// were routed through SkipOrFail on the theory that this let a second host
// pass, and it did not -- Strict is true by default, so `go test ./...` still
// could not exit 0 anywhere but the recording host unless the runner knew to
// set an environment variable. A gate reachable only by knowing a magic flag
// is not reachable. Callers must name both environments so the message says
// which host would have to record a second corpus.
func Foreign(t testing.TB, format string, args ...any) {
	t.Helper()
	t.Skipf("foreign environment: "+format, args...)
}
