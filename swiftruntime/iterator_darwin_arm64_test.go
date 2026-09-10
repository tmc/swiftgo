//go:build darwin && arm64

package swiftruntime_test

import (
	"path/filepath"
	"runtime"
	"testing"

	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// TestIteratorAssociatedTypeAndNext exercises a handwritten runtime boundary.
// It does not change swiftgen's admission of associated-type return values.
func TestIteratorAssociatedTypeAndNext(t *testing.T) {
	dir, err := fixturebuild.BuildAs("iteratorprobe", filepath.Join("testdata", "iterator.swift"))
	if err != nil {
		fixturebuild.SkipOrFail(t, "iterator fixture: %v", err)
		return
	}
	rt := open(t)
	if err := rt.Load(filepath.Join(dir, "libiteratorprobe.dylib")); err != nil {
		t.Fatal(err)
	}
	symbol := func(t testing.TB, name string) uintptr {
		t.Helper()
		p, err := rt.Symbol(name)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	invoke := func(t testing.TB, fn, self, result uintptr, words ...uintptr) swiftcall.Result {
		t.Helper()
		args := make([]swiftcall.Arg, len(words))
		for i, word := range words {
			args[i] = swiftcall.Int(word)
		}
		got, err := swiftcall.Invoke(fn, self, result, args)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	protocol, err := rt.ProtocolBySymbol("$sStMp") // Swift.IteratorProtocol
	if err != nil {
		t.Fatal(err)
	}
	base := symbol(t, "$sStTL")
	elementDescriptor := symbol(t, "$s7ElementStTl")
	nextDescriptor := symbol(t, "$sSt4next7ElementQzSgyFTq")
	// Tq names a requirement descriptor, not a callable entry point. The TL
	// base is biased to account for the conformance word in the witness table.
	if nextDescriptor < base || (nextDescriptor-base)%protocolRequirementSize != 0 {
		t.Fatal("invalid next requirement offset")
	}
	nextIndex := int((nextDescriptor - base) / protocolRequirementSize)
	if nextIndex < 1 || nextIndex > 16 {
		t.Fatalf("next witness index = %d, outside measured bounds", nextIndex)
	}
	associatedType := symbol(t, "swift_getAssociatedTypeWitness")
	count := symbol(t, "$s13iteratorprobe12destroyCountSiyF")
	type observation struct{ state, value int }
	type iteratorCase struct {
		element, initialize, read string
		reference                 bool
	}
	integers := iteratorCase{
		element:    "SiSg",
		initialize: "$s13iteratorprobe14initializeIntsyySpys16IndexingIteratorVySaySiSgGGG_SbtF",
		read:       "$s13iteratorprobe7readIntySi_SitSPySiSgSgGF",
	}
	items := iteratorCase{
		element:    "13iteratorprobe4ItemC",
		initialize: "$s13iteratorprobe15initializeItemsyySpys16IndexingIteratorVySayAA4ItemCGGG_SbtF",
		read:       "$s13iteratorprobe8readItemySi_SitSPyAA0C0CSgGF",
		reference:  true,
	}
	tests := []struct {
		name     string
		iterator iteratorCase
		empty    bool
		want     []observation
	}{
		{"Int?/empty", integers, true, []observation{{0, 0}, {0, 0}}},
		{"Int?/values", integers, false, []observation{{2, -21}, {1, 0}, {2, 34}, {0, 0}, {0, 0}}},
		{"Item/empty", items, true, []observation{{0, 0}, {0, 0}}},
		{"Item/values", items, false, []observation{{2, -21}, {2, 34}, {0, 0}, {0, 0}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			getType := func(name string) swiftruntime.Type {
				t.Helper()
				typ, err := rt.TypeByMangledName(name)
				if err != nil {
					t.Fatal(err)
				}
				return typ
			}
			owned := func(typ swiftruntime.Type) *swiftruntime.ManagedValue {
				t.Helper()
				v, err := swiftruntime.NewManagedValue(typ)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := v.Destroy(); err != nil {
						t.Error(err)
					}
				})
				return v
			}
			element := getType(tt.iterator.element)
			iteratorType := getType("s16IndexingIteratorVySay" + tt.iterator.element + "GG")
			witness, ok := iteratorType.Conformance(protocol)
			if !ok {
				t.Fatal("IteratorProtocol conformance not found")
			}
			// The compiler emits this five-word Swift CC call and a two-word
			// MetadataResponse. Request 0 asks for complete metadata.
			metadata := invoke(t, associatedType, 0, 0, 0, witness, iteratorType.Pointer(), base, elementDescriptor)
			if metadata.R1 != element.Pointer() || metadata.R2 != 0 {
				t.Fatalf("Element metadata = (%#x, %d), want (%#x, complete)", metadata.R1, metadata.R2, element.Pointer())
			}
			qualified, err := rt.IteratorProtocolWitness(iteratorType)
			if err != nil {
				t.Fatal(err)
			}
			if got := qualified.Element().Pointer(); got != element.Pointer() {
				t.Fatalf("qualified Element metadata = %#x, want %#x", got, element.Pointer())
			}
			next := witnessWord(witness, nextIndex)
			if next == 0 {
				t.Fatal("nil next witness")
			}
			before := invoke(t, count, 0, 0).R1
			iterator := owned(iteratorType)
			var empty uintptr
			if tt.empty {
				empty = 1
			}
			invoke(t, symbol(t, tt.iterator.initialize), 0, 0, uintptr(iterator.Pointer()), empty)
			iterator.SetInitialized()
			results := make([]*swiftruntime.ManagedValue, 0, len(tt.want))
			read := symbol(t, tt.iterator.read)
			observe := func(v *swiftruntime.ManagedValue) observation {
				got := invoke(t, read, 0, 0, uintptr(v.Pointer()))
				runtime.KeepAlive(v)
				return observation{int(got.R1), int(got.R2)}
			}
			for i, want := range tt.want {
				// The qualified helper invokes the same generic witness: its
				// Optional<Element> result is indirect in x8 and the trailing
				// arguments are Self metadata and Self's witness table.
				result, err := qualified.Next(iterator)
				if err != nil {
					t.Fatal(err)
				}
				present, err := qualified.Present(result)
				if err != nil {
					t.Fatal(err)
				}
				if wantPresent := want.state != 0; present != wantPresent {
					t.Errorf("next %d present = %t, want %t", i, present, wantPresent)
				}
				runtime.KeepAlive(iterator)
				if got := observe(result); got != want {
					t.Errorf("next %d = %+v, want %+v", i, got, want)
				}
				results = append(results, result)
			}
			if err := iterator.Destroy(); err != nil {
				t.Fatal(err)
			}
			// Yielded values own their references independently of the iterator.
			if got := invoke(t, count, 0, 0).R1; got != before {
				t.Errorf("destroyed yielded item early: count %d, want %d", got, before)
			}
			for i, result := range results {
				if got := observe(result); got != tt.want[i] {
					t.Errorf("result %d after iterator destruction = %+v, want %+v", i, got, tt.want[i])
				}
				if err := result.Destroy(); err != nil {
					t.Fatal(err)
				}
			}
			want := before
			if tt.iterator.reference && !tt.empty {
				want += 2
			}
			if got := invoke(t, count, 0, 0).R1; got != want {
				t.Errorf("final destroy count = %d, want %d", got, want)
			}
		})
	}
}
