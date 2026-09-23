package swiftgen

import (
	"bytes"
	"fmt"
	"sort"
	"strings"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// An OwnedValueMethod is one method bound on an owned value that no receiver
// wrapper stands for. There is exactly one: URL.ParseStrategy.parse(_:),
// reached from [Generator.urlParseStrategyParse]. It is a field of its own
// rather than a [MethodBinding] because the receiver method emitters assume a
// constructor the owned value does not have.
type OwnedValueMethod struct {
	// Identity is the census identity of the declaration.
	Identity string
	// SwiftName and Labels spell the Swift selector.
	SwiftName string
	Labels    []string
	// GoName is the generated method.
	GoName string
	// Symbol is the entry point and Plan the call.
	Symbol string
	Plan   swiftcall.Plan
	// Result is the owned value the call answers through the
	// indirect-result register.
	Result OwnedValue
}

// urlParseStrategyGetter reports whether d is Foundation's
// URL.FormatStyle.parseStrategy, a get-only property declared in the
// ParseableFormatStyle conformance extension of a nested type. The
// extension's own gates exempt it by name in swiftinterface; this names the
// same declaration on the binding side.
func (g *Generator) urlParseStrategyGetter(d *swiftinterface.Decl) bool {
	return g.Module == "Foundation" && d.Scope == swiftinterface.ScopeExtension && d.ExtensionResolved &&
		d.ExtensionNominal == "URL.FormatStyle" && d.Kind == swiftinterface.KindVar &&
		d.Name == "parseStrategy" && !d.IsStatic && !d.IsThrows && !d.IsAsync &&
		len(d.Accessors) == 1 && d.Accessors[0] == "get" &&
		len(d.Results) == 1 && d.Results[0] == "Foundation.URL.ParseStrategy"
}

// urlParseStrategyGetterBinding binds URL.FormatStyle.parseStrategy as an
// owned-value property of the URLFormatStyle receiver.
//
// SIL, measured: (@in_guaranteed URL.FormatStyle) -> @out URL.ParseStrategy.
// That is the convention [Generator.ownedValuePropertyBinding] already emits
// for a body getter -- self is the address of the receiver's storage, the
// answer arrives through x8 into storage sized from URL.ParseStrategy's own
// value witness table -- so only the mangling differs: the nominal is the
// extension's, not d.ParentType, which an extension member spells with its
// module prefix.
func (g *Generator) urlParseStrategyGetterBinding(d *swiftinterface.Decl, kind swiftmangle.Nominal) (PropertyBinding, string) {
	const spelling = "Foundation.URL.ParseStrategy"
	owned, ok := g.ownedValueFor(spelling)
	if !ok {
		return PropertyBinding{}, "unsupported property type " + spelling + "; no owned value is emitted for it"
	}
	module := g.extensionManglingModuleOf(d)
	if module != g.Module {
		return PropertyBinding{}, extensionTwoModules
	}
	if g.propertyBindingVisit != nil {
		g.propertyBindingVisit(d)
	}
	getter, err := swiftmangle.MangleAccessor(swiftmangle.Property{
		Module: module, Nominal: d.ExtensionNominal, NominalKind: kind,
		Name: d.Name, Type: spelling,
		TypeKinds: g.manglingTypeKinds(module, d.ExtensionNominal, []string{spelling}),
	}, swiftmangle.Get)
	if err != nil {
		return PropertyBinding{}, "getter mangler: " + err.Error()
	}
	if err := g.Probe(getter); err != nil {
		return PropertyBinding{}, "getter symbol " + getter + " did not probe: " + err.Error()
	}
	return PropertyBinding{
		Identity: declIdentity(d), Name: d.Name, GoName: exportedName(d.Name),
		Getter: getter, Type: "*" + owned.GoName, IsComputed: true,
		ValueResult: owned.TypeName, ValueResultGo: owned.GoName, OwnedValue: owned,
		urlParseStrategy: true,
		GetterPlan: swiftcall.Plan{
			Symbol:         getter,
			Self:           swiftcall.SelfPointer,
			IndirectResult: true,
		},
	}, ""
}

// urlParseStrategyParse binds URL.ParseStrategy.parse(_: String) throws ->
// URL on the owned value v, or answers false.
//
// SIL, measured: (@guaranteed String, @in_guaranteed URL.ParseStrategy) ->
// (@out URL, @error any Error). Nothing is consumed: the String is released
// by the caller after the call and self stays the owned value's. On the
// error edge the caller of that SIL does nothing to the @out buffer but
// deallocate it, so the storage is uninitialized after a throw and is
// discarded, not destroyed. This is the x8-and-x21 pairing
// [Generator.valueChainMethodBinding] refuses as unmeasured; the SIL is the
// measurement for this one entry point, and the differential's throwing
// rows and TestURLParseStrategyOwnership are its teeth.
func (g *Generator) urlParseStrategyParse(v OwnedValue) (OwnedValueMethod, bool) {
	if g.Module != "Foundation" || v.TypeName != "URL.ParseStrategy" {
		return OwnedValueMethod{}, false
	}
	var d *swiftinterface.Decl
	for i := range g.Decls {
		c := &g.Decls[i]
		if c.Scope == swiftinterface.ScopeExtension && c.ExtensionResolved &&
			c.ExtensionNominal == "URL.ParseStrategy" && c.Kind == swiftinterface.KindFunc &&
			c.Name == "parse" && c.IsThrows && !c.IsStatic && !c.IsAsync && !c.IsMutating &&
			len(c.Params) == 1 && c.Params[0].Type == "Swift.String" && !c.Params[0].InOut &&
			paramOwnershipReason(0, c.Params[0]) == "" &&
			len(c.Results) == 1 && c.Results[0] == "Foundation.URL" {
			d = c
			break
		}
	}
	if d == nil {
		return OwnedValueMethod{}, false
	}
	result, ok := g.ownedValueFor(d.Results[0])
	if !ok {
		return OwnedValueMethod{}, false
	}
	module := g.extensionManglingModuleOf(d)
	if module != g.Module {
		return OwnedValueMethod{}, false
	}
	params := swiftParamTypes(d.Params)
	labels := []string{d.Params[0].Label}
	symbol, err := swiftmangle.MangleFunc(swiftmangle.Func{
		Module: module, NominalModule: module, Name: d.Name,
		Nominal: v.TypeName, NominalKind: swiftmangle.Struct,
		Params: params, Labels: labels, Result: d.Results[0], Throws: true,
		TypeKinds: g.manglingTypeKinds(module, v.TypeName, append(append([]string{}, params...), d.Results[0])),
	})
	if err != nil || g.Probe(symbol) != nil {
		return OwnedValueMethod{}, false
	}
	return OwnedValueMethod{
		Identity: declIdentity(d), SwiftName: d.Name, Labels: labels,
		GoName: exportedName(d.Name), Symbol: symbol, Result: result,
		Plan: swiftcall.Plan{
			Symbol:         symbol,
			Self:           swiftcall.SelfPointer,
			IndirectResult: true,
			Args:           valueChainPlacements([]string{"string"}),
			Throws:         true,
		},
	}, true
}

// ownedValueMethods attaches the owned-value methods to out and adds each
// method's result type to out when no binding answered it yet: the call
// reads that type's metadata through its OwnedMetadata plan.
func (g *Generator) ownedValueMethods(out []OwnedValue, receivers []ReceiverBinding) []OwnedValue {
	var results []OwnedValue
	for i := range out {
		if receiverNamed(receivers, out[i].GoName) {
			continue
		}
		if m, ok := g.urlParseStrategyParse(out[i]); ok {
			out[i].Methods = append(out[i].Methods, m)
			results = append(results, m.Result)
		}
	}
	for _, r := range results {
		seen := false
		for _, v := range out {
			seen = seen || v.GoName == r.GoName
		}
		if !seen {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].GoName < out[j].GoName })
	return out
}

