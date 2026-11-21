package swiftcall

import (
	"math"
	"testing"
)

func FuzzPlanRegisterPlacement(f *testing.F) {
	for _, seed := range [][4]int{
		{0, 0, 0, 0},
		{6, 2, 2, 2},
		{7, 2, 3, 2},
		{0, 1, 0, -1},
		{math.MaxInt, 1, 0, 0},
		{math.MinInt, 1, 0, 0},
	} {
		f.Add(seed[0], seed[1], seed[2], seed[3])
	}
	f.Fuzz(func(t *testing.T, argReg, argCount, resultReg, resultCount int) {
		p := Plan{
			Symbol: "$sProbe",
			Args:   []ArgSpec{{Kind: KindInt, Width: 8, Align: 8, Reg: argReg, Stack: -1, Count: argCount}},
			Result: ResultSpec{Kind: ResultInt, Reg: resultReg, Count: resultCount},
		}
		fits := func(reg, count, registers int) bool {
			if count == 0 {
				count = 1
			}
			return count >= 1 && count <= 4 && reg >= 0 && reg <= registers-count
		}
		want := fits(argReg, argCount, 8) && fits(resultReg, resultCount, 4)
		if err := p.Validate(); (err == nil) != want {
			t.Fatalf("Validate with argument (%d, %d) and result (%d, %d) = %v, want accepted = %t",
				argReg, argCount, resultReg, resultCount, err, want)
		}
	})
}
