//go:build darwin

package objcblock

import (
	"fmt"
	"unsafe"

	"github.com/ebitengine/purego"
)

// captureOffset is where a synthesised block's context word sits: immediately
// past the five-field header.
const captureOffset = 32

type sgBlock struct {
	isa        uintptr
	flags      uint32
	reserved   uint32
	invoke     uintptr
	descriptor uintptr
	capture    uintptr
}

type sgDescriptor struct {
	reserved  uintptr
	size      uintptr
	copy      uintptr
	dispose   uintptr
	signature uintptr
}

var (
	libSystem uintptr

	callocFn               func(count, size uintptr) uintptr
	freeFn                 func(ptr uintptr)
	blockCopyFn            func(ptr uintptr) uintptr
	blockReleaseFn         func(ptr uintptr)
	pthreadSelfFn          func() uintptr
	pthreadCreateFn        func(thread *uintptr, attr uintptr, startRoutine uintptr, arg uintptr) int32
	pthreadJoinFn          func(thread uintptr, retval *uintptr) int32
	nsConcreteMallocBlock  uintptr
	signatureCString       uintptr
	globalDesc             sgDescriptor
)

func init() {
	var err error
	libSystem, err = purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(fmt.Sprintf("dlopen libSystem: %v", err))
	}

	purego.RegisterLibFunc(&callocFn, libSystem, "calloc")
	purego.RegisterLibFunc(&freeFn, libSystem, "free")
	purego.RegisterLibFunc(&blockCopyFn, libSystem, "_Block_copy")
	purego.RegisterLibFunc(&blockReleaseFn, libSystem, "_Block_release")
	purego.RegisterLibFunc(&pthreadSelfFn, libSystem, "pthread_self")
	purego.RegisterLibFunc(&pthreadCreateFn, libSystem, "pthread_create")
	purego.RegisterLibFunc(&pthreadJoinFn, libSystem, "pthread_join")

	nsConcreteMallocBlock, _ = purego.Dlsym(libSystem, "_NSConcreteMallocBlock")

	sigBytes := []byte("q16@?0q8\x00")
	signatureCString = uintptr(unsafe.Pointer(&sigBytes[0]))

	globalDesc = sgDescriptor{
		reserved:  0,
		size:      unsafe.Sizeof(sgBlock{}),
		copy:      cbCopy,
		dispose:   cbDispose,
		signature: signatureCString,
	}
}

func synthNew(flags uint32, capture uintptr) unsafe.Pointer {
	if nsConcreteMallocBlock == 0 {
		return nil
	}
	mem := callocFn(1, unsafe.Sizeof(sgBlock{}))
	if mem == 0 {
		return nil
	}
	b := (*sgBlock)(unsafe.Pointer(mem))
	b.isa = nsConcreteMallocBlock
	b.flags = flags
	b.reserved = 0
	b.invoke = cbInvoke
	b.descriptor = uintptr(unsafe.Pointer(&globalDesc))
	b.capture = capture
	return unsafe.Pointer(mem)
}

func synthFree(p unsafe.Pointer) {
	freeFn(uintptr(p))
}

func synthCopy(p unsafe.Pointer) unsafe.Pointer {
	return unsafe.Pointer(blockCopyFn(uintptr(p)))
}

func synthRelease(p unsafe.Pointer) {
	blockReleaseFn(uintptr(p))
}

func synthInvoke(p unsafe.Pointer, arg int64) int64 {
	b := (*sgBlock)(p)
	res, _, _ := purego.SyscallN(b.invoke, uintptr(p), uintptr(arg))
	return int64(res)
}

func synthMallocBlockISA() uintptr {
	return nsConcreteMallocBlock
}

type sgThreadWork struct {
	in     uintptr
	out    uintptr
	thread uintptr
}

func synthCopyReleaseOnForeignThread(p unsafe.Pointer) uintptr {
	w := sgThreadWork{in: uintptr(p)}
	cb := purego.NewCallback(func(arg uintptr) uintptr {
		tw := (*sgThreadWork)(unsafe.Pointer(arg))
		tw.thread = currentThread()
		tw.out = uintptr(synthCopy(unsafe.Pointer(tw.in)))
		synthRelease(unsafe.Pointer(tw.out))
		return 0
	})

	var thread uintptr
	if res := pthreadCreateFn(&thread, 0, cb, uintptr(unsafe.Pointer(&w))); res != 0 {
		return 0
	}
	pthreadJoinFn(thread, nil)
	return w.thread
}

func currentThread() uintptr {
	return pthreadSelfFn()
}
