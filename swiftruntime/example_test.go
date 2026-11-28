//go:build darwin && arm64

package swiftruntime_test

import (
	"errors"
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

func ExampleRuntime_OptionalType() {
	rt, err := swiftruntime.Open()
	if err != nil {
		log.Fatal(err)
	}
	defer rt.Close()

	boolType, err := rt.TypeByMangledName("Sb")
	if err != nil {
		log.Fatal(err)
	}
	optBool, err := rt.OptionalType(boolType)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(optBool.Name(), optBool.Layout().Size)
	// Output:
	// Swift.Optional<Swift.Bool> 1
}

func ExampleRuntime_InstantiateGeneric() {
	rt, err := swiftruntime.Open()
	if err != nil {
		log.Fatal(err)
	}
	defer rt.Close()

	arrayAccessor, err := rt.Symbol("$sSaMa")
	if err != nil {
		log.Fatal(err)
	}
	intType, err := rt.TypeByMangledName("Si")
	if err != nil {
		log.Fatal(err)
	}
	arrayInt, err := rt.InstantiateGeneric(arrayAccessor, intType.Pointer())
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(arrayInt)
	// Output:
	// Swift.Array<Swift.Int> (struct)
}

func ExampleType_WitnessTable() {
	rt, err := swiftruntime.Open()
	if err != nil {
		log.Fatal(err)
	}
	defer rt.Close()

	hashable, err := rt.ProtocolBySymbol("$sSHMp")
	if err != nil {
		log.Fatal(err)
	}
	intType, err := rt.TypeByMangledName("Si")
	if err != nil {
		log.Fatal(err)
	}
	wt, err := intType.WitnessTable(hashable)
	if err != nil {
		log.Fatal(err)
	}
	tupleType, err := rt.TypeByMangledName("SS_Sit")
	if err != nil {
		log.Fatal(err)
	}
	_, absentErr := tupleType.WitnessTable(hashable)
	fmt.Println(wt != 0, errors.Is(absentErr, swiftruntime.ErrNoConformance))
	// Output:
	// true true
}

func ExampleRuntime_TupleType() {
	rt, err := swiftruntime.Open()
	if err != nil {
		log.Fatal(err)
	}
	defer rt.Close()

	intType, err := rt.TypeByMangledName("Si")
	if err != nil {
		log.Fatal(err)
	}
	boolType, err := rt.TypeByMangledName("Sb")
	if err != nil {
		log.Fatal(err)
	}
	tupleType, err := rt.TupleType(boolType, intType)
	if err != nil {
		log.Fatal(err)
	}
	offsets, err := tupleType.TupleElementOffsets()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(tupleType.Name(), offsets)
	// Output:
	// (Swift.Bool, Swift.Int) [0 8]
}

func ExampleType_Assign() {
	rt, err := swiftruntime.Open()
	if err != nil {
		log.Fatal(err)
	}
	defer rt.Close()
	typ, err := rt.TypeByMangledName("Si")
	if err != nil {
		log.Fatal(err)
	}
	newInt := func(n int64) *swiftruntime.ManagedValue {
		v, err := swiftruntime.NewManagedValue(typ)
		if err != nil {
			log.Fatal(err)
		}
		*(*int64)(v.Pointer()) = n
		v.SetInitialized()
		return v
	}
	dst, src := newInt(1), newInt(42)
	defer dst.Destroy()
	defer src.Destroy()
	if err := typ.Assign(dst.Pointer(), src.Pointer()); err != nil {
		log.Fatal(err)
	}
	fmt.Println(*(*int64)(dst.Pointer()))
	// Output:
	// 42
}

func ExampleType_IsSubtypeOf() {
	rt, err := swiftruntime.Open()
	if err != nil {
		log.Fatal(err)
	}
	defer rt.Close()
	path, err := rt.TypeByMangledName("s7KeyPathCySiSiG")
	if err != nil {
		log.Fatal(err)
	}
	base, err := rt.TypeByMangledName("s10AnyKeyPathC")
	if err != nil {
		log.Fatal(err)
	}
	ok, err := path.IsSubtypeOf(base)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(ok)
	// Output:
	// true
}
