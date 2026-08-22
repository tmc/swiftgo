package swiftgen

import (
	"strings"
	"testing"
)

func TestReceiverGoTypeInt64(t *testing.T) {
	if got, ok := receiverGoType("Swift.Int64"); !ok || got != "int64" {
		t.Fatalf("receiverGoType(Swift.Int64) = %q, %t, want int64, true", got, ok)
	}
}

func TestReceiverGoNameNestedNominal(t *testing.T) {
	if got, want := receiverGoName("ProcessCodeSigningFlags.ValueSet"), "ProcessCodeSigningFlagsValueSet"; got != want {
		t.Fatalf("receiverGoName = %q, want %q", got, want)
	}
}

func TestReceiverInt64Rendering(t *testing.T) {
	for _, test := range []struct {
		name string
		got  string
		want string
	}{
		{name: "result", got: receiverResultExpr("int64"), want: "return int64(result.R1)"},
		{name: "swift sample", got: receiverSampleSwift("int64", 0, 0), want: "3"},
		{name: "Go sample", got: receiverSampleGo("int64", 0, 0), want: "3"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.name == "result" {
				if !strings.Contains(test.got, test.want) {
					t.Fatalf("rendering %q does not contain %q", test.got, test.want)
				}
				return
			}
			if test.got != test.want {
				t.Fatalf("rendering = %q, want %q", test.got, test.want)
			}
		})
	}
}
