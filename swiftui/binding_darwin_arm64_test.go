//go:build darwin && arm64

package swiftui

import (
	"strings"
	"testing"
)

// TestInitBindingCompletes pins the completeness invariant: after initBinding
// returns nil there is no observable half-initialized state. Every capability
// the binding path later assumes must already be established.
func TestInitBindingCompletes(t *testing.T) {
	if err := initBinding(); err != nil {
		t.Fatalf("initBinding() = %v, want nil", err)
	}
	if callocFn == nil {
		t.Error("callocFn is nil after successful initBinding")
	}
	if freeFn == nil {
		t.Error("freeFn is nil after successful initBinding")
	}
	if bindingDeallocFn == 0 {
		t.Error("bindingDeallocFn is 0 after successful initBinding")
	}
	if bindingContextMetadata.kind == 0 {
		t.Error("bindingContextMetadata.kind is 0 after successful initBinding")
	}
	if bindingContextDestroyTrampolineAddr == 0 {
		t.Error("bindingContextDestroyTrampolineAddr is 0 after successful initBinding")
	}
	isa, err := bindingContextISA()
	if err != nil || isa == 0 {
		t.Errorf("bindingContextISA() = %#x, %v, want nonzero, nil", isa, err)
	}
}

// TestInitBindingRefuses drives the real refusal path by pointing initBinding
// at libraries that cannot be opened. It asserts that the refusal is named and
// that no value derived from the zero-kind metadata record is published.
func TestInitBindingRefuses(t *testing.T) {
	tests := []struct {
		name    string
		system  string
		swift   string
		wantSub string
	}{
		{"libSystem", "/nonexistent/libSystem.B.dylib", libSwiftCorePath, "libSystem"},
		{"libswiftCore", libSystemPath, "/nonexistent/libswiftCore.dylib", "libswiftCore"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			restore := resetBindingState(t)
			defer restore()

			libSystemPath, libSwiftCorePath = tt.system, tt.swift

			err := initBinding()
			if err == nil {
				t.Fatal("initBinding() = nil, want refusal")
			}
			if !strings.Contains(err.Error(), tt.wantSub) {
				t.Errorf("initBinding() = %v, want error naming %q", err, tt.wantSub)
			}
			if !strings.HasPrefix(err.Error(), "swiftui: binding init: ") {
				t.Errorf("initBinding() = %v, want a swiftui: binding init: prefix", err)
			}
			if bindingContextMetadata.kind != 0 {
				t.Errorf("bindingContextMetadata.kind = %#x after refusal, want 0", bindingContextMetadata.kind)
			}
			// The whole point: nothing derived from the zeroed metadata
			// record may reach Swift.
			if isa, err := bindingContextISA(); err == nil || isa != 0 {
				t.Errorf("bindingContextISA() = %#x, %v, want 0 and a refusal", isa, err)
			}
			if cell, err := bindingCellNew(1); err == nil || cell != 0 {
				t.Errorf("bindingCellNew() = %#x, %v, want 0 and a refusal", cell, err)
			}
		})
	}
}

// resetBindingState returns initBinding's inputs to their pre-init values so a
// test can drive initialization again, and returns a function that restores
// the process to a fully initialized state.
func resetBindingState(t *testing.T) func() {
	t.Helper()
	bindingMu.Lock()
	savedSystem, savedSwift := libSystemPath, libSwiftCorePath
	savedLib, savedCalloc, savedFree := libSystem, callocFn, freeFn
	savedDealloc, savedMeta := bindingDeallocFn, bindingContextMetadata
	libSystem, callocFn, freeFn = 0, nil, nil
	bindingDeallocFn = 0
	bindingContextMetadata = swiftgoBindingMetadata{}
	bindingMu.Unlock()

	return func() {
		bindingMu.Lock()
		libSystemPath, libSwiftCorePath = savedSystem, savedSwift
		libSystem, callocFn, freeFn = savedLib, savedCalloc, savedFree
		bindingDeallocFn, bindingContextMetadata = savedDealloc, savedMeta
		bindingMu.Unlock()
		if savedMeta.kind == 0 {
			if err := initBinding(); err != nil {
				t.Fatalf("restoring binding state: %v", err)
			}
		}
	}
}
