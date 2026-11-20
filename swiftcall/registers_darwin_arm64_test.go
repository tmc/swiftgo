//go:build darwin && arm64

package swiftcall

import (
	"math"
	"testing"
)

// f is math.Float64bits, spelled short because these tables are dense.
func f(v float64) Arg { return Float(math.Float64bits(v)) }

// f32 packs a Float into the low 32 bits of the word, which is where the
// Swift convention leaves a Float in its v register.
func f32(v float32) Arg { return Float(uint64(math.Float32bits(v))) }

func i(v int) Arg { return Int(uintptr(v)) }

func (r Result) double() float64 { return math.Float64frombits(uint64(r.F[0][0])) }

func (r Result) float() float32 { return math.Float32frombits(uint32(r.F[0][0])) }

// TestIntegerRegisterEight calls a Swift function taking exactly eight Int
// arguments. It is the measurement behind the claim that x7 is an ordinary
// argument register: the eighth argument is weighted 10000000, so a
// trampoline that stopped at x6 could not produce the right answer no matter
// what x7 happened to hold.
func TestIntegerRegisterEight(t *testing.T) {
	sym := getSymbol(t, libPath, "$s12swiftfixture15abiSumEightIntsyS2i_S7itF")
	res, err := Invoke(sym, 0, 0, []Arg{i(1), i(2), i(3), i(4), i(5), i(6), i(7), i(8)})
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if got, want := int(res.R1), 87654321; got != want {
		t.Errorf("abiSumEightInts = %d, want %d", got, want)
	}
}

// TestIntegerStackSpill calls Swift functions with more integer arguments than
// there are registers, so the surplus must arrive from the stack area the
// trampoline builds.
func TestIntegerStackSpill(t *testing.T) {
	twelve := getSymbol(t, libPath, "$s12swiftfixture16abiSumTwelveIntsyS2i_S11itF")
	var args []Arg
	want := 0
	for n := 1; n <= 12; n++ {
		args = append(args, i(n))
		want += n * n // the fixture weights argument n by n
	}
	res, err := Invoke(twelve, 0, 0, args)
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if got := int(res.R1); got != want {
		t.Errorf("abiSumTwelveInts = %d, want %d", got, want)
	}

	// abiNinthInt returns the first stacked argument alone, so a slot read
	// from the wrong offset shows up as that value rather than as a sum
	// that happens to be wrong.
	ninth := getSymbol(t, libPath, "$s12swiftfixture11abiNinthIntyS2i_S8itF")
	res, err = Invoke(ninth, 0, 0, []Arg{i(1), i(2), i(3), i(4), i(5), i(6), i(7), i(8), i(0x5eed)})
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if got := int(res.R1); got != 0x5eed {
		t.Errorf("abiNinthInt = %#x, want %#x", got, 0x5eed)
	}
}

// TestFloatRegisters passes and returns Float and Double values, which travel
// in v0 through v7 and never touch the integer registers.
func TestFloatRegisters(t *testing.T) {
	dsym := getSymbol(t, libPath, "$s12swiftfixture15abiReturnDoubleyS2d_SdtF")
	res, err := Invoke(dsym, 0, 0, []Arg{f(2.5), f(4)})
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if got := res.double(); got != 10 {
		t.Errorf("abiReturnDouble(2.5, 4) = %v, want 10", got)
	}

	fsym := getSymbol(t, libPath, "$s12swiftfixture14abiReturnFloatyS2f_SftF")
	res, err = Invoke(fsym, 0, 0, []Arg{f32(1.5), f32(3)})
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if got := res.float(); got != 4.5 {
		t.Errorf("abiReturnFloat(1.5, 3) = %v, want 4.5", got)
	}
}

// TestFloatStackSpill overflows the floating-point registers by two.
func TestFloatStackSpill(t *testing.T) {
	sym := getSymbol(t, libPath, "$s12swiftfixture16abiSumTenDoublesyS2d_S9dtF")
	var args []Arg
	want := 0.0
	for n := 1; n <= 10; n++ {
		v := float64(n) / 4 // exact in binary, so == is a fair test
		args = append(args, f(v))
		want += v * float64(n)
	}
	res, err := Invoke(sym, 0, 0, args)
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if got := res.double(); got != want {
		t.Errorf("abiSumTenDoubles = %v, want %v", got, want)
	}
}

// TestMixedRegisterFiles interleaves integer and floating-point arguments. The
// two files are consumed independently, so the third argument is the second
// integer and the first x register is still the first argument. A
// implementation that assigned registers by absolute position would fail here.
func TestMixedRegisterFiles(t *testing.T) {
	sym := getSymbol(t, libPath, "$s12swiftfixture20abiMixIntsAndDoublesySdSi_SdSiSfSiSdtF")
	res, err := Invoke(sym, 0, 0, []Arg{i(1), f(0.5), i(3), f32(0.25), i(5), f(0.125)})
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	want := 1 + 0.5*2 + 3*3 + 0.25*4 + 5*5 + 0.125*6
	if got := res.double(); got != want {
		t.Errorf("abiMixIntsAndDoubles = %v, want %v", got, want)
	}
}

// TestIntegerSpillWithFloatsInRegisters is the case that separates a correct
// two-file assignment from a positional one: the integer registers are full
// and spilling while the floating-point registers are nearly empty. The two
// Doubles must stay in v0 and v1 rather than follow the ints onto the stack.
func TestIntegerSpillWithFloatsInRegisters(t *testing.T) {
	sym := getSymbol(t, libPath, "$s12swiftfixture23abiSpillIntsWithDoublesySdSi_S9iS2dtF")
	var args []Arg
	ints := 0
	for n := 1; n <= 10; n++ {
		args = append(args, i(n))
		ints += n * n
	}
	args = append(args, f(0.5), f(0.25))
	res, err := Invoke(sym, 0, 0, args)
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	want := float64(ints) + 0.5*100 + 0.25*1000
	if got := res.double(); got != want {
		t.Errorf("abiSpillIntsWithDoubles = %v, want %v", got, want)
	}
}

