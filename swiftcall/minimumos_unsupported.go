//go:build !darwin

package swiftcall

import "fmt"

// HostMacOS reports the running host's macOS product version. On non-Darwin
// platforms it fails closed with an error wrapping [ErrUnsupportedPlatform].
func HostMacOS() (string, error) {
	return "", fmt.Errorf("%w: macOS version checks require darwin", ErrUnsupportedPlatform)
}

// MacOSAtLeast reports whether the running macOS host version is at least
// major.minor.0. On non-Darwin platforms it always returns false.
func MacOSAtLeast(major, minor int) bool {
	return false
}

// RequireMacOS returns an error if the running macOS host version is older than
// minimum. On non-Darwin platforms it fails closed with an error wrapping
// [ErrUnsupportedPlatform].
func RequireMacOS(minimum string) error {
	return fmt.Errorf("%w: macOS version checks require darwin", ErrUnsupportedPlatform)
}
