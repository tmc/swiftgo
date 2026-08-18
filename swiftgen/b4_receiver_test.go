package swiftgen

import (
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// TestB4ThrowingReceiverMethodIsRefusedByName is the gate over the refusal B4
// had to add rather than the one it lifted.
//
// Before B4 the classifier refused every throwing declaration, so a throwing
// method never reached the receiver tier at all. B4 lifted that, and
// addReceiverMember's filter — which appends nothing and says nothing for a
// throwing method — became the deciding gate. A member dropped there with no
// reason of its own is exactly the silent false refusal this project is
// against, so the reason is composed here and this is what says so.
//
// The fixture cannot exercise it: its only throwing method is Counter.bump,
// whose parent is a class and is refused for that first. The declaration below
// is therefore built by hand, with the parent shape a bound wrapper has.
func TestB4ThrowingReceiverMethodIsRefusedByName(t *testing.T) {
	base := swiftinterface.Decl{
		Kind:       swiftinterface.KindFunc,
		Name:       "fallible",
		ParentType: "Holder",
		ParentKind: swiftinterface.KindStruct,
		Verdict:    swiftinterface.VerdictDirect,
		Results:    []string{"Swift.Int"},
	}

	throwing := base
	throwing.IsThrows = true
	if got := receiverRefusal(&throwing, false); !strings.Contains(got, "throwing receiver method") {
		t.Errorf("a throwing receiver method is refused as %q, want a reason naming the throw", got)
	}

	inout := base
	inout.Params = []swiftinterface.Param{{Type: "Swift.Int", InOut: true}}
	if got := receiverRefusal(&inout, false); !strings.Contains(got, "inout parameter") {
		t.Errorf("a receiver method with an inout parameter is refused as %q, want a reason naming the parameter", got)
	}

	// The control: without either fact the same declaration falls through
	// to the generic reason, so the two above are the added rules speaking
	// and not the fallback.
	if got := receiverRefusal(&base, false); strings.Contains(got, "throwing") || strings.Contains(got, "inout") {
		t.Errorf("an ordinary receiver method is refused as %q, which names a fact it does not have", got)
	}
}
