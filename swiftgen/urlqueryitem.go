package swiftgen

import "github.com/tmc/swiftgo/swiftinterface"

// urlQueryItemInitializer is the measured constructor prerequisite for arrays
// of query items. Both String arguments are borrowed; their temporary storage
// remains the caller's to destroy after the initializer returns.
func (g *Generator) urlQueryItemInitializer(d *swiftinterface.Decl) bool {
	if g.Module != "Foundation" || g.manglingModuleOf(d) != "Foundation" || d.ParentType != "URLQueryItem" || d.Kind != swiftinterface.KindInit || d.Scope != swiftinterface.ScopeType || d.ParentKind != swiftinterface.KindStruct || d.ParentFrozen || d.ParentGeneric || d.IsThrows || d.IsAsync || d.IsStatic || len(d.GenericParams) != 0 || d.InitFailability != swiftinterface.FailableNone || len(d.Params) != 2 {
		return false
	}
	if d.Verdict != swiftinterface.VerdictUnmeasured && d.Verdict != swiftinterface.VerdictDirect {
		return false
	}
	for i, p := range d.Params {
		if p.InOut || p.Escaping || p.Ownership != "__shared" {
			return false
		}
		if i == 0 && (p.Label != "name" || p.Type != "Swift.String") || i == 1 && (p.Label != "value" || p.Type != "Swift.String?") {
			return false
		}
	}
	return true
}

func urlQueryItemOptionalString(module, nominal, spelling string) bool {
	return module == "Foundation" && nominal == "URLQueryItem" && spelling == "Swift.String?"
}
