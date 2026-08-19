//go:build darwin

package swiftcall

import (
	"fmt"
	"strconv"
	"strings"
	"syscall"
)

// HostMacOS reports the macOS product version this process is running on, as
// the host stamps it: "26.6.1".
//
// It reads kern.osproductversion through sysctl rather than running sw_vers,
// because a generated package's Open must not depend on a subprocess or on a
// PATH. The value is the running system's, not the SDK's and not the
// deployment target's: three numbers that are routinely different and are
// routinely confused for each other.
//
// [LIMIT] kern.osproductversion is not an unconditional oracle. Under
// SYSTEM_VERSION_COMPAT the value a process reads is shimmed according to the
// SDK its binary was linked against, so a program built against an old enough
// SDK can be told a different version than the one it is running on. That does
// not fire for a modern Go toolchain, which is exactly why it is written down
// here rather than discovered later: an oracle that lies only under conditions
// no test in this repository creates.
func HostMacOS() (string, error) {
	v, err := syscall.Sysctl("kern.osproductversion")
	if err != nil {
		return "", fmt.Errorf("swiftcall: read kern.osproductversion: %w", err)
	}
	return v, nil
}

// RequireMacOS reports an error when the host is older than minimum.
//
// minimum is the deployment target the package was GENERATED for -- the same
// string the manifest records as minimum_macos, and the same one availability
// was decided against at generation time. Availability decides which
// declarations are bound; it decides nothing at runtime, so a binding
// generated for macOS 26 and loaded on macOS 15 resolves its symbol (or does
// not) and calls straight through. This is the check that makes the roadmap's
// "minimum OS ... enforced before a call" true of execution and not only of
// generation.
//
// An empty minimum is an error rather than a pass. A generated package with no
// recorded target is one whose availability decisions cannot be reproduced,
// and reading "unknown" as "any host will do" is the reading that makes the
// check disappear exactly when it is needed.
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
