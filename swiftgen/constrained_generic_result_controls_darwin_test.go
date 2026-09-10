//go:build darwin && arm64

package swiftgen

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type g4Receipt struct {
	Setup               bool `json:"setup"`
	Work                bool `json:"work"`
	InputsReleased      bool `json:"inputs_released"`
	FinalOwnerReleased  bool `json:"final_owner_released"`
	RepairOwnerReleased bool `json:"repair_owner_released"`
	Cleanup             bool `json:"cleanup"`
	Semantics           bool `json:"semantics"`
}

// TestG4ConstrainedResultControls qualifies the constrained generic result by
// running generated public Go consumers. A child counts only when it completes
// its cleanup receipt; a crash, build error, skip, or partial receipt is
// unscreened.
func TestG4ConstrainedResultControls(t *testing.T) {
	_, dir := generate(t)
	files := g4ControlFiles(t, dir)

	runG4Control(t, "positive", files, "PASS", true, g4Receipt{})

	noOp := cloneG3Files(files)
	noOp["zz_g4_constrained_result_test.go"] = append(noOp["zz_g4_constrained_result_test.go"], "\n// full-work no-op control\n"...)
	runG4Control(t, "full-work no-op", noOp, "PASS", true, g4Receipt{})

	semantic := cloneG3Files(files)
	semantic["zz_g4_constrained_result_test.go"] = []byte(mutateG3Once(t, string(semantic["zz_g4_constrained_result_test.go"]),
		"result, err = h.G4xLesserOfT2axInline(a, b)", "result, err = h.G4xFirstOfT2axInline(a, b)"))
	runG4Control(t, "semantic alternate", semantic, "SEMANTIC-FAIL", true, g4Receipt{Work: true, InputsReleased: true, FinalOwnerReleased: true, RepairOwnerReleased: true, Cleanup: true})

	omitDestroy := cloneG3Files(files)
	omitDestroy["zz_g4_constrained_result_test.go"] = []byte(mutateG3Once(t, string(omitDestroy["zz_g4_constrained_result_test.go"]),
		"if err := result.Close(); err != nil { t.Fatal(err) }; result = nil", "// final result destroy deliberately omitted"))
	runG4Control(t, "omitted result destroy", omitDestroy, "SEMANTIC-FAIL", false, g4Receipt{Work: true, InputsReleased: true, RepairOwnerReleased: true, Cleanup: true})
}

func g4ControlFiles(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	files := make(map[string][]byte)
	for _, name := range []string{"swiftfixture.gen.go", "zz_g4_constrained_result_test.go"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		files[name] = data
	}
	return files
}

func runG4Control(t *testing.T, name string, files map[string][]byte, want string, wantPreRepairRelease bool, require g4Receipt) {
	t.Helper()
	dir := writeG3GeneratedPackage(t, files)
	cmd := exec.Command("go", "test", "-json", "-count=1", "-run", "^TestG4TrackedOwner$", "-timeout=30s", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	if got := mutationChildOutcome(out, err, "TestG4TrackedOwner", "work: comparisons=4 cleanup=4"); got != want {
		t.Fatalf("%s outcome = %s, want %s: %v\n%s", name, got, want, err, out)
	}
	r, ok := g4ControlReceipt(out)
	if !ok {
		t.Fatalf("%s did not write exactly one receipt: %v\n%s", name, err, out)
	}
	if !r.Setup || !r.Work || !r.Cleanup || (require.InputsReleased && !r.InputsReleased) || (require.FinalOwnerReleased && !r.FinalOwnerReleased) || (require.RepairOwnerReleased && !r.RepairOwnerReleased) {
		t.Fatalf("%s receipt = %#v, require %#v\n%s", name, r, require, out)
	}
	if r.FinalOwnerReleased != wantPreRepairRelease {
		t.Fatalf("%s pre-repair owner release = %t, want %t; receipt=%#v\n%s", name, r.FinalOwnerReleased, wantPreRepairRelease, r, out)
	}
	switch want {
	case "PASS":
		if !r.InputsReleased || !r.FinalOwnerReleased || !r.RepairOwnerReleased || !r.Semantics {
			t.Fatalf("%s passed without all observations: %#v", name, r)
		}
	case "SEMANTIC-FAIL":
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 || r.Semantics {
			t.Fatalf("%s did not fail by completed semantic assertion: err=%v receipt=%#v", name, err, r)
		}
	}
}

func g4ControlReceipt(out []byte) (g4Receipt, bool) {
	dec := json.NewDecoder(bytes.NewReader(out))
	var receipts []g4Receipt
	for {
		var event struct {
			Test   string
			Output string
		}
		err := dec.Decode(&event)
		if err == io.EOF {
			break
		}
		if err != nil {
			return g4Receipt{}, false
		}
		if event.Test != "TestG4TrackedOwner" {
			continue
		}
		at := strings.Index(event.Output, "G4_RECEIPT ")
		if at < 0 {
			continue
		}
		text := event.Output[at+len("G4_RECEIPT "):]
		text, _, _ = strings.Cut(text, "\n")
		text, _, _ = strings.Cut(text, `\n`)
		var r g4Receipt
		if json.Unmarshal([]byte(text), &r) != nil {
			return g4Receipt{}, false
		}
		receipts = append(receipts, r)
	}
	if len(receipts) != 1 {
		return g4Receipt{}, false
	}
	return receipts[0], true
}
