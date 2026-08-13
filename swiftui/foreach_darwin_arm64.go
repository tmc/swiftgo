//go:build darwin && arm64

package swiftui

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/swiftarray"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

type foreachTable struct {
	views []uintptr
}

type swiftgoForeachMetadata struct {
	destroy      uintptr
	pad          uint64
	kind         uint64
	firstCapture uint32
	pad2         uint32
	reflection   uintptr
}

var (
	foreachRetainFn  uintptr
	foreachReleaseFn uintptr
	foreachDeallocFn uintptr

	foreachContextDestroyCb uintptr
	foreachMetadata         swiftgoForeachMetadata
	foreachContentCb        uintptr
	foreachKeyedContentCb   uintptr
)

func initForeach() {
	if foreachContextDestroyCb != 0 {
		return
	}
	if libSystem == 0 {
		var err error
		libSystem, err = purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			panic(err)
		}
	}
	purego.RegisterLibFunc(&callocFn, libSystem, "calloc")
	purego.RegisterLibFunc(&freeFn, libSystem, "free")

	foreachContextDestroyCb = purego.NewCallback(func(context uintptr) {
		tablePtr := *(*uintptr)(unsafe.Add(unsafe.Pointer(context), 16))
		if tablePtr != 0 {
			viewsPtr := *(*uintptr)(unsafe.Pointer(tablePtr))
			count := *(*uintptr)(unsafe.Add(unsafe.Pointer(tablePtr), 8))
			if foreachReleaseFn != 0 && viewsPtr != 0 {
				for i := uintptr(0); i < count; i++ {
					view := *(*uintptr)(unsafe.Add(unsafe.Pointer(viewsPtr), i*8))
					if view != 0 {
						purego.SyscallN(foreachReleaseFn, view)
					}
				}
			}
			if viewsPtr != 0 {
				freeFn(viewsPtr)
			}
			freeFn(tablePtr)
		}
		if foreachDeallocFn != 0 {
			purego.SyscallN(foreachDeallocFn, context, 24, 7)
		}
	})
	fnDestroy := foreachContextDestroyTrampoline
	foreachContextDestroyTrampolineAddr = **(**uintptr)(unsafe.Pointer(&fnDestroy))

	foreachMetadata = swiftgoForeachMetadata{
		destroy:      foreachContextDestroyTrampolineAddr,
		pad:          0,
		kind:         0x400,
		firstCapture: 16,
		pad2:         0,
		reflection:   0,
	}

	foreachContentCb = purego.NewCallback(func(index int64, dst, context uintptr) {
		tablePtr := *(*uintptr)(unsafe.Add(unsafe.Pointer(context), 16))
		viewsPtr := *(*uintptr)(unsafe.Pointer(tablePtr))
		count := *(*uintptr)(unsafe.Add(unsafe.Pointer(tablePtr), 8))
		if index < 0 || uintptr(index) >= count {
			panic("foreach index out of bounds")
		}
		view := *(*uintptr)(unsafe.Add(unsafe.Pointer(viewsPtr), uintptr(index*8)))
		*(*uintptr)(unsafe.Pointer(dst)) = view
		if foreachRetainFn != 0 {
			purego.SyscallN(foreachRetainFn, view)
		}
	})

	foreachKeyedContentCb = purego.NewCallback(func(elemPtr, dst, context uintptr) {
		var index int64
		if elemPtr < 4096 {
			index = int64(elemPtr)
		} else {
			index = *(*int64)(unsafe.Pointer(elemPtr))
		}
		tablePtr := *(*uintptr)(unsafe.Add(unsafe.Pointer(context), 16))
		viewsPtr := *(*uintptr)(unsafe.Pointer(tablePtr))
		count := *(*uintptr)(unsafe.Add(unsafe.Pointer(tablePtr), 8))
		if index < 0 || uintptr(index) >= count {
			panic("foreach index out of bounds")
		}
		view := *(*uintptr)(unsafe.Add(unsafe.Pointer(viewsPtr), uintptr(index*8)))
		*(*uintptr)(unsafe.Pointer(dst)) = view
		if foreachRetainFn != 0 {
			purego.SyscallN(foreachRetainFn, view)
		}
	})

	fnContent := foreachContentTrampoline
	foreachContentTrampolineAddr = **(**uintptr)(unsafe.Pointer(&fnContent))
	fnKeyed := foreachKeyedContentTrampoline
	foreachKeyedContentTrampolineAddr = **(**uintptr)(unsafe.Pointer(&fnKeyed))
}

