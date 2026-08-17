package swiftgen

import (
	"bytes"
	"fmt"
	"sort"
)

// This file emits everything an opaque result needs in the generated package:
// the owned value type, the swiftopaque.Function that resolves one descriptor
// per binding, and the call that writes the result through the indirect-result
// register.
//
// The whole point of the file is that the underlying type is never spelled.
// swiftfixture declares three functions whose signatures are identical apart
// from their names, and the answers differ in name, size, residency and
// triviality; every one of those facts comes from the descriptor at run time.
// A generated package that answered from the protocol would be right about one
// of the three and confidently wrong about the other two.

// opaqueShapes are the distinct protocols the package returns opaque values of,
// in a stable order.
func opaqueShapes(res *Result) []shape {
	seen := make(map[string]bool)
	var out []shape
	for _, bind := range res.Bound {
		s := bind.ResultShape
		if s.kind != shapeOpaque || seen[s.protoName] {
			continue
		}
		seen[s.protoName] = true
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].protoName < out[j].protoName })
	return out
}

// opaqueBindings are the bindings whose result is an opaque type, in the order
// they were bound. There is one descriptor per binding, not one per protocol:
// the descriptor is emitted beside the function's own symbol and names that
// function's underlying type.
func opaqueBindings(res *Result) []Binding {
	var out []Binding
	for _, bind := range res.Bound {
		if bind.ResultShape.kind == shapeOpaque {
			out = append(out, bind)
		}
	}
	return out
}

// packageUsesOpaque reports whether any binding returns an opaque value, and so
// needs the swiftopaque import and a Function per binding.
func packageUsesOpaque(res *Result) bool { return len(opaqueBindings(res)) > 0 }

// opaqueFunctionVar names the package-level swiftopaque.Function for one
// binding.
func opaqueFunctionVar(bind Binding) string { return "opaque" + bind.GoName }

// opaqueGoType is the generated value type for one protocol, without the
// pointer.
func opaqueGoType(s shape) string {
	return opaqueTypeName(protocolBaseName(s.protoName))
}

// emitOpaqueTypes writes the owned value type for each protocol the package
// returns opaque values of.
func (g *Generator) emitOpaqueTypes(b *bytes.Buffer, pkg string, res *Result) {
	for _, s := range opaqueShapes(res) {
		name := opaqueGoType(s)
		fmt.Fprintf(b, "// %s is one value of Swift type %s: a value\n", name, s.swift)
		fmt.Fprintf(b, "// whose type the signature declines to name, owned by the handle that\n")
		b.WriteString("// produced it.\n//\n")
		b.WriteString("// The underlying type is recovered from the opaque type descriptor the\n")
		b.WriteString("// compiler emitted beside the symbol, and from nothing else. Two\n")
		b.WriteString("// bindings of this type may have different underlying types; the\n")
		b.WriteString("// protocol in the Go type's name says only which requirements the\n")
		b.WriteString("// value satisfies.\n//\n")
		b.WriteString("// It must be closed exactly once. The value arrives at +1 and the\n")
		b.WriteString("// destroy witness is the caller's to run.\n")
		fmt.Fprintf(b, "type %s struct {\n", name)
		b.WriteString("\tlib   *Handle\n\tgen   uint64\n\tvalue *swiftopaque.Value\n}\n\n")

		b.WriteString("// check is the handle rule applied to this value.\n")
		fmt.Fprintf(b, "func (v *%s) check() error {\n", name)
		b.WriteString("\tif v == nil || v.lib == nil || v.value == nil {\n")
		fmt.Fprintf(b, "\t\treturn fmt.Errorf(%q, swiftcall.ErrClosed)\n", pkg+": "+name+": %w")
		b.WriteString("\t}\n\tif v.lib.gen == 0 || v.gen != v.lib.gen {\n")
		fmt.Fprintf(b, "\t\treturn fmt.Errorf(%q, swiftcall.ErrClosed)\n", pkg+": "+name+": %w")
		b.WriteString("\t}\n\treturn nil\n}\n\n")

		b.WriteString("// UnderlyingType is the module-qualified name of the type the opaque\n")
		b.WriteString("// type descriptor named. It is not derivable from the signature: the\n")
		b.WriteString("// same spelling covers every underlying type a module chooses.\n")
		fmt.Fprintf(b, "func (v *%s) UnderlyingType() (string, error) {\n", name)
		b.WriteString("\tif err := v.check(); err != nil {\n\t\treturn \"\", err\n\t}\n")
		b.WriteString("\treturn v.value.Type().Name(), nil\n}\n\n")

		b.WriteString("// Size is the underlying type's size in bytes, read from its value\n")
		b.WriteString("// witness table. It is what decided how large the buffer this value\n")
		b.WriteString("// lives in had to be.\n")
		fmt.Fprintf(b, "func (v *%s) Size() (int, error) {\n", name)
		b.WriteString("\tif err := v.check(); err != nil {\n\t\treturn 0, err\n\t}\n")
		b.WriteString("\treturn int(v.value.Type().Layout().Size), nil\n}\n\n")

		b.WriteString("// Close runs the underlying type's destroy witness over the value,\n")
		b.WriteString("// exactly once. Destruction is exempt from the generation check for\n")
		b.WriteString("// the reason a container's Close is: a value whose handle was closed\n")
		b.WriteString("// first still owns a live Swift value.\n")
		fmt.Fprintf(b, "func (v *%s) Close() error {\n", name)
		b.WriteString("\tif v == nil || v.lib == nil || v.value == nil {\n\t\treturn nil\n\t}\n")
		b.WriteString("\terr := v.value.Destroy()\n\tv.value = nil\n\treturn err\n}\n\n")
	}
}

