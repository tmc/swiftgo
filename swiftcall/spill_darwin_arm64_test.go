//go:build darwin && arm64

package swiftcall

import (
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"unsafe"

	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
)

const spillProbeModule = "spillprobe"

const spillProbeSource = `
public func spillPackedSubword(
    _ x0: Int, _ x1: Int, _ x2: Int, _ x3: Int,
    _ x4: Int, _ x5: Int, _ x6: Int, _ x7: Int,
    _ b0: Bool, _ i8: Int8, _ u8: UInt8, _ b1: Bool,
    _ i16: Int16, _ u16: UInt16,
    _ i32: Int32, _ u32: UInt32,
    _ i64: Int64
) -> Int64 {
    let regSum = Int64(x0 + x1*2 + x2*3 + x3*4 + x4*5 + x5*6 + x6*7 + x7*8)
    let b0v: Int64 = b0 ? 11 : 0
    let b1v: Int64 = b1 ? 29 : 0
    return regSum
        + b0v
        + Int64(i8) * 13
        + Int64(u8) * 17
        + b1v
        + Int64(i16) * 31
        + Int64(u16) * 37
        + Int64(i32) * 41
        + Int64(u32) * 43
        + i64 * 47
}

public func spillPackedFloats(
    _ f0: Float, _ f1: Float, _ f2: Float, _ f3: Float,
    _ f4: Float, _ f5: Float, _ f6: Float, _ f7: Float,
    _ s0: Float, _ s1: Float, _ s2: Double, _ s3: Float, _ s4: Float
) -> Double {
    return Double(f0) + Double(f1)*2 + Double(f2)*3 + Double(f3)*4
        + Double(f4)*5 + Double(f5)*6 + Double(f6)*7 + Double(f7)*8
        + Double(s0)*9 + Double(s1)*10 + s2*11 + Double(s3)*12 + Double(s4)*13
}

public func spillMixedSubwordFloatVec(
    _ x0: Int, _ x1: Int, _ x2: Int, _ x3: Int,
    _ x4: Int, _ x5: Int, _ x6: Int, _ x7: Int,
    _ v0: Double, _ v1: Double, _ v2: Double, _ v3: Double,
    _ v4: Double, _ v5: Double, _ v6: Double, _ v7: Double,
    _ s0: Bool, _ s1: Int8, _ s2: Int16, _ s3: Float,
    _ s4: UInt8, _ s5: Int32, _ s6: SIMD4<Float>,
    _ s7: UInt16, _ s8: SIMD4<Float>,
    _ s9: Double, _ s10: Float, _ s11: Int8
) -> Double {
    var acc = Double(x0 + x1*2 + x2*3 + x3*4 + x4*5 + x5*6 + x6*7 + x7*8)
    acc += v0 + v1*2 + v2*3 + v3*4 + v4*5 + v5*6 + v6*7 + v7*8
    acc += (s0 ? 100.0 : 0.0)
    acc += Double(s1) * 11.0
    acc += Double(s2) * 12.0
    acc += Double(s3) * 13.0
    acc += Double(s4) * 14.0
    acc += Double(s5) * 15.0
    acc += Double(s6[0])*16.0 + Double(s6[1])*17.0 + Double(s6[2])*18.0 + Double(s6[3])*19.0
    acc += Double(s7) * 20.0
    acc += Double(s8[0])*21.0 + Double(s8[1])*22.0 + Double(s8[2])*23.0 + Double(s8[3])*24.0
    acc += s9 * 25.0
    acc += Double(s10) * 26.0
    acc += Double(s11) * 27.0
    return acc
}

public func spillFourteenVectors(
    _ v0: SIMD4<Float>, _ v1: SIMD4<Float>, _ v2: SIMD4<Float>, _ v3: SIMD4<Float>,
    _ v4: SIMD4<Float>, _ v5: SIMD4<Float>, _ v6: SIMD4<Float>, _ v7: SIMD4<Float>,
    _ v8: SIMD4<Float>, _ v9: SIMD4<Float>, _ v10: SIMD4<Float>, _ v11: SIMD4<Float>,
    _ v12: SIMD4<Float>, _ v13: SIMD4<Float>
) -> SIMD4<Float> {
    var acc = v0 + v1 * 2 + v2 * 3 + v3 * 4
    acc += v4 * 5 + v5 * 6 + v6 * 7 + v7 * 8
    acc += v8 * 9 + v9 * 10 + v10 * 11 + v11 * 12
    acc += v12 * 13 + v13 * 14
    return acc
}

public func spillTwentyInts(
    _ a0: Int, _ a1: Int, _ a2: Int, _ a3: Int,
    _ a4: Int, _ a5: Int, _ a6: Int, _ a7: Int,
    _ a8: Int, _ a9: Int, _ a10: Int, _ a11: Int,
    _ a12: Int, _ a13: Int, _ a14: Int, _ a15: Int,
    _ a16: Int, _ a17: Int, _ a18: Int, _ a19: Int
) -> Int {
    let s0 = a0*1 + a1*2 + a2*3 + a3*4 + a4*5
    let s1 = a5*6 + a6*7 + a7*8 + a8*9 + a9*10
    let s2 = a10*11 + a11*12 + a12*13 + a13*14 + a14*15
    let s3 = a15*16 + a16*17 + a17*18 + a18*19 + a19*20
    return s0 + s1 + s2 + s3
}

public enum SpillError: Error {
    case boom
}

public struct SpillReceiver {
    public var base: Int
    public init(base: Int) { self.base = base }
    public func combineWithSpills(
        _ a0: Int, _ a1: Int, _ a2: Int, _ a3: Int,
        _ a4: Int, _ a5: Int, _ a6: Int, _ a7: Int,
        _ a8: Int, _ a9: Int, _ a10: Int, _ a11: Int,
        _ a12: Int, _ a13: Int, _ a14: Int, _ a15: Int,
        _ a16: Int, _ flag: Bool
    ) throws -> Int {
        if flag {
            throw SpillError.boom
        }
        let s0 = base + a0 + a1 + a2 + a3 + a4 + a5 + a6 + a7
        let s1 = a8 + a9 + a10 + a11 + a12 + a13 + a14 + a15 + a16
        return s0 + s1
    }
}
`

