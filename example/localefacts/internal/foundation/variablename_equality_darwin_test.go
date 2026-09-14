//go:build darwin && arm64

package foundation

import (
	"errors"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

func TestURLTemplateVariableNameEquality(t *testing.T) {
	h, err := Open("/System/Library/Frameworks/Foundation.framework/Foundation")
	if err != nil {
		t.Fatal(err)
	}
	makeValue := func(s string) *URLTemplateVariableName {
		v, err := h.NewURLTemplateVariableName(s)
		if err != nil || v == nil {
			t.Fatalf("constructor %q: %v", s, err)
		}
		return v
	}
	a := makeValue("世界\x00name")
	b := makeValue("世界\x00name")
	c := makeValue("different")
	defer a.Close()
	defer b.Close()
	defer c.Close()
	if got, err := h.URLTemplateVariableNameEquals(a, b); err != nil || !got {
		t.Fatalf("equal values: %v %v", got, err)
	}
	if got, err := h.URLTemplateVariableNameEquals(a, c); err != nil || got {
		t.Fatalf("different value: %v %v", got, err)
	}
	for i := 0; i < 256; i++ {
		if got, err := h.URLTemplateVariableNameEquals(a, b); err != nil || !got {
			t.Fatalf("repeat %d: %v %v", i, got, err)
		}
	}
	closed := makeValue("closed")
	closed.Close()
	if _, err := h.URLTemplateVariableNameEquals(closed, a); !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("closed lhs: %v", err)
	}
	h2, err := Open("/System/Library/Frameworks/Foundation.framework/Foundation")
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := h2.NewURLTemplateVariableName("foreign")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.URLTemplateVariableNameEquals(foreign, a); !errors.Is(err, swiftcall.ErrForeignHandle) {
		t.Fatalf("foreign lhs: %v", err)
	}
	foreign.Close()
	h2.Close()
	h.Close()
	if _, err := h.URLTemplateVariableNameEquals(a, b); !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("closed library: %v", err)
	}
	t.Log("variablename equality complete")
}
