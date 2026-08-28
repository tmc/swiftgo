package coreaidelegates

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestFrameworkAbsenceIsForeign proves both CoreAI absence paths use the
// fixture package's foreign-environment verdict. A plain t.Skipf has the same
// exit status, so the reason text is the load-bearing assertion.
func TestFrameworkAbsenceIsForeign(t *testing.T) {
	if mode := os.Getenv("SWIFTGO_COREAI_FOREIGN_CHILD"); mode != "" {
		switch mode {
		case "host":
			requireCoreAIHost(t, "planted missing CoreAI host")
		case "image":
			savedLib, savedErr := lib, imageErr
			lib, imageErr = nil, errors.New("planted missing CoreAI image")
			defer func() { lib, imageErr = savedLib, savedErr }()
			requireImage(t)
		default:
			t.Fatalf("unknown child mode %q", mode)
		}
		t.Fatal("foreign helper returned without abstaining")
	}

	for _, tc := range []struct {
		mode string
		want string
	}{
		{"host", "foreign environment: planted missing CoreAI host"},
		{"image", "foreign environment: " + libraryPath + " did not open on this host, so no call in this package can be made: planted missing CoreAI image"},
	} {
		mode := tc.mode
		t.Run(mode, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestFrameworkAbsenceIsForeign$", "-test.v")
			cmd.Env = append(os.Environ(), "SWIFTGO_COREAI_FOREIGN_CHILD="+mode)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("foreign child failed: %v\n%s", err, out)
			}
			text := string(out)
			if !strings.Contains(text, "--- SKIP: TestFrameworkAbsenceIsForeign") ||
				!strings.Contains(text, tc.want) {
				t.Fatalf("foreign child did not name its verdict and missing input:\n%s", out)
			}
			t.Logf("PLANTED FOREIGN %s:\n%s", mode, out)
		})
	}
}
