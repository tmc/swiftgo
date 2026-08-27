// Runtimematrixrun produces the mechanizable part of a runtime-matrix row.
//
// The roadmap's K=2 release gate wants two arm64 macOS rows, and a row needs
// four things: the host identity, the eight command results from the
// compatibility handoff, the SwiftUI execution artifact, and six physical
// observations. Only the last is a person's job. This command does the other
// three on whatever host it runs on and writes a record to a file.
//
// Usage:
//
//	go run ./cmd/runtimematrixrun -o row.json
//
// It never writes into docs/specs/runtime-matrix/. Those rows carry a person's
// attestation, and merging this output into one is a deliberate act by whoever
// made the observations, not a side effect of running a tool.
//
// # Why the commands are run verbatim
//
// runtimematrix.Validate matches each recorded command against the handoff's
// string exactly, so appending -timeout to `go test -count=1 ./...` would make
// the result unrecordable. The 10-minute default is nowhere near enough for
// this tree, so the budget is passed through GOFLAGS instead: the child gets
// 90 minutes and the recorded command stays the command the handoff names.
//
// # Why a skip is not a pass
//
// The artifact's 48 operations are read from PASS markers in a verbose tagged
// run. A skipped test prints --- SKIP and a test that never ran prints nothing,
// and both leave their operation false. The report at the end names every
// operation that did not pass and says which of the two it was, because a row
// that is short is a row someone has to act on, and "48 of 48" arrived at by
// not looking is the failure this repository has hit more than any other.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"

	"github.com/tmc/swiftgo/internal/runtimematrix"
	"github.com/tmc/swiftgo/swiftui"
)