var (
	spillProbeOnce sync.Once
	spillProbeLib  string
	spillProbeErr  error
)

func buildSpillProbe(t *testing.T) string {
	t.Helper()
	spillProbeOnce.Do(func() {
		dir, err := os.MkdirTemp("", "swiftcall-spillprobe-src-")
		if err != nil {
			spillProbeErr = err
			return
		}
		defer os.RemoveAll(dir)
		src := filepath.Join(dir, "spillprobe.swift")
		if err := os.WriteFile(src, []byte(spillProbeSource), 0o644); err != nil {
			spillProbeErr = err
			return
		}
		built, err := fixturebuild.BuildAs(spillProbeModule, src)
		if err != nil {
			spillProbeErr = err
			return
		}
		spillProbeLib = filepath.Join(built, "lib"+spillProbeModule+".dylib")
	})
	if spillProbeErr != nil {
		t.Fatalf("build spillprobe fixture: %v", spillProbeErr)
	}
	return spillProbeLib
}

func simd4Arg(v [4]float32) Arg {
	lo := uint64(math.Float32bits(v[0])) | uint64(math.Float32bits(v[1]))<<32
	hi := uint64(math.Float32bits(v[2])) | uint64(math.Float32bits(v[3]))<<32
	return Vector(lo, hi)
}

func simd4Result(r Result) [4]float32 {
	return [4]float32{
		math.Float32frombits(uint32(r.F[0][0])),
		math.Float32frombits(uint32(uint64(r.F[0][0]) >> 32)),
		math.Float32frombits(uint32(r.F[0][1])),
		math.Float32frombits(uint32(uint64(r.F[0][1]) >> 32)),
	}
}

