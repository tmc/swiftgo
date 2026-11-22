//go:build darwin && arm64

package swiftclosure

import (
	"sync"
	"sync/atomic"

	"github.com/ebitengine/purego"
)

// IntFunc is a Go func(int) int lent to Swift as a nonescaping closure of
// Swift type (Int) -> Int.
//
// The zero value is not usable; call [LendIntFunc]. Call [IntFunc.Return]
// after the Swift call completes to release the lent func. Invoking a returned
// loan returns 0 and increments [Revoked]. Its methods are safe for concurrent
// use.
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

// Revoked reports how many times a returned nonescaping loan ([IntFunc] or
// [Loan]) was invoked after [IntFunc.Return] or [Loan.Return].
func Revoked() uint64 { return revoked.Load() }

// Loans reports the total number of live nonescaping loans ([IntFunc] and
// [Loan]) that have not yet been returned.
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
// Call [IntFunc.Return] when the Swift call finishes. A nil fn returns an
// inactive handle that is not counted by [Loans] and returns 0 when invoked.
func LendIntFunc(fn func(int) int) *IntFunc {
	initTrampoline()
	if fn == nil {
		return &IntFunc{}
	}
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

// Function returns the invocation function pointer (word 0 of the thick
// closure). It returns 0 on a nil receiver.
func (c *IntFunc) Function() uintptr {
	if c == nil {
		return 0
	}
	return intFuncTrampolineAddr
}

// Context returns the integer context token passed in x20 (word 1 of the thick
// closure). It returns 0 on a nil receiver.
func (c *IntFunc) Context() uintptr {
	if c == nil {
		return 0
	}
	return c.token
}

// Return ends the loan and drops the lent Go func. It is idempotent and safe
// to call on a nil receiver; invoking the closure afterwards returns 0 and
// increments [Revoked].
func (c *IntFunc) Return() {
	if c == nil || c.token == 0 {
		return
	}
	intFuncLoans.Lock()
	defer intFuncLoans.Unlock()
	delete(intFuncLoans.m, c.token)
}

// intFuncTrampolinePC returns the raw ABI0 address of intFuncTrampoline.
func intFuncTrampolinePC() uintptr

var (
	intFuncOnce           sync.Once
	intFuncCallback       uintptr
	intFuncTrampolineAddr uintptr
)

func initTrampoline() {
	intFuncOnce.Do(func() {
		intFuncCallback = purego.NewCallback(invokeIntFunc)
		intFuncTrampolineAddr = intFuncTrampolinePC()
	})
}

// invokeIntFunc runs the lent Go func. It must not panic: it returns into a
// Swift frame, which no Go recovery can unwind.
func invokeIntFunc(token uintptr, arg int64) (result int64) {
	intFuncLoans.Lock()
	fn := intFuncLoans.m[token]
	intFuncLoans.Unlock()
	if fn == nil {
		revoked.Add(1)
		return 0
	}
	defer func() {
		if recover() != nil {
			result = 0
		}
	}()
	return int64(fn(int(arg)))
}
