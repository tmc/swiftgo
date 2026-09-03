package swiftgen

import (
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

// mpFloatStructs is the interface source for the floating-point struct table.
// mp.Point is the shape SwiftUICore.UnitPoint has; the others are the
// neighbours a lowering of it would admit by accident.
const mpFloatStructs = `@frozen public struct Point {
  public var x: Swift.Double
  public var y: Swift.Double
}
@frozen public struct Mixed {
  public var n: Swift.Int
  public var x: Swift.Double
}
@frozen public struct Triple {
  public var x: Swift.Double
  public var y: Swift.Double
  public var z: Swift.Double
}
@frozen public struct Scalar {
  public var x: Swift.Double
}
public func mkPoint() -> mp.Point
public func usePoint(_ p: mp.Point) -> Swift.Double
public func mkMixed() -> mp.Mixed
public func useMixed(_ m: mp.Mixed) -> Swift.Int
public func mkTriple() -> mp.Triple
public func mkOptScalar() -> mp.Scalar?
`

// TestFloatStructResultIsReturnedInTheFloatFile is the positive control: a
// frozen struct of two Doubles is bound, and its plan reads d0 and d1 rather
// than x0 and x1. The runtime witness is
// TestSwiftUICoreUnitPointSDKRoundTripWithPolarityProof, which calls
// SwiftUICore through this lowering and fails when the two registers are
// swapped or one value is perturbed.
func TestFloatStructResultIsReturnedInTheFloatFile(t *testing.T) {
	res, why := generateT2a(t, "mp", mpFloatStructs, "mkPoint", false)
	if why != "" {
		t.Fatalf("mkPoint refused: %s", why)
	}
	var bound *Binding
	for i := range res.Bound {
		if res.Bound[i].SwiftName == "mkPoint" {
			bound = &res.Bound[i]
		}
	}
	if bound == nil {
		t.Fatal("mkPoint is neither bound nor refused")
	}
	want := swiftcall.ResultSpec{Kind: swiftcall.ResultFloat, Reg: 0, Count: 2}
	if bound.Plan.Result != want {
		t.Fatalf("mkPoint result spec = %+v, want %+v", bound.Plan.Result, want)
	}
	if bound.Result != "Point" {
		t.Fatalf("mkPoint result type = %q, want Point", bound.Result)
	}
}

// TestFloatStructNeighboursAreRefusedByName holds every shape next to the
// measured one to a refusal that names why. Each would otherwise compile into
// a call that puts a value in a register the callee does not read.
func TestFloatStructNeighboursAreRefusedByName(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		{"usePoint", "frozen struct Point is all floating-point; as a parameter it would travel in the d registers, which is unmeasured"},
		{"mkMixed", "frozen struct Mixed mixes integer and floating-point fields, which travel in different register files"},
		{"useMixed", "frozen struct Mixed mixes integer and floating-point fields, which travel in different register files"},
		{"mkTriple", "frozen struct Triple is 3 floating-point words; an all-floating-point struct is measured only at two words"},
		{"mkOptScalar", "optional of mp.Scalar has a floating-point payload"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, why := generateT2a(t, "mp", mpFloatStructs, tt.name, false)
			if why == "" {
				t.Fatalf("%s was bound", tt.name)
			}
			if !strings.Contains(why, tt.want) {
				t.Fatalf("refused as %q, want a reason containing %q", why, tt.want)
			}
			if strings.Contains(why, "has no measured Go lowering") {
				t.Fatalf("refused by the generic lowering message: %q", why)
			}
		})
	}
}
