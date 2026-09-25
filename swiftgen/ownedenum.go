package swiftgen

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// An OwnedEnumCase is one case of an owned enum: see [Generator.ownedEnumFor].
type OwnedEnumCase struct {
	// SwiftName is the case name and GoName the Go factory's suffix.
	SwiftName string
	GoName    string
	// Symbol is the case's WC symbol, whose word holds the case number
	// the enum's destructiveInjectEnumTag witness takes.
	Symbol string
}

// measuredOwnedEnums are the resilient enums a Go caller may build, per
// module.
//
// Each is named, not described. The ABI they share was measured for these
// types and no other: SIL for a caller of
// URL.FormatStyle.ComponentDisplayOption.displayWhen(_:matches:) takes the
// Component @in_guaranteed, the rawValue getter takes self @in_guaranteed,
// and URL.init(filePath:directoryHint:relativeTo:) takes the DirectoryHint
// @in. Both are no-payload enums whose value witness table reports size 1 on
// this host, and both are declared inside URL, so their case symbols need
// [swiftmangle.MangleNestedEnumCase]. A resilient enum of another type would
// take the same route on an argument from the ABI, and that is not a
// measurement of it.
var measuredOwnedEnums = map[string][]string{
	"Foundation": {"URL.FormatStyle.Component", "URL.DirectoryHint"},
}

// ownedEnumFor answers the owned enum a spelling names, or false.
//
// An owned enum is a resilient enum whose cases carry no payload. Its size
// and its case numbering are not part of its ABI, so the Go value is not a
// tag but storage this package owns, sized from the type's value witness
// table, into which a factory writes a case: the case number is read from
// the case's WC symbol and written by destructiveInjectEnumTag, which is what
// the compiler emits for .host at a call site outside the module. The value
// travels as the address of that storage, like a resilient struct.
//
// It is admitted only when the interface declares the enum where its name
// says, not frozen, not generic, with at least one case and no case carrying
// a payload, and the metadata accessor and every case symbol resolve.
func (g *Generator) ownedEnumFor(spelling string) (OwnedValue, bool) {
	name := strings.TrimPrefix(g.resolveAlias(strings.TrimSpace(spelling)), g.Module+".")
	measured := false
	for _, n := range measuredOwnedEnums[g.Module] {
		measured = measured || n == name
	}
	if !measured {
		return OwnedValue{}, false
	}
	var decl *swiftinterface.Decl
	for i := range g.Decls {
		d := &g.Decls[i]
		if d.Kind != swiftinterface.KindEnum || d.Scope != swiftinterface.ScopeType {
			continue
		}
		if d.ParentType+"."+d.Name == name {
			decl = d
			break
		}
	}
	if decl == nil || len(decl.Cases) == 0 || strings.Contains(decl.Name, "<") {
		return OwnedValue{}, false
	}
	for _, a := range decl.Attributes {
		if strings.Contains(a, "frozen") {
			return OwnedValue{}, false
		}
	}
	module := g.nominalManglingModules()[name]
	if module == "" {
		return OwnedValue{}, false
	}
	kinds := g.manglingTypeKinds(module, name, nil)
	metadata, err := swiftmangle.MangleMetadataAccessor(module, name, swiftmangle.Enum, kinds)
	if err != nil || g.Probe(metadata) != nil {
		return OwnedValue{}, false
	}
	var cases []OwnedEnumCase
	for _, c := range decl.Cases {
		if strings.Contains(c, "(") {
			return OwnedValue{}, false
		}
		sym, err := swiftmangle.MangleNestedEnumCase(module, name, c, kinds)
		if err != nil || g.Probe(sym) != nil {
			return OwnedValue{}, false
		}
		cases = append(cases, OwnedEnumCase{SwiftName: c, GoName: exportName(c), Symbol: sym})
	}
	return OwnedValue{
		TypeName: name,
		GoName:   receiverGoName(name),
		Metadata: metadata,
		MetadataPlan: swiftcall.Plan{
			Symbol: metadata,
			Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
		},
		Cases: cases,
	}, true
}

// paramShape is the shape an owned enum parameter travels in: one integer
// word, the address of the storage the wrapper owns.
func (v OwnedValue) paramShape(spelling string) shape {
	cases := make([]string, len(v.Cases))
	for i, c := range v.Cases {
		cases[i] = c.SwiftName
	}
	return shape{kind: shapeStruct, width: 8, align: 8, words: 1,
		file: swiftcall.KindInt, goType: "*" + v.GoName, swift: spelling,
		structName: v.GoName, frozen: false,
		ownedEnum: v.TypeName, enumName: v.TypeName, enumCases: cases}
}

