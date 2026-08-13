//go:build darwin && arm64

package swiftui

import "github.com/ebitengine/purego"

var (
	libSystem       uintptr
	pthreadMainNpFn func() int32
)

func initMainThread() {
	if pthreadMainNpFn != nil {
		return
	}
	if libSystem == 0 {
		var err error
		libSystem, err = purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			panic(err)
		}
	}
	purego.RegisterLibFunc(&pthreadMainNpFn, libSystem, "pthread_main_np")
}

func mainThread() bool {
	initMainThread()
	return pthreadMainNpFn() != 0
}
