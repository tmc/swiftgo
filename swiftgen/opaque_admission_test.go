package swiftgen

import (
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

// mpOpaque declares the smallest module with an opaque result worth lowering:
// one unconstrained single-requirement protocol and a function returning
// "some P".
const mpOpaque = `public protocol P {
  func code() -> Swift.Int
}
public func mkOpaque(_ n: Swift.Int) -> some mp.P
`

// TestT2bAdmitsTheOpaqueResult is the positive control the refusal table needs.
//
// It also pins the lowering, which is the half of this slice a refusal table
// cannot say anything about: the result is written through the indirect-result
// register and no result register is read, whatever the underlying type's size
// turns out to be at run time. A plan that returned the value in x0 would be
// the wrong ABI for every opaque result, not just for a wide one.
func TestT2bAdmitsTheOpaqueResult(t *testing.T) {
	res, why := generateT2a(t, "mp", mpOpaque, "mkOpaque", true)
	if why != "" {
		t.Fatalf("mkOpaque is refused %q", why)
	}
	var bound *Binding
	for i := range res.Bound {
		if res.Bound[i].SwiftName == "mkOpaque" {
			bound = &res.Bound[i]
		}
	}
	if bound == nil {
		t.Fatal("mkOpaque is neither bound nor refused")
	}
	if got := bound.ResultShape.kind; got != shapeOpaque {
		t.Errorf("result shape kind = %v, want shapeOpaque", got)
	}
	if got, want := bound.Result, "*POpaque"; got != want {
		t.Errorf("Go result type = %q, want %q", got, want)
	}
	if !bound.Plan.IndirectResult {
		t.Error("the plan does not use the indirect-result register")
	}
	if got := bound.Plan.Result.Kind; got != swiftcall.ResultNone {
		t.Errorf("plan result kind = %v, want ResultNone: an opaque result leaves the result registers empty", got)
	}
	if !strings.HasSuffix(bound.Symbol, "yQrSiF") {
		t.Errorf("symbol %q does not carry Qr in result position", bound.Symbol)
	}
}

// TestT2bOpaqueIsNotTheExistential keeps the two spellings apart in the
// generator, which is where conflating them would start.
//
// "any P" and "some P" name the same protocol and are different mechanisms:
// the first is a forty-byte container carrying the payload's metadata, the
// second is a value of a type the descriptor names. They must not produce the
// same shape, the same Go type or the same handle field.
func TestT2bOpaqueIsNotTheExistential(t *testing.T) {
	src := mpExistential + "public func mkOpaque(_ n: Swift.Int) -> some mp.P\n" +
		"public func call(_ v: any mp.P) -> Swift.Int\n"
	res, why := generateT2a(t, "mp", src, "mkOpaque", true)
	if why != "" {
		t.Fatalf("mkOpaque is refused %q", why)
	}
	shapes := map[string]shape{}
	for _, b := range res.Bound {
		switch b.SwiftName {
		case "mkOpaque":
			shapes["some"] = b.ResultShape
		case "mk":
			shapes["any"] = b.ResultShape
		}
	}
	if len(shapes) != 2 {
		t.Fatalf("bound %d of the two shapes", len(shapes))
	}
	if shapes["some"].kind == shapes["any"].kind {
		t.Fatalf("some P and any P both lower as %v", shapes["some"].kind)
	}
	if shapes["some"].goType == shapes["any"].goType {
		t.Fatalf("some P and any P share the Go type %q", shapes["some"].goType)
	}
	if got, want := shapes["any"].goType, "*PExistential"; got != want {
		t.Errorf("any P Go type = %q, want %q", got, want)
	}
	if got, want := shapes["some"].goType, "*POpaque"; got != want {
		t.Errorf("some P Go type = %q, want %q", got, want)
	}
}

// TestT2bOpaqueRefusals pins the opaque shapes the generator declines and the
// reason each is declined for. Every reason here is produced by a declaration
// this test writes, so none of them is a string no input can reach.
func TestT2bOpaqueRefusals(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "a protocol of another module",
			src:  "public func mkOpaque(_ n: Swift.Int) -> some Swift.Hashable\n",
			want: `opaque result some Swift.Hashable names protocol Swift.Hashable, which this module does not declare`,
		},
		{
			name: "a class-constrained protocol",
			src: "public protocol P : AnyObject {\n  func code() -> Swift.Int\n}\n" +
				"public func mkOpaque(_ n: Swift.Int) -> some mp.P\n",
			want: `opaque result some mp.P is constrained to a class; its underlying type is a reference and the return convention for one is unmeasured`,
		},
		{
			name: "a refined protocol",
			src: "public protocol Base {\n  func base() -> Swift.Int\n}\n" +
				"public protocol P : mp.Base {\n  func code() -> Swift.Int\n}\n" +
				"public func mkOpaque(_ n: Swift.Int) -> some mp.P\n",
			want: `protocol mp.P refines mp.Base; nothing here reads a refined protocol's own requirements, so the conformance the underlying type carries is not known`,
		},
		{
			name: "a protocol with an associated type",
			src: "public protocol P {\n  associatedtype Element\n  func code() -> Swift.Int\n}\n" +
				"public func mkOpaque(_ n: Swift.Int) -> some mp.P\n",
			want: `protocol mp.P has associated type Element; the underlying type is in the descriptor and its associated type is not, which needs the associated-type walk`,
		},
		{
			name: "a tuple of opaque results",
			src: "public protocol P {\n  func code() -> Swift.Int\n}\n" +
				"public func mkOpaque(_ n: Swift.Int) -> (some mp.P, some mp.P)\n",
			want: `result element 0 is the opaque type "some mp.P"; a tuple of opaque results shares one descriptor and its element placement is unmeasured`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, why := generateT2a(t, "mp", tt.src, "mkOpaque", true)
			if why == "" {
				t.Fatal("mkOpaque was bound")
			}
			if !strings.Contains(why, tt.want) {
				t.Fatalf("refused as %q, want a reason containing %q", why, tt.want)
			}
		})
	}
}

// TestT2bErasingBoxIsRefusedByName holds the other way an API declines to name
// a result to its own reason.
//
// An erasing box is not an opaque result: it is a nominal frozen struct with no
// descriptor at all, returned directly in one register because @frozen makes
// its layout public. The generator refuses it, and it must refuse it for that
// and not for the generic "no measured Go lowering", which would leave the two
// mechanisms indistinguishable in the ledger.
func TestT2bErasingBoxIsRefusedByName(t *testing.T) {
	src := `public class Storage {
  public var code: Swift.Int
}
@frozen public struct Box {
  public var storage: mp.Storage
}
public func mkBox(_ n: Swift.Int) -> mp.Box
`
	_, why := generateT2a(t, "mp", src, "mkBox", true)
	if why == "" {
		t.Fatal("mkBox was bound")
	}
	want := "Box is an erasing box: a frozen struct whose one stored property is the class reference mp.Storage, so the value is returned directly in one register at +1 and nothing here runs the release it owes"
	if !strings.Contains(why, want) {
		t.Fatalf("refused as %q, want a reason containing %q", why, want)
	}
	if strings.Contains(why, "has no measured Go lowering") {
		t.Fatalf("refused by the generic lowering message: %q", why)
	}
}
