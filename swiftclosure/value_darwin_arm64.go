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

// A frame is the register block valueTrampoline builds on the Swift stack
// before it calls into Go. The offsets are fixed by
// trampoline_value_darwin_arm64.s: x0 through x7, then x8, then x20.
//
// The trampoline reloads x0 through x7 from this block on the way out, so a
// closure answers by writing its result words into X. An indirect result is
// written through Ret instead, which is the address x8 arrived with.
type frame struct {
	X   [8]uintptr
	Ret uintptr
	Ctx uintptr
}

// A Loan is a Go func lent to Swift as a nonescaping closure whose argument
// and result are value shapes rather than scalars.
//
// The zero value is not usable; call one of the Lend functions. A loan is
// valid until [Loan.Return], which the lender owes on every path out of the
// call it lent the closure to.
//
// A loan can fail: the Go func can panic, and the value it answers can be one
// this package cannot build. Neither can be reported to Swift, which has no
// Go error to receive and no frame a Go panic may unwind through. Both are
// contained: the closure answers the shape's zero value, the loan is failed,
// and every later invocation answers zero without running the func. The
// lender reads [Loan.Err] after the Swift call returns. Containment is the
// rule for this package; see docs/specs/c1b-value-closure-2026-08-15.md.
type Loan struct {
	token uintptr

	mu  sync.Mutex
	err error
}

// A loanBody is one lent func together with the answer it owes Swift when it
// cannot run: call writes the result into the frame, and zero writes the
// shape's zero value there.
type loanBody struct {
	loan *Loan
	call func(*frame)
	zero func(*frame)
}

// A loanEntry is one entry of the loan registry. Return drops body, so the
// lent func and everything it captured become collectable, and keeps zero,
// because an invocation of a returned loan still owes Swift the shape's zero
// value -- including through an indirect result address, which the frame
// alone does not describe.
//
// The entry itself outlives the loan. That is the price of always being able
// to answer: an entry and its zero closure, tens of bytes, for every loan the
// process ever makes. Nothing reclaims them, because reclaiming a token is
// what would let a returned loan's context word reach a later loan's func.
type loanEntry struct {
	body *loanBody // nil once the loan is returned
	zero func(*frame)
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
	valueLoans.m[l.token] = &loanEntry{body: body, zero: body.zero}
	return l
}

// valueEntry answers the entry a context word names, or nil for a token that
// was never issued.
func valueEntry(token uintptr) *loanEntry {
	valueLoans.Lock()
	defer valueLoans.Unlock()
	return valueLoans.m[token]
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
func (b *loanBody) run(f *frame) {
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
	b.call(f)
}

// invokeValue is the one Go callback every value-shaped loan is invoked
// through. It takes the address of the register block the trampoline built,
// which addresses Swift's stack and is never a Go pointer.
func invokeValue(block uintptr) uintptr {
	f := (*frame)(unsafe.Add(nil, block))
	e := valueEntry(f.Ctx)
	if e == nil {
		// A token that was never issued. There is no shape to ask for
		// a zero value, so answer zero words and, for an indirect
		// result, nothing: the caller is already outside the contract
		// and Revoked is the report.
		revoked.Add(1)
		f.X = [8]uintptr{}
		return 0
	}
	if e.body == nil {
		// A returned loan. The func does not run, but the shape's zero
		// value is still owed -- an indirect result buffer left
		// untouched is whatever the last call left on Swift's stack.
		revoked.Add(1)
		f.X = [8]uintptr{}
		e.zero(f)
		return 0
	}
	e.body.run(f)
	return 0
}

// valueTrampoline is the invocation function Swift calls for every
// value-shaped loan. See the assembly.
func valueTrampoline()

var (
	valueOnce           sync.Once
	valueCallback       uintptr
	valueTrampolineAddr uintptr
)

func initValueTrampoline() {
	valueOnce.Do(func() {
		valueCallback = purego.NewCallback(invokeValue)
		fn := valueTrampoline
		valueTrampolineAddr = **(**uintptr)(unsafe.Pointer(&fn))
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
		call: func(f *frame) {
			in := make([]byte, size)
			copy(in, unsafe.Slice((*byte)(unsafe.Add(nil, f.X[0])), size))
			out := fn(in)
			if len(out) != size {
				panic(fmt.Sprintf("lent closure answered %d bytes, want %d", len(out), size))
			}
			copy(unsafe.Slice((*byte)(unsafe.Add(nil, f.Ret)), size), out)
		},
		zero: func(f *frame) {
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
		call: func(f *frame) {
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
		},
		zero: func(f *frame) {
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
		call: func(f *frame) {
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
		},
	}
	body.zero = func(f *frame) {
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
