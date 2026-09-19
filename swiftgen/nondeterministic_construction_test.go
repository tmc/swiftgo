package swiftgen

import (
	"fmt"
	"strings"
	"testing"
)

// TestReceiverIsProcessLocalReadsTheConstruction pins that the routing question
// is put to the expression that builds the receiver and not to its type name.
// One Swift type answers both ways: UUID() draws from the system generator and
// UUID(uuidString:) parses the string it is handed. A predicate keyed on "UUID"
// answers the second one wrongly and empties its differential.
func TestReceiverIsProcessLocalReadsTheConstruction(t *testing.T) {
	tests := []struct {
		name     string
		receiver ReceiverBinding
		want     bool
	}{
		{
			name:     "UUID from the generator",
			receiver: ReceiverBinding{TypeName: "UUID", GoName: "UUID"},
			want:     true,
		},
		{
			name:     "UUID from a string the caller supplied",
			receiver: ReceiverBinding{TypeName: "UUID", GoName: "UUID", InitParams: []string{"string"}, InitLabels: []string{"uuidString"}},
			want:     false,
		},
		{
			name:     "Date from the clock",
			receiver: ReceiverBinding{TypeName: "Date", GoName: "Date"},
			want:     true,
		},
		{
			name:     "Date from an interval the caller supplied",
			receiver: ReceiverBinding{TypeName: "Date", GoName: "Date", InitParams: []string{"float64"}, InitLabels: []string{"timeIntervalSince1970"}},
			want:     false,
		},
		{
			// An offset from the moment of the call is not a value the
			// caller supplied, however literal the number beside it.
			// The differential builds one receiver per constructor, so
			// this arm exists even though Date's primary is the nullary
			// Date() that was already routed out.
			name:     "Date from an offset to the clock",
			receiver: ReceiverBinding{TypeName: "Date", GoName: "Date", InitParams: []string{"float64"}, InitLabels: []string{"timeIntervalSinceNow"}},
			want:     true,
		},
		{
			name:     "DateInterval from the clock",
			receiver: ReceiverBinding{TypeName: "DateInterval", GoName: "DateInterval"},
			want:     true,
		},
		{
			name:     "a type whose name merely ends in Date",
			receiver: ReceiverBinding{TypeName: "MyDate", GoName: "MyDate"},
			want:     false,
		},
		{
			name:     "an ordinary empty initializer",
			receiver: ReceiverBinding{TypeName: "URLComponents", GoName: "URLComponents"},
			want:     false,
		},
	}
	g := &Generator{Module: "M"}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := g.receiverIsProcessLocal(tt.receiver); got != tt.want {
				t.Fatalf("receiverIsProcessLocal(%s) = %v, want %v (expression %q)",
					tt.receiver.TypeName, got, tt.want,
					g.receiverSwiftExpr(tt.receiver, g.receiverSwiftArgs(tt.receiver, 0)))
			}
		})
	}
}

