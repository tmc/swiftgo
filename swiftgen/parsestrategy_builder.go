package swiftgen

import (
	"bytes"
	"fmt"
	"sort"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// A ParseComponent is one specialization of Foundation's generic
// URL.ParseStrategy.ComponentParseStrategy<Component>, the argument of
// URL.ParseStrategy's component builders: Component is String for seven of
// them and Int for port(_:).
//
// It is not an owned value. A bound generic has no metadata accessor a
// caller can invoke without the generic arguments and their witness tables,
// so its metadata is resolved by mangled name at Open, and it has no
// factories to call either: its cases are built in Go storage by the enum's
// own value witnesses, the case number read from the case's WC symbol and
// written by destructiveInjectEnumTag, with the payload, when there is one,
// stored at offset zero first. That is what the compiler emits for
// .required and .defaultValue(x) at a call site (IR, measured).
type ParseComponent struct {
	// TypeName is the Swift spelling, qualified as the interface spells
	// the builder's parameter.
	TypeName string
	// GoName is the generated Go type.
	GoName string
	// Payload is the Go type of the defaultValue payload: string or int.
	Payload string
	// Mangled is the runtime's name for the type.
	Mangled string
	// Cases are the enum's cases, in declaration order.
	Cases []ParseComponentCase
}

// A ParseComponentCase is one case of a [ParseComponent].
type ParseComponentCase struct {
	// SwiftName is the case name and GoName the Go factory's suffix.
	SwiftName string
	GoName    string
	// Symbol is the case's WC symbol, which holds its case number. The
	// three are generic and shared by both specializations.
	Symbol string
	// Payload marks defaultValue(_:), the one case with a payload.
	Payload bool
}

// componentParseStrategyCases are the cases of ComponentParseStrategy, read
// from Foundation.tbd. They are listed rather than mangled: a generic enum
// case's symbol carries the enum's generic signature, a grammar the mangler
// has no measurement for, and each one is probed before it is used.
var componentParseStrategyCases = []ParseComponentCase{
	{"required", "Required", "$s10Foundation3URLV13ParseStrategyV09ComponentcD0O8requiredyAGy__xGAImSeRzSERzSHRzs8SendableRzlFWC", false},
	{"optional", "Optional", "$s10Foundation3URLV13ParseStrategyV09ComponentcD0O8optionalyAGy__xGAImSeRzSERzSHRzs8SendableRzlFWC", false},
	{"defaultValue", "DefaultValue", "$s10Foundation3URLV13ParseStrategyV09ComponentcD0O12defaultValueyAGy__xGxcAImSeRzSERzSHRzs8SendableRzlFWC", true},
}

const componentParseStrategy = "URL.ParseStrategy.ComponentParseStrategy"

// parseComponent answers the component type a builder parameter spells, or
// false when it is not one of the two measured specializations, the enum is
// not declared where the interface is expected to declare it, or a symbol or
// name it needs does not resolve.
func (g *Generator) parseComponent(spelling string) (ParseComponent, bool) {
	var payload, suffix string
	switch spelling {
	case "Foundation." + componentParseStrategy + "<Swift.String>":
		payload, suffix = "string", "String"
	case "Foundation." + componentParseStrategy + "<Swift.Int>":
		payload, suffix = "int", "Int"
	default:
		return ParseComponent{}, false
	}
	kinds, ok := g.parseComponentKinds()
	if !ok {
		return ParseComponent{}, false
	}
	mangled, err := swiftmangle.MangleTypeName(spelling, kinds)
	if err != nil {
		return ParseComponent{}, false
	}
	for _, c := range componentParseStrategyCases {
		if g.Probe(c.Symbol) != nil {
			return ParseComponent{}, false
		}
	}
	return ParseComponent{
		TypeName: spelling,
		GoName:   "URLParseStrategyComponentParseStrategy" + suffix,
		Payload:  payload,
		Mangled:  mangled,
		Cases:    componentParseStrategyCases,
	}, true
}

// parseComponentKinds answers the nominal kinds a builder's symbol names.
// ComponentParseStrategy is declared in an extension of URL.ParseStrategy,
// which [Generator.nominalKind] does not search, so its kind is read from
// that declaration here.
func (g *Generator) parseComponentKinds() (map[string]swiftmangle.Nominal, bool) {
	declared := false
	for i := range g.Decls {
		d := &g.Decls[i]
		if d.Kind == swiftinterface.KindEnum && d.Scope == swiftinterface.ScopeExtension &&
			d.ExtensionNominal == "URL.ParseStrategy" && nominalBaseName(d.Name) == "ComponentParseStrategy" {
			declared = true
			break
		}
	}
	if !declared {
		return nil, false
	}
	kinds := g.manglingTypeKinds(g.Module, "URL.ParseStrategy", nil)
	if kinds == nil {
		return nil, false
	}
	kinds[g.Module+"."+componentParseStrategy] = swiftmangle.Enum
	return kinds, true
}

// urlParseStrategyBuilders binds URL.ParseStrategy's component builders on
// the owned value v, which carries parse(_:), the one member that can read
// the strategy a builder answers.
//
// SIL, measured for all eight: (@in_guaranteed
// ComponentParseStrategy<T>, @in_guaranteed URL.ParseStrategy) -> @out
// URL.ParseStrategy, the shape of URL.FormatStyle's builders
// ([Generator.formatStyleBuilderBinding]). The component strategy is lent
// the wrapper's own storage, self is the owned value's, and the answer is a
// new owned value the caller must Close. Nothing is consumed.
//
// The neighbours stay refused. The memberwise
// init(scheme:user:password:host:port:path:query:fragment:) would make
// URL.ParseStrategy a receiver with a constructor rather than an owned value
// reached through URL.FormatStyle, a second shape for the same type. Its
// symbol mangles; the census reports it as "unmeasured: String parameter",
// and lifting that frees nothing: the eight ComponentParseStrategy<T>
// parameters have no measured Go lowering, and URL.ParseStrategy has no
// receiver wrapper (see "Levers already measured to be worth zero" in
// docs/specs/claude-md-narratives-2026-09-26.md). And the
// members of ComponentParseStrategy itself (description, ==, hash(into:),
// the Codable pair) are declared in the body of an enum that is itself
// declared in an extension of URL.ParseStrategy, which the parser refuses
// as a nested extension. RegexComponent.url(scheme:...), which takes the
// same eight arguments, extends a protocol of another module.
func (g *Generator) urlParseStrategyBuilders(v OwnedValue) []OwnedValueMethod {
	if g.Module != "Foundation" || v.TypeName != "URL.ParseStrategy" {
		return nil
	}
	var out []OwnedValueMethod
	for i := range g.Decls {
		d := &g.Decls[i]
		if d.Scope != swiftinterface.ScopeExtension || !d.ExtensionResolved ||
			d.ExtensionNominal != "URL.ParseStrategy" || d.ExtensionConformance ||
			d.Kind != swiftinterface.KindFunc || d.IsStatic || d.IsThrows || d.IsAsync || d.IsMutating ||
			len(d.Params) != 1 || d.Params[0].InOut || paramOwnershipReason(0, d.Params[0]) != "" ||
			len(d.Results) != 1 || d.Results[0] != "Foundation.URL.ParseStrategy" {
			continue
		}
		comp, ok := g.parseComponent(d.Params[0].Type)
		if !ok {
			continue
		}
		module := g.extensionManglingModuleOf(d)
		if module != g.Module {
			continue
		}
		kinds, _ := g.parseComponentKinds()
		labels := []string{d.Params[0].Label}
		symbol, err := swiftmangle.MangleFunc(swiftmangle.Func{
			Module: module, NominalModule: module, Name: d.Name,
			Nominal: v.TypeName, NominalKind: swiftmangle.Struct,
			Params: []string{d.Params[0].Type}, Labels: labels, Result: d.Results[0],
			TypeKinds: kinds,
		})
		if err != nil || g.Probe(symbol) != nil {
			continue
		}
		c := comp
		out = append(out, OwnedValueMethod{
			Identity: declIdentity(d), SwiftName: d.Name, Labels: labels,
			GoName: exportedName(d.Name), Symbol: symbol,
			Result:    OwnedValue{TypeName: v.TypeName, GoName: v.GoName, Metadata: v.Metadata, MetadataPlan: v.MetadataPlan},
			Component: &c,
			Plan: swiftcall.Plan{
				Symbol:         symbol,
				Self:           swiftcall.SelfPointer,
				IndirectResult: true,
				Args:           valueChainPlacements([]string{"*" + comp.GoName}),
			},
		})
	}
	return out
}

// parseComponents answers the component types the package's builders take,
// once each, ordered by Go name.
func parseComponents(res *Result) []ParseComponent {
	seen := make(map[string]bool)
	var out []ParseComponent
	for _, v := range res.OwnedValues {
		for _, m := range v.Methods {
			if m.Component == nil || seen[m.Component.GoName] {
				continue
			}
			seen[m.Component.GoName] = true
			out = append(out, *m.Component)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].GoName < out[j].GoName })
	return out
}

