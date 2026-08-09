//go:build darwin && arm64 && cgo

package swiftui

/*
#include <stdint.h>
#include <stdlib.h>

// A ForEach content closure has one ordinary capture at +16. Unlike Binding,
// it does not carry an @isolated(any) value before its captures.
uintptr_t swiftgo_foreach_retain_fn;
uintptr_t swiftgo_foreach_release_fn;
uintptr_t swiftgo_foreach_dealloc_fn;

struct swiftgo_foreach_table {
	uintptr_t *views;
	size_t count;
};

void swiftgo_foreach_context_destroy_impl(void *object) {
	struct swiftgo_foreach_table *table = (struct swiftgo_foreach_table *)((uintptr_t *)object)[2];
	if (table != NULL) {
		for (size_t i = 0; i < table->count; i++) {
			((void (*)(void *))swiftgo_foreach_release_fn)((void *)table->views[i]);
		}
		free(table->views);
		free(table);
	}
	((void (*)(void *, uintptr_t, uintptr_t))swiftgo_foreach_dealloc_fn)(object, 24, 7);
}

__attribute__((naked)) void swiftgo_foreach_context_destroy(void) {
	__asm__ volatile(
		"mov x0, x20\n"
		"b _swiftgo_foreach_context_destroy_impl\n"
	);
}

struct swiftgo_foreach_metadata {
	void (*destroy)(void);
	uint64_t pad;
	uint64_t kind;
	uint32_t firstCapture;
	uint32_t pad2;
	const void *reflection;
};

static struct swiftgo_foreach_metadata swiftgo_foreach_context_metadata = {
	swiftgo_foreach_context_destroy, 0, 0x400, 16, 0, 0,
};

static uintptr_t swiftgo_foreach_context_isa(void) {
	return (uintptr_t)&swiftgo_foreach_context_metadata.kind;
}

static uintptr_t swiftgo_foreach_table_new(size_t count) {
	struct swiftgo_foreach_table *table = calloc(1, sizeof(*table));
	if (table == NULL) return 0;
	table->views = calloc(count == 0 ? 1 : count, sizeof(*table->views));
	if (table->views == NULL) {
		free(table);
		return 0;
	}
	table->count = count;
	return (uintptr_t)table;
}

static void swiftgo_foreach_table_set(uintptr_t raw, size_t index, uintptr_t view) {
	struct swiftgo_foreach_table *table = (struct swiftgo_foreach_table *)raw;
	table->views[index] = view;
}

static void swiftgo_foreach_table_free(uintptr_t raw) {
	struct swiftgo_foreach_table *table = (struct swiftgo_foreach_table *)raw;
	if (table == NULL) return;
	free(table->views);
	free(table);
}

// swiftgo_foreach_table_disown leaves destruction of the table allocation to
// the context but leaves the source View values with their Go owners.
static void swiftgo_foreach_table_disown(uintptr_t raw) {
	struct swiftgo_foreach_table *table = (struct swiftgo_foreach_table *)raw;
	if (table != NULL) table->count = 0;
}

static void swiftgo_foreach_context_fill(uintptr_t object, uintptr_t table) {
	((uintptr_t *)object)[2] = table;
}

void swiftgo_foreach_content_impl(int64_t index, void **out, void *context) {
	struct swiftgo_foreach_table *table = (struct swiftgo_foreach_table *)((uintptr_t *)context)[2];
	if (index < 0 || (uint64_t)index >= table->count) abort();
	void *view = (void *)table->views[index];
	*out = view;
	((void (*)(void *))swiftgo_foreach_retain_fn)(view);
}

__attribute__((naked)) void swiftgo_foreach_content(void) {
	__asm__ volatile(
		"mov x1, x8\n"
		"mov x2, x20\n"
		"b _swiftgo_foreach_content_impl\n"
	);
}

static void swiftgo_foreach_set_runtime(uintptr_t retain, uintptr_t release, uintptr_t dealloc) {
	swiftgo_foreach_retain_fn = retain;
	swiftgo_foreach_release_fn = release;
	swiftgo_foreach_dealloc_fn = dealloc;
}
static uintptr_t swiftgo_foreach_content_address(void) { return (uintptr_t)swiftgo_foreach_content; }
*/
import "C"

