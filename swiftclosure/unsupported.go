//go:build !(darwin && arm64)

package swiftclosure

// Compiling this package on any platform other than darwin/arm64 is a
// deliberate refusal: the thick-closure layout it relies on is measured for
// darwin/arm64 only. The conversion error below names the required platform
// so the build fails with a reason instead of a missing carrier symbol.
var _ = int("swiftclosure requires darwin/arm64")