// TestDeterministicUUIDKeepsItsDifferentialRows is the end-to-end statement of
// the same fact: the receiver built from a caller-supplied string is compared
// against Swift, while the one built from the generator is not.
func TestDeterministicUUIDKeepsItsDifferentialRows(t *testing.T) {
	property := PropertyBinding{Identity: "M.UUID.uuidString.getter", Name: "uuidString", GoName: "UuidString", Type: "string"}
	g := Generator{Module: "M"}

	fromString := ReceiverBinding{
		TypeName: "UUID", GoName: "UUID",
		InitParams: []string{"string"}, InitLabels: []string{"uuidString"},
		Properties: []PropertyBinding{property},
	}
	src, err := g.emitVerify("m", nil, []ReceiverBinding{fromString})
	if err != nil {
		t.Fatal(err)
	}
	rows := strings.Count(differentialBody(t, string(src)), `Name: "UUID.uuidString"`)
	if rows == 0 {
		t.Fatalf("UUID(uuidString:) contributed no differential rows:\n%s", src)
	}
	t.Logf("UUID(uuidString:) differential rows: %d", rows)

	fromGenerator := fromString
	fromGenerator.InitParams = nil
	fromGenerator.InitLabels = nil
	// A second receiver keeps the differential non-empty, so that what is
	// measured is the UUID rows leaving it and not the empty-differential
	// gate firing first.
	other := ReceiverBinding{
		TypeName: "Box", GoName: "Box", InitParams: []string{"int"}, InitLabels: []string{"value"},
		Properties: []PropertyBinding{{Identity: "M.Box.value.getter", Name: "value", GoName: "Value", Type: "int"}},
	}
	src, err = g.emitVerify("m", nil, []ReceiverBinding{fromGenerator, other})
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(differentialBody(t, string(src)), `Name: "UUID.uuidString"`); n != 0 {
		t.Fatalf("UUID() contributed %d differential rows; a value drawn from the system generator cannot equal another process's", n)
	}
	if !strings.Contains(string(src), "func TestUndifferentiatedLiveness") {
		t.Fatal("UUID() rows did not reach the liveness test")
	}
}

// TestEmptyDifferentialIsRefused pins the gate. A package whose every row was
// routed to the liveness test has no comparison left, and the liveness test
// cannot fail, so the generated file would read as coverage while asserting
// nothing.
func TestEmptyDifferentialIsRefused(t *testing.T) {
	g := Generator{Module: "M"}
	receiver := ReceiverBinding{
		TypeName: "UUID", GoName: "UUID",
		Properties: []PropertyBinding{{Identity: "M.UUID.uuidString.getter", Name: "uuidString", GoName: "UuidString", Type: "string"}},
	}
	_, err := g.emitVerify("m", nil, []ReceiverBinding{receiver})
	if err == nil {
		t.Fatal("a differential with no rows was emitted")
	}
	if !strings.Contains(err.Error(), "no differential rows") {
		t.Fatalf("error = %v, want one naming the empty differential", err)
	}
}

// differentialBody returns the body of the generated TestDifferential, so that
// a row counted here is a row that compares against Swift rather than one in
// the liveness or hash test further down the file.
func differentialBody(t *testing.T, src string) string {
	t.Helper()
	const open = "func TestDifferential(t *testing.T) {"
	i := strings.Index(src, open)
	if i < 0 {
		t.Fatalf("generated file has no TestDifferential:\n%s", src)
	}
	rest := src[i+len(open):]
	j := strings.Index(rest, "\n}\n")
	if j < 0 {
		t.Fatalf("TestDifferential is unterminated:\n%s", rest)
	}
	return rest[:j]
}

// TestVerifyRefusesZeroCases covers the run-time half of the same gate. It is
// the assertion swiftgen.Verify has always made and that nothing exercised: a
// differential handed no cases must fail rather than report success.
func TestVerifyRefusesZeroCases(t *testing.T) {
	var r recordingReporter
	Verify(&r, Config{Module: "M"}, nil)
	if r.fatal == "" {
		t.Fatal("Verify accepted zero cases")
	}
	if !strings.Contains(r.fatal, "compares nothing") {
		t.Fatalf("Fatalf = %q, want one naming the empty comparison", r.fatal)
	}
}

// A recordingReporter stands in for *testing.T so that a Fatalf can be observed
// instead of ending the test that provoked it.
// A real *testing.T stops the test at Fatalf and this one cannot, so only the
// first report is kept: what follows it is work Verify would never have done.
type recordingReporter struct {
	fatal string
}

func (r *recordingReporter) Helper()                           {}
func (r *recordingReporter) Errorf(format string, args ...any) {}
func (r *recordingReporter) Skipf(format string, args ...any)  {}

func (r *recordingReporter) Fatalf(format string, args ...any) {
	if r.fatal == "" {
		r.fatal = fmt.Sprintf(format, args...)
	}
}
