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
	public let id: Int
	public var label: String
	public static var tag: Int { 11 }
}

// Internal types are absent from the Mach-O export trie (just like SwiftUI
// #Preview structs), so they can only be found via __TEXT,__swift5_proto.
struct InternalItem: Discoverable {
	static var tag: Int { 22 }
}

public class PublicClass {
	public let fixed: Int = 1
	public var count: Int = 2
	public init() {}
}

public enum PublicEnum {
	case empty
	case payload(Int)
	indirect case recursive(PublicEnum)
}

public struct GenericItem<T>: Discoverable {
	public var value: T
	public static var tag: Int { 33 }
}

public struct Unrelated {
	public var x: Int
}
`

func buildDiscoverFixture(t *testing.T) (string, *swiftruntime.Runtime) {
	t.Helper()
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

	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("swiftruntime.Open: %v", err)
	}
	t.Cleanup(func() { rt.Close() })
	if err := rt.Load(dylibPath); err != nil {
		t.Fatalf("rt.Load: %v", err)
	}
	return dylibPath, rt
}

func TestDiscoverConformances(t *testing.T) {
	dylibPath, rt := buildDiscoverFixture(t)

	img, err := swiftcall.Open(dylibPath)
	if err != nil {
		t.Fatalf("swiftcall.Open: %v", err)
	}
	tagThunk, err := img.Symbol("$s11DiscoverMod12DiscoverableP3tagSivgZTj")
	if err != nil {
		t.Fatalf("Symbol(tag thunk): %v", err)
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

func TestDiscoverTypes(t *testing.T) {
	dylibPath, rt := buildDiscoverFixture(t)

	types, err := rt.DiscoverTypes(dylibPath)
	if err != nil {
		t.Fatalf("DiscoverTypes: %v", err)
	}

	type wantType struct {
		kind    swiftruntime.Kind
		generic bool
	}
	want := map[string]wantType{
		"PublicItem":   {kind: swiftruntime.KindStruct, generic: false},
		"InternalItem": {kind: swiftruntime.KindStruct, generic: false},
		"PublicClass":  {kind: swiftruntime.KindClass, generic: false},
		"PublicEnum":   {kind: swiftruntime.KindEnum, generic: false},
		"GenericItem":  {kind: swiftruntime.KindStruct, generic: true},
		"Unrelated":    {kind: swiftruntime.KindStruct, generic: false},
	}

	byName := make(map[string]swiftruntime.DiscoveredType, len(types))
	for _, dt := range types {
		byName[dt.Name] = dt
	}

	for name, w := range want {
		dt, ok := byName[name]
		if !ok {
			t.Errorf("missing discovered type %q (got %+v)", name, types)
			continue
		}
		if dt.Kind != w.kind {
			t.Errorf("%s: Kind = %v, want %v", name, dt.Kind, w.kind)
		}
		if dt.Generic != w.generic {
			t.Errorf("%s: Generic = %v, want %v", name, dt.Generic, w.generic)
		}
		if dt.Descriptor == 0 {
			t.Errorf("%s: Descriptor = 0, want non-zero", name)
		}
		if w.generic {
			if dt.Type.Valid() {
				t.Errorf("%s: generic type has valid Type %v, want zero", name, dt.Type)
			}
		} else {
			if !dt.Type.Valid() {
				t.Errorf("%s: concrete type has invalid Type", name)
			} else if gotKind := dt.Type.Kind(); gotKind != w.kind {
				t.Errorf("%s: Type.Kind() = %v, want %v", name, gotKind, w.kind)
			}
		}
	}
}

func TestDiscoverProtocols(t *testing.T) {
	dylibPath, rt := buildDiscoverFixture(t)

	protoSym, err := rt.ProtocolBySymbol("$s11DiscoverMod12DiscoverableMp")
	if err != nil {
		t.Fatalf("ProtocolBySymbol: %v", err)
	}

	protos, err := rt.DiscoverProtocols(dylibPath)
	if err != nil {
		t.Fatalf("DiscoverProtocols: %v", err)
	}

	var found *swiftruntime.DiscoveredProtocol
	for i := range protos {
		if protos[i].Name == "Discoverable" {
			found = &protos[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("DiscoverProtocols did not find Discoverable (got %+v)", protos)
	}
	if found.Descriptor == 0 {
		t.Fatal("Discoverable Descriptor = 0, want non-zero")
	}
	if !found.Protocol.Valid() {
		t.Fatal("Discoverable Protocol is invalid")
	}
	if found.Protocol.Pointer() != protoSym.Pointer() {
		t.Errorf("Discoverable Protocol.Pointer() = %#x, want %#x", found.Protocol.Pointer(), protoSym.Pointer())
	}
}

func TestDiscoverFieldDescriptors(t *testing.T) {
	dylibPath, rt := buildDiscoverFixture(t)

	descs, err := rt.DiscoverFieldDescriptors(dylibPath)
	if err != nil {
		t.Fatalf("DiscoverFieldDescriptors: %v", err)
	}
	if len(descs) == 0 {
		t.Fatal("DiscoverFieldDescriptors returned empty slice")
	}

	findByFields := func(names ...string) *swiftruntime.DiscoveredFieldDescriptor {
		for i := range descs {
			if len(descs[i].Fields) != len(names) {
				continue
			}
			match := true
			for j, wantName := range names {
				if descs[i].Fields[j].Name != wantName {
					match = false
					break
				}
			}
			if match {
				return &descs[i]
			}
		}
		return nil
	}

	// PublicItem: let id: Int, var label: String
	pubItem := findByFields("id", "label")
	if pubItem == nil {
		t.Fatalf("missing field descriptor for PublicItem (id, label) in %+v", descs)
	}
	if pubItem.Kind != 0 { // Struct
		t.Errorf("PublicItem Kind = %d, want 0 (Struct)", pubItem.Kind)
	}
	if pubItem.MangledTypeName == "" {
		t.Error("PublicItem MangledTypeName is empty")
	}
	if pubItem.Fields[0].Var {
		t.Errorf("PublicItem.id Var = true, want false (let)")
	}
	if pubItem.Fields[0].MangledTypeName != "Si" {
		t.Errorf("PublicItem.id MangledTypeName = %q, want %q", pubItem.Fields[0].MangledTypeName, "Si")
	}
	if !pubItem.Fields[1].Var {
		t.Errorf("PublicItem.label Var = false, want true (var)")
	}
	if pubItem.Fields[1].MangledTypeName != "SS" {
		t.Errorf("PublicItem.label MangledTypeName = %q, want %q", pubItem.Fields[1].MangledTypeName, "SS")
	}

	// PublicClass: let fixed: Int, var count: Int
	pubClass := findByFields("fixed", "count")
	if pubClass == nil {
		t.Fatalf("missing field descriptor for PublicClass (fixed, count) in %+v", descs)
	}
	if pubClass.Kind != 1 { // Class
		t.Errorf("PublicClass Kind = %d, want 1 (Class)", pubClass.Kind)
	}
	if pubClass.Fields[0].Var {
		t.Errorf("PublicClass.fixed Var = true, want false")
	}
	if !pubClass.Fields[1].Var {
		t.Errorf("PublicClass.count Var = false, want true")
	}

	// PublicEnum: case empty, case payload(Int), indirect case recursive(PublicEnum)
	// Swift orders payload cases before empty cases in FieldDescriptor.
	var pubEnum *swiftruntime.DiscoveredFieldDescriptor
	for i := range descs {
		if len(descs[i].Fields) != 3 {
			continue
		}
		seen := map[string]swiftruntime.DiscoveredField{}
		for _, f := range descs[i].Fields {
			seen[f.Name] = f
		}
		if _, ok1 := seen["empty"]; ok1 {
			if _, ok2 := seen["payload"]; ok2 {
				if _, ok3 := seen["recursive"]; ok3 {
					pubEnum = &descs[i]
					break
				}
			}
		}
	}
	if pubEnum == nil {
		t.Fatalf("missing field descriptor for PublicEnum in %+v", descs)
	}
	if pubEnum.Kind != 2 && pubEnum.Kind != 3 { // Enum or MultiPayloadEnum
		t.Errorf("PublicEnum Kind = %d, want 2 (Enum) or 3 (MultiPayloadEnum)", pubEnum.Kind)
	}
	cases := make(map[string]swiftruntime.DiscoveredField, len(pubEnum.Fields))
	for _, f := range pubEnum.Fields {
		cases[f.Name] = f
	}
	if cases["empty"].MangledTypeName != "" || cases["empty"].IndirectCase {
		t.Errorf("PublicEnum.empty = %+v, want empty type and IndirectCase=false", cases["empty"])
	}
	if cases["payload"].MangledTypeName != "Si" || cases["payload"].IndirectCase {
		t.Errorf("PublicEnum.payload = %+v, want type Si and IndirectCase=false", cases["payload"])
	}
	if !cases["recursive"].IndirectCase || cases["recursive"].MangledTypeName == "" {
		t.Errorf("PublicEnum.recursive = %+v, want IndirectCase=true and non-empty type", cases["recursive"])
	}
}

func TestDiscoverClosedAndInvalid(t *testing.T) {
	dylibPath, rt := buildDiscoverFixture(t)

	var nilRT *swiftruntime.Runtime
	if _, err := nilRT.DiscoverTypes(dylibPath); !errors.Is(err, swiftruntime.ErrClosed) {
		t.Errorf("nil.DiscoverTypes err = %v, want ErrClosed", err)
	}
	if _, err := nilRT.DiscoverProtocols(dylibPath); !errors.Is(err, swiftruntime.ErrClosed) {
		t.Errorf("nil.DiscoverProtocols err = %v, want ErrClosed", err)
	}
	if _, err := nilRT.DiscoverFieldDescriptors(dylibPath); !errors.Is(err, swiftruntime.ErrClosed) {
		t.Errorf("nil.DiscoverFieldDescriptors err = %v, want ErrClosed", err)
	}

	if _, err := rt.DiscoverTypes(""); err == nil {
		t.Error("DiscoverTypes(\"\") succeeded, want error")
	}
	if _, err := rt.DiscoverProtocols(""); err == nil {
		t.Error("DiscoverProtocols(\"\") succeeded, want error")
	}
	if _, err := rt.DiscoverFieldDescriptors(""); err == nil {
		t.Error("DiscoverFieldDescriptors(\"\") succeeded, want error")
	}

	closedRT, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("swiftruntime.Open: %v", err)
	}
	if err := closedRT.Close(); err != nil {
		t.Fatalf("closedRT.Close: %v", err)
	}
	if _, err := closedRT.DiscoverTypes(dylibPath); !errors.Is(err, swiftruntime.ErrClosed) {
		t.Errorf("closed.DiscoverTypes err = %v, want ErrClosed", err)
	}
	if _, err := closedRT.DiscoverProtocols(dylibPath); !errors.Is(err, swiftruntime.ErrClosed) {
		t.Errorf("closed.DiscoverProtocols err = %v, want ErrClosed", err)
	}
	if _, err := closedRT.DiscoverFieldDescriptors(dylibPath); !errors.Is(err, swiftruntime.ErrClosed) {
		t.Errorf("closed.DiscoverFieldDescriptors err = %v, want ErrClosed", err)
	}
	if _, err := closedRT.DiscoverAllConformances(dylibPath); !errors.Is(err, swiftruntime.ErrClosed) {
		t.Errorf("closed.DiscoverAllConformances err = %v, want ErrClosed", err)
	}
	if _, err := closedRT.DiscoverAssociatedTypes(dylibPath); !errors.Is(err, swiftruntime.ErrClosed) {
		t.Errorf("closed.DiscoverAssociatedTypes err = %v, want ErrClosed", err)
	}
}

const assocFixtureSource = `
public protocol Boxed {
	associatedtype Element
	associatedtype Tag
	var value: Element { get }
}

