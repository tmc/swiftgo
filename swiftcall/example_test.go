package swiftcall_test

import (
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
)

func ExamplePlan_Validate() {
	plan := swiftcall.Plan{
		Symbol: "$s4Math3addyS2i_SitF",
		Self:   swiftcall.SelfNone,
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	fmt.Println(plan.Validate() == nil)
	// Output:
	// true
}

func ExampleShape_NeedsStub() {
	freeFn := swiftcall.Shape{Self: swiftcall.SelfNone}
	method := swiftcall.Shape{Self: swiftcall.SelfPointer, Throws: true}
	fmt.Println(freeFn.NeedsStub(), method.NeedsStub())
	// Output:
	// false true
}
