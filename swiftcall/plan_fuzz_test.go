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

func FuzzPlanStackPlacement(f *testing.F) {
	f.Add(0, 1, 1, 2, false)
	f.Add(0, 2, 1, 1, false)
	f.Add(504, 8, 503, 1, false)
	f.Add(512, 8, 0, 8, false)
	f.Add(math.MaxInt, 8, 0, 1, false)
	f.Add(0, 8, 8, 8, true)
	f.Fuzz(func(t *testing.T, first, firstWidth, second, secondWidth int, hiddenInOut bool) {
		slot := func(offset, width int) ArgSpec {
			return ArgSpec{Kind: KindInt, Width: width, Align: width,
				Reg: -1, Stack: offset / 8, StackByte: offset % 8}
		}
		hidden := regArg(KindInt, 0)
		hidden.InOut = hiddenInOut
		p := Plan{Symbol: "$sProbe", Args: []ArgSpec{slot(first, firstWidth), slot(second, secondWidth)}, Hidden: []ArgSpec{hidden}}
		fits := func(offset, width int) bool {
			switch width {
			case 1, 2, 4, 8:
				return offset >= 0 && offset <= 512-width && offset%width == 0
			}
			return false
		}
		want := !hiddenInOut && fits(first, firstWidth) && fits(second, secondWidth) &&
			(first+firstWidth <= second || second+secondWidth <= first)
		if err := p.Validate(); (err == nil) != want {
			t.Fatalf("Validate stack (%d, %d), (%d, %d), hidden inout %t = %v, want accepted = %t",
				first, firstWidth, second, secondWidth, hiddenInOut, err, want)
		}
	})
}
