//go:build !darwin && !linux

package dl

import "errors"

const (
	RTLD_LAZY    = 0x1
	RTLD_NOW     = 0x2
	RTLD_LOCAL   = 0x4
	RTLD_GLOBAL  = 0x8
	RTLD_DEFAULT = 0
)

var errUnsupported = errors.New("dl: dynamic loading requires darwin")

func Dlopen(path string, flags int) (uintptr, error) {
	return 0, errUnsupported
}

func Dlsym(handle uintptr, name string) (uintptr, error) {
	return 0, errUnsupported
}

func Dlclose(handle uintptr) error {
	return errUnsupported
}
