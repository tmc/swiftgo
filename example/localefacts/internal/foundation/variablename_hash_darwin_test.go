//go:build darwin && arm64

package foundation

import (
	"errors"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

// TestURLTemplateVariableNameHashGate exercises the accepted hashValue getter
// through the generated handle. Hash values are process-seeded, so this test
// checks the equality invariant and call stability rather than a cross-process
// numeric value.
func TestURLTemplateVariableNameHashGate(t *testing.T) {
	lib, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}

	inputs := []string{"", "世界\x00name", "duplicate", "duplicate", "different"}
	values := make([]*URLTemplateVariableName, 0, len(inputs))
	for _, input := range inputs {
		v, err := lib.NewURLTemplateVariableName(input)
		if err != nil {
			t.Fatalf("construct %q: %v", input, err)
		}
		values = append(values, v)
		got, err := v.Description()
		if err != nil {
			t.Fatalf("description %q: %v", input, err)
		}
		if got != input {
			t.Fatalf("description %q = %q", input, got)
		}
	}
	defer func() {
		for _, v := range values {
			if err := v.Close(); err != nil {
				t.Errorf("close value: %v", err)
			}
		}
	}()

	hashes := make([]int, len(values))
	for i, v := range values {
		hashes[i], err = v.HashValue()
		if err != nil {
			t.Fatalf("hash %d: %v", i, err)
		}
		for j := 0; j < 64; j++ {
			got, err := v.HashValue()
			if err != nil {
				t.Fatalf("repeat hash %d/%d: %v", i, j, err)
			}
			if got != hashes[i] {
				t.Fatalf("repeat hash %d/%d = %d, want %d", i, j, got, hashes[i])
			}
			gotDescription, err := v.Description()
			if err != nil {
				t.Fatalf("repeat description %d/%d: %v", i, j, err)
			}
			if gotDescription != inputs[i] {
				t.Fatalf("repeat description %d/%d = %q, want %q", i, j, gotDescription, inputs[i])
			}
		}
	}
	if hashes[2] != hashes[3] {
		t.Fatalf("equal duplicate hashes = %d,%d", hashes[2], hashes[3])
	}
	if equal, err := lib.URLTemplateVariableNameEquals(values[2], values[3]); err != nil || !equal {
		t.Fatalf("equal duplicate values = %v, %v", equal, err)
	}
	if equal, err := lib.URLTemplateVariableNameEquals(values[2], values[4]); err != nil || equal {
		t.Fatalf("different values = %v, %v", equal, err)
	}

	closed, err := lib.NewURLTemplateVariableName("closed")
	if err != nil {
		t.Fatal(err)
	}
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := closed.HashValue(); !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("closed hash error = %v, want %v", err, swiftcall.ErrClosed)
	}
	if _, err := closed.Description(); !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("closed description error = %v, want %v", err, swiftcall.ErrClosed)
	}

	foreignLib, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := foreignLib.NewURLTemplateVariableName("foreign")
	if err != nil {
		t.Fatal(err)
	}
	if err := foreign.check(lib); !errors.Is(err, swiftcall.ErrForeignHandle) {
		t.Fatalf("foreign handle check = %v, want %v", err, swiftcall.ErrForeignHandle)
	}
	if equal, err := lib.URLTemplateVariableNameEquals(foreign, values[0]); !errors.Is(err, swiftcall.ErrForeignHandle) || equal {
		t.Fatalf("foreign equality = %v, %v", equal, err)
	}
	if err := foreign.Close(); err != nil {
		t.Fatal(err)
	}
	if err := foreignLib.Close(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 256; i++ {
		v, err := lib.NewURLTemplateVariableName("lifetime")
		if err != nil {
			t.Fatalf("lifetime construct %d: %v", i, err)
		}
		got, err := v.Description()
		if err != nil || got != "lifetime" {
			t.Fatalf("lifetime description %d = %q, %v", i, got, err)
		}
		if err := v.Close(); err != nil {
			t.Fatalf("lifetime close %d: %v", i, err)
		}
	}

	savedHash := lib.symURLTemplateVariableNameHashValueGetter
	lib.symURLTemplateVariableNameHashValueGetter = 0
	if _, err := values[0].HashValue(); err == nil {
		t.Fatal("missing hash getter succeeded")
	}
	lib.symURLTemplateVariableNameHashValueGetter = savedHash
	savedDescription := lib.symURLTemplateVariableNameDescriptionGetter
	lib.symURLTemplateVariableNameDescriptionGetter = 0
	if _, err := values[0].Description(); err == nil {
		t.Fatal("missing description getter succeeded")
	}
	lib.symURLTemplateVariableNameDescriptionGetter = savedDescription

	if err := lib.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := values[0].HashValue(); !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("closed library hash error = %v, want %v", err, swiftcall.ErrClosed)
	}
	t.Log("URL.Template.VariableName hash gate complete")
}
