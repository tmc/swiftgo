package swiftgen

import "github.com/tmc/swiftgo/swiftinterface"

// urlQueryMethod admits two borrowed Array<URLQueryItem> arguments, each
// measured with indirect URL self and its own mutation or owned-result route.
func (g *Generator) urlQueryMethod(d *swiftinterface.Decl) bool {
	if g.Module != "Foundation" || g.manglingModuleOf(d) != "Foundation" || g.Selection != nil || d.Kind != swiftinterface.KindFunc || d.ParentFrozen || d.ParentGeneric || d.IsAsync || d.IsThrows || d.IsStatic || len(d.GenericParams) != 0 || len(d.Params) != 1 {
		return false
	}
	if d.Scope != swiftinterface.ScopeExtension || !d.ExtensionResolved || d.ExtensionNominal != "URL" || d.ExtensionModule != "Foundation" || g.extensionManglingModuleOf(d) != "Foundation" || d.ExtensionNominalKind != swiftinterface.KindStruct || d.ExtensionConformance || d.ExtensionWhere || d.ExtensionGeneric || d.ExtensionNested {
		return false
	}
	p := d.Params[0]
	if p.Type != "[Foundation.URLQueryItem]" || p.Label != "queryItems" || p.Ownership != "" || p.InOut || p.Escaping {
		return false
	}
	switch d.Name {
	case "appending":
		if d.IsMutating || len(d.Results) != 1 || d.Results[0] != "Foundation.URL" || (d.Verdict != swiftinterface.VerdictDirect && d.Verdict != swiftinterface.VerdictUnmeasured) {
			return false
		}
	case "append":
		if !d.IsMutating || len(d.Results) != 0 || d.Verdict != swiftinterface.VerdictMutatingSelf {
			return false
		}
	default:
		return false
	}
	if labels, ok := g.ReceiverInitializers["URLQueryItem"]; ok && (len(labels) != 2 || labels[0] != "name" || labels[1] != "value") {
		return false
	}
	return g.queryItemBindingAvailable()
}
