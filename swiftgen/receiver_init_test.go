package swiftgen

import (
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

func TestReceiverInitWords(t *testing.T) {
	tests := []struct {
		name string
		plan swiftcall.Plan
		want int
		fail bool
	}{
		{
			name: "no direct result",
			want: 0,
		},
		{
			name: "one integer result",
			plan: swiftcall.Plan{Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt}},
			want: 1,
		},
		{
			name: "three integer results",
			plan: swiftcall.Plan{Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Count: 3}},
			want: 3,
		},
		{
			name: "float result",
			plan: swiftcall.Plan{Result: swiftcall.ResultSpec{Kind: swiftcall.ResultFloat}},
			fail: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := receiverInitWords(false, test.plan)
			if test.fail {
				if err == nil {
					t.Fatalf("receiverInitWords(%+v) = %d, nil; want error", test.plan.Result, got)
				}
				return
			}
			if err != nil || got != test.want {
				t.Fatalf("receiverInitWords(%+v) = %d, %v; want %d, nil", test.plan.Result, got, err, test.want)
			}
		})
	}
}
