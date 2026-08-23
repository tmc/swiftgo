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

func ExampleRuntime_NewOptionalSome() {
	rt, err := swiftruntime.Open()
	if err != nil {
		log.Fatal(err)
	}
	defer rt.Close()

	intType, err := rt.TypeByMangledName("Si")
	if err != nil {
		log.Fatal(err)
	}
	payload, err := swiftruntime.NewManagedValue(intType)
	if err != nil {
		log.Fatal(err)
	}
	*(*int64)(payload.Pointer()) = 42
	payload.SetInitialized()
	defer payload.Destroy()

	optional, err := rt.NewOptionalSome(payload)
	if err != nil {
		log.Fatal(err)
	}
	defer optional.Destroy()
	tag, err := intType.SinglePayloadTag(optional.Pointer(), 1)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(tag, *(*int64)(optional.Pointer()))
	// Output:
	// 0 42
}

func ExampleRuntime_NewOptionalSomeTake() {
	rt, err := swiftruntime.Open()
	if err != nil {
		log.Fatal(err)
	}
	defer rt.Close()

	intType, err := rt.TypeByMangledName("Si")
	if err != nil {
		log.Fatal(err)
	}
	payload, err := swiftruntime.NewManagedValue(intType)
	if err != nil {
		log.Fatal(err)
	}
	*(*int64)(payload.Pointer()) = 42
	payload.SetInitialized()

	optional, err := rt.NewOptionalSomeTake(payload)
	if err != nil {
		log.Fatal(err)
	}
	defer optional.Destroy()
	fmt.Println(payload.Pointer() == nil, *(*int64)(optional.Pointer()))
	// Output:
	// true 42
}

func ExampleRuntime_NewOptionalNone() {
	rt, err := swiftruntime.Open()
	if err != nil {
		log.Fatal(err)
	}
	defer rt.Close()

	intType, err := rt.TypeByMangledName("Si")
	if err != nil {
		log.Fatal(err)
	}
	optional, err := rt.NewOptionalNone(intType)
	if err != nil {
		log.Fatal(err)
	}
	defer optional.Destroy()
	tag, err := intType.SinglePayloadTag(optional.Pointer(), 1)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(tag)
	// Output:
	// 1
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
