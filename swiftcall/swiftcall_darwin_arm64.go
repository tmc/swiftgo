//go:build darwin && arm64

package swiftcall

import (
	"errors"
	"runtime"
	"unsafe"
)

// Register and stack capacities of the trampoline.
const (
	maxArguments = 7 // register words [Call] and [CallIndirect] accept

	numIntRegisters   = 8 // x0 through x7
	numFloatRegisters = 8 // v0 through v7
	numStackWords     = 8 // spill slots the trampoline frame reserves
	numResultVectors  = 4 // v0 through v3, read back after the call

	// MaxArguments is the number of arguments [Invoke] accepts. Integer
	// arguments beyond the eighth occupy stack slots, of which the
	// trampoline frame reserves eight.
	MaxArguments = numIntRegisters + numStackWords
)

type callArgs struct {
	fn             uintptr
	self           uintptr
	resultPtr      uintptr
	a              [numIntRegisters]uintptr
	f              [numFloatRegisters][2]uintptr
	stack          [numStackWords * 8]byte
	r1, r2, r3, r4 uintptr
	fr             [numResultVectors][2]uintptr
	err            uintptr
}

//go:linkname isCgo runtime.iscgo
var isCgo bool

//go:linkname runtime_cgocall runtime.cgocall
func runtime_cgocall(fn uintptr, arg unsafe.Pointer) int32

var swiftcallABI0 uintptr

// Kind says which register file an argument belongs to.
type Kind uint8

const (
	// KindInt is an integer or pointer word, passed in x0 through x7 and
	// then on the stack.
	KindInt Kind = iota

	// KindFloat is a floating-point bit pattern, passed in v0 through v7
	// and then on the stack. A Float occupies the low 32 bits of Lo, a
	// Double all 64; see [math.Float32bits] and [math.Float64bits].
	KindFloat

	// KindVector is a 128-bit vector such as SIMD4<Float>, passed whole in
	// v0 through v7. Lo is the low half, Hi the high half.
	KindVector
)

// Arg is one positional argument.
//
// The two register files are consumed independently and each densely, in
// argument order, which is what AAPCS64 and the Swift convention prescribe.
type Arg struct {
	Lo, Hi uintptr
	// W3 and W4 are the third and fourth words of a multi-word aggregate
	// value; a scalar or two-word value leaves them zero.
	W3, W4 uintptr
	Kind   Kind
}

// Int returns an integer or pointer argument.
func Int(v uintptr) Arg { return Arg{Lo: v, Kind: KindInt} }

// Float returns a floating-point argument from its bit pattern.
func Float(bits uint64) Arg { return Arg{Lo: uintptr(bits), Kind: KindFloat} }

// Vector returns a 128-bit vector argument from its two halves.
func Vector(lo, hi uint64) Arg { return Arg{Lo: uintptr(lo), Hi: uintptr(hi), Kind: KindVector} }

// Result holds the registers the trampoline reads after the call.
type Result struct {
	// R1, R2, R3 and R4 are x0, x1, x2 and x3.
	R1, R2, R3, R4 uintptr

	// F holds v0 through v3, each as its low and high 64 bits. A Double
	// result is F[0][0]; a Float result its low 32 bits; a SIMD4<Float>
	// result the whole of F[0].
	F [numResultVectors][2]uintptr

	// Err is x21, non-zero when a throwing call threw.
	Err uintptr
}

// Call invokes a Swift symbol with self placed in x20 and x21 zeroed.
//
// The arguments count is a bound, not a selector. The trampoline loads x0
// through x7 from the whole argument block on every call, so a count lower than
// the number of words written into args does not withhold the extra ones; it
// only says how many the caller believes it filled. Zero the words a callee
// must not see rather than shortening the count.
func Call(fn, self uintptr, args *[maxArguments]uintptr, arguments int) (r1, r2, r3, swiftErr uintptr, err error) {
	return CallIndirect(fn, self, 0, args, arguments)
}

