//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTypeLowerMutationTeeth is the gate over the receiver property lowerings
// of docs/specs/type-lowering-long-tail-2026-09-03.md. Each case is a way a
// lowering could read the wrong registers while every symbol still resolves,
// every plan still validates and the package still compiles, and each is
// caught by TestTypeLowerProperties, the fixture gate that reads every
// admitted type in both directions against values the fixture fixes, or by
// TestDifferential, which compares the same getters against Swift.
//
// The runner is [runTypeLowerTeeth]: null control first, then one fresh
// generation per case, rewritten inside the one function the case names
// through [mutateGenFunc], re-read from disk, and its child go test required
// to reach the gate and fail it.
func TestTypeLowerMutationTeeth(t *testing.T) {
	runTypeLowerTeeth(t, []typeLowerMutation{
		{
			// TL-1. THE INT? TAG WORD IS NOT READ.
			//
			// An Int has no spare bits, so .none travels as a tag
			// of 1 in x1 beside a payload of 0 in x0. A getter that
			// reads x0 alone answers Optional(0) where Swift answers
			// nil, which is what the tag-word optional was measured
			// to distinguish.
			name:   "the Int? tag word is not read",
			gate:   "TestTypeLowerProperties",
			header: "func (v *TlxOptInt) Signed() (OptionalInt, error) {",
			old:    "return OptionalIntFromTag(result.R1, result.R2), nil",
			new:    "return OptionalIntFromTag(result.R1, 0), nil",
		},
		{
			// TL-2. THE INT? PAYLOAD IS TAKEN FROM THE TAG REGISTER.
			//
			// The .none direction still reads nil, so only a .some
			// read against a fixed value sees this: the payload
			// becomes the tag's 0 where Swift answers 21.
			name:   "the Int? payload is taken from the tag register",
			gate:   "TestTypeLowerProperties",
			header: "func (v *TlxOptInt) Always() (OptionalInt, error) {",
			old:    "return OptionalIntFromTag(result.R1, result.R2), nil",
			new:    "return OptionalIntFromTag(result.R2, result.R2), nil",
		},
		{
			// TL-8. THE BOOL? NONE IS READ FROM A TAG WORD.
			//
			// A Bool? is one word: .none is the byte 2 in x0 and x1
			// carries nothing. A reader treating it as a tag-word
			// optional takes .none from x1, finds whatever the
			// callee left there (not 1 on this fixture), and
			// answers Optional(false) for never and for signed on
			// -3 where Swift answers nil. Both never rows and the
			// signed.none row go red; the falsifier of the
			// spare-bit claim is this arm staying GREEN.
			name:   "the Bool? none is read from a tag word",
			gate:   "TestTypeLowerProperties",
			header: "func (v *TlxOptBool) Never() (OptionalBool, error) {",
			old:    "return OptionalBoolFromSpare(result.R1), nil",
			new:    "return OptionalBool{Value: result.R1&1 != 0, Some: result.R2&0xff != 1}, nil",
		},
		{
			// TL-9. THE BOOL? NONE IS ANSWERED AS SOME(FALSE).
			//
			// The .none byte is compared against 0 instead of 2, so
			// never reads nil where Swift answers... nil still
			// (byte 2 is not 0, so it becomes .some(false)) and
			// falsy's byte 0 becomes .none. The falsy row is what
			// separates the two: Swift answers Optional(false) and
			// the mutated reader answers nil.
			name:   "the Bool? none is answered as some(false)",
			gate:   "TestTypeLowerProperties",
			header: "func OptionalBoolFromSpare(w uintptr) OptionalBool {",
			old:    "if w&0xff == 2 {",
			new:    "if w&0xff == 0 {",
		},
		{
			// TL-10. THE DOUBLE? PAYLOAD IS READ FROM D0.
			//
			// The prediction this slice set out with: payload in
			// d0, tag in x0. The getter writes the bits into x0 and
			// leaves d0 alone, so a reader of d0 answers whatever
			// v0 last held (the fixture's a * 1.5 computed there,
			// or a stale value) and a tag read from x0 sees the
			// bits of 4.5 (low byte 0) as .some and 0.0's zero word
			// as .some too, but never's x0 = 0 as .some(0.0) where
			// Swift answers nil. RED is the refutation of the
			// prediction; this arm staying GREEN would have been
			// the falsifier of the measurement.
			name:   "the Double? payload is read from d0",
			gate:   "TestTypeLowerProperties",
			header: "func (v *TlxOptFloat) Never() (OptionalFloat64, error) {",
			old:    "return OptionalFloat64FromTag(result.R1, result.R2), nil",
			new:    "return OptionalFloat64FromTag(result.F[0][0], result.R1), nil",
		},
		{
			// TL-11. THE DOUBLE? TAG WORD IS NOT READ.
			//
			// Reading x0 alone answers Optional(0.0) for never and
			// for signed on -3 where Swift answers nil.
			name:   "the Double? tag word is not read",
			gate:   "TestTypeLowerProperties",
			header: "func (v *TlxOptFloat) Signed() (OptionalFloat64, error) {",
			old:    "return OptionalFloat64FromTag(result.R1, result.R2), nil",
			new:    "return OptionalFloat64FromTag(result.R1, 0), nil",
		},
		{
			// TL-12. THE DOUBLE? PAYLOAD WORD IS CONVERTED, NOT BIT-CAST.
			//
			// float64(lo) turns the bit pattern of 4.5
			// (0x4012000000000000) into 4.6e18 where Swift answers
			// 4.5. zero and never still agree, so only a .some row
			// against a fixed value sees this.
			name:   "the Double? payload word is converted, not bit-cast",
			gate:   "TestTypeLowerProperties",
			header: "func OptionalFloat64FromTag(lo, tag uintptr) OptionalFloat64 {",
			old:    "Value: math.Float64frombits(uint64(lo))",
			new:    "Value: float64(lo)",
		},
		{
			// TL-13. THE FLOAT? TAG IS READ FROM X1.
			//
			// A Float? is one packed word; x1 carries nothing. A
			// reader taking the tag from x1 as a tag-word optional
			// would answer .some for halfNever (x1 is not 1 on this
			// fixture) where Swift answers nil.
			name:   "the Float? tag is read from x1",
			gate:   "TestTypeLowerProperties",
			header: "func (v *TlxOptFloat) HalfNever() (OptionalFloat32, error) {",
			old:    "return OptionalFloat32FromWord(result.R1), nil",
			new:    "return OptionalFloat32{Value: math.Float32frombits(uint32(result.R1)), Some: result.R2&0xff != 1}, nil",
		},
		{
			// TL-14. THE FLOAT? TAG IS READ FROM THE LOW BYTE.
			//
			// The tag is byte 4. Reading byte 0 sees the low byte of
			// the Float's bits: 0 for 1.5 (0x3fc00000), so halfNever's
			// 1<<32 reads as .some(0.0) where Swift answers nil.
			name:   "the Float? tag is read from the low byte",
			gate:   "TestTypeLowerProperties",
			header: "func OptionalFloat32FromWord(w uintptr) OptionalFloat32 {",
			old:    "if (w>>32)&0xff == 1 {",
			new:    "if w&0xff == 1 {",
		},
		{
			// TL-3. THE STRING? NIL TEST READS THE COUNT WORD.
			//
			// .none is two zero words, but so is the count-and-flags
			// word of .some(""): only the object word, which carries
			// a discriminator even for an empty String, tells them
			// apart. A reader testing x0 answers nil where Swift
			// answers Optional("").
			name:   "the String? nil test reads the count word",
			gate:   "TestTypeLowerProperties",
			header: "func (v *TlxOptString) Empty() (OptionalString, error) {",
			old:    "if result.R2 == 0 {",
			new:    "if result.R1 == 0 {",
		},
		{
			// TL-4. THE STRING? NONE IS ANSWERED AS SOME.
			//
			// The object word is read and found zero, and the reader
			// still reports a present value: Optional("") where
			// Swift answers nil.
			name:   "the String? none is answered as some",
			gate:   "TestTypeLowerProperties",
			header: "func (v *TlxOptString) Never() (OptionalString, error) {",
			old:    "return OptionalString{}, nil\n\t}",
			new:    "return OptionalString{Some: true}, nil\n\t}",
		},
		{
			// TL-5. THE FLOAT SETTER PASSES THE BITS IN X0.
			//
			// The callee reads s0, which the setter never wrote, so
			// the stored Float is whatever s0 last held and the
			// readback disagrees with the value written.
			name:   "the Float setter passes the bits in x0",
			gate:   "TestTypeLowerProperties",
			header: "func (v *TlxFloat) SetRatio(x float32) error {",
			old:    "swiftcall.Float(uint64(math.Float32bits(x)))",
			new:    "swiftcall.Int(uintptr(math.Float32bits(x)))",
		},
		{
			// TL-6. THE FLOAT SETTER WIDENS TO A DOUBLE.
			//
			// A Double's low 32 bits are what s0 reads, and for 2.5
			// and -1.25 they are zero: the Swift side stores 0.
			name:   "the Float setter widens to a Double",
			gate:   "TestTypeLowerProperties",
			header: "func (v *TlxFloat) SetRatio(x float32) error {",
			old:    "swiftcall.Float(uint64(math.Float32bits(x)))",
			new:    "swiftcall.Float(math.Float64bits(float64(x)))",
		},
		{
			// TL-7. THE FLOAT GETTER READS D0 AS A DOUBLE.
			//
			// A Float return writes s0 and zeroes the rest of v0,
			// so the word read as a Double is a denormal that
			// narrows to 0 where Swift answers 0.75.
			name:   "the Float getter reads d0 as a Double",
			gate:   "TestTypeLowerProperties",
			header: "func (v *TlxFloat) Ratio() (float32, error) {",
			old:    "return math.Float32frombits(uint32(result.F[0][0])), nil",
			new:    "return float32(math.Float64frombits(uint64(result.F[0][0]))), nil",
		},
	})
}

