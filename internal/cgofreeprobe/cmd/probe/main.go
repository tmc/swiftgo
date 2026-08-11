package main

import (
	"fmt"
	"os"
	"unsafe"

	"github.com/ebitengine/purego"
)

var counter int

func compare(a, b uintptr) uintptr {
	counter++
	va := *(*int32)(unsafe.Pointer(a))
	vb := *(*int32)(unsafe.Pointer(b))
	switch {
	case va < vb:
		return ^uintptr(0) // -1 as uintptr
	case va > vb:
		return 1
	default:
		return 0
	}
}

func main() {
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "dlopen libSystem failed: %v\n", err)
		os.Exit(1)
	}


	var qsort func(base uintptr, nel uintptr, width uintptr, compar uintptr)
	purego.RegisterLibFunc(&qsort, lib, "qsort")

	cb := purego.NewCallback(compare)

	arr := []int32{5, 2, 8, 1, 9, 4}
	fmt.Printf("before qsort: %v, counter=%d\n", arr, counter)

	qsort(uintptr(unsafe.Pointer(&arr[0])), uintptr(len(arr)), unsafe.Sizeof(arr[0]), cb)

	fmt.Printf("after qsort: %v, counter=%d\n", arr, counter)
	if counter == 0 {
		fmt.Fprintf(os.Stderr, "FAIL: counter is 0 after qsort\n")
		os.Exit(1)
	}

	// Verify sorting
	for i := 0; i < len(arr)-1; i++ {
		if arr[i] > arr[i+1] {
			fmt.Fprintf(os.Stderr, "FAIL: array not sorted: %v\n", arr)
			os.Exit(1)
		}
	}

	fmt.Println("SUCCESS: probe passed")
}
