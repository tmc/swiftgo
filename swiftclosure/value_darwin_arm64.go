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

// A Loan is a Go func lent to Swift as a nonescaping closure whose argument
// and result are value shapes rather than scalars, or that throws Swift errors.
//
// The zero value is not usable; call one of the Lend functions. A loan is
// valid until [Loan.Return], which the lender owes on every path out of the
// call it lent the closure to.
//
// A non-throwing loan can fail: the Go func can panic, and the value it answers
// can be one this package cannot build. Neither can be reported to Swift, which
// has no Go error to receive and no frame a Go panic may unwind through. Both
// are contained: the closure answers the shape's zero value, the loan is
// failed, and every later invocation answers zero without running the func. The
// lender reads [Loan.Err] after the Swift call returns. Containment is the rule
// for this package.
//
// A throwing loan delivers normal Go errors returned by the lent func directly
// to Swift via the swifterror register (x21) without poisoning [Loan.Err].
// Panics are still contained, recorded on [Loan.Err], and reported to Swift as
// a thrown error.
type Loan struct {
	token uintptr

	mu  sync.Mutex
	err error
}

// A loanBody is one lent func together with the answer it owes Swift when it
// cannot run: call writes the result into the Frame, zero writes the shape's
// zero value there, and consume releases/destroys any consumed argument once
// on every exit path.
type loanBody struct {
	loan    *Loan
	call    func(*Frame) error
	zero    func(*Frame)
	consume func(*Frame)
	throws  bool
}

// A loanEntry is one entry of the loan registry. Return drops body, so the
// lent func and everything it captured become collectable, and keeps zero,
// consume, and throws because an invocation of a returned loan still owes
// Swift cleanup and either the shape's zero value or a thrown ErrRevoked.
//
// The entry itself outlives the loan. That is the price of always being able
// to answer: an entry and its zero closure, tens of bytes, for every loan the
// process ever makes. Nothing reclaims them, because reclaiming a token is
// what would let a returned loan's context word reach a later loan's func.
type loanEntry struct {
	body    *loanBody // nil once the loan is returned
	zero    func(*Frame)
	consume func(*Frame)
	throws  bool
}

var valueLoans struct {
	sync.Mutex
	next uintptr
	m    map[uintptr]*loanEntry
}

// lend registers body and answers the loan that names it. The token is a
// counter rather than an address, so the context word Swift receives is never
// a Go pointer, and it is never reused: a token names one loan for the life
// of the process.
func lend(body *loanBody) *Loan {
	initValueTrampoline()
	valueLoans.Lock()
	defer valueLoans.Unlock()
	if valueLoans.m == nil {
		valueLoans.m = make(map[uintptr]*loanEntry)
	}
	// Token 0 is never handed out: it is what an uninitialised context
	// register would carry, and a lookup of it must find nothing.
	valueLoans.next++
	l := &Loan{token: valueLoans.next}
	body.loan = l
	valueLoans.m[l.token] = &loanEntry{
		body:    body,
		zero:    body.zero,
		consume: body.consume,
		throws:  body.throws,
	}
	return l
}

// lookupValue snapshots the registry entry for token under valueLoans.Mutex so
// invokeValue never races with Loan.Return clearing e.body.
func lookupValue(token uintptr) (body *loanBody, zero, consume func(*Frame), throws, found bool) {
	valueLoans.Lock()
	defer valueLoans.Unlock()
	e := valueLoans.m[token]
	if e == nil {
		return nil, nil, nil, false, false
	}
	return e.body, e.zero, e.consume, e.throws, true
}

// Function is the first word of the thick closure value: the invocation
// function pointer.
func (l *Loan) Function() uintptr { return valueTrampolineAddr }

// Context is the second word: the context the invocation function receives in
// x20.
func (l *Loan) Context() uintptr { return l.token }

// Return ends the loan. Invoking it afterwards answers the shape's zero value
// and is counted by [Revoked].
func (l *Loan) Return() {
	valueLoans.Lock()
	defer valueLoans.Unlock()
	if e := valueLoans.m[l.token]; e != nil {
		// The zero closure stays: an invocation of a returned loan
		// still owes Swift the shape's zero value, and only it knows
		// what that is and where it goes.
		e.body = nil
	}
}

// Err reports the first failure the loan contained, or nil. It is the only
// channel a lent func has for an error: Swift receives the zero value.
func (l *Loan) Err() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.err
}

// fail records the first failure. Later ones are dropped: the first is the
// one that happened before the answers became meaningless.
func (l *Loan) fail(err error) {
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
		b.zero(f)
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
			b.zero(f)
		}
	}()
	_ = b.call(f)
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

