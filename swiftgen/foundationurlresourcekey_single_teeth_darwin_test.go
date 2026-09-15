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

// TestFoundationURLRemoveCachedResourceValue measures the member that takes a
// bare Foundation.URLResourceKey: URL.removeCachedResourceValue(forKey:).
//
// THE OBSERVABLE, stated before the differential. A URL caches the resource
// values read through it, so resourceValues(forKeys:) answers from that cache
// once it has been asked. Measured against the shipped Foundation with swiftc,
// on a file grown from 10 bytes to 5000 between reads of the SAME URL value:
//
//	r1 (10 bytes on disk)                        = 10
//	r2 (5000 on disk, same value)                = 10    stale
//	r3 (after flushing an UNRECOGNIZED key name) = 10    still stale
//	r4 (after flushing NSURLFileSizeKey)         = 5000
//
// The second row is what makes the fourth one evidence: without it, a read
// answering 5000 would say nothing, because an unmutated URL answers 5000 too.
// The THIRD row is what makes this member's parameter evidence rather than
// decoration. A binding that ignored the key, or that passed a word Foundation
// could not read as a key name, would move rows 2 and 4 the same way this one
// does; only row 3 separates "the key reached Foundation" from "a call
// happened".
//
// What row 3 does NOT say, and what this member's name suggests but the
// measurement refutes: the flush is not per key. Measured across
// NSURLFileSizeKey, NSURLIsDirectoryKey, NSURLNameKey, NSURLCreationDateKey and
// NSURLIsRegularFileKey, EVERY recognized key moves the cached file size, while
// "SwiftgoUnknownResourceKey", "NSURLFileSizeKeyX" and the empty name move
// nothing. So the discrimination Foundation makes here is recognized against
// unrecognized, not one key against another, and the doc comment the emitter
// writes says so.
func TestFoundationURLRemoveCachedResourceValue(t *testing.T) {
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
		case d.ParentType == "URL" && d.Kind == swiftinterface.KindFunc && !d.IsStatic && (d.Name == "resourceValues" || d.Name == "removeCachedResourceValue"):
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

	// The plan is asserted before anything runs. The key is ONE word, not
	// the two a Swift.String spends, and the receiver travels by address;
	// a plan that got either wrong is not the call this gate is about.
	const wantSymbol = "$s10Foundation3URLV25removeCachedResourceValue6forKeyySo013NSURLResourceH0a_tF"
	var found *MethodBinding
	for i := range res.Receivers {
		for j := range res.Receivers[i].Methods {
			if m := &res.Receivers[i].Methods[j]; m.SwiftName == "removeCachedResourceValue" {
				found = m
			}
		}
	}
	if found == nil {
		t.Fatalf("removeCachedResourceValue was not bound; refused=%+v", res.Refused)
	}
	if found.Symbol != wantSymbol {
		t.Fatalf("symbol %s, want %s", found.Symbol, wantSymbol)
	}
	if !found.Mutating || found.Throws || found.Result != "" ||
		len(found.Params) != 1 || found.Params[0] != "string" || found.Labels[0] != "forKey" {
		t.Fatalf("binding %+v, want a mutating non-throwing Void method of one string parameter labelled forKey", *found)
	}
	if found.Plan.Self != swiftcall.SelfPointer || found.Plan.Throws || found.Plan.IndirectResult ||
		len(found.Plan.Args) != 1 || found.Plan.Args[0].Count > 1 || found.Plan.Args[0].Reg != 0 {
		t.Fatalf("plan %+v, want self by pointer and one single-word argument in x0", found.Plan)
	}
	t.Logf("plan: symbol=%s self=%v args=%+v", found.Plan.Symbol, found.Plan.Self, found.Plan.Args)

	run := func(files map[string][]byte) (string, error) {
		dir := writeTempDir(t, "resourcekeysinglegen")
		for name, content := range files {
			if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		cmd := namedGoTestCommand(dir, "TestRemoveCachedResourceValue")
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
		out, err := runNamedGoTest(cmd, "TestRemoveCachedResourceValue")
		return string(out), err
	}

	files := map[string][]byte{}
	for name, content := range res.Files {
		files[name] = content
	}
	files["zz_resourcekeysingle_test.go"] = []byte(removeCachedResourceValueGate)
	// The unmutated run is this suite's null control: it proves a passing
	// run was reachable before any arm below is read as evidence. Without
	// it an arm that goes red because the package stopped building would
	// score as a caught mutant.
	out, err := run(files)
	t.Log(out)
	if err != nil {
		t.Fatalf("unmutated per-key flush gate (the null control): %v", err)
	}
	const sentinel = "COUNT remove-cached-resource-value observables=4"
	if !strings.Contains(out, sentinel) {
		t.Fatalf("child ran and passed but printed no %q line, so nothing counted the observables", sentinel)
	}

	// The three words this binding rests on, each mutated alone: the call
	// itself, the self word that says whose storage is flushed, and the key
	// word that says what Foundation was asked to flush.
	const call = "_, err = planURLRemoveCachedResourceValue.Execute(v.lib.symURLRemoveCachedResourceValue, uintptr(v.value.Pointer()), 0, []swiftcall.Arg{swiftcall.Int(k.Word())})"
	for _, arm := range []struct{ name, gate, from, to, want string }{
		// The replacement still consumes k, so what the arm deletes is
		// the CALL and not an unused variable: a mutant that does not
		// compile scores nothing.
		{name: "the flushing call never made", gate: "TestRemoveCachedResourceValue",
			from: call,
			to:   "_, err = swiftcall.Result{}, func(uintptr) error { return nil }(k.Word())",
			want: "cache was not flushed"},
		{name: "self pointed at another live value's storage", gate: "TestRemoveCachedResourceValue",
			from: "uintptr(v.value.Pointer()), 0, []swiftcall.Arg{swiftcall.Int(k.Word())})",
			to:   "removeCachedForeignStorage, 0, []swiftcall.Arg{swiftcall.Int(k.Word())})",
			want: "cache was not flushed"},
		// The parameter arm. The call still happens and self is still
		// the receiver's own storage; only the key stops coming from
		// the caller. Rows 1, 2 and 4 are unmoved by it, which is why
		// row 3 has to exist for this arm to be caught at all.
		{name: "the caller's key ignored for a fixed one", gate: "TestRemoveCachedResourceValue",
			from: "k, err := swifthashed.NewURLResourceKey(key)",
			to:   "_ = key\n\tk, err := swifthashed.NewURLResourceKey(\"NSURLFileSizeKey\")",
			want: "an unrecognized key flushed the cache"},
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
				t.Fatal("the mutated binding passed the gate, so the gate does not test the per-key flush")
			}
			if !strings.Contains(out, arm.want) {
				t.Fatalf("mutant failed for the wrong reason: want %q in the output", arm.want)
			}
		})
	}
}

