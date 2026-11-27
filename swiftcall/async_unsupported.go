//go:build !(darwin && arm64)

package swiftcall

// ReadAsyncFunction decodes a Swift async function pointer on darwin/arm64.
// On other platforms it fails closed with an error wrapping
// [ErrUnsupportedPlatform].
func ReadAsyncFunction(afp uintptr) (AsyncFunction, error) {
	return AsyncFunction{}, errUnsupportedArm64
}

// AsyncCall represents a single Swift async task started by [AsyncPlan.Start]
// or [AsyncPlan.StartWith] on darwin/arm64. On other platforms its operations
// fail closed.
type AsyncCall struct{}

// AsyncCallsLive reports zero on platforms other than darwin/arm64.
func AsyncCallsLive() int { return 0 }

// AsyncDoubleCompletions reports zero on platforms other than darwin/arm64.
func AsyncDoubleCompletions() uint64 { return 0 }

// AsyncOrphanCompletions reports zero on platforms other than darwin/arm64.
func AsyncOrphanCompletions() uint64 { return 0 }

// Start creates a Swift task for fn on darwin/arm64. On other platforms it
// fails closed with an error wrapping [ErrUnsupportedPlatform].
func (p AsyncPlan) Start(rt *AsyncRuntime, fn AsyncFunction, args []uintptr) (*AsyncCall, error) {
	return nil, errUnsupportedArm64
}

// StartWith creates a Swift task for fn on darwin/arm64. On other platforms it
// fails closed with an error wrapping [ErrUnsupportedPlatform].
func (p AsyncPlan) StartWith(rt *AsyncRuntime, fn AsyncFunction, self, result uintptr, args []uintptr) (*AsyncCall, error) {
	return nil, errUnsupportedArm64
}

// Enqueue schedules the task on darwin/arm64. On other platforms it fails
// closed with an error wrapping [ErrUnsupportedPlatform].
func (c *AsyncCall) Enqueue() error { return errUnsupportedArm64 }

// Cancel marks the task cancelled on darwin/arm64. On other platforms it fails
// closed with an error wrapping [ErrUnsupportedPlatform].
func (c *AsyncCall) Cancel() error { return errUnsupportedArm64 }

// Done returns nil on platforms other than darwin/arm64.
func (c *AsyncCall) Done() <-chan struct{} { return nil }

// Wait returns the zero [AsyncOutcome] on platforms other than darwin/arm64.
func (c *AsyncCall) Wait() AsyncOutcome { return AsyncOutcome{} }

// Outcome returns the zero [AsyncOutcome] on platforms other than darwin/arm64.
func (c *AsyncCall) Outcome() AsyncOutcome { return AsyncOutcome{} }

// Release is a no-op on platforms other than darwin/arm64.
func (c *AsyncCall) Release() {}
