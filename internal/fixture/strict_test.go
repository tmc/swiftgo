package fixture

import "testing"

// stubTB records whether Fatalf or Skipf was called. It stands in for a real
// *testing.T so both branches of SkipOrFail can be observed: a test that only
// ever reaches the skip branch is not evidence that strict mode works.
//
// The embedded testing.TB is nil; only the three methods SkipOrFail calls are
// implemented, and any other call panics rather than passing silently.
type stubTB struct {
	testing.TB
	fatal, skip bool
}

func (s *stubTB) Helper()               {}
func (s *stubTB) Fatalf(string, ...any) { s.fatal = true }
func (s *stubTB) Skipf(string, ...any)  { s.skip = true }

func TestSkipOrFail(t *testing.T) {
	tests := []struct {
		name       string
		allowSkip  string
		wantStrict bool
		wantFatal  bool
		wantSkip   bool
	}{
		{name: "default is strict", allowSkip: "", wantStrict: true, wantFatal: true},
		{name: "opt out permits skip", allowSkip: "1", wantStrict: false, wantSkip: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("SWIFTGO_ALLOW_SKIP", tt.allowSkip)
			if got := Strict(); got != tt.wantStrict {
				t.Errorf("Strict() = %v, want %v", got, tt.wantStrict)
			}
			s := &stubTB{}
			SkipOrFail(s, "%s unavailable; searched %v", "CryptoKit", []string{"/nowhere"})
			if s.fatal != tt.wantFatal {
				t.Errorf("fatal = %v, want %v", s.fatal, tt.wantFatal)
			}
			if s.skip != tt.wantSkip {
				t.Errorf("skip = %v, want %v", s.skip, tt.wantSkip)
			}
		})
	}
}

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
