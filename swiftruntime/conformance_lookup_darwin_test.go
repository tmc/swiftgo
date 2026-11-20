//go:build darwin && arm64

package swiftruntime_test

import (
	"strings"
	"testing"
	"time"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
)

// Mangled symbols the conformance-lookup measurements work from. A protocol
// descriptor is the Mp symbol; a type's metadata comes from its Ma accessor.
const (
	symShapesProtocol   = "$s12swiftfixture19SwiftwitnessyShapesMp"
	symTwoProtocol      = "$s12swiftfixture16SwiftwitnessxTwoMp"
	symCarrierProtocol  = "$s12swiftfixture20SwiftwitnessyCarrierMp"
	symImplAccessor     = "$s12swiftfixture17SwiftwitnessyImplVMa"
	symBoxAccessor      = "$s12swiftfixture16SwiftwitnessyBoxVMa"
	symNonConfAccessor  = "$s12swiftfixture25SwiftwitnessyNonConformerVMa"
	symXImplAccessor    = "$s12swiftfixture17SwiftwitnessxImplVMa"
	symShapesTable      = "$s12swiftfixture17SwiftwitnessyImplVAA0B6ShapesAAWP"
	symBoxTwoTable      = "$s12swiftfixture16SwiftwitnessyBoxVyxGAA16SwiftwitnessxTwoAAWP"
	symCarrierConfDescr = "$s12swiftfixture16SwiftwitnessyBoxVyxGAA0B7CarrierA2A16SwiftwitnessxTwoRzlMc"
)

// conformsToProtocol2 returns libswiftCore's swift_conformsToProtocol2.
func conformsToProtocol2(t *testing.T) uintptr {
	t.Helper()
	// A no-cgo test binary need not have loaded Swift before this test.
	handle, err := dl.Dlopen(fixtureLib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("load conformance fixture: %v", err)
	}
	fn, err := dl.Dlsym(handle, "swift_conformsToProtocol2")
	if err != nil {
		t.Skipf("swift_conformsToProtocol2 not exported: %v", err)
	}
	return fn
}

// typeMetadata calls a type metadata accessor. The first word is a
// MetadataRequest; zero asks for a complete, blocking response. Generic
// arguments follow it, one register each, which is the layout for a type with
// at most three generic parameters.
func typeMetadata(t *testing.T, accessor string, generics ...uintptr) uintptr {
	t.Helper()
	fn := fixtureSymbol(t, accessor)
	var args [7]uintptr
	for i, g := range generics {
		args[i+1] = g
	}
	meta, _, _, _, err := swiftcall.Call(fn, 0, &args, len(generics)+1)
	if err != nil {
		t.Fatalf("metadata accessor %s: %v", accessor, err)
	}
	if meta == 0 {
		t.Fatalf("metadata accessor %s returned nil", accessor)
	}
	return meta
}

// lookupConformance calls swift_conformsToProtocol2 with the two arguments in
// x0 and x1 and nothing meaningful in the self register, and returns the
// witness table and the error register the call left behind.
func lookupConformance(t *testing.T, fn, metadata, protocol, self uintptr) (table, swiftErr uintptr) {
	t.Helper()
	args := [7]uintptr{metadata, protocol}
	r1, _, _, e, err := swiftcall.Call(fn, self, &args, 2)
	if err != nil {
		t.Fatalf("swift_conformsToProtocol2: %v", err)
	}
	return r1, e
}

// TestConformsToProtocol2Signature settles the shape of
// swift_conformsToProtocol2 by calling it, rather than by reading about it.
//
// The claim under test is that it takes (Metadata*, ProtocolDescriptor*) in
// that order and returns the witness table. Order is not self-evident: both
// arguments are pointers, so a swapped pair type-checks and merely misbehaves.
// The answer is checked against the address the WP symbol resolves to, which is
// an independently-known correct table, so a plausible non-nil return cannot
// pass.
func TestConformsToProtocol2Signature(t *testing.T) {
	fn := conformsToProtocol2(t)
	meta := typeMetadata(t, symImplAccessor)
	proto := fixtureSymbol(t, symShapesProtocol)
	want := fixtureSymbol(t, symShapesTable)

	table, swiftErr := lookupConformance(t, fn, meta, proto, 0)
	if table != want {
		t.Errorf("swift_conformsToProtocol2 = %#x, want the witness table %s at %#x", table, symShapesTable, want)
	}
	if swiftErr != 0 {
		t.Errorf("error register = %#x after the call, want 0", swiftErr)
	}
}

