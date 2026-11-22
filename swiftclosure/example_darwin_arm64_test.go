//go:build darwin && arm64

package swiftclosure_test

import (
	"fmt"
	"log"

	"github.com/tmc/swiftgo/swiftclosure"
)

func ExampleLendEscapingIntFunc() {
	c, err := swiftclosure.LendEscapingIntFunc(func() int { return 42 })
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(c.Function() != 0, c.Context() != 0, c.Destroyed())

	// Closing revokes the closure and releases this package's context reference.
	// With no Swift callee holding a copy, the context is destroyed immediately.
	c.Close()
	fmt.Println(c.Context() == 0, c.Destroyed())
	// Output:
	// true true false
	// true true
}
