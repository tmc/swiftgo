//go:build darwin && swiftgenmutation

package swiftgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

// TestFoundationURLInOutSelfWriteBack measures the one claim a mutating
// binding rests on and which nothing in this repository had observed: that
// what the callee writes through the inout self register lands in the storage
// Go keeps, and that a later read through Go sees it.
//
// Foundation.URL.removeAllCachedResourceValues() has been generated and called
// since the value chain admitted the shape. The evidence beside it,
// example/localefacts/internal/foundation/removeall_cached_resource_values_darwin_test.go,
// records only that the call returns, guards a closed receiver and balances
// over 256 cycles, and says in its own words that "the method's effect is not
// observable through the present Go resource-key/value surface". That is the
// shape of a binding that would look identical if the call were deleted.
//
// It is observable, and through the surface that is already bound. A URL
// caches the resource values read through it, so resourceValues(forKeys:)
// answers from the cache rather than from the filesystem once it has been
// asked. Measured against the shipped Foundation with swiftc, on a file grown
// from 10 bytes to 5000 between two reads of the SAME URL value:
//
//	r1(10 bytes on disk)      = 10
//	r2(5000 on disk, same u)  = 10
//	r3(after removeCached)    = 5000
//
// The middle row is what makes the third one evidence. Without it, a fresh
// read answering 5000 would say nothing, because an unmutated URL would answer
// 5000 too. With it, the reader is pinned to a cache that holds a value the
// filesystem no longer has, and the only thing that can move it is a write
// through self.
//
// So the three rows this gate compares are 10, 10, 5000, and the assertions
// are counted into a COUNT line a skipped or unbuilt child cannot print.
//
// The two mutation arms below are what separate this from the test it
// replaces. Arm "omit-call" deletes the call and keeps everything else: the
// wrapper still returns nil, the receiver guard still runs, the 256-cycle
// balance still balances, and the third row stays 10. Arm "foreign-self"
// keeps the call and changes only the self word, to the storage of a
// different live URL — the callee runs, writes through a real address, and
// the third row stays 10 again, because the buffer it wrote is not the one
// Go reads. The first arm says the gate can see a no-op. The second says the
// gate is about WHICH storage self names, which is the part the refusal
// string in swiftinterface.Classify calls unmeasured.
func TestFoundationURLInOutSelfWriteBack(t *testing.T) {
	parsed, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	var decls []swiftinterface.Decl
	for _, d := range parsed.Decls {
		d.Module = "Foundation"
		swiftinterface.Classify(&d, 0)
		switch {
		case d.Kind == swiftinterface.KindStruct && (d.Name == "URL" || d.Name == "URLResourceValues"):
		case d.ParentType == "URL" && d.Kind == swiftinterface.KindInit && len(d.Params) == 1 && d.Params[0].Label == "fileURLWithPath":
		case d.ParentType == "URL" && d.Kind == swiftinterface.KindFunc && !d.IsStatic && (d.Name == "resourceValues" || d.Name == "removeAllCachedResourceValues"):
		case d.ParentType == "URLResourceValues" && (d.Kind == swiftinterface.KindInit && len(d.Params) == 0 || d.Name == "fileSize"):
		default:
			continue
		}
		decls = append(decls, d)
	}
	g := &Generator{
		Module: "Foundation", Header: testHeader("Foundation"), MinimumMacOS: "26.0",
		Library:              "/System/Library/Frameworks/Foundation.framework/Foundation",
		Decls:                decls,
		Probe:                resolveAll,
		ConformingReceivers:  []string{"URL", "URLResourceValues"},
		ReceiverInitializers: map[string][]string{"URL": {"fileURLWithPath"}},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}

	// The plan is asserted before anything runs. A mutating method's whole
	// answer is what it wrote through self, so a plan that does not carry
	// the receiver by address is not the call this gate is about.
	const wantSymbol = "$s10Foundation3URLV29removeAllCachedResourceValuesyyF"
	var found *MethodBinding
	for i := range res.Receivers {
		for j := range res.Receivers[i].Methods {
			if m := &res.Receivers[i].Methods[j]; m.SwiftName == "removeAllCachedResourceValues" {
				found = m
			}
		}
	}
	if found == nil {
		t.Fatalf("removeAllCachedResourceValues was not bound; refused=%+v", res.Refused)
	}
	if found.Symbol != wantSymbol {
		t.Fatalf("symbol %s, want %s", found.Symbol, wantSymbol)
	}
	if !found.Mutating || found.Throws || found.Result != "" || len(found.Params) != 0 {
		t.Fatalf("binding %+v, want a mutating non-throwing Void method with no parameters", *found)
	}
	if found.Plan.Self != swiftcall.SelfPointer || len(found.Plan.Args) != 0 || found.Plan.Throws || found.Plan.IndirectResult {
		t.Fatalf("plan %+v, want self by pointer, no arguments, no error register and no indirect result", found.Plan)
	}
	t.Logf("plan: symbol=%s self=%v args=%d", found.Plan.Symbol, found.Plan.Self, len(found.Plan.Args))

	run := func(files map[string][]byte) (string, error) {
		dir := writeTempDir(t, "inoutselfgen")
		for name, content := range files {
			if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		cmd := namedGoTestCommand(dir, "TestInOutSelfWriteBack")
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
		out, err := runNamedGoTest(cmd, "TestInOutSelfWriteBack")
		return string(out), err
	}

	files := map[string][]byte{}
	for name, content := range res.Files {
		files[name] = content
	}
	files["zz_inoutself_test.go"] = []byte(inOutSelfWriteBackGate)
	// The unmutated run is this suite's null control: it proves a passing
	// run of TestInOutSelfWriteBack was reachable before either arm below
	// is read as evidence. Without it an arm that goes red because the
	// package stopped building would score as a caught mutant.
	out, err := run(files)
	t.Log(out)
	if err != nil {
		t.Fatalf("unmutated write-back gate (the null control): %v", err)
	}
	// The sentinel carries the count of assertions that were reached. A
	// skip, a build failure or a child that never ran cannot print it.
	const sentinel = "COUNT inout-self-writeback observables=3"
	if !strings.Contains(out, sentinel) {
		t.Fatalf("child ran and passed but printed no %q line, so nothing counted the observables", sentinel)
	}

	// The one line that carries the call, and the one word in it that says
	// whose storage the callee writes through.
	const call = "planURLRemoveAllCachedResourceValues.Execute(v.lib.symURLRemoveAllCachedResourceValues, uintptr(v.value.Pointer()), 0, args)"
	for _, arm := range []struct{ name, gate, from, to, want string }{
		// The replacement still consumes args, so what the arm deletes
		// is the CALL and not an unused variable: a mutant that does
		// not compile scores nothing.
		{name: "the mutating call never made", gate: "TestInOutSelfWriteBack",
			from: call, to: "swiftcall.Result{}, func([]swiftcall.Arg) error { return nil }(args)",
			want: "cache was not flushed"},
		{name: "inout self pointed at another live value's storage", gate: "TestInOutSelfWriteBack",
			from: "uintptr(v.value.Pointer()), 0, args)\n\truntime.KeepAlive(v)\n\treturn err\n}\n\n// ResourceValues",
			to:   "inOutSelfForeignStorage, 0, args)\n\truntime.KeepAlive(v)\n\treturn err\n}\n\n// ResourceValues",
			want: "cache was not flushed"},
	} {
		t.Run(strings.ReplaceAll(arm.name, " ", "-"), func(t *testing.T) {
			mutated := map[string][]byte{}
			for name, content := range files {
				mutated[name] = append([]byte(nil), content...)
			}
			source := string(mutated["foundation.gen.go"])
			if n := strings.Count(source, arm.from); n != 1 {
				t.Fatalf("mutation sites=%d, want exactly 1; the anchor no longer names one call", n)
			}
			mutated["foundation.gen.go"] = []byte(strings.Replace(source, arm.from, arm.to, 1))
			out, err := run(mutated)
			t.Log(out)
			if err == nil {
				t.Fatal("the mutated binding passed the gate, so the gate does not test write-back")
			}
			if !strings.Contains(out, arm.want) {
				t.Fatalf("mutant failed for the wrong reason: want %q in the output", arm.want)
			}
		})
	}
}

// inOutSelfWriteBackGate is carried beside the generated package rather than
// emitted with it: what it measures is a property of Foundation.URL's resource
// cache, and swiftgen cannot know it for an arbitrary receiver.
const inOutSelfWriteBackGate = `package foundation

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/tmc/swiftgo/swiftgen"
	"github.com/tmc/swiftgo/swifthashed"
)

// inOutSelfForeignStorage is the self word the foreign-self mutation arm
// substitutes into RemoveAllCachedResourceValues. It holds the storage of a
// different live URL, so that arm's callee writes through a real address that
// is not the receiver's and the arm cannot pass by trapping. Nothing reads it
// in an unmutated build.
var inOutSelfForeignStorage uintptr

func TestInOutSelfWriteBack(t *testing.T) {
	requireImage(t)
	dir, err := os.MkdirTemp(os.Getenv("TMPDIR"), "inout-self-writeback-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(file, make([]byte, 10), 0o600); err != nil {
		t.Fatal(err)
	}
	u, err := lib.NewURL(file)
	if err != nil {
		t.Fatal(err)
	}
	defer u.Close()
	other, err := lib.NewURL(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	inOutSelfForeignStorage = uintptr(other.value.Pointer())

	size := func(tag string) int {
		v, err := u.ResourceValues([]string{"NSURLFileSizeKey"})
		if err != nil {
			t.Fatalf("%s: resourceValues: %v", tag, err)
		}
		defer v.Close()
		got, err := v.FileSize()
		if err != nil || !got.Some {
			t.Fatalf("%s: fileSize = %v, %v; want a some witness", tag, got, err)
		}
		return got.Value
	}

	observables := 0
	first := size("first")
	if first != 10 {
		t.Fatalf("first read = %d, want 10; the file this gate wrote is not the one it read", first)
	}
	observables++

	if err := os.WriteFile(file, make([]byte, 5000), 0o600); err != nil {
		t.Fatal(err)
	}
	stale := size("stale")
	if stale != 10 {
		t.Fatalf("second read = %d after the file grew to 5000, want the cached 10; "+
			"this reader is not answering from a cache, so a flush would be invisible to it "+
			"and the third row below would prove nothing", stale)
	}
	observables++

	if err := u.RemoveAllCachedResourceValues(); err != nil {
		t.Fatalf("removeAllCachedResourceValues: %v", err)
	}
	fresh := size("fresh")
	if fresh != 5000 {
		t.Fatalf("cache was not flushed: the file is 5000 bytes on disk and the URL still answers %d. "+
			"The call returned no error, so what failed is the write through inout self reaching "+
			"the storage Go reads back", fresh)
	}
	observables++

	fmt.Printf("COUNT inout-self-writeback observables=%d first=%d stale=%d fresh=%d\n",
		observables, first, stale, fresh)

	// Ownership. The mutating call is measured with Balance rather than a
	// raw LiveBlocks delta: LiveBlocks is process-wide and cannot say which
	// allocation is whose, while Balance compares a closing loop against a
	// deliberately leaking one and refuses to report a clean balance from an
	// instrument that could not see the leak it was handed.
	swiftgen.Balance(t, 1024, func(n int) {
		for i := 0; i < n; i++ {
			v, err := lib.NewURL(file)
			if err != nil {
				t.Fatal(err)
			}
			if err := v.RemoveAllCachedResourceValues(); err != nil {
				t.Fatal(err)
			}
			if err := v.Close(); err != nil {
				t.Fatal(err)
			}
		}
	}, func(n int) {
		// The control leaks a hashed collection rather than a dropped
		// URL. A receiver's storage is PINNED, so never closing one
		// does not leak quietly: the next collection panics the process
		// with "runtime.Pinner: found leaking pinned pointer", which is
		// a crash and not a block count. Measured here before this
		// control was written. What the instrument needs is a leak it
		// can see, and this is one.
		for i := 0; i < n; i++ {
			if _, err := swifthashed.NewURLResourceKeySet([]string{"NSURLFileSizeKey"}); err != nil {
				t.Fatal(err)
			}
		}
	})
}
`
