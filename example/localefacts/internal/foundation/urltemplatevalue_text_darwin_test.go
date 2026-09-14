//go:build darwin && arm64

package foundation

import (
	"errors"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

func TestURLTemplateValueText(t *testing.T) {
	h, err := Open("/System/Library/Frameworks/Foundation.framework/Foundation")
	if err != nil {
		t.Fatal(err)
	}
	values := []string{"ascii", "世界", "nul\x00value", strings.Repeat("x", 220)}
	for _, want := range values {
		v, err := h.URLTemplateValueText(want)
		if err != nil || v == nil {
			t.Fatalf("text %q: %v", want, err)
		}
		got, err := v.Description()
		if err != nil || got != want {
			t.Fatalf("description %q: got %q, err %v", want, got, err)
		}
		first, err := v.HashValue()
		if err != nil {
			t.Fatalf("hash %q: %v", want, err)
		}
		second, err := v.HashValue()
		if err != nil || first != second {
			t.Fatalf("hash repeat %q: %d %d, err %v", want, first, second, err)
		}
		if err := v.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := v.Description(); !errors.Is(err, swiftcall.ErrClosed) {
			t.Fatalf("closed value %q: %v", want, err)
		}
	}
	foreignHandle, err := Open("/System/Library/Frameworks/Foundation.framework/Foundation")
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := foreignHandle.URLTemplateValueText("foreign")
	if err != nil {
		t.Fatal(err)
	}
	// The generated test is in this package so it can deliberately pair a
	// value with another handle and prove the ownership check is live.
	if err := foreign.check(h); !errors.Is(err, swiftcall.ErrForeignHandle) {
		t.Fatalf("foreign value: %v", err)
	}
	foreign.lib = foreignHandle
	if err := foreignHandle.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := foreign.Description(); !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("closed foreign library: %v", err)
	}
	_ = foreign.Close()
	if err := h.Close(); err != nil {
		t.Fatal(err)
	}
	t.Log("value text complete")
}
