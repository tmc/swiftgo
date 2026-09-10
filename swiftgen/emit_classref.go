package swiftgen

import (
	"bytes"
	"fmt"
	"sort"
	"strings"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

// A class-reference result: one integer register holding the instance address,
// arriving at +1.
//
// The value is not the class's storage and this generator never lays that out.
// A class instance is a heap object whose layout is the runtime's, and what
// crosses the call boundary is the reference alone — measured on H27 against
// the shipped CoreAIDelegates, where AIModelCache.default's getter returns the
// singleton in x0 and its disassembly ends in a tail branch to the retain that
// makes the result +1.
//
// The ownership is the whole reason this needs a wrapper rather than a bare
// uintptr. Measured on H27: swift_retainCount of the object AIModelCache.default
// returns went 5 -> 13 over eight further calls whose results were dropped, one
// leaked reference per call. Unlike F0's small-form String, whose release was a
// no-op and whose absence was therefore unobservable, this is a number that
// moves, so the release can be gated.

// classRefShape classifies a result whose type is a class this generator read a
// declaration for. ok is false when the spelling names no class of this module,
// which leaves the caller to refuse it for whatever reason it would otherwise
// have given.
//
// A non-final class is refused here even though the value representation does
// not depend on finality, and the reason is not the value: it is that nothing
// generated has called a member of one, so admitting the reference would hand
// out a receiver whose every method is refused for a different reason than the
// one that matters.
func (g *Generator) classRefShape(typ string) (shape, string, bool) {
	name := typeBaseName(typ)
	if strings.Contains(typ, ".") && typ != g.Module+"."+name {
		// A class of another module. Its declaration is not in this
		// file, so its finality and its genericity were not read, and
		// matching it on the base name alone would take another
		// module's AIModelCache for this one's.
		return shape{}, "", false
	}
	var decl *swiftinterface.Decl
	for i := range g.Decls {
		d := &g.Decls[i]
		if d.Kind == swiftinterface.KindClass && d.Name == name && d.Scope == swiftinterface.ScopeTopLevel {
			decl = d
			break
		}
	}
	if decl == nil {
		return shape{}, "", false
	}
	if len(decl.GenericParams) > 0 {
		return shape{}, fmt.Sprintf("class %s is generic; its metadata is a hidden argument rather than the self register, and it is not supplied", name), true
	}
	if !decl.IsFinal {
		return shape{}, fmt.Sprintf("class %s is not final; a reference to an overridable class is one word like any other, and no member of one has been called from a generated binding", name), true
	}
	return shape{
		kind: shapeClassRef, width: 8, align: 8, words: 1, file: swiftcall.KindInt,
		goType: "*" + exportedName(name), swift: typ, structName: name,
	}, "", true
}

// ownedClassShapes lists the class-reference results this package returns, one
// per distinct class, in Go-name order so that regenerating writes the same
// bytes.
func ownedClassShapes(res *Result) []shape {
	seen := make(map[string]bool)
	var out []shape
	for _, bind := range res.Bound {
		s := bind.ResultShape
		if s.kind != shapeClassRef || seen[s.goType] {
			continue
		}
		seen[s.goType] = true
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].goType < out[j].goType })
	return out
}

// packageUsesOwnedClass reports whether any binding returns a class reference,
// which the handle needs the Swift runtime for: the release is
// swift_release's, not the module's.
func packageUsesOwnedClass(res *Result) bool {
	return len(ownedClassShapes(res)) > 0
}

// ownedClassName is the Go type name of the wrapper for one class-reference
// shape.
func ownedClassName(s shape) string { return exportedName(s.structName) }

// emitOwnedClasses writes one wrapper type per class this package returns a
// reference to.
func (g *Generator) emitOwnedClasses(b *bytes.Buffer, pkg string, res *Result) {
	for _, s := range ownedClassShapes(res) {
		if ownedClassUsesReceiver(res, s) {
			continue
		}
		g.emitOwnedClass(b, pkg, s)
	}
}

// ownedClassUsesReceiver reports whether s uses an existing class-receiver
// wrapper instead of emitting a second wrapper for the same Swift class.
func ownedClassUsesReceiver(res *Result, s shape) bool {
	name := ownedClassName(s)
	for _, r := range res.Receivers {
		if r.IsClass && r.GoName == name {
			return true
		}
	}
	return false
}

