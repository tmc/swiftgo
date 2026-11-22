package swiftcall

import "errors"

// CoroutineBufferSize is the byte size of the opaque scratch buffer passed in
// x0 to every Swift yield_once coroutine (_read / _modify, mangled
// vr/vM/ir/iM) begin function on darwin/arm64. When a coroutine's frame
// exceeds 32 bytes, Swift allocates a heap frame via swift_coroFrameAlloc,
// stores its address in this buffer, and frees it when the continuation runs.
const CoroutineBufferSize = 32

var (
	// ErrCoroutineFinished is returned when [Coroutine.Resume] or
	// [Coroutine.Abort] is called on a nil, zero-value, or already-finished
	// [Coroutine].
	ErrCoroutineFinished = errors.New("swiftcall: coroutine already resumed or aborted")

	// ErrCoroutineNilResume is returned when a yield_once coroutine begin
	// call returns a nil continuation pointer in x0.
	ErrCoroutineNilResume = errors.New("swiftcall: coroutine begin returned nil resume function")
)
