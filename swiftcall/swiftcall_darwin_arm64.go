//go:build darwin && arm64

package swiftcall

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"
	"unsafe"
)

const inlineStackBytes = 64

type callArgs struct {
	fn             uintptr
	self           uintptr
	resultPtr      uintptr
	a              [numIntRegisters]uintptr
	f              [numFloatRegisters][2]uintptr
	r1, r2, r3, r4 uintptr
	fr             [numResultVectors][2]uintptr
	err            uintptr
	stackPtr       uintptr
	stackBytes     uintptr
	inlineStack    [inlineStackBytes]byte
}

// Each synchronous caller owns its frame until the trampoline returns.
var callFrames = sync.Pool{New: func() any { return new(callArgs) }}

func putCallFrame(c *callArgs) {
	// The trampoline loads every argument register and copies the inline
	// stack area, including slots the next caller does not write.
	*c = callArgs{}
	callFrames.Put(c)
}

//go:linkname isCgo runtime.iscgo
var isCgo bool

//go:linkname runtime_cgocall runtime.cgocall
func runtime_cgocall(fn uintptr, arg unsafe.Pointer) int32

var swiftcallABI0 uintptr

// Arg is one positional argument.
//
// The two register files are consumed independently and each densely, in
// argument order, which is what AAPCS64 and the Swift convention prescribe.
// Arguments that overflow their register file pack onto the stack at their
// natural alignment per Apple's darwin/arm64 ABI.
type Arg struct {
	Lo, Hi uintptr
	// W3 and W4 are the third and fourth words of a multi-word aggregate
	// value; a scalar or two-word value leaves them zero.
	W3, W4 uintptr
	Kind   Kind
	// Width is the byte width of the value when spilled to the stack:
	// 1, 2, 4, or 8 for KindInt; 4 or 8 for KindFloat; 16 for KindVector.
	// Zero selects the default width for Kind (8 for KindInt and KindFloat,
	// 16 for KindVector).
	Width uint8
	// Align is the natural byte alignment of the value on the stack.
	// Zero selects the natural alignment equal to Width.
	Align uint8
}

// Int returns a word-sized integer or pointer argument (8 bytes).
func Int(v uintptr) Arg { return Arg{Lo: v, Kind: KindInt} }

// Bool returns a 1-byte boolean argument.
func Bool(v bool) Arg {
	var lo uintptr
	if v {
		lo = 1
	}
	return Arg{Lo: lo, Kind: KindInt, Width: 1, Align: 1}
}

// Int8 returns a 1-byte signed integer argument.
func Int8(v int8) Arg { return Arg{Lo: uintptr(uint64(int64(v))), Kind: KindInt, Width: 1, Align: 1} }

// Uint8 returns a 1-byte unsigned integer argument.
func Uint8(v uint8) Arg { return Arg{Lo: uintptr(v), Kind: KindInt, Width: 1, Align: 1} }

// Int16 returns a 2-byte signed integer argument.
func Int16(v int16) Arg { return Arg{Lo: uintptr(uint64(int64(v))), Kind: KindInt, Width: 2, Align: 2} }

// Uint16 returns a 2-byte unsigned integer argument.
func Uint16(v uint16) Arg { return Arg{Lo: uintptr(v), Kind: KindInt, Width: 2, Align: 2} }

// Int32 returns a 4-byte signed integer argument.
func Int32(v int32) Arg { return Arg{Lo: uintptr(uint64(int64(v))), Kind: KindInt, Width: 4, Align: 4} }

// Uint32 returns a 4-byte unsigned integer argument.
func Uint32(v uint32) Arg { return Arg{Lo: uintptr(v), Kind: KindInt, Width: 4, Align: 4} }

// Float returns an 8-byte floating-point argument from its bit pattern.
// For a 4-byte Float (float32) that may spill to the stack, use [Float32].
func Float(bits uint64) Arg { return Arg{Lo: uintptr(bits), Kind: KindFloat} }

// Float32 returns a 4-byte floating-point argument.
func Float32(v float32) Arg {
	return Arg{Lo: uintptr(math.Float32bits(v)), Kind: KindFloat, Width: 4, Align: 4}
}

// Float64 returns an 8-byte floating-point argument.
func Float64(v float64) Arg {
	return Arg{Lo: uintptr(math.Float64bits(v)), Kind: KindFloat, Width: 8, Align: 8}
}

// Vector returns a 128-bit (16-byte, 16-byte aligned) vector argument from its two halves.
func Vector(lo, hi uint64) Arg {
	return Arg{Lo: uintptr(lo), Hi: uintptr(hi), Kind: KindVector, Width: 16, Align: 16}
}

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
	c := callFrames.Get().(*callArgs)
	defer putCallFrame(c)
	c.fn, c.self, c.resultPtr = fn, self, resultPtr
	if args != nil {
		copy(c.a[:maxArguments], args[:])
	}
	do(c, nil)
	return c.r1, c.r2, c.r3, c.err, nil
}

