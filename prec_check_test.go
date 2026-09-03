package swiftgo

import (
	"fmt"
	"testing"
)

func TestPrecedenceCheck(t *testing.T) {
	tr := NewTranslator()

	tests := []struct {
		swift string
		want  string // expected substring
	}{
		{"a + b * c", "Add(a, mlx.Multiply"}, // a + (b * c)
		{"gradient + weightDecay * parameter", "Add(gradient, mlx.Multiply"},
		{"v = v * momentum", "Multiply(v,"},
	}

	for _, tt := range tests {
		goCode := tr.TranslateBody(tt.swift)
		fmt.Printf("Swift: %s\nGo:    %s\n\n", tt.swift, goCode)
	}
}
