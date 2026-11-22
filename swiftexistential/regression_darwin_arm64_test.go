//go:build darwin && arm64

package swiftexistential_test

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftexistential"
	"github.com/tmc/swiftgo/swiftruntime"
)

const exFlagsSource = `
public protocol C1: AnyObject { func f1() -> Int }
public protocol C2 { func f2() -> Int }
public protocol C3 { func f3() -> Int }
public protocol C4 { func f4() -> Int }
public final class CImpl: C1, C2, C3, C4 {
	public init() {}
	public func f1() -> Int { 1 }
	public func f2() -> Int { 2 }
	public func f3() -> Int { 3 }
	public func f4() -> Int { 4 }
}

public class BaseClass {
	public init() {}
}

public protocol PlainProto {
	func value() -> Int
}

public struct PlainImpl: PlainProto {
	public var n: Int
	public init(_ n: Int) { self.n = n }
	public func value() -> Int { n }
}
`

var (
	exFlagsOnce sync.Once
	exFlagsLib  string
	exFlagsErr  error
)

func buildExFlagsFixture(t *testing.T) string {
	t.Helper()
	exFlagsOnce.Do(func() {
		dir, err := os.MkdirTemp("", "swiftgo-exflags-")
		if err != nil {
			exFlagsErr = err
			return
		}
		defer os.RemoveAll(dir)
		src := filepath.Join(dir, "ExFlagsMod.swift")
		if err := os.WriteFile(src, []byte(exFlagsSource), 0o644); err != nil {
			exFlagsErr = err
			return
		}
		built, err := fixturebuild.BuildAs("ExFlagsMod", src)
		if err != nil {
			exFlagsErr = err
			return
		}
		exFlagsLib = filepath.Join(built, "libExFlagsMod.dylib")
	})
	if exFlagsErr != nil {
		fixturebuild.SkipOrFail(t, "build ExFlagsMod: %v", exFlagsErr)
	}
	return exFlagsLib
}

func TestNewBuilderRejectsClassCompositionAndNonOpaqueExistentials(t *testing.T) {
	dylib := buildExFlagsFixture(t)
	if _, err := dl.Dlopen(dylib, dl.RTLD_NOW|dl.RTLD_GLOBAL); err != nil {
		t.Fatalf("Dlopen: %v", err)
	}
	rt := open(t)
	if err := rt.Load(dylib); err != nil {
		t.Fatalf("Load: %v", err)
	}

	// 4-protocol class composition (any C1 & C2 & C3 & C4) has size 40
	// (1 class ref + 4 witness tables == ContainerSize), so size alone cannot
	// distinguish it from a single-protocol opaque existential.
	rejected := []struct {
		name    string
		mangled string
	}{
		{"4-protocol class composition (40 bytes)", "10ExFlagsMod2C1_AA2C2AA2C3AA2C4p"},
		{"Swift.Error special protocol", "s5ErrorP"},
		{"AnyObject", "yXl"},
		{"Any", "yp"},
		{"superclass constrained existential", "10ExFlagsMod9BaseClassC_AA10PlainProtoXc"},
	}
	for _, tc := range rejected {
		t.Run(tc.name, func(t *testing.T) {
			if b, err := swiftexistential.NewBuilder(rt, tc.mangled); err == nil {
				t.Fatalf("NewBuilder(%q) succeeded (%v), want refusal", tc.mangled, b.Type())
			}
		})
	}

	// Control: single-protocol opaque existential is accepted and enforces its protocol.
	b, err := swiftexistential.NewBuilder(rt, "10ExFlagsMod10PlainProto_p")
	if err != nil {
		t.Fatalf("NewBuilder(any PlainProto): %v", err)
	}
	intT, err := rt.TypeByMangledName("Si")
	if err != nil {
		t.Fatal(err)
	}
	hashProto, err := rt.ProtocolBySymbol("$sSHMp")
	if err != nil {
		t.Fatal(err)
	}
	mv, err := swiftruntime.NewManagedValue(intT)
	if err != nil {
		t.Fatal(err)
	}
	*(*int64)(mv.Pointer()) = 42
	mv.SetInitialized()
	defer mv.Destroy()

	if ev, err := b.Pack(mv, hashProto); err == nil {
		_ = ev.Destroy()
		t.Fatal("Pack accepted foreign Hashable protocol for PlainProto builder")
	}
}
