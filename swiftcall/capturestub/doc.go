// Package capturestub is a test instrument for observing register and stack
// argument placement produced by [github.com/tmc/swiftgo/swiftcall.Plan.Execute]
// and [github.com/tmc/swiftgo/swiftcall.Invoke] on darwin/arm64.
//
// Do not import this package from production code. Its exported functions
// expose raw assembly entry points and read process-global buffers intended
// solely for ABI verification tests. No non-test code in the swiftgo module
// imports this package.
//
// The stubs record registers at entry and return caller-configured sentinel
// values; they do not execute Swift code and do not model retain/release or
// value ownership.
//
// # Platforms
//
// The test stubs are built only on darwin/arm64. On other platforms this
// package compiles as an empty package.
package capturestub
