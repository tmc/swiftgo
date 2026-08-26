package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/tmc/swiftgo/internal/runtimematrix"
)

// runtimeMatrix records and checks the roadmap's K=2 runtime-matrix rows.
//
//	swiftgo runtime-matrix -record -out <file>   capture this host's row
//	swiftgo runtime-matrix -check -dir <dir>     validate the record directory
//
// The schema is the runner gate from docs/specs/s5-compatibility-handoff-2026-08-13.md:
// host identity, the exact command list with exit statuses, the S3 23-operation
// artifact, and the five physical counter observations attributed to an operator.
func runtimeMatrix(args []string) error {
	fs := flag.NewFlagSet("runtime-matrix", flag.ContinueOnError)
	record := fs.Bool("record", false, "capture this host's identity into a record skeleton")
	check := fs.Bool("check", false, "validate a records directory")
	out := fs.String("out", "", "output path for -record")
	dir := fs.String("dir", "docs/specs/runtime-matrix", "records directory for -check")
	if err := fs.Parse(args); err != nil {
		return err
	}
	switch {
	case *record:
		return runtimeMatrixRecord(*out)
	case *check:
		return runtimeMatrixCheck(*dir)
	default:
		return fmt.Errorf("runtime-matrix: choose -record or -check")
	}
}

// commandIdentity runs one identity probe. A missing tool is recorded as
// unavailable rather than skipped, so a row cannot silently omit its Swift
// runtime version.
func commandIdentity(name string, args ...string) string {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return "unavailable: " + err.Error()
	}
	return strings.TrimSpace(string(out))
}

func runtimeMatrixRecord(outPath string) error {
	if outPath == "" {
		return fmt.Errorf("runtime-matrix -record requires -out")
	}
	hardware := commandIdentity("sysctl", "-n", "hw.model")
	build := commandIdentity("sw_vers", "-buildVersion")
	r := runtimematrix.Record{
		Status:         runtimematrix.StatusSkeleton,
		ProductVersion: commandIdentity("sw_vers", "-productVersion"),
		Build:          build,
		Hardware:       hardware,
		SDK:            commandIdentity("xcrun", "--sdk", "macosx", "--show-sdk-path"),
		SwiftRuntime:   commandIdentity("xcrun", "swiftc", "--version"),
		GoVersion:      runtime.Version(),
	}
	data, err := json.MarshalIndent(&r, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(outPath, append(data, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: host identity captured (skeleton; commands, artifact and physical observations must be filled in by the runner)\n", outPath)
	return nil
}

func runtimeMatrixCheck(dir string) error {
	records, loadErr := runtimematrix.LoadDir(dir)
	k := 0
	if loadErr == nil {
		k = runtimematrix.DistinctRows(records)
	}
	var failures []error
	for _, r := range records {
		if err := r.Validate(); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", r.SourceFile, err))
			continue
		}
		fmt.Printf("%s: valid (%s %s on %s)\n", r.SourceFile, r.ProductVersion, r.Build, r.Hardware)
	}
	if loadErr != nil {
		failures = append(failures, loadErr)
	}
	if k >= 2 {
		if len(failures) == 0 {
			fmt.Printf("K=%d: runtime matrix satisfied\n", k)
			return nil
		}
		return fmt.Errorf("runtime matrix K=%d but %d record defect(s): %v", k, len(failures), failures)
	}
	// K<2 is the known external blocker: not a code failure, and not silent.
	//
	// The message names what is actually missing rather than always asking for
	// a host. K counts COMPLETE rows, so a directory can hold two distinct
	// hosts and still report K=0 -- which is what happened the day a second
	// arm64 macOS host arrived and the text still read "supply a second
	// distinct arm64 macOS host". A blocked gate that misnames its own blocker
	// sends the reader to buy hardware it already has.
	fmt.Println(blockedMessage(k, records))
	if len(failures) != 0 {
		return fmt.Errorf("runtime matrix blocked AND %d record defect(s): %v", len(failures), failures)
	}
	return nil
}

// blockedMessage explains a K<2 matrix in terms of what is actually missing.
//
// K counts COMPLETE rows, so a directory can hold two distinct hosts and still
// report K=0. On the day a second arm64 macOS host arrived, the old text still
// read "supply a second distinct arm64 macOS host" -- sending the reader to
// acquire hardware already sitting on the record. A blocked gate that misnames
// its own blocker is worse than one that says nothing, because it is followed.
func blockedMessage(k int, records []*runtimematrix.Record) string {
	skeletons := 0
	rows := make(map[string]bool)
	for _, r := range records {
		if r.Status == runtimematrix.StatusSkeleton {
			skeletons++
		}
		rows[r.RowKey()] = true
	}
	if len(rows) < 2 {
		return fmt.Sprintf("K=%d of 2: BLOCKED on external runner — %d distinct host(s) on record; "+
			"supply a second distinct arm64 macOS host per docs/specs/s5-compatibility-handoff-2026-08-13.md", k, len(rows))
	}
	return fmt.Sprintf("K=%d of 2: %d distinct hosts are on record but %d row(s) are skeletons. "+
		"The remaining gap is NOT hardware: each row needs its command set, its 23-operation artifact, "+
		"and five physical counter observations attributed to an operator at the machine.", k, len(rows), skeletons)
}
