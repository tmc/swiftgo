//go:build darwin && arm64

package swiftcall

import (
	"runtime"
	"strings"
	"testing"
	"unsafe"
)

// The symbols this file calls, all read out of the fixture's export table.
//
//	$s12swiftfixture14t1bxLayoutCodeySix_q_tr0_lF
//	    swiftfixture.t1bxLayoutCode<A, B>(A, B) -> Swift.Int
//	$s12swiftfixture8T1bxWideVMa
//	    the metadata accessor for swiftfixture.T1bxWide
//	$s12swiftfixture8T1bxWideV1a1b1cACSi_S2itcfC
//	    T1bxWide.init(a:b:c:)
//	$sSiMa
//	    the metadata accessor for Swift.Int, resolved through the fixture's
//	    dependency on libswiftCore
const (
	t1bxLayoutCode   = "$s12swiftfixture14t1bxLayoutCodeySix_q_tr0_lF"
	t1bxWideMetadata = "$s12swiftfixture8T1bxWideVMa"
	t1bxWideInit     = "$s12swiftfixture8T1bxWideV1a1b1cACSi_S2itcfC"
	intMetadata      = "$sSiMa"
)

// metadataOf calls a type-metadata accessor with the complete-metadata request
// and returns the metadata pointer.
//
// The request travels in x0, which the carrier zeroes, and zero is the complete
// request. The response is the metadata in x0 and its state in x1.
func metadataOf(t *testing.T, accessor string) uintptr {
	t.Helper()
	p := Plan{Symbol: accessor, Result: ResultSpec{Kind: ResultInt, Reg: 0}}
	r, err := p.Execute(getSymbol(t, libPath, accessor), 0, 0, nil)
	if err != nil {
		t.Fatalf("%s: %v", accessor, err)
	}
	if r.R1 == 0 {
		t.Fatalf("%s returned no metadata", accessor)
	}
	return r.R1
}

// newWide builds a T1bxWide through its own initializer and returns the address
// of the storage holding it.
//
// The storage is deliberately larger than the value: T1bxWide is resilient, so
// its size is not part of its ABI and nothing here may assume it. What is
// assumed is an upper bound, which is what an over-large buffer expresses.
func newWide(t *testing.T, pinner *runtime.Pinner, a, b, c int) uintptr {
	t.Helper()
	buf := new([16]uintptr)
	pinner.Pin(buf)
	p := Plan{
		Symbol:         t1bxWideInit,
		Self:           SelfMetatype,
		IndirectResult: true,
		Args:           []ArgSpec{regArg(KindInt, 0), regArg(KindInt, 1), regArg(KindInt, 2)},
		Result:         ResultSpec{Kind: ResultNone},
	}
	_, err := p.Execute(getSymbol(t, libPath, t1bxWideInit), metadataOf(t, t1bxWideMetadata),
		uintptr(unsafe.Pointer(buf)), []Arg{Int(uintptr(a)), Int(uintptr(b)), Int(uintptr(c))})
	if err != nil {
		t.Fatalf("T1bxWide.init: %v", err)
	}
	return uintptr(unsafe.Pointer(buf))
}

