//go:build !darwin

package fixture

import "errors"

// LiveBlocks is measured through the macOS malloc zone statistics and has no
// equivalent on this platform.
func LiveBlocks() (int, error) {
	return 0, errors.New("malloc zone statistics are measured only on darwin")
}
