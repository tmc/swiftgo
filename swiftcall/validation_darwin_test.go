//go:build darwin && arm64

package swiftcall

import "testing"

// TestCallIndirectValidation covers every argument-contract rejection
// CallIndirect makes, and the legal edges next to them: zero arguments with no
// argument block at all, and the maximum of seven.
func TestCallIndirectValidation(t *testing.T) {
	// add(_:_:) ignores anything past its two arguments, so it stands in for a
	// valid target in the cases that are meant to reach the trampoline.
	addSym := getSymbol(t, libPath, "$s12swiftfixture3addyS2i_SitF")
	var args [maxArguments]uintptr
	args[0], args[1] = 3, 4

	tests := []struct {
		name      string
		fn        uintptr
		args      *[maxArguments]uintptr
		arguments int
		want      string
	}{
		{"nil fn", 0, &args, 2, "nil Swift target"},
		{"negative arguments", addSym, &args, -1, "swiftcall supports 0 to 7 arguments"},
		{"too many arguments", addSym, &args, maxArguments + 1, "swiftcall supports 0 to 7 arguments"},
		{"nil args with arguments", addSym, nil, 1, "nil arguments pointer"},
		{"nil args with zero arguments", addSym, nil, 0, ""},
		{"maximum arguments", addSym, &args, maxArguments, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, _, _, err := CallIndirect(tt.fn, 0, 0, tt.args, tt.arguments)
			if tt.want == "" {
				if err != nil {
					t.Fatalf("CallIndirect: unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("CallIndirect: got nil error, want %q", tt.want)
			}
			if err.Error() != tt.want {
				t.Errorf("CallIndirect: got %q, want %q", err.Error(), tt.want)
			}
		})
	}
}
