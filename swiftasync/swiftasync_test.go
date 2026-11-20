package swiftasync

import (
	"errors"
	"strings"
	"testing"
)

func TestPlanValidate(t *testing.T) {
	tests := []struct {
		name    string
		plan    Plan
		wantErr bool
	}{
		{
			name: "void zero args",
			plan: Plan{Symbol: "f", Args: 0, Result: ResultVoid},
		},
		{
			name: "word eight args",
			plan: Plan{Symbol: "f", Args: MaxArgs, Result: ResultWord, Throws: true, Self: true},
		},
		{
			name: "string eight args",
			plan: Plan{Symbol: "f", Args: MaxArgs, Result: ResultString, Throws: true, Self: true},
		},
		{
			name: "indirect seven args",
			plan: Plan{Symbol: "f", Args: MaxArgs - 1, Result: ResultIndirect, Throws: true},
		},
		{
			name: "direct two words",
			plan: Plan{Symbol: "f", Args: 1, Result: ResultDirect, ResultWords: 2},
		},
		{
			name: "direct four words",
			plan: Plan{Symbol: "f", Args: 1, Result: ResultDirect, ResultWords: MaxResultWords, Throws: true},
		},
		{
			name: "direct floats and float args",
			plan: Plan{Symbol: "f", Args: 1, FloatArgs: MaxFloatArgs, Result: ResultDirect, ResultWords: 1, ResultFloats: MaxResultFloats},
		},
		{
			name:    "negative args",
			plan:    Plan{Symbol: "f", Args: -1, Result: ResultWord},
			wantErr: true,
		},
		{
			name:    "nine args exceeds register limit",
			plan:    Plan{Symbol: "f", Args: MaxArgs + 1, Result: ResultWord},
			wantErr: true,
		},
		{
			name:    "negative float args",
			plan:    Plan{Symbol: "f", FloatArgs: -1, Result: ResultVoid},
			wantErr: true,
		},
		{
			name:    "nine float args exceeds register limit",
			plan:    Plan{Symbol: "f", FloatArgs: MaxFloatArgs + 1, Result: ResultVoid},
			wantErr: true,
		},
		{
			name:    "indirect with eight args needs nine registers",
			plan:    Plan{Symbol: "f", Args: MaxArgs, Result: ResultIndirect},
			wantErr: true,
		},
		{
			name:    "word with ResultWords set",
			plan:    Plan{Symbol: "f", Result: ResultWord, ResultWords: 1},
			wantErr: true,
		},
		{
			name:    "string with ResultFloats set",
			plan:    Plan{Symbol: "f", Result: ResultString, ResultFloats: 1},
			wantErr: true,
		},
		{
			name:    "direct with zero words and zero floats",
			plan:    Plan{Symbol: "f", Result: ResultDirect},
			wantErr: true,
		},
		{
			name:    "direct with five words",
			plan:    Plan{Symbol: "f", Result: ResultDirect, ResultWords: MaxResultWords + 1},
			wantErr: true,
		},
		{
			name:    "direct with five floats",
			plan:    Plan{Symbol: "f", Result: ResultDirect, ResultFloats: MaxResultFloats + 1},
			wantErr: true,
		},
		{
			name:    "unknown result kind",
			plan:    Plan{Symbol: "f", Args: 0, Result: ResultKind(99)},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.plan.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Plan.Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestResultKindString(t *testing.T) {
	tests := []struct {
		kind ResultKind
		want string
	}{
		{ResultVoid, "void"},
		{ResultWord, "word"},
		{ResultIndirect, "indirect"},
		{ResultString, "string"},
		{ResultDirect, "direct"},
		{ResultKind(42), "ResultKind(42)"},
	}
	for _, tt := range tests {
		if got := tt.kind.String(); got != tt.want {
			t.Errorf("ResultKind(%d).String() = %q, want %q", tt.kind, got, tt.want)
		}
	}
}

func TestErrorFormattingAndUnwrap(t *testing.T) {
	sentinel := errors.New("inner")
	e := &Error{
		Symbol:      "op",
		TypeName:    "Mod.Boom",
		Description: "failed cleanly",
		Ptr:         0x1234,
		wrapped:     sentinel,
	}
	if !errors.Is(e, sentinel) {
		t.Fatal("Error.Unwrap did not expose wrapped error")
	}
	if got := e.Error(); !strings.Contains(got, "Mod.Boom") || !strings.Contains(got, "failed cleanly") {
		t.Fatalf("Error.Error() = %q, want type and description", got)
	}
	fallback := &Error{Symbol: "op", Ptr: 0xbeef}
	if got := fallback.Error(); !strings.Contains(got, "0xbeef") {
		t.Fatalf("fallback Error.Error() = %q, want pointer hex", got)
	}
}
