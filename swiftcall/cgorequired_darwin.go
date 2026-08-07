//go:build !cgo && darwin

package swiftcall

import _ "unsafe" // for go:linkname

// The guard lives in swiftcall, not in internal/dl, because swiftcall is where
// the requirement is: every Swift call reaches runtime.cgocall through do, and
// swiftcall is on the path of every package that calls into Swift. internal/dl
// happens to be where the cgo dependency is spelled today (a bare import "C"),
// but that is an implementation detail of one loader; a build that never dlopens
// anything still cannot call Swift.
//
// The check keys on runtime.iscgo rather than on any cgo-internal symbol because
// runtime.iscgo is the contract runtime.cgocall itself tests: if it is false,
// cgocall throws "cgocall unavailable" at the first Swift call, far from the
// build setting that caused it. Linking the same variable here moves that
// failure to package init, where the message can name the fix.

//go:linkname isCgo runtime.iscgo
var isCgo bool

func init() {
	if !isCgo {
		panic("swiftgo: built with CGO_ENABLED=0; rebuild with CGO_ENABLED=1 " +
			"because every Swift call goes through runtime.cgocall, which the " +
			"runtime disables without cgo")
	}
}