// TestFloatTupleResult reads a two-Double tuple, which comes back in v0 and v1.
func TestFloatTupleResult(t *testing.T) {
	sym := getSymbol(t, libPath, "$s12swiftfixture17abiMakeDoublePairySd_SdtSd_SdtF")
	res, err := Invoke(sym, 0, 0, []Arg{f(10), f(20)})
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	a := math.Float64frombits(uint64(res.F[0][0]))
	b := math.Float64frombits(uint64(res.F[1][0]))
	if a != 11 || b != 22 {
		t.Errorf("abiMakeDoublePair(10, 20) = (%v, %v), want (11, 22)", a, b)
	}
}

// TestSIMDRoundTrip passes and returns a SIMD4<Float>, a 128-bit value that
// occupies a whole vector register.
func TestSIMDRoundTrip(t *testing.T) {
	sym := getSymbol(t, libPath, "$s12swiftfixture13abiScaleSIMD4ys0D0VySfGAEF")
	in := [4]float32{1, 2, 3, 4}
	lo := uint64(math.Float32bits(in[0])) | uint64(math.Float32bits(in[1]))<<32
	hi := uint64(math.Float32bits(in[2])) | uint64(math.Float32bits(in[3]))<<32
	res, err := Invoke(sym, 0, 0, []Arg{Vector(lo, hi)})
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	got := [4]float32{
		math.Float32frombits(uint32(res.F[0][0])),
		math.Float32frombits(uint32(uint64(res.F[0][0]) >> 32)),
		math.Float32frombits(uint32(res.F[0][1])),
		math.Float32frombits(uint32(uint64(res.F[0][1]) >> 32)),
	}
	want := [4]float32{3, 6, 9, 12} // v*2 + (1,2,3,4)
	if got != want {
		t.Errorf("abiScaleSIMD4(%v) = %v, want %v", in, got, want)
	}
}

// TestInvokeRefusals covers the shapes Invoke declines rather than passes
// incorrectly.
func TestInvokeRefusals(t *testing.T) {
	sym := getSymbol(t, libPath, "$s12swiftfixture15abiSumEightIntsyS2i_S7itF")

	if _, err := Invoke(0, 0, 0, nil); err == nil {
		t.Error("expected a nil target to be refused")
	}
	if _, err := Invoke(sym, 0, 0, make([]Arg, MaxArguments+1)); err == nil {
		t.Errorf("expected more than %d arguments to be refused", MaxArguments)
	}
	// Overflowing the stack area with 16-byte vectors (8 in registers +
	// more than MaxStackBytes/16 on the stack) must be refused cleanly.
	vectors := make([]Arg, numFloatRegisters+MaxStackBytes/16+1)
	for n := range vectors {
		vectors[n] = Vector(1, 2)
	}
	if _, err := Invoke(sym, 0, 0, vectors); err == nil {
		t.Error("expected stacked vectors exceeding MaxStackBytes to be refused")
	}
	// Overflowing the stack area with 8-byte words must be refused cleanly.
	ints := make([]Arg, numIntRegisters+numStackWords+1)
	for n := range ints {
		ints[n] = Int(uintptr(n))
	}
	if _, err := Invoke(sym, 0, 0, ints); err == nil {
		t.Error("expected stacked integers exceeding MaxStackBytes to be refused")
	}
	// Invalid width/alignment on Arg must be refused before calling.
	for _, bad := range []Arg{
		{Kind: KindInt, Width: 3},
		{Kind: KindInt, Width: 4, Align: 2},
		{Kind: KindFloat, Width: 1},
		{Kind: KindFloat, Width: 4, Align: 8},
		{Kind: KindVector, Width: 8, Align: 8},
		{Kind: KindVector, Width: 16, Align: 8},
		{Kind: Kind(99)},
	} {
		if _, err := Invoke(sym, 0, 0, []Arg{bad}); err == nil {
			t.Errorf("expected invalid arg %+v to be refused", bad)
		}
	}
}

// TestInvokeSelfAndError checks that Invoke drives x20 and x21 the same way
// Call does, since both share one trampoline.
func TestInvokeSelfAndError(t *testing.T) {
	metaSym := getSymbol(t, libPath, "$s12swiftfixture7CounterCMa")
	initSym := getSymbol(t, libPath, "$s12swiftfixture7CounterCACycfC")
	bumpSym := getSymbol(t, libPath, "$s12swiftfixture7CounterC4bump_4failS2i_SbtKFTj")

	meta, err := Invoke(metaSym, 0, 0, nil)
	if err != nil {
		t.Fatalf("Invoke metadata: %v", err)
	}
	inst, err := Invoke(initSym, meta.R1, 0, nil)
	if err != nil {
		t.Fatalf("Invoke init: %v", err)
	}
	res, err := Invoke(bumpSym, inst.R1, 0, []Arg{i(5), i(0)})
	if err != nil {
		t.Fatalf("Invoke bump: %v", err)
	}
	if res.Err != 0 || res.R1 != 5 {
		t.Errorf("bump(5, false) = %d, err %#x; want 5, 0", res.R1, res.Err)
	}
	res, err = Invoke(bumpSym, inst.R1, 0, []Arg{i(1), i(1)})
	if err != nil {
		t.Fatalf("Invoke bump: %v", err)
	}
	if res.Err == 0 {
		t.Error("bump(1, true) did not report an error in x21")
	}
}
