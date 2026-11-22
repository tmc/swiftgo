//go:build darwin && arm64

package swiftproto_test

import (
	"fmt"

	"github.com/tmc/swiftgo/swiftproto"
	"github.com/tmc/swiftgo/swiftruntime"
)

func ExampleDefineStruct() {
	rt, err := swiftruntime.Open()
	if err != nil {
		fmt.Println("open:", err)
		return
	}
	defer rt.Close()

	intType, err := rt.TypeByMangledName("Si")
	if err != nil {
		fmt.Println("type:", err)
		return
	}

	st, err := swiftproto.DefineStruct(rt, swiftproto.StructSpec{
		Module: "ExampleMod",
		Name:   "Counter",
		Fields: []swiftproto.Field{
			{Name: "id", Type: intType},
			{Name: "value", Type: intType},
		},
	})
	if err != nil {
		fmt.Println("define:", err)
		return
	}

	fmt.Printf("%s size=%d offsets=%v\n", st.Type().Name(), st.Layout().Size, st.FieldOffsets())
	// Output:
	// ExampleMod.Counter size=16 offsets=[0 8]
}
