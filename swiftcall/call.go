package swiftcall

import "errors"

// ErrUnsupportedPlatform reports that a Swift ABI call or host OS query is
// unsupported on the current GOOS/GOARCH target.
var ErrUnsupportedPlatform = errors.New("swiftcall: unsupported platform (requires darwin/arm64 or darwin/amd64)")
