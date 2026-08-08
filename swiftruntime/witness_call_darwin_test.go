//go:build darwin && arm64

package swiftruntime_test

import (
	"runtime"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
)

// The SwiftwitnessyShapes protocol and its one conformer, by mangled name. The
// protocol prefix is the base the requirement descriptors are measured from.
const (
	shapesProtocol = "$s12swiftfixture19SwiftwitnessyShapes"

	reqNullary   = shapesProtocol + "P7nullarySiyF"
	reqTwoArgs   = shapesProtocol + "P7twoArgsyS2i_SitF"
	reqBump      = shapesProtocol + "P4bumpyySiF"
	reqFallible  = shapesProtocol + "P8fallibleyS2iKF"
	reqRet1      = shapesProtocol + "P4ret1SiyF"
	reqRet2      = shapesProtocol + "P4ret2Si_SityF"
	reqRet3      = shapesProtocol + "P4ret3Si_S2ityF"
	reqRet4      = shapesProtocol + "P4ret4Si_S3ityF"
	reqRet5      = shapesProtocol + "P4ret5Si_S4ityF"
	reqSevenArgs = shapesProtocol + "P9sevenArgsyS2i_S6itF"
	reqEightArgs = shapesProtocol + "P9eightArgsyS2i_S7itF"
	reqChained   = shapesProtocol + "P7chainedyS2iF"

	dirNullary   = "$s12swiftfixture17SwiftwitnessyImplV7nullarySiyF"
	dirTwoArgs   = "$s12swiftfixture17SwiftwitnessyImplV7twoArgsyS2i_SitF"
	dirBump      = "$s12swiftfixture17SwiftwitnessyImplV4bumpyySiF"
	dirFallible  = "$s12swiftfixture17SwiftwitnessyImplV8fallibleyS2iKF"
	dirSevenArgs = "$s12swiftfixture17SwiftwitnessyImplV9sevenArgsyS2i_S6itF"
	dirEightArgs = "$s12swiftfixture17SwiftwitnessyImplV9eightArgsyS2i_S7itF"
	dirChained   = "$s12swiftfixture17SwiftwitnessyImplV09chainedOnC0yS2i_SitFZ"
)

// shapesWitness locates the SwiftwitnessyImpl : SwiftwitnessyShapes witness
// table through swift_conformsToProtocol2 — not by resolving the WP symbol —
// and returns the witness for one requirement together with the table, which a
// witness_method call must be given as an argument.
func shapesWitness(t *testing.T, requirement string) (fn, metadata, table uintptr) {
	t.Helper()
	metadata = typeMetadata(t, symImplAccessor)
	table, _ = lookupConformance(t, conformsToProtocol2(t), metadata, fixtureSymbol(t, symShapesProtocol), 0)
	if table == 0 {
		t.Fatal("SwiftwitnessyImpl : SwiftwitnessyShapes conformance not found")
	}
	fn = witnessWord(table, witnessIndex(t, shapesProtocol, requirement))
	if fn == 0 {
		t.Fatalf("witness for %s is nil", requirement)
	}
	return fn, metadata, table
}

// witnessArgs builds the argument list for a witness_method call: the formal
// arguments in declaration order, then Self metadata, then the Self witness
// table. The two trailing words are the whole point — they follow the formal
// arguments rather than leading them, so a nullary requirement cannot tell a
// correct binding from one that puts them first.
func witnessArgs(metadata, table uintptr, formal ...int64) []swiftcall.Arg {
	args := make([]swiftcall.Arg, 0, len(formal)+2)
	for _, v := range formal {
		args = append(args, swiftcall.Int(uintptr(v)))
	}
	return append(args, swiftcall.Int(metadata), swiftcall.Int(table))
}

// callSwift invokes a Swift entry point with a receiver passed by address, and
// returns the whole register result. SwiftwitnessyImpl is resilient, so both a
// witness and a direct entry point take self indirectly.
func callSwift(t *testing.T, fn uintptr, self *int64, resultPtr uintptr, args []swiftcall.Arg) swiftcall.Result {
	t.Helper()
	var pin runtime.Pinner
	defer pin.Unpin()
	pin.Pin(self)

	res, err := swiftcall.Invoke(fn, uintptr(unsafe.Pointer(self)), resultPtr, args)
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	runtime.KeepAlive(self)
	return res
}

