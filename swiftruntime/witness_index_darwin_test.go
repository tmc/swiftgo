//go:build darwin && arm64

package swiftruntime_test

import (
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
)

// protocolRequirementSize is sizeof(ProtocolRequirement) on a 64-bit target: a
// 4-byte ProtocolRequirementFlags followed by a 4-byte relative pointer union
// (swift/include/swift/ABI/Metadata.h:1849-1858). The compiler derives the same
// divisor at lib/IRGen/GenProto.cpp:4642-4651.
const protocolRequirementSize = 8

// witnessIndex computes a protocol requirement's index in a witness table from
// two symbols resolved at run time: the protocol's requirements base descriptor
// (mangling suffix TL) and the requirement's method descriptor (suffix Tq).
//
// No WitnessTableFirstRequirementOffset is added here. The base descriptor
// symbol is emitted already biased by -WitnessTableFirstRequirementOffset
// (lib/IRGen/GenMeta.cpp:1068-1076), so the plain difference is the witness
// table index. This differs from the runtime's own arithmetic at
// stdlib/public/runtime/Metadata.cpp:6609, which subtracts from the *first
// requirement* rather than from the base descriptor and therefore must add the
// offset back.
func witnessIndex(t *testing.T, protocol, requirement string) int {
	t.Helper()
	base := fixtureSymbol(t, protocol+"TL")
	req := fixtureSymbol(t, requirement+"Tq")
	if req < base {
		t.Fatalf("requirement %s (%#x) precedes base %sTL (%#x)", requirement, req, protocol, base)
	}
	delta := req - base
	if delta%protocolRequirementSize != 0 {
		t.Fatalf("requirement offset %d is not a multiple of %d", delta, protocolRequirementSize)
	}
	return int(delta / protocolRequirementSize)
}

// witnessWord reads the word at index i of a witness table.
func witnessWord(table uintptr, i int) uintptr {
	return *(*uintptr)(unsafe.Add(nil, table+uintptr(i)*unsafe.Sizeof(uintptr(0))))
}

// implMetadata returns type metadata for SwiftwitnessxImpl.
func implMetadata(t *testing.T) uintptr {
	t.Helper()
	fn := fixtureSymbol(t, "$s12swiftfixture17SwiftwitnessxImplVMa")
	args := [7]uintptr{0} // MetadataRequest: complete, non-blocking
	meta, _, _, _, err := swiftcall.Call(fn, 0, &args, 1)
	if err != nil {
		t.Fatalf("metadata accessor: %v", err)
	}
	if meta == 0 {
		t.Fatal("metadata accessor returned nil")
	}
	return meta
}

// callWitness invokes a protocol witness read out of a witness table.
//
// A witness thunk has convention(witness_method): the self value arrives by
// address in the swiftself register, and Self metadata and the Self witness
// table are ordinary leading arguments. Verified by reading the IR swiftc emits
// for a minimal protocol:
//
//	define swiftcc i64 @"...TW"(ptr noalias swiftself %0, ptr %Self, ptr %SelfWitnessTable)
func callWitness(t *testing.T, fn, metadata, table uintptr, base int64) int64 {
	t.Helper()
	self := base
	var pin runtime.Pinner
	defer pin.Unpin()
	pin.Pin(&self)

	args := [7]uintptr{metadata, table}
	r1, _, _, _, err := swiftcall.Call(fn, uintptr(unsafe.Pointer(&self)), &args, 2)
	if err != nil {
		t.Fatalf("witness call: %v", err)
	}
	runtime.KeepAlive(&self)
	return int64(r1)
}

// callDirect invokes SwiftwitnessxImpl's compiled non-witness entry point for a
// method, so a witness result can be compared against what Swift itself
// produces for the same receiver. SwiftwitnessxImpl is resilient, so self
// arrives by address in the swiftself register just as it does for a witness.
func callDirect(t *testing.T, symbol string, base int64) int64 {
	t.Helper()
	fn := fixtureSymbol(t, symbol)
	self := base
	var pin runtime.Pinner
	defer pin.Unpin()
	pin.Pin(&self)

	r1, _, _, _, err := swiftcall.Call(fn, uintptr(unsafe.Pointer(&self)), nil, 0)
	if err != nil {
		t.Fatalf("Call(%s): %v", symbol, err)
	}
	runtime.KeepAlive(&self)
	return int64(r1)
}

