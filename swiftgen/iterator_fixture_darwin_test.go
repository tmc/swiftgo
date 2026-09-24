//go:build darwin && arm64

package swiftgen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftinterface"
)

// TestIteratorFixtureInterface keeps the generated-iterator fixture honest:
// its two concrete IteratorProtocol conformers must expose next and Element in
// the compiler-emitted interface. Later generated emission consumes this
// interface, never the handwritten runtime probe's private source.
func TestIteratorFixtureInterface(t *testing.T) {
	dir, err := fixturebuild.BuildAs("iteratorfixture", filepath.Join("testdata", "iteratorfixture.swift"))
	if err != nil {
		fixturebuild.SkipOrFail(t, "iterator fixture: %v", err)
		return
	}
	parsed, err := swiftinterface.ParseModuleFile(filepath.Join(dir, "iteratorfixture.swiftinterface"), "iteratorfixture")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"IntIterator": "Swift.Int?", "ItemIterator": "iteratorfixture.Item?"}
	seen := make(map[string]bool)
	for i := range parsed.Decls {
		d := &parsed.Decls[i]
		if d.Kind != swiftinterface.KindFunc || d.Name != "next" || d.ParentType == "" {
			continue
		}
		result, ok := want[d.ParentType]
		if !ok {
			continue
		}
		if !d.IsMutating || len(d.Results) != 1 || d.Results[0] != result {
			t.Errorf("%s.next = mutating=%t results=%v, want mutating %s", d.ParentType, d.IsMutating, d.Results, result)
		}
		seen[d.ParentType] = true
	}
	for name := range want {
		if !seen[name] {
			t.Errorf("compiler interface has no %s.next", name)
		}
	}
}

