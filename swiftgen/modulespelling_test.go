package swiftgen

import (
	"strconv"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// TestLoweringIgnoresModuleSpelling measures whether the module qualifier in a
// type spelling reaches the lowering decision at all.
//
// It was written to size a proposed "module-identity remapping" lever. The
// census names 106 declarations refused for the type
// _DarwinFoundation1.POSIXErrorCode and 137 for SwiftUICore types, and the
// declaring module in those interface spellings really does differ from the
// module in the compiled symbol: swiftc/nm/swift-demangle give
//
//	$s5probe1PV2f1ySi6Darwin14POSIXErrorCodeOF  => probe.P.f1(Darwin.POSIXErrorCode) -> Swift.Int
//	$s5probe1PV2f4ySi7SwiftUI9AlignmentVF       => probe.P.f4(SwiftUI.Alignment) -> Swift.Int
//
// so _DarwinFoundation1 mangles as Darwin and SwiftUICore as SwiftUI. The
// lever would be worth building only if the lowering path read the module.
// It does not: shapeOf reaches the nominal through typeBaseName and
// structLayout, both of which discard every component before the last dot and
// then search g.Decls, which holds one module's declarations. So the module
// spelling is dead input, and remapping it moves no row.
//
// Both arms are required. The refusing arm alone would pass for a type that is
// refused for some unrelated reason; the admitting arm is the calibration that
// shows the lookup really does succeed under both spellings.
func TestLoweringIgnoresModuleSpelling(t *testing.T) {
	spellings := []string{
		"_DarwinFoundation1.POSIXErrorCode", // the census spelling
		"Darwin.POSIXErrorCode",             // the spelling the symbol carries
		"POSIXErrorCode",                    // unqualified
		"Nonsense.POSIXErrorCode",           // a module that does not exist
	}

	// Arm one: no declaration. Every spelling is refused, and refused for
	// the same reason modulo the spelling echoed back.
	absent := &Generator{Module: "Foundation"}
	for _, s := range spellings {
		shp, reason := absent.shapeOf(s)
		want := "type " + strconv.Quote(s) + " has no measured Go lowering"
		if reason != want {
			t.Errorf("no decl: shapeOf(%q) refused with %q, want %q", s, reason, want)
		}
		if shp.kind != 0 {
			t.Errorf("no decl: shapeOf(%q) returned a shape alongside a refusal", s)
		}
	}

	// Arm two, the calibration: one frozen no-payload enum named
	// POSIXErrorCode, declared with no module qualifier at all. If the
	// module were read, only the spelling naming this generator's module
	// could resolve. All four resolve, which is the finding.
	present := &Generator{
		Module: "Foundation",
		Decls: []swiftinterface.Decl{{
			Name:       "POSIXErrorCode",
			Kind:       swiftinterface.KindEnum,
			Scope:      swiftinterface.ScopeTopLevel,
			Attributes: []string{"@frozen"},
			Cases:      []string{"EPERM", "ENOENT", "ESRCH"},
		}},
	}
	admitted := 0
	for _, s := range spellings {
		shp, reason := present.shapeOf(s)
		if reason != "" {
			t.Errorf("with decl: shapeOf(%q) refused: %s", s, reason)
			continue
		}
		if shp.kind != shapeEnum {
			t.Errorf("with decl: shapeOf(%q).kind = %v, want shapeEnum", s, shp.kind)
			continue
		}
		admitted++
	}
	// The sentinel: the count is what the claim rests on, so it is printed
	// and checked rather than left to the absence of a failure.
	t.Logf("module spellings admitted by an unqualified declaration: %d of %d", admitted, len(spellings))
	if admitted != len(spellings) {
		t.Fatalf("admitted %d of %d module spellings; the lowering path reads the module after all", admitted, len(spellings))
	}

	// Arm three, the counterfactual: POSIXErrorCode as the SDK actually
	// declares it. _DarwinFoundation1.swiftinterface line 15 reads
	//
	//	@objc public enum POSIXErrorCode : Swift.Int32, Swift.Sendable {
	//
	// with no @frozen, so the 106 rows do not become bindable even when the
	// declaring module's declarations are in hand. Parsing the SDK file
	// itself gives the same sentence for all three spellings, which is how
	// this arm was measured; the declaration is rebuilt here so the test
	// does not depend on an Xcode path. Whoever widens the enum path must
	// see this arm change, because the 106 rows are its whole prize.
	asDeclared := &Generator{
		Module: "Foundation",
		Decls: []swiftinterface.Decl{{
			Name:       "POSIXErrorCode",
			Kind:       swiftinterface.KindEnum,
			Scope:      swiftinterface.ScopeTopLevel,
			Attributes: []string{"@objc"},
			Cases:      []string{"EPERM", "ENOENT", "ESRCH"},
		}},
	}
	const notFrozen = "enum POSIXErrorCode is not frozen; its cases are not part of its ABI"
	for _, s := range spellings {
		if _, reason := asDeclared.shapeOf(s); reason != notFrozen {
			t.Errorf("as declared: shapeOf(%q) refused with %q, want %q", s, reason, notFrozen)
		}
	}
}
