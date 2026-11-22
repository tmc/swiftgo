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

// ErrStreamClosed reports that Next was called on a Stream after Close.
var ErrStreamClosed = errors.New("swiftasync: stream is closed")

// TypedErrorKind describes how a Swift 6 typed-throws async callee
// (async throws(ConcreteError)) delivers its concrete error value on resume.
//
// Unlike untyped async throws (which returns a +1 SwiftError box pointer in
// x20), a typed-throws async callee resumes with x20 = 1 as an error flag and
// delivers the concrete error value either directly in x0..x3 / d0..d3
// ([TypedErrorDirect], when both result and error lower directly) or
// indirectly into a caller-allocated trailing buffer argument in the next
// integer register ([TypedErrorIndirect], used for resilient errors, large
// errors, or whenever the normal result is indirect).
type TypedErrorKind uint8

const (
	// TypedErrorNone indicates the callee does not use Swift 6 typed throws.
	TypedErrorNone TypedErrorKind = iota
	// TypedErrorDirect indicates a typed-throws callee that delivers its
	// concrete error directly in x0..x3 and/or d0..d3 with x20 = 1.
	TypedErrorDirect
	// TypedErrorIndirect indicates a typed-throws callee that takes a
	// caller-allocated error buffer in the trailing integer register and
	// initializes it when resuming with x20 = 1.
	TypedErrorIndirect
)

// String returns the human-readable name of k.
func (k TypedErrorKind) String() string {
	switch k {
	case TypedErrorNone:
		return "none"
	case TypedErrorDirect:
		return "direct"
	case TypedErrorIndirect:
		return "indirect"
	default:
		return fmt.Sprintf("TypedErrorKind(%d)", k)
	}
}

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

// Function is a decoded Swift async function pointer (a direct Tu symbol or
// an actor dispatch thunk TjTu symbol): the entry point to branch to and the
// task-allocator frame size the caller must allocate for it.
type Function struct {
	Entry       uintptr
	ContextSize uint32
}

// Plan describes the ABI shape of a Swift async entry point.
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
	// Throws reports whether the callee is declared with untyped throws
	// (any Error). On darwin/arm64, an untyped throwing async callee returns
	// its +1 error box in x20 on resume; a non-throwing callee never writes
	// x20. Mutually exclusive with TypedError.
	Throws bool
	// TypedError reports whether the callee is declared with Swift 6 typed
	// throws (async throws(ConcreteError)) and how the concrete error value
	// travels on resume. Mutually exclusive with Throws.
	TypedError TypedErrorKind
	// Self reports whether the callee expects a borrowed object receiver in x20
	// at entry (a final class instance method or an actor method reached
	// through its TjTu dispatch thunk). The runtime retains self across the
	// call and releases it after completion. Mutually exclusive with ValueSelf.
	Self bool
	// ValueSelf reports whether the callee expects a caller-pinned value
	// pointer in x20 at entry (such as a mutating struct method or an
	// AsyncIteratorProtocol.next witness). Unlike Self, the runtime does not
	// call swift_retain or swift_release on the pointer; the caller must keep
	// the storage pinned until the call completes. Mutually exclusive with Self.
	ValueSelf bool
}

