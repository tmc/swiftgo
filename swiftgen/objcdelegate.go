package swiftgen

import (
	"bytes"
	"fmt"
	"sort"
	"strings"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftobjc"
)

// D2b-3: the Objective-C delegate route through the generator.
//
// An `any P` for an @objc protocol is not the forty-byte opaque container the
// other existentials travel in. It is ONE word holding an object reference, and
// the protocol emits no descriptor and no witness table, so nothing about the
// container tier applies to it. What Swift needs at the boundary is an object
// answering the protocol's selectors, and Go can build one: swiftobjc realizes
// a class through objc_allocateClassPair and class_addMethod with purego
// callbacks as the implementations.
//
// Measured before any of this was written, on this fixture's own
// t2axCallObjC(_ v: any T2axObjC): Swift reached the Go method and returned its
// value, and it did so with class_addProtocol OMITTED. No conformance is
// consulted at the boundary. The conformance is declared anyway, because a
// class that answers a protocol's selectors without saying so is invisible to
// every framework that asks before it sends -- but the call does not rest on it,
// and this route does not claim it does.
//
// Like the block route, this is a SHAPE rule and not a name list. It admits
// every @objc protocol whose requirements are the ones measured here, and the
// count of identities that gains is whatever the rule admits.

// delegateMethod is one requirement a Go-realized class must answer.
type delegateMethod struct {
	// swiftName is the requirement's base name, which is also the Go
	// parameter name the constructor takes.
	swiftName string
	// selector is the Objective-C selector Swift infers for it.
	selector string
	// goFunc is the Go func type the constructor takes for it.
	goFunc string
}

// objcDelegateShape classifies `any P` where P is an @objc protocol of this
// module.
//
// The measured shape is narrow on purpose: every requirement is a method taking
// no arguments and returning Int. The arity and the encoding machinery in
// swiftobjc go wider and are gated there against the compiler's own methods;
// what is not measured HERE is the generated constructor for a requirement with
// arguments, and admitting one would emit a signature nothing has run.
func (g *Generator) objcDelegateShape(typ, proto, module, name string, p swiftinterface.Protocol) (shape, string) {
	if len(p.Requirements) == 0 {
		return shape{}, fmt.Sprintf("protocol %s is @objc and declares no requirement; a class realized for it answers nothing, and an object that answers nothing is the runtime's forwarding trampoline with a name", proto)
	}
	var methods []delegateMethod
	for _, req := range p.Requirements {
		if req.Kind != swiftinterface.KindFunc {
			return shape{}, fmt.Sprintf("protocol %s is @objc and its requirement %s is not a method; only a method is reached by selector, and a property's getter and setter selectors are not derived here", proto, requirementLabel(req))
		}
		if req.Decl < 0 || req.Decl >= len(g.Decls) {
			return shape{}, fmt.Sprintf("protocol %s is @objc and its requirement %s produced no declaration to read a signature from", proto, requirementLabel(req))
		}
		d := &g.Decls[req.Decl]
		if len(d.Params) != 0 {
			return shape{}, fmt.Sprintf("protocol %s is @objc and its requirement %s takes arguments; only a nullary requirement's constructor is generated here", proto, d.Name)
		}
		if len(d.Results) != 1 || !isSwiftInt(d.Results[0]) {
			return shape{}, fmt.Sprintf("protocol %s is @objc and its requirement %s returns %s; only a single Int is generated here", proto, d.Name, strings.Join(d.Results, ", "))
		}
		// d.Labels, not nil. The refusal above admits only a nullary
		// requirement, so the labels are empty today and this changes no
		// output -- it is not claimed as a fix and it carries no tooth,
		// because no mutation of a provably empty slice can redden
		// anything. What it removes is the trap: an unconditional nil
		// derives the BASE NAME as the selector, and when the arity
		// refusal is widened a labeled requirement would get a selector
		// with no colons in it. The runtime sends any selector to any
		// object, so that lands as a forwarding trampoline's plausible
		// answer rather than as an error.
		sel, err := swiftobjc.SelectorName(d.Name, d.Labels)
		if err != nil {
			return shape{}, fmt.Sprintf("protocol %s is @objc and no selector is derived for %s: %v", proto, d.Name, err)
		}
		methods = append(methods, delegateMethod{
			swiftName: d.Name,
			selector:  sel,
			goFunc:    "func() int",
		})
	}
	return shape{
		kind: shapeObjCDelegate, width: 8, align: 8, words: 1,
		file: swiftcall.KindInt, goType: "*" + delegateTypeName(name),
		swift: typ, protoName: proto, structName: name,
		existMangled: swiftobjc.ObjCProtocolName(module, name),
		delegate:     methods,
	}, ""
}

