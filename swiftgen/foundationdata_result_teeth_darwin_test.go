//go:build darwin && swiftgenmutation

package swiftgen

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

// dataResultGate is the hand-written half of the measurement, carried beside
// the generated package: the byte-level differential the generated rows
// cannot reach, and the two-directional ownership count. See its own
// comment for why it is not emitted.
//
//go:embed testdata/dataresult/zz_dataresult_test.go
var dataResultGate []byte

// dataRepresentationRow matches one generated differential row naming the
// count of URL.dataRepresentation. The field's alignment is gofmt's and
// varies with the literal around it -- the rows for this property are
// emitted both single-line and multi-line in the same file -- so the pattern
// does not depend on it.
var dataRepresentationRow = regexp.MustCompile(`Name:\s+"URL\.dataRepresentation\.count"`)

// dataRepresentationGetter is the symbol the whole measurement is about.
const dataRepresentationGetter = "$s10Foundation3URLV18dataRepresentationAA4DataVvg"

// dataResultCallerIR is the declaration swiftc emits for that getter when a
// Swift caller of its own calls it. Two integer results returned directly,
// one swiftself pointer, and no sret parameter: the getter does not write
// its answer through the indirect-result register, which is the convention
// every other owned-value property getter in this package uses. If a future
// SDK moves it to an sret, this line changes and the test says so before any
// register is misread.
const dataResultCallerIR = `declare swiftcc { i64, i64 } @"` + dataRepresentationGetter + `"(ptr noalias swiftself)`

