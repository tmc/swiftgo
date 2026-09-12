package swiftgo_test

import (
	"bytes"
	"go/format"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/runtimematrix"
)

// The R1 release gate.
//
// Most of R1 is the test suite. Clauses 1 through 4 and clause 6 are named
// tests, and `go test ./...` runs every one of them: if TestS6RFreeze loses,
// the suite is red and there is no release. Re-running those tests from
// inside another test would only reproduce `go test` badly, and for a year
// this repository carried two programs doing exactly that -- cmd/r1runner,
// which graded 45 hand-mirrored rows nothing read, and cmd/gateledger, which
// derived a machine column beside a hand-written markdown table. Both are
// gone. What remains here is what the suite cannot say about itself.
//
// Two conditions are not tests, because nothing in the suite observes them:
// the runtime matrix needs a second physical host, and a release must not
// introduce a staged binary. And one thing a green suite cannot notice is a
// release-critical test that stopped existing -- deleting TestS6RFreezeIntegrity
// leaves `go test ./...` green and silently removes the obligation. So the
// gate pins the names.

// releaseTests are the tests the release clauses are made of. The gate
// requires each to still exist; whether it passes is the suite's business.
var releaseTests = map[string][]string{
	"./internal/census":          {"TestS6RFreezeIntegrity", "TestS6RFreezeShrinkTooth", "TestM0CensusGate"},
	"./swiftgen":                 {"TestG2RuntimeCompatibilityGate", "TestB0LedgerGate", "TestF1ClosureAdmission", "TestF2SDKWideAccounting"},
	"./internal/cryptokit":       {"TestF1CryptoKitRunningConsumer", "TestF1ConsumerMutationTeeth"},
	"./internal/coreaidelegates": {"TestF1ModelChainReachability"},
	"./internal/runtimematrix":   {"TestRuntimeMatrixGate"},
}

// named gates: fails when a clause's test has been
// deleted or renamed. A green suite is evidence only for the tests that are
// in it, so the set itself has to be pinned somewhere.
func testNamedGatesStillExist(t *testing.T) {
	for pkg, want := range releaseTests {
		out, err := exec.Command("go", "test", "-list", ".*", pkg).CombinedOutput()
		if err != nil {
			t.Errorf("%s: list tests: %v\n%s", pkg, err, out)
			continue
		}
		have := map[string]bool{}
		for _, line := range strings.Split(string(out), "\n") {
			have[strings.TrimSpace(line)] = true
		}
		for _, name := range want {
			if !have[name] {
				t.Errorf("%s: release gate %s no longer exists; the clause it stands for is now ungraded", pkg, name)
			}
		}
	}
}

// runtime matrix is R1 clause 1's other half. The section-5
// controls are ordinary tests, but K=2 needs a second arm64 macOS host that
// this project does not have, so the gate reports the shortfall rather than
// pretending a one-host run measured two.
func testRuntimeMatrix(t *testing.T) {
	records, err := runtimematrix.LoadDir("docs/specs/runtime-matrix")
	if err != nil {
		t.Fatalf("load runtime matrix: %v", err)
	}
	if len(records) == 0 {
		t.Fatal("no runtime-matrix records; the instrument is broken, which is not the same as a clean tree")
	}
	for _, r := range records {
		if err := r.Validate(); err != nil {
			t.Errorf("%s: %v", r.SourceFile, err)
		}
	}
	if k := runtimematrix.DistinctRows(records); k < 2 {
		t.Logf("R1 clause 1 NOT MET: runtime matrix K=%d of 2. "+
			"Needs a second physical arm64 macOS host to run cmd/runtimematrixrun. "+
			"No change in this repository can close it.", k)
	}
}

// no staged binary is R1 clause 5. It reads the staged index blobs,
// so neither an unstaged executable nor a committed binary fixture trips it.
func testNoStagedBinary(t *testing.T) {
	out, err := exec.Command("git", "diff", "--cached", "--name-only", "--diff-filter=ACMR").Output()
	if err != nil {
		t.Fatalf("list staged files: %v", err)
	}
	for _, name := range strings.Fields(string(out)) {
		blob, err := exec.Command("git", "show", ":"+name).Output()
		if err != nil {
			t.Fatalf("read staged %s: %v", name, err)
		}
		if bytes.IndexByte(blob, 0) >= 0 {
			t.Errorf("staged change introduces a binary: %s", name)
		}
	}
}

// gofmt is not a release clause; it is the condition every clause assumes.
// Nothing in the suite observes formatting, and a check run by hand is scoped
// to whatever directory the person was working in, so main carried two
// unformatted files under example/ for two days and no run was wrong about it.
//
// The population is the tracked Go files, which is what git ls-files answers
// and what a walk does not: a walk also finds the stale agent worktrees under
// .claude/ and every generated tree an interrupted test run left behind.
//
// docs/specs is excluded because its Go files are captured evidence. They
// record what a file looked like at the commit a record measured, and
// reformatting one would edit the measurement.
func testGofmt(t *testing.T) {
	out, err := exec.Command("git", "ls-files", "-z", "*.go").Output()
	if err != nil {
		t.Fatalf("list tracked Go files: %v", err)
	}
	names := strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 })
	if len(names) == 0 {
		t.Fatal("no tracked Go files; the instrument is broken, which is not the same as a clean tree")
	}
	for _, name := range names {
		if strings.HasPrefix(name, "docs/specs/") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Errorf("read %s: %v", name, err)
			continue
		}
		want, err := format.Source(src)
		if err != nil {
			t.Errorf("%s: does not parse: %v", name, err)
			continue
		}
		if !bytes.Equal(src, want) {
			t.Errorf("%s is not gofmt'd; run gofmt -w %s", name, name)
		}
	}
}

// TestRelease is the gate docs/README.md publishes. Each clause is a subtest
// so a failure names the clause that is not met.
func TestRelease(t *testing.T) {
	t.Run("named gates still exist", testNamedGatesStillExist)
	t.Run("runtime matrix", testRuntimeMatrix)
	t.Run("no staged binary", testNoStagedBinary)
	t.Run("gofmt", testGofmt)
}
