//go:build linux

package dl

import (
	"errors"
)

const (
	RTLD_LAZY    = 0x1
	RTLD_NOW     = 0x2
	RTLD_LOCAL   = 0x4
	RTLD_GLOBAL  = 0x100
	RTLD_DEFAULT = 0
)

func Dlopen(path string, flags int) (uintptr, error) {
	return 0, errors.New("not implemented on linux yet")
}

func Dlsym(handle uintptr, name string) (uintptr, error) {
	return 0, errors.New("not implemented on linux yet")
}

func Dlclose(handle uintptr) error {
	return errors.New("not implemented on linux yet")
}
