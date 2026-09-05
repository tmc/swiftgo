// Copyright 2026 The swiftgo Authors. All rights reserved.

package swiftgen

import (
	"strings"
	"testing"
)

// TestVerifyMathImportFollowsRenderedBody pins the math import to what the
// generated file actually spells rather than to what its bindings suggest.
//
// packageUsesFloatTest answers "does any binding take a float", but math is
// spelled only by sampleGoFloat, and only from sample index 4 on (math.Inf,
// then the NaN bit pattern). A package whose float rows all draw low sample
// indices therefore imports math and never uses it, and Go refuses to build
// it. That is not hypothetical: Symbols emitted
//
//	func (lib *Handle) SymbolEffectOptionsSpeed(a float64) (...)
//
// and its generated test failed with `"math" imported and not used`, so its
// hash differential had never once executed. The failure is invisible to the
// generator's own tests because it lives in the produced package.
//
// The assertion below is the biconditional, not the one direction that
// happened to break: importing math without using it does not compile, and
// using math without importing it does not compile either.
func TestVerifyMathImportFollowsRenderedBody(t *testing.T) {
	floatArg := Binding{
		GoName:    "Speed",
		SwiftName: "speed",
		Symbol:    "$s7Symbols5speedyyAA0A6EffectVSdF",
		Params:    []string{"float64"},
		Labels:    []string{""},
		Result:    "float64",
	}

	for _, tt := range []struct {
		name  string
		bound []Binding
	}{
		{"no binding takes a float", nil},
		{"a float binding whose rows spell no math", []Binding{floatArg}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			g := Generator{Module: "M"}
			src, err := g.emitVerify("m", tt.bound, nil)
			if err != nil {
				t.Fatal(err)
			}
			body := string(src)
			imported := strings.Contains(body, "\t\"math\"\n")
			used := strings.Contains(body, "math.")
			if imported != used {
				verb := "imports math without using it"
				if used {
					verb = "uses math. without importing it"
				}
				t.Errorf("generated package %s; neither compiles", verb)
			}
		})
	}
}
