package swiftgen

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
)

// This file emits everything a value of protocol type needs in the generated
// package: the container type that owns one, the builder the handle resolves
// for each protocol, and the argument and result forms of the container.
//
// The container's ownership is the whole of the difficulty. It arrives from
// Swift at +1 and the caller owes exactly one destroy; it goes in at +0 and the
// callee owes nothing. Both mistakes are silent — a leak returns every correct
// answer, and an over-release faults only sometimes — so the generated package
// carries an ownership gate that counts Swift-side lifetime events rather than
// relying on the differential, which cannot see either one.

// existentialShapes are the distinct protocols the package moves containers of,
// in a stable order.
func existentialShapes(res *Result) []shape {
	seen := make(map[string]bool)
	var out []shape
	for _, bind := range res.Bound {
		for _, s := range append(append([]shape{}, bind.ParamShapes...), bind.ResultShape) {
			if s.kind != shapeExistential || seen[s.protoName] {
				continue
			}
			seen[s.protoName] = true
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].protoName < out[j].protoName })
	return out
}

// packageUsesExistential reports whether any binding moves a value of protocol
// type, and so needs the swiftexistential import and a builder per protocol.
func packageUsesExistential(res *Result) bool { return len(existentialShapes(res)) > 0 }

// bindingUsesExistential reports whether a container travels in either
// direction.
func bindingUsesExistential(bind Binding) bool {
	if bind.ResultShape.kind == shapeExistential {
		return true
	}
	for _, s := range bind.ParamShapes {
		if s.kind == shapeExistential {
			return true
		}
	}
	return false
}

// existentialBuilderVar names the package-level swiftexistential.Builder for
// one protocol. One Builder serves every binding that moves a container of it.
func existentialBuilderVar(s shape) string {
	return "exist" + exportedName(protocolBaseName(s.protoName))
}

// protocolBaseName is the protocol's own name, without its module.
func protocolBaseName(proto string) string {
	for i := len(proto) - 1; i >= 0; i-- {
		if proto[i] == '.' {
			return proto[i+1:]
		}
	}
	return proto
}

// existentialGoType is the generated container type for one protocol, without
// the pointer.
func existentialGoType(s shape) string {
	return existentialTypeName(protocolBaseName(s.protoName))
}

