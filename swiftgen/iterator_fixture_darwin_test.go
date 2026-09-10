//go:build darwin && arm64

package swiftgen

import (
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
	refused := false
	for _, refusal := range res.Refused {
		if strings.Contains(refusal.Identity, "RefusedIterator.next") && strings.Contains(refusal.Reason, "mutating-self") {
			refused = true
		}
	}
	if !refused {
		t.Fatal("unconfigured iterator next was not refused as mutating self")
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
	files["iteratorfixture.gen.go"] = append(files["iteratorfixture.gen.go"], "\nvar retainedIteratorValues []*swiftruntime.ManagedValue\n"...)
	files["iterator_consumer_test.go"] = []byte(iteratorConsumer)
	runIteratorConsumer(t, files, "fixed", true)
	noOp := cloneIteratorFiles(files)
	noOp["iteratorfixture.gen.go"] = []byte(replaceIteratorOnce(t, string(noOp["iteratorfixture.gen.go"]), "func (r *IntIteratorNextResult) Int()", "// no-op control\nfunc (r *IntIteratorNextResult) Int()"))
	runIteratorConsumer(t, noOp, "no-op", true)
	semantic := cloneIteratorFiles(files)
	semantic["iteratorfixture.gen.go"] = []byte(replaceIteratorOnce(t, string(semantic["iteratorfixture.gen.go"]), "n := int(*(*uintptr)(v.Pointer()))", "n := int(*(*uintptr)(v.Pointer())) + 1"))
	runIteratorConsumer(t, semantic, "semantic alternate", false)
	omitDestroy := cloneIteratorFiles(files)
	omitDestroy["iteratorfixture.gen.go"] = []byte(replaceIteratorOnce(t, string(omitDestroy["iteratorfixture.gen.go"]), "func (r *ItemIteratorNextResult) Close() error {\n\tif r == nil || r.value == nil {\n\t\treturn nil\n\t}\n\terr := r.value.Destroy()", "func (r *ItemIteratorNextResult) Close() error {\n\tif r == nil || r.value == nil {\n\t\treturn nil\n\t}\n\tretainedIteratorValues = append(retainedIteratorValues, r.value)\n\tvar err error"))
	runIteratorConsumer(t, omitDestroy, "omitted result destruction", false)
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

func runIteratorConsumer(t *testing.T, files map[string][]byte, arm string, wantPass bool) {
	t.Helper()
	out := writeIteratorGeneratedPackage(t, files)
	cmd := exec.Command("go", "test", "-mod=mod", "-count=1", "-run", "^TestGeneratedIterator$", "-timeout=30s", ".")
	cmd.Dir = out
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	output, err := cmd.CombinedOutput()
	t.Logf("generated iterator %s: %v\n%s", arm, err, output)
	if wantPass {
		if err != nil {
			t.Fatalf("generated iterator %s: %v\n%s", arm, err, output)
		}
		return
	}
	if err == nil || !strings.Contains(string(output), "--- FAIL: TestGeneratedIterator") {
		t.Fatalf("generated iterator %s did not fail its assertion: %v\n%s", arm, err, output)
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

import "testing"

func TestGeneratedIterator(t *testing.T) {
	lib, err := Open(libraryPath)
	if err != nil { t.Fatal(err) }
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

	before, err := lib.ItemDestroyed()
	if err != nil { t.Fatal(err) }
	defer func() {
		for _, value := range retainedIteratorValues {
			if err := value.Destroy(); err != nil { t.Errorf("repair retained result: %v", err) }
		}
		retainedIteratorValues = nil
		repaired, err := lib.ItemDestroyed()
		if err != nil { t.Errorf("destroyed after repair: %v", err); return }
		if repaired != before+2 { t.Errorf("destroyed after repair = %d, want %d", repaired, before+2) }
	}()
	items, err := lib.NewItemIterator(false)
	if err != nil { t.Fatal(err) }
	itemCursor, err := items.Iterator()
	if err != nil { t.Fatal(err) }
	result, err := itemCursor.Next()
	if err != nil { t.Fatal(err) }
	item, err := result.Item()
	if err != nil { t.Fatal(err) }
	if err := result.Close(); err != nil { t.Fatal(err) }
	if err := items.Close(); err != nil { t.Fatal(err) }
	code, err := item.Code()
	if err != nil { t.Fatal(err) }
	if code != -21 { t.Fatalf("item after iterator close = %d", code) }
	middle, err := lib.ItemDestroyed()
	if err != nil { t.Fatal(err) }
	if middle != before+1 { t.Fatalf("destroyed after iterator close = %d, want %d", middle, before+1) }
	if err := item.Close(); err != nil { t.Fatal(err) }
	after, err := lib.ItemDestroyed()
	if err != nil { t.Fatal(err) }
	if after != before+2 { t.Errorf("destroyed after item close = %d, want %d", after, before+2) }
	if !intsOK { t.Errorf("IntIterator values = %v", got) }
}
`
