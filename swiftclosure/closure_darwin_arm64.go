//go:build darwin && arm64

package swiftclosure

import (
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
)

// An IntFunc is a Go func(int) int lent to Swift as a nonescaping closure of
// Swift type (Int) -> Int.
//
// The zero value is not usable; call [LendIntFunc]. A loan is valid until
// [IntFunc.Return], which the lender owes on every path out of the call it
// lent the closure to. Invoking a returned loan is not a crash: it is
// counted by [Revoked] and answers zero.
type IntFunc struct {
	token uintptr
}

// intFuncLoans holds the live loans. The key is a counter rather than an
// address so that the context word Swift receives is never a Go pointer.
var intFuncLoans struct {
	sync.Mutex
	next uintptr
	m    map[uintptr]func(int) int
}

// revoked counts invocations of a loan that was already returned.
var revoked atomic.Uint64

// Revoked reports how many times a returned loan has been invoked. It is
// zero in a correct program: a nonescaping callee cannot call the closure
// after it returns, so a non-zero count means a callee escaped one.
func Revoked() uint64 { return revoked.Load() }

// Loans is how many loans are live, of every shape. A lender that returns
// what it lends leaves this where it found it.
func Loans() int {
	intFuncLoans.Lock()
	n := len(intFuncLoans.m)
	intFuncLoans.Unlock()
	valueLoans.Lock()
	// A returned loan keeps its entry -- see loanEntry -- so the live ones
	// are those that still have a body.
	for _, e := range valueLoans.m {
		if e.body != nil {
			n++
		}
	}
	valueLoans.Unlock()
	return n
}

// LendIntFunc lends fn to Swift as a nonescaping (Int) -> Int closure.
func LendIntFunc(fn func(int) int) *IntFunc {
	initTrampoline()
	intFuncLoans.Lock()
	defer intFuncLoans.Unlock()
	if intFuncLoans.m == nil {
		intFuncLoans.m = make(map[uintptr]func(int) int)
	}
	intFuncLoans.next++
	token := intFuncLoans.next
	intFuncLoans.m[token] = fn
	return &IntFunc{token: token}
}

// Function is the first word of the thick closure value: the invocation
// function pointer.
func (c *IntFunc) Function() uintptr { return intFuncTrampolineAddr }

// Context is the second word: the context the invocation function receives
// in x20.
func (c *IntFunc) Context() uintptr { return c.token }

// Return ends the loan. Invoking the closure afterwards answers zero and is
// counted by [Revoked].
func (c *IntFunc) Return() {
	intFuncLoans.Lock()
	defer intFuncLoans.Unlock()
	delete(intFuncLoans.m, c.token)
}

// intFuncTrampoline is the invocation function Swift calls. It moves the
// context out of x20 and into the first argument register; see the assembly.
func intFuncTrampoline()

var (
	intFuncOnce           sync.Once
	intFuncCallback       uintptr
	intFuncTrampolineAddr uintptr
)

func initTrampoline() {
	intFuncOnce.Do(func() {
		intFuncCallback = purego.NewCallback(invokeIntFunc)
		fn := intFuncTrampoline
		intFuncTrampolineAddr = **(**uintptr)(unsafe.Pointer(&fn))
	})
}

// invokeIntFunc runs the lent Go func. It must not panic: it returns into a
// Swift frame, which no Go recovery can unwind.
func invokeIntFunc(token uintptr, arg int64) int64 {
	intFuncLoans.Lock()
	fn := intFuncLoans.m[token]
	intFuncLoans.Unlock()
	if fn == nil {
		revoked.Add(1)
		return 0
	}
	return int64(fn(int(arg)))
}
