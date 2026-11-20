package swiftruntime

import "fmt"

// SwiftError describes a Swift error thrown across an ABI boundary (for example
// in x21 on a synchronous throwing call or x20 on an async throwing call).
//
// On darwin/arm64, [ExtractError] inspects the live error box without consuming
// the caller's +1 ownership to populate TypeName, Domain, Code, Description,
// and any underlying NSError chain returned by [SwiftError.Unwrap]. Callers
// still release the box once with [Runtime.ErrorRelease] after calling
// ExtractError; Ptr is recorded for diagnostics only and must not be
// dereferenced after release.
type SwiftError struct {
	Ptr         uintptr
	TypeName    string
	Domain      string
	Code        int
	Description string

	underlying error
}

// Error formats the thrown Swift error using its type name, domain, code, and
// localized description when available, falling back to its raw pointer address.
func (e *SwiftError) Error() string {
	if e == nil {
		return "<nil>"
	}
	switch {
	case e.TypeName != "" && e.Description != "":
		return fmt.Sprintf("%s: %s", e.TypeName, e.Description)
	case e.Domain != "" && e.Description != "":
		return fmt.Sprintf("%s (%d): %s", e.Domain, e.Code, e.Description)
	case e.Description != "":
		return e.Description
	case e.TypeName != "" && e.Domain != "":
		return fmt.Sprintf("%s (%s %d)", e.TypeName, e.Domain, e.Code)
	case e.TypeName != "":
		return e.TypeName
	case e.Domain != "":
		return fmt.Sprintf("%s (%d)", e.Domain, e.Code)
	default:
		return fmt.Sprintf("swift error at %#x", e.Ptr)
	}
}

// Unwrap returns the underlying error (such as an NSError's NSUnderlyingErrorKey
// cause), or nil if none is present.
func (e *SwiftError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.underlying
}

// ExtractError inspects a non-zero Swift error pointer (such as x21 from a
// throwing call) and returns a [*SwiftError], or nil if errPtr is zero.
//
// ExtractError does not consume the caller's +1 reference to errPtr; callers
// remain responsible for releasing errPtr with [Runtime.ErrorRelease].
func ExtractError(errPtr uintptr) error {
	if errPtr == 0 {
		return nil
	}
	se := &SwiftError{Ptr: errPtr}
	populateSwiftError(se)
	return se
}
