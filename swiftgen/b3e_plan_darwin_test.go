//go:build darwin

package swiftgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
)

// TestB3eVariadicPlan pins what a variadic parameter lowers to. A Swift
// variadic is not a C variadic: Swift builds an Array at the call site and the
// callee takes that one Array, so the plan below is an Array's plan — one
// integer register — and the register after a variadic is the next one, not
// the one a two-word or a spread-out lowering would leave.
//
// The symbol is the part that is not the Array's. An Array parameter mangles
// as SaySiG and a variadic of the same element as Sid, and the two name
// different declarations. TestB3eVariadicSymbolIsNotTheArraySymbol requires
// the difference to be real in the image, not just in the string.
func TestB3eVariadicPlan(t *testing.T) {
	res, _ := generate(t)
	plans := make(map[string]Binding)
	for _, b := range res.Bound {
		plans[b.GoName] = b
	}

	tests := []struct {
		name    string
		binding string
		symbol  string
		regs    []int
	}{
		{
			name:    "a lone variadic takes one integer register",
			binding: "B3exFoldVariadic",
			symbol:  "$s12swiftfixture16b3exFoldVariadicyS2id_tF",
			regs:    []int{0},
		},
		{
			name:    "a labelled variadic is the same shape",
			binding: "B3exFoldLabelled",
			symbol:  "$s12swiftfixture16b3exFoldLabelled6valuesS2dd_tF",
			regs:    []int{0},
		},
		{
			// The discriminating case. If a variadic occupied
			// anything other than one integer register, the tail
			// argument would not be in x2.
			name:    "a variadic between two scalars does not move them",
			binding: "B3exMixVariadic",
			symbol:  "$s12swiftfixture15b3exMixVariadic__4tailS2i_SidSitF",
			regs:    []int{0, 1, 2},
		},
		{
			name:    "a variadic argument with an Array result",
			binding: "B3exEchoVariadic",
			symbol:  "$s12swiftfixture16b3exEchoVariadicySaySiGSid_tF",
			regs:    []int{0},
		},
		{
			// The declaration the fixture has carried since B0,
			// refused as a variadic until B3e.
			name:    "the B0 variadic is bound",
			binding: "VariadicSum",
			symbol:  "$s12swiftfixture11variadicSumyS2id_tF",
			regs:    []int{0},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bind, ok := plans[tt.binding]
			if !ok {
				t.Fatalf("%s was not bound", tt.binding)
			}
			if bind.Plan.Symbol != tt.symbol {
				t.Errorf("symbol = %q, want %q", bind.Plan.Symbol, tt.symbol)
			}
			if len(bind.Plan.Args) != len(tt.regs) {
				t.Fatalf("plan has %d arguments, want %d", len(bind.Plan.Args), len(tt.regs))
			}
			for i, reg := range tt.regs {
				a := bind.Plan.Args[i]
				if a.Reg != reg || a.Stack != -1 {
					t.Errorf("argument %d at reg %d stack %d, want reg %d in a register", i, a.Reg, a.Stack, reg)
				}
				if a.Count > 1 {
					t.Errorf("argument %d occupies %d registers, want one", i, a.Count)
				}
			}
		})
	}
}

// TestB3eVariadicSymbolIsNotTheArraySymbol is the oracle for the one thing
// that differs between a variadic and an Array of the same element. Both
// symbols are put to the fixture image's own resolver: the variadic mangling
// must resolve and the Array mangling must not, which is what makes lowering a
// variadic as an Array a link error rather than a silent call to the wrong
// declaration.
func TestB3eVariadicSymbolIsNotTheArraySymbol(t *testing.T) {
	if fixtureLib == "" {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	const (
		variadic = "$s12swiftfixture16b3exFoldVariadicyS2id_tF"
		asArray  = "$s12swiftfixture16b3exFoldVariadicySiSaySiGF"
	)
	if err := fixtureProbe(variadic); err != nil {
		t.Errorf("the variadic symbol %s does not resolve: %v", variadic, err)
	}
	if err := fixtureProbe(asArray); err == nil {
		t.Errorf("the Array mangling %s resolves, so this test discriminates nothing", asArray)
	}
}

// TestB3eVariadicIsCalledWithLooseElements reads the generated differential
// back off disk and requires the Swift side of a variadic case to spell its
// argument the way Swift spells one.
//
// This is the half of the lowering the plan cannot state. Go passes one Array
// either way, but Swift source has no syntax for handing an Array to a
// variadic: f([1, 2, 3]) does not compile, f(1, 2, 3) does, and an empty
// variadic is written by leaving the argument out altogether — including when
// it sits between two other arguments.
func TestB3eVariadicIsCalledWithLooseElements(t *testing.T) {
	_, outDir := generate(t)
	src, err := os.ReadFile(filepath.Join(outDir, "swiftfixture_verify_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	for _, want := range []string{
		`b3exFoldVariadic(3, 14, 25)`,
		`b3exFoldVariadic()`,
		`b3exFoldLabelled(values: 1.25, 1.5)`,
		`b3exMixVariadic(3, 10, 21, 32, tail: 17)`,
		`b3exMixVariadic(3, tail: 17)`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the generated differential does not call Swift as %s", want)
		}
	}
	for _, wrong := range []string{
		`b3exFoldVariadic([`,
		`b3exMixVariadic(3, [`,
		`b3exFoldLabelled(values: [`,
	} {
		if strings.Contains(text, wrong) {
			t.Errorf("the generated differential hands an Array literal to a variadic: %s", wrong)
		}
	}
}