// TestSpillPackedSubword verifies Apple darwin/arm64 natural-alignment stack
// packing for Bool, Int8, UInt8, Int16, UInt16, Int32, UInt32, and Int64 via
// both Invoke and Plan.Execute, and confirms that widening spilled sub-word
// values to 8-byte slots produces a wrong result.
func TestSpillPackedSubword(t *testing.T) {
	lib := buildSpillProbe(t)
	const symName = "$s10spillprobe18spillPackedSubwordys5Int64VSi_S7iSbs4Int8Vs5UInt8VSbs5Int16Vs6UInt16Vs5Int32Vs6UInt32VADtF"
	sym := getSymbol(t, lib, symName)

	// Expected Apple darwin/arm64 stack layout after x0..x7:
	//   b0  Bool    @ offset 0  (slot 0, byte 0, width 1)
	//   i8  Int8    @ offset 1  (slot 0, byte 1, width 1)
	//   u8  UInt8   @ offset 2  (slot 0, byte 2, width 1)
	//   b1  Bool    @ offset 3  (slot 0, byte 3, width 1)
	//   i16 Int16   @ offset 4  (slot 0, byte 4, width 2)
	//   u16 UInt16  @ offset 6  (slot 0, byte 6, width 2)
	//   i32 Int32   @ offset 8  (slot 1, byte 0, width 4)
	//   u32 UInt32  @ offset 12 (slot 1, byte 4, width 4)
	//   i64 Int64   @ offset 16 (slot 2, byte 0, width 8)
	plan := Plan{
		Symbol: symName,
		Args: []ArgSpec{
			regArg(KindInt, 0), regArg(KindInt, 1), regArg(KindInt, 2), regArg(KindInt, 3),
			regArg(KindInt, 4), regArg(KindInt, 5), regArg(KindInt, 6), regArg(KindInt, 7),
			{Kind: KindInt, Width: 1, Align: 1, Reg: -1, Stack: 0, StackByte: 0},
			{Kind: KindInt, Width: 1, Align: 1, Reg: -1, Stack: 0, StackByte: 1},
			{Kind: KindInt, Width: 1, Align: 1, Reg: -1, Stack: 0, StackByte: 2},
			{Kind: KindInt, Width: 1, Align: 1, Reg: -1, Stack: 0, StackByte: 3},
			{Kind: KindInt, Width: 2, Align: 2, Reg: -1, Stack: 0, StackByte: 4},
			{Kind: KindInt, Width: 2, Align: 2, Reg: -1, Stack: 0, StackByte: 6},
			{Kind: KindInt, Width: 4, Align: 4, Reg: -1, Stack: 1, StackByte: 0},
			{Kind: KindInt, Width: 4, Align: 4, Reg: -1, Stack: 1, StackByte: 4},
			{Kind: KindInt, Width: 8, Align: 8, Reg: -1, Stack: 2, StackByte: 0},
		},
		Result: ResultSpec{Kind: ResultInt, Reg: 0},
	}

	cases := []struct {
		name string
		b0   bool
		i8   int8
		u8   uint8
		b1   bool
		i16  int16
		u16  uint16
		i32  int32
		u32  uint32
		i64  int64
	}{
		{"negative-and-highbit", true, -123, 251, false, -32001, 65001, -1000000007, 3000000007, -9876543210},
		{"bool-flipped-positive", false, 127, 255, true, 32767, 40000, 123456789, 2147483655, 42424242},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			regs := [8]int{1, 2, 3, 4, 5, 6, 7, 8}
			var want int64
			for idx, v := range regs {
				want += int64(v * (idx + 1))
			}
			if tc.b0 {
				want += 11
			}
			if tc.b1 {
				want += 29
			}
			want += int64(tc.i8)*13 + int64(tc.u8)*17 +
				int64(tc.i16)*31 + int64(tc.u16)*37 +
				int64(tc.i32)*41 + int64(tc.u32)*43 +
				tc.i64*47

			args := []Arg{
				Int(uintptr(regs[0])), Int(uintptr(regs[1])), Int(uintptr(regs[2])), Int(uintptr(regs[3])),
				Int(uintptr(regs[4])), Int(uintptr(regs[5])), Int(uintptr(regs[6])), Int(uintptr(regs[7])),
				Bool(tc.b0), Int8(tc.i8), Uint8(tc.u8), Bool(tc.b1),
				Int16(tc.i16), Uint16(tc.u16),
				Int32(tc.i32), Uint32(tc.u32),
				Int(uintptr(tc.i64)),
			}

			res, err := Invoke(sym, 0, 0, args)
			if err != nil {
				t.Fatalf("Invoke: %v", err)
			}
			if got := int64(res.R1); got != want {
				t.Errorf("Invoke = %d, want %d", got, want)
			}

			pres, err := plan.Execute(sym, 0, 0, args)
			if err != nil {
				t.Fatalf("Plan.Execute: %v", err)
			}
			if got := int64(pres.R1); got != want {
				t.Errorf("Plan.Execute = %d, want %d", got, want)
			}
		})
	}

	// Differential negative check: blindly widening each spilled sub-word
	// argument to an 8-byte word (the pre-fix behavior) must disagree with
	// Swift's packed layout.
	signedWord := func(v int64) uintptr { return uintptr(uint64(v)) }
	widened := []Arg{
		Int(1), Int(2), Int(3), Int(4), Int(5), Int(6), Int(7), Int(8),
		Int(1), Int(signedWord(-123)), Int(251), Int(0),
		Int(signedWord(-32001)), Int(65001),
		Int(signedWord(-1000000007)), Int(3000000007),
		Int(signedWord(-9876543210)),
	}
	badRes, err := Invoke(sym, 0, 0, widened)
	if err != nil {
		t.Fatalf("Invoke widened: %v", err)
	}
	wantPacked := int64(1+4+9+16+25+36+49+64) + 11 + int64(-123)*13 + 251*17 +
		int64(-32001)*31 + 65001*37 + int64(-1000000007)*41 + 3000000007*43 + (-9876543210)*47
	if got := int64(badRes.R1); got == wantPacked {
		t.Fatalf("widened 8-byte stack slots unexpectedly matched packed Swift result %d", wantPacked)
	}
}

