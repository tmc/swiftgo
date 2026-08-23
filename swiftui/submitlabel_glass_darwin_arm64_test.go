//go:build darwin && arm64 && swiftuioracle

package swiftui

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftruntime"
)

// indirectLeaf describes a leaf whose static getter and consuming modifier
// both return indirectly. Each leaf gets one oracle tooth and two mutation
// teeth, and every tooth carries a fabricated symbol of its own so a failure
// names which call was mutated.
type indirectLeaf struct {
	name string // Go-side leaf name, used in failure messages

	// swiftType, swiftValue and swiftModifier build the Swift oracle program.
	swiftType     string
	swiftValue    string
	swiftModifier string

	// fabricatedType is a well-formed mangled name for a type that does not
	// exist. Well-formed matters: a malformed name would also fail to
	// resolve, and then the control would prove nothing about absence.
	fabricatedType string

	getter   *s1CallSpec
	modifier *s1CallSpec
	typeName string

	// Distinct fabricated symbols, one per mutation tooth, each with the
	// substring the mutated call must name when it fails.
	getterSymbol   string
	getterMarker   string
	consumerSymbol string
	consumerMarker string

	apply func(*View) (*View, error)

	// mainThreadOnly records that the Swift consumer is @MainActor.
	mainThreadOnly bool
}

var submitLabelLeaf = indirectLeaf{
	name:           "SubmitLabel",
	swiftType:      "SubmitLabel",
	swiftValue:     "SubmitLabel.done",
	swiftModifier:  "submitLabel",
	fabricatedType: "7SwiftUI21FabricatedSubmitLabelV",
	getter:         &s1SubmitLabelDone,
	modifier:       &s1ModifierSubmitLabel,
	typeName:       s1TypeSubmitLabel,
	getterSymbol:   "$s7SwiftUI27FabricatedSubmitLabelGetterACvgZ",
	getterMarker:   "FabricatedSubmitLabelGetter",
	consumerSymbol: "$s7SwiftUI29FabricatedSubmitLabelConsumeryQrF",
	consumerMarker: "FabricatedSubmitLabelConsumer",
	apply:          (*View).SubmitLabelDone,
}

var glassEffectTransitionLeaf = indirectLeaf{
	name:           "GlassEffectTransition",
	swiftType:      "GlassEffectTransition",
	swiftValue:     "GlassEffectTransition.identity",
	swiftModifier:  "glassEffectTransition",
	fabricatedType: "7SwiftUI25FabricatedGlassTransitionV",
	getter:         &s1GlassEffectTransitionIdentity,
	modifier:       &s1ModifierGlassEffectTransition,
	typeName:       s1TypeGlassEffectTransition,
	getterSymbol:   "$s7SwiftUI31FabricatedGlassTransitionGetterACvgZ",
	getterMarker:   "FabricatedGlassTransitionGetter",
	consumerSymbol: "$s7SwiftUI33FabricatedGlassTransitionConsumeryQrF",
	consumerMarker: "FabricatedGlassTransitionConsumer",
	apply:          (*View).GlassEffectTransitionIdentity,
	mainThreadOnly: true,
}

func TestSubmitLabelOracle(t *testing.T) { indirectLeafOracle(t, submitLabelLeaf) }

func TestSubmitLabelMutation(t *testing.T) { indirectLeafMutation(t, submitLabelLeaf) }

func TestGlassEffectTransitionOracle(t *testing.T) {
	indirectLeafOracle(t, glassEffectTransitionLeaf)
}

func TestGlassEffectTransitionMutation(t *testing.T) {
	indirectLeafMutation(t, glassEffectTransitionLeaf)
}

