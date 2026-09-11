//go:build darwin && arm64

package swiftruntime_test

import (
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftruntime"
)

// The single-payload enum witnesses, over the two payload shapes an Optional of
// a resilient type takes.
//
// F1 measured, on DEV against this fixture and on H27 against CoreAI's own
// types, that the nil encoding of Optional<T> is decided by T's extra
// inhabitants and is not predictable from T's size or from its resilience. Two
// resilient structs of this fixture are the controlled variation:
//
//   - ResilientPoint is two Ints. It has no extra inhabitants, so Optional
//     needs a tag byte of its own past the payload and the whole value grows.
//   - T2bxOwnedValue is one class reference. The null pointer is an extra
//     inhabitant, so Optional is exactly the payload's size and .none is that
//     null.
//
// The consequence a binding has to survive is the one asserted last: over the
// same all-zero bytes the two answer OPPOSITELY. A caller that hard-coded "all
// zero means nil" reports a fabricated ResilientPoint(0, 0) as nil; one that
// hard-coded "the tag byte lives past the payload" reads whatever follows an
// eight-byte class reference. Only the payload type's own
// getEnumTagSinglePayload witness answers for both.
const (
	mangledOptResilientPoint   = "$s12swiftfixture14ResilientPointVSg"
	mangledOptT2bxOwnedValue   = "$s12swiftfixture14T2bxOwnedValueVSg"
	mangledResilientPointNamed = "$s12swiftfixture14ResilientPointV"
	mangledT2bxOwnedValueNamed = "$s12swiftfixture14T2bxOwnedValueV"
)

// f1Payload is one payload shape and what the measurement says about it.
type f1Payload struct {
	name string
	// mangledSelf and mangledOpt name the payload type and Optional of it
	// to the runtime. Both are resolved by mangled name rather than through
	// a metadata accessor symbol, because Optional has no accessor of its
	// own: it is a generic of the standard library, instantiated on demand.
	mangledOpt    string
	mangledSelf   string
	spareBit      bool // .none is an extra inhabitant of the payload
	zeroReadsNone bool // an all-zero buffer reads as .none
}

var f1Payloads = []f1Payload{
	{
		name:        "swiftfixture.ResilientPoint (two Ints, no extra inhabitants)",
		mangledOpt:  mangledOptResilientPoint,
		mangledSelf: mangledResilientPointNamed, spareBit: false, zeroReadsNone: false,
	},
	{
		name:        "swiftfixture.T2bxOwnedValue (one class reference)",
		mangledOpt:  mangledOptT2bxOwnedValue,
		mangledSelf: mangledT2bxOwnedValueNamed, spareBit: true, zeroReadsNone: true,
	},
}

