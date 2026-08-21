//go:build darwin && arm64

package swiftgen

import (
	"testing"

	"github.com/tmc/swiftgo/swiftruntime"
)

// The value-witness table as a layout oracle for the shape table.
//
// Every width and alignment in shape.go is a number somebody wrote down. The
// Swift runtime will state the same numbers for any type it can instantiate
// metadata for, and it will do it from a mangled name alone: no compiler, no
// generated Swift source, no image of ours loaded. That makes it an oracle
// this package can consult in-process, in microseconds, over composed types
// nobody declared anywhere.
//
// What an oracle is good for is bounded, and the bound matters more than the
// mechanism. A VWT can prove a lowering WRONG. It cannot prove one right: it
// answers about the value's storage, and a calling convention is about how
// that storage is passed, which is a separate measurement. Every use below is
// a refutation or a recorded divergence, never a licence.
//
// TestVWTOracleAnswersComposedManglings is the mechanism, with a negative
// control. TestVWTOracleRefutesTupleWidthAndAlign is what it found.

// vwtWant is one mangled type and the layout the runtime is expected to state.
type vwtWant struct {
	mangled string
	name    string
	size    uintptr
	stride  uintptr
	align   uintptr
}

// vwtGround is measured ground truth on DEV, arm64, macOS 26. The point of
// writing it down rather than computing it is that these are the numbers the
// shape table is checked against; if the runtime ever states something else,
// that is a finding about the host and it must not be absorbed silently.
var vwtGround = []vwtWant{
	{"Si", "Swift.Int", 8, 8, 8},
	{"Sf", "Swift.Float", 4, 4, 4},
	{"Sb", "Swift.Bool", 1, 1, 1},
	{"SS", "Swift.String", 16, 16, 8},
	{"s4Int8V", "Swift.Int8", 1, 1, 1},

	// Composed with no declaration anywhere. Nothing in this repo, and
	// nothing in the stdlib's own source, declares Array<(Int, Double)>;
	// the runtime instantiates its metadata on demand from the mangling.
	{"SaySiG", "Swift.Array<Swift.Int>", 8, 8, 8},
	{"SaySi_SdtG", "Swift.Array<(Swift.Int, Swift.Double)>", 8, 8, 8},
	{"SiSgSg", "Swift.Optional<Swift.Optional<Swift.Int>>", 10, 16, 8},
	{"SDySSSiG", "Swift.Dictionary<Swift.String, Swift.Int>", 8, 8, 8},

	// The tuples. These are the rows the shape table gets wrong; see
	// TestVWTOracleRefutesTupleWidthAndAlign.
	{"Si_Sdt", "(Swift.Int, Swift.Double)", 16, 16, 8},
	{"Sf_Sft", "(Swift.Float, Swift.Float)", 8, 8, 4},
	{"s4Int8V_s4Int8Vt", "(Swift.Int8, Swift.Int8)", 2, 2, 1},
	{"Sb_Sbt", "(Swift.Bool, Swift.Bool)", 2, 2, 1},
	{"s5Int32V_s5Int32Vt", "(Swift.Int32, Swift.Int32)", 8, 8, 4},
	{"Sf_Sf_Sftt", "(Swift.Float, (Swift.Float, Swift.Float))", 12, 12, 4},
	{"SS_SSt", "(Swift.String, Swift.String)", 32, 32, 8},
}

// vwtNotAType is a well-formed-looking mangling the runtime declines. It is
// the negative control, and it is what makes a green run above evidence: a
// lookup that answered for everything would be answering for nothing.
const vwtNotAType = "yycXA"

func TestVWTOracleAnswersComposedManglings(t *testing.T) {
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("open runtime: %v", err)
	}
	defer rt.Close()

	for _, w := range vwtGround {
		typ, err := rt.TypeByMangledName(w.mangled)
		if err != nil {
			t.Errorf("%s: %v", w.mangled, err)
			continue
		}
		if got := typ.Name(); got != w.name {
			t.Errorf("%s: name %q, want %q", w.mangled, got, w.name)
		}
		l := typ.Layout()
		if l.Size != w.size || l.Stride != w.stride || l.Alignment != w.align {
			t.Errorf("%s (%s): size=%d stride=%d align=%d, want size=%d stride=%d align=%d",
				w.mangled, w.name, l.Size, l.Stride, l.Alignment, w.size, w.stride, w.align)
		}
	}

	// The control. Without it this test passes by finding nothing.
	if _, err := rt.TypeByMangledName(vwtNotAType); err == nil {
		t.Fatalf("%q resolved to a type; the oracle answers for manglings that "+
			"name nothing, so every result above is unevidenced", vwtNotAType)
	}
}