// isSwiftInt reports whether a printed result type is Swift's Int, in either
// spelling an interface uses.
func isSwiftInt(typ string) bool {
	switch strings.TrimSpace(typ) {
	case "Swift.Int", "Int":
		return true
	}
	return false
}

// requirementLabel names a requirement for a refusal, including the ones whose
// identity is a signature rather than a name.
func requirementLabel(req swiftinterface.ProtocolRequirement) string {
	if req.Name == "" {
		return "(unnamed)"
	}
	return req.Name
}

// delegateTypeName is the generated Go type for one @objc protocol, without the
// pointer.
func delegateTypeName(proto string) string { return exportedName(proto) + "Delegate" }

// delegateShapes are the distinct @objc protocols a package realizes delegates
// for, in a stable order.
func delegateShapes(res *Result) []shape {
	seen := make(map[string]bool)
	var out []shape
	for _, bind := range res.Bound {
		for _, s := range bind.ParamShapes {
			if s.kind != shapeObjCDelegate || seen[s.protoName] {
				continue
			}
			seen[s.protoName] = true
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].protoName < out[j].protoName })
	return out
}

// packageUsesDelegate reports whether any binding takes an @objc protocol
// existential, and so needs the swiftobjc import and a generated delegate type.
func packageUsesDelegate(res *Result) bool { return len(delegateShapes(res)) > 0 }

// delegateClassName is the Objective-C name the realized class is registered
// under. It is namespaced by this project and by the protocol, so that a class
// realized for one protocol cannot be reused for another and so that it cannot
// collide with a class the loaded images already registered.
func delegateClassName(s shape) string {
	return "SwiftgoDelegate_" + strings.ReplaceAll(s.protoName, ".", "_")
}

// emitDelegateTypes writes the owned delegate type for each @objc protocol the
// package takes a value of.
func (g *Generator) emitDelegateTypes(b *bytes.Buffer, pkg string, res *Result) {
	for _, s := range delegateShapes(res) {
		name := delegateTypeName(s.structName)

		fmt.Fprintf(b, "// A %s is a Go implementation of %s, realized as an\n", name, s.swift)
		b.WriteString("// Objective-C class so that compiled Swift can send it the protocol's\n")
		b.WriteString("// selectors. There is no generated Swift, no bridge and no cgo: the\n")
		b.WriteString("// class is built through objc_allocateClassPair and its methods are\n")
		b.WriteString("// Go funcs installed as implementations.\n//\n")
		b.WriteString("// The protocol conformance is declared on the class, and the call does\n")
		b.WriteString("// not depend on it: an @objc protocol existential is a bare object\n")
		b.WriteString("// reference and Swift consults no conformance at the boundary. That was\n")
		b.WriteString("// measured, with class_addProtocol omitted, before this was generated.\n//\n")
		b.WriteString("// It belongs to the handle that created it, no other handle may pass\n")
		b.WriteString("// it, and it ends at Close. Close gives up this package's one\n")
		b.WriteString("// reference; a callee that retained the object keeps it alive past\n")
		b.WriteString("// that, and a message that arrives in that window runs no Go func and\n")
		b.WriteString("// answers zero.\n//\n")
		fmt.Fprintf(b, "// The zero value is not usable; call [Handle.New%s].\n", name)
		fmt.Fprintf(b, "type %s struct {\n", name)
		b.WriteString("\tdel *swiftobjc.Delegate\n\tobj uintptr\n\tlib *Handle\n\tgen uint64\n}\n\n")

		fmt.Fprintf(b, "// New%s realizes an Objective-C class implementing %s and\n", name, s.swift)
		b.WriteString("// returns one instance of it. The caller owns the result and owes it a\n")
		b.WriteString("// Close.\n")
		fmt.Fprintf(b, "func (lib *Handle) New%s(", name)
		for i, m := range s.delegate {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(b, "%s %s", lowerFirst(m.swiftName), m.goFunc)
		}
		fmt.Fprintf(b, ") (*%s, error) {\n", name)
		b.WriteString("\tif err := lib.check(); err != nil {\n\t\treturn nil, err\n\t}\n")
		for _, m := range s.delegate {
			fmt.Fprintf(b, "\tif %s == nil {\n", lowerFirst(m.swiftName))
			fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%q)\n\t}\n",
				pkg+": New"+name+": nil func for "+m.swiftName)
		}
		b.WriteString("\tgen := lib.gen\n")
		b.WriteString("\tplan := swiftobjc.DelegatePlan{\n")
		fmt.Fprintf(b, "\t\tClass:    %q,\n", delegateClassName(s))
		fmt.Fprintf(b, "\t\tProtocol: %q,\n", s.existMangled)
		b.WriteString("\t\tMethods: []swiftobjc.Method{\n")
		for _, m := range s.delegate {
			fmt.Fprintf(b, "\t\t\t{Selector: %q, Args: 0, Result: true},\n", m.selector)
		}
		b.WriteString("\t\t},\n\t}\n")
		b.WriteString("\timpls := map[string]swiftobjc.Impl{\n")
		for _, m := range s.delegate {
			fn := lowerFirst(m.swiftName)
			// The implementation checks the generation itself: the
			// runtime may send the message at any time, including
			// after the handle closed.
			fmt.Fprintf(b, "\t\t%q: func([]uintptr) uintptr {\n", m.selector)
			b.WriteString("\t\t\tif lib.gen == 0 || lib.gen != gen {\n\t\t\t\treturn 0\n\t\t\t}\n")
			fmt.Fprintf(b, "\t\t\treturn uintptr(%s())\n\t\t},\n", fn)
		}
		b.WriteString("\t}\n")
		b.WriteString("\td, err := plan.Realize(impls)\n\tif err != nil {\n")
		fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%q, err)\n\t}\n", pkg+": New"+name+": %w")
		b.WriteString("\tobj, err := d.Pointer()\n\tif err != nil {\n")
		fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%q, err)\n\t}\n", pkg+": New"+name+": %w")
		fmt.Fprintf(b, "\tc := &%s{del: d, obj: obj, lib: lib, gen: gen}\n", name)
		b.WriteString("\tlib.callbacks = append(lib.callbacks, c)\n\treturn c, nil\n}\n\n")

		b.WriteString("// Close gives up this package's one reference to the object and\n")
		b.WriteString("// withdraws its implementations. A callee that retained the object\n")
		b.WriteString("// keeps it alive; a message that reaches it afterwards answers zero.\n")
		b.WriteString("// Close is idempotent.\n")
		fmt.Fprintf(b, "func (c *%s) Close() error {\n", name)
		b.WriteString("\tif c == nil || c.obj == 0 {\n\t\treturn nil\n\t}\n")
		b.WriteString("\tc.obj = 0\n\treturn c.del.Close()\n}\n\n")

		b.WriteString("// use is the one rule, applied to a delegate about to be passed to a\n")
		b.WriteString("// call: it must be this handle's, of this generation, and not closed.\n")
		fmt.Fprintf(b, "func (c *%s) use(lib *Handle) error {\n", name)
		b.WriteString("\tif c == nil || c.del == nil {\n")
		fmt.Fprintf(b, "\t\treturn fmt.Errorf(%q, swiftcall.ErrClosed)\n", "nil delegate: %w")
		b.WriteString("\t}\n")
		b.WriteString("\tif c.lib != lib {\n\t\treturn swiftcall.ErrForeignHandle\n\t}\n")
		b.WriteString("\tif c.obj == 0 || lib.gen == 0 || lib.gen != c.gen {\n")
		fmt.Fprintf(b, "\t\treturn fmt.Errorf(%q, swiftcall.ErrClosed)\n", "delegate: %w")
		b.WriteString("\t}\n\treturn nil\n}\n\n")

	}
}

