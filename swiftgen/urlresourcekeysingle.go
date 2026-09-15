package swiftgen

import (
	"bytes"
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

const urlResourceKey = "Foundation.URLResourceKey"

// urlResourceKeySingleMethodBinding admits the measured per-key cache flush,
// URL.removeCachedResourceValue(forKey:).
//
// Its parameter is one bare Foundation.URLResourceKey rather than a Set of
// them. That is the whole of why the ordinary value chain refuses it: the key
// is a Clang-imported NSString newtype with no declaration in
// Foundation.swiftinterface, so [Generator.valueChainParams] has no Go type to
// render it as. Self is not the obstacle — the mutating shape is admitted a
// few lines above this, and eight other mutating URL members bind today.
//
// The symbol is PINNED rather than mangled. The compiler emits the key's
// substitution as So013NSURLResourceH0a, folding NSURLResourceKey against the
// URLResourceValues already substituted in the same mangling; the So16NSURLResourceKeya
// spelling that URL.resourceValues(forKeys:) carries does not resolve here.
// Reproducing that folding is a mangler question and not this route's, so the
// symbol is written out and [Generator.Probe] refuses the binding if the
// shipped framework does not export exactly it.
func (g *Generator) urlResourceKeySingleMethodBinding(d *swiftinterface.Decl, gr *receiverGroup, goName string) (MethodBinding, bool) {
	if g.Module != "Foundation" || g.manglingModuleOf(d) != "Foundation" ||
		gr.name != "URL" || d.ParentType != "URL" || d.Kind != swiftinterface.KindFunc ||
		d.IsStatic || !d.IsMutating || d.IsAsync || d.IsThrows || len(d.Results) != 0 {
		return MethodBinding{}, false
	}
	if len(d.Params) != 1 || d.Params[0].Type != urlResourceKey ||
		d.Params[0].Label != "forKey" || d.Params[0].InOut ||
		paramOwnershipReason(0, d.Params[0]) != "" {
		return MethodBinding{}, false
	}
	var symbol string
	switch d.Name {
	case "removeCachedResourceValue":
		symbol = "$s10Foundation3URLV25removeCachedResourceValue6forKeyySo013NSURLResourceH0a_tF"
	default:
		return MethodBinding{}, false
	}
	if available, _ := d.MacOSAvailability(g.MinimumMacOS); !available {
		return MethodBinding{}, false
	}
	if g.Probe(symbol) != nil {
		return MethodBinding{}, false
	}
	// The key occupies one eight-byte word: its metadata reports size 8 and
	// stride 8, and the word is the owned NSString the newtype wraps. So it
	// takes one integer register and not the two a Swift.String would.
	return MethodBinding{
		GoName: goName, SwiftName: d.Name, Symbol: symbol,
		Params: []string{"string"}, Labels: []string{"forKey"},
		Mutating: true, URLResourceKey: true, ManglingModule: "Foundation",
		Plan: swiftcall.Plan{
			Symbol: symbol, Self: swiftcall.SelfPointer,
			Args: []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}},
		},
	}, true
}

// emitURLResourceKeySingleMethod writes the wrapper for a member taking one
// bare resource key.
//
// The key is built, passed and closed around the call: Swift's default
// parameter convention is borrowed, so the callee does not consume it and the
// caller still owns the NSString afterwards. The receiver travels as the
// ADDRESS of the wrapper's own storage, which is what makes the flush land in
// the value Go reads back.
func (g *Generator) emitURLResourceKeySingleMethod(b *bytes.Buffer, receiver ReceiverBinding, method MethodBinding, self string) {
	fmt.Fprintf(b, "// %s flushes the cached resource values of this URL.\n", method.GoName)
	b.WriteString("// It is a MUTATING method: the self register carries the address of this\n")
	b.WriteString("// value's own storage and the callee writes through it, so a later read\n")
	b.WriteString("// through this same value sees the flush.\n")
	b.WriteString("// The key is a raw Foundation key name. A name Foundation does not\n")
	b.WriteString("// recognize is passed through and flushes nothing.\n")
	fmt.Fprintf(b, "// Its symbol is mangled in module %s.\n", method.ManglingModule)
	fmt.Fprintf(b, "func (v *%s) %s(key string) error {\n", receiver.GoName, method.GoName)
	b.WriteString("\tif err := v.check(nil); err != nil { return err }\n")
	b.WriteString("\treturn swiftruntime.WithAutoreleasePool(func() error {\n")
	b.WriteString("\tk, err := swifthashed.NewURLResourceKey(key)\n\tif err != nil { return err }\n\tdefer k.Close()\n")
	fmt.Fprintf(b, "\t_, err = %s.Execute(v.lib.%s, %s, 0, []swiftcall.Arg{swiftcall.Int(k.Word())})\n",
		planVar(receiver.GoName+method.GoName), symbolVar(receiver.GoName+method.GoName), self)
	b.WriteString("\truntime.KeepAlive(v)\n\treturn err\n\t})\n}\n\n")
}
