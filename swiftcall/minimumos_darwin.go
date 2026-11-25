//go:build darwin

package swiftcall

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

// ErrUnavailable reports that the running macOS host is older than the minimum
// OS version required by an operation or library.
var ErrUnavailable = errors.New("swiftcall: host macOS version is below required minimum")

var (
	hostMacOSOnce   sync.Once
	hostMacOSRaw    string
	hostMacOSParsed [3]int
	hostMacOSErr    error
)

func loadHostMacOS() (string, [3]int, error) {
	hostMacOSOnce.Do(func() {
		v, err := syscall.Sysctl("kern.osproductversion")
		if err != nil {
			hostMacOSErr = fmt.Errorf("swiftcall: read kern.osproductversion: %w", err)
			return
		}
		parsed, perr := parseMacOSVersion(v)
		if perr != nil {
			hostMacOSErr = fmt.Errorf("swiftcall: host macOS %q: %w", v, perr)
			return
		}
		hostMacOSRaw = v
		hostMacOSParsed = parsed
	})
	return hostMacOSRaw, hostMacOSParsed, hostMacOSErr
}

// HostMacOS reports the running host's macOS product version (for example,
// "15.4" or "26.0.1") by querying the kern.osproductversion sysctl once
// (cached via sync.Once) without spawning a subprocess.
//
// Note: under SYSTEM_VERSION_COMPAT=1 with binaries linked against older SDKs,
// kern.osproductversion may report a compatibility-shimmed version rather than
// the true host OS version.
func HostMacOS() (string, error) {
	v, _, err := loadHostMacOS()
	return v, err
}

// MacOSAtLeast reports whether the running macOS host version (cached via
// sync.Once from kern.osproductversion) is at least major.minor.0. It returns
// false if the host version cannot be queried.
func MacOSAtLeast(major, minor int) bool {
	if major < 0 || minor < 0 {
		return false
	}
	_, got, err := loadHostMacOS()
	if err != nil {
		return false
	}
	return compareMacOSVersion(got, [3]int{major, minor, 0}) >= 0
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
		return fmt.Errorf("%w: this package was generated for macOS %s and the host is macOS %s", ErrUnavailable, minimum, host)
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
