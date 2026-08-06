//go:build linux

package swiftruntime

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Open loads libswiftCore from a Swift installation. It tries the swift
// compiler's own library directory first, then the conventional install path.
func Open() (*Runtime, error) {
	for _, path := range searchPaths("libswiftCore.so") {
		if _, err := os.Stat(path); err == nil {
			return openLibrary(path)
		}
	}
	return nil, fmt.Errorf("find libswiftCore.so")
}

// OpenPath loads libswiftCore from an explicit shared library path.
func OpenPath(path string) (*Runtime, error) {
	return openLibrary(path)
}

// OpenDemangler loads libswiftDemangle from a Swift installation. An empty
// toolchain searches PATH; otherwise toolchain names a swift executable.
func OpenDemangler(toolchain string) (*Demangler, error) {
	if toolchain != "" {
		path := filepath.Clean(filepath.Join(filepath.Dir(toolchain), "..", "lib", "libswiftDemangle.so"))
		return openDemangleLibrary(path)
	}
	for _, path := range searchPaths("libswiftDemangle.so") {
		if _, err := os.Stat(path); err == nil {
			return openDemangleLibrary(path)
		}
	}
	return nil, fmt.Errorf("find libswiftDemangle.so")
}

// OpenDemanglerPath loads libswiftDemangle from an explicit shared library path.
func OpenDemanglerPath(path string) (*Demangler, error) {
	return openDemangleLibrary(path)
}

// searchPaths lists the candidate locations of a Swift runtime library, most
// specific first.
func searchPaths(name string) []string {
	var paths []string
	if swift, err := exec.LookPath("swift"); err == nil {
		if resolved, err := filepath.EvalSymlinks(swift); err == nil {
			swift = resolved
		}
		dir := filepath.Dir(swift)
		paths = append(paths,
			filepath.Clean(filepath.Join(dir, "..", "lib", "swift", "linux", name)),
			filepath.Clean(filepath.Join(dir, "..", "lib", name)),
		)
	}
	paths = append(paths, filepath.Join("/usr/lib/swift/linux", name))
	return trimEmpty(paths)
}

func trimEmpty(paths []string) []string {
	out := paths[:0]
	for _, p := range paths {
		if strings.TrimSpace(p) != "" {
			out = append(out, p)
		}
	}
	return out
}