// TestSpillPackedFloats proves Float32 packs at 4-byte alignment on the stack
// alongside 8-byte Double values rather than widening to 8 bytes.
func TestSpillPackedFloats(t *testing.T) {
	lib := buildSpillProbe(t)
	const symName = "$s10spillprobe17spillPackedFloatsySdSf_S9fSdS2ftF"
	sym := getSymbol(t, lib, symName)

	// Stack layout after v0..v7:
	//   s0 Float  @ offset 0  (slot 0, byte 0, width 4)
	//   s1 Float  @ offset 4  (slot 0, byte 4, width 4)
	//   s2 Double @ offset 8  (slot 1, byte 0, width 8)
	//   s3 Float  @ offset 16 (slot 2, byte 0, width 4)
	//   s4 Float  @ offset 20 (slot 2, byte 4, width 4)
	plan := Plan{
		Symbol: symName,
		Args: []ArgSpec{
			{Kind: KindFloat, Width: 4, Align: 4, Reg: 0, Stack: -1},
			{Kind: KindFloat, Width: 4, Align: 4, Reg: 1, Stack: -1},
			{Kind: KindFloat, Width: 4, Align: 4, Reg: 2, Stack: -1},
			{Kind: KindFloat, Width: 4, Align: 4, Reg: 3, Stack: -1},
			{Kind: KindFloat, Width: 4, Align: 4, Reg: 4, Stack: -1},
			{Kind: KindFloat, Width: 4, Align: 4, Reg: 5, Stack: -1},
			{Kind: KindFloat, Width: 4, Align: 4, Reg: 6, Stack: -1},
			{Kind: KindFloat, Width: 4, Align: 4, Reg: 7, Stack: -1},
			{Kind: KindFloat, Width: 4, Align: 4, Reg: -1, Stack: 0, StackByte: 0},
			{Kind: KindFloat, Width: 4, Align: 4, Reg: -1, Stack: 0, StackByte: 4},
			{Kind: KindFloat, Width: 8, Align: 8, Reg: -1, Stack: 1, StackByte: 0},
			{Kind: KindFloat, Width: 4, Align: 4, Reg: -1, Stack: 2, StackByte: 0},
			{Kind: KindFloat, Width: 4, Align: 4, Reg: -1, Stack: 2, StackByte: 4},
		},
		Result: ResultSpec{Kind: ResultFloat, Reg: 0},
	}

	args := []Arg{
		Float32(0.5), Float32(1.25), Float32(2.5), Float32(3.75),
		Float32(-4.5), Float32(5.25), Float32(-6.5), Float32(7.75),
		Float32(8.5), Float32(-9.25), Float64(10.125), Float32(11.5), Float32(-12.75),
	}
	want := 0.5 + 1.25*2 + 2.5*3 + 3.75*4 - 4.5*5 + 5.25*6 - 6.5*7 + 7.75*8 +
		8.5*9 - 9.25*10 + 10.125*11 + 11.5*12 - 12.75*13

	res, err := Invoke(sym, 0, 0, args)
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if got := res.double(); got != want {
		t.Errorf("Invoke = %v, want %v", got, want)
	}

	pres, err := plan.Execute(sym, 0, 0, args)
	if err != nil {
		t.Fatalf("Plan.Execute: %v", err)
	}
	if got := pres.double(); got != want {
		t.Errorf("Plan.Execute = %v, want %v", got, want)
	}
}