// TestWitnessCallWithArguments is the measurement the nullary case cannot make.
//
// Self metadata and the Self witness table are trailing parameters: they follow
// the formal arguments. With no formal arguments the two land in x0 and x1, so
// a binding that leads with them agrees with a correct one on every nullary
// requirement and corrupts every other. Here twoArgs weights its arguments by
// distinct powers of ten, so leading Self would put two pointers where 10 and
// 20 belong and produce an absurd number rather than a near-miss.
//
// The comparison is against Swift's own compiled direct entry point on the same
// receiver, not against a Go-side expectation.
func TestWitnessCallWithArguments(t *testing.T) {
	const base int64 = 7
	fn, metadata, table := shapesWitness(t, reqTwoArgs)

	self := base
	got := int64(callSwift(t, fn, &self, 0, witnessArgs(metadata, table, 10, 20)).R1)

	direct := base
	want := int64(callSwift(t, fixtureSymbol(t, dirTwoArgs), &direct, 0,
		[]swiftcall.Arg{swiftcall.Int(10), swiftcall.Int(20)}).R1)

	if got != want {
		t.Errorf("witness twoArgs(10, 20) = %d, Swift's direct entry returned %d", got, want)
	}
	if self != base {
		t.Errorf("receiver changed to %d; a non-mutating witness must not write through self", self)
	}
}

// TestWitnessCallNullary closes the nullary case by calling it, which
// witness-index-2026-08-07.md proved only at the index level.
func TestWitnessCallNullary(t *testing.T) {
	const base int64 = 7
	fn, metadata, table := shapesWitness(t, reqNullary)

	self := base
	got := int64(callSwift(t, fn, &self, 0, witnessArgs(metadata, table)).R1)

	direct := base
	want := int64(callSwift(t, fixtureSymbol(t, dirNullary), &direct, 0, nil).R1)
	if got != want {
		t.Errorf("witness nullary() = %d, Swift's direct entry returned %d", got, want)
	}
}

// TestWitnessCallMutating checks a mutating requirement, whose self is @inout.
//
// The receiver is written through rather than copied, so the evidence is in the
// caller's own storage after the call, and a witness handed the wrong self
// would leave it untouched. The same call is made through Swift's direct entry
// point on a second receiver and the two must land on the same value.
func TestWitnessCallMutating(t *testing.T) {
	const base int64 = 7
	fn, metadata, table := shapesWitness(t, reqBump)

	self := base
	callSwift(t, fn, &self, 0, witnessArgs(metadata, table, 6))

	direct := base
	callSwift(t, fixtureSymbol(t, dirBump), &direct, 0, []swiftcall.Arg{swiftcall.Int(6)})

	if self == base {
		t.Errorf("receiver is still %d; the mutating witness did not write through self", self)
	}
	if self != direct {
		t.Errorf("witness left the receiver at %d, Swift's direct entry left it at %d", self, direct)
	}
}

// TestWitnessCallThrowing checks a throwing requirement, whose error slot is
// x21 and whose Self metadata and witness table still trail the formal
// arguments — the swifterror register is not an argument and displaces nothing.
//
// Both outcomes are exercised. A test that only took the succeeding path would
// pass with the error register never read, and a test that only took the
// throwing path could not tell a thrown error from a wrongly-decoded register.
func TestWitnessCallThrowing(t *testing.T) {
	const base int64 = 7
	fn, metadata, table := shapesWitness(t, reqFallible)
	directFn := fixtureSymbol(t, dirFallible)

	tests := []struct {
		name  string
		arg   int64
		throw bool
	}{
		{"succeeds", 5, false},
		{"throws", -1, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			self := base
			got := callSwift(t, fn, &self, 0, witnessArgs(metadata, table, tt.arg))

			direct := base
			want := callSwift(t, directFn, &direct, 0, []swiftcall.Arg{swiftcall.Int(uintptr(tt.arg))})

			if (got.Err != 0) != tt.throw {
				t.Errorf("witness error register = %#x, want throw = %v", got.Err, tt.throw)
			}
			if (got.Err != 0) != (want.Err != 0) {
				t.Errorf("witness threw = %v but Swift's direct entry threw = %v", got.Err != 0, want.Err != 0)
			}
			if !tt.throw && got.R1 != want.R1 {
				t.Errorf("witness fallible(%d) = %d, Swift's direct entry returned %d", tt.arg, got.R1, want.R1)
			}
			if tt.throw {
				errorRelease(t, got.Err)
				errorRelease(t, want.Err)
			}
		})
	}
}