// emitOpaqueResult writes the tail of a binding whose result is an opaque
// value: the buffer the underlying type's value witness table sizes, the call
// that writes into it through the indirect-result register, and the wrapper
// that owes the destroy.
func emitOpaqueResult(b *bytes.Buffer, pkg string, bind Binding, names []string) {
	name := opaqueGoType(bind.ResultShape)
	// The underlying type is recovered per call rather than at Open. It is
	// the same answer every time for a non-generic function, and asking for
	// it here is what keeps the buffer's size and the descriptor read in
	// one place instead of two that can disagree.
	fmt.Fprintf(b, "\tov, err := lib.%s.New(nil)\n", opaqueFunctionVar(bind))
	b.WriteString("\tif err != nil {\n")
	fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%q, err)\n", pkg+": "+bind.GoName+": %w")
	b.WriteString("\t}\n")
	fmt.Fprintf(b, "\t_, err = %s.Execute(lib.%s, 0, uintptr(ov.Pointer()), args)\n",
		planVar(bind.GoName), symbolVar(bind.GoName))
	b.WriteString("\tif err != nil {\n")
	fmt.Fprintf(b, "\t\tpanic(fmt.Sprintf(%q, err))\n", pkg+": "+bind.GoName+": %v")
	b.WriteString("\t}\n")
	// The buffer holds a value only once the call has written one.
	b.WriteString("\tov.SetInitialized()\n")
	for i, p := range bind.ParamShapes {
		if p.kind == shapeStruct && !p.frozen || p.kind == shapeExistential {
			fmt.Fprintf(b, "\truntime.KeepAlive(%s)\n", names[i])
		}
	}
	fmt.Fprintf(b, "\treturn &%s{lib: lib, gen: lib.gen, value: ov}, nil\n", name)
}

// emitOpaqueVerifyHelper writes the differential helper for a binding whose
// result is an opaque value.
//
// What the two sides compare is the underlying type's name: Go reads it out of
// the descriptor and Swift reports it through its own reflection. A value has
// no printed form the two could compare, and its identity is exactly the fact
// this slice is about.
func emitOpaqueVerifyHelper(b *bytes.Buffer, bind Binding) {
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
	b.WriteString("\tname, err := got.UnderlyingType()\n\tif err != nil { panic(err) }\n")
	b.WriteString("\treturn name\n}\n\n")
}
