// Package capturestub is a TEST INSTRUMENT, not consumer assembly.
//
// WARNING: do not import this package from application code. It exists only so
// that tests can observe swiftcall's register placement; its exported functions
// hand out raw code addresses and read a process-global buffer, and they are
// useful for nothing else.
//
// It provides a Swift-symbol stand-in: an AArch64 routine that a test hands to
// [swiftcall.Plan.Execute] in place of a real Swift entry point, and which
// records the whole call-in register image the swiftcall trampoline produced.
// Its purpose is to let a test OBSERVE where a plan actually put each argument
// word, rather than re-reading the plan's own ArgSpec fields and calling that
// agreement.
//
// It is not part of swiftcall's calling path: swiftcall's own trampoline
// (swiftcall_darwin_arm64.s) is unchanged and does not reference anything here.
// The assembly in this package is an instrument that a test points the
// trampoline AT; it is never executed on a real call to a Swift symbol.
//
// # Reachability
//
// State the situation precisely, because the guard below is narrower than it
// may look. This is a public, non-internal package inside the shipped swiftgo
// module. It therefore ships to consumers, and any consumer that depends on
// swiftgo can import it and call it. Its ~60 lines of hand-written AArch64 are
// shipped bytes; what is true is that no shipped swiftgo code reaches them.
//
// TestNothingShippedImportsCaptureStub in this package enforces exactly that
// one property: it walks the module and fails if any non-test Go file outside
// this directory imports this path. It does not, and cannot, make the package
// unimportable or the assembly unshipped.
//
// The package is not under internal/ only because it must be importable from a
// sibling module's test (github.com/tmc/swiftgo-smarter/extract), which an
// internal/ path forbids. That deviation is what leaves the package reachable
// by consumers; the guard plus this warning are all that discourage such use.
//
// What it does not observe: this instrument records registers at entry. It says
// nothing about result ownership, retain/release balance, or cleanup, because
// the stub is not the callee and no Swift code runs.
package capturestub