// delegateConformerName is the Swift class the differential program declares to
// stand on the Swift side of a delegate row.
func delegateConformerName(s shape) string {
	return "SwiftgoConformer" + exportedName(s.structName)
}

// emitDelegateConformers writes the Swift declarations the differential program
// needs, one conforming class per @objc protocol a binding takes.
//
// The Swift side of a delegate row cannot be a literal. Every other shape has a
// Swift expression that builds the value; a protocol existential needs a TYPE
// that conforms, and Swift has no expression that declares one. So the program
// declares it, ahead of the prints.
//
// The two sides therefore use different conformers -- Swift's own compiled
// class and Go's realized one -- and agree on the answer only if Swift's
// t2axCallObjC treats them alike. That is a stronger row than the usual one,
// not a weaker one: what it compares is not two spellings of a literal but two
// implementations of a protocol, one of which was built at runtime by this
// project.
func delegateConformers(res *Result) string {
	shapes := delegateShapes(res)
	if len(shapes) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("import Foundation\n")
	for _, s := range shapes {
		name := delegateConformerName(s)
		fmt.Fprintf(&b, "final class %s: NSObject, %s {\n", name, s.protoName)
		b.WriteString("\tlet v: Int\n\tinit(_ v: Int) { self.v = v }\n")
		for i, m := range s.delegate {
			fmt.Fprintf(&b, "\tfunc %s() -> Int { return v &+ %d }\n", m.swiftName, i)
		}
		b.WriteString("}\n")
	}
	return b.String()
}

// lowerFirst is exportedName's inverse for a constructor parameter: the
// requirement's own spelling, which is already a Swift member name and so
// already begins lower case, kept as a Go identifier that cannot collide with
// the exported type.
func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}
