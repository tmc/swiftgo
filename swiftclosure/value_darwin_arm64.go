//go:build darwin && arm64

package swiftclosure

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/swiftarray"
	"github.com/tmc/swiftgo/swiftstring"
)

// Loan represents a Go function lent to Swift as a nonescaping value-shaped
// or throwing closure.
//
// The zero value is not usable; call one of the nonescaping Lend functions.
// Call [Loan.Return] after the Swift call finishes to release the lent func.
//
// For non-throwing loans, panics or conversion errors in the lent func are
// contained: the closure returns the shape's zero fallback, records the first
// failure on [Loan.Err], and skips running the func on subsequent invocations.
// For throwing loans, normal Go errors returned by the lent func are bridged
// to Swift via x21 without failing [Loan.Err], while panics are contained,
// recorded on [Loan.Err], and thrown to Swift.
//
// All methods on Loan are safe for concurrent use.
type Loan struct {
	token uintptr

	mu  sync.Mutex
	err error
}

// loanKind is encoded in the top 4 bits of a Loan token so invoking a returned
// loan after its map entry is deleted still produces the shape's safe fallback
// without keeping a process-lifetime tombstone in valueLoans.m.
type loanKind uint8

const (
	loanKindDefault loanKind = iota
	loanKindString
	loanKindIntArray
	loanKindOpaque
	loanKindThrowing
	loanKindThrowingConsumeString
)

const (
	loanTokenMask      = (uintptr(1) << 40) - 1
	loanOpaqueSizeMask = (uintptr(1) << 20) - 1
)

func makeRevokeTag(kind loanKind, payload uintptr) uintptr {
	return (uintptr(kind) << 60) | ((payload & loanOpaqueSizeMask) << 40)
}

// A loanBody is one lent func together with the answer it owes Swift when it
// cannot run: call writes the result into the Frame, zero writes the shape's
// zero value there, and consume releases/destroys any consumed argument once
// on every exit path.
type loanBody struct {
	loan      *Loan
	call      func(*Frame) error
	zero      func(*Frame)
	consume   func(*Frame)
	throws    bool
	revokeTag uintptr
}

var valueLoans struct {
	sync.Mutex
	next uintptr
	m    map[uintptr]*loanBody
}

// lend registers body and answers the loan that names it. The token is a
// monotonic counter tagged with the shape's revocation kind rather than an
// address, so the context word Swift receives is never a Go pointer, and it is
// never reused: a token names one loan for the life of the process.
func lend(body *loanBody) *Loan {
	initValueTrampoline()
	valueLoans.Lock()
	defer valueLoans.Unlock()
	if valueLoans.m == nil {
		valueLoans.m = make(map[uintptr]*loanBody)
	}
	// Token 0 is never handed out: it is what an uninitialised context
	// register would carry, and a lookup of it must find nothing.
	valueLoans.next++
	seq := valueLoans.next & loanTokenMask
	if seq == 0 {
		valueLoans.next++
		seq = valueLoans.next & loanTokenMask
	}
	token := (body.revokeTag &^ loanTokenMask) | seq
	l := &Loan{token: token}
	body.loan = l
	valueLoans.m[l.token] = body
	return l
}

// lookupValue returns the live loanBody for token, or nil if returned or unknown.
func lookupValue(token uintptr) *loanBody {
	valueLoans.Lock()
	defer valueLoans.Unlock()
	return valueLoans.m[token]
}

// Function is the first word of the thick closure value: the invocation
// function pointer. It returns 0 on a nil receiver.
func (l *Loan) Function() uintptr {
	if l == nil {
		return 0
	}
	return valueTrampolineAddr
}

// Context is the second word: the context the invocation function receives in
// x20. It returns 0 on a nil receiver.
func (l *Loan) Context() uintptr {
	if l == nil {
		return 0
	}
	return l.token
}

