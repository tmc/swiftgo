package swiftgen

import (
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// ownedEnumInitializers admits the measured Component raw-value constructor.
// Swift SIL returns Optional<Component> through @out storage and takes one Int.
// Optional storage and its payload tag are sized and read through value witnesses.
func (g *Generator) ownedEnumInitializers(v OwnedValue) []InitializerBinding {
	if g.Selection != nil || g.Module != "Foundation" || v.TypeName != "URL.FormatStyle.Component" {
		return nil
	}
	for i := range g.Decls {
		d := &g.Decls[i]
		if !d.IsPublic || d.Kind != swiftinterface.KindInit || d.Scope != swiftinterface.ScopeType ||
			d.ParentType != v.TypeName || d.ParentKind != swiftinterface.KindEnum || d.ParentFrozen || d.ParentGeneric ||
			d.GenericParamsUnread || d.GenericContextUnread || g.manglingModuleOf(d) != "Foundation" || d.InitFailability != swiftinterface.FailableOptional ||
			d.IsAsync || d.IsThrows || len(d.GenericParams) != 0 || len(d.Params) != 1 {
			continue
		}
		p := d.Params[0]
		if p.Label != "rawValue" || p.Type != "Swift.Int" || p.InOut || paramOwnershipReason(0, p) != "" {
			continue
		}
		if ok, _ := d.MacOSAvailability(g.MinimumMacOS); !ok {
			continue
		}
		symbol, err := swiftmangle.MangleInitializer(swiftmangle.Init{
			Module: "Foundation", Nominal: v.TypeName, NominalKind: swiftmangle.Enum,
			Labels: []string{"rawValue"}, Params: []string{"Swift.Int"}, Failable: true,
			TypeKinds: g.manglingTypeKinds("Foundation", v.TypeName, []string{"Swift.Int"}),
		})
		if err != nil || g.Probe(symbol) != nil {
			continue
		}
		return []InitializerBinding{{
			GoName: "New" + v.GoName + "RawValue", PlanName: v.GoName + "RawValueInit",
			InitIdentity: declIdentity(d), Symbol: symbol,
			Params: []string{"int"}, Labels: []string{"rawValue"}, Failable: true,
			Plan: swiftcall.Plan{
				Symbol: symbol, IndirectResult: true,
				Args: []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}},
			},
		}}
	}
	return nil
}

func (g *Generator) acceptOwnedEnumInitializers(res *Result) {
	symbols := make(map[string]string)
	for _, v := range res.OwnedValues {
		for _, in := range v.Initializers {
			symbols[in.InitIdentity] = in.Symbol
		}
	}
	kept := res.Refused[:0]
	for _, r := range res.Refused {
		d := &g.Decls[r.Index]
		if sym, ok := symbols[declIdentity(d)]; ok && d.Kind == swiftinterface.KindInit {
			res.Accepted = append(res.Accepted, acceptedDeclaration(r.Index, d, sym))
			continue
		}
		kept = append(kept, r)
	}
	res.Refused = kept
}