// ownedEnumSample renders the argument of row for an owned enum parameter: the
// case Swift names, and the Go factory call that builds the same case. The
// stride of three walks six different cases of an eight-case enum across the
// six rows, where a stride of one would never reach the last two.
//
// The Go value is not closed. The row's helper hands it to the binding,
// which borrows it, and the value is dropped with the process, as the owned
// option samples are.
func ownedEnumSample(s shape, row, pos int) (swift, goExpr string) {
	c := s.enumCases[(3*row+pos)%len(s.enumCases)]
	return s.swift + "." + c,
		"func() " + s.goType + " { v, err := lib." + s.structName + exportName(c) + "(); if err != nil { panic(err) }; return v }()"
}

// ownedEnumValues answers the owned enums the bound functions and the
// receivers' initializers and methods take, once each, in the order first
// seen.
func (g *Generator) ownedEnumValues(bound []Binding, receivers []ReceiverBinding) []OwnedValue {
	seen := make(map[string]bool)
	var out []OwnedValue
	add := func(v OwnedValue) {
		if !seen[v.TypeName] {
			seen[v.TypeName] = true
			out = append(out, v)
		}
	}
	for _, b := range bound {
		for _, s := range b.ParamShapes {
			if s.ownedEnum == "" {
				continue
			}
			if v, ok := g.ownedEnumFor(s.ownedEnum); ok {
				add(v)
			}
		}
	}
	for _, r := range receivers {
		var params [][]string
		for _, in := range r.Initializers {
			params = append(params, in.Params)
		}
		for _, m := range r.Methods {
			params = append(params, m.Params)
		}
		for _, ps := range params {
			for _, typ := range ps {
				if v, ok := g.ownedEnumByGoType(typ); ok {
					add(v)
				}
			}
		}
	}
	return out
}

// ownedEnumByGoType answers the owned enum whose wrapper typ points to.
func (g *Generator) ownedEnumByGoType(typ string) (OwnedValue, bool) {
	name, ok := strings.CutPrefix(typ, "*")
	if !ok {
		return OwnedValue{}, false
	}
	for _, n := range measuredOwnedEnums[g.Module] {
		if receiverGoName(n) != name {
			continue
		}
		return g.ownedEnumFor(n)
	}
	return OwnedValue{}, false
}

// ownedEnumReceiverSample renders the argument at pos of a receiver row when
// the parameter is an owned enum. The Swift side names the case with the
// type written out, since the parameter is not the only context the oracle
// program's expression gives it.
func (g *Generator) ownedEnumReceiverSample(typ string, row, pos int) (swift, goExpr string, ok bool) {
	v, ok := g.ownedEnumByGoType(typ)
	if !ok {
		return "", "", false
	}
	s := v.paramShape(g.Module + "." + v.TypeName)
	swift, goExpr = ownedEnumSample(s, row, pos)
	return swift, goExpr, true
}

// ownedEnumProperties binds the getters of an owned enum that the interface
// writes in the enum's body. Each takes self @in_guaranteed, which is the
// address of the wrapper's storage in the self register: the same call an
// owned struct's getter makes, with the enum's own nominal kind in its
// symbol. Only rawValue is bound: it is the one getter whose answer is part
// of the type's declared contract rather than its description.
func (g *Generator) ownedEnumProperties(v OwnedValue) []PropertyBinding {
	var out []PropertyBinding
	for i := range g.Decls {
		d := &g.Decls[i]
		if d.Kind != swiftinterface.KindVar || d.Scope != swiftinterface.ScopeType ||
			d.ParentType != v.TypeName || d.IsStatic || d.Name != "rawValue" {
			continue
		}
		pb, ok := g.propertyBinding(d, swiftmangle.Enum, false)
		if !ok || pb.ValueResult != "" || pb.Type != "int" {
			continue
		}
		pb.HasSetter, pb.Setter, pb.SetterPlan = false, "", swiftcall.Plan{}
		out = append(out, pb)
	}
	return out
}

