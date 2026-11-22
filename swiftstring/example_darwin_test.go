//go:build darwin && (arm64 || amd64)

package swiftstring_test

import (
	"fmt"
	"log"

	"github.com/tmc/swiftgo/swiftstring"
)

func ExampleFromUTF8() {
	// Strings longer than 15 UTF-8 bytes allocate Swift heap storage at +1
	// and must be released with String.Release.
	s, err := swiftstring.FromUTF8("heap-backed Swift.String value")
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		if err := s.Release(); err != nil {
			log.Fatal(err)
		}
	}()

	got, err := s.GoString()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(got)
	// Output:
	// heap-backed Swift.String value
}