func TestGeneratedIteratorAdmission(t *testing.T) {
	dir, err := fixturebuild.BuildAs("iteratorfixture", filepath.Join("testdata", "iteratorfixture.swift"))
	if err != nil {
		fixturebuild.SkipOrFail(t, "iterator fixture: %v", err)
		return
	}
	parsed, err := swiftinterface.ParseModuleFile(filepath.Join(dir, "iteratorfixture.swiftinterface"), "iteratorfixture")
	if err != nil {
		t.Fatal(err)
	}
	for i := range parsed.Decls {
		parsed.Decls[i].Module = "iteratorfixture"
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	probe, err := ProbeImage(filepath.Join(dir, "libiteratorfixture.dylib"))
	if err != nil {
		t.Fatal(err)
	}
	g := Generator{
		Module: "iteratorfixture", Library: filepath.Join(dir, "libiteratorfixture.dylib"),
		Interface: filepath.Join(dir, "iteratorfixture.swiftinterface"), Header: parsed.Header, MinimumMacOS: "26.0", Decls: parsed.Decls,
		Typealiases: parsed.Typealiases, Probe: probe,
		IteratorTypes: []string{"IntIterator", "ItemIterator"},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Iterators) != 2 {
		t.Fatalf("iterators = %#v", res.Iterators)
	}
	for _, iterator := range res.Iterators {
		if iterator.Receiver == "RefusedIterator" {
			t.Fatal("unconfigured conforming iterator was emitted")
		}
	}
	// The refusal names the receiver pass's own clause. It used to be the
	// mutating-self verdict, which the pass binds past for a Void mutation
	// of a value-chain type, so it was the shape of the member rather than
	// the reason it was turned down. Predicted from source as "mutating
	// method of RefusedIterator; a mutation is bound only on a type whose
	// value chain is admitted" and measured otherwise: K2 admits the value
	// chain by shape, so the clause that fires is the Optional result.
	const wantNext = "mutating method that answers a value; only a Void mutation is measured"
	var nextReasons []string
	for _, refusal := range res.Refused {
		if strings.Contains(refusal.Identity, "RefusedIterator.next") {
			nextReasons = append(nextReasons, refusal.Reason)
		}
	}
	if len(nextReasons) != 1 || nextReasons[0] != wantNext {
		t.Fatalf("unconfigured iterator next refused as %q, want exactly [%q]", nextReasons, wantNext)
	}
	src := string(res.Files["iteratorfixture.gen.go"])
	for _, want := range []string{"func (v *IntIterator) Iterator()", "func (r *IntIteratorNextResult) Int()", "func (r *ItemIteratorNextResult) Item()"} {
		if !strings.Contains(src, want) {
			t.Errorf("generated source missing %q", want)
		}
	}
	files := make(map[string][]byte)
	for name, data := range res.Files {
		if !strings.HasSuffix(name, "_test.go") {
			files[name] = data
		}
	}
	files["iterator_consumer_test.go"] = []byte(iteratorConsumer)
	runIteratorConsumer(t, files, "fixed", iteratorExpectation{pass: true, semantic: true, ownerBeforeRepair: true})
	noOp := cloneIteratorFiles(files)
	noOp["iteratorfixture.gen.go"] = []byte(replaceIteratorOnce(t, string(noOp["iteratorfixture.gen.go"]), "func (r *IntIteratorNextResult) Int()", "// no-op control\nfunc (r *IntIteratorNextResult) Int()"))
	runIteratorConsumer(t, noOp, "no-op", iteratorExpectation{pass: true, semantic: true, ownerBeforeRepair: true})
	semantic := cloneIteratorFiles(files)
	semantic["iteratorfixture.gen.go"] = []byte(replaceIteratorOnce(t, string(semantic["iteratorfixture.gen.go"]), "n := int(*(*uintptr)(v.Pointer()))", "n := int(*(*uintptr)(v.Pointer())) + 1"))
	runIteratorConsumer(t, semantic, "semantic alternate", iteratorExpectation{semantic: false, ownerBeforeRepair: true})
	omitDestroy := cloneIteratorFiles(files)
	omitDestroy["iteratorfixture.gen.go"] = []byte(replaceIteratorOnce(t, string(omitDestroy["iteratorfixture.gen.go"]), "func (r *ItemIteratorNextResult) Close() error {\n\tif r == nil || r.value == nil {\n\t\treturn nil\n\t}\n\terr := r.value.Destroy()", "func (r *ItemIteratorNextResult) Close() error {\n\tif r == nil || r.value == nil {\n\t\treturn nil\n\t}\n\tretainedIteratorValues = append(retainedIteratorValues, r.value)\n\tvar err error"))
	runIteratorConsumer(t, omitDestroy, "omitted result destruction", iteratorExpectation{semantic: true, ownerBeforeRepair: false})
	man, err := g.Manifest(res)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(man.IteratorTypes, ",") != "IntIterator,ItemIterator" {
		t.Fatalf("manifest iterators = %v", man.IteratorTypes)
	}
	replay := t.TempDir()
	args := append([]string{"run", "../cmd/swiftgo"}, genArgs(man, man.Interface, replay)...)
	cmd := exec.Command("go", args...)
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("replay generated iterator: %v\n%s", err, output)
	}
	replayed, err := ReadManifest(replay)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(replayed.IteratorTypes, ",") != strings.Join(man.IteratorTypes, ",") {
		t.Fatalf("replayed iterators = %v, want %v", replayed.IteratorTypes, man.IteratorTypes)
	}
	replayFiles := make(map[string][]byte)
	for _, owned := range replayed.Files {
		if !strings.HasSuffix(owned.Name, ".go") || strings.HasSuffix(owned.Name, "_test.go") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(replay, owned.Name))
		if err != nil {
			t.Fatal(err)
		}
		replayFiles[owned.Name] = data
	}
	replayFiles["iterator_consumer_test.go"] = []byte(iteratorConsumer)
	runIteratorConsumer(t, replayFiles, "replay", iteratorExpectation{pass: true, semantic: true, ownerBeforeRepair: true})
}

func TestIteratorAdmissionRequiresExactNextShape(t *testing.T) {
	g := iteratorFixtureGenerator(t)
	for _, tt := range []struct {
		name   string
		change func(*swiftinterface.Decl)
	}{
		{"parameter", func(d *swiftinterface.Decl) { d.Params = []swiftinterface.Param{{Type: "Swift.Int"}} }},
		{"static", func(d *swiftinterface.Decl) { d.IsStatic = true }},
		{"async", func(d *swiftinterface.Decl) { d.IsAsync = true }},
		{"throws", func(d *swiftinterface.Decl) { d.IsThrows = true }},
		{"generic parent", func(d *swiftinterface.Decl) { d.ParentGeneric = true }},
		{"generic method", func(d *swiftinterface.Decl) { d.GenericParams = []swiftinterface.GenericParam{{Name: "T"}} }},
		{"unread generic method", func(d *swiftinterface.Decl) { d.GenericParamsUnread = true }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			bad := g
			bad.Decls = append([]swiftinterface.Decl(nil), g.Decls...)
			for i := range bad.Decls {
				d := &bad.Decls[i]
				if d.ParentType == "IntIterator" && d.Name == "next" {
					tt.change(d)
				}
			}
			if _, err := bad.Generate(); err == nil || !strings.Contains(err.Error(), "want one mutating next") {
				t.Fatalf("Generate error = %v", err)
			}
		})
	}
}

