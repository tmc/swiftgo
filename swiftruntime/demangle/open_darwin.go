//go:build darwin

package demangle

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

// Open loads libswiftDemangle from a toolchain. An empty toolchain selects
// xcrun's default. The dylib path is derived from xcrun's swift path, so it
// cannot silently select another Xcode installation.
func Open(toolchain string) (*Demangler, error) {
	args := []string{"--find", "swift"}
	if toolchain != "" {
		args = []string{"--toolchain", toolchain, "--find", "swift"}
	}
	out, err := exec.Command("xcrun", args...).Output()
	if err != nil {
		return nil, fmt.Errorf("find swift with xcrun: %w", err)
	}
	swift := strings.TrimSpace(string(out))
	path := filepath.Clean(filepath.Join(filepath.Dir(swift), "..", "lib", "libswiftDemangle.dylib"))
	return openLibrary(path)
}

// OpenPath loads libswiftDemangle from an explicit dylib path without running
// xcrun or any subprocess.
func OpenPath(path string) (*Demangler, error) {
	return openLibrary(path)
}