func parseComponentTypeVar(goName string) string { return "type" + goName }

func parseComponentCaseVar(p ParseComponent, c ParseComponentCase) string {
	return symbolVar("Case" + p.GoName + c.GoName)
}

// parseComponentHandleSymbols answers the WC symbols Open resolves.
func parseComponentHandleSymbols(res *Result) []handleSymbol {
	var out []handleSymbol
	for _, p := range parseComponents(res) {
		for _, c := range p.Cases {
			out = append(out, handleSymbol{c.Symbol, parseComponentCaseVar(p, c)})
		}
	}
	return out
}

// emitParseComponentFields writes the Handle fields holding each component
// type's metadata.
func emitParseComponentFields(b *bytes.Buffer, res *Result) {
	for _, p := range parseComponents(res) {
		fmt.Fprintf(b, "\t%s swiftruntime.Type\n", parseComponentTypeVar(p.GoName))
	}
}

// emitParseComponentOpen resolves each component type's metadata by name, so
// a host whose Foundation lacks it fails Open rather than the first call.
func emitParseComponentOpen(b *bytes.Buffer, pkg string, res *Result) {
	for _, p := range parseComponents(res) {
		fmt.Fprintf(b, "\tlib.%s, err = lib.runtime.TypeByMangledName(%q)\n", parseComponentTypeVar(p.GoName), p.Mangled)
		fmt.Fprintf(b, "\tif err != nil {\n\t\treturn nil, fmt.Errorf(%q, err)\n\t}\n", pkg+": open "+p.TypeName+": %w")
	}
}

