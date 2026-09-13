package swiftgen

import (
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

func TestReceiverConstructorNamesKeepDefault(t *testing.T) {
	defaultInit := &swiftinterface.Decl{Kind: swiftinterface.KindInit}
	overload := &swiftinterface.Decl{
		Kind:   swiftinterface.KindInit,
		Params: []swiftinterface.Param{{Label: "string", Type: "Swift.String"}},
	}
	names, refused := receiverConstructorGoNames("URLComponents", []*swiftinterface.Decl{defaultInit, overload})
	if len(refused) != 0 {
		t.Fatalf("refused = %v", refused)
	}
	if got := names[defaultInit]; got != "NewURLComponents" {
		t.Fatalf("default initializer name = %q, want NewURLComponents", got)
	}
	if got := names[overload]; got != "NewURLComponentsWithString" {
		t.Fatalf("overload initializer name = %q, want NewURLComponentsWithString", got)
	}
}