// invokeValue is the one Go callback every value-shaped or throwing loan is
// invoked through. It takes the address of the register block the trampoline
// built, which addresses Swift's stack and is never a Go pointer.
func invokeValue(block uintptr) uintptr {
	f := (*Frame)(unsafe.Add(nil, block))
	body, zero, consume, throws, found := lookupValue(f.Ctx)
	if !found {
		// A token that was never issued. There is no shape to ask for
		// a zero value, so answer zero words and, for an indirect
		// result, nothing: the caller is already outside the contract
		// and Revoked is the report.
		revoked.Add(1)
		f.X = [8]uintptr{}
		f.F = [8]uint64{}
		return 0
	}
	if body == nil {
		// A returned loan. The func does not run, but the shape's zero
		// value (or thrown ErrRevoked for throwing loans) is still owed.
		revoked.Add(1)
		inArgs := *f
		if consume != nil {
			runLoanHook(nil, consume, &inArgs)
		}
		f.X = [8]uintptr{}
		f.F = [8]uint64{}
		if throws {
			f.Err = newSwiftError(ErrRevoked)
		} else if zero != nil {
			zero(f)
		}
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
// contained like a panic and reported by [Loan.Err].
func LendOpaqueFunc(size int, fn func(arg []byte) []byte) *Loan {
	return lend(&loanBody{
		call: func(f *Frame) error {
			in := make([]byte, size)
			copy(in, unsafe.Slice((*byte)(unsafe.Add(nil, f.X[0])), size))
			out := fn(in)
			if len(out) != size {
				panic(fmt.Sprintf("lent closure answered %d bytes, want %d", len(out), size))
			}
			copy(unsafe.Slice((*byte)(unsafe.Add(nil, f.Ret)), size), out)
			return nil
		},
		zero: func(f *Frame) {
			clear(unsafe.Slice((*byte)(unsafe.Add(nil, f.Ret)), size))
		},
	})
}

// LendStringFunc lends fn as a nonescaping closure of Swift type
// (String) -> String.
//
// Measured on darwin/arm64: the argument's two words arrive in x0 and x1 at
// +0, so the closure borrows them and must not release them, and the result's
// two words leave in x0 and x1 at +1, so the closure owes Swift a reference
// which Swift releases. [swiftstring.FromUTF8] produces exactly that.
//
// A Go string this package cannot convert, and text it cannot read out of the
// Swift argument, are failures: the closure answers the empty String and
// [Loan.Err] reports.
func LendStringFunc(fn func(string) string) *Loan {
	return lend(&loanBody{
		call: func(f *Frame) error {
			in := swiftstring.String{CountAndFlags: uint64(f.X[0]), Object: f.X[1]}
			s, err := in.GoString()
			if err != nil {
				panic("read the Swift String argument: " + err.Error())
			}
			// in is borrowed at +0. It is not released here.
			out, err := swiftstring.FromUTF8(fn(s))
			if err != nil {
				panic("build the Swift String result: " + err.Error())
			}
			f.X[0] = uintptr(out.CountAndFlags)
			f.X[1] = out.Object
			return nil
		},
		zero: func(f *Frame) {
			empty, err := swiftstring.FromUTF8("")
			if err != nil {
				// The empty String is inline and cannot fail.
				panic("swiftclosure: the empty String is unbuildable: " + err.Error())
			}
			f.X[0] = uintptr(empty.CountAndFlags)
			f.X[1] = empty.Object
		},
	})
}

// LendIntArrayFunc lends fn as a nonescaping closure of Swift type
// ([Int]) -> [Int].
//
// Measured on darwin/arm64: an Array is one word, the argument arrives in x0
// at +0 and the result leaves in x0 at +1. The elements are copied in and out,
// so fn holds no Swift storage after it returns.
func LendIntArrayFunc(fn func([]int) []int) *Loan {
	b, berr := swiftarray.NewBuilder("Si")
	body := &loanBody{
		call: func(f *Frame) error {
			if berr != nil {
				panic("Array<Int> builder: " + berr.Error())
			}
			in, err := readIntArray(b, f.X[0])
			if err != nil {
				panic("read the Swift Array argument: " + err.Error())
			}
			out := fn(in)
			v, err := b.Build(len(out), func(elements unsafe.Pointer) {
				dst := unsafe.Slice((*int)(elements), len(out))
				copy(dst, out)
			})
			if err != nil {
				panic("build the Swift Array result: " + err.Error())
			}
			f.X[0] = v.Word()
			return nil
		},
	}
	body.zero = func(f *Frame) {
		if berr != nil {
			// Without a builder there is no empty Array to answer
			// with. Answering a null word is not an Array either,
			// so the loan cannot be given this shape at all.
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
	return lend(body)
}

// readIntArray copies the elements of the Array<Int> named by word. The array
// is borrowed: nothing here retains or releases it.
func readIntArray(b *swiftarray.Builder, word uintptr) ([]int, error) {
	if word == 0 {
		return nil, errors.New("null array word")
	}
	v := b.Wrap(word)
	n, err := v.Count()
	if err != nil {
		return nil, err
	}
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
