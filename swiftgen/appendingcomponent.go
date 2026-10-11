package swiftgen

import "github.com/tmc/swiftgo/swiftinterface"

const appendingComponentIdentity = "Foundation.ext:URL.appending:component=S#false:directoryHint=Foundation.URL.DirectoryHint#false->Foundation.URL"
const appendingComponentSymbol = "$s10Foundation3URLV9appending9component13directoryHintACx_AC09DirectoryF0OtSyRzlF"

func appendingComponentDecl(d *swiftinterface.Decl) bool {
	return stringAppendingDecl(d, appendingComponentIdentity)
}

func (g *Generator) appendingComponentBinding(d *swiftinterface.Decl, gr *receiverGroup, name string) (MethodBinding, bool) {
	if !appendingComponentDecl(d) {
		return MethodBinding{}, false
	}
	return g.stringAppendingBinding(d, gr, name, appendingComponentSymbol, "component")
}
