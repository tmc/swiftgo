//go:build !(darwin && (arm64 || amd64))

package swiftcall

// Call invokes a Swift symbol with self placed in x20 and x21 zeroed.
// On platforms other than darwin/arm64 and darwin/amd64, it fails closed with
// [ErrUnsupportedPlatform].
func Call(fn, self uintptr, args *[maxArguments]uintptr, arguments int) (r1, r2, r3, swiftErr uintptr, err error) {
	return 0, 0, 0, 0, ErrUnsupportedPlatform
}

// CallIndirect invokes a Swift symbol with self in x20, resultPtr in x8, and
// x21 zeroed. On platforms other than darwin/arm64 and darwin/amd64, it fails
// closed with [ErrUnsupportedPlatform].
func CallIndirect(fn, self, resultPtr uintptr, args *[maxArguments]uintptr, arguments int) (r1, r2, r3, swiftErr uintptr, err error) {
	return 0, 0, 0, 0, ErrUnsupportedPlatform
}

// Invoke invokes a Swift symbol with self in x20, resultPtr in x8, and x21
// zeroed. On platforms other than darwin/arm64 and darwin/amd64, it fails
// closed with [ErrUnsupportedPlatform].
func Invoke(fn, self, resultPtr uintptr, args []Arg) (Result, error) {
	return Result{}, ErrUnsupportedPlatform
}

// Execute validates p and performs the synchronous call it describes. On
// platforms other than darwin/arm64 and darwin/amd64, it fails closed with
// [ErrUnsupportedPlatform].
func (p Plan) Execute(fn, self, resultPtr uintptr, args []Arg, hidden ...uintptr) (Result, error) {
	return Result{}, ErrUnsupportedPlatform
}
