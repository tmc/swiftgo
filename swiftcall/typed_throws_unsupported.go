//go:build !(darwin && arm64)

package swiftcall

import "fmt"

var errUnsupportedArm64 = fmt.Errorf("%w: requires darwin/arm64", ErrUnsupportedPlatform)

// InvokeTypedError invokes a Swift 6 typed-throwing symbol (throws(E)) on
// darwin/arm64. On other platforms it fails closed with an error wrapping
// [ErrUnsupportedPlatform].
func InvokeTypedError(fn, self, resultPtr, errorPtr uintptr, args []Arg) (Result, error) {
	return Result{}, errUnsupportedArm64
}

// ExecuteTypedError validates p and performs a typed-throwing call on
// darwin/arm64. On other platforms it fails closed with an error wrapping
// [ErrUnsupportedPlatform].
func (p Plan) ExecuteTypedError(fn, self, resultPtr, errorPtr uintptr, args []Arg, hidden ...uintptr) (Result, error) {
	return Result{}, errUnsupportedArm64
}
