package swiftgen

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// An optionFactory is one nullary static getter that answers a value of an
// owned option type: the Swift member name the differential spells as
// .name, and the Go method on the package handle that makes the same value.
type optionFactory struct {
	swiftName string
	goName    string
	valueGo   string
}

// ownedOptionFactories answers the static getters this module binds for the
// resilient struct typeName, in declaration order.
//
// They are what makes an owned option parameter usable at all: the option
// type declares no initializer this package can call, so a Go caller holds a
// value of it only because one of these produced it. The differential needs
// them for the same reason, and needs at least two, because one value cannot
// be told from a constant.
func (g *Generator) ownedOptionFactories(typeName string) []optionFactory {
	if fs, ok := g.optionFactories[typeName]; ok {
		return fs
	}
	var out []optionFactory
	for i := range g.Decls {
		d := &g.Decls[i]
		if !staticGetterOwned(d) || len(d.Results) != 1 {
			continue
		}
		if strings.TrimPrefix(g.resolveAlias(d.Results[0]), g.Module+".") != typeName {
			continue
		}
		b, why := g.bindStaticGetter(d)
		if why != "" || b.ValueResult != typeName {
			continue
		}
		out = append(out, optionFactory{swiftName: d.Name, goName: b.GoName, valueGo: b.ValueResultGo})
	}
	if g.optionFactories == nil {
		g.optionFactories = make(map[string][]optionFactory)
	}
	g.optionFactories[typeName] = out
	return out
}

// ownedOptionFactoriesGo is [Generator.ownedOptionFactories] keyed by the Go
// parameter spelling, for the sample schedule, which sees only that.
func (g *Generator) ownedOptionFactoriesGo(goType string) []optionFactory {
	name := strings.TrimPrefix(goType, "*")
	if name == goType {
		return nil
	}
	for typeName, fs := range g.optionFactories {
		if receiverGoName(typeName) == name {
			return fs
		}
	}
	return nil
}

// receiverOwnedOptionParam admits an initializer parameter whose type is a
// resilient struct nested in the receiver's own type and made only by that
// type's static getters: URL.FormatStyle's ComponentDisplayOption and
// HostDisplayOption. It travels as one integer word, the address of storage
// holding the value.
//
// Who destroys that storage is read from the declaration, not from the type:
// [initializerCallerDestroys] is false for a parameter spelled with no
// ownership modifier, which an initializer takes @in (SIL, measured for
// URL.FormatStyle.init(scheme:user:password:host:port:path:query:fragment:)),
// so the emitted call hands the callee a fresh copy it may consume and the Go
// value stays its wrapper's. A __shared or borrowing parameter is lent the
// wrapper's own storage.
//
// The receiver is named, not described. Nesting alone admitted
// RealityFoundation's InputTargetComponent.init(allowedInputTypes:), whose
// InputType has the same shape and was compared against no oracle; a
// convention argued from the ABI is not a measurement of that type. Only
// Foundation's URL.FormatStyle carries a differential and an ownership gate.
func (g *Generator) receiverOwnedOptionParam(nominal string, i int, p swiftinterface.Param) (string, bool) {
	if g.Module != "Foundation" || nominal != "URL.FormatStyle" ||
		p.InOut || p.Escaping || paramOwnershipReason(i, p) != "" {
		return "", false
	}
	v, ok := g.ownedValueFor(g.resolveAlias(p.Type))
	if !ok || !strings.HasPrefix(v.TypeName, nominal+".") {
		return "", false
	}
	if len(g.ownedOptionFactories(v.TypeName)) < 2 {
		return "", false
	}
	return "*" + v.GoName, true
}

// urlStringInitIdentity is the constructor the format(_:) differential builds
// its URL arguments with, and the key of their rows in the verify samples.
const urlStringInitIdentity = "Foundation.URL.init?(string: Swift.String)"

// formatStyleURLParam reports whether d is URL.FormatStyle.format(_: URL),
// the one method on this path that takes a resilient struct argument, and
// answers the rows the differential calls it on. The URL is @in_guaranteed
// (SIL, measured), so it is lent the wrapper's own storage.
//
// It is false when there are no rows, and [Generator.formatStyleURLRefusal]
// then says why: the rows are URLs a string constructor builds, and a style's
// host, query and fragment options change nothing on a file URL, so a
// differential over file URLs cannot tell a binding that drops those options
// from one that passes them. The rows are the RFC 3986 strings the verify
// samples record for URL(string:), which must also be bound for the Go side
// to build them.
func (g *Generator) formatStyleURLParam(typeName string, d *swiftinterface.Decl) ([]string, bool) {
	rows, why := g.formatStyleURLRows(typeName, d)
	return rows, why == "" && len(rows) > 0
}

