//go:build darwin && arm64

package swiftkeypath_test

import (
	"fmt"
	"log"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftkeypath"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

func classFieldFixture() (string, error) {
	src, err := filepath.Abs("testdata/classfield.swift")
	if err != nil {
		return "", err
	}
	dir, err := fixture.BuildAs("kvcprobe", src)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "libkvcprobe.dylib"), nil
}

func TestClassFieldKVC(t *testing.T) {
	file, err := classFieldFixture()
	if err != nil {
		t.Fatal(err)
	}
	img, err := swiftcall.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rt.Close() })
	if err := rt.Load(file); err != nil {
		t.Fatal(err)
	}
	b, err := swiftkeypath.New(rt)
	if err != nil {
		t.Fatal(err)
	}
	symbol := func(name string) uintptr {
		t.Helper()
		p, err := img.Symbol(name)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	call := func(t *testing.T, fn uintptr, words ...uintptr) uintptr {
		t.Helper()
		var args [7]uintptr
		copy(args[:], words)
		r, _, _, _, err := swiftcall.Call(fn, 0, &args, len(words))
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	typ := func(name string) swiftruntime.Type {
		t.Helper()
		v, err := rt.TypeByMangledName(name)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}

	objc, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { purego.Dlclose(objc) })
	var release func(uintptr)
	var instanceVariable func(uintptr, string) uintptr
	var ivarOffset func(uintptr) uintptr
	purego.RegisterLibFunc(&release, objc, "objc_release")
	purego.RegisterLibFunc(&instanceVariable, objc, "class_getInstanceVariable")
	purego.RegisterLibFunc(&ivarOffset, objc, "ivar_getOffset")
	row := call(t, symbol("keypath_row_new"))
	if row == 0 {
		t.Fatal("Swift row allocation returned nil")
	}
	defer release(row)
	var pin runtime.Pinner
	pin.Pin(&row)
	defer pin.Unpin()
	root := typ("8kvcprobe6KVCRowC")
	offsetFn, checkFn := symbol("keypath_row_offset"), symbol("keypath_row_check")
	for i, tt := range []struct {
		name, leaf string
	}{
		{"active", "Sb"},
		{"name", "SS"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			leaf := typ(tt.leaf)
			ivar := instanceVariable(root.Pointer(), tt.name)
			if ivar == 0 {
				t.Fatal("Objective-C runtime did not find the compiler's ivar")
			}
			offset := ivarOffset(ivar)
			if want := call(t, offsetFn, uintptr(i)); offset != want {
				t.Fatalf("Go field offset = %d, Swift ivar offset = %d", offset, want)
			}
			p, err := b.ClassField(root, leaf, offset, tt.name)
			if err != nil {
				t.Fatal(err)
			}
			defer p.Close()
			if p.Root().Pointer() != root.Pointer() || p.Value().Pointer() != leaf.Pointer() || p.Access() != swiftkeypath.ReadOnly {
				t.Fatalf("class path root, leaf, or access differs from recipe")
			}
			obj := p.Object()
			if call(t, checkFn, row, obj, uintptr(i)) != 1 {
				t.Fatal("Swift rejected dynamic metadata, KVC key, or native field value")
			}
			mv, err := p.Get(unsafe.Pointer(&row))
			if err != nil {
				t.Fatal(err)
			}
			defer mv.Destroy()
			if i == 0 {
				if got := *(*bool)(mv.Pointer()); !got {
					t.Error("Go Bool projection returned false")
				}
			} else {
				got, err := (*swiftstring.String)(mv.Pointer()).GoString()
				if err != nil || got != "alpha 🐦 with heap storage" {
					t.Errorf("Go String projection = (%q, %v)", got, err)
				}
			}
			count := func() uint64 {
				t.Helper()
				n, err := rt.RetainCount(obj)
				if err != nil {
					t.Fatal(err)
				}
				return n
			}
			before := count()
			if before < 2 {
				t.Fatalf("path retain count = %d, want cache and caller references", before)
			}
			if err := p.Retain(); err != nil {
				t.Fatal(err)
			}
			if got := count(); got != before+1 {
				t.Errorf("after Retain = %d, want %d", got, before+1)
			}
			if err := p.Close(); err != nil {
				t.Fatal(err)
			}
			if got := count(); got != before {
				t.Errorf("after Path.Close = %d, want %d", got, before)
			}
			rt.Release(obj)
			if got := count(); got != before-1 {
				t.Errorf("after transferred release = %d, want %d", got, before-1)
			}
		})
	}

	for _, tt := range []struct {
		root, leaf swiftruntime.Type
		offset     uintptr
		key        string
	}{
		{typ("Si"), typ("Sb"), 16, "active"},
		{root, swiftruntime.Type{}, 16, "active"},
		{root, typ("SS"), 17, "name"},
		{root, typ("Sb"), 0, "active"},
		{root, typ("Sb"), 16, "x\x00y"},
		{root, typ("Sb"), 16, "a.b"},
		{root, typ("Sb"), 16, ""},
	} {
		if p, err := b.ClassField(tt.root, tt.leaf, tt.offset, tt.key); err == nil || p != nil {
			t.Errorf("invalid class recipe (offset %d, key %q) = (%v, %v)", tt.offset, tt.key, p, err)
		}
	}
}

func ExampleBuilder_ClassField() {
	check := func(err error) {
		if err != nil {
			log.Fatal(err)
		}
	}
	file, err := classFieldFixture()
	check(err)
	rt, err := swiftruntime.Open()
	check(err)
	defer rt.Close()
	check(rt.Load(file))

	root, err := rt.TypeByMangledName("8kvcprobe6KVCRowC")
	check(err)
	leaf, err := rt.TypeByMangledName("Sb")
	check(err)
	img, err := swiftcall.Open(file)
	check(err)
	offsetFn, err := img.Symbol("keypath_row_offset")
	check(err)
	args := [7]uintptr{0}
	offset, _, _, _, err := swiftcall.Call(offsetFn, 0, &args, 1)
	check(err)
	builder, err := swiftkeypath.New(rt)
	check(err)
	path, err := builder.ClassField(root, leaf, offset, "active")
	check(err)
	defer path.Close()
	fmt.Println(path.Root().UnqualifiedName(), path.Value().UnqualifiedName())
	// Output:
	// KVCRow Bool
}