import (
	"errors"
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

const (
	forEachInit    = "$s7SwiftUI7ForEachVAASnySiGRszSiRs_AA4ViewR0_rlE_7contentACyADSiq0_GAD_q0_SictcfC"
	forEachMangled = "7SwiftUI7ForEachVySnySiGSiAA7AnyViewVG"
)

// ForEach returns a view over 0..<count. It calls content once per index while
// constructing the view. The returned views are consumed by ForEach.
func (a *App) ForEach(count int64, content func(index int64) *View) (*View, error) {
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
	anyWitness, ok := any.Conformance(view)
	if !ok {
		return nil, errors.New("AnyView does not conform to View")
	}
	forEach, err := a.rt.TypeByMangledName(forEachMangled)
	if err != nil {
		return nil, fmt.Errorf("ForEach<Range<Int>, Int, AnyView> metadata: %w", err)
	}
	forEachWitness, ok := forEach.Conformance(view)
	if !ok {
		return nil, errors.New("ForEach<Range<Int>, Int, AnyView> does not conform to View")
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
	C.swiftgo_foreach_set_runtime(C.uintptr_t(retain), C.uintptr_t(release), C.uintptr_t(dealloc))

	table := uintptr(C.swiftgo_foreach_table_new(C.size_t(count)))
	if table == 0 {
		return nil, errors.New("swiftui: ForEach table allocation failed")
	}
	for i, child := range children {
		C.swiftgo_foreach_table_set(C.uintptr_t(table), C.size_t(i), C.uintptr_t(*(*uintptr)(child.pointer())))
	}
	ctx, err := a.forEachContext(table)
	if err != nil {
		C.swiftgo_foreach_table_free(C.uintptr_t(table))
		return nil, err
	}

	init, err := a.rt.Symbol(forEachInit)
	if err != nil {
		C.swiftgo_foreach_table_disown(C.uintptr_t(table))
		a.rt.Release(ctx)
		return nil, err
	}
	value, err := swiftruntime.NewManagedValue(forEach)
	if err != nil {
		a.rt.Release(ctx)
		return nil, err
	}
	if _, err := swiftcall.Invoke(init, 0, uintptr(value.Pointer()), []swiftcall.Arg{
		swiftcall.Int(0), swiftcall.Int(uintptr(count)),
		swiftcall.Int(uintptr(C.swiftgo_foreach_content_address())), swiftcall.Int(ctx),
		swiftcall.Int(any.Pointer()), swiftcall.Int(anyWitness),
	}); err != nil {
		_ = value.Destroy()
		C.swiftgo_foreach_table_disown(C.uintptr_t(table))
		a.rt.Release(ctx)
		return nil, fmt.Errorf("ForEach.init(_:content:): %w", err)
	}
	value.SetInitialized()
	for _, child := range children {
		a.consume(child)
	}
	return a.erase(value, forEach, forEachWitness)
}

func (a *App) forEachContext(table uintptr) (uintptr, error) {
	alloc, err := a.rt.Symbol("swift_allocObject")
	if err != nil {
		return 0, err
	}
	r, err := swiftcall.Invoke(alloc, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(C.swiftgo_foreach_context_isa())), swiftcall.Int(24), swiftcall.Int(7),
	})
	if err != nil || r.R1 == 0 {
		return 0, fmt.Errorf("swift_allocObject(ForEach context): %#x, %w", r.R1, err)
	}
	C.swiftgo_foreach_context_fill(C.uintptr_t(r.R1), C.uintptr_t(table))
	return r.R1, nil
}
