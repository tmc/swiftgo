package swiftcall

import "errors"

// CoroutineBufferSize is the byte size of the opaque scratch buffer passed in
// x0 to every Swift yield_once coroutine (_read / _modify) begin function on
// darwin/arm64.
//
// Measured with swiftc 6.3 on darwin/arm64: every vr/vM/ir/iM begin function
// receives ptr noalias dereferenceable(32) in x0 and returns the resume
// continuation funclet in x0. When a coroutine's frame exceeds 32 bytes, Swift
// allocates a heap frame with swift_coroFrameAlloc and stores its address in
// this buffer, freeing it when the resume funclet runs.
const CoroutineBufferSize = 32

var (
	// ErrCoroutineFinished is returned when Resume or Abort is called on a
	// coroutine that has already been resumed or aborted (or on a nil or
	// zero-value Coroutine).
	ErrCoroutineFinished = errors.New("swiftcall: coroutine already resumed or aborted")

	// ErrCoroutineNilResume is returned when a yield_once coroutine begin
	// call returns a nil continuation pointer in x0.
	ErrCoroutineNilResume = errors.New("swiftcall: coroutine begin returned nil resume function")
)
