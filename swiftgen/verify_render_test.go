package swiftgen

import "testing"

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
		{"float32", "swiftFloat(float64(got))"},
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