// Return ends the loan and removes it from the active registry. Invoking it
// afterwards answers the shape's zero value (or throws [ErrRevoked] for
// throwing loans) and is counted by [Revoked]. It is idempotent and safe to
// call on a nil receiver.
func (l *Loan) Return() {
	if l == nil || l.token == 0 {
		return
	}
	valueLoans.Lock()
	defer valueLoans.Unlock()
	delete(valueLoans.m, l.token)
}

// Err reports the first failure the loan contained, or nil. It is the only
// channel a lent func has for an error: Swift receives the zero value. It
// returns nil on a nil receiver.
func (l *Loan) Err() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.err
}

// fail records the first failure. Later ones are dropped: the first is the
// one that happened before the answers became meaningless.
func (l *Loan) fail(err error) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.err == nil {
		l.err = err
	}
}

// run invokes the lent func, containing whatever it does. A panic must not
// leave this frame: above it is a Swift frame, which carries no Go unwind
// information, so a panic that escapes here is not an error the program can
// report but a dead process.
func (b *loanBody) run(f *Frame) {
	if b.throws {
		inArgs := *f
		f.Err = 0
		if prevErr := b.loan.Err(); prevErr != nil {
			if b.consume != nil {
				runLoanHook(b.loan, b.consume, &inArgs)
			}
			f.X = [8]uintptr{}
			f.F = [8]uint64{}
			f.Err = newSwiftError(prevErr)
			return
		}
		var thrown error
		func() {
			defer func() {
				if v := recover(); v != nil {
					var perr error
					if err, ok := v.(error); ok {
						perr = fmt.Errorf("panic in a lent closure: %w", err)
					} else {
						perr = fmt.Errorf("panic in a lent closure: %v", v)
					}
					b.loan.fail(perr)
					thrown = perr
				}
				if b.consume != nil {
					runLoanHook(b.loan, b.consume, &inArgs)
				}
			}()
			thrown = b.call(f)
		}()
		if thrown != nil {
			f.X = [8]uintptr{}
			f.F = [8]uint64{}
			f.Err = newSwiftError(thrown)
		}
		return
	}

	if b.loan.Err() != nil {
		f.X = [8]uintptr{}
		f.F = [8]uint64{}
		if b.zero != nil {
			runLoanHook(b.loan, b.zero, f)
		}
		return
	}
	defer func() {
		if v := recover(); v != nil {
			// A panic whose value is an error keeps that error
			// wrapped, so a lender that panics with a sentinel --
			// swiftcall.ErrClosed is the one the generated
			// bindings use -- can still test for it with errors.Is.
			if err, ok := v.(error); ok {
				b.loan.fail(fmt.Errorf("panic in a lent closure: %w", err))
			} else {
				b.loan.fail(fmt.Errorf("panic in a lent closure: %v", v))
			}
			// The func stopped part way, so whatever is in the
			// frame is not an answer. Overwrite it.
			f.X = [8]uintptr{}
			f.F = [8]uint64{}
			if b.zero != nil {
				runLoanHook(b.loan, b.zero, f)
			}
		}
	}()
	if err := b.call(f); err != nil {
		b.loan.fail(err)
		f.X = [8]uintptr{}
		f.F = [8]uint64{}
		if b.zero != nil {
			runLoanHook(b.loan, b.zero, f)
		}
	}
}

func runLoanHook(loan *Loan, hook func(*Frame), f *Frame) {
	defer func() {
		if v := recover(); v != nil && loan != nil {
			if err, ok := v.(error); ok {
				loan.fail(fmt.Errorf("panic in a lent closure: %w", err))
			} else {
				loan.fail(fmt.Errorf("panic in a lent closure: %v", v))
			}
		}
	}()
	hook(f)
}