// TestConformsToProtocol2IgnoresTheSelfRegister checks that the function does
// not read the swiftself register, which a SWIFT_CC(swift) entry point with a
// swiftself parameter would.
//
// This is the strongest observation available from a call site. For a signature
// of two pointer arguments and a pointer result the C and Swift conventions
// agree on x0, x1 and x0, so a successful call cannot by itself tell them
// apart. What it can tell is that no argument is being read out of x20 or
// returned through x21: garbage in the self register changes nothing, and the
// error register comes back clear.
func TestConformsToProtocol2IgnoresTheSelfRegister(t *testing.T) {
	fn := conformsToProtocol2(t)
	meta := typeMetadata(t, symImplAccessor)
	proto := fixtureSymbol(t, symShapesProtocol)

	clean, _ := lookupConformance(t, fn, meta, proto, 0)
	dirty, swiftErr := lookupConformance(t, fn, meta, proto, 0xfeedfacecafebeef)
	if clean != dirty {
		t.Errorf("self register changed the answer: %#x with 0, %#x with garbage", clean, dirty)
	}
	if swiftErr != 0 {
		t.Errorf("error register = %#x, want 0", swiftErr)
	}
}

// TestConformsToProtocol2ReportsAbsence checks that a conformance that does not
// exist comes back as nil rather than as a wrong table.
//
// A positive case alone would not test this: the interesting failure is a
// lookup that returns something for a type that conforms to nothing. Three
// kinds of absence are covered — a fixture type with no conformances at all, a
// stdlib type that has many conformances but not this one, and a conditional
// conformance whose condition is unmet, which is the only one of the three the
// runtime cannot answer from the conformance record alone.
func TestConformsToProtocol2ReportsAbsence(t *testing.T) {
	fn := conformsToProtocol2(t)
	intMeta, err := dl.Dlsym(dl.RTLD_DEFAULT, "$sSiN")
	if err != nil {
		t.Skipf("Swift.Int metadata not exported: %v", err)
	}

	tests := []struct {
		name     string
		metadata uintptr
		protocol string
	}{
		{"type with no conformances", typeMetadata(t, symNonConfAccessor), symShapesProtocol},
		{"stdlib type, unrelated protocol", intMeta, symShapesProtocol},
		{"conditional conformance, condition unmet", typeMetadata(t, symBoxAccessor, intMeta), symCarrierProtocol},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			table, swiftErr := lookupConformance(t, fn, tt.metadata, fixtureSymbol(t, tt.protocol), 0)
			if table != 0 {
				t.Errorf("lookup returned %#x, want nil", table)
			}
			if swiftErr != 0 {
				t.Errorf("error register = %#x, want 0", swiftErr)
			}
		})
	}
}

// TestConformsToProtocol2OnGenericTypes measures what a lookup on a fully
// instantiated generic type actually yields.
//
// It is not one answer. An unconditional conformance whose witnesses need
// nothing from the generic argument hands back the WP symbol itself, shared by
// every instantiation; a conditional conformance, which must store the
// element's own witness table, yields a table that is neither the WP symbol nor
// inside the image, and that is stable across repeated lookups. Both are
// checked, because a rule derived from either one alone is wrong about the
// other.
//
// There is no third case for an *uninstantiated* pattern: the first argument is
// a Metadata*, and an uninstantiated generic type has no metadata to pass.
func TestConformsToProtocol2OnGenericTypes(t *testing.T) {
	fn := conformsToProtocol2(t)
	intMeta, err := dl.Dlsym(dl.RTLD_DEFAULT, "$sSiN")
	if err != nil {
		t.Skipf("Swift.Int metadata not exported: %v", err)
	}
	stringMeta, err := dl.Dlsym(dl.RTLD_DEFAULT, "$sSSN")
	if err != nil {
		t.Skipf("Swift.String metadata not exported: %v", err)
	}

	t.Run("unconditional conformance is shared across instantiations", func(t *testing.T) {
		proto := fixtureSymbol(t, symTwoProtocol)
		pattern := fixtureSymbol(t, symBoxTwoTable)
		boxInt, _ := lookupConformance(t, fn, typeMetadata(t, symBoxAccessor, intMeta), proto, 0)
		boxString, _ := lookupConformance(t, fn, typeMetadata(t, symBoxAccessor, stringMeta), proto, 0)
		if boxInt == 0 || boxString == 0 {
			t.Fatalf("lookup failed: Box<Int> = %#x, Box<String> = %#x", boxInt, boxString)
		}
		if boxInt != boxString {
			t.Errorf("Box<Int> table %#x and Box<String> table %#x differ; the conformance was expected to be shared", boxInt, boxString)
		}
		if boxInt != pattern {
			t.Errorf("Box<Int> table = %#x, want the emitted symbol %#x", boxInt, pattern)
		}
	})

	t.Run("conditional conformance is instantiated and cached", func(t *testing.T) {
		proto := fixtureSymbol(t, symCarrierProtocol)
		elem := typeMetadata(t, symXImplAccessor)
		first, _ := lookupConformance(t, fn, typeMetadata(t, symBoxAccessor, elem), proto, 0)
		second, _ := lookupConformance(t, fn, typeMetadata(t, symBoxAccessor, elem), proto, 0)
		if first == 0 {
			t.Fatal("Box<SwiftwitnessxImpl> : SwiftwitnessyCarrier lookup returned nil")
		}
		if first != second {
			t.Errorf("repeated lookup returned %#x then %#x; the table is not cached", first, second)
		}
		// Word 0 of any witness table is its conformance descriptor. Checking
		// it here proves the instantiated table has the same layout as an
		// emitted one, so the index arithmetic applies to it unchanged.
		if got, want := witnessWord(first, 0), fixtureSymbol(t, symCarrierConfDescr); got != want {
			t.Errorf("instantiated table word 0 = %#x, want conformance descriptor %#x", got, want)
		}
	})
}

