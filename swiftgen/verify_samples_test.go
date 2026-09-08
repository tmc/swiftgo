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
		{name: "both rows and string rows", samples: &VerifySamples{Module: "M", Bindings: []BindingSample{{Identity: receiver.InitIdentity, Source: "x", Rows: [][]int{{128}}, StringRows: [][]string{{"a"}}}}}, wantErr: "specify both rows and string_rows"},
		{name: "string rows wrong type", samples: &VerifySamples{Module: "M", Bindings: []BindingSample{{Identity: receiver.InitIdentity, Source: "x", StringRows: [][]string{{"a"}}}}}, wantErr: "have Go type int, want string"},
		{
			name: "string rows valid",
			samples: &VerifySamples{Module: "M", Bindings: []BindingSample{{
				Identity:   "M.Key.init(pem: Swift.String)",
				Source:     "valid PEM",
				StringRows: [][]string{{"row1"}, {"row2"}},
			}}},
		},
		{
			name: "string rows duplicate row",
			samples: &VerifySamples{Module: "M", Bindings: []BindingSample{{
				Identity:   "M.Key.init(pem: Swift.String)",
				Source:     "valid PEM",
				StringRows: [][]string{{"dup"}, {"dup"}},
			}}},
			wantErr: "repeat row",
		},
		{
			name: "string rows wrong arity",
			samples: &VerifySamples{Module: "M", Bindings: []BindingSample{{
				Identity:   "M.Key.init(pem: Swift.String)",
				Source:     "valid PEM",
				StringRows: [][]string{{"a", "b"}},
			}}},
			wantErr: "2 arguments, want 1",
		},
	}
	stringReceiver := ReceiverBinding{
		InitIdentity: "M.Key.init(pem: Swift.String)",
		InitParams:   []string{"string"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := Generator{Module: "M", VerifySamples: tt.samples}
			err := g.validateVerifySamples([]ReceiverBinding{receiver, stringReceiver})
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

func TestVerifySamplesReplaceGenericReceiverStringRows(t *testing.T) {
	receiver := ReceiverBinding{
		InitIdentity: "M.Key.init(pem: Swift.String)",
		InitParams:   []string{"string"},
	}
	g := Generator{VerifySamples: &VerifySamples{Bindings: []BindingSample{{
		Identity:   receiver.InitIdentity,
		Source:     "sample pems",
		StringRows: [][]string{{"line1\nline2"}, {"invalid"}},
	}}}}
	if got := g.receiverSampleRows(receiver); got != 2 {
		t.Fatalf("rows = %d, want 2", got)
	}
	swift0, go0 := g.receiverSample(receiver, 0, 0)
	if swift0 != `"line1\nline2"` || go0 != `"line1\nline2"` {
		t.Errorf("row 0 = %q, %q", swift0, go0)
	}
	swift1, go1 := g.receiverSample(receiver, 1, 0)
	if swift1 != "\"invalid\"" || go1 != "\"invalid\"" {
		t.Errorf("row 1 = %q, %q", swift1, go1)
	}
}

func TestExternalPropertyOracleValidation(t *testing.T) {
	const identity = "M.Random.value.getter"
	receiver := ReceiverBinding{Properties: []PropertyBinding{{Identity: identity}}}
	tests := []struct {
		name    string
		oracle  ExternalPropertyOracle
		wantErr string
	}{
		{"valid", ExternalPropertyOracle{Identity: identity, Source: "TestRandomValueAgainstSwift"}, ""},
		{"empty identity", ExternalPropertyOracle{Source: "test"}, "empty identity"},
		{"no source", ExternalPropertyOracle{Identity: identity}, "have no source"},
		{"not accepted", ExternalPropertyOracle{Identity: "M.Other.value.getter", Source: "test"}, "match no accepted"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := Generator{Module: "M", VerifySamples: &VerifySamples{
				Module: "M", ExternalProperties: []ExternalPropertyOracle{tt.oracle},
			}}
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

	g := Generator{Module: "M", VerifySamples: &VerifySamples{
		Module: "M",
		ExternalProperties: []ExternalPropertyOracle{
			{Identity: identity, Source: "test"},
			{Identity: identity, Source: "test"},
		},
	}}
	if err := g.validateVerifySamples([]ReceiverBinding{receiver}); err == nil || !strings.Contains(err.Error(), "duplicate external property") {
		t.Fatalf("duplicate error = %v", err)
	}
}

func TestExternalPropertyOracleRemovesOnlyItsGenericDifferential(t *testing.T) {
	const identity = "M.Random.value.getter"
	receiver := ReceiverBinding{
		TypeName: "Random", GoName: "Random", InitParams: []string{"bool"},
		Properties: []PropertyBinding{{Identity: identity, Name: "value", GoName: "Value", Type: "string"}},
	}
	base := Generator{Module: "M"}
	before, err := base.emitVerify("m", nil, []ReceiverBinding{receiver})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(before), `Name: "Random.value"`) || !strings.Contains(string(before), "swiftVerifyRandomValue") {
		t.Fatal("null control did not emit the receiver property differential")
	}

	selected := base
	selected.VerifySamples = &VerifySamples{ExternalProperties: []ExternalPropertyOracle{{Identity: identity, Source: "TestRandomValueAgainstSwift"}}}
	after, err := selected.emitVerify("m", nil, []ReceiverBinding{receiver})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(after), `Name: "Random.value"`) || strings.Contains(string(after), "swiftVerifyRandomValue") {
		t.Fatal("external property still appears in the generic differential")
	}
}