// emitParseComponents writes each component type and its case factories.
func (g *Generator) emitParseComponents(b *bytes.Buffer, pkg string, res *Result) {
	for _, p := range parseComponents(res) {
		g.emitParseComponent(b, pkg, p)
	}
}

func (g *Generator) emitParseComponent(b *bytes.Buffer, pkg string, p ParseComponent) {
	name := p.GoName
	closed := pkg + ": " + name + ": %w"
	writeWrappedComment(b, fmt.Sprintf(
		"%s owns one %s: how a URL.ParseStrategy treats one URL component. "+
			"A value exists only because one of the %s factories below built it, "+
			"in storage sized from the type's own value witness table, and Close "+
			"destroys it through the same table. The builders borrow it; the caller "+
			"still owns it after the call and must Close it.",
		name, p.TypeName, name))
	fmt.Fprintf(b, "type %s struct {\n\tlib *Handle\n\tgen uint64\n\tvalue *swiftruntime.ManagedValue\n}\n\n", name)

	fmt.Fprintf(b, "func (v *%s) check(lib *Handle) error {\n", name)
	b.WriteString("\tif v == nil || v.lib == nil || v.value == nil {\n")
	fmt.Fprintf(b, "\t\treturn fmt.Errorf(%q, swiftcall.ErrClosed)\n\t}\n", closed)
	b.WriteString("\tif lib != nil && v.lib != lib {\n")
	fmt.Fprintf(b, "\t\treturn fmt.Errorf(%q, swiftcall.ErrForeignHandle)\n\t}\n", closed)
	b.WriteString("\tif v.lib.gen == 0 || v.gen != v.lib.gen {\n")
	fmt.Fprintf(b, "\t\treturn fmt.Errorf(%q, swiftcall.ErrClosed)\n\t}\n", closed)
	b.WriteString("\treturn nil\n}\n\n")

	for _, c := range p.Cases {
		if c.Payload {
			writeWrappedComment(b, fmt.Sprintf(
				"%s%s builds .%s(a0). The payload is moved into the value, which owns it until Close.",
				name, c.GoName, c.SwiftName))
			fmt.Fprintf(b, "func (lib *Handle) %s%s(a0 %s) (*%s, error) {\n", name, c.GoName, p.Payload, name)
		} else {
			writeWrappedComment(b, fmt.Sprintf("%s%s builds .%s.", name, c.GoName, c.SwiftName))
			fmt.Fprintf(b, "func (lib *Handle) %s%s() (*%s, error) {\n", name, c.GoName, name)
		}
		b.WriteString("\tif err := lib.check(); err != nil { return nil, err }\n")
		fmt.Fprintf(b, "\ttag, err := swiftruntime.EnumCaseTag(lib.%s)\n\tif err != nil { return nil, err }\n", parseComponentCaseVar(p, c))
		fmt.Fprintf(b, "\ttyp := lib.%s\n", parseComponentTypeVar(name))
		b.WriteString("\tvalue, err := swiftruntime.NewManagedValue(typ)\n\tif err != nil { return nil, err }\n")
		if c.Payload {
			switch p.Payload {
			case "string":
				b.WriteString("\ts, err := swiftstring.FromUTF8(a0)\n\tif err != nil { value.Discard(); return nil, err }\n")
				b.WriteString("\t*(*swiftstring.String)(value.Pointer()) = s\n")
			case "int":
				b.WriteString("\t*(*int)(value.Pointer()) = a0\n")
			}
		}
		b.WriteString("\tif err := typ.InjectEnumTag(value.Pointer(), tag); err != nil {\n")
		if c.Payload && p.Payload == "string" {
			b.WriteString("\t\t_ = s.Release()\n")
		}
		b.WriteString("\t\tvalue.Discard()\n\t\treturn nil, err\n\t}\n")
		b.WriteString("\tvalue.SetInitialized()\n")
		fmt.Fprintf(b, "\treturn &%s{lib: lib, gen: lib.gen, value: value}, nil\n}\n\n", name)
	}

	fmt.Fprintf(b, "// Close ends this value's life, exactly once, through the type's own\n")
	fmt.Fprintf(b, "// destroy witness.\n")
	fmt.Fprintf(b, "func (v *%s) Close() error {\n", name)
	b.WriteString("\tif v == nil || v.lib == nil || v.value == nil { return nil }\n")
	b.WriteString("\terr := v.value.Destroy()\n\tv.value = nil\n\treturn err\n}\n\n")
}