func iteratorFixtureGenerator(t *testing.T) Generator {
	t.Helper()
	dir, err := fixturebuild.BuildAs("iteratorfixture", filepath.Join("testdata", "iteratorfixture.swift"))
	if err != nil {
		fixturebuild.SkipOrFail(t, "iterator fixture: %v", err)
	}
	parsed, err := swiftinterface.ParseModuleFile(filepath.Join(dir, "iteratorfixture.swiftinterface"), "iteratorfixture")
	if err != nil {
		t.Fatal(err)
	}
	for i := range parsed.Decls {
		parsed.Decls[i].Module = "iteratorfixture"
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	probe, err := ProbeImage(filepath.Join(dir, "libiteratorfixture.dylib"))
	if err != nil {
		t.Fatal(err)
	}
	return Generator{
		Module: "iteratorfixture", Library: filepath.Join(dir, "libiteratorfixture.dylib"),
		Interface: filepath.Join(dir, "iteratorfixture.swiftinterface"), Header: parsed.Header, MinimumMacOS: "26.0", Decls: parsed.Decls,
		Typealiases: parsed.Typealiases, Probe: probe, IteratorTypes: []string{"IntIterator", "ItemIterator"},
	}
}

func cloneIteratorFiles(in map[string][]byte) map[string][]byte {
	out := make(map[string][]byte, len(in))
	for name, data := range in {
		out[name] = append([]byte(nil), data...)
	}
	return out
}

func replaceIteratorOnce(t *testing.T, src, old, new string) string {
	t.Helper()
	if strings.Count(src, old) != 1 {
		t.Fatalf("mutation needle %q count = %d", old, strings.Count(src, old))
	}
	return strings.Replace(src, old, new, 1)
}

type iteratorExpectation struct {
	pass              bool
	semantic          bool
	ownerBeforeRepair bool
}

type iteratorReceipt struct {
	Setup             bool `json:"setup"`
	Work              bool `json:"work"`
	ResultAfterClose  bool `json:"result_after_close"`
	CursorRejected    bool `json:"cursor_rejected"`
	ItemAfterClose    bool `json:"item_after_close"`
	Semantic          bool `json:"semantic"`
	OwnerBeforeRepair bool `json:"owner_before_repair"`
	OwnerRepaired     bool `json:"owner_repaired"`
	Cleanup           bool `json:"cleanup"`
	HandleClosed      bool `json:"handle_closed"`
}

type iteratorOutcome struct {
	ran, passed, failed, skipped int
	receipt                      iteratorReceipt
	haveReceipt                  bool
}

func parseIteratorOutcome(output []byte) (iteratorOutcome, error) {
	var outcome iteratorOutcome
	dec := json.NewDecoder(bytes.NewReader(output))
	for {
		var event struct{ Action, Test, Output string }
		if err := dec.Decode(&event); err == io.EOF {
			return outcome, nil
		} else if err != nil {
			return iteratorOutcome{}, fmt.Errorf("decode JSON: %w", err)
		}
		if event.Test == "TestGeneratedIterator" {
			switch event.Action {
			case "run":
				outcome.ran++
			case "pass":
				outcome.passed++
			case "fail":
				outcome.failed++
			case "skip":
				outcome.skipped++
			}
		}
		if text, ok := strings.CutPrefix(strings.TrimSpace(event.Output), "ITERATOR_RECEIPT "); ok {
			if event.Test != "TestGeneratedIterator" {
				return iteratorOutcome{}, fmt.Errorf("receipt came from %q", event.Test)
			}
			if outcome.haveReceipt {
				return iteratorOutcome{}, fmt.Errorf("duplicate receipt")
			}
			if err := json.Unmarshal([]byte(text), &outcome.receipt); err != nil {
				return iteratorOutcome{}, fmt.Errorf("decode receipt: %w", err)
			}
			outcome.haveReceipt = true
		}
		if strings.Contains(event.Output, "panic:") || strings.Contains(event.Output, "fatal error:") || strings.Contains(event.Output, "SIGSEGV") {
			return iteratorOutcome{}, fmt.Errorf("UNSCREENED child output: %q", event.Output)
		}
	}
}

func runIteratorConsumer(t *testing.T, files map[string][]byte, arm string, want iteratorExpectation) {
	t.Helper()
	out := writeIteratorGeneratedPackage(t, files)
	cmd := exec.Command("go", "test", "-json", "-mod=mod", "-count=1", "-run", "^TestGeneratedIterator$", "-timeout=30s", ".")
	cmd.Dir = out
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	output, err := cmd.CombinedOutput()
	t.Logf("generated iterator %s: %v\n%s", arm, err, output)
	outcome, parseErr := parseIteratorOutcome(output)
	if parseErr != nil {
		t.Fatalf("iterator %s is UNSCREENED: %v\n%s", arm, parseErr, output)
	}
	if outcome.ran != 1 || outcome.skipped != 0 || !outcome.haveReceipt {
		t.Fatalf("iterator %s is UNSCREENED: ran=%d skipped=%d receipt=%t\n%s", arm, outcome.ran, outcome.skipped, outcome.haveReceipt, output)
	}
	receipt := outcome.receipt
	if !receipt.Setup || !receipt.Work || !receipt.ResultAfterClose || !receipt.CursorRejected || !receipt.ItemAfterClose || !receipt.OwnerRepaired || !receipt.Cleanup || !receipt.HandleClosed {
		t.Fatalf("iterator %s did not finish work and cleanup: %#v\n%s", arm, receipt, output)
	}
	if receipt.Semantic != want.semantic || receipt.OwnerBeforeRepair != want.ownerBeforeRepair {
		t.Fatalf("iterator %s receipt mismatch: %#v\n%s", arm, receipt, output)
	}
	if want.pass {
		if err != nil || outcome.passed != 1 || outcome.failed != 0 {
			t.Fatalf("iterator %s did not pass: err=%v passed=%d failed=%d\n%s", arm, err, outcome.passed, outcome.failed, output)
		}
		return
	}
	if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 || outcome.passed != 0 || outcome.failed != 1 {
		t.Fatalf("iterator %s did not fail its ordinary assertion: err=%v passed=%d failed=%d\n%s", arm, err, outcome.passed, outcome.failed, output)
	}
}

func TestIteratorOutcomeRejectsPanic(t *testing.T) {
	for _, tt := range []struct {
		name   string
		output string
		want   string
	}{
		{"panic", "{\"Action\":\"run\",\"Test\":\"TestGeneratedIterator\"}\n{\"Action\":\"output\",\"Test\":\"TestGeneratedIterator\",\"Output\":\"panic: bad call\\n\"}\n", "UNSCREENED"},
		{"duplicate receipt", "{\"Action\":\"output\",\"Test\":\"TestGeneratedIterator\",\"Output\":\"ITERATOR_RECEIPT {}\\n\"}\n{\"Action\":\"output\",\"Test\":\"TestGeneratedIterator\",\"Output\":\"ITERATOR_RECEIPT {}\\n\"}\n", "duplicate"},
		{"wrong test receipt", "{\"Action\":\"output\",\"Test\":\"TestOther\",\"Output\":\"ITERATOR_RECEIPT {}\\n\"}\n", "TestOther"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := parseIteratorOutcome([]byte(tt.output)); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("parseIteratorOutcome error = %v", err)
			}
		})
	}
}

