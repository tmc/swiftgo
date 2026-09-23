package swiftgen

import (
	"strconv"
	"strings"

	"github.com/tmc/swiftgo/swiftinterface"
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