func foreachContentTrampoline()
func foreachKeyedContentTrampoline()
func foreachContextDestroyTrampoline()

var (
	foreachContentTrampolineAddr        uintptr
	foreachKeyedContentTrampolineAddr   uintptr
	foreachContextDestroyTrampolineAddr uintptr
)

func foreachContextISA() uintptr {
	initForeach()
	return uintptr(unsafe.Pointer(&foreachMetadata.kind))
}

func foreachSetRuntime(retain, release, dealloc uintptr) {
	foreachRetainFn = retain
	foreachReleaseFn = release
	foreachDeallocFn = dealloc
}

func foreachTableNew(count int) uintptr {
	initForeach()
	tblPtr := callocFn(1, 16)
	if tblPtr == 0 {
		return 0
	}
	cnt := count
	if cnt == 0 {
		cnt = 1
	}
	viewsPtr := callocFn(uintptr(cnt), 8)
	if viewsPtr == 0 {
		freeFn(tblPtr)
		return 0
	}
	*(*uintptr)(unsafe.Pointer(tblPtr)) = viewsPtr
	*(*uintptr)(unsafe.Pointer(tblPtr + 8)) = uintptr(count)
	return tblPtr
}

func foreachTableSet(raw uintptr, index int, view uintptr) {
	viewsPtr := *(*uintptr)(unsafe.Pointer(raw))
	*(*uintptr)(unsafe.Pointer(viewsPtr + uintptr(index*8))) = view
}

func foreachTableDisown(raw uintptr) {
	if raw != 0 {
		*(*uintptr)(unsafe.Pointer(raw + 8)) = 0
	}
}

func foreachContextFill(object, table uintptr) {
	words := (*[3]uintptr)(unsafe.Pointer(object))
	words[2] = table
}

func foreachContentAddress() uintptr {
	initForeach()
	return foreachContentTrampolineAddr
}

func foreachKeyedContentAddress() uintptr {
	initForeach()
	return foreachKeyedContentTrampolineAddr
}

func foreachSelfKeypathPattern() uintptr {
	initForeach()
	buf := callocFn(1, 64)
	if buf == 0 {
		return 0
	}
	b := unsafe.Add(unsafe.Pointer(buf), 32)
	*(*int32)(unsafe.Pointer(uintptr(b) + 0)) = -32
	*(*int32)(unsafe.Pointer(uintptr(b) + 8)) = -31
	*(*int32)(unsafe.Pointer(uintptr(b) + 12)) = -35
	*(*int32)(unsafe.Pointer(uintptr(b) + 16)) = -32
	*(*uint32)(unsafe.Pointer(uintptr(b) + 20)) = 0x80000000
	p := (*[64]byte)(unsafe.Pointer(buf))
	p[8] = 'S'
	p[9] = 'i'
	p[16] = 's'
	p[17] = 'e'
	p[18] = 'l'
	p[19] = 'f'
	return uintptr(b)
}

func foreachFreeSelfKeypathPattern(pattern uintptr) {
	if pattern != 0 {
		freeFn(pattern - 32)
	}
}

const (
	// (extension in SwiftUI):SwiftUI.ForEach< where C: SwiftUI.View>.init(_: A, id: Swift.KeyPath<A.Element, B>, content: (A.Element) -> C) -> SwiftUI.ForEach<A, B, C>
	forEachKeyedInit = "$s7SwiftUI7ForEachVA2A4ViewR0_rlE_2id7contentACyxq_q0_Gx_s7KeyPathCy7ElementQzq_Gq0_AKctcfC"
	// SwiftUI.ForEach<[Swift.Int], Swift.Int, SwiftUI.AnyView>
	forEachMangled = "7SwiftUI7ForEachVySaySiGSiAA7AnyViewVG"
)