// A typeLowerMutation is one way a property lowering could be wrong: old is
// rewritten to new inside the generated function that begins with header.
type typeLowerMutation struct {
	name   string
	gate   string
	header string
	old    string
	new    string
}

// runTypeLowerTeeth applies each mutation to a freshly generated copy of the
// fixture package and requires the named gate to go red.
func runTypeLowerTeeth(t *testing.T, mutations []typeLowerMutation) {
	t.Helper()
	// Null control, first and always: every case below reads a red gate as
	// evidence, and that reading is valid only if a green one was
	// reachable from the same generated package.
	_, control := generate(t)
	ok, out := runDifferential(t, control)
	if !ok {
		t.Fatalf("null control RED: the unmutated generated package does not pass its own tests, so no mutation below proves anything:\n%s", out)
	}
	for _, m := range mutations {
		if !strings.Contains(out, "--- PASS: "+m.gate) {
			t.Fatalf("null control: %s did not pass in the unmutated package, so a red one after the mutation would prove nothing:\n%s", m.gate, out)
		}
	}

	before := liveTreeDigest(t)
	for _, m := range mutations {
		t.Run(m.name, func(t *testing.T) {
			_, dir := generate(t)
			path := filepath.Join(dir, "swiftfixture.gen.go")
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			mutated := mutateGenFunc(t, string(src), m.header, m.old, m.new)
			if err := os.WriteFile(path, []byte(mutated), 0o644); err != nil {
				t.Fatal(err)
			}
			// Read the artifact back before believing a survivor: a
			// rewrite that never landed makes an untested lowering
			// look tested.
			check, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(check), m.new) {
				t.Fatalf("mutation %q is not in the file on disk", m.new)
			}
			ok, out := runDifferential(t, dir)
			if ok {
				t.Fatalf("the generated package still passed against a mutated lowering, so %s has no teeth:\n%s", m.gate, out)
			}
			if differentialNeverRan(out) {
				t.Fatalf("the mutated package produced no result, so this is a build error rather than a caught mutation:\n%s", out)
			}
			if !strings.Contains(out, "=== RUN   "+m.gate) {
				t.Fatalf("the mutated package failed before %s ran:\n%s", m.gate, out)
			}
			if strings.Contains(out, "--- SKIP: "+m.gate) {
				t.Fatalf("%s skipped in the mutated package, and a skip is not a pass:\n%s", m.gate, out)
			}
			if strings.Contains(out, "--- FAIL: "+m.gate) {
				t.Logf("caught by an assertion in %s", m.gate)
			} else {
				t.Logf("caught by a fault during %s, not by an assertion", m.gate)
			}
		})
	}
	if after := liveTreeDigest(t); after != before {
		t.Fatalf("the live tree changed while the teeth ran; a mutation escaped its throwaway directory")
	}
}