// Validate reports whether p describes a supported async call shape.
func (p Plan) Validate() error {
	if p.Self && p.ValueSelf {
		return fmt.Errorf("swiftasync: plan %s cannot set both Self and ValueSelf", p.Symbol)
	}
	if p.Throws && p.TypedError != TypedErrorNone {
		return fmt.Errorf("swiftasync: plan %s cannot set both Throws and TypedError (%v)", p.Symbol, p.TypedError)
	}
	if p.Args < 0 || p.Args > MaxArgs {
		return fmt.Errorf("swiftasync: plan %s takes %d arguments; at most %d integer registers are supported", p.Symbol, p.Args, MaxArgs)
	}
	if p.FloatArgs < 0 || p.FloatArgs > MaxFloatArgs {
		return fmt.Errorf("swiftasync: plan %s takes %d float arguments; at most %d float registers are supported", p.Symbol, p.FloatArgs, MaxFloatArgs)
	}
	intRegs := p.Args
	switch p.Result {
	case ResultVoid, ResultWord, ResultString:
		if p.ResultWords != 0 || p.ResultFloats != 0 {
			return fmt.Errorf("swiftasync: plan %s with %v must not set ResultWords or ResultFloats", p.Symbol, p.Result)
		}
	case ResultIndirect:
		if p.ResultWords != 0 || p.ResultFloats != 0 {
			return fmt.Errorf("swiftasync: plan %s with %v must not set ResultWords or ResultFloats", p.Symbol, p.Result)
		}
		intRegs++
		if intRegs > MaxArgs {
			return fmt.Errorf("swiftasync: plan %s takes %d arguments plus an indirect result (%d registers); at most %d are supported", p.Symbol, p.Args, intRegs, MaxArgs)
		}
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
	default:
		return fmt.Errorf("swiftasync: plan %s has unsupported result kind %v", p.Symbol, p.Result)
	}
	switch p.TypedError {
	case TypedErrorNone:
		return nil
	case TypedErrorDirect:
		if p.Result == ResultIndirect {
			return fmt.Errorf("swiftasync: plan %s combines ResultIndirect with TypedErrorDirect; Swift 6 swifttailcc lowers typed throws with indirect results to TypedErrorIndirect", p.Symbol)
		}
		return nil
	case TypedErrorIndirect:
		intRegs++
		if intRegs > MaxArgs {
			return fmt.Errorf("swiftasync: plan %s needs %d integer registers including trailing indirect typed error buffer; at most %d are supported", p.Symbol, intRegs, MaxArgs)
		}
		return nil
	default:
		return fmt.Errorf("swiftasync: plan %s has unsupported typed error kind %v", p.Symbol, p.TypedError)
	}
}

// Result holds the direct register values delivered by a Swift async callee
// on resume. Only the first Plan.ResultWords entries of Words and the first
// Plan.ResultFloats entries of Floats are populated.
type Result struct {
	Words  [MaxResultWords]uintptr
	Floats [MaxResultFloats]float64
}

// Error describes a Swift error thrown by an untyped async throws callee.
//
// The underlying Swift error box has already been released once with
// swift_errorRelease before Error is returned; Ptr is recorded for diagnostics
// only and must not be dereferenced. Error wraps
// [*github.com/tmc/swiftgo/swiftruntime.SwiftError] so [errors.As] matches
// both [*Error] and [*github.com/tmc/swiftgo/swiftruntime.SwiftError].
type Error struct {
	Symbol      string
	TypeName    string
	Description string
	Ptr         uintptr

	wrapped error
}

// Error formats the thrown Swift error with its symbol, type name, and description.
func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}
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

// Unwrap returns the underlying Swift runtime error
// (*github.com/tmc/swiftgo/swiftruntime.SwiftError on darwin/arm64).
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.wrapped
}

// TypedError describes a concrete Swift error thrown by a Swift 6
// async throws(ConcreteError) callee.
//
// For [TypedErrorDirect], Indirect is false and Direct holds the raw x0..x3
// and d0..d3 registers delivered on resume; callers receiving owned references
// or Strings in Direct assume ownership and must release them appropriately.
// For [TypedErrorIndirect], Indirect is true and the initialized error value
// is accessible via [TypedError.ManagedValue] on darwin/arm64; callers must
// call [TypedError.Destroy] (or Destroy on the returned ManagedValue) once.
type TypedError struct {
	Symbol   string
	TypeName string
	Direct   Result
	Indirect bool

	value   any
	destroy func() error
}

// Error formats the typed error with its symbol and concrete type name when known.
func (e *TypedError) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.TypeName != "" {
		return fmt.Sprintf("swiftasync: %s: typed error %s", e.Symbol, e.TypeName)
	}
	if e.Indirect {
		return fmt.Sprintf("swiftasync: %s: indirect typed error", e.Symbol)
	}
	return fmt.Sprintf("swiftasync: %s: direct typed error (x0=%#x)", e.Symbol, e.Direct.Words[0])
}

// Destroy runs the value witness destroy on an indirect typed error value and
// unpins its buffer. It is idempotent and a no-op for direct typed errors.
func (e *TypedError) Destroy() error {
	if e == nil || e.destroy == nil {
		return nil
	}
	return e.destroy()
}

// Stats reports process-wide async call registry diagnostics.
type Stats struct {
	Live              int
	DoubleCompletions uint64
	OrphanCompletions uint64
}