// acceptOwnedValueMethods moves the declaration of each emitted owned-value
// method from Refused to Accepted. The refusal loop names it before the owned
// value that carries it exists, as it does an owned-value property.
func (g *Generator) acceptOwnedValueMethods(res *Result) {
	symbols := make(map[string]string)
	for _, v := range res.OwnedValues {
		if receiverNamed(res.Receivers, v.GoName) {
			continue
		}
		for _, m := range v.Methods {
			symbols[m.Identity] = m.Symbol
		}
	}
	if len(symbols) == 0 {
		return
	}
	kept := res.Refused[:0]
	for _, r := range res.Refused {
		d := &g.Decls[r.Index]
		if sym, ok := symbols[declIdentity(d)]; ok && d.Kind == swiftinterface.KindFunc {
			res.Accepted = append(res.Accepted, acceptedDeclaration(r.Index, d, sym))
			continue
		}
		kept = append(kept, r)
	}
	res.Refused = kept
}

// emitOwnedValueMethod writes one owned-value method. A Swift throw is
// returned wrapping a *swiftruntime.SwiftError and the answer's storage,
// which the callee left uninitialized, is discarded without a destroy.
func (g *Generator) emitOwnedValueMethod(b *bytes.Buffer, pkg string, v OwnedValue, m OwnedValueMethod) {
	name := v.GoName
	out := m.Result.GoName
	writeWrappedComment(b, fmt.Sprintf(
		"%s calls %s.%s(%s). It answers a %s.%s by value, through the "+
			"indirect-result register, and the caller owns it and must Close it. "+
			"A Swift throw is returned as an error wrapping a *swiftruntime.SwiftError, "+
			"with a nil value.",
		m.GoName, v.TypeName, m.SwiftName, swiftSelector(m.Labels), g.Module, m.Result.TypeName))
	fmt.Fprintf(b, "func (v *%s) %s(a0 string) (*%s, error) {\n", name, m.GoName, out)
	b.WriteString("\tif err := v.check(nil); err != nil { return nil, err }\n")
	fmt.Fprintf(b, "\t%s, err := swiftstring.FromUTF8(a0)\n", stringVar(0))
	b.WriteString("\tif err != nil { return nil, err }\n")
	fmt.Fprintf(b, "\tdefer func() { _ = %s.Release() }()\n", stringVar(0))
	fmt.Fprintf(b, "\targs := []swiftcall.Arg{{Lo: uintptr(%s.CountAndFlags), Hi: %s.Object, Kind: swiftcall.KindInt}}\n", stringVar(0), stringVar(0))
	fmt.Fprintf(b, "\tmeta, err := %s.Execute(v.lib.%s, 0, 0, nil)\n", planVar("OwnedMetadata"+out), symbolVar("OwnedMetadata"+out))
	b.WriteString("\tif err != nil { return nil, err }\n")
	b.WriteString("\ttyp, err := v.lib.runtime.TypeFromPointer(meta.R1)\n\tif err != nil { return nil, err }\n")
	b.WriteString("\tresult, err := swiftruntime.NewManagedValue(typ)\n\tif err != nil { return nil, err }\n")
	fmt.Fprintf(b, "\tr, err := %s.Execute(v.lib.%s, uintptr(v.value.Pointer()), uintptr(result.Pointer()), args)\n",
		planVar(name+m.GoName), symbolVar(name+m.GoName))
	b.WriteString("\truntime.KeepAlive(v)\n")
	b.WriteString("\tif err != nil { result.Discard(); return nil, err }\n")
	b.WriteString("\tif r.Err != 0 {\n")
	b.WriteString("\t\tresult.Discard()\n")
	b.WriteString("\t\tthrown := swiftruntime.ExtractError(r.Err)\n")
	b.WriteString("\t\tv.lib.runtime.ErrorRelease(r.Err)\n")
	fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%q, thrown)\n\t}\n", pkg+": "+name+"."+m.GoName+": %w")
	b.WriteString("\tresult.SetInitialized()\n")
	fmt.Fprintf(b, "\treturn &%s{lib: v.lib, gen: v.lib.gen, value: result}, nil\n}\n\n", out)
}

