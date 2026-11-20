//go:build darwin

package swiftruntime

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
