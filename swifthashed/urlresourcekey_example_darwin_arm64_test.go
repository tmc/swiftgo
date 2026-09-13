//go:build darwin && arm64

package swifthashed_test

import (
	"fmt"

	"github.com/tmc/swiftgo/swifthashed"
)

func ExampleNewURLResourceKeySet() {
	keys, err := swifthashed.NewURLResourceKeySet([]string{"NSURLIsDirectoryKey"})
	if err != nil {
		fmt.Println(err)
		return
	}
	defer keys.Close()
	fmt.Println(keys.String())
	// Output: Swift.Set<Foundation.URLResourceKey>
}