func main() {
	out := flag.String("o", "", "write the record here (required)")
	skipCommands := flag.Bool("skip-commands", false, "derive identity and artifact only; leave commands null")
	flag.Parse()
	if *out == "" {
		fmt.Fprintln(os.Stderr, "runtimematrixrun: -o is required")
		os.Exit(2)
	}
	if strings.Contains(*out, "docs/specs/runtime-matrix") {
		fmt.Fprintln(os.Stderr, "runtimematrixrun: refusing to write into docs/specs/runtime-matrix: "+
			"those rows carry a person's physical observations, and merging this output into one is their decision")
		os.Exit(2)
	}

	rec := &runtimematrix.Record{Status: runtimematrix.StatusSkeleton}
	if err := fillIdentity(rec); err != nil {
		fmt.Fprintf(os.Stderr, "runtimematrixrun: identity: %v\n", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "host: macOS %s (%s) %s, %s, %s\n",
		rec.ProductVersion, rec.Build, rec.Hardware, rec.GoVersion, rec.SDK)

	// The log directory is created even under -skip-commands: that mode still
	// runs the artifact, and the artifact run is where an intermittent
	// operation prints the only account of why it failed.
	logDir := filepath.Join(filepath.Dir(*out), "run-logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "runtimematrixrun: %v\n", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "retained output: %s\n", logDir)

	if !*skipCommands {
		rec.Commands = runCommands(logDir)
	}

	artifact, short := runArtifact(logDir)
	rec.Artifact = artifact

	if err := write(*out, rec); err != nil {
		fmt.Fprintf(os.Stderr, "runtimematrixrun: %v\n", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "wrote %s\n", *out)

	report(rec, short)
}

// fillIdentity derives the six host-identity fields. Every one is required, so
// any failure here aborts rather than leaving a field empty: an empty identity
// field is how two rows of the same host become K=2.
func fillIdentity(rec *runtimematrix.Record) error {
	type field struct {
		into *string
		name string
		args []string
	}
	for _, f := range []field{
		{&rec.ProductVersion, "product version", []string{"sw_vers", "-productVersion"}},
		{&rec.Build, "build", []string{"sw_vers", "-buildVersion"}},
		{&rec.Hardware, "hardware", []string{"sysctl", "-n", "hw.model"}},
		{&rec.SDK, "sdk", []string{"xcrun", "--show-sdk-path"}},
		{&rec.SwiftRuntime, "swift runtime", []string{"swift", "--version"}},
	} {
		b, err := exec.Command(f.args[0], f.args[1:]...).Output()
		if err != nil {
			return fmt.Errorf("%s (%s): %w", f.name, strings.Join(f.args, " "), err)
		}
		*f.into = strings.TrimRight(string(b), "\n")
		if strings.TrimSpace(*f.into) == "" {
			return fmt.Errorf("%s (%s): empty output", f.name, strings.Join(f.args, " "))
		}
	}
	rec.GoVersion = runtime.Version()
	return nil
}

// runCommands runs the handoff's eight commands verbatim, records each exit
// status, and retains each command's combined output under logDir.
//
// The output was previously discarded. A row recording only {command, exit}
// cannot say why a command failed, so a red row from another host arrives
// undiagnosable and its runner has to be asked to run everything a second
// time -- which happened, on the one host that was hard to reach at all.
// A failing command's tail also goes into the record so the row carries its
// own explanation.
func runCommands(logDir string) []runtimematrix.CommandResult {
	var results []runtimematrix.CommandResult
	for i, c := range runtimematrix.RequiredCommands() {
		fmt.Fprintf(os.Stderr, "running: %s\n", c)
		cmd := exec.Command("sh", "-c", c)
		// See the package comment: the budget travels in GOFLAGS so the
		// recorded command stays byte-identical to the handoff's.
		cmd.Env = append(os.Environ(), "GOFLAGS=-timeout=90m")
		out, err := cmd.CombinedOutput()
		exit := 0
		if err != nil {
			exit = 1
			if ee, ok := err.(*exec.ExitError); ok {
				exit = ee.ExitCode()
			}
		}
		logPath := filepath.Join(logDir, fmt.Sprintf("command-%02d.log", i+1))
		if err := os.WriteFile(logPath, out, 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "  warning: could not retain output: %v\n", err)
		}

		r := runtimematrix.CommandResult{Command: c, Exit: exit}
		if exit != 0 {
			r.Output = tail(out, 40)
		}
		if r.RunsTests() {
			r.Packages = countPackageResults(out)
			fmt.Fprintf(os.Stderr, "  exit %d (%d packages)\n", exit, r.Packages)
		} else {
			fmt.Fprintf(os.Stderr, "  exit %d\n", exit)
		}
		results = append(results, r)
	}
	return results
}

// markerRE matches a verbose test result line: `    --- PASS: TestName (0.01s)`.
var markerRE = regexp.MustCompile(`(?m)^\s*--- (PASS|FAIL|SKIP): (\S+)`)

// runArtifact runs the tagged oracle suite once and reads each operation's
// oracle and mutation outcome out of it.
//
// The run is filtered to exactly the tests the inventory names, so the result
// cannot be inflated by an unrelated passing test, and the filter is built from
// swiftui.Supported rather than written out, so it cannot drift from the
// inventory the artifact is checked against.
func runArtifact(logDir string) (artifact []runtimematrix.OperationStatus, short []string) {
	names := map[string]bool{}
	for _, op := range swiftui.Supported {
		names[op.Oracle] = true
		names[op.Mutation] = true
	}
	var sorted []string
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)
	filter := "^(" + strings.Join(sorted, "|") + ")$"

	fmt.Fprintf(os.Stderr, "running %d oracle/mutation tests for %d operations\n", len(sorted), len(swiftui.Supported))
	cmd := exec.Command("go", "test", "-tags", "swiftuioracle", "./swiftui/",
		"-count=1", "-timeout", "90m", "-v", "-run", filter)
	out, _ := cmd.CombinedOutput()
	// Retained for the same reason the per-command output is: an operation
	// that fails intermittently cannot be diagnosed from a false flag, and
	// this run is the only place its assertion is ever printed.
	if logDir != "" {
		if err := os.WriteFile(filepath.Join(logDir, "artifact.log"), out, 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "warning: could not retain artifact output: %v\n", err)
		}
	}

	result := map[string]string{}
	for _, m := range markerRE.FindAllStringSubmatch(string(out), -1) {
		// Subtests report as Parent/Sub; only top-level results are the
		// operation's verdict.
		if strings.Contains(m[2], "/") {
			continue
		}
		// A test that reports twice (a retry, or a name that is a prefix of
		// another) must not have a PASS overwrite a FAIL.
		if prev, ok := result[m[2]]; ok && prev != "PASS" {
			continue
		}
		result[m[2]] = m[1]
	}

	for _, op := range swiftui.Supported {
		st := runtimematrix.OperationStatus{
			Name:         op.Name,
			OraclePass:   result[op.Oracle] == "PASS",
			MutationPass: result[op.Mutation] == "PASS",
		}
		artifact = append(artifact, st)
		for _, p := range []struct {
			kind, test string
			pass       bool
		}{{"oracle", op.Oracle, st.OraclePass}, {"mutation", op.Mutation, st.MutationPass}} {
			if p.pass {
				continue
			}
			why := result[p.test]
			if why == "" {
				why = "NEVER RAN (no --- marker in the run at all)"
			}
			short = append(short, fmt.Sprintf("%s %s (%s): %s", op.Name, p.kind, p.test, why))
		}
	}
	return artifact, short
}

