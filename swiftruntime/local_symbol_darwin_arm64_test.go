//go:build darwin && arm64

package swiftruntime_test

import (
	"path/filepath"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
)

func TestSymbolInLocalImage(t *testing.T) {
	dir, err := fixturebuild.BuildAs("localprobe", filepath.Join("testdata", "local.swift"))
	if err != nil {
		fixturebuild.SkipOrFail(t, "local fixture: %v", err)
		return
	}
	rt := open(t)
	if err := rt.Load(filepath.Join(dir, "liblocalprobe.dylib")); err != nil {
		t.Fatal(err)
	}
	const name = "$s10localprobe10localValueSiyF"
	if p, err := dl.Dlsym(dl.RTLD_DEFAULT, name); err == nil || p != 0 {
		t.Fatal("fixture is globally visible; local lookup is not being tested")
	}
	fn, err := rt.Symbol(name)
	if err != nil {
		t.Fatal(err)
	}
	result, err := swiftcall.Invoke(fn, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.R1 != 731 {
		t.Fatalf("localValue() = %d, want 731", result.R1)
	}
}
