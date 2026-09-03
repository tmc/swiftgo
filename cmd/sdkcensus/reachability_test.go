package main

import "testing"

func TestReachabilityFor(t *testing.T) {
	tests := []struct {
		reason string
		want   bool
	}{
		{"emit-into-client: body is emitted into the client; no ABI symbol exists to call", false},
		{"unavailable on macOS", false},
		{"deinitializer is not callable from Go", false},
		{"no-symbol: $s7SwiftUI4TextV", false},
		{"not a function; only functions are bound", false},
		{"noreturn result: a Never-typed getter does not return; no call plan can read a result", false},
		{"owned value property: getter symbol $s6Vision15NormalizedPointV1xSdvg did not probe: symbol not found", true},
		{"unsupported property type", true},
		{"generic-runtime: witness table", true},
		{"receiver method is ambiguous or unsupported", true},
		{"", true},
	}
	for _, tt := range tests {
		got, basis := reachabilityFor(tt.reason)
		if got != tt.want {
			t.Errorf("reachabilityFor(%q) = %v (%s), want %v", tt.reason, got, basis, tt.want)
		}
		if basis == "" {
			t.Errorf("reachabilityFor(%q): empty basis", tt.reason)
		}
	}
}
