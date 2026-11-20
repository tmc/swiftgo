//go:build linux

package swiftruntime

import (
	"fmt"
	"os"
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

// searchPaths lists the candidate locations of a Swift runtime library, most
// specific first, without importing os/exec.
func searchPaths(name string) []string {
	var paths []string
	if swift := findExecutableInPath("swift"); swift != "" {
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

func findExecutableInPath(file string) string {
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" {
			dir = "."
		}
		path := filepath.Join(dir, file)
		info, err := os.Stat(path)
		if err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return path
		}
	}
	return ""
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
