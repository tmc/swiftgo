package swiftcall

import "errors"

// ErrUnsupportedPlatform reports that a Swift ABI call or host OS query is
// unsupported on the current GOOS/GOARCH target.
var ErrUnsupportedPlatform = errors.New("swiftcall: unsupported platform (requires darwin/arm64 or darwin/amd64)")

// SwiftError holds the x21 register value after a throwing call. A non-zero
// value is a Swift error object owned by the caller.
type SwiftError uintptr
