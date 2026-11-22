//go:build darwin && arm64

package swiftruntime_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftobjc"
	"github.com/tmc/swiftgo/swiftruntime"
)

func TestClassAncestry(t *testing.T) {
	path, err := filepath.Abs("testdata/classancestry.swift")
	if err != nil {
		t.Fatal(err)
	}
	dir, err := fixture.BuildAs("ancestry", path)
	if err != nil {
		t.Fatal(err)
	}
	rt := open(t)
	if err := rt.Load(filepath.Join(dir, "libancestry.dylib")); err != nil {
		t.Fatal(err)
	}
	class, err := swiftobjc.Class("NSObject")
	if err != nil {
		t.Fatal(err)
	}
	objc, err := rt.TypeForObjCClass(class)
	if err != nil {
		t.Fatal(err)
	}
	typ := func(name string) swiftruntime.Type {
		t.Helper()
		result, err := rt.TypeByMangledName(name)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	parent, child, other, integer := typ("8ancestry8AncestorC"), typ("8ancestry10DescendantC"), typ("8ancestry9UnrelatedC"), typ("Si")
	fn, err := rt.Symbol("ancestry_oracle")
	if err != nil {
		t.Fatal(err)
	}
	mask, _, _, _, err := swiftcall.Call(fn, 0, nil, 0)
	if err != nil || mask != 3 {
		t.Fatalf("Swift oracle = (%#x, %v), want 0x3", mask, err)
	}
	for i, candidate := range []swiftruntime.Type{parent, child, other, integer} {
		want := mask&(1<<i) != 0
		if got, err := candidate.IsSubtypeOf(objc); got != want || err != nil {
			t.Errorf("%s against NSObject = (%t, %v), want %t", candidate.Name(), got, err, want)
		}
	}
	for _, tc := range []struct {
		candidate, super swiftruntime.Type
		want             bool
	}{
		{objc, objc, true},
		{child, child, true},
		{child, parent, true},
		{parent, child, false},
		{child, other, false},
		{other, other, true},
		{child, integer, false},
		{integer, integer, false},
	} {
		if got, err := tc.candidate.IsSubtypeOf(tc.super); got != tc.want || err != nil {
			t.Errorf("%s against %s = (%t, %v), want %t", tc.candidate.Name(), tc.super.Name(), got, err, tc.want)
		}
	}
	if got, err := (swiftruntime.Type{}).IsSubtypeOf(objc); got || err == nil {
		t.Errorf("zero Type = (%t, %v), want an error", got, err)
	}
	if got, err := child.IsSubtypeOf(swiftruntime.Type{}); got || err == nil {
		t.Errorf("zero superclass = (%t, %v), want an error", got, err)
	}
	rt.Close()
	if got, err := child.IsSubtypeOf(objc); got || !errors.Is(err, swiftruntime.ErrClosed) {
		t.Errorf("closed runtime = (%t, %v), want ErrClosed", got, err)
	}
}
