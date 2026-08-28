//go:build darwin

package swiftmangle

import (
	"os"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/internal/fixture"
)

// TestDlsymResolvesNominalKind is the check with teeth: the mangling for the
// right nominal kind resolves in a real image, and the other two do not.
func TestDlsymResolvesNominalKind(t *testing.T) {
	tests := []struct {
		image  string
		module string
		name   string
		kind   Nominal
	}{
		{"/System/Library/Frameworks/CryptoKit.framework/CryptoKit", "CryptoKit", "SymmetricKeySize", Struct},
		{"/System/Library/Frameworks/CreateML.framework/CreateML", "CreateML", "MLJob", Class},
		{"/System/Library/Frameworks/CreateML.framework/CreateML", "Algorithms", "EitherSequence", Enum},
	}

	for _, tt := range tests {
		t.Run(tt.module+"."+tt.name, func(t *testing.T) {
			if _, err := os.Stat(tt.image); err != nil {
				fixture.Foreign(t, "%s image unavailable on this host: %v", tt.image, err)
			}
			h, err := dl.Dlopen(tt.image, dl.RTLD_LAZY)
			if err != nil {
				fixture.Foreign(t, "%s did not open on this host: %v", tt.image, err)
			}
			defer dl.Dlclose(h)

			for _, kind := range []Nominal{Struct, Class, Enum} {
				sym, err := MangleMetadataAccessor(tt.module, tt.name, kind, nil)
				if err != nil {
					t.Fatal(err)
				}
				_, err = dl.Dlsym(h, sym)
				if kind == tt.kind {
					if err != nil {
						t.Errorf("%s: want resolved, got %v", sym, err)
					}
				} else if err == nil {
					t.Errorf("%s: resolved, want missing", sym)
				}
			}
		})
	}
}