// removeCachedResourceValueGate is carried beside the generated package rather
// than emitted with it: what it measures is a property of Foundation.URL's
// resource cache, and swiftgen cannot know it for an arbitrary receiver.
const removeCachedResourceValueGate = `package foundation

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/tmc/swiftgo/swiftgen"
	"github.com/tmc/swiftgo/swifthashed"
)

// removeCachedForeignStorage is the self word the foreign-self arm substitutes
// into RemoveCachedResourceValue. It holds the storage of a different live URL,
// so that arm's callee writes through a real address that is not the
// receiver's and the arm cannot pass by trapping. Nothing reads it in an
// unmutated build.
var removeCachedForeignStorage uintptr

func TestRemoveCachedResourceValue(t *testing.T) {
	requireImage(t)
	dir, err := os.MkdirTemp(os.Getenv("TMPDIR"), "remove-cached-resource-value-")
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
	removeCachedForeignStorage = uintptr(other.value.Pointer())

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
			"and the rows below would prove nothing", stale)
	}
	observables++

	// An unrecognized key name. Foundation passes it through and flushes
	// nothing, so this row stays stale in a correct binding. It is the row
	// that says the key word Go built is one Foundation actually read: a
	// binding that ignored the argument would move this row.
	if err := u.RemoveCachedResourceValue("SwiftgoUnknownResourceKey"); err != nil {
		t.Fatalf("removeCachedResourceValue(unknown): %v", err)
	}
	unknown := size("unknown")
	if unknown != 10 {
		t.Fatalf("an unrecognized key flushed the cache: the URL answers %d after "+
			"RemoveCachedResourceValue(\"SwiftgoUnknownResourceKey\"), want the cached 10. "+
			"Foundation does not recognize that name, so whatever was passed was not it", unknown)
	}
	observables++

	if err := u.RemoveCachedResourceValue("NSURLFileSizeKey"); err != nil {
		t.Fatalf("removeCachedResourceValue: %v", err)
	}
	fresh := size("fresh")
	if fresh != 5000 {
		t.Fatalf("cache was not flushed: the file is 5000 bytes on disk and the URL still answers %d. "+
			"The call returned no error, so what failed is the write through inout self reaching "+
			"the storage Go reads back", fresh)
	}
	observables++

	fmt.Printf("COUNT remove-cached-resource-value observables=%d first=%d stale=%d unknown=%d fresh=%d\n",
		observables, first, stale, unknown, fresh)

	// A closed receiver must refuse rather than call through a dead value.
	if err := u.Close(); err != nil {
		t.Fatal(err)
	}
	if err := u.RemoveCachedResourceValue("NSURLFileSizeKey"); err == nil {
		t.Fatal("a closed receiver still accepted RemoveCachedResourceValue")
	}
	u2, err := lib.NewURL(file)
	if err != nil {
		t.Fatal(err)
	}
	defer u2.Close()

	// Ownership. Measured with Balance rather than a raw LiveBlocks delta:
	// LiveBlocks is process-wide and cannot say which allocation is whose,
	// while Balance compares a closing loop against a deliberately leaking
	// one and refuses to report a clean balance from an instrument that
	// could not see the leak it was handed.
	swiftgen.Balance(t, 1024, func(n int) {
		for i := 0; i < n; i++ {
			v, err := lib.NewURL(file)
			if err != nil {
				t.Fatal(err)
			}
			if err := v.RemoveCachedResourceValue("NSURLFileSizeKey"); err != nil {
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
		// a crash and not a block count.
		for i := 0; i < n; i++ {
			if _, err := swifthashed.NewURLResourceKeySet([]string{"NSURLFileSizeKey"}); err != nil {
				t.Fatal(err)
			}
		}
	})
}
`
