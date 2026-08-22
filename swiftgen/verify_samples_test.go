package swiftgen

import (
	"strings"
	"testing"
)

func TestVerifySamplesValidation(t *testing.T) {
	receiver := ReceiverBinding{
		InitIdentity: "M.Size.init(bitCount: Swift.Int)",
		InitParams:   []string{"int"},
	}
	tests := []struct {
		name    string
		samples *VerifySamples
		wantErr string
	}{
		{
			name: "valid",
			samples: &VerifySamples{Module: "M", Bindings: []BindingSample{{
				Identity: receiver.InitIdentity,
				Source:   "M.Size.bits128/bits256",
				Rows:     [][]int{{128}, {256}},
			}}},
		},
		{name: "wrong module", samples: &VerifySamples{Module: "Other"}, wantErr: "does not match"},
		{name: "empty identity", samples: &VerifySamples{Module: "M", Bindings: []BindingSample{{Source: "x", Rows: [][]int{{1}}}}}, wantErr: "empty identity"},
		{name: "no source", samples: &VerifySamples{Module: "M", Bindings: []BindingSample{{Identity: receiver.InitIdentity, Rows: [][]int{{1}}}}}, wantErr: "no source"},
		{name: "not accepted", samples: &VerifySamples{Module: "M", Bindings: []BindingSample{{Identity: "M.Other.init()", Source: "x", Rows: [][]int{{1}}}}}, wantErr: "match no accepted"},
		{name: "no rows", samples: &VerifySamples{Module: "M", Bindings: []BindingSample{{Identity: receiver.InitIdentity, Source: "x"}}}, wantErr: "no rows"},
		{name: "wrong arity", samples: &VerifySamples{Module: "M", Bindings: []BindingSample{{Identity: receiver.InitIdentity, Source: "x", Rows: [][]int{{1, 2}}}}}, wantErr: "2 arguments, want 1"},
		{name: "duplicate row", samples: &VerifySamples{Module: "M", Bindings: []BindingSample{{Identity: receiver.InitIdentity, Source: "x", Rows: [][]int{{128}, {128}}}}}, wantErr: "repeat row"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := Generator{Module: "M", VerifySamples: tt.samples}
			err := g.validateVerifySamples([]ReceiverBinding{receiver})
			if tt.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestVerifySamplesReplaceGenericReceiverRows(t *testing.T) {
	receiver := ReceiverBinding{
		InitIdentity: "M.Size.init(bitCount: Swift.Int)",
		InitParams:   []string{"int"},
	}
	g := Generator{VerifySamples: &VerifySamples{Bindings: []BindingSample{{
		Identity: receiver.InitIdentity,
		Source:   "M.Size.bits128/bits192/bits256",
		Rows:     [][]int{{128}, {192}, {256}},
	}}}}
	if got := g.receiverSampleRows(receiver); got != 3 {
		t.Fatalf("rows = %d, want 3", got)
	}
	for row, want := range []string{"128", "192", "256"} {
		swift, goLit := g.receiverSample(receiver, row, 0)
		if swift != want || goLit != want {
			t.Errorf("row %d = %q, %q, want %q twice", row, swift, goLit, want)
		}
	}
}