// parseStrategyExtraInputs are the strings every parse row set adds to the
// URL(string:) verify-sample rows.
//
// The first six lack a component the default style requires -- scheme,
// host or path -- so a style that requires one throws on them and one that
// requires none parses them: the rows take both branches of the call, and a
// binding that swallowed the error, or reported one on every input,
// disagrees with Swift on some row. The last five each carry exactly one of
// the optional components (user and password together, since a password
// needs a user), so the style that requires that component alone parses
// that input and throws on the others. Without them the user, password,
// port, query and fragment styles answered identically over the sample
// rows, measured, and a binding that swapped two of those options agreed
// with Swift on every row.
var parseStrategyExtraInputs = []string{
	"", "not a url", "http://example.com", "example.com/path", "/usr/bin", "mailto:a@b.c",
	"https://ann@h.example/p", "https://ann:pw@h.example/p", "https://h.example:81/p",
	"https://h.example/p?q=1", "https://h.example/p#f",
}

// parseStrategyInputs answers the strings the parse rows parse: the RFC 3986
// rows the verify samples record for URL(string:), then
// parseStrategyExtraInputs.
func (g *Generator) parseStrategyInputs() []string {
	var out []string
	if g.VerifySamples != nil {
		for _, s := range g.VerifySamples.Bindings {
			if s.Identity != urlStringInitIdentity {
				continue
			}
			for _, r := range s.StringRows {
				if len(r) == 1 {
					out = append(out, r[0])
				}
			}
		}
	}
	return append(out, parseStrategyExtraInputs...)
}

