//go:build !(darwin && arm64)

package swiftasync

import (
	"context"
	"errors"
)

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

// Runtime is unavailable on platforms other than darwin/arm64.
type Runtime struct{}

// Open reports that Swift async interop requires darwin/arm64.
func Open() (*Runtime, error) { return nil, errUnsupported }

// Lookup reports that Swift async interop requires darwin/arm64.
func (r *Runtime) Lookup(afpSymbol string) (Function, error) { return Function{}, errUnsupported }

// Active reports zero on unsupported platforms.
func (r *Runtime) Active() int { return 0 }

// Shutdown returns nil on unsupported platforms.
func (r *Runtime) Shutdown(ctx context.Context) error { return nil }

// Close returns nil on unsupported platforms.
func (r *Runtime) Close() error { return nil }

// CallWord reports that Swift async interop requires darwin/arm64.
func (r *Runtime) CallWord(ctx context.Context, p Plan, fn Function, self uintptr, args ...uintptr) (uintptr, error) {
	return 0, errUnsupported
}

// CallVoid reports that Swift async interop requires darwin/arm64.
func (r *Runtime) CallVoid(ctx context.Context, p Plan, fn Function, self uintptr, args ...uintptr) error {
	return errUnsupported
}

// CallString reports that Swift async interop requires darwin/arm64.
func (r *Runtime) CallString(ctx context.Context, p Plan, fn Function, self uintptr, args ...uintptr) (string, error) {
	return "", errUnsupported
}

// CallDirect reports that Swift async interop requires darwin/arm64.
func (r *Runtime) CallDirect(ctx context.Context, p Plan, fn Function, self uintptr, intArgs []uintptr, floatArgs []float64) (Result, error) {
	return Result{}, errUnsupported
}
