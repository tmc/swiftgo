// Copied into the generated package by the swiftgen tests. It is not
// generated: the three integers it discriminates between are the fixture's
// own, so it is the fixture's gate over the generated conformance machinery
// rather than something swiftgen can write for an arbitrary module.
//
// What it gates is the one thing a passing differential cannot say. The
// differential runs the presence side only, because the absence side does not
// compile in Swift: t1cxUnit(swiftfixture.T1cxBox<Swift.Int>.self) is a type
// error, which is exactly what "the conformance does not hold" means. So the
// absence side is run here, against the same runtime query the presence side
// uses, and a gate that only ever ran the presence side would not be able to
// tell a real conditional lookup from an unconditional one.

package swiftfixture

import (
	"strings"
	"testing"
)

// The three integers this file tells apart, read off
// internal/fixture/fixture.swift: T1cxElem.unit() is 41, T1cxBox<T>.unit() is
// T.unit() * 1000 + 7 under the conditional conformance, and T1cxBox.tag() is
// 555 under the unconditional conformance to the other protocol.
//
// They are three different numbers on purpose. The fixture family this
// replaces could not tell a wrong witness table from the right one:
// SwiftwitnessyBox.zeta and SwiftwitnessxImpl.zeta both compute base + 44 and
// both read base at offset 0, so handing the callee the wrong one of the two
// returned the exactly correct answer.
const (
	t1cElemUnit = 41
	t1cBoxUnit  = 41007
	t1cBoxTag   = 555
)

// t1cTagDescriptor is the protocol T1cxBox conforms to unconditionally. No
// binding needs it, so the generated handle does not resolve it and this file
// asks for it itself; it exists to give the wrong-witness case a table of the
// right shape holding the wrong function.
const t1cTagDescriptor = "$s12swiftfixture7T1cxTagMp"

// t1cStaticMetadata is the metadata symbol a generic nominal would have if it
// had one. It mangles; the image does not export it.
const t1cStaticMetadata = "$s12swiftfixture7T1cxBoxVN"

// t1cMetadata acquires one instantiated nominal's metadata through the plans
// the generator emitted, in the dependency order it emitted them in.
func t1cMetadataOfBoxOfInt(t *testing.T) uintptr {
	t.Helper()
	inner, err := planMetadataSwiftInt.Execute(lib.symMetadataSwiftInt, 0, 0, nil)
	if err != nil {
		t.Fatalf("metadata for Swift.Int: %v", err)
	}
	md, err := planMetadataSwiftfixtureT1cxBoxOfSwiftInt.Execute(
		lib.symMetadataSwiftfixtureT1cxBoxOfSwiftInt, 0, 0, nil, inner.R1)
	if err != nil {
		t.Fatalf("metadata for swiftfixture.T1cxBox<Swift.Int>: %v", err)
	}
	return md.R1
}

func t1cMetadataOfElem(t *testing.T) uintptr {
	t.Helper()
	md, err := planMetadataSwiftfixtureT1cxElem.Execute(lib.symMetadataSwiftfixtureT1cxElem, 0, 0, nil)
	if err != nil {
		t.Fatalf("metadata for swiftfixture.T1cxElem: %v", err)
	}
	return md.R1
}

func t1cMetadataOfBoxOfElem(t *testing.T) uintptr {
	t.Helper()
	md, err := planMetadataSwiftfixtureT1cxBoxOfSwiftfixtureT1cxElem.Execute(
		lib.symMetadataSwiftfixtureT1cxBoxOfSwiftfixtureT1cxElem, 0, 0, nil, t1cMetadataOfElem(t))
	if err != nil {
		t.Fatalf("metadata for swiftfixture.T1cxBox<swiftfixture.T1cxElem>: %v", err)
	}
	return md.R1
}

// TestT1cInstantiatedMetadataIsNotASymbol is the control the metadata half
// rests on. Acquiring metadata through an accessor proves nothing about
// instantiation if the answer is a symbol the image exports anyway, so this
// requires that it is not, and that the accessor's answer depends on the
// generic argument and repeats for the same one.
func TestT1cInstantiatedMetadataIsNotASymbol(t *testing.T) {
	requireImage(t)
	if addr, err := lib.image.Symbol(t1cStaticMetadata); err == nil {
		t.Fatalf("the image exports %s at %#x; a generic nominal with a static metadata symbol makes the accessor call indistinguishable from a dlsym, so nothing below is evidence of instantiation",
			t1cStaticMetadata, addr)
	}
	boxOfInt, boxOfElem := t1cMetadataOfBoxOfInt(t), t1cMetadataOfBoxOfElem(t)
	if boxOfInt == 0 || boxOfElem == 0 {
		t.Fatalf("an accessor returned nil metadata: T1cxBox<Swift.Int> = %#x, T1cxBox<T1cxElem> = %#x", boxOfInt, boxOfElem)
	}
	if boxOfInt == boxOfElem {
		t.Fatalf("T1cxBox<Swift.Int> and T1cxBox<swiftfixture.T1cxElem> are both %#x; the accessor is not reading its generic argument", boxOfInt)
	}
	if again := t1cMetadataOfBoxOfInt(t); again != boxOfInt {
		t.Errorf("T1cxBox<Swift.Int> is %#x and then %#x; the runtime is expected to cache an instantiation, and two answers mean this package would have to", boxOfInt, again)
	}
}

