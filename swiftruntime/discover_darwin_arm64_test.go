//go:build darwin && arm64

package swiftruntime_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

const discoverFixtureSource = `
public protocol Discoverable {
	static var tag: Int { get }
}

public struct PublicItem: Discoverable {
	public static var tag: Int { 11 }
}

// Internal types are absent from the Mach-O export trie (just like SwiftUI
// #Preview structs), so they can only be found via __TEXT,__swift5_proto.
struct InternalItem: Discoverable {
	static var tag: Int { 22 }
}

public struct GenericItem<T>: Discoverable {
	public static var tag: Int { 33 }
}

public struct Unrelated {
	public var x: Int
}
`

func TestDiscoverConformances(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "DiscoverMod.swift")
	if err := os.WriteFile(srcPath, []byte(discoverFixtureSource), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	built, err := fixture.BuildAs("DiscoverMod", srcPath)
	if err != nil {
		fixture.SkipOrFail(t, "build DiscoverMod: %v", err)
	}
	dylibPath := filepath.Join(built, "libDiscoverMod.dylib")

	img, err := swiftcall.Open(dylibPath)
	if err != nil {
		t.Fatalf("swiftcall.Open: %v", err)
	}
	tagThunk, err := img.Symbol("$s11DiscoverMod12DiscoverableP3tagSivgZTj")
	if err != nil {
		t.Fatalf("Symbol(tag thunk): %v", err)
	}

	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("swiftruntime.Open: %v", err)
	}
	defer rt.Close()
	if err := rt.Load(dylibPath); err != nil {
		t.Fatalf("rt.Load: %v", err)
	}

	proto, err := rt.ProtocolBySymbol("$s11DiscoverMod12DiscoverableMp")
	if err != nil {
		t.Fatalf("ProtocolBySymbol: %v", err)
	}

	// Nil/invalid argument checks.
	var nilRT *swiftruntime.Runtime
	if _, err := nilRT.DiscoverConformances(dylibPath, proto); !errors.Is(err, swiftruntime.ErrClosed) {
		t.Fatalf("nil.DiscoverConformances err = %v, want ErrClosed", err)
	}
	if _, err := rt.DiscoverConformances("", proto); err == nil {
		t.Fatal("DiscoverConformances(\"\") succeeded, want error")
	}
	if _, err := rt.DiscoverConformances(dylibPath, swiftruntime.Protocol{}); err == nil {
		t.Fatal("DiscoverConformances(zero Protocol) succeeded, want error")
	}

	records, err := rt.DiscoverConformances(dylibPath, proto)
	if err != nil {
		t.Fatalf("DiscoverConformances: %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("len(records) = %d, want 2 (PublicItem + InternalItem, skipping GenericItem): %+v", len(records), records)
	}

	wantTags := map[string]int{
		"PublicItem":   11,
		"InternalItem": 22,
	}
	for _, rec := range records {
		want, ok := wantTags[rec.Name]
		if !ok {
			t.Errorf("unexpected discovered type %q", rec.Name)
			continue
		}
		if !rec.Type.Valid() || rec.WitnessTable == 0 {
			t.Errorf("%s: invalid Type or zero WitnessTable", rec.Name)
			continue
		}
		// Invoke Discoverable.tag static getter dispatch thunk via discovered (Type, WitnessTable).
		var args [7]uintptr
		args[0] = rec.Type.Pointer()
		args[1] = rec.WitnessTable
		r0, _, _, _, err := swiftcall.Call(tagThunk, rec.Type.Pointer(), &args, 2)
		if err != nil {
			t.Errorf("%s tag thunk: %v", rec.Name, err)
			continue
		}
		if int(r0) != want {
			t.Errorf("%s.tag = %d, want %d", rec.Name, int(r0), want)
		}
		delete(wantTags, rec.Name)
	}
	if len(wantTags) != 0 {
		t.Errorf("missing expected conformances: %v", wantTags)
	}
}