// formatStyleURLRefusal is the reason format(_:) of URL.FormatStyle was not
// bound when its shape is the measured one, and empty otherwise.
func (g *Generator) formatStyleURLRefusal(d *swiftinterface.Decl) string {
	_, why := g.formatStyleURLRows(d.ExtensionNominal, d)
	if why == "shape" {
		return ""
	}
	return why
}

func (g *Generator) formatStyleURLRows(typeName string, d *swiftinterface.Decl) (rows []string, why string) {
	if typeName != "URL.FormatStyle" || d.Kind != swiftinterface.KindFunc || d.IsStatic ||
		d.IsMutating || d.IsThrows || d.IsAsync || d.Name != "format" ||
		len(d.Params) != 1 || len(d.Results) != 1 || d.Results[0] != "Swift.String" {
		return nil, "shape"
	}
	p := d.Params[0]
	if p.Type != "Foundation.URL" || p.InOut || p.Escaping || paramOwnershipReason(0, p) != "" {
		return nil, "shape"
	}
	if _, ok := g.ownedValueFor(p.Type); !ok {
		return nil, "shape"
	}
	admitted := false
	for i := range g.Decls {
		if in := &g.Decls[i]; in.Kind == swiftinterface.KindInit && declIdentity(in) == urlStringInitIdentity {
			admitted = g.failableInitializerAdmitted(in)
			break
		}
	}
	if !admitted {
		return nil, "format(_:) of URL.FormatStyle is verified on URLs built by " + urlStringInitIdentity + ", which is not admitted"
	}
	if g.VerifySamples != nil {
		for _, s := range g.VerifySamples.Bindings {
			if s.Identity != urlStringInitIdentity {
				continue
			}
			for _, r := range s.StringRows {
				if len(r) == 1 {
					rows = append(rows, r[0])
				}
			}
		}
	}
	if len(rows) == 0 {
		return nil, "format(_:) of URL.FormatStyle is verified on the verify-sample string rows of " + urlStringInitIdentity + ", and there are none"
	}
	return rows, ""
}

// formatStyleURLCount is how many URLs the receiver's format(_:) rows
// format, and 1 for a receiver with no such method.
func formatStyleURLCount(receiver ReceiverBinding) int {
	for _, m := range receiver.Methods {
		if n := len(m.formatURLRows); n > 0 {
			return n
		}
	}
	return 1
}

// formatStyleSampleRows is the row count at which every URL a format(_:)
// row formats meets every rotation of the style's options, and 0 for a
// receiver with no such method.
//
// The URL is row modulo the URL count and the rotation is row divided by it
// ([Generator.receiverSample]), so the product covers each pair once. Rows
// that shared one index would pair a URL with only some rotations: with four
// URLs, three rotations and six rows, the one URL that has a user, a port and
// a fragment met .always in the host position on one row, and a binding that
// dropped the host option reddened that row alone.
func (g *Generator) formatStyleSampleRows(receiver ReceiverBinding) int {
	urls := formatStyleURLCount(receiver)
	if urls == 1 {
		return 0
	}
	period := 1
	for _, p := range receiver.InitParams {
		if n := len(g.ownedOptionFactoriesGo(p)); n > 0 {
			period = lcm(period, n)
		}
	}
	return urls * period
}

func lcm(a, b int) int {
	x, y := a, b
	for y != 0 {
		x, y = y, x%y
	}
	return a / x * b
}

// formatURLSample renders the URL argument of a format(_:) row, as Swift and
// as Go spell it.
func formatURLSample(method MethodBinding, row int) (swift, goExpr string) {
	s := method.formatURLRows[row%len(method.formatURLRows)]
	swift = "URL(string: " + swiftStringLiteral(s) + ")!"
	goExpr = "func() *URL { v, err := lib.NewURLWithString(" + strconv.Quote(s) + "); if err != nil || v == nil { panic(fmt.Sprint(\"URL(string:) \", err)) }; return v }()"
	return swift, goExpr
}

// ownedOptionSample renders the option at position pos of row row, as Swift
// and as Go spell it, rotating through the type's factories so that
// neighbouring parameters take different values on one row.
func ownedOptionSample(fs []optionFactory, row, pos int) (swift, goExpr string) {
	f := fs[(row+pos)%len(fs)]
	return "." + f.swiftName, "func() *" + f.valueGo + " { v, err := lib." + f.goName + "(); if err != nil { panic(err) }; return v }()"
}