// TestT1cConditionalConformanceBothSides is the gate of record.
//
// A conditional conformance is only proved by running both sides. The presence
// side acquires the table and calls through it, and the differential compares
// the answer against Swift. The absence side runs the same query for a
// substitution whose condition does not hold and requires a named refusal:
// swift_conformsToProtocol answers nil rather than a wrong table, and passing
// that nil on would hand the callee whatever it found in x2 — the
// specification's section 3.2, a plausible integer and no fault.
func TestT1cConditionalConformanceBothSides(t *testing.T) {
	requireImage(t)
	t.Run("the condition holds", func(t *testing.T) {
		md := t1cMetadataOfBoxOfElem(t)
		wt, err := lib.witness(md, lib.protoSwiftfixtureT1cxUnit,
			"swiftfixture.T1cxBox<swiftfixture.T1cxElem>", "swiftfixture.T1cxUnit")
		if err != nil {
			t.Fatalf("T1cxElem conforms to T1cxUnit, so T1cxBox<T1cxElem> conforms conditionally; the query refused it: %v", err)
		}
		if wt == 0 {
			t.Fatal("the query reported a conformance and returned a nil table")
		}
		got, err := lib.T1cxUnitOfT1cxBoxOfT1cxElem()
		if err != nil {
			t.Fatal(err)
		}
		if got != t1cBoxUnit {
			t.Errorf("t1cxUnit<T1cxBox<T1cxElem>>() = %d, want %d", got, t1cBoxUnit)
		}
	})

	t.Run("the condition does not hold", func(t *testing.T) {
		md := t1cMetadataOfBoxOfInt(t)
		if md == 0 {
			t.Fatal("the absence side never got as far as instantiating the metadata, so the conformance query below did not run")
		}
		wt, err := lib.witness(md, lib.protoSwiftfixtureT1cxUnit,
			"swiftfixture.T1cxBox<Swift.Int>", "swiftfixture.T1cxUnit")
		if err == nil {
			t.Fatalf("the query returned table %#x for T1cxBox<Swift.Int>; Swift.Int does not conform to T1cxUnit, so the conditional conformance does not hold and there is no table to return", wt)
		}
		if wt != 0 {
			t.Errorf("the query refused and still returned %#x", wt)
		}
		const want = "swiftfixture.T1cxBox<Swift.Int> does not conform to swiftfixture.T1cxUnit"
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal is %q, which does not name the absent conformance: want a message containing %q", err, want)
		}
	})
}

// TestT1cWrongWitnessIsObservable is what makes the presence side mean
// anything. It calls one entry point three times with the same metadata and
// three different witness tables, and requires three different answers.
//
// None of the three faults. That is the point: a wrong witness table is not a
// crash, it is another function of the right shape, and the only thing that
// separates the right answer from the two wrong ones is the integer.
func TestT1cWrongWitnessIsObservable(t *testing.T) {
	requireImage(t)
	box := t1cMetadataOfBoxOfElem(t)
	elem := t1cMetadataOfElem(t)

	conditional, err := lib.witness(box, lib.protoSwiftfixtureT1cxUnit,
		"swiftfixture.T1cxBox<swiftfixture.T1cxElem>", "swiftfixture.T1cxUnit")
	if err != nil {
		t.Fatal(err)
	}
	element, err := lib.witness(elem, lib.protoSwiftfixtureT1cxUnit,
		"swiftfixture.T1cxElem", "swiftfixture.T1cxUnit")
	if err != nil {
		t.Fatal(err)
	}
	tag, err := lib.runtime.ProtocolBySymbol(t1cTagDescriptor)
	if err != nil {
		t.Fatalf("protocol descriptor %s: %v", t1cTagDescriptor, err)
	}
	unconditional, err := lib.witness(box, tag,
		"swiftfixture.T1cxBox<swiftfixture.T1cxElem>", "swiftfixture.T1cxTag")
	if err != nil {
		t.Fatal(err)
	}
	if conditional == element || conditional == unconditional || element == unconditional {
		t.Fatalf("two of the three tables are the same address — conditional %#x, element %#x, unconditional %#x — so calling with each proves nothing",
			conditional, element, unconditional)
	}

	cases := []struct {
		name    string
		witness uintptr
		want    int
	}{
		{"the conditional table for T1cxBox<T1cxElem> : T1cxUnit", conditional, t1cBoxUnit},
		{"the element's own table, T1cxElem : T1cxUnit", element, t1cElemUnit},
		{"the unconditional table for the other protocol, T1cxBox : T1cxTag", unconditional, t1cBoxTag},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, err := planT1cxUnitOfT1cxBoxOfT1cxElem.Execute(
				lib.symT1cxUnitOfT1cxBoxOfT1cxElem, 0, 0, nil, box, box, c.witness)
			if err != nil {
				t.Fatal(err)
			}
			if int(r.R1) != c.want {
				t.Errorf("with %s the call returns %d, want %d", c.name, int(r.R1), c.want)
			}
		})
	}
}
