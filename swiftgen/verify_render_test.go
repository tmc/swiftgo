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
// Swift's Double.description prints fixed notation between 1e-4 and 2^53
// and exponent notation outside it, so a renderer that stays fixed
// everywhere disagrees with the Swift it is compared against for every
// value past either end.
//
// The upper end is 2^53 and not 1e16: 2^53 is 9007199254740992, inside the
// decade below 1e16, so a sweep of powers of ten reads the boundary as 1e16
// and steps over it. Swift prints 9.9e15 as "9.9e+15" where a 1e16 bound
// renders it "9900000000000000.0". Both ends were read off Swift itself,
// and 'g' is not the fix, since it holds fixed notation until 1e21.
func TestSwiftFloatExponentBand(t *testing.T) {
	g := &Generator{Module: "TestMod"}
	out, err := g.emitPackage("p", &Result{Bound: []Binding{{GoName: "Width", SwiftName: "width", Symbol: "s1", Result: "float64"}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"func swiftFloat(v float64) string {",
		"if a := math.Abs(v); v != 0 && (a > 1<<53 || a < 1e-4) {",
		"return strconv.FormatFloat(v, 'e', -1, 64)",
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("emitted package does not render Doubles the way Swift does: missing %q", want)
		}
	}
}

// TestSwiftFloat32ExponentBand pins the band swiftFloat32 switches notation
// in. Float's band is not Double's: Swift's Float.description prints fixed
// notation only between 1e-4 and 1<<24, where a Float's ulp is still below 1,
// and exponent notation outside it. Both ends were read off Swift itself over
// a dense sweep of Float bit patterns: 16777216 prints as "16777216.0" and
// the very next Float as "1.6777218e+07". The comparison is made in float32
// because the nearest Float to 1e-4 is below 1e-4 as a Double while Swift
// still prints it as "0.0001", and 'g' is not the fix, since it holds fixed
// notation until 1e21.
func TestSwiftFloat32ExponentBand(t *testing.T) {
	g := &Generator{Module: "TestMod"}
	opt, reason := g.optionalShape("Float?", "Float")
	if reason != "" {
		t.Fatal(reason)
	}
	out, err := g.emitPackage("p", &Result{Bound: []Binding{{GoName: "Width", SwiftName: "width", Symbol: "s1", ResultShape: opt}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"func swiftFloat32(v float32) string {",
		"if a := float32(math.Abs(f)); v != 0 && (a > 1<<24 || a < 1e-4) {",
		"return strconv.FormatFloat(f, 'e', -1, 32)",
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("emitted package does not render Floats the way Swift does: missing %q", want)
		}
	}
}

// TestSwiftSIMD4FloatExponentBand pins the same band per lane. A SIMD4<Float>
// lane renders exactly as a bare Float does, exponent notation included, so a
// renderer that holds every lane in fixed notation disagrees with Swift for
// any vector carrying a lane past either end of the band.
func TestSwiftSIMD4FloatExponentBand(t *testing.T) {
	g := &Generator{Module: "TestMod"}
	out, err := g.emitPackage("p", &Result{Bound: []Binding{{GoName: "Axes", SwiftName: "axes", Symbol: "s1",
		ResultShape: shape{kind: shapeVector}}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"func swiftSIMD4Float(v [4]float32) string {",
		"case lane != 0 && (float32(math.Abs(f)) > 1<<24 || float32(math.Abs(f)) < 1e-4):",
		"parts[i] = strconv.FormatFloat(f, 'e', -1, 32)",
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("emitted package does not render SIMD4<Float> lanes the way Swift does: missing %q", want)
		}
	}
}
