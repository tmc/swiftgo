//go:build !(darwin && (arm64 || amd64))

package swiftstring

import (
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
)

// The large and bridged String paths call into the Swift standard library
// through swiftcall, which exists only on Darwin. Everywhere else the
// inline form is all this package can do, and it says so rather than guessing.

var errUnsupported = fmt.Errorf("swiftstring: large or bridged string requires darwin/arm64 or darwin/amd64: %w", swiftcall.ErrUnsupportedPlatform)

func largeFromUTF8(string) (String, error) { return String{}, errUnsupported }

func largeUTF8(String) (string, error) { return "", errUnsupported }

func largeRelease(String) error { return errUnsupported }
