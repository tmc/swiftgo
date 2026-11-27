package swiftbind

import (
	"errors"
	"fmt"
)

// Sentinel errors returned (wrapped with context) by Binder operations.
var (
	// ErrNotFound reports that no exported Swift symbol matched the requested name or signature.
	ErrNotFound = errors.New("swiftbind: symbol not found")

	// ErrAmbiguous reports that multiple exported Swift symbols matched the
	// requested name or signature (see also [swiftgo.ErrAmbiguousSymbol] for
	// [swiftgo.Library.Resolve]).
	ErrAmbiguous = errors.New("swiftbind: ambiguous symbol")

	// ErrUnsupportedSignature reports that a Swift or Go signature lies outside
	// swiftbind's provably sound ABI subset (for example, <=32-byte structs or
	// enums, generics, inout parameters, Swift.String, closures, tuples, typed
	// throws, or async functions).
	ErrUnsupportedSignature = errors.New("swiftbind: unsupported signature")

	// ErrInvalidTarget reports that fnPtr is not a non-nil pointer to a func variable.
	ErrInvalidTarget = errors.New("swiftbind: target must be a non-nil pointer to a func")

	// ErrNilPointer reports that nil was passed for a non-optional Swift pointer
	// parameter (UnsafeRawPointer, UnsafeMutableRawPointer, or OpaquePointer),
	// or a nil [*swiftgo.Value] was passed for a class or indirect-nominal
	// parameter or class receiver.
	ErrNilPointer = errors.New("swiftbind: nil pointer for non-optional Swift pointer parameter")
)

// SymbolKind classifies an exported Swift symbol discovered in an image.
type SymbolKind uint8

const (
	SymbolOther                SymbolKind = iota
	SymbolFunc                            // direct synchronous function (...F)
	SymbolAsyncFunc                       // async function pointer (...Tu)
	SymbolTypeMetadataAccessor            // nominal type metadata accessor (...Ma)
	SymbolProtocolDescriptor              // protocol descriptor (...Mp)
	SymbolWitnessTable                    // protocol conformance witness table (...WP)
)

// String returns the human-readable name of k.
func (k SymbolKind) String() string {
	switch k {
	case SymbolOther:
		return "other"
	case SymbolFunc:
		return "func"
	case SymbolAsyncFunc:
		return "async-func"
	case SymbolTypeMetadataAccessor:
		return "type-metadata-accessor"
	case SymbolProtocolDescriptor:
		return "protocol-descriptor"
	case SymbolWitnessTable:
		return "witness-table"
	default:
		return fmt.Sprintf("SymbolKind(%d)", k)
	}
}

// Symbol describes one exported Swift symbol in a loaded image.
type Symbol struct {
	Mangled   string
	Demangled string
	Module    string
	Name      string // e.g. "MyModule.add(_:_:)" or "MyModule.Point"
	Kind      SymbolKind
	Address   uintptr
}
