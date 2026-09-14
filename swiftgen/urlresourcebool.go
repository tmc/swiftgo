package swiftgen

import (
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

// urlResourceOptionalBoolProperty admits the one measured optional-Bool
// property in the macOS 26 URLResourceValues extension. The ordinary
// extension-property path is intentionally limited to String descriptions;
// this route carries the same borrowed receiver and spare-bit Optional<Bool>
// result already measured for URLResourceValues' in-body getters.
func (g *Generator) urlResourceOptionalBoolProperty(d *swiftinterface.Decl) (PropertyBinding, bool) {
	if g.Module != "Foundation" || d.Scope != swiftinterface.ScopeExtension ||
		!d.ExtensionResolved || d.ExtensionModule != "Foundation" ||
		d.ExtensionNominal != "URLResourceValues" ||
		g.extensionManglingModuleOf(d) != "Foundation" || d.Kind != swiftinterface.KindVar ||
		d.Name != "ubiquitousItemIsSyncPaused" || d.IsStatic || d.IsThrows || d.IsAsync ||
		len(d.Results) != 1 || d.Results[0] != "Swift.Bool?" ||
		len(d.Accessors) != 1 || d.Accessors[0] != "get" {
		return PropertyBinding{}, false
	}
	if available, _ := d.MacOSAvailability(g.MinimumMacOS); !available {
		return PropertyBinding{}, false
	}
	const symbol = "$s10Foundation17URLResourceValuesV26ubiquitousItemIsSyncPausedSbSgvg"
	if g.Probe(symbol) != nil {
		return PropertyBinding{}, false
	}
	return PropertyBinding{
		Identity: declIdentity(d), Name: d.Name, GoName: exportedName(d.Name),
		Getter: symbol, Type: "OptionalBool", SwiftType: "Swift.Bool?", IsComputed: true,
		GetterPlan: swiftcall.Plan{
			Symbol: symbol, Self: swiftcall.SelfPointer,
			Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
		},
	}, true
}