// formatStyleBuilderBinding binds one of URL.FormatStyle's component
// builders -- scheme(_:), user(_:), password(_:), host(_:), port(_:),
// path(_:), query(_:), fragment(_:) -- or reports that it could not.
//
// Each takes its display option and self @in_guaranteed and answers a new
// URL.FormatStyle @out (SIL, measured for all eight), which is the value-chain
// call shape: the option is lent the wrapper's own storage, self is the
// address of the receiver's, and the answer is written into storage sized
// from URL.FormatStyle's value witness table and handed back as a new wrapper
// the caller must Close. Nothing is copied and nothing is consumed.
//
// A style has no printed form, so the differential reads the answer through
// format(_:) ([Generator.emitFormatStyleBuilderCases]), and a builder is bound
// only where that witness is: see [Generator.formatStyleBuilderRows].
func (g *Generator) formatStyleBuilderBinding(d *swiftinterface.Decl, gr *receiverGroup, typeName, goName string) (MethodBinding, bool) {
	param, rows, why := g.formatStyleBuilderRows(typeName, d)
	if why != "" {
		return MethodBinding{}, false
	}
	result := g.resolveAlias(d.Results[0])
	owned, ok := g.ownedValueFor(result)
	if !ok {
		return MethodBinding{}, false
	}
	fromExtension := d.Scope == swiftinterface.ScopeExtension
	module := g.manglingModuleOf(d)
	if fromExtension {
		module = g.extensionManglingModuleOf(d)
	}
	if module == "" {
		return MethodBinding{}, false
	}
	labels := []string{d.Params[0].Label}
	symbol, err := swiftmangle.MangleFunc(swiftmangle.Func{
		Module:        module,
		NominalModule: gr.manglingModule,
		Name:          d.Name,
		Nominal:       typeName,
		NominalKind:   gr.kind,
		Params:        swiftParamTypes(d.Params),
		Labels:        labels,
		Result:        result,
		TypeKinds:     g.manglingTypeKinds(gr.manglingModule, typeName, append(swiftParamTypes(d.Params), result)),
	})
	if err != nil || g.Probe(symbol) != nil {
		return MethodBinding{}, false
	}
	params := []string{param}
	return MethodBinding{
		GoName: goName, SwiftName: d.Name, Symbol: symbol,
		Params: params, Labels: labels, Result: "*" + owned.GoName,
		ManglingModule: module,
		FromExtension:  fromExtension,
		ValueResult:    owned.TypeName,
		ValueResultGo:  owned.GoName,
		OwnedValue:     owned,
		builderURLRows: rows,
		Plan: swiftcall.Plan{
			Symbol:         symbol,
			Self:           swiftcall.SelfPointer,
			Args:           valueChainPlacements(params),
			IndirectResult: true,
		},
	}, true
}

// formatStyleBuilderRefusal is the reason a component builder of
// URL.FormatStyle was not bound when its shape is the measured one, and
// empty otherwise.
func (g *Generator) formatStyleBuilderRefusal(d *swiftinterface.Decl) string {
	_, _, why := g.formatStyleBuilderRows(d.ExtensionNominal, d)
	if why == "shape" {
		return ""
	}
	return why
}

// formatStyleBuilderRows answers the Go type of a builder's option and the
// URL rows its differential formats, which are format(_:)'s own.
//
// The shape is a synchronous, non-throwing, non-mutating instance method of
// URL.FormatStyle taking one owned display option
// ([Generator.receiverOwnedOptionParam], which names the receiver) and
// answering URL.FormatStyle. A builder whose format(_:) is not bound is
// refused by name: its answer would be a value no row could read, and a
// binding that returned its receiver unchanged, or ignored its option, would
// be indistinguishable from a correct one.
func (g *Generator) formatStyleBuilderRows(typeName string, d *swiftinterface.Decl) (param string, rows []string, why string) {
	if typeName != "URL.FormatStyle" || d.Kind != swiftinterface.KindFunc || d.IsStatic ||
		d.IsMutating || d.IsThrows || d.IsAsync || len(d.Params) != 1 || len(d.Results) != 1 ||
		g.resolveAlias(d.Results[0]) != g.Module+"."+typeName {
		return "", nil, "shape"
	}
	param, ok := g.receiverOwnedOptionParam(typeName, 0, d.Params[0])
	if !ok {
		return "", nil, "shape"
	}
	notBound := d.Name + "(_:) of URL.FormatStyle is verified through format(_:), which is not bound"
	for i := range g.Decls {
		f := &g.Decls[i]
		if f.Kind != swiftinterface.KindFunc || f.Name != "format" {
			continue
		}
		rows, why := g.formatStyleURLRows(typeName, f)
		if why == "shape" {
			continue
		}
		if why != "" {
			return param, nil, notBound
		}
		return param, rows, ""
	}
	return param, nil, notBound
}

