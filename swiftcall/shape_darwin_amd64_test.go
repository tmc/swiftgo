//go:build darwin && amd64

package swiftcall

import (
	"errors"
	"testing"
)

func TestAMD64RejectsUnsupportedShapes(t *testing.T) {
	word := ArgSpec{Kind: KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}
	wide := word
	wide.Count = 3
	spill := word
	spill.Reg, spill.Stack = -1, 0
	vector := ArgSpec{Kind: KindVector, Width: 16, Align: 16, Reg: 0, Stack: -1}
	for _, tt := range []struct {
		name string
		plan Plan
		args []Arg
	}{
		{"self", Plan{Self: SelfPointer}, nil},
		{"indirect result", Plan{IndirectResult: true}, nil},
		{"throwing", Plan{Throws: true}, nil},
		{"coroutine", Plan{Coroutine: true}, nil},
		{"hidden", Plan{Hidden: []ArgSpec{word}}, nil},
		{"hidden stack", Plan{Hidden: []ArgSpec{spill}}, nil},
		{"three argument words", Plan{Args: []ArgSpec{wide}}, []Arg{Int(1)}},
		{"stack", Plan{Args: []ArgSpec{spill}}, []Arg{Int(1)}},
		{"vector", Plan{Args: []ArgSpec{vector}}, []Arg{Vector(1, 2)}},
		{"multiword result", Plan{Result: ResultSpec{Kind: ResultInt, Count: 2}}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.plan.Symbol = "invalid target"
			if _, err := tt.plan.Execute(1, 0, 0, tt.args); !errors.Is(err, errAMD64Shape) {
				t.Fatalf("Execute error = %v, want %v", err, errAMD64Shape)
			}
		})
	}
}