func indirectLeafOracle(t *testing.T, leaf indirectLeaf) {
	t.Helper()
	wantValue, wantResult := indirectLeafSwiftOracle(t, leaf)
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			requireLeafThread(t, leaf)
			if _, err := a.rt.TypeByMangledName(leaf.fabricatedType); err == nil {
				t.Fatalf("fabricated %s metadata resolved", leaf.name)
			}
			value, err := a.staticIndirectValue(leaf.name, leaf.typeName, *leaf.getter)
			if err != nil {
				return err
			}
			defer value.Destroy()
			if got := value.Type().Layout(); !sameLeafDimensions(got, wantValue.layout) {
				t.Fatalf("%s layout = %+v, Swift oracle %+v", leaf.name, got, wantValue.layout)
			}
			gotBytes := unsafe.Slice((*byte)(value.Pointer()), wantValue.layout.Size)
			if !bytes.Equal(gotBytes, wantValue.bytes) {
				t.Fatalf("%s bytes = %x, Swift oracle %x", leaf.swiftValue, gotBytes, wantValue.bytes)
			}

			// The consumer returns its result indirectly into an sret buffer
			// whose size is only knowable from the opaque type descriptor.
			// Resolving that descriptor and computing the layout is what a
			// symbol lookup cannot do: a plan naming an exported symbol with
			// the wrong result shape passes dlsym and fails here.
			gotResult, err := indirectLeafResultLayout(a, *leaf.modifier)
			if err != nil {
				return err
			}
			if !sameLeafDimensions(gotResult, wantResult) {
				t.Fatalf("%s result layout = %+v, Swift oracle %+v", leaf.swiftModifier, gotResult, wantResult)
			}

			view, err := a.EmptyView()
			if err != nil {
				return err
			}
			out, err := leaf.apply(view)
			if err != nil {
				return err
			}
			return out.Close()
		}); err != nil {
			t.Fatal(err)
		}
	})
}

// sameLeafDimensions compares the three quantities the Swift oracle reports.
// The remaining Layout fields are not observable from MemoryLayout, so the
// oracle carries zero for them and comparing whole structs would fail on a
// value that is in fact correct.
func sameLeafDimensions(got, want swiftruntime.Layout) bool {
	return got.Size == want.Size && got.Stride == want.Stride && got.Alignment == want.Alignment
}

func indirectLeafMutation(t *testing.T, leaf indirectLeaf) {
	t.Helper()
	t.Run("getter", func(t *testing.T) {
		indirectLeafMutationCall(t, leaf, leaf.getter, leaf.getterSymbol, leaf.getterMarker)
	})
	t.Run("consumer", func(t *testing.T) {
		indirectLeafMutationCall(t, leaf, leaf.modifier, leaf.consumerSymbol, leaf.consumerMarker)
	})
}