// parseStrategyStyles answers the styles the parse rows build, each as one
// factory index per initializer position, or nil when some position is not
// an option with at least two static factories.
//
// The format(_:) rotation is not reused. It gives neighbouring positions
// different options, so every one of its styles requires several
// components, and measured over the parse inputs its three styles answered
// identically: one URL parsed and every other input threw. A binding that
// ignored the style would have agreed with all of them. So there are two
// families instead. The uniform styles set every position to one factory:
// under .always every component is required, under .never and
// .omitIfHTTPFamily none is. The single styles set one position to the
// first factory and the rest to the second, which requires exactly that
// component, so a binding that handed one position another's option
// disagrees on the inputs that have one component and lack the other.
func (g *Generator) parseStrategyStyles(arm ReceiverBinding) [][]int {
	period := 1
	for _, p := range arm.InitParams {
		n := len(g.ownedOptionFactoriesGo(p))
		if n < 2 {
			return nil
		}
		period = lcm(period, n)
	}
	var out [][]int
	for k := 0; k < period; k++ {
		style := make([]int, len(arm.InitParams))
		for i := range style {
			style[i] = k
		}
		out = append(out, style)
	}
	for j := range arm.InitParams {
		style := make([]int, len(arm.InitParams))
		for i := range style {
			style[i] = 1
		}
		style[j] = 0
		out = append(out, style)
	}
	return out
}

// parseStrategyStyleArgs renders one style's initializer arguments as Swift
// spells them and as the Go factories that build them, which the helper
// calls and closes.
func (g *Generator) parseStrategyStyleArgs(arm ReceiverBinding, style []int) (swift, goArgs string) {
	var sw, gs []string
	for i, p := range arm.InitParams {
		fs := g.ownedOptionFactoriesGo(p)
		f := fs[style[i]%len(fs)]
		lit := "." + f.swiftName
		if label := arm.InitLabels[i]; label != "" {
			lit = label + ": " + lit
		}
		sw = append(sw, lit)
		gs = append(gs, "lib."+f.goName)
	}
	return strings.Join(sw, ", "), strings.Join(gs, ", ")
}

// parseStrategyVerifyName is the Go helper the parse rows call.
func parseStrategyVerifyName(arm ReceiverBinding, property PropertyBinding) string {
	return "swiftVerifyParse" + arm.GoName + arm.arm + property.GoName
}

