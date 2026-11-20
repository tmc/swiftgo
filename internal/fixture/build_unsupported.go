//go:build !darwin

package fixture

import "errors"

// Module is the Swift module name the fixture is compiled under.
const Module = "swiftfixture"

var errBuildUnsupported = errors.New("fixture: Swift fixture compilation requires darwin")

// Build reports that Swift fixture compilation requires darwin.
func Build(extra ...string) (string, error) {
	return "", errBuildUnsupported
}

// BuildAs reports that Swift fixture compilation requires darwin.
func BuildAs(module, src string, extra ...string) (string, error) {
	return "", errBuildUnsupported
}

// Source reports that the embedded Darwin Swift fixture is unavailable on this platform.
func Source() (string, error) {
	return "", errBuildUnsupported
}
