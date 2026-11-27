package swiftcall

import "errors"

// ErrUnavailable reports that the running macOS host is older than the minimum
// OS version required by an operation or library.
var ErrUnavailable = errors.New("swiftcall: host macOS version is below required minimum")