// formatStyleBuilderSampleRows is how many differential rows one builder
// has: every row format(_:) has, which pairs each URL with each rotation of
// the receiver's options, once for each value of the builder's own option.
// On every URL the builder's option therefore both differs from and equals
// the one the receiver already holds for that component, and a binding that
// returned its receiver unchanged or passed a fixed option disagrees
// wherever the URL makes the difference visible.
func (g *Generator) formatStyleBuilderSampleRows(receiver ReceiverBinding, method MethodBinding) int {
	return g.receiverSampleRows(receiver) * len(g.ownedOptionFactoriesGo(method.Params[0]))
}

// formatStyleFormatMethod answers the receiver's bound format(_:).
func formatStyleFormatMethod(receiver ReceiverBinding) (MethodBinding, bool) {
	for _, m := range receiver.Methods {
		if len(m.formatURLRows) > 0 {
			return m, true
		}
	}
	return MethodBinding{}, false
}

// emitFormatStyleBuilderCases writes a builder's differential rows: Swift's
// style.builder(.option).format(url) against the same chain through the
// binding.
func (g *Generator) emitFormatStyleBuilderCases(b *bytes.Buffer, receiver ReceiverBinding, method MethodBinding) error {
	format, ok := formatStyleFormatMethod(receiver)
	if !ok {
		return fmt.Errorf("emit verify: %s.%s is bound without format(_:), its only witness", receiver.TypeName, method.SwiftName)
	}
	fs := g.ownedOptionFactoriesGo(method.Params[0])
	base := g.receiverSampleRows(receiver)
	for row := 0; row < g.formatStyleBuilderSampleRows(receiver, method); row++ {
		r, opt := row%base, fs[row/base]
		urlSwift, urlGo := formatURLSample(format, r)
		optSwift, optGo := ownedOptionSample([]optionFactory{opt}, 0, 0)
		swiftExpr := g.receiverSwiftExpr(receiver, g.receiverSwiftArgs(receiver, r)) + "." + method.SwiftName + "(" + optSwift + ")." + format.SwiftName + "(" + urlSwift + ")"
		fmt.Fprintf(b, "\t\t{\n")
		fmt.Fprintf(b, "\t\t\tName: %q,\n", fmt.Sprintf("%s/%d", receiver.caseName(method.SwiftName+"(_:)."+format.SwiftName+"(_:)"), row))
		fmt.Fprintf(b, "\t\t\tSwift: %q,\n", swiftExpr)
		fmt.Fprintf(b, "\t\t\tGo: func() string { return verify%s%s%s(%s, %s, %s) },\n", receiver.GoName, receiver.arm, method.GoName, g.receiverPropertyGoArgs(receiver, r), optGo, urlGo)
		fmt.Fprintf(b, "\t\t},\n")
	}
	return nil
}

// emitFormatStyleBuilderHelper writes the Go side of a builder's rows. The
// receiver and the option are closed as soon as the builder has answered, so
// the answer is read only after everything it could have aliased is gone.
func emitFormatStyleBuilderHelper(b *bytes.Buffer, receiver ReceiverBinding, method MethodBinding) {
	format, _ := formatStyleFormatMethod(receiver)
	fmt.Fprintf(b, "\nfunc verify%s%s%s(", receiver.GoName, receiver.arm, method.GoName)
	for i, typ := range receiver.InitParams {
		fmt.Fprintf(b, "init%d %s, ", i, typ)
	}
	fmt.Fprintf(b, "method0 %s, url *URL) string {\n", method.Params[0])
	fmt.Fprintf(b, "\tv, err := lib.%s(", receiver.primaryConstructor())
	for i := range receiver.InitParams {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "init%d", i)
	}
	b.WriteString(")\n\tif err != nil { panic(err) }\n")
	emitCloseValueArgs(b, receiver, receiver.InitParams, "init")
	fmt.Fprintf(b, "\tstyle, err := v.%s(method0)\n\tif err != nil { panic(err) }\n", method.GoName)
	b.WriteString("\tif err := v.Close(); err != nil { panic(err) }\n")
	emitCloseValueArgs(b, receiver, method.Params, "method")
	fmt.Fprintf(b, "\tgot, err := style.%s(url)\n\tif err != nil { panic(err) }\n", format.GoName)
	b.WriteString("\tif err := style.Close(); err != nil { panic(err) }\n")
	b.WriteString("\tif err := url.Close(); err != nil { panic(err) }\n")
	fmt.Fprintf(b, "\treturn %s\n}\n", verifyRender(format.Result))
}
