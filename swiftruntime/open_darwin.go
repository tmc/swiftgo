//go:build darwin

package swiftruntime

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

// corePath is the OS runtime's install name. On current macOS no such file
// exists on disk: dyld resolves the path out of the shared cache.
const corePath = "/usr/lib/swift/libswiftCore.dylib"

// Open loads the operating system's Swift runtime. This is the runtime already
// mapped into any process linking Swift, so its conformance records are the
// ones the system frameworks registered.
func Open() (*Runtime, error) {
	return openLibrary(corePath)
}

// OpenPath loads libswiftCore from an explicit dylib path, such as a
// toolchain's own copy.
func OpenPath(path string) (*Runtime, error) {
	return openLibrary(path)
}

// OpenDemangler loads libswiftDemangle from a toolchain. An empty toolchain
// selects xcrun's default. The dylib path is derived from xcrun's swift path,
// so it cannot silently select another Xcode installation.
func OpenDemangler(toolchain string) (*Demangler, error) {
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
	return openDemangleLibrary(path)
}

// OpenDemanglerPath loads libswiftDemangle from an explicit dylib path.
func OpenDemanglerPath(path string) (*Demangler, error) {
	return openDemangleLibrary(path)
}