// emitOwnedEnumFactories writes one factory per case of the owned enum v.
func (g *Generator) emitOwnedEnumFactories(b *bytes.Buffer, v OwnedValue) {
	name := v.GoName
	for _, c := range v.Cases {
		writeWrappedComment(b, fmt.Sprintf(
			"%s%s builds %s.%s.%s in storage sized from the type's own value witness table. "+
				"The case number is read from the case's symbol, not assumed, because a "+
				"resilient enum's numbering is not part of its ABI. The caller owns the "+
				"value and must Close it.",
			name, c.GoName, g.Module, v.TypeName, c.SwiftName))
		fmt.Fprintf(b, "func (lib *Handle) %s%s() (*%s, error) {\n", name, c.GoName, name)
		b.WriteString("\tif err := lib.check(); err != nil { return nil, err }\n")
		fmt.Fprintf(b, "\ttag, err := swiftruntime.EnumCaseTag(lib.%s)\n\tif err != nil { return nil, err }\n", ownedEnumCaseVar(v, c))
		fmt.Fprintf(b, "\tmeta, err := %s.Execute(lib.%s, 0, 0, nil)\n", planVar("OwnedMetadata"+name), symbolVar("OwnedMetadata"+name))
		b.WriteString("\tif err != nil { return nil, err }\n")
		b.WriteString("\ttyp, err := lib.runtime.TypeFromPointer(meta.R1)\n\tif err != nil { return nil, err }\n")
		b.WriteString("\tvalue, err := swiftruntime.NewManagedValue(typ)\n\tif err != nil { return nil, err }\n")
		b.WriteString("\tif err := typ.InjectEnumTag(value.Pointer(), tag); err != nil {\n\t\tvalue.Discard()\n\t\treturn nil, err\n\t}\n")
		b.WriteString("\tvalue.SetInitialized()\n")
		fmt.Fprintf(b, "\treturn &%s{lib: lib, gen: lib.gen, value: value}, nil\n}\n\n", name)
	}
}

func ownedEnumCaseVar(v OwnedValue, c OwnedEnumCase) string {
	return symbolVar("Case" + v.GoName + c.GoName)
}

// ownedEnumHandleSymbols answers the WC symbols Open resolves.
func ownedEnumHandleSymbols(res *Result) []handleSymbol {
	var out []handleSymbol
	for _, v := range res.OwnedValues {
		for _, c := range v.Cases {
			out = append(out, handleSymbol{c.Symbol, ownedEnumCaseVar(v, c)})
		}
	}
	return out
}

// emitOwnedEnumCases writes one differential row per case and getter of each
// owned enum: Swift's own .case.property against Go's read of the same
// property through the value the case's factory built. Every case is a row,
// so a factory that wrote the wrong tag answers another case's value.
func emitOwnedEnumCases(b *bytes.Buffer, module string, owned []OwnedValue) {
	for _, v := range owned {
		for _, p := range v.Properties {
			for _, c := range v.Cases {
				fmt.Fprintf(b, "\t\t{\n")
				fmt.Fprintf(b, "\t\t\tName:  %q,\n", v.TypeName+"."+c.SwiftName+"."+p.Name)
				fmt.Fprintf(b, "\t\t\tSwift: %q,\n", module+"."+v.TypeName+"."+c.SwiftName+"."+p.Name)
				fmt.Fprintf(b, "\t\t\tGo: func() string {\n")
				fmt.Fprintf(b, "\t\t\t\tv, err := lib.%s%s()\n\t\t\t\tif err != nil { panic(err) }\n", v.GoName, c.GoName)
				fmt.Fprintf(b, "\t\t\t\tgot, err := v.%s()\n\t\t\t\tif err != nil { panic(err) }\n", p.GoName)
				b.WriteString("\t\t\t\tif err := v.Close(); err != nil { panic(err) }\n")
				fmt.Fprintf(b, "\t\t\t\treturn %s\n\t\t\t},\n", propertyRender(p, "got"))
				fmt.Fprintf(b, "\t\t},\n")
			}
		}
	}
}

// componentDisplayCondition reports whether d is one of the static
// display-option builders that take a URL.FormatStyle.Component:
// displayWhen(_:matches:) and omitWhen(_:matches:) on ComponentDisplayOption
// and HostDisplayOption, and the four-parameter
// HostDisplayOption.omitSpecificSubdomains(_:includeMultiLevelSubdomains:when:matches:).
// Each is a nested static whose symbol writes its enclosing declarations, so
// it takes the qualified mangling route, which is opt-in per row.
func (g *Generator) componentDisplayCondition(nominal string, d *swiftinterface.Decl) bool {
	switch nominal {
	case "URL.FormatStyle.ComponentDisplayOption", "URL.FormatStyle.HostDisplayOption":
	default:
		return false
	}
	switch {
	case (d.Name == "displayWhen" || d.Name == "omitWhen") && len(d.Params) == 2:
		return true
	case nominal == "URL.FormatStyle.HostDisplayOption" && d.Name == "omitSpecificSubdomains" && len(d.Params) == 4:
		return true
	}
	return false
}
