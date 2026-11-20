//go:build !(darwin && arm64)

package swiftasync

import "errors"

var errUnsupported = errors.New("swiftasync: Swift async interop requires darwin/arm64")

// ReadFunction reports that Swift async interop is unsupported on this platform.
func ReadFunction(afp uintptr) (Function, error) {
	return Function{}, errUnsupported
}

// LiveCalls reports zero on unsupported platforms.
func LiveCalls() int { return 0 }

// DoubleCompletions reports zero on unsupported platforms.
func DoubleCompletions() uint64 { return 0 }

// OrphanCompletions reports zero on unsupported platforms.
func OrphanCompletions() uint64 { return 0 }

// RuntimeStats reports zero counters on unsupported platforms.
func RuntimeStats() Stats { return Stats{} }
