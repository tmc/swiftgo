//go:build darwin

package swiftgen

// G2's version half. The roadmap's compatibility row (:135) requires the
// minimum OS to be "enforced before a call", and until this slice nothing in a
// generated package read the running system at all: minimum_macos was compared
// with declaration availability at GENERATION time, which decides what is
// bound and says nothing about the host that loads it. A package generated for
// macOS 26 and run on macOS 15 resolved its symbols and called straight
// through.
//
// The mechanism is swiftcall.RequireMacOS, gated for both directions in
// swiftcall/minimumos_darwin_test.go. This file gates the generator: every
// generated Open compares the recorded target with the host, and does it
// BEFORE it loads the image.
//
// [LIMIT] DEV only. This has not run on H27, and the two hosts differ in macOS
// build, which is exactly the axis this check reads.
//
// [LIMIT] The refusing direction is measured against a fabricated target
// ("99.0"), not against a host that is genuinely too old. No macOS 15 machine
// took part. What is proved is that the comparison distinguishes a target
// above the host from one below it; what is not proved is that a real older
// host fails in this way rather than earlier, in dyld.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// generatedOpenPattern finds the generated Open in a committed package.
var generatedOpenPattern = regexp.MustCompile(`(?s)func Open\(path string\) \(\*Handle, error\) \{(.*?)\n\}`)

// TestGeneratedOpenChecksTheHostBeforeLoading reads every committed generated
// package back from disk and requires its Open to check the deployment target
// before it opens anything.
//
// The order is the assertion, not the presence. A check that ran after the
// image was loaded and the symbols resolved would enforce nothing "before a
// call" in any useful sense -- the load is where an incompatible host does its
// damage -- and a gate that only grepped for the call would pass on it.
//
// The committed files are the subject rather than a freshly generated string
// because they are what a caller compiles. TestCommittedOutputIsCurrent ties
// them to the generator; this gate ties them to the contract.
//
// The exception is named and derived, not listed: a committed package whose
// interface or library is absent on this host cannot be regenerated here, so
// requiring it to carry a check the current generator emits would be requiring
// this host to hand-edit generated output. internal/coreaidelegates is that
// package on DEV -- it names a CoreAIRuntime interface this SDK does not have,
// and TestCommittedOutputIsCurrent skips it for the same reason. Such a
// package is REPORTED, never silently passed, and the gate fails outright if
// every package turns out to be one, because a gate that measured nothing must
// not read as a gate that measured everything.
func TestGeneratedOpenChecksTheHostBeforeLoading(t *testing.T) {
	pkgs, unregenerable := committedGeneratedPackages(t)
	for _, why := range unregenerable {
		t.Logf("NOT MEASURED, and not a pass: %s", why)
	}
	if len(pkgs) == 0 {
		t.Fatal("no committed generated package could be measured on this host, so this gate says nothing about any of them")
	}
	for _, path := range pkgs {
		t.Run(filepath.Base(filepath.Dir(path)), func(t *testing.T) {
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			text := string(src)
			if !strings.Contains(text, "const minimumMacOS = \"") {
				t.Fatalf("%s records no minimumMacOS, so its Open has nothing to compare the host with", path)
			}
			m := generatedOpenPattern.FindStringSubmatch(text)
			if m == nil {
				t.Fatalf("%s has no generated Open to read", path)
			}
			body := m[1]
			check := strings.Index(body, "swiftcall.RequireMacOS(minimumMacOS)")
			load := strings.Index(body, "swiftcall.Open(path)")
			if check < 0 {
				t.Fatalf("%s: Open never compares the host with minimumMacOS, so the recorded target is enforced at generation only", path)
			}
			if load < 0 {
				t.Fatalf("%s: Open does not load the image, so the order below is not the order that matters", path)
			}
			if check > load {
				t.Errorf("%s: Open loads the image at offset %d and checks the host at %d; the check must come first", path, load, check)
			}
		})
	}
}

// committedGeneratedPackages returns the generated non-test .go files this
// host can hold to the current generator, and a named reason for each package
// it cannot.
//
// It walks with the drift gate's own finder so the two gates agree on what a
// generated package is, and decides regenerability with the drift gate's own
// absence checks so they agree on which host can be asked.
func committedGeneratedPackages(t *testing.T) (files, unregenerable []string) {
	t.Helper()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	packages := findGeneratedPackages(t, root)
	dirs := make([]string, 0, len(packages))
	for dir := range packages {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	for _, dir := range dirs {
		man, err := ReadManifest(dir)
		if err != nil {
			t.Fatalf("read %s: %v", filepath.Join(dir, ManifestName), err)
		}
		missing := firstMissing(man.InterfacePath(dir))
		if missing == "" {
			missing = libraryMissing(man.Library)
		}
		if missing != "" {
			unregenerable = append(unregenerable, fmt.Sprintf(
				"%s names %s, which is absent on this host, so it cannot be regenerated here and is not held to the check",
				dir, missing))
			continue
		}
		for _, f := range man.Files {
			if strings.HasSuffix(f.Name, ".go") && !strings.HasSuffix(f.Name, "_test.go") {
				files = append(files, filepath.Join(dir, f.Name))
			}
		}
	}
	return files, unregenerable
}
