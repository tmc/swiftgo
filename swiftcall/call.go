package swiftcall

// SwiftError holds the x21 register value after a throwing call. A non-zero
// value is a Swift error object owned by the caller.
type SwiftError uintptr