// TestSpillMixedSubwordFloatVec saturates both x0..x7 and v0..v7 and spills
// mixed sub-word integers, Float32, Double, and 16-byte aligned SIMD4<Float>
// arguments across the 64-byte inline stack boundary (77 bytes used -> 80
// bytes allocated) via both Invoke and Plan.Execute.
func TestSpillMixedSubwordFloatVec(t *testing.T) {
	lib := buildSpillProbe(t)
	const symName = "$s10spillprobe25spillMixedSubwordFloatVecySdSi_S7iS8dSbs4Int8Vs5Int16VSfs5UInt8Vs5Int32Vs5SIMD4VySfGs6UInt16VAMSdSfADtF"
	sym := getSymbol(t, lib, symName)

	// Stack layout after x0..x7 and v0..v7:
	//   s0  Bool          @ offset 0  (slot 0, byte 0, width 1)  -> NSAA 1
	//   s1  Int8          @ offset 1  (slot 0, byte 1, width 1)  -> NSAA 2
	//   s2  Int16         @ offset 2  (slot 0, byte 2, width 2)  -> NSAA 4
	//   s3  Float         @ offset 4  (slot 0, byte 4, width 4)  -> NSAA 8
	//   s4  UInt8         @ offset 8  (slot 1, byte 0, width 1)  -> NSAA 9
	//   s5  Int32         @ offset 12 (slot 1, byte 4, width 4)  -> NSAA 16
	//   s6  SIMD4<Float>  @ offset 16 (slot 2, byte 0, width 16) -> NSAA 32
	//   s7  UInt16        @ offset 32 (slot 4, byte 0, width 2)  -> NSAA 34
	//   s8  SIMD4<Float>  @ offset 48 (slot 6, byte 0, width 16) -> NSAA 64 (14 bytes padding!)
	//   s9  Double        @ offset 64 (slot 8, byte 0, width 8)  -> NSAA 72 (>64B inline buffer!)
	//   s10 Float         @ offset 72 (slot 9, byte 0, width 4)  -> NSAA 76
	//   s11 Int8          @ offset 76 (slot 9, byte 4, width 1)  -> NSAA 77 -> alloc 80
	plan := Plan{
		Symbol: symName,
		Args: []ArgSpec{
			regArg(KindInt, 0), regArg(KindInt, 1), regArg(KindInt, 2), regArg(KindInt, 3),
			regArg(KindInt, 4), regArg(KindInt, 5), regArg(KindInt, 6), regArg(KindInt, 7),
			regArg(KindFloat, 0), regArg(KindFloat, 1), regArg(KindFloat, 2), regArg(KindFloat, 3),
			regArg(KindFloat, 4), regArg(KindFloat, 5), regArg(KindFloat, 6), regArg(KindFloat, 7),
			{Kind: KindInt, Width: 1, Align: 1, Reg: -1, Stack: 0, StackByte: 0},
			{Kind: KindInt, Width: 1, Align: 1, Reg: -1, Stack: 0, StackByte: 1},
			{Kind: KindInt, Width: 2, Align: 2, Reg: -1, Stack: 0, StackByte: 2},
			{Kind: KindFloat, Width: 4, Align: 4, Reg: -1, Stack: 0, StackByte: 4},
			{Kind: KindInt, Width: 1, Align: 1, Reg: -1, Stack: 1, StackByte: 0},
			{Kind: KindInt, Width: 4, Align: 4, Reg: -1, Stack: 1, StackByte: 4},
			{Kind: KindVector, Width: 16, Align: 16, Reg: -1, Stack: 2, StackByte: 0},
			{Kind: KindInt, Width: 2, Align: 2, Reg: -1, Stack: 4, StackByte: 0},
			{Kind: KindVector, Width: 16, Align: 16, Reg: -1, Stack: 6, StackByte: 0},
			{Kind: KindFloat, Width: 8, Align: 8, Reg: -1, Stack: 8, StackByte: 0},
			{Kind: KindFloat, Width: 4, Align: 4, Reg: -1, Stack: 9, StackByte: 0},
			{Kind: KindInt, Width: 1, Align: 1, Reg: -1, Stack: 9, StackByte: 4},
		},
		Result: ResultSpec{Kind: ResultFloat, Reg: 0},
	}

	s6 := [4]float32{1.5, -2.25, 3.5, -4.75}
	s8 := [4]float32{-5.25, 6.5, -7.75, 8.25}
	args := []Arg{
		Int(1), Int(2), Int(3), Int(4), Int(5), Int(6), Int(7), Int(8),
		Float64(0.5), Float64(1.0), Float64(1.5), Float64(2.0),
		Float64(2.5), Float64(3.0), Float64(3.5), Float64(4.0),
		Bool(true), Int8(-19), Int16(-1024), Float32(2.75),
		Uint8(211), Int32(-50000), simd4Arg(s6),
		Uint16(41000), simd4Arg(s8),
		Float64(-13.125), Float32(6.25), Int8(-42),
	}

	want := float64(1+4+9+16+25+36+49+64) +
		(0.5 + 1.0*2 + 1.5*3 + 2.0*4 + 2.5*5 + 3.0*6 + 3.5*7 + 4.0*8) +
		100.0 +
		float64(-19)*11.0 +
		float64(-1024)*12.0 +
		float64(float32(2.75))*13.0 +
		float64(211)*14.0 +
		float64(-50000)*15.0 +
		float64(s6[0])*16.0 + float64(s6[1])*17.0 + float64(s6[2])*18.0 + float64(s6[3])*19.0 +
		float64(41000)*20.0 +
		float64(s8[0])*21.0 + float64(s8[1])*22.0 + float64(s8[2])*23.0 + float64(s8[3])*24.0 +
		(-13.125)*25.0 +
		float64(float32(6.25))*26.0 +
		float64(-42)*27.0

	res, err := Invoke(sym, 0, 0, args)
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if got := res.double(); got != want {
		t.Errorf("Invoke = %v, want %v", got, want)
	}

	pres, err := plan.Execute(sym, 0, 0, args)
	if err != nil {
		t.Fatalf("Plan.Execute: %v", err)
	}
	if got := pres.double(); got != want {
		t.Errorf("Plan.Execute = %v, want %v", got, want)
	}
}

