//go:build darwin && arm64

package swiftuiprobe

import "github.com/ebitengine/purego"

var (
	t33LibSystem uintptr
	t33CallocFn  func(count, size uintptr) uintptr
)

func t33Malloc(n uintptr) uintptr {
	if t33LibSystem == 0 {
		var err error
		t33LibSystem, err = purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			panic(err)
		}
		purego.RegisterLibFunc(&t33CallocFn, t33LibSystem, "calloc")
	}
	return t33CallocFn(1, n)
}
