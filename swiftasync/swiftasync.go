package swiftasync

import (
	"errors"
	"fmt"
)

// MaxArgs is the maximum number of integer or pointer argument registers
// supported for an async call (x0 through x7). An indirect result consumes x0,
// leaving at most MaxArgs-1 declared arguments.
const MaxArgs = 8

// ErrNilContext reports that a nil context.Context was passed to a call.
var ErrNilContext = errors.New("swiftasync: nil context")

// ErrClosed reports that a call was attempted on a Runtime after Shutdown or Close.
var ErrClosed = errors.New("swiftasync: runtime is closed")

// ResultKind describes how an async Swift callee delivers its return value.
type ResultKind uint8

const (
	// ResultVoid is an async callee returning Void.
	ResultVoid ResultKind = iota
	// ResultWord is a single integer or pointer word delivered in x0 on resume.
	ResultWord
	// ResultIndirect is a value written into a caller-owned buffer whose
	// address travels in x0 ahead of every declared argument.
	ResultIndirect
)

// String returns the human-readable name of k.
func (k ResultKind) String() string {
	switch k {
	case ResultVoid:
		return "void"
	case ResultWord:
		return "word"
	case ResultIndirect:
		return "indirect"
	default:
		return fmt.Sprintf("ResultKind(%d)", k)
	}
}

// A Function is a decoded Swift async function pointer (a direct Tu symbol or
// an actor dispatch thunk TjTu symbol): the entry point to branch to and the
// task-allocator frame size the caller must allocate for it.
type Function struct {
	Entry       uintptr
	ContextSize uint32
}

// A Plan describes the measured ABI shape of a Swift async entry point.
type Plan struct {
	// Symbol names the callee for diagnostics and error wrapping.
	Symbol string
	// Args is the number of declared integer or pointer arguments (excluding
	// any indirect result buffer in x0 and any receiver in x20).
	Args int
	// Result describes how the callee delivers its return value.
	Result ResultKind
	// Throws reports whether the callee is declared throws. On darwin/arm64,
	// a throwing async callee returns its +1 error box in x20 on resume; a
	// non-throwing callee never writes x20.
	Throws bool
	// Self reports whether the callee expects a borrowed object receiver in x20
	// at entry (a final class instance method or an actor method reached
	// through its TjTu dispatch thunk).
	Self bool
}

// Validate reports whether p describes a supported async call shape.
func (p Plan) Validate() error {
	if p.Args < 0 || p.Args > MaxArgs {
		return fmt.Errorf("swiftasync: plan %s takes %d arguments; at most %d integer registers are supported", p.Symbol, p.Args, MaxArgs)
	}
	switch p.Result {
	case ResultVoid, ResultWord:
		return nil
	case ResultIndirect:
		if p.Args+1 > MaxArgs {
			return fmt.Errorf("swiftasync: plan %s takes %d arguments plus an indirect result (%d registers); at most %d are supported", p.Symbol, p.Args, p.Args+1, MaxArgs)
		}
		return nil
	default:
		return fmt.Errorf("swiftasync: plan %s has unsupported result kind %v", p.Symbol, p.Result)
	}
}

// Stats reports process-wide async call registry diagnostics.
type Stats struct {
	Live              int
	DoubleCompletions uint64
	OrphanCompletions uint64
}