// TestV1FoundationURLDataRepresentationDirectResult measures Foundation.Data
// answered by a Foundation.URL property.
//
// Data is frozen, so [Generator.ownedValueFor] refuses it by shape: a frozen
// type's layout is exported and its value does not travel through the
// indirect-result register. That refusal is right about the convention and
// wrong about the conclusion, which is what this test replaces with an
// observation. It asserts the compiler's own declaration of the getter,
// generates URL and Data into one package, and runs three differentials
// against a swiftc-compiled oracle: the generated rows compare the answer's
// count, the carried gate compares every byte through Data's subscript, and
// the ownership gate counts live malloc blocks in both directions.
//
// Then it perturbs the four things it claims to have measured -- the order of
// the two words, the convention itself, the number of result registers read,
// and the layout guard -- and requires each to fail. An arm that cannot fail
// is not a calibration, and three controls state what a failing child looks
// like when the harness rather than the binding is broken.
func TestV1FoundationURLDataRepresentationDirectResult(t *testing.T) {
	requireDataResultCallerIR(t)

	res, files := generateURLDataPackage(t)

	var url, data *ReceiverBinding
	for i := range res.Receivers {
		switch res.Receivers[i].TypeName {
		case "URL":
			url = &res.Receivers[i]
		case "Data":
			data = &res.Receivers[i]
		}
	}
	if url == nil || data == nil {
		t.Fatalf("generated %d receivers, want URL and Data", len(res.Receivers))
	}

	// The Data wrapper is what makes the answer readable, and the row
	// exists only because it carries a scalar property. Without it the
	// URL property is refused AND the generated row disappears, and a
	// suite that still passed would have compared nothing.
	if len(data.Properties) != 1 || data.Properties[0].Name != "count" {
		t.Fatalf("Data receiver properties %v, want exactly count", data.Properties)
	}
	if len(data.Subscripts) != 1 || data.Subscripts[0].GoName != "At" {
		t.Fatalf("Data receiver subscripts %v, want exactly At", data.Subscripts)
	}
	if data.directSelfWords != 2 {
		t.Fatalf("Data direct self words = %d, want 2; the answer's own words are what At and Count take as self", data.directSelfWords)
	}

	var rep *PropertyBinding
	for i := range url.Properties {
		if url.Properties[i].Name == "dataRepresentation" {
			rep = &url.Properties[i]
		}
	}
	if rep == nil {
		var refused string
		for _, r := range res.Refused {
			if r.Name == "dataRepresentation" {
				refused = r.Reason
			}
		}
		t.Fatalf("URL.dataRepresentation did not bind: %s", refused)
	}
	if rep.Type != "*Data" || rep.ValueResult != "Data" {
		t.Fatalf("dataRepresentation binds as %s/%s, want *Data/Data", rep.Type, rep.ValueResult)
	}
	if rep.Getter != dataRepresentationGetter {
		t.Fatalf("getter symbol %s, want %s", rep.Getter, dataRepresentationGetter)
	}
	// The plan is the admission stated as a calling convention: the
	// answer is two integer registers and not a buffer the callee writes
	// through, and the receiver's own storage is the self register.
	if rep.DirectResultWords != 2 {
		t.Fatalf("DirectResultWords = %d, want 2", rep.DirectResultWords)
	}
	plan := rep.GetterPlan
	if plan.IndirectResult {
		t.Fatal("getter plan carries IndirectResult, which is the convention this getter was measured NOT to use")
	}
	if plan.Self != swiftcall.SelfPointer {
		t.Fatalf("getter plan self = %v, want SelfPointer", plan.Self)
	}
	if plan.Result.Kind != swiftcall.ResultInt || plan.Result.Reg != 0 || plan.Result.Count != 2 {
		t.Fatalf("getter plan result = %+v, want two integer words from register 0", plan.Result)
	}

	gen := string(files["foundation.gen_test.go"])
	if gen == "" {
		t.Fatal("generated package has no differential file")
	}
	rows := len(dataRepresentationRow.FindAllString(gen, -1))
	if rows == 0 {
		t.Fatal("the differential has no URL.dataRepresentation.count row, so it compares nothing about this getter")
	}
	t.Logf("generated URL.dataRepresentation.count rows: %d", rows)
	if !strings.Contains(gen, ".dataRepresentation.count") {
		t.Fatal("no Swift expression reads dataRepresentation.count, so the oracle computes something else")
	}

	files["zz_dataresult_test.go"] = dataResultGate

	// The null control. Every test that must fail below passes here,
	// through the identical harness, so a red arm is the mutation and not
	// the harness.
	dir := writeDataResultPackage(t, files)
	for _, probe := range dataResultProbes {
		requireDataResultChild(t, dir, "null control", "PASS", probe)
	}

	// The calibration arms, one per thing this test claims to have
	// measured. They are written out one at a time rather than as a case
	// table because each breaks a different line and is screened by a
	// different probe; the shape follows
	// TestV1FoundationURLFailableTwoParameters.

	// Word order. The pair is read out of x0 and x1 in that order. Swap
	// them and the Data the wrapper is handed is not a Data: measured,
	// its count is 0 and its bytes are empty. Without this arm, a passing
	// differential is consistent with the pair never having been read in
	// the order claimed.
	swapped := mutateDataResultPackage(t, files,
		"= [2]uintptr{r.R1, r.R2}",
		"= [2]uintptr{r.R2, r.R1}")
	for _, probe := range dataResultProbes[:2] {
		requireDataResultChild(t, swapped, "words swapped", "SEMANTIC-FAIL", probe)
	}

	// Each word on its own. The swap above establishes the ORDER; these
	// two establish that both registers carry part of the answer, one at
	// a time, which an order-only arm cannot distinguish from a one-word
	// answer whose second register happens to be ignored.
	//
	// Note what is NOT calibrated here. Rewriting the plan's
	// "Count: 2" to "Count: 1" leaves every row passing, because
	// [swiftcall.Plan.Execute] returns R1 through R4 whatever the count
	// says: the count is what [swiftcall.Plan.Validate] checks, not what
	// decides which register the generated store reads. Measured, not
	// assumed -- that arm was written, run, and observed to PASS, so it
	// is not carried as evidence.
	noSecond := mutateDataResultPackage(t, files,
		"= [2]uintptr{r.R1, r.R2}",
		"= [2]uintptr{r.R1, 0}")
	for _, probe := range dataResultProbes[:2] {
		requireDataResultChild(t, noSecond, "second word dropped", "SEMANTIC-FAIL", probe)
	}
	noFirst := mutateDataResultPackage(t, files,
		"= [2]uintptr{r.R1, r.R2}",
		"= [2]uintptr{0, r.R2}")
	for _, probe := range dataResultProbes[:2] {
		requireDataResultChild(t, noFirst, "first word dropped", "SEMANTIC-FAIL", probe)
	}

	// The layout guard. It is the only thing standing between the plan's
	// word count and a store into storage the runtime sized differently,
	// so it is load-bearing and must be observable as such: defeat it and
	// the store goes out of bounds of nothing in particular, which the
	// differential reports rather than the guard.
	unguarded := mutateDataResultPackage(t, files,
		"layout.Size != 16 || layout.Alignment > 8 {\n\t\treturn nil, fmt.Errorf(\"foundation: URL.DataRepresentation",
		"layout.Size != 0 || layout.Alignment > 8 {\n\t\treturn nil, fmt.Errorf(\"foundation: URL.DataRepresentation")
	requireDataResultChild(t, unguarded, "layout guard defeated", "SEMANTIC-FAIL", dataResultProbes[0])

	// The convention itself, which is four edits rather than one: route
	// the call back through the indirect-result register the way every
	// resilient answer travels, and drop the word store and its
	// KeepAlive. This is the arm that refutes "the existing owned-value
	// path would have worked". Measured, the buffer stays zeroed, so the
	// answer is an empty Data AND the +1 answer the registers carried is
	// leaked -- which is why it is screened by the ownership gate too.
	conventional := clonePackageFiles(files)
	src := string(conventional["foundation.gen.go"])
	src = mutateFileOnce(t, src,
		"r, err := planURLDataRepresentationGetter.Execute(v.lib.symURLDataRepresentationGetter, uintptr(v.value.Pointer()), 0, nil)",
		"_, err = planURLDataRepresentationGetter.Execute(v.lib.symURLDataRepresentationGetter, uintptr(v.value.Pointer()), uintptr(result.Pointer()), nil)")
	src = mutateFileOnce(t, src, "\t*(*[2]uintptr)(result.Pointer()) = [2]uintptr{r.R1, r.R2}\n", "")
	src = mutateFileOnce(t, src, "\truntime.KeepAlive(result)\n", "")
	src = mutateFileOnce(t, src,
		"\tSelf:   swiftcall.SelfPointer,\n\tResult: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: 2},\n}\n\nvar planURLAbsoluteStringGetter",
		"\tSelf:           swiftcall.SelfPointer,\n\tIndirectResult: true,\n}\n\nvar planURLAbsoluteStringGetter")
	conventional["foundation.gen.go"] = []byte(src)
	convDir := writeDataResultPackage(t, conventional)
	for _, probe := range dataResultProbes {
		requireDataResultChild(t, convDir, "indirect-result convention", "SEMANTIC-FAIL", probe)
	}

	// Harness controls, so a red arm above cannot be a broken build or a
	// crash wearing evidence's clothes.
	invalid := clonePackageFiles(files)
	invalid["foundation.gen.go"] = append(invalid["foundation.gen.go"], "\nthis is not Go\n"...)
	requireDataResultChild(t, writeDataResultPackage(t, invalid), "invalid Go", "UNSCREENED", dataResultProbes[0])

	panicking := clonePackageFiles(files)
	panicking["foundation.gen.go"] = append(panicking["foundation.gen.go"], "\nfunc init() { panic(\"control\") }\n"...)
	requireDataResultChild(t, writeDataResultPackage(t, panicking), "panicking init", "UNSCREENED", dataResultProbes[0])
}

