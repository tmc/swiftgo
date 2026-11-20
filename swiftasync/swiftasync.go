package swiftasync

import (
	"errors"
	"fmt"
)

const (
	// MaxArgs is the maximum number of integer or pointer argument registers
	// supported for an async call (x0 through x7). An indirect result consumes x0,
	// leaving at most MaxArgs-1 declared integer arguments.
	MaxArgs = 8

	// MaxFloatArgs is the maximum number of floating-point argument registers
	// supported for an async call (d0 through d7).
	MaxFloatArgs = 8

	// MaxResultWords is the maximum number of integer or pointer return words
	// captured from a direct async return (x0 through x3).
	MaxResultWords = 4

	// MaxResultFloats is the maximum number of floating-point return words
	// captured from a direct async return (d0 through d3).
	MaxResultFloats = 4
)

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
	// address travels in x0 ahead of every declared integer argument.
	ResultIndirect
	// ResultString is a Swift.String returned directly in x0 and x1 at +1.
	ResultString
	// ResultDirect is a multi-register direct return delivering Plan.ResultWords
	// integer words in x0..x3 and/or Plan.ResultFloats floating-point words in d0..d3.
	ResultDirect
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
	case ResultString:
		return "string"
	case ResultDirect:
		return "direct"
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
	// FloatArgs is the number of declared floating-point arguments in d0..d7.
	FloatArgs int
	// Result describes how the callee delivers its return value.
	Result ResultKind
	// ResultWords is the number of integer/pointer return words (0..4) for ResultDirect.
	ResultWords int
	// ResultFloats is the number of floating-point return words (0..4) for ResultDirect.
	ResultFloats int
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
	if p.FloatArgs < 0 || p.FloatArgs > MaxFloatArgs {
		return fmt.Errorf("swiftasync: plan %s takes %d float arguments; at most %d float registers are supported", p.Symbol, p.FloatArgs, MaxFloatArgs)
	}
	switch p.Result {
	case ResultVoid, ResultWord, ResultString:
		if p.ResultWords != 0 || p.ResultFloats != 0 {
			return fmt.Errorf("swiftasync: plan %s with %v must not set ResultWords or ResultFloats", p.Symbol, p.Result)
		}
		return nil
	case ResultIndirect:
		if p.ResultWords != 0 || p.ResultFloats != 0 {
			return fmt.Errorf("swiftasync: plan %s with %v must not set ResultWords or ResultFloats", p.Symbol, p.Result)
		}
		if p.Args+1 > MaxArgs {
			return fmt.Errorf("swiftasync: plan %s takes %d arguments plus an indirect result (%d registers); at most %d are supported", p.Symbol, p.Args, p.Args+1, MaxArgs)
		}
		return nil
	case ResultDirect:
		if p.ResultWords < 0 || p.ResultWords > MaxResultWords {
			return fmt.Errorf("swiftasync: plan %s returns %d words; at most %d are supported", p.Symbol, p.ResultWords, MaxResultWords)
		}
		if p.ResultFloats < 0 || p.ResultFloats > MaxResultFloats {
			return fmt.Errorf("swiftasync: plan %s returns %d floats; at most %d are supported", p.Symbol, p.ResultFloats, MaxResultFloats)
		}
		if p.ResultWords == 0 && p.ResultFloats == 0 {
			return fmt.Errorf("swiftasync: plan %s with ResultDirect must declare at least one result word or float", p.Symbol)
		}
		return nil
	default:
		return fmt.Errorf("swiftasync: plan %s has unsupported result kind %v", p.Symbol, p.Result)
	}
}

// Result holds the direct register values delivered by a Swift async callee
// on resume. Only the first Plan.ResultWords entries of Words and the first
// Plan.ResultFloats entries of Floats are populated.
type Result struct {
	Words  [MaxResultWords]uintptr
	Floats [MaxResultFloats]float64
}

// Error describes a Swift error thrown by an async throws callee.
//
// The underlying Swift error box has already been released once with
// swift_errorRelease before Error is returned; Ptr is recorded for diagnostics
// only and must not be dereferenced. Error wraps [*swiftruntime.SwiftError] so
// errors.As matches both *swiftasync.Error and *swiftruntime.SwiftError.
type Error struct {
	Symbol      string
	TypeName    string
	Description string
	Ptr         uintptr

	wrapped error
}

// Error formats the thrown Swift error with its symbol, type name, and description.
func (e *Error) Error() string {
	switch {
	case e.TypeName != "" && e.Description != "":
		return fmt.Sprintf("swiftasync: %s: %s: %s", e.Symbol, e.TypeName, e.Description)
	case e.TypeName != "":
		return fmt.Sprintf("swiftasync: %s: %s", e.Symbol, e.TypeName)
	case e.Description != "":
		return fmt.Sprintf("swiftasync: %s: %s", e.Symbol, e.Description)
	default:
		return fmt.Sprintf("swiftasync: %s: swift error at %#x", e.Symbol, e.Ptr)
	}
}

// Unwrap returns the underlying Swift runtime error (*swiftruntime.SwiftError on darwin/arm64).
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.wrapped
}

// Stats reports process-wide async call registry diagnostics.
type Stats struct {
	Live              int
	DoubleCompletions uint64
	OrphanCompletions uint64
}
