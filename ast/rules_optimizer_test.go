package ast

import (
	"testing"
)

func TestOptimizerParameterShadowingRule(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "Shadow gradient",
			input:    "var gradient = gradient",
			expected: "var g = gradient",
		},
		{
			name:     "Shadow state",
			input:    "var state = state",
			expected: "var s = state",
		},
		{
			name:     "No shadow",
			input:    "var x = y",
			expected: "var x = y",
		},
	}

	rule := OptimizerParameterShadowingRule()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create context for mapping
			tc := NewTypeContext()
			// Set types for shadowed vars
			tc.SetVar("gradient", TypeArray)

			// Using ApplyRules to simulate the transformation
			// We need to wrap input in a dummy node or parse it
			// For simplicity we just construct nodes or verify match/apply logic manually
			// But using ApplyRules with a parsed stmt is better.

			// Simple manually constructed AST node for "var gradient = gradient"
			// This is tricky without a parser.
			// Let's rely on standard testing pattern if possible.
			// Since we don't have easy parser access in this test pkg without import cycle or copying,
			// we will construct the Node manually relative to what the Rule expects.

			var decl *VarDecl
			if tt.input == "var gradient = gradient" {
				decl = &VarDecl{
					Name:  &Identifier{Name: "gradient"},
					Value: &Identifier{Name: "gradient"},
				}
			} else if tt.input == "var state = state" {
				decl = &VarDecl{
					Name:  &Identifier{Name: "state"},
					Value: &Identifier{Name: "state"},
				}
			} else {
				decl = &VarDecl{
					Name:  &Identifier{Name: "x"},
					Value: &Identifier{Name: "y"},
				}
			}

			// Apply rule
			res := rule.Apply(decl)

			// Verify result
			if v, ok := res.(*VarDecl); ok {
				if v.Name.Name != "g" && v.Name.Name != "s" && v.Name.Name != "x" {
					t.Errorf("Unexpected variable name: %s", v.Name.Name)
				}

				if tt.name == "Shadow gradient" && v.Name.Name != "g" {
					t.Errorf("Expected 'g', got '%s'", v.Name.Name)
				}
			}
		})
	}
}

func TestOptimizerFieldScalarRule(t *testing.T) {
	tests := []struct {
		name     string
		input    *SelectorExpr
		expected string
	}{
		{
			name: "o.learningRate",
			input: &SelectorExpr{
				X:   &Identifier{Name: "o"},
				Sel: &Identifier{Name: "learningRate"},
			},
			expected: "LearningRate",
		},
		{
			name: "o.weightDecay",
			input: &SelectorExpr{
				X:   &Identifier{Name: "o"},
				Sel: &Identifier{Name: "weightDecay"},
			},
			expected: "WeightDecay",
		},
		{
			name: "other.learningRate", // Should not change if not 'o' or 'self'
			input: &SelectorExpr{
				X:   &Identifier{Name: "other"},
				Sel: &Identifier{Name: "learningRate"},
			},
			expected: "learningRate",
		},
	}

	rule := OptimizerFieldScalarRule()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if rule.Match(tt.input) {
				res := rule.Apply(tt.input)
				if sel, ok := res.(*SelectorExpr); ok {
					if sel.Sel.Name != tt.expected {
						t.Errorf("Expected field '%s', got '%s'", tt.expected, sel.Sel.Name)
					}
				}
			} else if tt.expected != tt.input.Sel.Name {
				t.Errorf("Rule did not match but expected change")
			}
		})
	}
}