// mutateDataResultPackage writes a copy of the generated package with one
// rewrite applied to foundation.gen.go, and returns its directory.
func mutateDataResultPackage(t *testing.T, files map[string][]byte, old, new string) string {
	t.Helper()
	mutated := clonePackageFiles(files)
	mutated["foundation.gen.go"] = []byte(mutateFileOnce(t, string(mutated["foundation.gen.go"]), old, new))
	return writeDataResultPackage(t, mutated)
}

// requireDataResultChild runs one probe against one copy of the package and
// requires the classification the arm claims.
func requireDataResultChild(t *testing.T, dir, arm, want string, probe dataResultProbe) {
	t.Helper()
	out, outcome := runDataResultChild(t, dir, probe)
	if outcome != want {
		t.Errorf("%s: %s on %s, want %s\n%s", arm, outcome, probe.test, want, out)
		return
	}
	if want == "PASS" {
		t.Logf("%s: %s on %s\n%s", arm, outcome, probe.test, dataResultGrep(out, "work:", "live block delta", "dataRepresentation.count="))
		return
	}
	t.Logf("%s: %s on %s as required\n%s", arm, outcome, probe.test, dataResultGrep(out, probe.marker))
}

// A dataResultProbe is one differential of the generated package: the test
// to run, the log line that proves it did its work rather than returning
// early, and the substring a failure must carry for the failure to be a
// compared value rather than anything else.
type dataResultProbe struct {
	test string
	// work is a suffix of a line the test logs after its comparisons.
	// Empty for a probe that has none, which is TestDifferential: it
	// reports through swiftgen.Verify and logs nothing on success, so its
	// guard against comparing nothing is the parent's own count of the
	// generated rows.
	work string
	// marker is what a failure of THIS probe looks like. It names the
	// compared row rather than merely saying the test failed, so an arm
	// cannot be scored red by an unrelated assertion.
	marker string
}

