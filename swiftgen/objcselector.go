package swiftgen

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
	"github.com/tmc/swiftgo/swiftobjc"
)

// D2b-1: the Objective-C selector route through the generator.
//
// An @objc member of a Swift class has three entry points, and two of them
// answer the same question with the same number. D2a measured that: the Swift
// dispatch thunk and the Objective-C method return 42 for the same receiver
// and the same argument, so nothing about the result says which one ran. What
// D2a did NOT establish is that the names a message send is made of can be
// DERIVED. Its plan was a literal a human typed:
//
//	Plan{Class: SwiftClassName("swiftfixture", "ObjCBox"), Selector: "objcPing:"}
//
// This file derives both from what the interface line already carries, which
// is what makes the route a generator's rather than a test's.
//
// The route is deliberately separate from SwiftCC lowering. It builds no
// [swiftcall.Plan]: a message send places the receiver in x0 and the selector
// in x1, and describing it with the type that describes self in x20 would be
// the same conflation the x20 tooth exists to catch.

// An ObjCBinding is one @objc method bound through a typed selector plan.
//
// The binding BORROWS its receiver: the generated function takes one and does
// not own it. Retain, release and autorelease of an Objective-C receiver are
// unmeasured here, and a binding that owned a receiver would owe the idempotent
// Close the roadmap's section 8 requires of an owned value.
type ObjCBinding struct {
	// GoName is the exported method on the package's Handle.
	GoName string
	// SwiftClass is the source name of the enclosing class, and SwiftName
	// the declaration's base name. Both are kept because the differential's
	// Swift side spells the call from them.
	SwiftClass string
	SwiftName  string
	// Labels are the Swift argument labels, in order. They are what folds
	// into the selector, so they are retained rather than discarded once
	// Plan is built.
	Labels []string
	// Plan is the derived message send.
	Plan swiftobjc.Plan
	// ThunkSymbol is the mangled Objective-C entry thunk, the "To" symbol.
	// It is not resolved and not called: it is a LOCAL symbol, so dlsym
	// cannot find it and only the class's method list reaches it. It is
	// carried so a gate can ask the linker where it is and compare that
	// against what the runtime hands back for the derived selector.
	ThunkSymbol string
}

// objcSelectorOwned reports whether a declaration takes the Objective-C
// selector route rather than the receiver-member route.
//
// This is the precedence decision D2b-1 makes, and it is a decision rather
// than a cleanup. Before it, swiftfixture.ObjCBox.objcPing was refused as a
// "non-final class method": receiverRefusal's class branch answered first, so
// the @objc verdict the classifier had already reached never appeared. That
// refusal is about the SWIFT entry point -- the direct symbol is local and only
// the dispatch thunk is exported -- and it is true and still stands. It is not
// about this route. A message send reaches the method through the class's
// method list, which does not consult final-ness and does not care whether a
// Swift dispatch thunk was measured.
func objcSelectorOwned(d *swiftinterface.Decl) bool {
	return d.Verdict == swiftinterface.VerdictObjCEntry &&
		d.Kind == swiftinterface.KindFunc &&
		d.ParentKind == swiftinterface.KindClass &&
		!d.IsStatic
}