// TestExecuteHiddenMetadataOrder is the executor's half of T1b's gate.
//
// swiftfixture.t1bxLayoutCode<A, B> returns MemoryLayout<A>.size * 1000 +
// MemoryLayout<B>.size, folded together with the first byte of each value. The
// sizes are read out of the value witness table that hangs off each metadata
// pointer, so the two hidden words decide the answer.
//
// Both orders are asserted for both substitutions, by exact value. Exchanging
// the two metadata words does not fault: it returns the other substitution's
// plausible integer, which is the specification's section 3.2 and the reason a
// non-crashing call is not evidence about the ABI. Asserting only that the
// swapped answer differs from the correct one would not do either — 8024 and
// 24008 are each other's swapped answer, so the wrong integer is pinned too.
func TestExecuteHiddenMetadataOrder(t *testing.T) {
	var pinner runtime.Pinner
	defer pinner.Unpin()

	mdInt := metadataOf(t, intMetadata)
	mdWide := metadataOf(t, t1bxWideMetadata)
	if mdInt == mdWide {
		t.Fatal("Swift.Int and T1bxWide report the same metadata, so no swap below could change anything")
	}

	seven := new([1]uintptr)
	*seven = [1]uintptr{7}
	pinner.Pin(seven)
	intAddr := uintptr(unsafe.Pointer(seven))
	wideAddr := newWide(t, &pinner, 9, 11, 13)

	plan := Plan{
		Symbol: t1bxLayoutCode,
		Args:   []ArgSpec{regArg(KindInt, 0), regArg(KindInt, 1)},
		Hidden: []ArgSpec{regArg(KindInt, 2), regArg(KindInt, 3)},
		Result: ResultSpec{Kind: ResultInt, Reg: 0},
	}
	fn := getSymbol(t, libPath, t1bxLayoutCode)

	tests := []struct {
		name   string
		a, b   uintptr
		hidden []uintptr
		want   int
	}{
		{
			// Int is 8 bytes and T1bxWide 24, so the layout code is
			// 8*1000+24; then the first byte of 7 and the first byte
			// of T1bxWide, whose first stored property is 9.
			name: "<Swift.Int, T1bxWide>",
			a:    intAddr, b: wideAddr,
			hidden: []uintptr{mdInt, mdWide},
			want:   8024007009,
		},
		{
			name: "<Swift.Int, T1bxWide> metadata exchanged",
			a:    intAddr, b: wideAddr,
			hidden: []uintptr{mdWide, mdInt},
			want:   24008007009,
		},
		{
			name: "<T1bxWide, Swift.Int>",
			a:    wideAddr, b: intAddr,
			hidden: []uintptr{mdWide, mdInt},
			want:   24008009007,
		},
		{
			name: "<T1bxWide, Swift.Int> metadata exchanged",
			a:    wideAddr, b: intAddr,
			hidden: []uintptr{mdInt, mdWide},
			want:   8024009007,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := plan.Execute(fn, 0, 0, []Arg{Int(tt.a), Int(tt.b)}, tt.hidden...)
			if err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if got := int(r.R1); got != tt.want {
				t.Errorf("t1bxLayoutCode = %d, want %d", got, tt.want)
			}
		})
	}
}

// TestExecuteRefusesAMismatchedHiddenCount pins the refusal that keeps the
// pre-T1b behaviour out.
//
// Before T1b a plan with a populated Hidden validated, serialized with a
// correct "hidden" array, and then made its call with those registers left at
// zero. A lenient count here would let that back in under the name of a caller
// that forgot the slice, so the count must match the placements exactly in both
// directions.
func TestExecuteRefusesAMismatchedHiddenCount(t *testing.T) {
	plan := Plan{
		Symbol: "$sX",
		Args:   []ArgSpec{regArg(KindInt, 0)},
		Hidden: []ArgSpec{regArg(KindInt, 1), regArg(KindInt, 2)},
		Result: ResultSpec{Kind: ResultInt, Reg: 0},
	}
	tests := []struct {
		name   string
		hidden []uintptr
		want   string
	}{
		{"no hidden values at all", nil, "0 hidden values for 2 hidden placements"},
		{"one hidden value too few", []uintptr{1}, "1 hidden values for 2 hidden placements"},
		{"one hidden value too many", []uintptr{1, 2, 3}, "3 hidden values for 2 hidden placements"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The target is a non-zero address that is never called:
			// the count is checked before the call is made.
			_, err := plan.Execute(1, 0, 0, []Arg{Int(7)}, tt.hidden...)
			if err == nil {
				t.Fatal("Execute accepted a hidden value count the plan does not place")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("refusal %q does not mention %q", err, tt.want)
			}
		})
	}
	// The matching count reaches the call, which is what says the refusals
	// above are about the count rather than about hidden arguments at all.
	if _, err := plan.Execute(0, 0, 0, []Arg{Int(7)}, 1, 2); err == nil || !strings.Contains(err.Error(), "nil Swift target") {
		t.Errorf("a matching hidden count stopped at %v, want the nil-target check", err)
	}
}
