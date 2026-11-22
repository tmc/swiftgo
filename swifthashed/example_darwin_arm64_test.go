//go:build darwin && arm64

package swifthashed_test

import (
	"fmt"
	"log"

	"github.com/tmc/swiftgo/swifthashed"
)

func ExampleNewDictionary() {
	dict, err := swifthashed.NewDictionary(
		swifthashed.String, swifthashed.Int,
		[]any{"alpha", "beta"},
		[]any{1, 2},
	)
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		if err := dict.Close(); err != nil {
			log.Fatal(err)
		}
	}()

	fmt.Println(dict.String(), dict.Word() != 0)
	// Output:
	// [Swift.String : Swift.Int] true
}

func ExampleNewSet() {
	set, err := swifthashed.NewSet(swifthashed.Int, []any{1, 2, 2, 3})
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		if err := set.Close(); err != nil {
			log.Fatal(err)
		}
	}()

	fmt.Println(set.String(), set.Word() != 0)
	// Output:
	// Swift.Set<Swift.Int> true
}
