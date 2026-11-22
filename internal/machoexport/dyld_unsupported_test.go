//go:build !darwin

package machoexport

import (
	"errors"
	"testing"
)

func TestReadImageUnsupported(t *testing.T) {
	if _, err := ReadImage("/usr/lib/swift/libswiftCore.dylib", "_$s"); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("ReadImage error = %v, want ErrUnsupportedPlatform", err)
	}
}