// TestF1SinglePayloadWitnessesOverTwoPayloadShapes runs both witnesses over both
// shapes and requires the encodings to differ in the ways the measurement found.
func TestF1SinglePayloadWitnessesOverTwoPayloadShapes(t *testing.T) {
	rt := open(t)
	if err := rt.Load(fixtureLib); err != nil {
		t.Fatalf("load fixture: %v", err)
	}
	for _, p := range f1Payloads {
		t.Run(p.name, func(t *testing.T) {
			payload, err := rt.TypeByMangledName(p.mangledSelf)
			if err != nil {
				t.Fatalf("payload metadata %s: %v", p.mangledSelf, err)
			}
			opt, err := rt.TypeByMangledName(p.mangledOpt)
			if err != nil {
				t.Fatalf("optional metadata %s: %v", p.mangledOpt, err)
			}
			pl, ol := payload.Layout(), opt.Layout()
			t.Logf("%s: size %d stride %d xi %d; Optional: size %d stride %d xi %d",
				payload.Name(), pl.Size, pl.Stride, pl.ExtraInhabitants, ol.Size, ol.Stride, ol.ExtraInhabitants)

			// The shape claim, read off the value witness tables
			// rather than assumed from the field list.
			if p.spareBit {
				if ol.Size != pl.Size {
					t.Fatalf("Optional is %d bytes over a %d-byte payload; a spare-bit optional is the payload's own size",
						ol.Size, pl.Size)
				}
				if ol.ExtraInhabitants != pl.ExtraInhabitants-1 {
					t.Fatalf("Optional reports %d extra inhabitants over a payload with %d; .none consumes exactly one",
						ol.ExtraInhabitants, pl.ExtraInhabitants)
				}
			} else {
				if ol.Size <= pl.Size {
					t.Fatalf("Optional is %d bytes over a %d-byte payload; a payload with no extra inhabitants needs a tag byte of its own",
						ol.Size, pl.Size)
				}
				if pl.ExtraInhabitants != 0 {
					t.Fatalf("the payload reports %d extra inhabitants; this case is the no-spare-bits one", pl.ExtraInhabitants)
				}
			}

			// The witnesses, run over a buffer poisoned first so that
			// a witness that wrote nothing cannot read back as a
			// correct answer.
			mv, err := swiftruntime.NewManagedValue(opt)
			if err != nil {
				t.Fatalf("NewManagedValue: %v", err)
			}
			defer mv.Discard()
			buf := unsafe.Slice((*byte)(mv.Pointer()), ol.Stride)
			for i := range buf {
				buf[i] = 0xAA
			}
			// storeEnumTagSinglePayload and getEnumTagSinglePayload
			// are the PAYLOAD's witnesses, not the Optional's, and
			// numEmptyCases is one because Optional has one case
			// carrying nothing.
			if err := payload.StoreSinglePayloadTag(mv.Pointer(), 1, 1); err != nil {
				t.Fatalf("StoreSinglePayloadTag(.none): %v", err)
			}
			noneBytes := append([]byte(nil), buf...)
			tag, err := payload.SinglePayloadTag(mv.Pointer(), 1)
			if err != nil {
				t.Fatalf("SinglePayloadTag: %v", err)
			}
			t.Logf(".none written over poison reads tag %d, bytes % x", tag, noneBytes)
			if tag != 1 {
				t.Fatalf("the buffer the store witness wrote .none into reads tag %d, want 1", tag)
			}

			// Where the discriminator lives, or does not.
			if p.spareBit {
				if ol.Stride != pl.Stride {
					t.Fatalf("Optional stride %d differs from the payload's %d, so there is room for a tag byte this shape does not have",
						ol.Stride, pl.Stride)
				}
				for i, b := range noneBytes {
					if b != 0 {
						t.Fatalf(".none byte %d is %#x, want 0: for a class payload .none is the null pointer", i, b)
					}
				}
			} else {
				if noneBytes[pl.Size] == 0 {
					t.Fatalf(".none leaves byte %d (just past the payload) zero, so the tag byte the measurement found is not there", pl.Size)
				}
				for i := 0; i < int(pl.Size); i++ {
					if noneBytes[i] != 0 {
						t.Fatalf(".none payload byte %d is %#x, want 0: the store witness zeroes the payload, which is why the payload bytes cannot discriminate", i, noneBytes[i])
					}
				}
			}

			// The trap. Over the same all-zero bytes the two shapes
			// answer opposite ways, so neither "zero is nil" nor
			// "zero is a value" is a rule a caller may hold.
			zeroed, err := swiftruntime.NewManagedValue(opt)
			if err != nil {
				t.Fatalf("NewManagedValue: %v", err)
			}
			defer zeroed.Discard()
			zeroTag, err := payload.SinglePayloadTag(zeroed.Pointer(), 1)
			if err != nil {
				t.Fatalf("SinglePayloadTag over zeroes: %v", err)
			}
			wantZeroTag := uint32(0)
			if p.zeroReadsNone {
				wantZeroTag = 1
			}
			t.Logf("an all-zero buffer reads tag %d (%s)", zeroTag, map[bool]string{true: ".none", false: ".some"}[zeroTag == 1])
			if zeroTag != wantZeroTag {
				t.Fatalf("an all-zero buffer reads tag %d, want %d: the polarity of the zero reading is the fact this test exists to pin",
					zeroTag, wantZeroTag)
			}
		})
	}

	// The two rows disagree, and that disagreement is the whole finding. It
	// is asserted here as well as row by row, because a future edit that
	// made both rows agree would leave every assertion above passing.
	if f1Payloads[0].zeroReadsNone == f1Payloads[1].zeroReadsNone {
		t.Fatal("both payload shapes are recorded with the same zero-buffer polarity, so this test no longer shows that the polarity is a property of the payload")
	}
}
