//go:build !(darwin && arm64)

package swiftasync

import (
	"context"
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

var errUnsupported = fmt.Errorf("swiftasync: Swift async interop requires darwin/arm64: %w", swiftcall.ErrUnsupportedPlatform)

// ReadFunction reports that Swift async interop is unsupported on this platform.
func ReadFunction(afp uintptr) (Function, error) {
	return Function{}, errUnsupported
}

// CallsLive reports zero on unsupported platforms.
func CallsLive() int { return 0 }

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

// New reports that Swift async interop requires darwin/arm64.
func New(rt *swiftruntime.Runtime, conc *swiftruntime.Concurrency) (*Runtime, error) {
	return nil, errUnsupported
}

// Lookup reports that Swift async interop requires darwin/arm64.
func (r *Runtime) Lookup(afpSymbol string) (Function, error) { return Function{}, errUnsupported }

// Active reports zero on unsupported platforms.
func (r *Runtime) Active() int { return 0 }

// Shutdown returns nil on unsupported platforms.
func (r *Runtime) Shutdown(ctx context.Context) error { return nil }

// Close returns nil on unsupported platforms.
func (r *Runtime) Close() error { return nil }

// ManagedValue returns nil on unsupported platforms.
func (e *TypedError) ManagedValue() *swiftruntime.ManagedValue { return nil }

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

// CallIndirect reports that Swift async interop requires darwin/arm64.
func (r *Runtime) CallIndirect(ctx context.Context, p Plan, fn Function, self uintptr, resultType swiftruntime.Type, args ...uintptr) (*swiftruntime.ManagedValue, error) {
	return nil, errUnsupported
}

// CallIndirectWithFloats reports that Swift async interop requires darwin/arm64.
func (r *Runtime) CallIndirectWithFloats(ctx context.Context, p Plan, fn Function, self uintptr, resultType swiftruntime.Type, intArgs []uintptr, floatArgs []float64) (*swiftruntime.ManagedValue, error) {
	return nil, errUnsupported
}

// CallTypedError reports that Swift async interop requires darwin/arm64.
func (r *Runtime) CallTypedError(ctx context.Context, p Plan, fn Function, self uintptr, errorType swiftruntime.Type, intArgs []uintptr, floatArgs []float64) (Result, error) {
	return Result{}, errUnsupported
}

// CallIndirectTypedError reports that Swift async interop requires darwin/arm64.
func (r *Runtime) CallIndirectTypedError(ctx context.Context, p Plan, fn Function, self uintptr, resultType, errorType swiftruntime.Type, args ...uintptr) (*swiftruntime.ManagedValue, error) {
	return nil, errUnsupported
}

// OpenAsyncIterator reports that Swift async interop requires darwin/arm64.
func (r *Runtime) OpenAsyncIterator(iter *swiftruntime.ManagedValue) (*Stream[*swiftruntime.ManagedValue], swiftruntime.Type, error) {
	return nil, swiftruntime.Type{}, errUnsupported
}

// OpenAsyncSequence reports that Swift async interop requires darwin/arm64.
func (r *Runtime) OpenAsyncSequence(seq *swiftruntime.ManagedValue) (*Stream[*swiftruntime.ManagedValue], swiftruntime.Type, error) {
	return nil, swiftruntime.Type{}, errUnsupported
}
