//go:build darwin && arm64

package swiftbind_test

import (
	"fmt"
	"log"

	"github.com/tmc/swiftgo"
	"github.com/tmc/swiftgo/swiftbind"
)

func Example() {
	lib, err := swiftgo.Open("/usr/lib/swift/libswiftCore.dylib")
	if err != nil {
		log.Fatal(err)
	}
	defer lib.Close()

	b, err := swiftbind.New(lib)
	if err != nil {
		log.Fatal(err)
	}

	intType, err := b.Type("Swift.Int")
	if err != nil {
		log.Fatal(err)
	}
	stringType, err := b.Type("Swift.String")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(intType)
	fmt.Println(stringType)
	// Output:
	// Swift.Int (struct)
	// Swift.String (struct)
}
