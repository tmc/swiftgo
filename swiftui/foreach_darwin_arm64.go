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
		tablePtr := *(*uintptr)(unsafe.Add(foreignPointer(context), 16))
		if tablePtr != 0 {
			viewsPtr := *(*uintptr)(foreignPointer(tablePtr))
			count := *(*uintptr)(unsafe.Add(foreignPointer(tablePtr), 8))
			if foreachReleaseFn != 0 && viewsPtr != 0 {
				for i := uintptr(0); i < count; i++ {
					view := *(*uintptr)(unsafe.Add(foreignPointer(viewsPtr), i*8))
					if view != 0 {
						purego.SyscallN(foreachReleaseFn, view)
					}
				}
			}
			if viewsPtr != 0 {
				freeFn(viewsPtr)
			}
			if idsPtr := *(*uintptr)(unsafe.Add(foreignPointer(tablePtr), 16)); idsPtr != 0 {
				freeFn(idsPtr)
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
		tablePtr := *(*uintptr)(unsafe.Add(foreignPointer(context), 16))
		viewsPtr := *(*uintptr)(foreignPointer(tablePtr))
		count := *(*uintptr)(unsafe.Add(foreignPointer(tablePtr), 8))
		if index < 0 || uintptr(index) >= count {
			panic("foreach index out of bounds")
		}
		view := *(*uintptr)(unsafe.Add(foreignPointer(viewsPtr), uintptr(index*8)))
		*(*uintptr)(foreignPointer(dst)) = view
		if foreachRetainFn != 0 {
			purego.SyscallN(foreachRetainFn, view)
		}
	})

	foreachKeyedContentCb = purego.NewCallback(func(elemPtr, dst, context uintptr) {
		var key int64
		if elemPtr < 4096 {
			key = int64(elemPtr)
		} else {
			key = *(*int64)(foreignPointer(elemPtr))
		}
		tablePtr := *(*uintptr)(unsafe.Add(foreignPointer(context), 16))
		viewsPtr := *(*uintptr)(foreignPointer(tablePtr))
		count := *(*uintptr)(unsafe.Add(foreignPointer(tablePtr), 8))
		index := key
		// Caller-supplied ids: the element is the identity KEY, not a position.
		// Resolve it through the id array carried past the table pointer; fall
		// back to legacy position semantics when no id array is installed.
		if idsPtr := *(*uintptr)(unsafe.Add(foreignPointer(tablePtr), 16)); idsPtr != 0 && count > 0 {
			found := int64(-1)
			idElems := unsafe.Slice((*int64)(foreignPointer(idsPtr)), int(count))
			for i, id := range idElems {
				if id == key {
					found = int64(i)
					break
				}
			}
			if found < 0 {
				panic("foreach key not found")
			}
			index = found
		}
		if index < 0 || uintptr(index) >= count {
			panic("foreach index out of bounds")
		}
		view := *(*uintptr)(unsafe.Add(foreignPointer(viewsPtr), uintptr(index*8)))
		*(*uintptr)(foreignPointer(dst)) = view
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
	tblPtr := callocFn(1, 24)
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
	*(*uintptr)(foreignPointer(tblPtr)) = viewsPtr
	*(*uintptr)(unsafe.Add(foreignPointer(tblPtr), 8)) = uintptr(count)
	return tblPtr
}

func foreachTableSet(raw uintptr, index int, view uintptr) {
	viewsPtr := *(*uintptr)(foreignPointer(raw))
	*(*uintptr)(unsafe.Add(foreignPointer(viewsPtr), uintptr(index*8))) = view
}

func foreachTableDisown(raw uintptr) {
	if raw != 0 {
		*(*uintptr)(unsafe.Add(foreignPointer(raw), 8)) = 0
	}
}

// foreachTableSetIDs installs the caller-supplied identity keys so the keyed
// content callback can resolve element KEY -> child position. The array is
// owned by the table and freed by foreachContextDestroyCb.
func foreachTableSetIDs(raw uintptr, ids []int64) {
	if raw == 0 || len(ids) == 0 {
		return
	}
	p := callocFn(1, uintptr(len(ids))*8)
	if p == 0 {
		panic("swiftui: ForEach id array allocation failed")
	}
	copy(unsafe.Slice((*int64)(foreignPointer(p)), len(ids)), ids)
	*(*uintptr)(unsafe.Add(foreignPointer(raw), 16)) = p
}

func foreachContextFill(object, table uintptr) {
	words := (*[3]uintptr)(foreignPointer(object))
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
	b := unsafe.Add(foreignPointer(buf), 32)
	*(*int32)(b) = -32
	*(*int32)(unsafe.Add(b, 8)) = -31
	*(*int32)(unsafe.Add(b, 12)) = -35
	*(*int32)(unsafe.Add(b, 16)) = -32
	*(*uint32)(unsafe.Add(b, 20)) = 0x80000000
	p := (*[64]byte)(foreignPointer(buf))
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
	if count < 0 {
		return nil, errors.New("swiftui: negative ForEach count")
	}
	ids := make([]int64, count)
	for i := range ids {
		ids[i] = int64(i)
	}
	value, err := a.forEachKeyedIDs(ids, content)
	if err != nil {
		return nil, err
	}
	return a.erase(value.value, value.typ, value.witness)
}

// ForEachIDs returns a view over caller-supplied identity keys. The ids are
// the SwiftUI identity keys themselves (data = ids, keypath \\.self), so two
// distinct children carrying the same id would collide in SwiftUI's identity
// space. That collision is refused Go-side before any Swift call — the
// pointer-identity refusal below does not cover it (see
// docs/specs/s2-decomposition-2026-08-23.md, keyed-duplicate gap).
func (a *App) ForEachIDs(ids []int64, content func(id int64) *View) (*View, error) {
	value, err := a.forEachKeyedIDs(ids, content)
	if err != nil {
		return nil, err
	}
	return a.erase(value.value, value.typ, value.witness)
}

func (a *App) forEachValue(count int64, content func(index int64) *View) (*forEachValue, error) {
	ids := make([]int64, count)
	for i := range ids {
		ids[i] = int64(i)
	}
	return a.forEachKeyedIDs(ids, content)
}

func (a *App) forEachKeyedIDs(ids []int64, content func(int64) *View) (*forEachValue, error) {
	if a == nil || a.rt == nil {
		return nil, errors.New("swiftui: nil app")
	}
	count := int64(len(ids))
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
	seenID := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if seenID[id] {
			return nil, fmt.Errorf("swiftui: duplicate ForEach id %d", id)
		}
		seenID[id] = true
	}
	seen := make(map[*View]bool, len(children))
	for i := range children {
		v := content(ids[i])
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
	foreachTableSetIDs(table, ids)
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
			elems[i] = ids[i]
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