// revokeValueFrame writes the shape's safe fallback for a returned or unknown
// nonescaping loan using the revocation tag encoded in f.Ctx.
func revokeValueFrame(f *Frame) {
	inArgs := *f
	kind := loanKind(f.Ctx >> 60)
	if kind == loanKindThrowingConsumeString {
		runLoanHook(nil, releaseDirectStringArg, &inArgs)
	}
	f.X = [8]uintptr{}
	f.F = [8]uint64{}
	switch kind {
	case loanKindString:
		writeEmptyDirectString(f)
	case loanKindIntArray:
		writeEmptyIntArray(f)
	case loanKindOpaque:
		size := int((f.Ctx >> 40) & loanOpaqueSizeMask)
		if f.Ret != 0 && size > 0 {
			clear(unsafe.Slice((*byte)(rawPointer(f.Ret)), size))
		}
	case loanKindThrowing, loanKindThrowingConsumeString:
		f.Err = newSwiftError(ErrRevoked)
	}
}

// invokeValue is the one Go callback every value-shaped or throwing loan is
// invoked through. It takes the address of the register block the trampoline
// built, which addresses Swift's stack and is never a Go pointer.
func invokeValue(block uintptr) uintptr {
	f := (*Frame)(rawPointer(block))
	body := lookupValue(f.Ctx)
	if body == nil {
		revoked.Add(1)
		revokeValueFrame(f)
		return 0
	}
	body.run(f)
	return 0
}

// valueTrampolinePC returns the raw ABI0 address of valueTrampoline.
func valueTrampolinePC() uintptr

var (
	valueOnce           sync.Once
	valueCallback       uintptr
	valueTrampolineAddr uintptr
)

func initValueTrampoline() {
	valueOnce.Do(func() {
		valueCallback = purego.NewCallback(invokeValue)
		valueTrampolineAddr = valueTrampolinePC()
	})
}

var (
	intArrayBuilderOnce sync.Once
	intArrayBuilder     *swiftarray.Builder
	intArrayBuilderErr  error
)

func getIntArrayBuilder() (*swiftarray.Builder, error) {
	intArrayBuilderOnce.Do(func() {
		intArrayBuilder, intArrayBuilderErr = swiftarray.NewBuilder("Si")
	})
	return intArrayBuilder, intArrayBuilderErr
}

func writeEmptyIntArray(f *Frame) {
	b, err := getIntArrayBuilder()
	if err != nil {
		f.X[0] = 0
		return
	}
	v, err := b.Build(0, func(unsafe.Pointer) {})
	if err != nil {
		f.X[0] = 0
		return
	}
	f.X[0] = v.Word()
}

// LendOpaqueFunc lends fn as a nonescaping closure over an address-only value
// of size bytes: Swift passes the argument's address in x0 and the result's
// address in x8, and fn answers the result's bytes.
//
// The bytes are copied in and out, so fn neither reads nor writes Swift
// memory after it returns. Only a trivial value may travel this way: the
// copies are memcpy, which is the whole of the value witness for a value that
// owns nothing, and none of it for a value with a reference-counted or
// otherwise non-trivial field. A struct of Ints is trivial; a struct with a
// String or a class field is not, and this function must not be used for one.
//
// fn must answer exactly size bytes. A shorter or longer answer is a failure,
// contained like a panic and reported by [Loan.Err]. Passing size < 0 or a nil
// fn returns a failed Loan whose [Loan.Err] is non-nil and whose invocations
// safely no-op.
func LendOpaqueFunc(size int, fn func(arg []byte) []byte) *Loan {
	if size < 0 {
		l := lend(&loanBody{
			call: func(f *Frame) error { return nil },
			zero: func(f *Frame) {},
		})
		l.fail(fmt.Errorf("swiftclosure: LendOpaqueFunc: negative size %d", size))
		return l
	}
	var revokeTag uintptr
	if uintptr(size) <= loanOpaqueSizeMask {
		revokeTag = makeRevokeTag(loanKindOpaque, uintptr(size))
	}
	if fn == nil {
		l := lend(&loanBody{
			call: func(f *Frame) error { return nil },
			zero: func(f *Frame) {
				if f.Ret != 0 && size > 0 {
					clear(unsafe.Slice((*byte)(rawPointer(f.Ret)), size))
				}
			},
			revokeTag: revokeTag,
		})
		l.fail(errors.New("swiftclosure: LendOpaqueFunc: nil callback"))
		return l
	}
	return lend(&loanBody{
		call: func(f *Frame) error {
			if size > 0 && f.X[0] == 0 {
				return errors.New("null indirect argument pointer")
			}
			if size > 0 && f.Ret == 0 {
				return errors.New("null indirect result buffer")
			}
			in := make([]byte, size)
			if size > 0 {
				copy(in, unsafe.Slice((*byte)(rawPointer(f.X[0])), size))
			}
			out := fn(in)
			if len(out) != size {
				return fmt.Errorf("lent closure answered %d bytes, want %d", len(out), size)
			}
			if size > 0 {
				copy(unsafe.Slice((*byte)(rawPointer(f.Ret)), size), out)
			}
			return nil
		},
		zero: func(f *Frame) {
			if f.Ret != 0 && size > 0 {
				clear(unsafe.Slice((*byte)(rawPointer(f.Ret)), size))
			}
		},
		revokeTag: revokeTag,
	})
}

