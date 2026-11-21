//go:build !(darwin && (arm64 || amd64))

package swiftstring

import "errors"

// The large and bridged String paths call into the Swift standard library
// through swiftcall, which exists only on Darwin. Everywhere else the
// inline form is all this package can do, and it says so rather than guessing.

var errUnsupported = errors.New("large or bridged string: swiftgo calls the Swift stdlib only on darwin/arm64 or darwin/amd64")

func largeFromUTF8(string) (String, error) { return String{}, errUnsupported }

func largeGoString(String) (string, error) { return "", errUnsupported }

func largeRelease(String) error { return errUnsupported }