// emitParseStrategyBuilder writes one component builder of the owned value v.
func (g *Generator) emitParseStrategyBuilder(b *bytes.Buffer, v OwnedValue, m OwnedValueMethod) {
	name := v.GoName
	comp := m.Component.GoName
	writeWrappedComment(b, fmt.Sprintf(
		"%s calls %s.%s(%s). It answers a new %s.%s by value, through the "+
			"indirect-result register, and the caller owns it and must Close it. "+
			"a0 is borrowed, not consumed: the caller still owns it.",
		m.GoName, v.TypeName, m.SwiftName, swiftSelector(m.Labels), g.Module, v.TypeName))
	fmt.Fprintf(b, "func (v *%s) %s(a0 *%s) (*%s, error) {\n", name, m.GoName, comp, name)
	b.WriteString("\tif err := v.check(nil); err != nil { return nil, err }\n")
	b.WriteString("\tif err := a0.check(v.lib); err != nil { return nil, err }\n")
	b.WriteString("\targs := []swiftcall.Arg{swiftcall.Int(uintptr(a0.value.Pointer()))}\n")
	fmt.Fprintf(b, "\tmeta, err := %s.Execute(v.lib.%s, 0, 0, nil)\n", planVar("OwnedMetadata"+name), symbolVar("OwnedMetadata"+name))
	b.WriteString("\tif err != nil { return nil, err }\n")
	b.WriteString("\ttyp, err := v.lib.runtime.TypeFromPointer(meta.R1)\n\tif err != nil { return nil, err }\n")
	b.WriteString("\tresult, err := swiftruntime.NewManagedValue(typ)\n\tif err != nil { return nil, err }\n")
	fmt.Fprintf(b, "\t_, err = %s.Execute(v.lib.%s, uintptr(v.value.Pointer()), uintptr(result.Pointer()), args)\n",
		planVar(name+m.GoName), symbolVar(name+m.GoName))
	b.WriteString("\truntime.KeepAlive(v)\n\truntime.KeepAlive(a0)\n")
	b.WriteString("\tif err != nil { result.Discard(); return nil, err }\n")
	b.WriteString("\tresult.SetInitialized()\n")
	fmt.Fprintf(b, "\treturn &%s{lib: v.lib, gen: v.lib.gen, value: result}, nil\n}\n\n", name)
}

// parseBuilderDefaults are the defaultValue payloads the builder rows use,
// one per component and each unlike anything an input carries, so a row
// that defaults a component shows which payload reached which component.
// The password is longer than fifteen bytes, so it is a heap String and not
// a small one packed into the two words.
var parseBuilderDefaults = map[string]string{
	"scheme":   `"ftp"`,
	"user":     `"dfltuser"`,
	"password": `"default-password-on-heap"`,
	"host":     `"default.example"`,
	"port":     `8080`,
	"path":     `"/default"`,
	"query":    `"d=1"`,
	"fragment": `"dfrag"`,
}