// TestWitnessDirectReturnLimit bisects the width at which a witness's result
// stops coming back in registers and starts being written through the indirect
// result pointer in x8.
//
// witness-convention-2026-08-07.md observed a 48-byte result going indirect and
// left the boundary unmeasured. The measurement here does not read the compiler
// output: each call is given a result buffer prefilled with a sentinel, and
// whether Swift wrote into it is the answer. A direct return leaves the
// sentinel intact, because x8 is then ignored.
func TestWitnessDirectReturnLimit(t *testing.T) {
	const base int64 = 7
	const sentinel = -0x0123456789ab

	tests := []struct {
		name        string
		requirement string
		words       int
	}{
		{"one word", reqRet1, 1},
		{"two words", reqRet2, 2},
		{"three words", reqRet3, 3},
		{"four words", reqRet4, 4},
		{"five words", reqRet5, 5},
	}

	indirect := make(map[int]bool)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fn, metadata, table := shapesWitness(t, tt.requirement)

			buf := make([]int64, 8)
			for i := range buf {
				buf[i] = sentinel
			}
			var pin runtime.Pinner
			defer pin.Unpin()
			pin.Pin(unsafe.SliceData(buf))

			self := base
			res := callSwift(t, fn, &self, uintptr(unsafe.Pointer(unsafe.SliceData(buf))), witnessArgs(metadata, table))
			runtime.KeepAlive(buf)

			wrote := buf[0] != sentinel
			indirect[tt.words] = wrote
			if wrote {
				t.Logf("%d words: indirect, buffer = %v", tt.words, buf[:tt.words])
				// The first element of every ret* result is base + 10*words.
				if want := base + int64(10*tt.words); buf[0] != want {
					t.Errorf("indirect result[0] = %d, want %d", buf[0], want)
				}
				return
			}
			t.Logf("%d words: direct, x0=%d x1=%d x2=%d", tt.words, int64(res.R1), int64(res.R2), int64(res.R3))
			if want := base + int64(10*tt.words); int64(res.R1) != want {
				t.Errorf("direct result x0 = %d, want %d", int64(res.R1), want)
			}
		})
	}

	// The boundary must be a single step from direct to indirect: some prefix
	// of widths returns in registers and every wider one does not. A result
	// that went indirect at three words and direct again at four would mean the
	// rule is not a width threshold at all.
	seen := false
	for w := 1; w <= 5; w++ {
		if indirect[w] {
			seen = true
			continue
		}
		if seen {
			t.Errorf("%d words returns directly although a narrower result went indirect; the limit is not monotone", w)
		}
	}
	if !indirect[5] {
		t.Error("a five-word result was returned in registers; no direct-return limit was found at or below five words")
	}
}

// TestWitnessCallArgumentsSpillToStack checks the two arities that bracket the
// end of the integer register file, which is where the trailing-parameter rule
// stops being a statement about registers.
//
// sevenArgs has seven formal arguments, so they take x0 through x6, Self
// metadata takes x7, and the Self witness table is the first stack word.
// eightArgs fills x0 through x7 with formal arguments and pushes both trailing
// words onto the stack. Nothing about that follows from the two-argument case;
// witness-convention-2026-08-07.md marked it inferred.
func TestWitnessCallArgumentsSpillToStack(t *testing.T) {
	const base int64 = 7

	tests := []struct {
		name        string
		requirement string
		direct      string
		formal      []int64
	}{
		{"seven arguments, table on the stack", reqSevenArgs, dirSevenArgs, []int64{1, 2, 3, 4, 5, 6, 7}},
		{"eight arguments, metadata and table on the stack", reqEightArgs, dirEightArgs, []int64{1, 2, 3, 4, 5, 6, 7, 8}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fn, metadata, table := shapesWitness(t, tt.requirement)

			self := base
			got := int64(callSwift(t, fn, &self, 0, witnessArgs(metadata, table, tt.formal...)).R1)

			formal := make([]swiftcall.Arg, len(tt.formal))
			for i, v := range tt.formal {
				formal[i] = swiftcall.Int(uintptr(v))
			}
			direct := base
			want := int64(callSwift(t, fixtureSymbol(t, tt.direct), &direct, 0, formal).R1)

			if got != want {
				t.Errorf("witness returned %d, Swift's direct entry returned %d", got, want)
			}
		})
	}
}

// TestWitnessCallSelfWitnessTableIsUsed is the only test here that can tell the
// two trailing words apart.
//
// Every other requirement of SwiftwitnessyShapes is witnessed by a thunk that
// forwards to a concrete method on SwiftwitnessyImpl and never reads Self or
// the Self witness table; swapping the two words leaves all of them passing.
// chained() is satisfied by the protocol extension's default implementation,
// whose body re-dispatches nullary() through the witness table it was given, so
// it fails if the word is not a witness table for this conformance.
//
// The expected answer comes from Swift computing chained() on the same receiver
// through its own dispatch, not from arithmetic on the Go side.
func TestWitnessCallSelfWitnessTableIsUsed(t *testing.T) {
	const base int64 = 7
	fn, metadata, table := shapesWitness(t, reqChained)

	self := base
	got := int64(callSwift(t, fn, &self, 0, witnessArgs(metadata, table, 9)).R1)

	// chainedOnImpl is static, so the self register carries type metadata.
	res, err := swiftcall.Invoke(fixtureSymbol(t, dirChained), metadata, 0,
		[]swiftcall.Arg{swiftcall.Int(uintptr(base)), swiftcall.Int(9)})
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	want := int64(res.R1)

	if got != want {
		t.Errorf("witness chained(9) = %d, Swift computed %d", got, want)
	}
}