// TestWitnessIndexIsComputableFromSymbols proves a protocol requirement's index
// in a witness table is derivable at run time from two dlsym-able symbols, with
// no compiled Swift and no literal index.
//
// Resolution alone would prove nothing: a wrong stride or an off-by-one lands
// inside the table and returns a plausible integer. So every computed index is
// used to read a word, that word is called, and the result is compared against
// the same method called through Swift's own compiled direct entry point. Three
// requirements are checked because a single one at index 1 hides both error
// modes, and two protocols because one layout is not a rule.
func TestWitnessIndexIsComputableFromSymbols(t *testing.T) {
	const base int64 = 7
	meta := implMetadata(t)

	tests := []struct {
		name      string
		protocol  string
		witness   string // protocol witness table symbol
		reqs      []string
		directs   []string
		wantIndex []int
	}{
		{
			name:     "three requirements",
			protocol: "$s12swiftfixture18SwiftwitnessxThree",
			witness:  "$s12swiftfixture17SwiftwitnessxImplVAA0B5ThreeAAWP",
			reqs: []string{
				"$s12swiftfixture18SwiftwitnessxThreeP5firstSiyF",
				"$s12swiftfixture18SwiftwitnessxThreeP6secondSiyF",
				"$s12swiftfixture18SwiftwitnessxThreeP5thirdSiyF",
			},
			directs: []string{
				"$s12swiftfixture17SwiftwitnessxImplV5firstSiyF",
				"$s12swiftfixture17SwiftwitnessxImplV6secondSiyF",
				"$s12swiftfixture17SwiftwitnessxImplV5thirdSiyF",
			},
			wantIndex: []int{1, 2, 3},
		},
		{
			name:     "second protocol on the same type",
			protocol: "$s12swiftfixture16SwiftwitnessxTwo",
			witness:  "$s12swiftfixture17SwiftwitnessxImplVAA0B3TwoAAWP",
			reqs: []string{
				"$s12swiftfixture16SwiftwitnessxTwoP4zetaSiyF",
				"$s12swiftfixture16SwiftwitnessxTwoP5alphaSiyF",
			},
			directs: []string{
				"$s12swiftfixture17SwiftwitnessxImplV4zetaSiyF",
				"$s12swiftfixture17SwiftwitnessxImplV5alphaSiyF",
			},
			wantIndex: []int{1, 2},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			table := fixtureSymbol(t, tt.witness)
			seen := make(map[uintptr]bool)
			for i, req := range tt.reqs {
				idx := witnessIndex(t, tt.protocol, req)
				if idx != tt.wantIndex[i] {
					t.Errorf("index of %s = %d, want %d", req, idx, tt.wantIndex[i])
				}
				fn := witnessWord(table, idx)
				if fn == 0 {
					t.Fatalf("witness table word %d is nil", idx)
				}
				if seen[fn] {
					t.Fatalf("index %d yields a witness already seen; indices are not distinct", idx)
				}
				seen[fn] = true

				got := callWitness(t, fn, meta, table, base)
				want := callDirect(t, tt.directs[i], base)
				if got != want {
					t.Errorf("witness at index %d returned %d, Swift's direct entry returned %d", idx, got, want)
				}
			}
		})
	}
}

// TestWitnessTableWordZeroIsTheConformanceDescriptor pins the one leading word
// the index arithmetic assumes. If a future toolchain grew the header, the
// computed indices would all shift and every witness call would land one slot
// early; this test fails first and says why.
func TestWitnessTableWordZeroIsTheConformanceDescriptor(t *testing.T) {
	tests := []struct{ table, descriptor string }{
		{"$s12swiftfixture17SwiftwitnessxImplVAA0B5ThreeAAWP", "$s12swiftfixture17SwiftwitnessxImplVAA0B5ThreeAAMc"},
		{"$s12swiftfixture17SwiftwitnessxImplVAA0B3TwoAAWP", "$s12swiftfixture17SwiftwitnessxImplVAA0B3TwoAAMc"},
	}
	for _, tt := range tests {
		table := fixtureSymbol(t, tt.table)
		want := fixtureSymbol(t, tt.descriptor)
		if got := witnessWord(table, 0); got != want {
			t.Errorf("%s word 0 = %#x, want conformance descriptor %#x", tt.table, got, want)
		}
	}
}