// emitExistentialTypes writes the owned container type for each protocol the
// package moves values of.
//
// There is one type per protocol rather than one shared type, so that a
// container built for one protocol cannot be handed to a call expecting
// another: the two are the same forty bytes and the mistake would be a wrong
// witness table dispatched through, which is a plausible integer and no fault.
func (g *Generator) emitExistentialTypes(b *bytes.Buffer, pkg string, res *Result) {
	for _, s := range existentialShapes(res) {
		name := existentialGoType(s)
		fmt.Fprintf(b, "// %s is one value of Swift type %s: the opaque\n", name, s.swift)
		fmt.Fprintf(b, "// existential container, owned by the handle that produced it.\n//\n")
		b.WriteString("// The container is what Swift passes and returns; the payload inside it\n")
		b.WriteString("// is opaque here, and whether it lives in the container's inline buffer\n")
		b.WriteString("// or in a box the container points at is the runtime's decision, which\n")
		b.WriteString("// [Boxed] reports and no code here second-guesses.\n//\n")
		b.WriteString("// It must be closed exactly once. A value returned by Swift arrives at\n")
		b.WriteString("// +1 and the destroy is the caller's; passing it to a call does not\n")
		b.WriteString("// consume it, because the argument convention is +0 guaranteed.\n")
		fmt.Fprintf(b, "type %s struct {\n", name)
		b.WriteString("\tlib   *Handle\n\tgen   uint64\n\tvalue *swiftexistential.Value\n}\n\n")

		b.WriteString("// check is the handle rule applied to this value.\n")
		fmt.Fprintf(b, "func (v *%s) check(lib *Handle) error {\n", name)
		b.WriteString("\tif v == nil || v.lib == nil || v.value == nil {\n")
		fmt.Fprintf(b, "\t\treturn fmt.Errorf(%q, swiftcall.ErrClosed)\n", pkg+": "+name+": %w")
		b.WriteString("\t}\n\tif lib != nil && v.lib != lib {\n")
		fmt.Fprintf(b, "\t\treturn fmt.Errorf(%q, swiftcall.ErrForeignHandle)\n", pkg+": "+name+": %w")
		b.WriteString("\t}\n\tif v.lib.gen == 0 || v.gen != v.lib.gen {\n")
		fmt.Fprintf(b, "\t\treturn fmt.Errorf(%q, swiftcall.ErrClosed)\n", pkg+": "+name+": %w")
		b.WriteString("\t}\n\treturn nil\n}\n\n")

		b.WriteString("// pointer is the container's address, which is what an argument of\n")
		b.WriteString("// protocol type travels as. It is unexported: the address is the\n")
		b.WriteString("// generated call's business and outlives nothing the caller holds.\n")
		fmt.Fprintf(b, "func (v *%s) pointer() uintptr {\n\treturn uintptr(v.value.Pointer())\n}\n\n", name)

		b.WriteString("// PayloadType is the dynamic type of the value in the container, which\n")
		b.WriteString("// the container carries alongside it.\n")
		fmt.Fprintf(b, "func (v *%s) PayloadType() (string, error) {\n", name)
		b.WriteString("\tif err := v.check(nil); err != nil {\n\t\treturn \"\", err\n\t}\n")
		b.WriteString("\tt, err := v.value.PayloadType()\n\tif err != nil {\n\t\treturn \"\", err\n\t}\n")
		b.WriteString("\treturn t.Name(), nil\n}\n\n")

		b.WriteString("// Boxed reports whether the payload lives in a separately allocated box\n")
		b.WriteString("// rather than in the container's inline buffer. The answer is the\n")
		b.WriteString("// payload's own value witness flag, not a comparison against its size.\n")
		fmt.Fprintf(b, "func (v *%s) Boxed() (bool, error) {\n", name)
		b.WriteString("\tif err := v.check(nil); err != nil {\n\t\treturn false, err\n\t}\n")
		b.WriteString("\treturn v.value.Boxed()\n}\n\n")

		b.WriteString("// Copy returns a second container holding the same value. Both must be\n")
		b.WriteString("// closed: a copy is an owned value, not an alias.\n")
		fmt.Fprintf(b, "func (v *%s) Copy() (*%s, error) {\n", name, name)
		b.WriteString("\tif err := v.check(nil); err != nil {\n\t\treturn nil, err\n\t}\n")
		b.WriteString("\tdup, err := v.value.Copy()\n\tif err != nil {\n\t\treturn nil, err\n\t}\n")
		fmt.Fprintf(b, "\treturn &%s{lib: v.lib, gen: v.gen, value: dup}, nil\n}\n\n", name)

		b.WriteString("// Take moves the value into a new container and leaves this one holding\n")
		b.WriteString("// nothing. The returned container owes the one close this one owed.\n")
		fmt.Fprintf(b, "func (v *%s) Take() (*%s, error) {\n", name, name)
		b.WriteString("\tif err := v.check(nil); err != nil {\n\t\treturn nil, err\n\t}\n")
		b.WriteString("\tmoved, err := v.value.Take()\n\tif err != nil {\n\t\treturn nil, err\n\t}\n")
		fmt.Fprintf(b, "\treturn &%s{lib: v.lib, gen: v.gen, value: moved}, nil\n}\n\n", name)

		b.WriteString("// Close destroys the container, exactly once. Destruction is exempt from\n")
		b.WriteString("// the generation check for the reason a receiver's Close is: a value\n")
		b.WriteString("// whose handle was closed first still owns a live Swift value, and the\n")
		b.WriteString("// witness that ends it is still callable.\n")
		fmt.Fprintf(b, "func (v *%s) Close() error {\n", name)
		b.WriteString("\tif v == nil || v.lib == nil || v.value == nil {\n\t\treturn nil\n\t}\n")
		b.WriteString("\terr := v.value.Destroy()\n\tv.value = nil\n\treturn err\n}\n\n")
	}
}

