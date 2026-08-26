//go:build !darwin

package swiftmainloop

// Compiling this package anywhere but darwin is a deliberate refusal. The main
// actor's executor is libdispatch's main queue on Darwin and something else
// everywhere else, and nothing here is measured off Darwin.
var _ = int("swiftmainloop requires darwin")
