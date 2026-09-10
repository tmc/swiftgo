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

type g3Receipt struct {
	Setup               bool `json:"setup"`
	Work                bool `json:"work"`
	InputsReleased      bool `json:"inputs_released"`
	FinalOwnerReleased  bool `json:"final_owner_released"`
	RepairOwnerReleased bool `json:"repair_owner_released"`
	Cleanup             bool `json:"cleanup"`
	Semantics           bool `json:"semantics"`
}

// TestG3GenericResultControls gives the managed generic result its three
// controls. Each child calls generated public Go only. A red child has to
// complete its lifetime observation and fail an ordinary assertion; a build
// error, panic, skipped test, or incomplete receipt is unscreened.
func TestG3GenericResultControls(t *testing.T) {
	_, dir := generate(t)
	files := g3ControlFiles(t, dir)

	runG3Control(t, "positive", files, "PASS", true, g3Receipt{})

	noOp := cloneG3Files(files)
	noOp["zz_g3_generic_result_test.go"] = append(noOp["zz_g3_generic_result_test.go"], "\n// full-work no-op control\n"...)
	runG3Control(t, "full-work no-op", noOp, "PASS", true, g3Receipt{})

	semantic := cloneG3Files(files)
	semantic["swiftfixture.gen.go"] = []byte(mutateG3Once(t, string(semantic["swiftfixture.gen.go"]),
		`{"$s12swiftfixture8g3xFirstyxx_xtlF", &lib.symG3xFirstOfT2axInline},`,
		`{"$s12swiftfixture9g3xSecondyxx_xtlF", &lib.symG3xFirstOfT2axInline},`))
	runG3Control(t, "semantic alternate", semantic, "SEMANTIC-FAIL", true, g3Receipt{Work: true, InputsReleased: true, FinalOwnerReleased: true, RepairOwnerReleased: true, Cleanup: true})

	omitDestroy := cloneG3Files(files)
	omitDestroy["zz_g3_generic_result_test.go"] = []byte(mutateG3Once(t, string(omitDestroy["zz_g3_generic_result_test.go"]),
		`if err := copy.Close(); err != nil { t.Fatal(err) }; copy = nil`,
		`// final result destroy deliberately omitted`))
	runG3Control(t, "omitted result destroy", omitDestroy, "SEMANTIC-FAIL", false, g3Receipt{Work: true, InputsReleased: true, RepairOwnerReleased: true, Cleanup: true})
}

func g3ControlFiles(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	files := make(map[string][]byte)
	for _, name := range []string{"swiftfixture.gen.go", "zz_g3_generic_result_test.go"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		files[name] = data
	}
	return files
}

func cloneG3Files(files map[string][]byte) map[string][]byte {
	clone := make(map[string][]byte, len(files))
	for name, data := range files {
		clone[name] = append([]byte(nil), data...)
	}
	return clone
}

func mutateG3Once(t *testing.T, src, old, new string) string {
	t.Helper()
	if n := strings.Count(src, old); n != 1 {
		t.Fatalf("%q appears %d times, want 1", old, n)
	}
	return strings.Replace(src, old, new, 1)
}

func runG3Control(t *testing.T, name string, files map[string][]byte, want string, wantPreRepairRelease bool, require g3Receipt) {
	t.Helper()
	dir := writeG3GeneratedPackage(t, files)
	cmd := exec.Command("go", "test", "-json", "-count=1", "-run", "^TestG3TrackedOwner$", "-timeout=30s", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	if got := mutationChildOutcome(out, err, "TestG3TrackedOwner", "work: comparisons=5 cleanup=5"); got != want {
		t.Fatalf("%s outcome = %s, want %s: %v\n%s", name, got, want, err, out)
	}
	r, ok := g3ControlReceipt(out)
	if !ok {
		t.Fatalf("%s did not write a receipt: %v\n%s", name, err, out)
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

func writeG3GeneratedPackage(t *testing.T, files map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	mod := "module github.com/tmc/swiftgo/g3control\n\ngo 1.25\n\nrequire github.com/tmc/swiftgo v0.0.0\n\nreplace github.com/tmc/swiftgo => " + root + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "mod", "tidy")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("prepare generated package: %v\n%s", err, out)
	}
	return dir
}

func g3ControlReceipt(out []byte) (g3Receipt, bool) {
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var event struct{ Output string }
		if err := dec.Decode(&event); err == io.EOF {
			return g3Receipt{}, false
		} else if err != nil {
			return g3Receipt{}, false
		}
		at := strings.Index(event.Output, "G3_RECEIPT ")
		if at < 0 {
			continue
		}
		text := event.Output[at+len("G3_RECEIPT "):]
		text, _, _ = strings.Cut(text, "\n")
		text, _, _ = strings.Cut(text, `\n`)
		var r g3Receipt
		if err := json.Unmarshal([]byte(text), &r); err != nil {
			return g3Receipt{}, false
		}
		return r, true
	}
}
