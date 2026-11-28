//go:build darwin && arm64

package swiftarray_test

import (
	"fmt"
	"log"
	"unsafe"

	"github.com/tmc/swiftgo/swiftarray"
	"github.com/tmc/swiftgo/swiftruntime"
)

func ExampleValue_Each() {
	b, err := swiftarray.NewBuilder("Si") // Swift.Int
	if err != nil {
		log.Fatal(err)
	}
	arr, err := b.Build(3, func(elems unsafe.Pointer) {
		for i := range 3 {
			*(*int64)(swiftarray.ElementPointer(elems, i, b.Stride())) = int64((i + 1) * 10)
		}
	})
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		if err := arr.Close(); err != nil {
			log.Fatal(err)
		}
	}()

	for n, err := range arr.Each(func(p unsafe.Pointer) (int64, error) {
		return *(*int64)(p), nil
	}) {
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(n)
	}
	// Output:
	// 10
	// 20
	// 30
}

func ExampleBuilder_BuildNativeExistentials() {
	b, err := swiftarray.NewBuilder("SH_p") // any Hashable
	if err != nil {
		log.Fatal(err)
	}
	defer b.Close()
	empty, err := b.BuildNativeExistentials(nil)
	if err != nil {
		log.Fatal(err)
	}
	defer empty.Close()
	fmt.Println(empty.Len())
	// Output:
	// 0
}

func ExampleNewBuilderWithElement() {
	rt, err := swiftruntime.Open()
	if err != nil {
		log.Fatal(err)
	}
	defer rt.Close()

	elem, err := rt.TypeByMangledName("Si") // Swift.Int
	if err != nil {
		log.Fatal(err)
	}
	builder, err := swiftarray.NewBuilderWithElement(rt, elem)
	if err != nil {
		log.Fatal(err)
	}
	defer builder.Close()
	fmt.Println(builder.Stride())
	// Output: 8
}
