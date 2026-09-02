package swiftgo

import (
	"strings"
	"testing"
)

func TestTranslateLine(t *testing.T) {
	tr := NewTranslator()

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "Variable decl with type",
			input:    "let f: Float = 1.5",
			expected: "var f float32 = 1.5",
		},
		{
			name:     "Simple assignment",
			input:    "let x = 42",
			expected: "x := 42",
		},
		{
			name:     "Function call renaming",
			input:    "zeros([1, 2])",
			expected: "mlx.Zeros([]int{1, 2}, mlx.Float32)",
		},
		// Type-specific label handling for MLXArray constructors
		{
			name:     "MLXArray int64 scalar label",
			input:    "let a2 = MLXArray(int64: 500)",
			expected: "a2 := mlx.NewArrayFromScalar(500, mlx.Int64)",
		},
		{
			name:     "MLXArray int64 array label",
			input:    "let a4 = MLXArray(int64: [1, 2, 3])",
			expected: "a4 := mlx.NewArray([]int64{1, 2, 3})",
		},
		{
			name:     "MLXArray int64 range label",
			input:    "let a6 = MLXArray(int64: 0 ..< 12)",
			expected: "a6 := mlx.Arange(float64(0), float64(12), 1.0, mlx.Int64)",
		},
		// Add more tests as features are stabilized
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := strings.TrimSpace(tr.TranslateLine(tt.input))
			got = normalizeSpace(got)
			expected := normalizeSpace(tt.expected)
			if got != expected {
				t.Errorf("TranslateLine(%q) = %q, want %q", tt.input, got, tt.expected)
			}
		})
	}
}

func TestTranslatePostfixRange(t *testing.T) {
	tr := NewTranslator()
	tr.SetArrayVar("a")

	tests := []struct {
		name     string
		input    string
		contains string
	}{
		{
			name:     "positive postfix range",
			input:    "let s = a[1 ..< 2, ..<3, 3...]",
			contains: "mlx.From(3)",
		},
		{
			name:     "negative postfix range",
			input:    "let s = a[-2 ..< -1, ..<(-3), (-3)...]",
			contains: "mlx.From(-3)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := strings.TrimSpace(tr.TranslateBody(tt.input))
			if !strings.Contains(got, tt.contains) {
				t.Errorf("TranslateBody(%q) = %q, want to contain %q", tt.input, got, tt.contains)
			}
		})
	}
}

func normalizeSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
