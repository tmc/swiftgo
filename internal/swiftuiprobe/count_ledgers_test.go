//go:build darwin

package swiftuiprobe

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// TestCountLedgers invokes scripts/count-ledgers.sh and holds its printed
// counts against values recomputed independently from the ledger files.
// The script is the reporting rule (b4104d4: never quote one number alone);
// this test is its caller — without it the script could drift or die and
// every run would stay green.

func runCountLedgers(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Join(filepath.Dir(thisFile), "..", "..")
	script := filepath.Join(root, "scripts", "count-ledgers.sh")
	cmd := exec.Command("bash", script)
	cmd.Dir = root
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		t.Fatalf("count-ledgers.sh: %v\nstderr:\n%s", err, errb.String())
	}
	return out.String()
}

func jsonCount(t *testing.T, path string, query func(any) int) int {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	return query(v)
}

func countLedgerCounts(t *testing.T) (calls, lookups, ops, identities, sites int) {
	t.Helper()
	calls = jsonCount(t, filepath.Join("testdata", "s1", "callplans.json"), func(v any) int {
		return len(v.(map[string]any)["calls"].([]any))
	})
	lookups = jsonCount(t, filepath.Join("testdata", "s1", "callplans.json"), func(v any) int {
		return len(v.(map[string]any)["lookups"].([]any))
	})
	ops = jsonCount(t, filepath.Join("testdata", "v2", "operations.json"), func(v any) int {
		return len(v.([]any))
	})
	identities = jsonCount(t, filepath.Join("testdata", "v2", "direct_resolution.json"), func(v any) int {
		n := 0
		for _, f := range v.(map[string]any)["files"].(map[string]any) {
			n += len(f.(map[string]any)["identities"].([]any))
		}
		return n
	})
	// Resolution sites: counted over the TOOLCHAIN-DERIVED population of the
	// swiftui package (go list GoFiles+IgnoredGoFiles, minus tests), NOT over
	// the manifest or any hand-listed files. The script prints the manifest
	// sum (.files[].total_rt_sites). The two sides share no derivation path:
	// manifest arithmetic vs toolchain population + grep. A wrong file list,
	// a missed file, a tag-rogue, or an unledgered new file breaks agreement.
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Join(filepath.Dir(thisFile), "..", "..")
	listFmt := "{{range .GoFiles}}{{.}}\n{{end}}{{range .IgnoredGoFiles}}{{.}}\n{{end}}"
	cmd := exec.Command("go", "list", "-f", listFmt, "./swiftui")
	cmd.Dir = root // package cwd does not contain ./swiftui; resolve from repo root
	var errb bytes.Buffer
	cmd.Stderr = &errb
	outb, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, errb.String())
	}
	re := regexp.MustCompile(`\.rt\.(Symbol|TypeByMangledName|ProtocolBySymbol)\(`)
	for _, name := range strings.Split(string(outb), "\n") {
		if name == "" || strings.HasSuffix(name, "_test.go") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, "swiftui", name))
		if err != nil {
			t.Fatal(err)
		}
		sites += len(re.FindAll(b, -1))
	}
	return calls, lookups, ops, identities, sites
}

func TestCountLedgers(t *testing.T) {
	out := runCountLedgers(t)

	wantLines := []string{
		"PLANNER LEDGER",
		"SECOND LEDGER",
		"RULE: report both lines together or neither.",
	}
	for _, w := range wantLines {
		if !strings.Contains(out, w) {
			t.Errorf("script output missing %q:\n%s", w, out)
		}
	}

	calls, lookups, ops, identities, sites := countLedgerCounts(t)
	pairs := []struct {
		name, line string
		want       int
	}{
		{"calls", `"calls":` + strconv.Itoa(calls), calls},
		{"lookups", `"lookups":` + strconv.Itoa(lookups), lookups},
		{"operations census", "operations census: " + strconv.Itoa(ops), ops},
		{"identities", "identities=" + strconv.Itoa(identities), identities},
		{"resolution sites", "across " + strconv.Itoa(sites) + " resolution sites", sites},
	}
	for _, p := range pairs {
		if !strings.Contains(out, p.line) {
			t.Errorf("script output missing %s=%d (line %q):\n%s", p.name, p.want, p.line, out)
		}
	}
}