// TestSpillFourteenVectors proves KindVector arguments spilling past v0..v7
// land at 16-byte aligned stack offsets across >64 bytes (6 spilled vectors =
// 96 bytes) via both Invoke and Plan.Execute.
func TestSpillFourteenVectors(t *testing.T) {
	lib := buildSpillProbe(t)
	const symName = "$s10spillprobe20spillFourteenVectorsys5SIMD4VySfGAE_A13EtF"
	sym := getSymbol(t, lib, symName)

	var args []Arg
	var specs []ArgSpec
	var want [4]float32
	for n := 0; n < 14; n++ {
		base := float32(n + 1)
		v := [4]float32{base, base + 0.25, -base + 0.5, base * 0.5}
		args = append(args, simd4Arg(v))
		weight := float32(n + 1)
		for lane := 0; lane < 4; lane++ {
			want[lane] += v[lane] * weight
		}
		if n < numFloatRegisters {
			specs = append(specs, ArgSpec{Kind: KindVector, Width: 16, Align: 16, Reg: n, Stack: -1})
		} else {
			specs = append(specs, ArgSpec{Kind: KindVector, Width: 16, Align: 16, Reg: -1, Stack: (n - numFloatRegisters) * 2})
		}
	}

	res, err := Invoke(sym, 0, 0, args)
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if got := simd4Result(res); got != want {
		t.Errorf("Invoke = %v, want %v", got, want)
	}

	plan := Plan{
		Symbol: symName,
		Args:   specs,
		Result: ResultSpec{Kind: ResultVector, Reg: 0},
	}
	pres, err := plan.Execute(sym, 0, 0, args)
	if err != nil {
		t.Fatalf("Plan.Execute: %v", err)
	}
	if got := simd4Result(pres); got != want {
		t.Errorf("Plan.Execute = %v, want %v", got, want)
	}
}

