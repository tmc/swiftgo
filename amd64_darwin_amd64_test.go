//go:build darwin && amd64

package swiftgo_test

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

func amd64Command(t *testing.T, name string, args ...string) string {
	t.Helper()
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
	return string(out)
}

func amd64BuildOracle(t *testing.T, module, source, reference string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	dylib := filepath.Join(dir, "lib"+module+".dylib")
	client := filepath.Join(dir, "reference")
	amd64Command(t, "xcrun", "swiftc", "-target", "x86_64-apple-macosx14.0",
		"-O", "-emit-library", "-emit-module", "-module-name", module,
		"-emit-module-path", filepath.Join(dir, module+".swiftmodule"),
		"-Xlinker", "-install_name", "-Xlinker", "@rpath/lib"+module+".dylib",
		"-o", dylib, source)
	amd64Command(t, "xcrun", "swiftc", "-target", "x86_64-apple-macosx14.0",
		"-O", "-I", dir, "-L", dir, "-l"+module, "-Xlinker", "-rpath", "-Xlinker", dir,
		"-o", client, reference)
	return dylib, amd64Command(t, client)
}

func amd64Bind(t *testing.T, lib *swiftgo.Library, symbol string, words int, returnsWord bool) *swiftgo.BoundPlan {
	t.Helper()
	plan := swiftcall.Plan{Symbol: symbol}
	if words > 0 {
		plan.Args = []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1, Count: words}}
	}
	if returnsWord {
		plan.Result.Kind = swiftcall.ResultInt
	}
	bound, err := lib.Bind(plan)
	if err != nil {
		t.Fatal(err)
	}
	return bound
}

func amd64RunString(t *testing.T, bound *swiftgo.BoundPlan, text string) uintptr {
	t.Helper()
	s, err := swiftstring.FromUTF8(text)
	if err != nil {
		t.Fatal(err)
	}
	roundtrip, err := s.GoString()
	if err != nil || roundtrip != text {
		t.Errorf("String round trip of %d bytes returned %d bytes, error %v", len(text), len(roundtrip), err)
	}
	result, err := bound.Execute(0, 0, []swiftcall.Arg{{Kind: swiftcall.KindInt, Lo: uintptr(s.CountAndFlags), Hi: s.Object}})
	if releaseErr := s.Release(); releaseErr != nil {
		t.Fatal(releaseErr)
	}
	if err != nil {
		t.Fatal(err)
	}
	return result.R1
}

func TestAMD64SwiftScalarOracle(t *testing.T) {
	path, want := amd64BuildOracle(t, "ScalarFixture", "testdata/amd64/ScalarFixture.swift", "testdata/amd64/Reference.swift")
	lib, err := swiftgo.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	hash := amd64Bind(t, lib, "$s13ScalarFixture0A0O4hashys6UInt64VSSFZ", 2, true)
	store := amd64Bind(t, lib, "$s13ScalarFixture0A0O5storeyys6UInt64VFZ", 1, false)
	load := amd64Bind(t, lib, "$s13ScalarFixture0A0O4loads6UInt64VyFZ", 0, true)
	texts := []string{"", "123456789012345", "1234567890123456", "café 🍎",
		"æ🍎\x00 café with a longer tail", strings.Repeat("🍎", 300)}
	for range 64 {
		var got strings.Builder
		for _, text := range texts {
			word := amd64RunString(t, hash, text)
			fmt.Fprintln(&got, word)
			if res, err := store.Execute(0, 0, []swiftcall.Arg{swiftcall.Int(^word)}); err != nil || res != (swiftcall.Result{}) {
				t.Fatalf("Swift void call = (%+v, %v)", res, err)
			}
			res, err := load.Execute(0, 0, nil)
			if err != nil {
				t.Fatal(err)
			}
			fmt.Fprintln(&got, res.R1)
		}
		if got.String() != want {
			t.Fatalf("Go adapter output:\n%s\nSwift client output:\n%s", &got, want)
		}
	}
}

func TestAMD64SwiftStringReleaseBalance(t *testing.T) {
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	text := strings.Repeat("café 🍎", 80)
	for range 256 {
		s, err := swiftstring.FromUTF8(text)
		if err != nil {
			t.Fatal(err)
		}
		// Swift's StringObject.swift uses discriminator zero for managed
		// native storage. On Darwin its object word then is the address.
		if s.Object == 0 || s.Object>>60 != 0 {
			s.Release()
			t.Fatalf("expected a native storage object, got %#x", s.Object)
		}
		// Keep the storage alive independently so the retain count can be
		// read immediately after releasing the String's own reference.
		if _, err := rt.Retain(s.Object); err != nil {
			s.Release()
			t.Fatal(err)
		}
		before, beforeErr := rt.RetainCount(s.Object)
		releaseErr := s.Release()
		after, afterErr := rt.RetainCount(s.Object)
		rt.Release(s.Object)
		if beforeErr != nil || releaseErr != nil || afterErr != nil {
			t.Fatalf("ownership probe errors: %v, %v, %v", beforeErr, releaseErr, afterErr)
		}
		if before != 2 || after != 1 {
			t.Fatalf("storage retain count %d -> %d, want 2 -> 1", before, after)
		}
	}
}
