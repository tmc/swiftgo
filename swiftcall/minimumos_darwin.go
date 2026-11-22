//go:build darwin

package swiftcall

import (
	"fmt"
	"strconv"
	"strings"
	"syscall"
)

// HostMacOS reports the running host's macOS product version (for example,
// "15.4" or "26.0.1") by querying the kern.osproductversion sysctl without
// spawning a subprocess.
//
// Note: under SYSTEM_VERSION_COMPAT=1 with binaries linked against older SDKs,
// kern.osproductversion may report a compatibility-shimmed version rather than
// the true host OS version.
func HostMacOS() (string, error) {
	v, err := syscall.Sysctl("kern.osproductversion")
	if err != nil {
		return "", fmt.Errorf("swiftcall: read kern.osproductversion: %w", err)
	}
	return v, nil
}

// RequireMacOS returns an error if the running macOS host version (from
// [HostMacOS]) is older than minimum, or if minimum is empty or malformed.
//
// Version strings accept one to three dot-separated non-negative decimal
// components (missing trailing components default to zero, so "15" equals
// "15.0.0").
func RequireMacOS(minimum string) error {
	host, err := HostMacOS()
	if err != nil {
		return err
	}
	return requireMacOSAgainst(minimum, host)
}

// requireMacOSAgainst is RequireMacOS with the host supplied, so the
// comparison can be measured on both sides of the boundary without waiting for
// a machine running the other version.
func requireMacOSAgainst(minimum, host string) error {
	if strings.TrimSpace(minimum) == "" {
		return fmt.Errorf("swiftcall: package records no minimum macOS, so the host cannot be checked against it")
	}
	want, err := parseMacOSVersion(minimum)
	if err != nil {
		return fmt.Errorf("swiftcall: minimum macOS %q: %w", minimum, err)
	}
	got, err := parseMacOSVersion(host)
	if err != nil {
		return fmt.Errorf("swiftcall: host macOS %q: %w", host, err)
	}
	if compareMacOSVersion(got, want) < 0 {
		return fmt.Errorf("swiftcall: this package was generated for macOS %s and the host is macOS %s", minimum, host)
	}
	return nil
}

// parseMacOSVersion reads a dotted version into its components. A missing
// component is zero: "26" and "26.0.0" are one version, which is how both the
// deployment target and kern.osproductversion spell the same release.
func parseMacOSVersion(v string) ([3]int, error) {
	var out [3]int
	fields := strings.Split(strings.TrimSpace(v), ".")
	if len(fields) > 3 {
		return out, fmt.Errorf("has %d components, want at most 3", len(fields))
	}
	for i, f := range fields {
		n, err := strconv.Atoi(f)
		if err != nil || n < 0 {
			return out, fmt.Errorf("component %d is %q, which is not a version number", i+1, f)
		}
		out[i] = n
	}
	return out, nil
}

// compareMacOSVersion orders two parsed versions.
func compareMacOSVersion(a, b [3]int) int {
	for i := range a {
		switch {
		case a[i] < b[i]:
			return -1
		case a[i] > b[i]:
			return 1
		}
	}
	return 0
}