// dataResultProbes are the three differentials, in the order a failure is
// most informative: the bytes first, because it is the only one that sees a
// wrong byte; then the count rows swiftgen emitted itself; then the
// two-directional ownership count.
var dataResultProbes = []dataResultProbe{
	{test: "TestDataRepresentationBytes", work: "comparisons=4", marker: "URL.dataRepresentation.bytes:"},
	{test: "TestDifferential", marker: "URL.dataRepresentation.count: Go ="},
	{test: "TestDataRepresentationOwnershipBalances", work: "iterations=256", marker: "moved the live block count"},
	// The non-empty gate states the number every row above rests on:
	// the answer's count equals the length of the URL's own
	// absoluteString, which is read independently and travels in the
	// String file rather than these two registers. Its marker is the
	// reporter's compared-value prefix rather than a named row, because
	// its two failures name different things -- a refused call and a
	// disagreeing count -- and a crash or a build failure is already
	// UNSCREENED before the marker is consulted.
	{test: "TestDataRepresentationNonEmpty", work: "DATA-RESULT-NONEMPTY work: compared=1", marker: "semantic mismatch:"},
}

// runDataResultChild runs one probe against the generated package in dir and
// classifies the outcome. The timeout is explicit because a parent's does
// not reach a child.
func runDataResultChild(t *testing.T, dir string, probe dataResultProbe) (string, string) {
	t.Helper()
	cmd := exec.Command("go", "test", "-json", "-count=1", "-run", "^"+probe.test+"$", "-timeout=900s", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	return string(out), dataResultOutcome(out, err, probe)
}

// dataResultOutcome classifies go test -json output for one probe.
//
// It is [mutationChildOutcome] with the mismatch marker named by the probe
// rather than fixed at "semantic mismatch:". TestDifferential reports
// through swiftgen.Verify straight onto its own *testing.T, so it carries no
// such prefix, and screening it on exit status alone would score a crash or
// a build failure as evidence. Naming the row instead is the stronger
// screen: a red arm has to have disagreed about the value this test is
// about.
//
// The named test must run exactly once and finish exactly once, because a
// -run that matches nothing exits 0 and prints PASS; and a probe that
// declares a work line must have logged it, because a test that returned
// before its comparisons also exits 0.
func dataResultOutcome(out []byte, err error, probe dataResultProbe) string {
	dec := json.NewDecoder(bytes.NewReader(out))
	runs, finishes := 0, 0
	result, packageResult := "", ""
	completed, mismatch := probe.work == "", false
	for {
		var event struct {
			Action, Test, Output string
		}
		if err := dec.Decode(&event); err != nil {
			if err != io.EOF {
				return "UNSCREENED"
			}
			break
		}
		for _, marker := range []string{"panic:", "fatal error:", "SIGSEGV", "SIGBUS", "SIGABRT", "test timed out", "[build failed]", "[setup failed]"} {
			if strings.Contains(event.Output, marker) {
				return "UNSCREENED"
			}
		}
		if event.Test == "" && (event.Action == "pass" || event.Action == "fail") {
			packageResult = event.Action
		}
		if event.Test != probe.test {
			continue
		}
		switch event.Action {
		case "run":
			runs++
		case "pass", "fail", "skip":
			finishes++
			result = event.Action
		case "output":
			completed = completed || strings.HasSuffix(strings.TrimSpace(event.Output), probe.work)
			mismatch = mismatch || strings.Contains(event.Output, probe.marker)
		}
	}
	if runs != 1 || finishes != 1 || !completed {
		return "UNSCREENED"
	}
	if err == nil && result == "pass" && packageResult == "pass" && !mismatch {
		return "PASS"
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 && result == "fail" && packageResult == "fail" && mismatch {
		return "SEMANTIC-FAIL"
	}
	return "UNSCREENED"
}

// dataResultGrep keeps the first few lines of child output that carry any of
// the given substrings, which is what makes a logged arm evidence rather
// than an exit status.
func dataResultGrep(out string, want ...string) string {
	var keep []string
	for _, line := range strings.Split(out, "\n") {
		for _, w := range want {
			if w != "" && strings.Contains(line, w) {
				keep = append(keep, strings.TrimSpace(line))
				break
			}
		}
		if len(keep) == 8 {
			break
		}
	}
	return strings.Join(keep, "\n")
}

// writeDataResultPackage writes one copy of the generated package into a
// throwaway directory under testdata, which is inside this module so the
// child go test resolves swiftgo from the same go.sum rather than from the
// network.
func writeDataResultPackage(t *testing.T, files map[string][]byte) string {
	t.Helper()
	dir := writeDataResultTempDir(t)
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func writeDataResultTempDir(t *testing.T) string {
	t.Helper()
	if err := os.MkdirAll("testdata", 0o755); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp("testdata", "dataresultgen")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// requireDataResultCallerIR asserts the compiler's own declaration of the
// getter. This is the same class of fact TestDirectReceiverInitializer reads
// for Data's own constructors: swiftc is asked what it emits for a caller,
// and the answer names the convention rather than describing it.
func requireDataResultCallerIR(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("xcrun"); err != nil {
		t.Skipf("xcrun not installed: %v", err)
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "caller.swift")
	const prog = "import Foundation\n\n@inline(never) public func rep(_ u: URL) -> Data { u.dataRepresentation }\n"
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	ll := filepath.Join(dir, "caller.ll")
	cmd := exec.Command("xcrun", "swiftc", "-Onone", "-emit-ir", src, "-o", ll)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("swiftc -emit-ir: %v\n%s", err, out)
	}
	ir, err := os.ReadFile(ll)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ir), dataResultCallerIR) {
		var got string
		for _, line := range strings.Split(string(ir), "\n") {
			if strings.Contains(line, dataRepresentationGetter) {
				got += line + "\n"
			}
		}
		t.Fatalf("caller IR does not declare\n\t%s\nit declares\n%s", dataResultCallerIR, got)
	}
	t.Logf("caller IR declares %s", dataResultCallerIR)
}

// generateURLDataPackage generates URL and Data into ONE package from the
// SDK's own Foundation interface: URL's initializer and the properties the
// V1 gate binds, plus dataRepresentation, plus every member written in
// Data's body. The two must be in one package because the answer is only
// readable through the Data wrapper, and because the generated differential
// row for the answer's count is built from that wrapper's own property.
func generateURLDataPackage(t *testing.T) (*Result, map[string][]byte) {
	t.Helper()
	path := foundationInterfacePath(t)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("no Foundation interface at %s: %v", path, err)
	}
	sum := sha256.Sum256(raw)
	t.Logf("interface %s sha256=%s", path, hex.EncodeToString(sum[:]))

	parsed, err := swiftinterface.ParseModuleFile(path, "Foundation")
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	all := parsed.Decls
	for i := range all {
		all[i].Module = "Foundation"
		swiftinterface.Classify(&all[i], 0)
	}

	var decls []swiftinterface.Decl
	sawInit, sawData, sawRep := false, false, false
	for i := range all {
		d := &all[i]
		if (d.Name == "URL" || d.Name == "Data") && d.Kind == swiftinterface.KindStruct {
			sawData = sawData || d.Name == "Data"
			decls = append(decls, *d)
			continue
		}
		if d.ParentType == "Data" {
			decls = append(decls, *d)
			continue
		}
		if d.ParentType != "URL" {
			continue
		}
		switch {
		case d.Kind == swiftinterface.KindInit && len(d.Params) == 1 && d.Params[0].Label == "fileURLWithPath":
			sawInit = true
			decls = append(decls, *d)
		case d.Kind == swiftinterface.KindVar && d.Name == "dataRepresentation":
			sawRep = true
			decls = append(decls, *d)
		case d.Kind == swiftinterface.KindVar && foundationURLProperties[d.Name]:
			decls = append(decls, *d)
		}
	}
	if !sawInit || !sawData || !sawRep {
		t.Fatalf("the Foundation interface this host ships is not the one this test was written against: init=%v Data=%v dataRepresentation=%v", sawInit, sawData, sawRep)
	}

	g := &Generator{
		Module:       "Foundation",
		Header:       testHeader("Foundation"),
		MinimumMacOS: "26.0",
		Library:      "/System/Library/Frameworks/Foundation.framework/Foundation",
		Decls:        decls,
		// Data's count getter and subscript are printed against
		// typealiases; without the table they do not select and the
		// Data wrapper carries no witness for the answer.
		Typealiases:          parsed.Typealiases,
		Protocols:            parsed.Protocols,
		Probe:                resolveAll,
		ConformingReceivers:  []string{"URL"},
		ReceiverInitializers: map[string][]string{"URL": {"fileURLWithPath"}},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	files := make(map[string][]byte, len(res.Files)+1)
	for name, content := range res.Files {
		files[name] = content
	}
	return res, files
}
