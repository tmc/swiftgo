//go:build darwin

package fixture

import "testing"

func TestFindInterface(t *testing.T) {
	tests := []struct {
		name   string
		module string
		wantOK bool
	}{
		// CryptoKit ships in every macOS SDK that swiftgo targets.
		{name: "present", module: "CryptoKit", wantOK: true},
		{name: "absent", module: "NoSuchFrameworkForSwiftgo", wantOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, searched, ok := FindInterface(tt.module)
			if len(searched) == 0 {
				t.Fatalf("FindInterface(%q) searched no roots", tt.module)
			}
			if ok != tt.wantOK {
				t.Fatalf("FindInterface(%q) ok = %v, want %v; searched %v", tt.module, ok, tt.wantOK, searched)
			}
			if ok && p == "" {
				t.Errorf("FindInterface(%q) reported ok with an empty path", tt.module)
			}
			if !ok && p != "" {
				t.Errorf("FindInterface(%q) returned path %q with ok=false", tt.module, p)
			}
		})
	}
}
