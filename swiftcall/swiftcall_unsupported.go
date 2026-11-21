//go:build !(darwin && (arm64 || amd64))

package swiftcall

// Targets outside the measured Darwin carriers deliberately refuse to build.
var _ = int("swiftcall requires darwin/arm64 or darwin/amd64")