// TestSpillOverEightWords proves >8 spilled word slots (12 spilled Ints = 96
// bytes, 20 total arguments) work cleanly via both Invoke and Plan.Execute and
// preserve stack/callee-saved state across repeated calls.
func TestSpillOverEightWords(t *testing.T) {
	lib := buildSpillProbe(t)
	const symName = "$s10spillprobe15spillTwentyIntsyS2i_S19itF"
	sym := getSymbol(t, lib, symName)

	var args []Arg
	var specs []ArgSpec
	want := 0
	for n := 0; n < 20; n++ {
		val := (n+1)*10 + 3
		args = append(args, Int(uintptr(val)))
		want += val * (n + 1)
		if n < numIntRegisters {
			specs = append(specs, regArg(KindInt, n))
		} else {
			specs = append(specs, stackArg(KindInt, n-numIntRegisters))
		}
	}

	plan := Plan{
		Symbol: symName,
		Args:   specs,
		Result: ResultSpec{Kind: ResultInt, Reg: 0},
	}

	for iter := 0; iter < 16; iter++ {
		res, err := Invoke(sym, 0, 0, args)
		if err != nil {
			t.Fatalf("Invoke iter %d: %v", iter, err)
		}
		if got := int(res.R1); got != want {
			t.Fatalf("Invoke iter %d = %d, want %d", iter, got, want)
		}
		pres, err := plan.Execute(sym, 0, 0, args)
		if err != nil {
			t.Fatalf("Plan.Execute iter %d: %v", iter, err)
		}
		if got := int(pres.R1); got != want {
			t.Fatalf("Plan.Execute iter %d = %d, want %d", iter, got, want)
		}
	}
}