// LendStringMapFunc lends fn as a nonescaping closure of Swift type
// (String) -> String.
//
// The incoming String in x0/x1 is borrowed (+0) and not released; the returned
// String in x0/x1 is owned (+1) via [swiftstring.FromUTF8] and released by
// Swift. Conversion errors or panics return an empty String and record on
// [Loan.Err].
func LendStringMapFunc(fn func(string) string) *Loan {
	return lend(&loanBody{
		call: func(f *Frame) error {
			in := swiftstring.String{CountAndFlags: uint64(f.X[0]), Object: f.X[1]}
			s, err := in.UTF8()
			if err != nil {
				return fmt.Errorf("read the Swift String argument: %w", err)
			}
			// in is borrowed at +0. It is not released here.
			out, err := swiftstring.FromUTF8(fn(s))
			if err != nil {
				return fmt.Errorf("build the Swift String result: %w", err)
			}
			f.X[0] = uintptr(out.CountAndFlags)
			f.X[1] = out.Object
			return nil
		},
		zero:      writeEmptyDirectString,
		revokeTag: makeRevokeTag(loanKindString, 0),
	})
}

// LendIntArrayFunc lends fn as a nonescaping closure of Swift type
// ([Int]) -> [Int].
//
// The incoming Array<Int> in x0 is borrowed (+0) and copied into Go; the
// returned slice is copied into a fresh +1 Swift Array<Int> in x0.
func LendIntArrayFunc(fn func([]int) []int) *Loan {
	b, berr := getIntArrayBuilder()
	return lend(&loanBody{
		call: func(f *Frame) error {
			if berr != nil {
				return fmt.Errorf("Array<Int> builder: %w", berr)
			}
			in, err := readIntArray(b, f.X[0])
			if err != nil {
				return fmt.Errorf("read the Swift Array argument: %w", err)
			}
			out := fn(in)
			v, err := b.Build(len(out), func(elements unsafe.Pointer) {
				dst := unsafe.Slice((*int)(elements), len(out))
				copy(dst, out)
			})
			if err != nil {
				return fmt.Errorf("build the Swift Array result: %w", err)
			}
			f.X[0] = v.Word()
			return nil
		},
		zero:      writeEmptyIntArray,
		revokeTag: makeRevokeTag(loanKindIntArray, 0),
	})
}

// readIntArray copies the elements of the Array<Int> named by word. The array
// is borrowed: nothing here retains or releases it.
func readIntArray(b *swiftarray.Builder, word uintptr) ([]int, error) {
	if word == 0 {
		return nil, errors.New("null array word")
	}
	v := b.Wrap(word)
	n := v.Len()
	out := make([]int, n)
	for i := range out {
		p, err := v.Element(i)
		if err != nil {
			return nil, err
		}
		out[i] = *(*int)(p)
	}
	return out, nil
}