// TestConditionalConformanceHasNoWitnessTableSymbol records why the lookup
// function is needed at all rather than being a convenience over dlsym.
//
// SwiftwitnessyBox's conditional conformance to SwiftwitnessyCarrier emits a
// conformance descriptor but no witness table symbol, because the table does
// not exist until some instantiation asks for it. If this ever changes, the
// claim that a conformance can be unreachable by name is no longer true and
// this test says so.
//
// Two things are checked, because either alone is worthless. dlsym must fail
// for the mangling the conformance would use — after a control symbol from the
// same image has been shown to resolve, so that a failure is absence and not an
// unloaded library. And the image's whole symbol table must hold no protocol
// witness table symbol naming this conformance, which does not depend on
// guessing the mangling right.
func TestConditionalConformanceHasNoWitnessTableSymbol(t *testing.T) {
	// Load the fixture and prove RTLD_DEFAULT reaches its witness tables.
	fixtureSymbol(t, symBoxTwoTable)
	if _, err := dl.Dlsym(dl.RTLD_DEFAULT, symBoxTwoTable); err != nil {
		t.Fatalf("control symbol %s does not resolve, so a missing symbol below would prove nothing: %v", symBoxTwoTable, err)
	}

	const symbol = "$s12swiftfixture16SwiftwitnessyBoxVyxGAA0B7CarrierA2A16SwiftwitnessxTwoRzlWP"
	if addr, err := dl.Dlsym(dl.RTLD_DEFAULT, symbol); err == nil {
		t.Errorf("%s resolved to %#x; a conditional conformance was expected to emit no table symbol", symbol, addr)
	}

	// conformance is the substring every mangling of this conformance shares:
	// the generic Box, the Carrier protocol, and the SwiftwitnessxTwo
	// constraint. A witness table symbol ends in WP.
	const conformance = "0B7CarrierA2A16SwiftwitnessxTwoRzl"
	for name := range nmAddresses(t) {
		if strings.Contains(name, conformance) && strings.HasSuffix(name, "WP") {
			t.Errorf("the image exports %s; the conditional conformance was expected to emit no witness table", name)
		}
	}
}

// TestConformsToProtocol2CachesNegativeAnswers times a first lookup for a pair
// the process has never asked about against repeated lookups of the same pair.
//
// A miss must scan the conformance records of every loaded image, so an
// uncached miss is expensive; the claim is that the answer is then remembered,
// making a repeated miss as cheap as a hit. The test asserts only the shape of
// that claim — a repeated miss costs no more than a repeated hit, and far less
// than the first miss — because absolute times are machine- and load-dependent.
// The margins are wide for the same reason; this is a claim about orders of
// magnitude, not about nanoseconds.
func TestConformsToProtocol2CachesNegativeAnswers(t *testing.T) {
	if testing.Short() {
		t.Skip("timing measurement")
	}
	fn := conformsToProtocol2(t)
	// This pair is queried nowhere else in the suite, so the first lookup below
	// really is the first one this process makes. Reusing a pair another test
	// touched would time a cache hit and call it a first miss.
	proto := fixtureSymbol(t, symCarrierProtocol)
	missing := typeMetadata(t, symNonConfAccessor)
	present := typeMetadata(t, symBoxAccessor, typeMetadata(t, symXImplAccessor))

	// The very first lookup of this pair in this process.
	start := time.Now()
	if table, _ := lookupConformance(t, fn, missing, proto, 0); table != 0 {
		t.Fatalf("expected a miss, got %#x", table)
	}
	firstMiss := time.Since(start)

	// Warm both cache entries and measure across interleaved rounds taking the
	// minimum per-call duration so a single OS scheduling preemption under
	// parallel `go test ./...` load does not skew miss vs hit.
	batchMean := func(metadata uintptr) time.Duration {
		const batch = 4000
		start := time.Now()
		for range batch {
			lookupConformance(t, fn, metadata, proto, 0)
		}
		return time.Since(start) / batch
	}
	var repeatMiss, repeatHit time.Duration
	for round := range 5 {
		m := batchMean(missing)
		h := batchMean(present)
		if round == 0 || m < repeatMiss {
			repeatMiss = m
		}
		if round == 0 || h < repeatHit {
			repeatHit = h
		}
	}
	t.Logf("first miss %v, repeated miss %v, repeated hit %v", firstMiss, repeatMiss, repeatHit)

	if repeatMiss >= firstMiss {
		t.Errorf("repeated miss %v is not cheaper than the first miss %v; no negative cache is apparent", repeatMiss, firstMiss)
	}
	if repeatMiss > 4*repeatHit {
		t.Errorf("repeated miss %v is much dearer than a repeated hit %v; misses may not be cached the same way", repeatMiss, repeatHit)
	}
}
