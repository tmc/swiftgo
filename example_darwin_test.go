//go:build darwin && arm64

package swiftgo_test

import (
	"errors"
	"fmt"
	"log"
	"unsafe"

	"github.com/tmc/swiftgo"
)

func Example() {
	lib, err := swiftgo.Open("/usr/lib/swift/libswiftCore.dylib", swiftgo.WithMinimumMacOS("14.0"))
	if err != nil {
		log.Fatal(err)
	}
	defer lib.Close()

	typ, err := lib.TypeByMangledName("SaySSG") // Swift.Array<Swift.String>
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(typ)
	// Output:
	// Swift.Array<Swift.String> (struct)
}

func ExampleLibrary_NewValue() {
	lib, err := swiftgo.Open("/usr/lib/swift/libswiftCore.dylib")
	if err != nil {
		log.Fatal(err)
	}
	defer lib.Close()

	intType, err := lib.TypeByMangledName("Si")
	if err != nil {
		log.Fatal(err)
	}
	v, err := lib.NewValue(intType, func(dst unsafe.Pointer) error {
		*(*int64)(dst) = 42
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
	defer v.Close()

	if err := v.Borrow(func(ptr unsafe.Pointer) error {
		fmt.Println(*(*int64)(ptr))
		return nil
	}); err != nil {
		log.Fatal(err)
	}

	// Closing the owning library invalidates derived values before entering Swift.
	_ = lib.Close()
	fmt.Println(errors.Is(v.Borrow(func(unsafe.Pointer) error { return nil }), swiftgo.ErrClosed))
	// Output:
	// 42
	// true
}

func ExampleValue_As() {
	lib, err := swiftgo.Open("/usr/lib/swift/libswiftCore.dylib")
	if err != nil {
		log.Fatal(err)
	}
	defer lib.Close()

	intType, err := lib.TypeByMangledName("Si")
	if err != nil {
		log.Fatal(err)
	}
	v, err := lib.NewValue(intType, func(dst unsafe.Pointer) error {
		*(*int64)(dst) = 42
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
	defer v.Close()

	n, err := v.As(func(ptr unsafe.Pointer) (int64, error) {
		return *(*int64)(ptr), nil
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(n)
	// Output:
	// 42
}

func ExampleValue_String() {
	lib, err := swiftgo.Open("/usr/lib/swift/libswiftCore.dylib")
	if err != nil {
		log.Fatal(err)
	}
	defer lib.Close()

	intType, err := lib.TypeByMangledName("Si")
	if err != nil {
		log.Fatal(err)
	}
	v, err := lib.NewValue(intType, func(dst unsafe.Pointer) error {
		*(*int64)(dst) = 42
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(v)
	_ = v.Close()
	fmt.Println(v)
	// Output:
	// 42
	// <swiftgo.Value: closed>
}

func ExampleValue_BorrowFor() {
	libA, err := swiftgo.Open("/usr/lib/swift/libswiftCore.dylib")
	if err != nil {
		log.Fatal(err)
	}
	defer libA.Close()

	libB, err := swiftgo.Open("/usr/lib/swift/libswiftCore.dylib", swiftgo.WithIsolatedDomain())
	if err != nil {
		log.Fatal(err)
	}
	defer libB.Close()

	intType, err := libA.TypeByMangledName("Si")
	if err != nil {
		log.Fatal(err)
	}
	v, err := libA.NewValue(intType, func(dst unsafe.Pointer) error {
		*(*int64)(dst) = 7
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
	defer v.Close()

	err = v.BorrowFor(libB, func(unsafe.Pointer) error { return nil })
	fmt.Println(errors.Is(err, swiftgo.ErrForeignLibrary))
	// Output:
	// true
}

func ExampleValue_Mutate() {
	lib, err := swiftgo.Open("/usr/lib/swift/libswiftCore.dylib")
	if err != nil {
		log.Fatal(err)
	}
	defer lib.Close()
	typ, err := lib.TypeByMangledName("Si")
	if err != nil {
		log.Fatal(err)
	}
	v, err := lib.NewValue(typ, func(p unsafe.Pointer) error {
		*(*int64)(p) = 41
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
	defer v.Close()
	if err := v.Mutate(func(p unsafe.Pointer) error {
		*(*int64)(p)++
		return nil
	}); err != nil {
		log.Fatal(err)
	}
	fmt.Println(v)
	// Output:
	// 42
}
