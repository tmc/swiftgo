package swiftobjc_test

import (
	"fmt"
	"log"

	"github.com/tmc/swiftgo/swiftobjc"
)

func ExampleSelectorName() {
	sel1, err := swiftobjc.SelectorName("ping", []string{""})
	if err != nil {
		log.Fatal(err)
	}
	sel2, err := swiftobjc.SelectorName("add", []string{"to", "by"})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(sel1)
	fmt.Println(sel2)
	// Output:
	// ping:
	// addTo:by:
}

func ExampleSwiftClassName() {
	fmt.Println(swiftobjc.SwiftClassName("MyApp", "Counter"))
	fmt.Println(swiftobjc.ObjCProtocolName("MyApp", "Delegate"))
	// Output:
	// _TtC5MyApp7Counter
	// _TtP5MyApp8Delegate_
}

func ExampleMethod_Encoding() {
	m := swiftobjc.Method{
		Selector: "addTo:by:",
		Args:     2,
		Result:   true,
	}
	enc, err := m.Encoding()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(enc)
	// Output:
	// q32@0:8q16q24
}