// parseBuilderOptions renders the component strategies a builder's rows
// pass, as Swift spells them and as the Go closure that builds them.
func parseBuilderOptions(m OwnedValueMethod) (swift, goExpr []string) {
	p := m.Component
	for _, c := range p.Cases {
		if !c.Payload {
			swift = append(swift, "."+c.SwiftName)
			goExpr = append(goExpr, "lib."+p.GoName+c.GoName)
			continue
		}
		lit := parseBuilderDefaults[m.SwiftName]
		swift = append(swift, "."+c.SwiftName+"("+lit+")")
		goExpr = append(goExpr, fmt.Sprintf("func() (*%s, error) { return lib.%s%s(%s) }", p.GoName, p.GoName, c.GoName, lit))
	}
	return swift, goExpr
}

// parseBuilderStyles are the styles the builder rows start from: the uniform
// ones of [Generator.parseStrategyStyles], which require every component or
// none, so a builder's option both tightens and relaxes its component
// against some base.
func (g *Generator) parseBuilderStyles(arm ReceiverBinding) [][]int {
	var out [][]int
	for _, style := range g.parseStrategyStyles(arm) {
		uniform := true
		for _, k := range style {
			uniform = uniform && k == style[0]
		}
		if uniform {
			out = append(out, style)
		}
	}
	return out
}

// parseStrategyBuilders answers the component builders the owned value
// goName carries.
func parseStrategyBuilders(owned []OwnedValue, goName string) []OwnedValueMethod {
	var out []OwnedValueMethod
	for _, v := range owned {
		if v.GoName != goName {
			continue
		}
		for _, m := range v.Methods {
			if m.Component != nil {
				out = append(out, m)
			}
		}
	}
	return out
}

func parseBuilderVerifyName(arm ReceiverBinding, property PropertyBinding, m OwnedValueMethod) string {
	return parseStrategyVerifyName(arm, property) + m.GoName
}

// emitParseBuilderVerifyHelpers writes the Go side of a builder's rows: build
// the style, read its strategy, apply the builder, close everything the
// answer could alias, then parse with the answer and render the outcome as
// [emitParseStrategyVerifyHelper] does.
func emitParseBuilderVerifyHelpers(b *bytes.Buffer, arm ReceiverBinding, property PropertyBinding, owned []OwnedValue) {
	for _, m := range parseStrategyBuilders(owned, property.ValueResultGo) {
		fmt.Fprintf(b, "func %s(", parseBuilderVerifyName(arm, property, m))
		for i, typ := range arm.InitParams {
			fmt.Fprintf(b, "a%d func() (%s, error), ", i, typ)
		}
		fmt.Fprintf(b, "opt func() (*%s, error), input string) string {\n", m.Component.GoName)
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
		fmt.Fprintf(b, "\tbase, err := v.%s()\n\tif err != nil { panic(err) }\n", property.GoName)
		b.WriteString("\tif err := v.Close(); err != nil { panic(err) }\n")
		b.WriteString("\toption, err := opt()\n\tif err != nil { panic(err) }\n")
		fmt.Fprintf(b, "\tps, err := base.%s(option)\n\tif err != nil { panic(err) }\n", m.GoName)
		b.WriteString("\tif err := base.Close(); err != nil { panic(err) }\n")
		b.WriteString("\tif err := option.Close(); err != nil { panic(err) }\n")
		emitParseRender(b)
	}
}

// emitParseBuilderRows writes one row per builder, base style, component
// strategy and input: Swift applies the same builder to the same style's
// parseStrategy and parses.
func (g *Generator) emitParseBuilderRows(b *bytes.Buffer, arm ReceiverBinding, property PropertyBinding, owned []OwnedValue) {
	for _, m := range parseStrategyBuilders(owned, property.ValueResultGo) {
		optSwift, optGo := parseBuilderOptions(m)
		for k, style := range g.parseBuilderStyles(arm) {
			swiftArgs, args := g.parseStrategyStyleArgs(arm, style)
			recv := g.receiverSwiftExpr(arm, swiftArgs)
			for o := range optSwift {
				for i, in := range g.parseStrategyInputs() {
					swiftExpr := "{ () -> String in do { let u = try " + recv + "." + property.Name + "." +
						m.SwiftName + "(" + optSwift[o] + ").parse(" + swiftStringLiteral(in) +
						"); return \"ok:\" + u.absoluteString } catch { return \"threw\" } }()"
					fmt.Fprintf(b, "\t\t{ Name: %q, Swift: %q, Go: func() string { return %s(%s, %s, %q) } },\n",
						fmt.Sprintf("%s.%s(_:).parse(_:)/%d/%d/%d", arm.caseName(property.Name), m.SwiftName, k, o, i), swiftExpr,
						parseBuilderVerifyName(arm, property, m), args, optGo[o], in)
				}
			}
		}
	}
}

// emitParseRender finishes a parse helper: parse input with ps, close ps,
// and render the outcome.
func emitParseRender(b *bytes.Buffer) {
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
