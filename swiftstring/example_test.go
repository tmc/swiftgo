package swiftstring_test

import (
	"bytes"
	"fmt"
	"log"

	"github.com/tmc/swiftgo/swiftstring"
)

func Example() {
	s, err := swiftstring.FromUTF8("hello, swift")
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		if err := s.Release(); err != nil {
			log.Fatal(err)
		}
	}()

	var buf bytes.Buffer
	if _, err := s.WriteTo(&buf); err != nil {
		log.Fatal(err)
	}
	fmt.Println(s.String(), "|", buf.String())
	// Output:
	// hello, swift | hello, swift
}
