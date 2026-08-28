//go:build darwin && swiftgenmutation

package swiftgen

// Teeth for the drift gate. Each case perturbs one thing in a scratch copy of a
// committed generated package and requires the gate to name it. The null
// control runs first: unmutated, the gate must pass over the same tree and must
// have found a package to check, or nothing below is evidence.

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
)

// scratchGenerated generates a fixture package into a scratch tree shaped
// like the repository's example/ directory. The manifest beside it is the one
// the generator wrote, not one this test composed: that is the wiring G2m
// added, and a hand-written manifest here would let the two shapes drift while
// the teeth stayed green.
func scratchGenerated(t *testing.T) (root, pkgDir string) {
	t.Helper()
	if fixtureLib == "" {
		fixture.SkipOrFail(t, "swiftc not installed: the drift teeth need a package the generator can actually emit, and a skip is not evidence")
	}
	root = t.TempDir()
	pkgDir = filepath.Join(root, "example", "swiftfixture")
	args := Manifest{
		Module:       "swiftfixture",
		MinimumMacOS: "26.0",
		Interface:    fixtureIface,
		Library:      fixtureLib,
		SwiftFlags: []string{
			"-I", fixtureDir, "-L", fixtureDir, "-lswiftfixture",
			"-Xlinker", "-rpath", "-Xlinker", fixtureDir,
		},
		SwiftEnv: []string{"DYLD_LIBRARY_PATH=" + fixtureDir},
	}
	tool := buildSwiftgo(t)
	cmd := exec.Command(tool, genArgs(args, args.Interface, pkgDir)...)
	cmd.Dir = ".."
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate scratch package: %v\n%s", err, out)
	}
	man, err := ReadManifest(pkgDir)
	if err != nil {
		t.Fatalf("the generator did not leave a readable %s beside its output: %v", ManifestName, err)
	}
	if len(man.Files) == 0 {
		t.Fatal("the generator emitted nothing, so this tree cannot exercise the gate")
	}
	return root, pkgDir
}