// TestVWTOracleRefutesTupleWidthAndAlign records a REFUTATION, not a passing
// property. shape.go builds every tuple with a hardcoded width 8 and align 8:
//
//	return shape{kind: shapeTuple, width: 8, align: 8, words: words, ...}
//
// The runtime disagrees for every tuple whose elements are narrower than a
// word. (Float, Float) is size 8 align 4; (Int8, Int8) is size 2 align 1.
//
// The scope of the error is narrower than the numbers suggest, and stating
// that scope is the point of this test rather than deleting the constants:
//
//   - In REGISTERS the hardcoded pair is never read. alloc.place drives the
//     register path off s.words, and a homogeneous tuple's words are the sum
//     of its elements', so (Float, Float) correctly takes two float registers.
//     Every tuple swiftgen currently binds goes this way.
//   - On the STACK it is read, at shape.go:1072-1075, which aligns the slot to
//     s.align and advances by s.width*s.words. For (Float, Float) that
//     reserves 16 bytes at 8-alignment where the value is 8 bytes at
//     4-alignment.
//
// [LIMIT] Whether that divergence changes any byte a Swift callee reads is
// UNMEASURED. Swift explodes tuple arguments, so the stack path may never see
// a tuple as a unit, and AAPCS64 slot rules may absorb the over-alignment. A
// VWT states storage, not convention, and cannot settle it. What is settled is
// that the two numbers do not describe the value, so nothing may cite them as
// measured.
//
// This test fails if the divergence disappears. That is deliberate: if someone
// fixes the lowering, the fix must come with the call-level measurement this
// comment says is missing, and deleting a recorded refutation is not evidence.
func TestVWTOracleRefutesTupleWidthAndAlign(t *testing.T) {
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("open runtime: %v", err)
	}
	defer rt.Close()

	// The hardcoded pair from shape.go's tuple arm.
	const shapeTupleWidth, shapeTupleAlign uintptr = 8, 8

	narrow := []string{"Sf_Sft", "s4Int8V_s4Int8Vt", "Sb_Sbt", "s5Int32V_s5Int32Vt"}
	for _, m := range narrow {
		typ, err := rt.TypeByMangledName(m)
		if err != nil {
			t.Fatalf("%s: %v", m, err)
		}
		l := typ.Layout()
		if l.Alignment == shapeTupleAlign && l.Size == shapeTupleWidth {
			t.Errorf("%s (%s): runtime now agrees with the hardcoded width=%d "+
				"align=%d. The recorded refutation is gone. If the lowering was "+
				"fixed, this test must be replaced by the call-level "+
				"measurement, not by a green run",
				m, typ.Name(), shapeTupleWidth, shapeTupleAlign)
		}
		if l.Alignment >= shapeTupleAlign {
			t.Errorf("%s (%s): align %d, expected a sub-word alignment; this "+
				"type was chosen because its elements are narrower than a word",
				m, typ.Name(), l.Alignment)
		}
	}

	// The other half of the refutation: a tuple of word-wide elements DOES
	// match the hardcoded pair, which is why the constants survived review.
	// Without this row the finding reads as "tuples are wrong" rather than
	// "tuples of narrow elements are wrong".
	typ, err := rt.TypeByMangledName("Si_Sit")
	if err != nil {
		t.Fatalf("Si_Sit: %v", err)
	}
	if l := typ.Layout(); l.Alignment != shapeTupleAlign {
		t.Errorf("(Int, Int): align %d, want %d; the hardcoded alignment is "+
			"correct for word-wide elements and that is the case the table was "+
			"written from", l.Alignment, shapeTupleAlign)
	}
}
