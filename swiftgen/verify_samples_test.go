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
			err := g.validateVerifySamples([]ReceiverBinding{receiver, stringReceiver}, nil)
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
			err := g.validateVerifySamples([]ReceiverBinding{receiver}, nil)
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
	if err := g.validateVerifySamples([]ReceiverBinding{receiver}, nil); err == nil || !strings.Contains(err.Error(), "duplicate external property") {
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

// TestDeinitObserverValidation pins that a stated class/observer pairing has to
// name things the module actually accepted. The pairing is the one input that
// cannot be checked against the emitted test -- a wrong pairing produces a
// green suite asserting the wrong type's count -- so it is checked here,
// before generation, against the accepted receivers and bindings.
func TestDeinitObserverValidation(t *testing.T) {
	class := ReceiverBinding{
		TypeName:     "AccClass",
		InitIdentity: "M.AccClass.init(open: Swift.Int, sealed: Swift.Int)",
		InitParams:   []string{"int", "int"},
		IsClass:      true,
	}
	value := ReceiverBinding{
		TypeName:     "AccS1",
		InitIdentity: "M.AccS1.init(a: Swift.Int)",
		InitParams:   []string{"int"},
	}
	bound := []Binding{
		{GoName: "SwiftaccxClassDeinitCount", SwiftName: "swiftaccxClassDeinitCount", Result: "int"},
		{GoName: "Unrelated", SwiftName: "unrelated", Result: "int"},
	}

	tests := []struct {
		name     string
		observer DeinitObserver
		wantErr  string
	}{
		{"valid", DeinitObserver{Class: class.InitIdentity, Observer: "swiftaccxClassDeinitCount", Source: "fixture.swift"}, ""},
		{"empty class", DeinitObserver{Observer: "swiftaccxClassDeinitCount", Source: "x"}, "empty class"},
		{"no source", DeinitObserver{Class: class.InitIdentity, Observer: "swiftaccxClassDeinitCount"}, "no source"},
		{"unaccepted class", DeinitObserver{Class: "M.Gone.init()", Observer: "swiftaccxClassDeinitCount", Source: "x"}, "match no accepted"},
		// A struct has no deinit, so no counter can be observing it.
		{"not a class", DeinitObserver{Class: value.InitIdentity, Observer: "swiftaccxClassDeinitCount", Source: "x"}, "not a class"},
		{"no observer", DeinitObserver{Class: class.InitIdentity, Source: "x"}, "no observer"},
		// The bad pair: a real function that is not a deinit counter.
		{"observer is not a counter", DeinitObserver{Class: class.InitIdentity, Observer: "unrelated", Source: "x"}, "not an accepted"},
		{"observer is absent", DeinitObserver{Class: class.InitIdentity, Observer: "absentDeinitCount", Source: "x"}, "not an accepted"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := Generator{Module: "M", VerifySamples: &VerifySamples{
				Module: "M", DeinitObservers: []DeinitObserver{tt.observer},
			}}
			err := g.validateVerifySamples([]ReceiverBinding{class, value}, bound)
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
		DeinitObservers: []DeinitObserver{
			{Class: class.InitIdentity, Observer: "swiftaccxClassDeinitCount", Source: "x"},
			{Class: class.InitIdentity, Observer: "unrelated", Source: "x"},
		},
	}}
	if err := g.validateVerifySamples([]ReceiverBinding{class, value}, bound); err == nil || !strings.Contains(err.Error(), "duplicate deinit observer") {
		t.Fatalf("duplicate error = %v", err)
	}
}

func TestReceiverSampleCallback(t *testing.T) {
	if got := receiverSampleSwift("*CallbackStringVoid", 0, 0); got != "{ _ in }" {
		t.Fatalf("receiverSampleSwift = %q, want \"{ _ in }\"", got)
	}
	if got := receiverSampleGo("*CallbackStringVoid", 0, 0); got != "sampleCallbackStringVoid(func(string) {})" {
		t.Fatalf("receiverSampleGo = %q, want \"sampleCallbackStringVoid(func(string) {})\"", got)
	}
	assertPanic := func(name string, fn func()) {
		defer func() {
			if r := recover(); r == nil {
				t.Fatalf("expected panic on unhandled %s receiver sample type, got nil", name)
			}
		}()
		fn()
	}
	assertPanic("Go", func() { receiverSampleGo("UnsupportedType", 0, 0) })
	assertPanic("Swift", func() { receiverSampleSwift("UnsupportedType", 0, 0) })
}
