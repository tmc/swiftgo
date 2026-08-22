// Copied into the generated fixture package by the swiftgen tests. These
// calls are the execution half of plan 013: acceptance says a symbol was
// selected, while constructing the value and reading its stored property says
// the selected initializer and getter agree with the Swift declaration.

package swiftfixture

import "testing"

func TestPlan013CompoundBindingsExecute(t *testing.T) {
	tests := []struct {
		name string
		want int
		call func() (int, error)
	}{
		{
			name: "SwiftarrayxTracker.init(id:)/id.getter",
			want: 101,
			call: func() (int, error) {
				v, err := lib.NewSwiftarrayxTracker(101)
				if err != nil {
					return 0, err
				}
				defer v.Close()
				return v.Id()
			},
		},
		{
			name: "SwifterrorxNativeError.code.getter",
			want: 202,
			call: func() (int, error) {
				v, err := lib.NewSwifterrorxNativeError(202)
				if err != nil {
					return 0, err
				}
				defer v.Close()
				return v.Code()
			},
		},
		{
			name: "SwifterrorxLocalizedError.init(code:)/code.getter",
			want: 303,
			call: func() (int, error) {
				v, err := lib.NewSwifterrorxLocalizedError(303)
				if err != nil {
					return 0, err
				}
				defer v.Close()
				return v.Code()
			},
		},
		{
			name: "T2axTracker.init(id:)/id.getter",
			want: 404,
			call: func() (int, error) {
				v, err := lib.NewT2axTracker(404)
				if err != nil {
					return 0, err
				}
				defer v.Close()
				return v.Id()
			},
		},
		{
			name: "T2bxOwnedStorage.init(code:)/code.getter",
			want: 505,
			call: func() (int, error) {
				v, err := lib.NewT2bxOwnedStorage(505)
				if err != nil {
					return 0, err
				}
				defer v.Close()
				return v.Code()
			},
		},
		{
			name: "T2bxAnyValueStorage.init(code:)/code.getter",
			want: 606,
			call: func() (int, error) {
				v, err := lib.NewT2bxAnyValueStorage(606)
				if err != nil {
					return 0, err
				}
				defer v.Close()
				return v.Code()
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := test.call()
			if err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Fatalf("getter = %d, want Swift stored value %d", got, test.want)
			}
		})
	}
}
