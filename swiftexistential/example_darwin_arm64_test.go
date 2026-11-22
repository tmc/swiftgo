//go:build darwin && arm64

package swiftexistential_test

import (
	"fmt"
	"log"

	"github.com/tmc/swiftgo/swiftexistential"
	"github.com/tmc/swiftgo/swiftruntime"
)

func ExampleBuilder_Pack() {
	rt, err := swiftruntime.Open()
	if err != nil {
		log.Fatal(err)
	}
	defer rt.Close()

	hashable, err := rt.ProtocolBySymbol("$sSHMp") // Swift.Hashable
	if err != nil {
		log.Fatal(err)
	}
	builder, err := swiftexistential.NewBuilderForProtocol(rt, hashable)
	if err != nil {
		log.Fatal(err)
	}

	intType, err := rt.TypeByMangledName("Si")
	if err != nil {
		log.Fatal(err)
	}
	mv, err := swiftruntime.NewManagedValue(intType)
	if err != nil {
		log.Fatal(err)
	}
	*(*int64)(mv.Pointer()) = 42
	mv.SetInitialized()
	defer mv.Destroy()

	box, err := builder.Pack(mv, hashable)
	if err != nil {
		log.Fatal(err)
	}
	defer box.Destroy()

	boxed, err := box.Boxed()
	if err != nil {
		log.Fatal(err)
	}
	unpacked, typ, err := box.Unpack()
	if err != nil {
		log.Fatal(err)
	}
	defer unpacked.Destroy()

	fmt.Println(typ.Name(), "boxed:", boxed, "value:", *(*int64)(unpacked.Pointer()))
	// Output:
	// Swift.Int boxed: false value: 42
}