func writeGenManifest(t *testing.T, path string, man Manifest) {
	t.Helper()
	data, err := json.MarshalIndent(man, "", "\t")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

// runDriftGate runs the gate over root and reports what it found.
func runDriftGate(t *testing.T, root string) (packages map[string][]string, failures []string, skips []driftAbstention) {
	t.Helper()
	packages = findGeneratedPackages(t, root)
	failures, skips = generatedDriftFailures(t, root, packages)
	return packages, failures, skips
}

// TestCommittedOutputDriftTeeth is the drift gate's mutation gate.
func TestCommittedOutputDriftTeeth(t *testing.T) {
	// Null control. Every case below reads a failure as evidence, and that
	// reading is valid only if the gate passes over the same unmutated tree.
	root, pkgDir := scratchGenerated(t)
	packages, failures, skips := runDriftGate(t, root)
	if len(packages) != 1 {
		t.Fatalf("null control found %d generated packages, want 1: the gate is not looking at the scratch tree, so nothing below is evidence", len(packages))
	}
	if len(skips) != 0 {
		t.Fatalf("null control skipped %v: an unchecked package is not a passing one", skips)
	}
	if len(failures) != 0 {
		t.Fatalf("null control RED: the freshly generated package does not pass the gate, so no mutation below proves anything:\n%s", strings.Join(failures, "\n"))
	}
	measured, normalized, skipped, foreign, err := driftCoverage(packages, skips)
	if err != nil || measured != 1 || normalized != 0 || skipped != 0 {
		t.Fatalf("null coverage = measured %d normalized %d skipped %d, want 1/0/0: %v", measured, normalized, skipped, err)
	}
	if len(foreign) != 0 {
		t.Fatalf("null coverage unexpectedly abstained: %v", foreign)
	}
	t.Logf("PLANTED ENUMERATOR: found the scratch generated package %s", pkgDir)
	t.Logf("NULL GREEN coverage: %d discovered, %d measured, %d measured-modulo-identity, %d unmeasured", len(packages), measured, normalized, skipped)

	t.Run("pinned foreign package abstains", func(t *testing.T) {
		pkg := "../internal/coreaidelegates"
		missing := "/Library/Developer/CommandLineTools/SDKs/MacOSX27.0.sdk" + foreignDriftPackages["internal/coreaidelegates"].Missing
		packages := map[string][]string{pkg: {"coreaidelegates_verify.gen.go"}}
		skips := []driftAbstention{{
			Package: pkg,
			Missing: missing,
			Reason:  pkg + " not regenerated: " + missing + " is absent on this host",
		}}
		measured, normalized, skipped, foreign, err := driftCoverage(packages, skips)
		if err != nil || measured != 0 || normalized != 0 || skipped != 1 || len(foreign) != 1 {
			t.Fatalf("pinned foreign coverage = measured %d normalized %d skipped %d foreign %v, want 0/0/1/one abstention: %v", measured, normalized, skipped, foreign, err)
		}
		t.Logf("PLANTED FOREIGN: pinned package %s abstains for %s", pkg, missing)
	})

	t.Run("foreign live library movement abstains", func(t *testing.T) {
		old := Manifest{
			Compatibility: Compatibility{Declarations: 43, Accepted: 2, Refused: 41},
			Routes:        []Route{{Capability: "call", Runtime: "swiftcall", Symbols: []string{"old-a", "old-b"}}},
		}
		fresh := old
		fresh.Compatibility.Accepted = 4
		fresh.Compatibility.Refused = 39
		fresh.Routes = []Route{{Capability: "call", Runtime: "swiftcall", Symbols: []string{"old-a", "old-b", "new-a", "new-b"}}}
		partition := foreignDriftPackages["internal/coreaidelegates"]
		foreignBuild := "26A5421a"
		if foreignBuild == partition.HostBuild {
			t.Fatal("test setup did not plant a foreign host build")
		}
		if !foreignLibraryMovement("internal/coreaidelegates", foreignBuild, old, fresh) {
			t.Fatal("PLANTED FOREIGN: changed acceptance and routes on a different host build did not abstain")
		}
		t.Logf("PLANTED FOREIGN live-library movement: accounting 43/2/41 -> 43/4/39, host %s differs from recorded %s", foreignBuild, partition.HostBuild)
	})

	t.Run("pinning host movement stays red", func(t *testing.T) {
		old := Manifest{
			Compatibility: Compatibility{Declarations: 43, Accepted: 2, Refused: 41},
			Routes:        []Route{{Capability: "call", Symbols: []string{"old"}}},
		}
		fresh := old
		fresh.Compatibility.Accepted++
		fresh.Compatibility.Refused--
		fresh.Routes = []Route{{Capability: "call", Symbols: []string{"old", "new"}}}
		partition := foreignDriftPackages["internal/coreaidelegates"]
		if partition.HostBuild != "26A5421a" {
			t.Fatalf("pinning build = %q, want current producer 26A5421a", partition.HostBuild)
		}
		if foreignLibraryMovement("internal/coreaidelegates", partition.HostBuild, old, fresh) {
			t.Fatal("PLANTED RED: live-library movement on the pinning host was allowed to abstain")
		}
		t.Logf("PLANTED RED pinning-host movement: host %s owns the frozen library identity, so changed accounting/routes cannot abstain", partition.HostBuild)
	})

	t.Run("foreign identity excuses only identity bytes", func(t *testing.T) {
		old := Manifest{
			LibraryIdentity: &LibraryIdentity{MacOSProductBuild: "25G83", SDKProductBuild: "25G83"},
			Files:           []OwnedFile{{Name: "fixture.gen.go", SHA256: "old"}},
		}
		fresh := old
		fresh.LibraryIdentity = &LibraryIdentity{MacOSProductBuild: "26A5421a", SDKProductBuild: "26A5419a"}
		normalized, err := normalizeLibraryIdentity(old, fresh)
		if err != nil {
			t.Fatal(err)
		}
		want, err := normalizeLibraryIdentity(old, old)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(normalized, want) {
			t.Fatal("PLANTED FOREIGN identity-only movement did not normalize to the recorded manifest")
		}
		t.Log("PLANTED FOREIGN identity-only movement: only library_identity is excused")

		fresh.Files = []OwnedFile{{Name: "fixture.gen.go", SHA256: "changed"}}
		normalized, err = normalizeLibraryIdentity(old, fresh)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Equal(normalized, want) {
			t.Fatal("PLANTED RED byte drift was hidden by foreign library identity")
		}
		t.Log("PLANTED RED byte drift remains after excluding only library_identity")
		packages := map[string][]string{"../internal/cryptokit": {"cryptokit.gen.go"}}
		skips := []driftAbstention{{Package: "../internal/cryptokit", HostBuild: "25G83", IdentityNormalized: true, Reason: "planted identity-only measurement"}}
		measured, measuredModuloIdentity, unmeasured, _, err := driftCoverage(packages, skips)
		if err != nil || measured != 0 || measuredModuloIdentity != 1 || unmeasured != 0 {
			t.Fatalf("identity-only coverage = measured %d modulo %d unmeasured %d, want 0/1/0: %v", measured, measuredModuloIdentity, unmeasured, err)
		}
		t.Log("PLANTED COVERAGE: identity-only comparison is measured-modulo-identity, not unmeasured")
	})

	t.Run("same probe identity leaves byte drift red", func(t *testing.T) {
		old := Manifest{
			Compatibility: Compatibility{Declarations: 43, Accepted: 2, Refused: 41},
			Routes:        []Route{{Capability: "call", Symbols: []string{"a", "b"}}},
		}
		if libraryProbeMoved(old, old) {
			t.Fatal("PLANTED RED: identical accounting and routes were misclassified as live-library movement")
		}
		t.Log("PLANTED RED byte drift: unchanged accounting/routes cannot take the FOREIGN branch")
	})

	t.Run("missing host check stays red before foreign", func(t *testing.T) {
		_, pkgDir := scratchGenerated(t)
		path := filepath.Join(pkgDir, "swiftfixture.gen.go")
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		const startText = "\tif err := swiftcall.RequireMacOS(minimumMacOS); err != nil {\n"
		start := strings.Index(string(src), startText)
		if start < 0 {
			t.Fatal("planted host-check mutation anchor absent")
		}
		end := strings.Index(string(src[start:]), "\n\t}\n")
		if end < 0 {
			t.Fatal("planted host-check mutation has no closing brace")
		}
		end = start + end + len("\n\t}\n")
		mutated := append([]byte(nil), src[:start]...)
		mutated = append(mutated, src[end:]...)
		if err := os.WriteFile(path, mutated, 0o644); err != nil {
			t.Fatal(err)
		}
		man, err := ReadManifest(pkgDir)
		if err != nil {
			t.Fatal(err)
		}
		for i := range man.Files {
			if man.Files[i].Name == filepath.Base(path) {
				man.Files[i].SHA256 = sumOf(mutated)
			}
		}
		writeGenManifest(t, filepath.Join(pkgDir, manifestName), man)
		failures, err := g2CheckOne(pkgDir, "planted/scratch")
		if err != nil {
			t.Fatal(err)
		}
		if len(failures) != 1 || !strings.Contains(failures[0].Error(), "without calling swiftcall.RequireMacOS before it") {
			t.Fatalf("PLANTED RED missing host check = %v, want one RequireMacOS-before-Open failure", failures)
		}
		t.Logf("PLANTED RED unconditional emit before FOREIGN: %v", failures[0])
	})

	// A second package cannot silently join the one-package host partition.
	t.Run("unlisted foreign package fails loudly", func(t *testing.T) {
		root, pkgDir := scratchGenerated(t)
		man, err := ReadManifest(pkgDir)
		if err != nil {
			t.Fatal(err)
		}
		missing := filepath.Join(pkgDir, "planted-missing-library.dylib")
		man.Library = missing
		writeGenManifest(t, filepath.Join(pkgDir, manifestName), man)

		packages, failures, skips := runDriftGate(t, root)
		if len(failures) != 0 {
			t.Fatalf("missing input was called drift instead of SKIP: %v", failures)
		}
		measured, normalized, skipped, foreign, err := driftCoverage(packages, skips)
		if err == nil || len(packages) != 1 || measured != 0 || normalized != 0 || skipped != 1 {
			t.Fatalf("missing-input coverage = discovered %d measured %d normalized %d skipped %d, want 1/0/0/1 RED: %v", len(packages), measured, normalized, skipped, err)
		}
		if len(foreign) != 0 {
			t.Fatalf("unlisted package was admitted as foreign: %v", foreign)
		}
		if !strings.Contains(err.Error(), pkgDir) || !strings.Contains(err.Error(), missing) {
			t.Fatalf("failure does not name its package and missing precondition:\n%s", err)
		}
		t.Logf("PLANTED RED unlisted foreign package: %d discovered, %d measured, %d skipped; %s", len(packages), measured, skipped, err)
	})

	t.Run("failure dominates skip", func(t *testing.T) {
		failures := []string{"planted drift failure"}
		skips := []string{"planted missing input"}
		if got := decideDriftOutcome(failures, skips); got != driftFail {
			t.Fatalf("failure plus skip outcome = %v, want FAIL", got)
		}
		t.Logf("PLANTED RED precedence: failure=%q dominates skip=%q", failures[0], skips[0])
	})

	// Construct the empty population that the default gate used to describe
	// as vacuous and then accept. Removing every generated banner in a scratch
	// package must make the checker return that diagnostic as a failure.
	t.Run("zero generated packages refuses", func(t *testing.T) {
		root, pkgDir := scratchGenerated(t)
		packages := findGeneratedPackages(t, root)
		files := packages[pkgDir]
		if len(packages) != 1 || len(files) == 0 {
			t.Fatalf("zero-population mutation target absent: packages=%d files=%v", len(packages), files)
		}
		for _, name := range files {
			path := filepath.Join(pkgDir, name)
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(string(src), generatedBanner) {
				t.Fatalf("%s no longer carries the generated marker, so the mutation did not apply", path)
			}
			mutated := strings.Replace(string(src), generatedBanner, "// planted removal of swiftgen marker", 1)
			if err := os.WriteFile(path, []byte(mutated), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		packages, failures, skips := runDriftGate(t, root)
		if len(packages) != 0 {
			t.Fatalf("planted zero population still enumerated %d packages", len(packages))
		}
		if len(skips) != 0 {
			t.Fatalf("zero population skipped instead of refusing: %v", skips)
		}
		if len(failures) != 1 || failures[0] != noGeneratedPackages {
			t.Fatalf("zero population failures = %q, want %q", failures, noGeneratedPackages)
		}
		t.Logf("PLANTED RED zero population: %s", failures[0])
	})

	cases := []struct {
		name string
		// mutate perturbs the scratch tree and returns the substrings the
		// resulting failure must contain.
		mutate func(t *testing.T, pkgDir string) []string
	}{
		{
			// The drift this gate exists for: a committed file that no
			// longer matches what the generator emits.
			name: "committed file differs from the generator's output",
			mutate: func(t *testing.T, pkgDir string) []string {
				path := filepath.Join(pkgDir, "swiftfixture.gen.go")
				src, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				mutated := append(src, []byte("\n// drift\n")...)
				if err := os.WriteFile(path, mutated, 0o644); err != nil {
					t.Fatal(err)
				}
				readback, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if !strings.HasSuffix(string(readback), "// drift\n") {
					t.Fatal("the mutation is not in the file on disk, so it proves nothing")
				}
				return []string{"swiftfixture.gen.go", "is stale", "go run ./cmd/swiftgo"}
			},
		},
		{
			// The state example/coreml and example/cryptokit were in:
			// committed output with nothing recording how to make it again.
			name: "manifest absent",
			mutate: func(t *testing.T, pkgDir string) []string {
				if err := os.Remove(filepath.Join(pkgDir, manifestName)); err != nil {
					t.Fatal(err)
				}
				return []string{"swiftfixture.gen.go", "has no swiftgen.json"}
			},
		},
		{
			// A file the manifest does not list is never compared, so an
			// unlisted one is drift the gate would otherwise wave through.
			name: "committed file not listed in the manifest",
			mutate: func(t *testing.T, pkgDir string) []string {
				path := filepath.Join(pkgDir, manifestName)
				man, err := ReadManifest(pkgDir)
				if err != nil {
					t.Fatal(err)
				}
				kept := man.Files[:0]
				for _, f := range man.Files {
					if f.Name != "swiftfixture.gen.go" {
						kept = append(kept, f)
					}
				}
				man.Files = kept
				writeGenManifest(t, path, man)
				return []string{"swiftfixture.gen.go", "does not list"}
			},
		},
		{
			// A listed file that is simply gone.
			name: "committed file deleted",
			mutate: func(t *testing.T, pkgDir string) []string {
				if err := os.Remove(filepath.Join(pkgDir, "swiftfixture.gen.go")); err != nil {
					t.Fatal(err)
				}
				return []string{"swiftfixture.gen.go"}
			},
		},
		{
			// The manifest names an interface the generator refuses. This
			// must be reported as a package that cannot be regenerated, not
			// skipped as if the host were at fault.
			name: "manifest names an interface the generator refuses",
			mutate: func(t *testing.T, pkgDir string) []string {
				path := filepath.Join(pkgDir, manifestName)
				man, err := ReadManifest(pkgDir)
				if err != nil {
					t.Fatal(err)
				}
				bad := filepath.Join(pkgDir, "refused.swiftinterface")
				if err := os.WriteFile(bad, []byte("// nothing a header can be read from\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				man.Interface = bad
				writeGenManifest(t, path, man)
				return []string{"cannot be regenerated"}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root, pkgDir := scratchGenerated(t)
			want := tc.mutate(t, pkgDir)
			packages, failures, skips := runDriftGate(t, root)
			if len(packages) == 0 {
				t.Fatalf("the gate found no generated package after this mutation, so its silence is not a verdict (skips: %v)", skips)
			}
			if len(failures) == 0 {
				t.Fatalf("the gate still passes with %s, so it has no teeth (skips: %v)", tc.name, skips)
			}
			joined := strings.Join(failures, "\n")
			for _, w := range want {
				if !strings.Contains(joined, w) {
					t.Fatalf("the gate failed, but not for this mutation: %q is absent from\n%s", w, joined)
				}
			}
			t.Logf("PLANTED RED violation: %s", failures[0])
		})
	}
}