// indirectLeafMutationCall fabricates one call's symbol and requires the leaf
// to fail naming that symbol. Each tooth passes a marker unique to its own
// mutation, so the getter tooth cannot be satisfied by the consumer's failure
// or the other way round.
func indirectLeafMutationCall(t *testing.T, leaf indirectLeaf, spec *s1CallSpec, symbol, marker string) {
	t.Helper()
	if !strings.Contains(symbol, marker) {
		t.Fatalf("marker %q is not part of fabricated symbol %q", marker, symbol)
	}
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			requireLeafThread(t, leaf)
			control, err := a.EmptyView()
			if err != nil {
				return err
			}
			out, err := leaf.apply(control)
			if err != nil {
				t.Fatalf("null control: %v", err)
			}
			if err := out.Close(); err != nil {
				return err
			}

			view, err := a.EmptyView()
			if err != nil {
				return err
			}
			saved := *spec
			spec.Plan.Symbol = symbol
			defer func() { *spec = saved }()

			if _, err := leaf.apply(view); err == nil {
				t.Fatalf("%s mutation unexpectedly passed", marker)
			} else if !strings.Contains(err.Error(), marker) {
				t.Fatalf("mutation failed before its assertion: %v", err)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
}

// requireLeafThread fails a @MainActor leaf that is not on the main thread.
//
// SwiftUI.View.glassEffectTransition is @MainActor @preconcurrency. That
// isolation is compile-time only and carries no ABI difference -- the consumer
// IR is byte-identical to the nonisolated submitLabel and toolbarRole
// consumers -- but calling it off the main thread is a documented hazard in
// this repo, and the observed failure was a hang rather than an error. A
// deliberate off-main control would therefore assert a timeout, which is the
// least attributable failure there is, so it is deliberately NOT built here.
// This check makes the same mistake fail immediately and by name instead.
func requireLeafThread(t testT, leaf indirectLeaf) {
	if leaf.mainThreadOnly && !mainThread() {
		t.Fatalf("%s is @MainActor and this goroutine is not on the main thread", leaf.swiftModifier)
	}
}

func indirectLeafResultLayout(a *App, modifier s1CallSpec) (swiftruntime.Layout, error) {
	view, err := a.rt.ProtocolBySymbol(s1ProtocolView)
	if err != nil {
		return swiftruntime.Layout{}, err
	}
	any, err := a.rt.TypeByMangledName(s1TypeAnyView)
	if err != nil {
		return swiftruntime.Layout{}, err
	}
	witness, ok := any.Conformance(view)
	if !ok {
		return swiftruntime.Layout{}, fmt.Errorf("AnyView does not conform to View")
	}
	descriptor, err := a.rt.Symbol(modifier.Descriptor)
	if err != nil {
		return swiftruntime.Layout{}, err
	}
	typ, err := a.rt.OpaqueType(descriptor, []uintptr{any.Pointer(), witness}, 0)
	if err != nil {
		return swiftruntime.Layout{}, err
	}
	return typ.Layout(), nil
}

type indirectLeafValue struct {
	layout swiftruntime.Layout
	bytes  []byte
}

func indirectLeafSwiftOracle(t *testing.T, leaf indirectLeaf) (indirectLeafValue, swiftruntime.Layout) {
	t.Helper()
	if _, err := exec.LookPath("swiftc"); err != nil {
		t.Fatalf("swiftc is not installed: %v", err)
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "main.swift")
	program := fmt.Sprintf(`import SwiftUI
let value = %s
let bytes = withUnsafeBytes(of: value) { raw in
    raw.map { String(format: "%%02x", $0) }.joined()
}
let modified = AnyView(EmptyView()).%s(value)
print("value \(MemoryLayout<%s>.size) \(MemoryLayout<%s>.stride) \(MemoryLayout<%s>.alignment) \(bytes)")
print("result \(MemoryLayout.size(ofValue: modified)) \(MemoryLayout.stride(ofValue: modified)) \(MemoryLayout.alignment(ofValue: modified))")
`, leaf.swiftValue, leaf.swiftModifier, leaf.swiftType, leaf.swiftType, leaf.swiftType)
	if err := os.WriteFile(source, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "oracle")
	cmd := exec.Command("swiftc", "-Onone", "-target", "arm64-apple-macos26.0", source, "-o", exe)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile Swift oracle for %s: %v: %s", leaf.name, err, out)
	}
	out, err := exec.Command(exe).CombinedOutput()
	if err != nil {
		t.Fatalf("run Swift oracle for %s: %v: %s", leaf.name, err, out)
	}
	fields := strings.Fields(string(out))
	if len(fields) != 9 || fields[0] != "value" || fields[5] != "result" {
		t.Fatalf("parse Swift oracle for %s: %q", leaf.name, out)
	}
	value := indirectLeafValue{
		layout: swiftruntime.Layout{
			Size:      parseIndirectLeafUint(t, fields[1]),
			Stride:    parseIndirectLeafUint(t, fields[2]),
			Alignment: parseIndirectLeafUint(t, fields[3]),
		},
	}
	value.bytes = make([]byte, len(fields[4])/2)
	for i := range value.bytes {
		b, err := strconv.ParseUint(fields[4][2*i:2*i+2], 16, 8)
		if err != nil {
			t.Fatalf("parse Swift oracle byte for %s: %v", leaf.name, err)
		}
		value.bytes[i] = byte(b)
	}
	result := swiftruntime.Layout{
		Size:      parseIndirectLeafUint(t, fields[6]),
		Stride:    parseIndirectLeafUint(t, fields[7]),
		Alignment: parseIndirectLeafUint(t, fields[8]),
	}
	return value, result
}

func parseIndirectLeafUint(t *testing.T, value string) uintptr {
	t.Helper()
	n, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		t.Fatalf("parse Swift oracle integer %q: %v", value, err)
	}
	return uintptr(n)
}
