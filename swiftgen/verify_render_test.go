package swiftgen

import (
	"strings"
	"testing"
)

// TestVerifyRender pins how a verify helper renders its answer: a float
// goes through swiftFloat so that a CGFloat-typed 9 compares equal to the
// "9.0" Swift prints, which fmt.Sprint's "9" did not (SrxTimed.doubleWidth,
// found by TestGenerateFixture on the symres+typelower join).
func TestVerifyRender(t *testing.T) {
	tests := []struct {
		goType string
		want   string
	}{
		{"float64", "swiftFloat(got)"},
		{"float32", "swiftFloat32(got)"},
		{"int", "fmt.Sprint(got)"},
		{"string", "fmt.Sprint(got)"},
		{"bool", "fmt.Sprint(got)"},
	}
	for _, tt := range tests {
		if got := verifyRender(tt.goType); got != tt.want {
			t.Errorf("verifyRender(%q) = %q, want %q", tt.goType, got, tt.want)
		}
	}
}

// TestSwiftFloatExponentBand pins the band swiftFloat switches notation in.
// Swift's Double.description prints fixed notation only between 1e-4 and
// 1e16 and exponent notation outside it, so a renderer that stays fixed
// everywhere disagrees with the Swift it is compared against for every
// value past either end: 1e16 prints as "1e+16" in Swift and as
// "10000000000000000.0" under 'f'. Both ends were read off Swift itself,
// and 'g' is not the fix, since it holds fixed notation until 1e21.
func TestSwiftFloatExponentBand(t *testing.T) {
	g := &Generator{Module: "TestMod"}
	out, err := g.emitPackage("p", &Result{Bound: []Binding{{GoName: "Width", SwiftName: "width", Symbol: "s1", Result: "float64"}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"func swiftFloat(v float64) string {",
		"if a := math.Abs(v); v != 0 && (a >= 1e16 || a < 1e-4) {",
		"return strconv.FormatFloat(v, 'e', -1, 64)",
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("emitted package does not render Doubles the way Swift does: missing %q", want)
		}
	}
}
