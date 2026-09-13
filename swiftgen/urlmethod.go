package swiftgen

import "github.com/tmc/swiftgo/swiftinterface"

// urlEncodedStringMethod admits the URL component methods measured with a Bool in
// x0, borrowed self in x20, and an owned String or Optional<String> in x0/x1.
func urlEncodedStringMethod(d *swiftinterface.Decl) bool {
	if d.Module != "Foundation" || d.ParentType != "URL" ||
		d.Kind != swiftinterface.KindFunc || d.Scope == swiftinterface.ScopeExtension ||
		d.ParentKind != swiftinterface.KindStruct || d.ParentGeneric || d.ParentFrozen ||
		d.IsStatic || d.IsMutating || d.IsThrows || d.IsAsync || len(d.GenericParams) != 0 ||
		len(d.Params) != 1 || len(d.Results) != 1 {
		return false
	}
	p := d.Params[0]
	if p.Label != "percentEncoded" || p.Type != "Swift.Bool" || p.InOut || p.Escaping || p.Ownership != "" {
		return false
	}
	if d.Name == "path" {
		return d.Results[0] == "Swift.String"
	}
	if d.Results[0] != "Swift.String?" {
		return false
	}
	switch d.Name {
	case "host", "user", "password", "query", "fragment":
		return true
	}
	return false
}

// urlFormattedStringMethod admits the measured no-argument Foundation extension.
// It borrows URL in x20 and returns an owned String in x0/x1.
func (g *Generator) urlFormattedStringMethod(d *swiftinterface.Decl) bool {
	return g.Module == "Foundation" && d.Module == "Foundation" &&
		d.Scope == swiftinterface.ScopeExtension && d.ExtensionResolved &&
		d.ExtensionModule == "Foundation" && d.ExtensionNominal == "URL" &&
		g.extensionManglingModuleOf(d) == "Foundation" &&
		!d.ExtensionConformance && !d.ExtensionWhere && !d.ExtensionGeneric &&
		!d.ParentFrozen && !d.ParentGeneric && !d.IsStatic && !d.IsMutating &&
		!d.IsThrows && !d.IsAsync && len(d.GenericParams) == 0 &&
		declIdentity(d) == "Foundation.ext:URL.formatted->Swift.String"
}
