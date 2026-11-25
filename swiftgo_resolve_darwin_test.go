//go:build darwin && arm64

package swiftgo_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/tmc/swiftgo"
	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
)

const unmangledFixtureSource = `
public func add(_ a: Int, _ b: Int) -> Int {
	return a + b
}

public func scale(value: Int, by factor: Int) -> Int {
	return value * factor
}

public func overloaded(_ x: Int) -> Int {
	return x + 1
}

public func overloaded(_ x: Double) -> Double {
	return x + 0.5
}
`

var (
	unmangledOnce sync.Once
	unmangledLib  string
	unmangledErr  error
)

func openUnmangledLib(t *testing.T) *swiftgo.Library {
	t.Helper()
	unmangledOnce.Do(func() {
		srcDir, err := os.MkdirTemp("", "swiftgo-unmangled-src-*")
		if err != nil {
			unmangledErr = err
			return
		}
		defer os.RemoveAll(srcDir)
		srcPath := filepath.Join(srcDir, "unmangledtest.swift")
		if err := os.WriteFile(srcPath, []byte(unmangledFixtureSource), 0o600); err != nil {
			unmangledErr = err
			return
		}
		dir, err := fixture.BuildAs("unmangledtest", srcPath)
		if err != nil {
			unmangledErr = err
			return
		}
		unmangledLib = filepath.Join(dir, "libunmangledtest.dylib")
	})
	if unmangledErr != nil {
		fixture.SkipOrFail(t, "unmangled fixture unavailable: %v", unmangledErr)
	}
	lib, err := swiftgo.Open(unmangledLib)
	if err != nil {
		t.Fatalf("swiftgo.Open(%s): %v", unmangledLib, err)
	}
	t.Cleanup(func() { _ = lib.Close() })
	return lib
}

func TestResolveAndBindUnmangledSymbols(t *testing.T) {
	lib := openUnmangledLib(t)

	// Qualified and unqualified base names resolve to the exact same symbol.
	qualAddr, err := lib.Resolve("unmangledtest.add(_:_:)")
	if err != nil {
		t.Fatalf("Resolve qualified: %v", err)
	}
	unqualAddr, err := lib.Resolve("add(_:_:)")
	if err != nil {
		t.Fatalf("Resolve unqualified: %v", err)
	}
	fullAddr, err := lib.Resolve("unmangledtest.add(Swift.Int, Swift.Int) -> Swift.Int")
	if err != nil {
		t.Fatalf("Resolve full demangled: %v", err)
	}
	if qualAddr == 0 || qualAddr != unqualAddr || qualAddr != fullAddr {
		t.Fatalf("resolved addresses mismatch: qual=%#x unqual=%#x full=%#x", qualAddr, unqualAddr, fullAddr)
	}

	// Bind and execute using an unmangled Swift symbol name directly in swiftcall.Plan.
	addPlan, err := lib.Bind(swiftcall.Plan{
		Symbol: "unmangledtest.add(_:_:)",
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	})
	if err != nil {
		t.Fatalf("Bind unmangled add: %v", err)
	}
	res, err := addPlan.Execute(0, 0, []swiftcall.Arg{swiftcall.Int(20), swiftcall.Int(22)})
	if err != nil {
		t.Fatalf("Execute add: %v", err)
	}
	if got := int(res.R1); got != 42 {
		t.Fatalf("add(20, 22) = %d, want 42", got)
	}

	// Labeled parameters ("scale(value:by:)") resolve and execute cleanly.
	scalePlan, err := lib.Bind(swiftcall.Plan{
		Symbol: "unmangledtest.scale(value:by:)",
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	})
	if err != nil {
		t.Fatalf("Bind scale(value:by:): %v", err)
	}
	res, err = scalePlan.Execute(0, 0, []swiftcall.Arg{swiftcall.Int(6), swiftcall.Int(7)})
	if err != nil {
		t.Fatalf("Execute scale: %v", err)
	}
	if got := int(res.R1); got != 42 {
		t.Fatalf("scale(value: 6, by: 7) = %d, want 42", got)
	}

	// Overloaded base names must fail closed with ErrAmbiguousSymbol listing candidates.
	for _, ambig := range []string{"unmangledtest.overloaded(_:)", "overloaded(_:)"} {
		_, err := lib.Resolve(ambig)
		if !errors.Is(err, swiftgo.ErrAmbiguousSymbol) {
			t.Fatalf("Resolve(%q) err = %v, want ErrAmbiguousSymbol", ambig, err)
		}
		if !strings.Contains(err.Error(), "Swift.Int") || !strings.Contains(err.Error(), "Swift.Double") {
			t.Fatalf("Resolve(%q) err = %q, want both overload candidates listed", ambig, err)
		}
	}

	// Full demangled signature disambiguates the overload cleanly.
	overPlan, err := lib.Bind(swiftcall.Plan{
		Symbol: "unmangledtest.overloaded(Swift.Int) -> Swift.Int",
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	})
	if err != nil {
		t.Fatalf("Bind disambiguated overload: %v", err)
	}
	res, err = overPlan.Execute(0, 0, []swiftcall.Arg{swiftcall.Int(41)})
	if err != nil {
		t.Fatalf("Execute overloaded(Int): %v", err)
	}
	if got := int(res.R1); got != 42 {
		t.Fatalf("overloaded(41) = %d, want 42", got)
	}

	// Unknown unmangled symbol returns an error (not ErrAmbiguousSymbol).
	if _, err := lib.Resolve("unmangledtest.doesNotExist(_:)"); err == nil || errors.Is(err, swiftgo.ErrAmbiguousSymbol) {
		t.Fatalf("Resolve missing unmangled err = %v, want non-nil non-ambiguous error", err)
	}
}
