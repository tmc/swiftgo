//go:build linux

package demangle

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// Open loads libswiftDemangle from a Swift installation. An empty toolchain
// searches PATH; otherwise toolchain names a swift executable.
func Open(toolchain string) (*Demangler, error) {
	if toolchain != "" {
		path := filepath.Clean(filepath.Join(filepath.Dir(toolchain), "..", "lib", "libswiftDemangle.so"))
		return openLibrary(path)
	}
	var paths []string
	if swift, err := exec.LookPath("swift"); err == nil {
		if resolved, err := filepath.EvalSymlinks(swift); err == nil {
			swift = resolved
		}
		dir := filepath.Dir(swift)
		paths = append(paths,
			filepath.Clean(filepath.Join(dir, "..", "lib", "swift", "linux", "libswiftDemangle.so")),
			filepath.Clean(filepath.Join(dir, "..", "lib", "libswiftDemangle.so")),
		)
	}
	paths = append(paths, "/usr/lib/swift/linux/libswiftDemangle.so")
	for _, path := range paths {
		if _, err := os.Stat(path); err == nil {
			return openLibrary(path)
		}
	}
	return nil, fmt.Errorf("find libswiftDemangle.so")
}

// OpenPath loads libswiftDemangle from an explicit shared library path.
func OpenPath(path string) (*Demangler, error) {
	return openLibrary(path)
}