// bindObjCSelector derives the plan for an @objc method, or says why not.
//
// Every shape past the measured one is refused rather than guessed. The
// reasons name the mechanism that is missing, not the syntax.
func (g *Generator) bindObjCSelector(d *swiftinterface.Decl) (ObjCBinding, string) {
	if d.ParentGeneric {
		return ObjCBinding{}, "objc selector: generic class receiver is unmeasured"
	}
	if d.IsThrows || d.IsAsync {
		return ObjCBinding{}, "objc selector: a throwing or async message is unmeasured — an NSError out-parameter and a completion block are both unbuilt"
	}
	if len(d.Params) > objcMaxArgs {
		return ObjCBinding{}, fmt.Sprintf("objc selector: %d arguments; the receiver and the selector take two registers and a stack argument is unmeasured", len(d.Params))
	}
	for _, p := range d.Params {
		if p.InOut {
			return ObjCBinding{}, "objc selector: inout parameter is unmeasured"
		}
		if strings.TrimSpace(p.Type) != "Swift.Int" {
			return ObjCBinding{}, "objc selector: only Swift.Int arguments are measured; a float, a struct and an object argument are each a different register class"
		}
	}
	result := false
	switch len(d.Results) {
	case 0:
	case 1:
		if strings.TrimSpace(d.Results[0]) != "Swift.Int" {
			return ObjCBinding{}, "objc selector: only a Swift.Int result is measured; an indirect return uses objc_msgSend_stret"
		}
		result = true
	default:
		return ObjCBinding{}, "objc selector: tuple result is unmeasured"
	}
	if !result {
		// The same rule the SwiftCC path applies: a call whose only
		// evidence is that it did not crash is not a differential.
		return ObjCBinding{}, "objc selector: a void message has nothing to compare against Swift"
	}
	labels := make([]string, len(d.Params))
	for i, p := range d.Params {
		labels[i] = p.Label
	}
	selector, err := swiftobjc.SelectorName(d.Name, labels)
	if err != nil {
		return ObjCBinding{}, "objc selector: " + err.Error()
	}
	class := d.ParentType
	if i := strings.LastIndex(class, "."); i >= 0 {
		class = class[i+1:]
	}
	if class == "" {
		return ObjCBinding{}, "objc selector: the enclosing class name was not read"
	}
	module := g.manglingModuleOf(d)
	if module == "" {
		return ObjCBinding{}, "objc selector: the declaration's mangling module was not read"
	}
	// The Objective-C entry thunk is the declaration's own mangled symbol
	// with "To" appended. It is NOT probed. Measured on the fixture: the
	// thunk is emitted as a local symbol -- lowercase t in nm -- so a probe
	// that resolves symbols the way a caller does would refuse it, and a
	// refusal here would be a statement about dlsym rather than about the
	// method. The gate asks the linker instead.
	direct, err := swiftmangle.MangleFunc(swiftmangle.Func{
		Module:        module,
		NominalModule: module,
		Name:          d.Name,
		Nominal:       class,
		NominalKind:   swiftmangle.Class,
		Params:        swiftParamTypes(d.Params),
		Labels:        labels,
		Result:        d.Results[0],
	})
	if err != nil {
		return ObjCBinding{}, "objc selector: " + err.Error()
	}
	thunk := direct + "To"
	return ObjCBinding{
		GoName:      exportedGoName(class) + exportedGoName(d.Name),
		SwiftClass:  class,
		SwiftName:   d.Name,
		Labels:      labels,
		ThunkSymbol: thunk,
		Plan: swiftobjc.Plan{
			Class:    swiftobjc.SwiftClassName(module, class),
			Selector: selector,
			Args:     len(d.Params),
			Result:   result,
		},
	}, ""
}

// objcMaxArgs is the number of explicit arguments a message send has registers
// for: x0 carries the receiver and x1 the selector, which leaves six.
const objcMaxArgs = 6

func exportedGoName(s string) string {
	if s == "" {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// emitObjCFunc writes the plan and the function that sends it.
func (g *Generator) emitObjCFunc(b *bytes.Buffer, pkg string, ob ObjCBinding) {
	fmt.Fprintf(b, "\n// %s sends %s to a borrowed %s.\n//\n", ob.GoName, ob.Plan.Selector, ob.SwiftClass)
	fmt.Fprintf(b, "// The receiver is not owned: it is the caller's, and this call neither\n")
	fmt.Fprintf(b, "// retains nor releases it. The selector is derived from the declaration's\n")
	fmt.Fprintf(b, "// base name and argument labels, which Swift folds: the first label joins\n")
	fmt.Fprintf(b, "// the base name capitalized, so the name below is not the source name.\n")
	fmt.Fprintf(b, "//\n// Objective-C entry thunk (a local symbol, reached only by selector):\n")
	fmt.Fprintf(b, "//\t%s\n", ob.ThunkSymbol)
	fmt.Fprintf(b, "var plan%s = swiftobjc.Plan{Class: %q, Selector: %q, Args: %d, Result: %v}\n\n",
		ob.GoName, ob.Plan.Class, ob.Plan.Selector, ob.Plan.Args, ob.Plan.Result)
	fmt.Fprintf(b, "func (lib *Handle) %s(recv uintptr", ob.GoName)
	for i := range ob.Plan.Args {
		fmt.Fprintf(b, ", a%d int", i)
	}
	b.WriteString(") (int, error) {\n")
	b.WriteString("\tif err := lib.check(); err != nil {\n\t\treturn 0, err\n\t}\n")
	fmt.Fprintf(b, "\targs := make([]uintptr, 0, %d)\n", ob.Plan.Args)
	for i := range ob.Plan.Args {
		fmt.Fprintf(b, "\targs = append(args, uintptr(a%d))\n", i)
	}
	fmt.Fprintf(b, "\tr, err := plan%s.Send(recv, args...)\n", ob.GoName)
	b.WriteString("\tif err != nil {\n")
	fmt.Fprintf(b, "\t\treturn 0, fmt.Errorf(\"%s: %s: %%w\", err)\n", pkg, ob.GoName)
	b.WriteString("\t}\n\treturn int(r), nil\n}\n")
}

func packageUsesObjC(res *Result) bool { return len(res.ObjC) > 0 }
