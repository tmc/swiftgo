package swiftruntime_test

import (
	"errors"
	"testing"

	"github.com/tmc/swiftgo/swiftruntime"
)

func TestSwiftErrorFormattingAndUnwrap(t *testing.T) {
	tests := []struct {
		name string
		err  *swiftruntime.SwiftError
		want string
	}{
		{
			name: "nil receiver",
			err:  nil,
			want: "<nil>",
		},
		{
			name: "type name and description",
			err: &swiftruntime.SwiftError{
				Ptr:         0x1000,
				TypeName:    "Mod.MyError",
				Domain:      "Mod.MyError",
				Code:        3,
				Description: "bad input",
			},
			want: "Mod.MyError: bad input",
		},
		{
			name: "domain and description",
			err: &swiftruntime.SwiftError{
				Ptr:         0x1000,
				Domain:      "NSCocoaErrorDomain",
				Code:        260,
				Description: "file not found",
			},
			want: "NSCocoaErrorDomain (260): file not found",
		},
		{
			name: "description only",
			err: &swiftruntime.SwiftError{
				Ptr:         0x1000,
				Description: "something failed",
			},
			want: "something failed",
		},
		{
			name: "type name and domain",
			err: &swiftruntime.SwiftError{
				Ptr:      0x1000,
				TypeName: "Mod.MyError",
				Domain:   "com.example",
				Code:     -7,
			},
			want: "Mod.MyError (com.example -7)",
		},
		{
			name: "type name only",
			err: &swiftruntime.SwiftError{
				Ptr:      0x1000,
				TypeName: "Mod.MyError",
			},
			want: "Mod.MyError",
		},
		{
			name: "domain only",
			err: &swiftruntime.SwiftError{
				Ptr:    0x1000,
				Domain: "com.example",
				Code:   42,
			},
			want: "com.example (42)",
		},
		{
			name: "pointer only",
			err: &swiftruntime.SwiftError{
				Ptr: 0xdeadbeef,
			},
			want: "swift error at 0xdeadbeef",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.err.Error(); got != tc.want {
				t.Errorf("Error() = %q, want %q", got, tc.want)
			}
			if got := tc.err.Unwrap(); got != nil {
				t.Errorf("Unwrap() = %v, want nil", got)
			}
		})
	}

	if err := swiftruntime.ExtractError(0); err != nil {
		t.Errorf("ExtractError(0) = %v, want nil", err)
	}
	var se *swiftruntime.SwiftError
	err := swiftruntime.ExtractError(0x12345)
	if !errors.As(err, &se) || se.Ptr != 0x12345 {
		t.Fatalf("ExtractError(0x12345) = %v, want *SwiftError with Ptr=0x12345", err)
	}
}