// CallIndirect invokes a Swift symbol with self in x20, resultPtr in x8, and x21 zeroed.
//
// Only the argument block is pinned. Any Go memory an argument or resultPtr
// addresses must be pinned and kept alive by the caller; see the package doc.
func CallIndirect(fn, self, resultPtr uintptr, args *[maxArguments]uintptr, arguments int) (r1, r2, r3, swiftErr uintptr, err error) {
	if fn == 0 {
		return 0, 0, 0, 0, errors.New("nil Swift target")
	}
	if arguments < 0 || arguments > maxArguments {
		return 0, 0, 0, 0, errors.New("swiftcall supports 0 to 7 arguments")
	}
	if arguments != 0 && args == nil {
		return 0, 0, 0, 0, errors.New("nil arguments pointer")
	}
	c := &callArgs{fn: fn, self: self, resultPtr: resultPtr}
	if args != nil {
		copy(c.a[:maxArguments], args[:])
	}
	do(c)
	return c.r1, c.r2, c.r3, c.err, nil
}

// Invoke invokes a Swift symbol with self in x20, resultPtr in x8 (zero when
// the result is returned in registers), and x21 zeroed. Arguments are given in
// source order and assigned to registers, and then to stack slots, according
// to their [Kind].
//
// Invoke pins only the argument block. Any Go memory an argument or resultPtr
// addresses must be pinned and kept alive by the caller; see the package doc.
func Invoke(fn, self, resultPtr uintptr, args []Arg) (Result, error) {
	if fn == 0 {
		return Result{}, errors.New("nil Swift target")
	}
	if len(args) > MaxArguments {
		return Result{}, errors.New("swiftcall supports at most 16 arguments")
	}
	c := &callArgs{fn: fn, self: self, resultPtr: resultPtr}
	var ints, floats, stack int
	for _, a := range args {
		switch a.Kind {
		case KindInt, KindFloat:
			if a.Kind == KindInt && ints < numIntRegisters {
				c.a[ints] = a.Lo
				ints++
				continue
			}
			if a.Kind == KindFloat && floats < numFloatRegisters {
				c.f[floats][0] = a.Lo
				floats++
				continue
			}
			// Stack arguments are packed to their natural width on Darwin
			// and land in the byte area at word-aligned offsets for words.
			// The trampoline copies the whole area, so the value is placed
			// as the 8 bytes of one slot for a word argument.
			if stack == numStackWords {
				return Result{}, errors.New("swiftcall supports at most 8 stack arguments")
			}
			putUint64(c.stack[stack*8:], a.Lo)
			stack++
		case KindVector:
			if floats == numFloatRegisters {
				// A spilled vector needs a 16-byte slot at
				// 16-byte alignment, which the word-oriented
				// spill area cannot express. Refused rather
				// than silently misaligned.
				return Result{}, errors.New("swiftcall cannot pass a vector argument on the stack")
			}
			c.f[floats][0], c.f[floats][1] = a.Lo, a.Hi
			floats++
		default:
			return Result{}, errors.New("unknown argument kind")
		}
	}
	do(c)
	return Result{R1: c.r1, R2: c.r2, R3: c.r3, R4: c.r4, F: c.fr, Err: c.err}, nil
}

func do(c *callArgs) {
	var pinner runtime.Pinner
	pinner.Pin(c)
	// The call must go through runtime.cgocall, which switches to the
	// system stack and tells the runtime the goroutine has left Go. purego
	// installs fakecgo, which sets runtime.iscgo, so this holds in every
	// binary that can reach a Swift symbol. Go 1.27 forbids linkname to
	// runtime.asmcgocall, an assembly symbol, so there is no fallback.
	if !isCgo {
		panic("swiftcall: runtime.iscgo is false; purego's fakecgo did not initialize")
	}
	runtime_cgocall(swiftcallABI0, unsafe.Pointer(c))
	pinner.Unpin()
}

// putUint64 stores v little-endian into b, which must have at least 8 bytes.
func putUint64(b []byte, v uintptr) {
	b[0] = byte(v)
	b[1] = byte(v >> 8)
	b[2] = byte(v >> 16)
	b[3] = byte(v >> 24)
	b[4] = byte(v >> 32)
	b[5] = byte(v >> 40)
	b[6] = byte(v >> 48)
	b[7] = byte(v >> 56)
}

// putValue stores the low width bytes of v little-endian into b, for a
// packed stack value narrower than a word.
func putValue(b []byte, v uintptr, width int) {
	for i := 0; i < width; i++ {
		b[i] = byte(v >> (8 * i))
	}
}