// emitExistentialResult writes the tail of a binding whose result is a
// container: the storage the caller owns, the call that writes into it through
// the indirect-result register, and the wrapper that owes the destroy.
func emitExistentialResult(b *bytes.Buffer, pkg string, bind Binding, names []string) {
	s := bind.ResultShape
	name := existentialGoType(s)
	fmt.Fprintf(b, "\tev, err := lib.%s.New()\n", existentialBuilderVar(s))
	b.WriteString("\tif err != nil {\n")
	fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%q, err)\n", pkg+": "+bind.GoName+": %w")
	b.WriteString("\t}\n")
	fmt.Fprintf(b, "\t_, err = %s.Execute(lib.%s, 0, uintptr(ev.Pointer()), args)\n",
		planVar(bind.GoName), symbolVar(bind.GoName))
	b.WriteString("\tif err != nil {\n")
	fmt.Fprintf(b, "\t\tpanic(fmt.Sprintf(%q, err))\n", pkg+": "+bind.GoName+": %v")
	b.WriteString("\t}\n")
	// The container is initialized only once the call has written it.
	// Marking it before the call would arm the destroy witness over zeroes.
	b.WriteString("\tev.SetInitialized()\n")
	for i, p := range bind.ParamShapes {
		if p.kind == shapeStruct && !p.frozen || p.kind == shapeExistential {
			fmt.Fprintf(b, "\truntime.KeepAlive(%s)\n", names[i])
		}
	}
	fmt.Fprintf(b, "\treturn &%s{lib: lib, gen: lib.gen, value: ev}, nil\n", name)
}

// emitExistentialArg appends the address of a container as one argument. The
// convention is +0 guaranteed: the callee reads through the pointer and does
// not consume the container, so the caller still owes the destroy.
func emitExistentialArg(b *bytes.Buffer, name string) {
	fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(%s.pointer()))\n", name)
}

// existentialProducerCall is the Go expression the differential uses to obtain
// one container: a closure calling the producing binding, which the verify
// helper then closes.
func existentialProducerCall(s shape, p ExistentialProducer, arg int) string {
	return "func() (*" + existentialGoType(s) + ", error) { return lib." + p.GoName + "(" + strconv.Itoa(arg) + ") }"
}

// emitExistentialVerifyHelper writes the differential helper for a binding
// that moves a container.
//
// The helper takes a maker for each existential parameter rather than a value,
// because a container is produced by a call and the frame that produces one
// owes its destroy. Both closes are fatal on error: dropping either is exactly
// the mistake the ownership gate counts, and a helper that swallowed the error
// would hide it here.
func emitExistentialVerifyHelper(b *bytes.Buffer, bind Binding) {
	fmt.Fprintf(b, "func swiftVerify%s(", bind.GoName)
	for i, s := range bind.ParamShapes {
		if i > 0 {
			b.WriteString(", ")
		}
		if s.kind == shapeExistential {
			fmt.Fprintf(b, "mk%d func() (%s, error)", i, s.goType)
			continue
		}
		fmt.Fprintf(b, "a%d %s", i, bind.Params[i])
	}
	b.WriteString(") string {\n")
	for i, s := range bind.ParamShapes {
		if s.kind != shapeExistential {
			continue
		}
		fmt.Fprintf(b, "\ta%d, err%d := mk%d()\n\tif err%d != nil { panic(err%d) }\n", i, i, i, i, i)
		fmt.Fprintf(b, "\tdefer func() { if err := a%d.Close(); err != nil { panic(err) } }()\n", i)
	}
	fmt.Fprintf(b, "\tgot, err := lib.%s(", bind.GoName)
	for i := range bind.ParamShapes {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "a%d", i)
	}
	b.WriteString(")\n\tif err != nil { panic(err) }\n")
	if bind.ResultShape.kind == shapeExistential {
		b.WriteString("\tdefer func() { if err := got.Close(); err != nil { panic(err) } }()\n")
		b.WriteString("\tname, err := got.PayloadType()\n\tif err != nil { panic(err) }\n")
		b.WriteString("\treturn name\n}\n\n")
		return
	}
	fmt.Fprintf(b, "\treturn %s\n}\n\n", resultRender(bind.ResultShape, "got"))
}