func writeIteratorGeneratedPackage(t *testing.T, files map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	mod := "module github.com/tmc/swiftgo/iteratorconsumer\n\ngo 1.25\n\nrequire github.com/tmc/swiftgo v0.0.0\n\nreplace github.com/tmc/swiftgo => " + root + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		if filepath.Ext(name) != ".go" {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const iteratorConsumer = `package iteratorfixture

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

var retainedIteratorValues []*swiftruntime.ManagedValue

type iteratorReceipt struct {
	Setup bool ` + "`json:\"setup\"`" + `
	Work bool ` + "`json:\"work\"`" + `
	ResultAfterClose bool ` + "`json:\"result_after_close\"`" + `
	CursorRejected bool ` + "`json:\"cursor_rejected\"`" + `
	ItemAfterClose bool ` + "`json:\"item_after_close\"`" + `
	Semantic bool ` + "`json:\"semantic\"`" + `
	OwnerBeforeRepair bool ` + "`json:\"owner_before_repair\"`" + `
	OwnerRepaired bool ` + "`json:\"owner_repaired\"`" + `
	Cleanup bool ` + "`json:\"cleanup\"`" + `
	HandleClosed bool ` + "`json:\"handle_closed\"`" + `
}

func TestGeneratedIterator(t *testing.T) {
	var receipt iteratorReceipt
	defer func() { b, _ := json.Marshal(receipt); fmt.Printf("ITERATOR_RECEIPT %s\n", b) }()
	lib, err := Open(libraryPath)
	if err != nil { t.Fatal(err) }
	receipt.Setup = true
	ints, err := lib.NewIntIterator(false)
	if err != nil { t.Fatal(err) }
	cursor, err := ints.Iterator()
	if err != nil { t.Fatal(err) }
	var got []int
	for {
		result, err := cursor.Next()
		if err != nil { t.Fatal(err) }
		present, err := result.Present()
		if err != nil { t.Fatal(err) }
		if !present { if err := result.Close(); err != nil { t.Fatal(err) }; break }
		n, err := result.Int()
		if err != nil { t.Fatal(err) }
		got = append(got, n)
		if err := result.Close(); err != nil { t.Fatal(err) }
	}
	intsOK := len(got) == 2 && got[0] == -21 && got[1] == 34
	for range 2 {
		result, err := cursor.Next()
		if err != nil { t.Fatal(err) }
		present, err := result.Present()
		if err := result.Close(); err != nil { t.Fatal(err) }
		if present { t.Fatal("iterator resumed after exhaustion") }
	}
	if err := ints.Close(); err != nil { t.Fatal(err) }
	empty, err := lib.NewIntIterator(true)
	if err != nil { t.Fatal(err) }
	emptyCursor, err := empty.Iterator()
	if err != nil { t.Fatal(err) }
	emptyResult, err := emptyCursor.Next()
	if err != nil { t.Fatal(err) }
	emptyPresent, err := emptyResult.Present()
	if err != nil { t.Fatal(err) }
	if err := emptyResult.Close(); err != nil { t.Fatal(err) }
	if err := empty.Close(); err != nil { t.Fatal(err) }
	if emptyPresent { t.Error("empty iterator yielded a value") }
	receipt.Work = true

	before, err := lib.ItemDestroyed()
	if err != nil { t.Fatal(err) }
	items, err := lib.NewItemIterator(false)
	if err != nil { t.Fatal(err) }
	itemCursor, err := items.Iterator()
	if err != nil { t.Fatal(err) }
	result, err := itemCursor.Next()
	if err != nil { t.Fatal(err) }
	if err := items.Close(); err != nil { t.Fatal(err) }
	present, err := result.Present()
	if err != nil { t.Fatal(err) }
	if !present { t.Fatal("result became empty after iterator close") }
	receipt.ResultAfterClose = true
	if _, err := itemCursor.Next(); !errors.Is(err, swiftcall.ErrClosed) { t.Fatalf("Next after iterator close = %v", err) }
	receipt.CursorRejected = true
	item, err := result.Item()
	if err != nil { t.Fatal(err) }
	if err := result.Close(); err != nil { t.Fatal(err) }
	code, err := item.Code()
	if err != nil { t.Fatal(err) }
	if code != -21 { t.Fatalf("item after iterator close = %d", code) }
	receipt.ItemAfterClose = true
	middle, err := lib.ItemDestroyed()
	if err != nil { t.Fatal(err) }
	if middle != before+1 { t.Fatalf("destroyed after iterator close = %d, want %d", middle, before+1) }
	if err := item.Close(); err != nil { t.Fatal(err) }
	after, err := lib.ItemDestroyed()
	if err != nil { t.Fatal(err) }
	receipt.OwnerBeforeRepair = after == before+2
	if !receipt.OwnerBeforeRepair { t.Errorf("destroyed after item close = %d, want %d", after, before+2) }
	for _, value := range retainedIteratorValues {
		if err := value.Destroy(); err != nil { t.Errorf("repair retained result: %v", err) }
	}
	retainedIteratorValues = nil
	repaired, err := lib.ItemDestroyed()
	if err != nil { t.Fatal(err) }
	receipt.OwnerRepaired = repaired == before+2
	if !receipt.OwnerRepaired { t.Errorf("destroyed after repair = %d, want %d", repaired, before+2) }
	receipt.Semantic = intsOK
	if !receipt.Semantic { t.Errorf("IntIterator values = %v", got) }
	receipt.Cleanup = true
	if err := lib.Close(); err != nil { t.Fatal(err) }
	receipt.HandleClosed = true
}
`