// TestSpillWithSelfIndirectAndThrows verifies that dynamic stack allocation
// (>8 spilled slots plus a trailing packed Bool at offset 72) interoperates
// cleanly with x20 self, x8 indirect result, and x21 Swift error return.
func TestSpillWithSelfIndirectAndThrows(t *testing.T) {
	lib := buildSpillProbe(t)
	metaSym := getSymbol(t, lib, "$s10spillprobe13SpillReceiverVMa")
	initSym := getSymbol(t, lib, "$s10spillprobe13SpillReceiverV4baseACSi_tcfC")
	methodSym := getSymbol(t, lib, "$s10spillprobe13SpillReceiverV17combineWithSpillsyS2i_S16iSbtKF")

	meta, err := Invoke(metaSym, 0, 0, nil)
	if err != nil {
		t.Fatalf("metadata: %v", err)
	}

	var recv [16]byte
	var pinner runtime.Pinner
	pinner.Pin(&recv)
	defer pinner.Unpin()
	recvPtr := uintptr(unsafe.Pointer(&recv))

	if _, err := Invoke(initSym, meta.R1, recvPtr, []Arg{Int(1000)}); err != nil {
		t.Fatalf("init: %v", err)
	}

	// 17 Ints (x0..x7 + 9 stack words = 72 bytes) + 1 Bool at byte 72 (alloc 80).
	baseArgs := make([]Arg, 0, 18)
	want := 1000
	for n := 1; n <= 17; n++ {
		baseArgs = append(baseArgs, Int(uintptr(n)))
		want += n
	}

	// Non-throwing call: flag = false at stack byte 72.
	okArgs := append(append([]Arg(nil), baseArgs...), Bool(false))
	res, err := Invoke(methodSym, recvPtr, 0, okArgs)
	if err != nil {
		t.Fatalf("Invoke combineWithSpills(false): %v", err)
	}
	if res.Err != 0 {
		release(t, res.Err)
		t.Fatalf("unexpected throw: %#x", res.Err)
	}
	if got := int(res.R1); got != want {
		t.Errorf("combineWithSpills(false) = %d, want %d", got, want)
	}

	// Throwing call: flag = true at stack byte 72.
	throwArgs := append(append([]Arg(nil), baseArgs...), Bool(true))
	res, err = Invoke(methodSym, recvPtr, 0, throwArgs)
	if err != nil {
		t.Fatalf("Invoke combineWithSpills(true): %v", err)
	}
	if res.Err == 0 {
		t.Fatal("combineWithSpills(true) did not report an error in x21")
	}
	release(t, res.Err)
	runtime.KeepAlive(recv)
}

// TestSpillNegativeAndMisalignmentRefusals checks Plan.Execute and Invoke
// rejections for width/alignment mismatches and stack-byte overflow via
// alignment padding.
func TestSpillNegativeAndMisalignmentRefusals(t *testing.T) {
	lib := buildSpillProbe(t)
	sym := getSymbol(t, lib, "$s10spillprobe15spillTwentyIntsyS2i_S19itF")

	t.Run("execute width mismatch", func(t *testing.T) {
		p := Plan{
			Symbol: "$sX",
			Args:   []ArgSpec{{Kind: KindInt, Width: 8, Align: 8, Reg: -1, Stack: 0}},
			Result: ResultSpec{Kind: ResultInt, Reg: 0},
		}
		_, err := p.Execute(sym, 0, 0, []Arg{Int32(7)})
		if err == nil || !strings.Contains(err.Error(), "value width 4, plan width 8") {
			t.Errorf("Execute = %v, want width mismatch error", err)
		}
	})

	t.Run("execute align mismatch", func(t *testing.T) {
		p := Plan{
			Symbol: "$sX",
			Args:   []ArgSpec{{Kind: KindVector, Width: 16, Align: 16, Reg: -1, Stack: 0}},
			Result: ResultSpec{Kind: ResultNone},
		}
		_, err := p.Execute(sym, 0, 0, []Arg{{Kind: KindVector, Width: 16, Align: 8}})
		if err == nil || !strings.Contains(err.Error(), "value align 8, plan align 16") {
			t.Errorf("Execute = %v, want align mismatch error", err)
		}
	})

	t.Run("invoke alignment padding overflows MaxStackBytes", func(t *testing.T) {
		// Saturate x0..x7 and v0..v7, place 62 words (496 bytes) + 1 byte
		// (offset 496 -> NSAA 497), then a 16-byte vector whose 16-byte
		// aligned offset is 512 (bytes 512..528 > MaxStackBytes=512).
		args := make([]Arg, 0, 8+8+62+2)
		for n := 0; n < 8; n++ {
			args = append(args, Int(uintptr(n)))
		}
		for n := 0; n < 8; n++ {
			args = append(args, Float64(float64(n)))
		}
		for n := 0; n < 62; n++ {
			args = append(args, Int(uintptr(n)))
		}
		args = append(args, Int8(1), Vector(1, 2))
		if len(args) > MaxArguments {
			t.Fatalf("test setup bug: %d args exceeds MaxArguments %d", len(args), MaxArguments)
		}
		_, err := Invoke(sym, 0, 0, args)
		if err == nil || !strings.Contains(err.Error(), "exceeding limit") {
			t.Errorf("Invoke = %v, want stack byte limit error", err)
		}
	})
}
