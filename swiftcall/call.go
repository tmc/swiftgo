package swiftcall

// SwiftSelf is the value passed in the x20 register: a pointer to the
// receiver for instance methods, or the type metadata for static methods.
type SwiftSelf uintptr

// SwiftError holds the x21 register value after a throwing call. A non-zero
// value is a Swift error object owned by the caller.
type SwiftError uintptr