// resolveArgLayout determines the byte width and alignment of a for darwin/arm64
// and rejects malformed Kind/Width/Align combinations.
func resolveArgLayout(a Arg) (width, align int, err error) {
	width = int(a.Width)
	if width == 0 {
		switch a.Kind {
		case KindInt, KindFloat:
			width = 8
		case KindVector:
			width = 16
		default:
			return 0, 0, errors.New("unknown argument kind")
		}
	}
	align = int(a.Align)
	if align == 0 {
		align = width
	}
	if err := validateArgLayout(a.Kind, width, align); err != nil {
		return 0, 0, err
	}
	return width, align, nil
}

// Invoke invokes a Swift symbol with self in x20, resultPtr in x8 (zero when
// the result is returned in registers), and x21 zeroed. Arguments are given in
// source order and assigned to registers, and then packed onto the stack at
// their natural alignment, according to their [Kind], Width, and Align.
//
// Invoke pins only the argument block and any internal stack buffer. Any Go
// memory an argument or resultPtr addresses must be pinned and kept alive by
// the caller; see the package doc.
func Invoke(fn, self, resultPtr uintptr, args []Arg) (Result, error) {
	if fn == 0 {
		return Result{}, errors.New("nil Swift target")
	}
	if len(args) > MaxArguments {
		return Result{}, fmt.Errorf("swiftcall supports at most %d arguments", MaxArguments)
	}
	var ints, floats, stackOff int
	for i, a := range args {
		w, align, err := resolveArgLayout(a)
		if err != nil {
			return Result{}, fmt.Errorf("swiftcall: argument %d: %w", i, err)
		}
		switch a.Kind {
		case KindInt:
			if ints < numIntRegisters {
				ints++
				continue
			}
		case KindFloat, KindVector:
			if floats < numFloatRegisters {
				floats++
				continue
			}
		}
		off := alignUp(stackOff, align)
		if off+w > MaxStackBytes {
			return Result{}, fmt.Errorf("swiftcall: argument %d requires %d stack bytes, exceeding limit of %d",
				i, off+w, MaxStackBytes)
		}
		stackOff = off + w
	}

	c := &callArgs{fn: fn, self: self, resultPtr: resultPtr}
	allocBytes := alignUp(stackOff, 16)
	var stackBuf []byte
	var stack []byte
	if allocBytes > 0 {
		if allocBytes <= len(c.inlineStack) {
			stack = c.inlineStack[:allocBytes]
		} else {
			stackBuf = make([]byte, allocBytes)
			stack = stackBuf
		}
		c.stackBytes = uintptr(allocBytes)
	}

	ints, floats, stackOff = 0, 0, 0
	for _, a := range args {
		w, align, _ := resolveArgLayout(a)
		switch a.Kind {
		case KindInt:
			if ints < numIntRegisters {
				c.a[ints] = a.Lo
				ints++
				continue
			}
			off := alignUp(stackOff, align)
			putValue(stack[off:], a.Lo, w)
			stackOff = off + w
		case KindFloat:
			if floats < numFloatRegisters {
				c.f[floats][0] = a.Lo
				floats++
				continue
			}
			off := alignUp(stackOff, align)
			putValue(stack[off:], a.Lo, w)
			stackOff = off + w
		case KindVector:
			if floats < numFloatRegisters {
				c.f[floats][0], c.f[floats][1] = a.Lo, a.Hi
				floats++
				continue
			}
			off := alignUp(stackOff, align)
			putUint64(stack[off:], a.Lo)
			putUint64(stack[off+8:], a.Hi)
			stackOff = off + 16
		}
	}
	do(c, stackBuf)
	return Result{R1: c.r1, R2: c.r2, R3: c.r3, R4: c.r4, F: c.fr, Err: c.err}, nil
}

func do(c *callArgs, stackBuf []byte) {
	var pinner runtime.Pinner
	pinner.Pin(c)
	if len(stackBuf) > 0 {
		pinner.Pin(&stackBuf[0])
		c.stackPtr = uintptr(unsafe.Pointer(&stackBuf[0]))
	} else {
		// Always pass at least the 64-byte zeroed inline stack area so
		// observers of the stack argument area (such as capturestub) see
		// zeroed unused slots rather than the trampoline's saved frame.
		if c.stackBytes < inlineStackBytes {
			c.stackBytes = inlineStackBytes
		}
		c.stackPtr = uintptr(unsafe.Pointer(&c.inlineStack[0]))
	}
	// The call must go through runtime.cgocall, which switches to the
	// system stack and tells the runtime the goroutine has left Go. purego
	// installs fakecgo, which sets runtime.iscgo, so this holds in every
	// binary that can reach a Swift symbol. Go 1.27 forbids linkname to
	// runtime.asmcgocall, an assembly symbol, so there is no fallback.
	if !isCgo {
		pinner.Unpin()
		panic("swiftcall: runtime.iscgo is false; purego's fakecgo did not initialize")
	}
	runtime_cgocall(swiftcallABI0, unsafe.Pointer(c))
	pinner.Unpin()
	runtime.KeepAlive(stackBuf)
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
