//go:build !darwin

package swiftgen

import "errors"

// LiveBlocks is measured through the macOS malloc zone statistics and has no
// equivalent here, so [Balance] reports it as unavailable rather than
// pretending to weigh nothing.
func LiveBlocks() (int, error) {
	return 0, errors.New("malloc zone statistics are measured only on darwin")
}
