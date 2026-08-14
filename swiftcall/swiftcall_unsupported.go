//go:build !(darwin && arm64)

package swiftcall

// Compiling this package on any platform other than darwin/arm64 is a
// deliberate refusal. swiftgo's calling convention is measured for
// darwin/arm64 only; a package that imported swiftcall anywhere else would
// otherwise fail with undefined carrier symbols at the first call site. The
// conversion error below is that refusal, and its message names the required
// platform so the build fails with a reason instead of a mystery.
var _ = int("swiftcall requires darwin/arm64")
