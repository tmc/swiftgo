package swiftasync

import "testing"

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
			name: "indirect seven args",
			plan: Plan{Symbol: "f", Args: MaxArgs - 1, Result: ResultIndirect, Throws: true},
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
			name:    "indirect with eight args needs nine registers",
			plan:    Plan{Symbol: "f", Args: MaxArgs, Result: ResultIndirect},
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
