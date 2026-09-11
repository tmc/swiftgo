//go:build darwin && arm64

package swiftuiprobe

import "github.com/ebitengine/purego"

var (
	confLibSystem uintptr
	confCallocFn  func(count, size uintptr) uintptr
)

func confMalloc(n uintptr) uintptr {
	if confLibSystem == 0 {
		var err error
		confLibSystem, err = purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			panic(err)
		}
		purego.RegisterLibFunc(&confCallocFn, confLibSystem, "calloc")
	}
	return confCallocFn(1, n)
}