// TestWitnessIndexMatchesLinkedWitnessSymbol checks the computed slot against
// the address the linker gave the protocol witness thunk, independently of
// calling it. Calling proves the slot behaves right; this proves it *is* the
// symbol the demangled name says it should be, so a witness that happened to
// forward correctly could not pass by accident.
func TestWitnessIndexMatchesLinkedWitnessSymbol(t *testing.T) {
	table := fixtureSymbol(t, "$s12swiftfixture17SwiftwitnessxImplVAA0B5ThreeAAWP")
	staticAddrs := nmAddresses(t)

	// The dylib is mapped at a slide the loader chose; recover it from a symbol
	// whose run-time address is already known.
	tableStatic, ok := staticAddrs["_$s12swiftfixture17SwiftwitnessxImplVAA0B5ThreeAAWP"]
	if !ok {
		t.Fatal("witness table symbol absent from nm output")
	}
	slide := table - tableStatic

	thunks := []struct {
		req    string
		symbol string
	}{
		{"$s12swiftfixture18SwiftwitnessxThreeP5firstSiyF", "_$s12swiftfixture17SwiftwitnessxImplVAA0B5ThreeA2aDP5firstSiyFTW"},
		{"$s12swiftfixture18SwiftwitnessxThreeP6secondSiyF", "_$s12swiftfixture17SwiftwitnessxImplVAA0B5ThreeA2aDP6secondSiyFTW"},
		{"$s12swiftfixture18SwiftwitnessxThreeP5thirdSiyF", "_$s12swiftfixture17SwiftwitnessxImplVAA0B5ThreeA2aDP5thirdSiyFTW"},
	}
	for _, th := range thunks {
		static, ok := staticAddrs[th.symbol]
		if !ok {
			t.Fatalf("witness thunk %s absent from nm output", th.symbol)
		}
		idx := witnessIndex(t, "$s12swiftfixture18SwiftwitnessxThree", th.req)
		if got, want := witnessWord(table, idx), static+slide; got != want {
			t.Errorf("word %d = %#x, want %s at %#x", idx, got, th.symbol, want)
		}
	}
}

// TestDarwinStdlibWitnessTablesAreAbsolute checks that a witness table in the
// shipping stdlib holds whole pointers rather than the 32-bit relative offsets
// TargetRelativeWitnessTable uses.
//
// The distinction matters because the index arithmetic is the same in both
// modes but the dereference is not, and nothing at run time announces which
// mode a dylib was built in. Word 0 is the conformance descriptor, so an
// absolute table's first word equals the address the Mc symbol resolves to,
// while a relative table's would be a small signed displacement.
func TestDarwinStdlibWitnessTablesAreAbsolute(t *testing.T) {
	table, err := dl.Dlsym(dl.RTLD_DEFAULT, "$sSiSQsWP")
	if err != nil {
		t.Skipf("Swift.Int : Swift.Equatable witness table not exported: %v", err)
	}
	descriptor, err := dl.Dlsym(dl.RTLD_DEFAULT, "$sSiSQsMc")
	if err != nil {
		t.Skipf("conformance descriptor not exported: %v", err)
	}
	if got := witnessWord(table, 0); got != descriptor {
		t.Errorf("stdlib witness table word 0 = %#x, want conformance descriptor %#x; "+
			"the table may not be absolute", got, descriptor)
	}
}

// nmAddresses returns every symbol nm reports for the fixture dylib, keyed by
// name, at its static (pre-slide) address.
func nmAddresses(t *testing.T) map[string]uintptr {
	t.Helper()
	out, err := exec.Command("nm", fixtureLib).Output()
	if err != nil {
		t.Skipf("nm: %v", err)
	}
	addrs := make(map[string]uintptr)
	for line := range strings.SplitSeq(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 {
			continue
		}
		v, err := strconv.ParseUint(fields[0], 16, 64)
		if err != nil {
			continue
		}
		addrs[fields[2]] = uintptr(v)
	}
	return addrs
}
