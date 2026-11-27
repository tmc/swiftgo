//go:build !(darwin && arm64)

package swiftcall

import "unsafe"

// CoroutinesLive reports zero on platforms other than darwin/arm64.
func CoroutinesLive() int { return 0 }

// Coroutine represents a suspended Swift yield_once coroutine (_read or
// _modify) on darwin/arm64. On other platforms its operations fail closed.
type Coroutine struct{}

// Yielded returns 0 on platforms other than darwin/arm64.
func (c *Coroutine) Yielded() uintptr { return 0 }

// YieldedPointer returns nil on platforms other than darwin/arm64.
func (c *Coroutine) YieldedPointer() unsafe.Pointer { return nil }

// Result returns the zero [Result] on platforms other than darwin/arm64.
func (c *Coroutine) Result() Result { return Result{} }

// ResumeFunc returns 0 on platforms other than darwin/arm64.
func (c *Coroutine) ResumeFunc() uintptr { return 0 }

// Active returns false on platforms other than darwin/arm64.
func (c *Coroutine) Active() bool { return false }

// Resume returns [ErrCoroutineFinished] on platforms other than darwin/arm64.
func (c *Coroutine) Resume() error { return ErrCoroutineFinished }

// Abort returns [ErrCoroutineFinished] on platforms other than darwin/arm64.
func (c *Coroutine) Abort() error { return ErrCoroutineFinished }

// BeginCoroutine starts a Swift yield_once coroutine on darwin/arm64. On other
// platforms it fails closed with an error wrapping [ErrUnsupportedPlatform].
func BeginCoroutine(fn, self uintptr, args []Arg) (*Coroutine, error) {
	return nil, errUnsupportedArm64
}

// BeginCoroutine validates p and starts a Swift yield_once coroutine on
// darwin/arm64. On other platforms it fails closed with an error wrapping
// [ErrUnsupportedPlatform].
func (p Plan) BeginCoroutine(fn, self uintptr, args []Arg, hidden ...uintptr) (*Coroutine, error) {
	return nil, errUnsupportedArm64
}