func write(path string, rec *runtimematrix.Record) error {
	data, err := runtimematrix.MarshalRecord(rec)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// tail returns the last n lines of out, prefixed with a note when it dropped
// anything, so a record carries an excerpt rather than a whole test log.
func tail(out []byte, n int) string {
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	if len(lines) <= n {
		return strings.Join(lines, "\n")
	}
	return fmt.Sprintf("(%d earlier lines in the command log)\n%s",
		len(lines)-n, strings.Join(lines[len(lines)-n:], "\n"))
}

// packageResultRE matches the per-package lines go test prints: "ok",
// "FAIL", and "?" for a package with no test files.
var packageResultRE = regexp.MustCompile(`(?m)^(ok|FAIL|\?)\s+\S`)

// countPackageResults counts the packages a go test run reported on. A run
// whose pattern matches nothing exits 0 having reported on none, which is why
// this is checked rather than the exit status alone.
func countPackageResults(out []byte) int {
	return len(packageResultRE.FindAll(out, -1))
}

// report prints what the row still owes, and exits non-zero when it owes
// anything a machine could have supplied. The physical observations are not
// counted against it: they are the one part no run can produce.
func report(rec *runtimematrix.Record, short []string) {
	owed := 0
	for _, c := range rec.Commands {
		if c.Exit != 0 {
			fmt.Fprintf(os.Stderr, "COMMAND RED: %s (exit %d)\n", c.Command, c.Exit)
			owed++
			continue
		}
		if c.RunsTests() && c.Packages == 0 {
			fmt.Fprintf(os.Stderr, "COMMAND EMPTY: %s (exit 0, reported on no packages)\n", c.Command)
			owed++
		}
	}
	for _, s := range short {
		fmt.Fprintf(os.Stderr, "ARTIFACT SHORT: %s\n", s)
		owed++
	}
	fmt.Fprintf(os.Stderr, "\n%d/%d commands exit 0, %d/%d operations fully green\n",
		len(rec.Commands)-countRed(rec.Commands), len(rec.Commands),
		countGreen(rec.Artifact), len(rec.Artifact))
	fmt.Fprintln(os.Stderr, "still owed by a person at the machine: 6 physical observations "+
		"(add, reset, add_after_reset, quit, final_teardown, observed_by)")
	if owed > 0 {
		fmt.Fprintf(os.Stderr, "\n%d mechanizable item(s) are not green; this row cannot be completed yet\n", owed)
		os.Exit(1)
	}
}

func countRed(cs []runtimematrix.CommandResult) int {
	n := 0
	for _, c := range cs {
		if c.Exit != 0 {
			n++
		}
	}
	return n
}

func countGreen(as []runtimematrix.OperationStatus) int {
	n := 0
	for _, a := range as {
		if a.OraclePass && a.MutationPass {
			n++
		}
	}
	return n
}
