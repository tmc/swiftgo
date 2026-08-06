package swiftruntime_test

import (
	"fmt"
	"log"

	"github.com/tmc/swiftgo/swiftruntime"
)

func Example() {
	rt, err := swiftruntime.Open()
	if err != nil {
		log.Fatal(err)
	}
	defer rt.Close()

	t, err := rt.TypeByMangledName("SaySSG") // Swift.Array<Swift.String>
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%s\n", t)
	// Output:
	// Swift.Array<Swift.String> (struct)
}

func ExampleType_Conforms() {
	rt, err := swiftruntime.Open()
	if err != nil {
		log.Fatal(err)
	}
	defer rt.Close()

	hashable, err := rt.ProtocolBySymbol("$sSHMp") // Swift.Hashable
	if err != nil {
		log.Fatal(err)
	}
	for _, mangled := range []string{"Si", "SS_Sit"} {
		t, err := rt.TypeByMangledName(mangled)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%s conforms to Hashable: %v\n", t.Name(), t.Conforms(hashable))
	}
	// Output:
	// Swift.Int conforms to Hashable: true
	// (Swift.String, Swift.Int) conforms to Hashable: false
}

func ExampleRuntime_Demangle() {
	rt, err := swiftruntime.Open()
	if err != nil {
		log.Fatal(err)
	}
	defer rt.Close()

	name, err := rt.Demangle("$sSS5countSivg")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(name)
	// Output:
	// Swift.String.count.getter : Swift.Int
}
