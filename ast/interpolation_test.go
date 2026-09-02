package ast

import (
	"testing"
)

func TestReplaceSwiftInterpolations(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "simple interpolation",
			input:    `"Value: \(value)"`,
			expected: `"Value: %v"`,
		},
		{
			name:     "nested parentheses - formatted()",
			input:    `"Time per iteration \(timePerIteration.formatted()) ms"`,
			expected: `"Time per iteration %v ms"`,
		},
		{
			name:     "multiple nested parens",
			input:    `"Result: \(obj.method(a, b).another())"`,
			expected: `"Result: %v"`,
		},
		{
			name:     "multiple interpolations",
			input:    `"x=\(x), y=\(y)"`,
			expected: `"x=%v, y=%v"`,
		},
		{
			name:     "deeply nested",
			input:    `"Value: \(a.b(c.d(e)))"`,
			expected: `"Value: %v"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ReplaceSwiftInterpolations(tt.input, func(content string) string {
				return "%v"
			})
			if result != tt.expected {
				t.Errorf("ReplaceSwiftInterpolations() = %q, want %q", result, tt.expected)
			}
		})
	}
}