type forEachValue struct {
	value   *swiftruntime.ManagedValue
	typ     swiftruntime.Type
	witness uintptr
}

// ForEach returns a view over 0..<count. It calls content once per index while
// constructing the view. The returned views are consumed by ForEach.
func (a *App) ForEach(count int64, content func(index int64) *View) (*View, error) {
	value, err := a.forEachKeyedValue(count, content)
	if err != nil {
		return nil, err
	}
	return a.erase(value.value, value.typ, value.witness)
}

func (a *App) forEachValue(count int64, content func(index int64) *View) (*forEachValue, error) {
	return a.forEachKeyedValue(count, content)
}

func (a *App) forEachKeyedValue(count int64, content func(index int64) *View) (*forEachValue, error) {
	if a == nil || a.rt == nil {
		return nil, errors.New("swiftui: nil app")
	}
	if count < 0 {
		return nil, errors.New("swiftui: negative ForEach count")
	}
	if content == nil {
		return nil, errors.New("swiftui: nil ForEach content")
	}
	if uint64(count) > uint64(^uint(0)>>1) {
		return nil, errors.New("swiftui: ForEach count is too large")
	}

	children := make([]*View, int(count))
	seen := make(map[*View]bool, len(children))
	for i := range children {
		v := content(int64(i))
		if v == nil || v.app != a || v.value == nil {
			return nil, errors.New("swiftui: invalid ForEach child")
		}
		if seen[v] {
			return nil, errors.New("swiftui: duplicate ForEach child")
		}
		seen[v] = true
		children[i] = v
	}

	view, err := a.rt.ProtocolBySymbol("$s7SwiftUI4ViewMp")
	if err != nil {
		return nil, err
	}
	any, err := a.rt.TypeByMangledName("7SwiftUI7AnyViewV")
	if err != nil {
		return nil, err
	}
	_, ok := any.Conformance(view)
	if !ok {
		return nil, errors.New("AnyView does not conform to View")
	}
	forEach, err := a.rt.TypeByMangledName(forEachMangled)
	if err != nil {
		return nil, fmt.Errorf("ForEach<[Int], Int, AnyView> metadata: %w", err)
	}
	forEachWitness, ok := forEach.Conformance(view)
	if !ok {
		return nil, errors.New("ForEach<[Int], Int, AnyView> does not conform to View")
	}
	retain, err := a.rt.Symbol("swift_retain")
	if err != nil {
		return nil, err
	}
	release, err := a.rt.Symbol("swift_release")
	if err != nil {
		return nil, err
	}
	dealloc, err := a.rt.Symbol("swift_deallocObject")
	if err != nil {
		return nil, err
	}
	foreachSetRuntime(retain, release, dealloc)

	table := foreachTableNew(int(count))
	if table == 0 {
		return nil, errors.New("swiftui: ForEach table allocation failed")
	}
	fail := func(err error) (*forEachValue, error) {
		foreachTableDisown(table)
		return nil, err
	}
	for i, v := range children {
		foreachTableSet(table, i, *(*uintptr)(v.pointer()))
		a.consume(v)
	}
	ctx, err := a.forEachContext(table)
	if err != nil {
		return fail(err)
	}

	intType, err := a.rt.TypeByMangledName("Si")
	if err != nil {
		a.rt.Release(ctx)
		return nil, err
	}
	arrayType, err := a.rt.TypeByMangledName("SaySiG")
	if err != nil {
		a.rt.Release(ctx)
		return nil, err
	}
	collection, err := a.rt.ProtocolBySymbol("$sSkMp")
	if err != nil {
		a.rt.Release(ctx)
		return nil, err
	}
	hashable, err := a.rt.ProtocolBySymbol("$sSHMp")
	if err != nil {
		a.rt.Release(ctx)
		return nil, err
	}
	anyWitness, ok := any.Conformance(view)
	if !ok {
		a.rt.Release(ctx)
		return nil, errors.New("AnyView does not conform to View")
	}
	arrayWitness, ok := arrayType.Conformance(collection)
	if !ok {
		a.rt.Release(ctx)
		return nil, errors.New("Array<Int> does not conform to RandomAccessCollection")
	}
	intWitness, ok := intType.Conformance(hashable)
	if !ok {
		a.rt.Release(ctx)
		return nil, errors.New("Int does not conform to Hashable")
	}

	allocator, err := swiftarray.NewAllocator()
	if err != nil {
		a.rt.Release(ctx)
		return nil, err
	}
	arrayObj, elemPtr, err := allocator.Allocate(intType, int(count))
	if err != nil {
		a.rt.Release(ctx)
		return nil, err
	}

	if count > 0 {
		elems := unsafe.Slice((*int64)(elemPtr), int(count))
		for i := range elems {
			elems[i] = int64(i)
		}
	}

	arrayValue, err := swiftruntime.NewManagedValue(arrayType)
	if err != nil {
		a.rt.Release(arrayObj)
		a.rt.Release(ctx)
		return nil, err
	}
	*(*uintptr)(arrayValue.Pointer()) = arrayObj
	arrayValue.SetInitialized()
	defer arrayValue.Discard()

	keyPath, err := a.forEachSelfKeyPath()
	if err != nil {
		_ = arrayValue.Destroy()
		a.rt.Release(ctx)
		return nil, err
	}
	defer func() { _ = keyPath.Destroy() }()

	init, err := a.rt.Symbol(forEachKeyedInit)
	if err != nil {
		_ = arrayValue.Destroy()
		a.rt.Release(ctx)
		return nil, err
	}
	value, err := swiftruntime.NewManagedValue(forEach)
	if err != nil {
		_ = arrayValue.Destroy()
		a.rt.Release(ctx)
		return nil, err
	}
	kpPtr := *(*uintptr)(keyPath.Pointer())
	if _, err := swiftcall.Invoke(init, 0, uintptr(value.Pointer()), []swiftcall.Arg{
		swiftcall.Int(uintptr(arrayValue.Pointer())), swiftcall.Int(kpPtr),
		swiftcall.Int(foreachKeyedContentAddress()), swiftcall.Int(ctx),
		swiftcall.Int(arrayType.Pointer()), swiftcall.Int(any.Pointer()),
		swiftcall.Int(arrayWitness), swiftcall.Int(intWitness), swiftcall.Int(anyWitness),
	}); err != nil {
		_ = arrayValue.Destroy()
		_ = value.Destroy()
		return nil, fmt.Errorf("ForEach.init: %w", err)
	}
	value.SetInitialized()
	return &forEachValue{value: value, typ: forEach, witness: forEachWitness}, nil
}