// emitParseStrategyVerifyHelper writes the Go side of the parse rows: build
// the style, read its parse strategy, parse, and render "threw" for a Swift
// throw and "ok:" and the URL's absoluteString otherwise, the way the Swift
// side does. An error that is not a Swift throw, a throw that also answered
// a value, and a nil value with no error each render as a string Swift never
// prints, so a binding that failed before the call cannot pass for one that
// threw, and a broken binding reds its own row rather than the whole test.
func emitParseStrategyVerifyHelper(b *bytes.Buffer, arm ReceiverBinding, property PropertyBinding) {
	fmt.Fprintf(b, "func %s(", parseStrategyVerifyName(arm, property))
	for i, typ := range arm.InitParams {
		fmt.Fprintf(b, "a%d func() (%s, error), ", i, typ)
	}
	b.WriteString("input string) string {\n")
	for i := range arm.InitParams {
		fmt.Fprintf(b, "\to%d, err := a%d()\n\tif err != nil { panic(err) }\n", i, i)
	}
	fmt.Fprintf(b, "\tv, err := lib.%s(", arm.primaryConstructor())
	for i := range arm.InitParams {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "o%d", i)
	}
	b.WriteString(")\n\tif err != nil { panic(err) }\n")
	emitCloseValueArgs(b, arm, arm.InitParams, "o")
	fmt.Fprintf(b, "\tps, err := v.%s()\n\tif err != nil { panic(err) }\n", property.GoName)
	b.WriteString("\tif err := v.Close(); err != nil { panic(err) }\n")
	b.WriteString("\tu, err := ps.Parse(input)\n")
	b.WriteString("\tif cerr := ps.Close(); cerr != nil { panic(cerr) }\n")
	b.WriteString("\tif err != nil {\n")
	b.WriteString("\t\tvar thrown *swiftruntime.SwiftError\n")
	b.WriteString("\t\tif !errors.As(err, &thrown) { panic(err) }\n")
	b.WriteString("\t\tif u != nil { return \"threw and answered a value\" }\n")
	b.WriteString("\t\treturn \"threw\"\n\t}\n")
	b.WriteString("\tif u == nil { return \"no error and no value\" }\n")
	b.WriteString("\ts, err := u.AbsoluteString()\n\tif err != nil { panic(err) }\n")
	b.WriteString("\tif err := u.Close(); err != nil { panic(err) }\n")
	b.WriteString("\treturn \"ok:\" + s\n}\n\n")
}

// emitParseStrategyRows writes one differential row per style and input:
// Swift parses with the same style's parseStrategy and renders the same two
// outcomes the helper does.
func (g *Generator) emitParseStrategyRows(b *bytes.Buffer, arm ReceiverBinding, property PropertyBinding) {
	for k, style := range g.parseStrategyStyles(arm) {
		swiftArgs, args := g.parseStrategyStyleArgs(arm, style)
		recv := g.receiverSwiftExpr(arm, swiftArgs)
		for i, in := range g.parseStrategyInputs() {
			swiftExpr := "{ () -> String in do { let u = try " + recv + "." + property.Name +
				".parse(" + swiftStringLiteral(in) + "); return \"ok:\" + u.absoluteString } catch { return \"threw\" } }()"
			fmt.Fprintf(b, "\t\t{ Name: %q, Swift: %q, Go: func() string { return %s(%s, %q) } },\n",
				fmt.Sprintf("%s.parse(_:)/%d/%d", arm.caseName(property.Name), k, i), swiftExpr,
				parseStrategyVerifyName(arm, property), args, in)
		}
	}
}

// ownedValueHasMethod reports whether the owned value goName carries a bound
// method of that Go name.
func ownedValueHasMethod(owned []OwnedValue, goName, method string) bool {
	for _, v := range owned {
		if v.GoName != goName {
			continue
		}
		for _, m := range v.Methods {
			if m.GoName == method {
				return true
			}
		}
	}
	return false
}