public protocol Marker {}

public struct IntBox: Boxed, Marker {
	public typealias Element = Int
	public typealias Tag = String
	public var value: Int
}
`

func TestDiscoverAllConformancesAndAssociatedTypes(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "AssocMod.swift")
	if err := os.WriteFile(srcPath, []byte(assocFixtureSource), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	built, err := fixture.BuildAs("AssocMod", srcPath)
	if err != nil {
		fixture.SkipOrFail(t, "build AssocMod: %v", err)
	}
	dylibPath := filepath.Join(built, "libAssocMod.dylib")

	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("swiftruntime.Open: %v", err)
	}
	defer rt.Close()
	if err := rt.Load(dylibPath); err != nil {
		t.Fatalf("rt.Load: %v", err)
	}

	confs, err := rt.DiscoverAllConformances(dylibPath)
	if err != nil {
		t.Fatalf("DiscoverAllConformances: %v", err)
	}
	seenProtos := make(map[string]bool)
	for _, c := range confs {
		if c.Name == "IntBox" {
			if !c.Type.Valid() || !c.Protocol.Valid() || c.WitnessTable == 0 {
				t.Errorf("invalid conformance record for IntBox:%s: %+v", c.ProtocolName, c)
			}
			seenProtos[c.ProtocolName] = true
		}
	}
	for _, want := range []string{"Boxed", "Marker"} {
		if !seenProtos[want] {
			t.Errorf("DiscoverAllConformances missing IntBox:%s (got %v)", want, seenProtos)
		}
	}

	assocs, err := rt.DiscoverAssociatedTypes(dylibPath)
	if err != nil {
		t.Fatalf("DiscoverAssociatedTypes: %v", err)
	}
	if len(assocs) == 0 {
		t.Fatal("DiscoverAssociatedTypes returned 0 descriptors, want >= 1")
	}
	gotBindings := make(map[string]string)
	for _, d := range assocs {
		for _, a := range d.AssociatedTypes {
			gotBindings[a.Name] = a.SubstitutedTypeName
		}
	}
	if got := gotBindings["Element"]; got != "Si" {
		t.Errorf("associatedtype Element = %q, want %q (all=%v)", got, "Si", gotBindings)
	}
	if got := gotBindings["Tag"]; got != "SS" {
		t.Errorf("associatedtype Tag = %q, want %q (all=%v)", got, "SS", gotBindings)
	}
}