func (a *App) forEachContext(table uintptr) (uintptr, error) {
	alloc, err := a.rt.Symbol("swift_allocObject")
	if err != nil {
		return 0, err
	}
	r, err := swiftcall.Invoke(alloc, 0, 0, []swiftcall.Arg{
		swiftcall.Int(foreachContextISA()), swiftcall.Int(24), swiftcall.Int(7),
	})
	if err != nil || r.R1 == 0 {
		return 0, fmt.Errorf("swift_allocObject(ForEach context): %#x, %w", r.R1, err)
	}
	foreachContextFill(r.R1, table)
	return r.R1, nil
}

func (a *App) forEachSelfKeyPath() (*swiftruntime.ManagedValue, error) {
	kpType, err := a.rt.TypeByMangledName("s7KeyPathCySiSiG")
	if err != nil {
		return nil, err
	}
	fn, err := a.rt.Symbol("swift_getKeyPath")
	if err != nil {
		return nil, err
	}
	pattern := foreachSelfKeypathPattern()
	if pattern == 0 {
		return nil, errors.New("swiftui: KeyPath pattern allocation failed")
	}
	defer foreachFreeSelfKeypathPattern(pattern)
	r, err := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(pattern), swiftcall.Int(0),
	})
	if err != nil || r.R1 == 0 {
		return nil, fmt.Errorf("swift_getKeyPath(Self): %#x, %w", r.R1, err)
	}
	mv, err := swiftruntime.NewManagedValue(kpType)
	if err != nil {
		a.rt.Release(r.R1)
		return nil, err
	}
	*(*uintptr)(mv.Pointer()) = r.R1
	mv.SetInitialized()
	return mv, nil
}