func (g *Generator) emitOwnedClass(b *bytes.Buffer, pkg string, s shape) {
	name := ownedClassName(s)
	closed := pkg + ": " + name + ": %w"

	fmt.Fprintf(b, "// %s owns one strong reference to a %s instance.\n", name, s.swift)
	fmt.Fprintf(b, "//\n")
	fmt.Fprintf(b, "// The reference arrived at +1 and this value owns it: [%s.Close]\n", name)
	fmt.Fprintf(b, "// releases it exactly once and every other method refuses afterwards.\n")
	fmt.Fprintf(b, "// Dropping the value without closing it leaks one reference, which is\n")
	fmt.Fprintf(b, "// silent — a class instance is not pinned Go memory, so nothing panics —\n")
	fmt.Fprintf(b, "// and observable, because swift_retainCount reports it.\n")
	fmt.Fprintf(b, "//\n")
	fmt.Fprintf(b, "// It belongs to the handle that created it and is not safe for\n")
	fmt.Fprintf(b, "// concurrent use.\n")
	fmt.Fprintf(b, "type %s struct {\n\tlib *Handle\n\tgen uint64\n\tobject uintptr\n}\n\n", name)

	fmt.Fprintf(b, "// check is the handle rule applied to this value.\n")
	fmt.Fprintf(b, "func (v *%s) check(lib *Handle) error {\n", name)
	fmt.Fprintf(b, "\tif v == nil || v.lib == nil || v.object == 0 {\n")
	fmt.Fprintf(b, "\t\treturn fmt.Errorf(%q, swiftcall.ErrClosed)\n\t}\n", closed)
	b.WriteString("\tif lib != nil && v.lib != lib {\n")
	fmt.Fprintf(b, "\t\treturn fmt.Errorf(%q, swiftcall.ErrForeignHandle)\n\t}\n", closed)
	b.WriteString("\tif v.lib.gen == 0 || v.gen != v.lib.gen {\n")
	fmt.Fprintf(b, "\t\treturn fmt.Errorf(%q, swiftcall.ErrClosed)\n\t}\n", closed)
	b.WriteString("\treturn nil\n}\n\n")

	emitClassInspectionMethods(b, pkg, name)

	fmt.Fprintf(b, "// Close releases the one reference this value owns, exactly once.\n")
	fmt.Fprintf(b, "// Destruction is exempt from the generation check every other method\n")
	fmt.Fprintf(b, "// makes: a value whose handle was closed first still owns a live Swift\n")
	fmt.Fprintf(b, "// object, and the image stays mapped for the life of the process, so\n")
	fmt.Fprintf(b, "// swift_release is still callable. A value that holds nothing reports\n")
	fmt.Fprintf(b, "// nothing.\n")
	fmt.Fprintf(b, "func (v *%s) Close() error {\n", name)
	b.WriteString("\tif v == nil || v.lib == nil || v.object == 0 { return nil }\n")
	b.WriteString("\tv.lib.runtime.Release(v.object)\n\tv.object = 0\n\treturn nil\n}\n\n")
}

// emitClassInspectionMethods writes Pointer, TypeName, and RetainCount for a
// class wrapper value.
func emitClassInspectionMethods(b *bytes.Buffer, pkg, name string) {
	fmt.Fprintf(b, "// Pointer is the instance address. It is the identity of the object and\n")
	fmt.Fprintf(b, "// nothing else: the storage behind it is the runtime's, and this package\n")
	fmt.Fprintf(b, "// lays out no field of it.\n")
	fmt.Fprintf(b, "func (v *%s) Pointer() (uintptr, error) {\n", name)
	b.WriteString("\tif err := v.check(nil); err != nil { return 0, err }\n")
	b.WriteString("\treturn v.object, nil\n}\n\n")

	fmt.Fprintf(b, "// TypeName is the dynamic type of the instance, read through\n")
	fmt.Fprintf(b, "// swift_getObjectType. It is what the differential compares against\n")
	fmt.Fprintf(b, "// Swift's own reflection: a reference has no printed value the two sides\n")
	fmt.Fprintf(b, "// could compare, and its type is a fact both can name.\n")
	fmt.Fprintf(b, "func (v *%s) TypeName() (string, error) {\n", name)
	b.WriteString("\tif err := v.check(nil); err != nil { return \"\", err }\n")
	b.WriteString("\tty, err := v.lib.runtime.ObjectType(v.object)\n")
	fmt.Fprintf(b, "\tif err != nil { return \"\", fmt.Errorf(%q, err) }\n", pkg+": "+name+": type of instance: %w")
	b.WriteString("\treturn ty.Name(), nil\n}\n\n")

	fmt.Fprintf(b, "// RetainCount is the instance's strong reference count. It is here\n")
	fmt.Fprintf(b, "// because the ownership contract above is otherwise unobservable: a\n")
	fmt.Fprintf(b, "// dropped Close leaks a reference and nothing else reports it.\n")
	fmt.Fprintf(b, "func (v *%s) RetainCount() (uint64, error) {\n", name)
	b.WriteString("\tif err := v.check(nil); err != nil { return 0, err }\n")
	b.WriteString("\tn, err := v.lib.runtime.RetainCount(v.object)\n")
	fmt.Fprintf(b, "\tif err != nil { return 0, fmt.Errorf(%q, err) }\n", pkg+": "+name+": retain count: %w")
	b.WriteString("\treturn n, nil\n}\n\n")
}

// emitClassRefVerifyHelper writes the differential helper for a binding whose
// result is a class reference.
//
// What the two sides compare is the instance's dynamic type name: Go reads it
// through swift_getObjectType and Swift reports it through its own reflection.
// A reference has no printed form the two could compare, and its address is a
// property of one process.
//
// The helper closes the value, which is what keeps the differential from being
// a leak per row. The balance itself is not asserted here — a differential row
// answers one string — and is gated where the count can be read: for
// CoreAIDelegates that is TestF1ClassStaticOwnershipIsObservable in
// internal/coreaidelegates, which drops N results, requires the count to climb
// by N, and only then closes them.
func emitClassRefVerifyHelper(b *bytes.Buffer, bind Binding) {
	fmt.Fprintf(b, "func swiftVerify%s(", bind.GoName)
	for i := range bind.ParamShapes {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "a%d %s", i, bind.Params[i])
	}
	b.WriteString(") string {\n")
	fmt.Fprintf(b, "\tgot, err := lib.%s(", bind.GoName)
	for i := range bind.ParamShapes {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "a%d", i)
	}
	b.WriteString(")\n\tif err != nil { panic(err) }\n")
	b.WriteString("\tdefer func() { if err := got.Close(); err != nil { panic(err) } }()\n")
	b.WriteString("\tname, err := got.TypeName()\n\tif err != nil { panic(err) }\n")
	b.WriteString("\treturn name\n}\n\n")
}
