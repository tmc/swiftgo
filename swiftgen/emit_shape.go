package swiftgen

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// This file emits the B2 shape machinery into the generated package: the
// value types a binding packs and unpacks (tuples and frozen struct values),
// per-shape argument building, and per-shape result unpacking.

// exportName upper-cases the first letter of a Swift stored-property name for
// the generated Go struct field.
func exportName(name string) string {
	if name == "" {
		return name
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

// structWord is the expression for one word of a frozen struct value. B2
// admits frozen structs whose fields are all word-sized, so field i is word i.
func structWord(s shape, name string, word int) string {
	return fmt.Sprintf("uintptr(%s.%s)", name, exportName(s.fields[word].name))
}

// bindingSignatureTail is the result list of a generated binding.
//
// Every binding returns an error, because the handle it is called on may be
// closed. A binding whose Swift declaration returns Void returns that error
// alone: there is no value, and a "(struct{}, error)" would be a value-shaped
// hole where the caller has nothing to read.
func bindingSignatureTail(bind Binding) string {
	if bind.Result == "" {
		return "error"
	}
	return "(" + bind.Result + ", error)"
}

// emitBindingFail writes one binding's early return: the zero value of its
// result, if it has one, and the return of errExpr.
//
// It exists because a Void binding and a value binding differ in every failure
// path, and spelling the difference at each of the nine sites is nine chances
// for one of them to keep returning a value the signature no longer declares.
func emitBindingFail(b *bytes.Buffer, indent string, bind Binding, errExpr string) {
	if bind.Result == "" {
		fmt.Fprintf(b, "%sreturn %s\n", indent, errExpr)
		return
	}
	fmt.Fprintf(b, "%svar zero %s\n", indent, bind.Result)
	fmt.Fprintf(b, "%sreturn zero, %s\n", indent, errExpr)
}

// inOutVar names the pinned one-word buffer an inout parameter's value is
// copied into, whose address the callee is handed.
func inOutVar(pos int) string { return "p" + strconv.Itoa(pos) + "io" }

// emitInOutCopyIn writes the copy-in half of an inout parameter: the caller's
// value into byte or word storage this frame owns and pins.
//
// The buffer is this frame's rather than the caller's variable because the
// caller's variable has unknown provenance — it may address a field
// of a larger object, a slice element, or Go memory the collector may move —
// and the pin has to cover exactly the storage Swift writes. Measured: pinning is
// required and runtime.KeepAlive alone is unsound for this exact call.
func emitInOutCopyIn(b *bytes.Buffer, name string, pos int, s shape) {
	buf := inOutVar(pos)
	if s.goType == "bool" {
		fmt.Fprintf(b, "\tvar %s [1]byte\n\tif *%s { %s[0] = 1 }\n", buf, name, buf)
	} else {
		fmt.Fprintf(b, "\t%s := [1]uintptr{uintptr(*%s)}\n", buf, name)
	}
	fmt.Fprintf(b, "\tpinner.Pin(&%s)\n", buf)
}

// emitInOutWriteback writes the copy-out half: the value the callee wrote, back
// into the caller's storage, once.
//
// Once, and after the call has been established to have happened. The callee
// writes through the address while it runs, so the buffer already holds the
// new value here; this copy is what makes it the caller's. A binding that
// omitted it would return a caller's variable the callee had already been told
// to change, which is the failure the differential against Swift catches.
func emitInOutWriteback(b *bytes.Buffer, name string, pos int, s shape) {
	if s.goType == "bool" {
		fmt.Fprintf(b, "\t*%s = %s[0]&1 != 0\n", name, inOutVar(pos))
		return
	}
	fmt.Fprintf(b, "\t*%s = %s(%s[0])\n", name, s.goType, inOutVar(pos))
}

// bindingInOut reports whether parameter i is one the callee writes through.
func bindingInOut(bind Binding, i int) bool {
	return i < len(bind.InOut) && bind.InOut[i]
}

// bindingInOutCopied reports whether parameter i is an inout the caller copies
// into a buffer of its own and copies back out.
//
// A whole-word integer or one-byte Bool pointee is copied. A resilient struct is handed
// over in place: the Go value is already a handle over storage Swift
// initialized, so there is nothing to copy in, nothing to write back, and no
// pin to take here -- the handle pinned its own buffer when it allocated it,
// and holds it for as long as the handle lives, which is longer than the call.
//
// Copying such a value would be wrong twice over rather than merely wasteful.
// Copy-in duplicates the bits of a value that owns a reference, leaving two
// owners and one destroy; copy-out writes the new value over the old without
// destroying the old, which is a dropped destroy. Neither is visible for a
// word, which owns nothing, and both are visible for a value whose value
// witness table sets IsNonPOD.
func bindingInOutCopied(bind Binding, i int) bool {
	return bindingInOut(bind, i) && i < len(bind.ParamShapes) && bind.ParamShapes[i].kind == shapeScalar
}

// emitThrowCheck writes the untyped-throw protocol on the Go side of a
// throwing binding: read x21, and on a non-zero value release the box exactly
// once and report it as this binding's error.
//
// Four measured facts fix the shape of these six lines.
//
// The discriminator is x21 and only x21. On the thrown path the result
// registers are undefined — an -Onone throwing function loads x0 from an
// uninitialised stack slot, and the run prints x0 = 0xfffffffffffffff0 with a
// live error box in x21 — so nothing may be read out of them. That is why the
// check precedes every read of result.R1.
//
// The box arrives at +1 and is the caller's. Exactly one swift_errorRelease
// destroys it: with an instrumented error class, one release runs the deinit,
// zero releases leaks it with the deinit never running, and two releases
// segfault. So the release is here, on the one path that has a box, and the
// error value handed to the Go caller carries the address rather than the
// ownership.
//
// The release is before the return rather than deferred, because the caller
// may drop the error and nothing else would then run.
//
// Nothing is released on the success path: x21 is zero there, and
// swift_errorRelease of zero is not the contract being followed, it is a
// second contract that happens to be harmless.
func emitThrowCheck(b *bytes.Buffer, pkg string, bind Binding) {
	if !bind.Throws {
		return
	}
	b.WriteString("\tif result.Err != 0 {\n")
	b.WriteString("\t\tthrown := swiftruntime.ExtractError(result.Err)\n")
	b.WriteString("\t\tlib.runtime.ErrorRelease(result.Err)\n")
	emitBindingFail(b, "\t\t", bind, fmt.Sprintf("fmt.Errorf(%q, thrown)", pkg+": "+bind.GoName+": %w"))
	b.WriteString("\t}\n")
}

// selfExpr is the word the call puts in the self register. It is the literal
// zero for a top-level function, whose plan does not write the register at all,
// and the metadata a static member's own accessor returned for one that does.
// The plan decides whether the word is used; this decides what it is.
func selfExpr(bind Binding) string {
	if bind.SelfMetatype {
		return "m0.R1"
	}
	return "0"
}

// emitFunc is the plan-driven binding for one top-level declaration.
func (g *Generator) emitFunc(b *bytes.Buffer, pkg string, bind Binding) {
	if bind.bookmarkWrite {
		emitBookmarkWrite(b)
		return
	}
	if bind.bookmarkResourceValues {
		emitBookmarkResourceValues(b, bind)
		return
	}
	if bind.bookmarkRead {
		emitBookmarkRead(b)
		return
	}
	names := paramNames(len(bind.Params))

	if len(bind.Substitution) > 0 {
		fmt.Fprintf(b, "// %s calls %s.%s<%s>.\n//\n", bind.GoName, g.Module, bind.SwiftName,
			strings.Join(bind.Substitution, ", "))
		if len(bind.Metatypes) > 0 {
			b.WriteString("// Every argument is a metatype, whose runtime value is the\n")
			b.WriteString("// substituted type's metadata, so the call takes no Go value at\n")
			b.WriteString("// all. The metadata follows in the registers the plan names, and\n")
			b.WriteString("// one witness table per conformance requirement follows that.\n//\n")
		} else {
			b.WriteString("// Every argument is passed indirectly, which is how an unspecialized\n")
			b.WriteString("// generic parameter travels whatever its size, and one type-metadata\n")
			b.WriteString("// pointer per type parameter follows them in the hidden registers the\n")
			b.WriteString("// plan names.\n//\n")
		}
		fmt.Fprintf(b, "// Symbol: %s\n", bind.Symbol)
	} else if bind.StaticMethod {
		fmt.Fprintf(b, "// %s calls the static method %s.%s.\n//\n", bind.GoName, bind.SwiftReceiver, bind.SwiftName)
		b.WriteString("// A static method of a struct or an enum takes no receiver value and,\n")
		if bind.SelfMetatype {
			b.WriteString("// measured, no self register: its metatype is thin. The type's metadata\n")
			b.WriteString("// is placed in the register anyway, the way a static property's is.\n//\n")
		} else {
			b.WriteString("// measured, no self register: its metatype is thin and no metadata\n")
			b.WriteString("// argument is passed. Both operands borrow initialized value storage.\n//\n")
		}
		fmt.Fprintf(b, "// Symbol: %s\n", bind.Symbol)
	} else if bind.SelfMetatype {
		fmt.Fprintf(b, "// %s reads the static property %s.%s.\n//\n", bind.GoName, bind.SwiftReceiver, bind.SwiftName)
		b.WriteString("// A static member takes no receiver value. Its self register carries\n")
		b.WriteString("// the type's metadata, which the accessor called just above produces,\n")
		b.WriteString("// and the metadata is placed whether or not the callee reads it.\n//\n")
		fmt.Fprintf(b, "// Symbol: %s\n", bind.Symbol)
	} else {
		fmt.Fprintf(b, "// %s calls %s.%s.\n//\n// Symbol: %s\n", bind.GoName, g.Module, bind.SwiftName, bind.Symbol)
	}
	fmt.Fprintf(b, "func (lib *Handle) %s(", bind.GoName)
	for i, t := range bind.Params {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "%s %s", names[i], t)
	}
	// Every binding returns an error: the handle it is called on may be
	// closed, and a binding that takes an owned value may be handed one
	// another handle owns. Both are caller mistakes rather than the
	// generator's, and both are the handle rule, not a wrong lowering.
	b.WriteString(") " + bindingSignatureTail(bind) + " {\n")
	b.WriteString("\tif err := lib.check(); err != nil {\n")
	emitBindingFail(b, "\t\t", bind, "err")
	b.WriteString("\t}\n")
	for i, s := range bind.ParamShapes {
		if (s.kind != shapeStruct || s.frozen) && s.kind != shapeExistential {
			continue
		}
		fmt.Fprintf(b, "\tif err := %s.check(lib); err != nil {\n", names[i])
		emitBindingFail(b, "\t\t", bind, "err")
		b.WriteString("\t}\n")
	}

	// An escaping callback and an Objective-C block are values this handle
	// owns, like a resilient struct: neither must be closed, and neither
	// must belong to another handle. The check is before anything is built,
	// because a refused call must build nothing.
	for i, s := range bind.ParamShapes {
		if s.kind != shapeEscaping && s.kind != shapeBlock && s.kind != shapeObjCDelegate {
			continue
		}
		fmt.Fprintf(b, "\tif err := %s.use(lib); err != nil {\n", names[i])
		emitBindingFail(b, "\t\t", bind, fmt.Sprintf("fmt.Errorf(%q, err)",
			pkg+": "+bind.GoName+": parameter "+strconv.Itoa(i)+": %w"))
		b.WriteString("\t}\n")
	}

	// Every address handed to Swift is pinned for the duration of the call:
	// an argument buffer the caller lays out, and the result buffer x8
	// points at.
	if bindingPins(bind) {
		b.WriteString("\tvar pinner runtime.Pinner\n\tdefer pinner.Unpin()\n")
	}
	// An inout parameter's storage is laid out and pinned before the
	// argument list, because the address is what goes in the register and
	// the pin has to be in force before the call, not merely before the
	// return.
	for i := range bind.ParamShapes {
		if !bindingInOutCopied(bind, i) {
			continue
		}
		fmt.Fprintf(b, "\tif %s == nil {\n", names[i])
		emitBindingFail(b, "\t\t", bind, fmt.Sprintf("fmt.Errorf(%q)",
			pkg+": "+bind.GoName+": parameter "+strconv.Itoa(i)+": nil inout storage"))
		b.WriteString("\t}\n")
		emitInOutCopyIn(b, names[i], i, bind.ParamShapes[i])
	}
	// A String argument is built before the argument list, because building
	// it can fail — a Go string is bytes and need not be well-formed UTF-8
	// — and because the release it owes is owed from here on whichever way
	// the call goes.
	for i, s := range bind.ParamShapes {
		if s.kind != shapeString {
			continue
		}
		fmt.Fprintf(b, "\t%s, err := swiftstring.FromUTF8(%s)\n", stringVar(i), names[i])
		b.WriteString("\tif err != nil {\n")
		emitBindingFail(b, "\t\t", bind, fmt.Sprintf("fmt.Errorf(%q, err)",
			pkg+": "+bind.GoName+": parameter "+strconv.Itoa(i)+": %w"))
		b.WriteString("\t}\n")
		// Measured: the callee neither retains nor releases a String
		// parameter, and a Swift caller emits no retain/release pair
		// around the call either. The convention is +0 guaranteed, so
		// the storage stays this frame's to release.
		fmt.Fprintf(b, "\tdefer func() { _ = %s.Release() }()\n", stringVar(i))
	}
	// A Dictionary or a Set argument is built before the argument list for
	// the same two reasons a String is: building it can fail, and the
	// release it owes is owed from here on whichever way the call goes.
	for i, s := range bind.ParamShapes {
		if s.kind != shapeDictionary && s.kind != shapeSet {
			continue
		}
		emitHashedBuild(b, pkg, bind, names[i], i, s)
	}
	// An Array argument is built before the argument list for the same two
	// reasons a String is: building it allocates and can fail, and the one
	// release it owes is owed from here on whichever way the call goes.
	for i, s := range bind.ParamShapes {
		if s.kind != shapeArray {
			continue
		}
		emitArrayBuild(b, pkg, bind, names[i], i, s)
	}
	// A closure argument is lent before the argument list and returned
	// when the binding returns, on whichever path it returns by. The loan
	// is what makes the two words valid, and nonescaping is what makes
	// returning it at that moment correct.
	for i, s := range bind.ParamShapes {
		if s.kind != shapeClosure {
			continue
		}
		emitClosureLend(b, pkg, bind, names[i], i)
	}
	// The metadata is acquired before the arguments are laid out, because
	// acquiring it is a call of its own and a failure there is not a
	// failure of this one. The acquisitions are in dependency order: a
	// bound generic's accessor is handed the metadata of its arguments,
	// which the lines above it produced.
	for i, m := range bind.Metadata {
		var args strings.Builder
		for _, a := range m.Args {
			fmt.Fprintf(&args, ", m%d.R1", a)
		}
		fmt.Fprintf(b, "\tm%d, err := %s.Execute(lib.%s, 0, 0, nil%s)\n",
			i, planVar("Metadata"+m.GoName), symbolVar("Metadata"+m.GoName), args.String())
		b.WriteString("\tif err != nil {\n")
		fmt.Fprintf(b, "\t\tpanic(fmt.Sprintf(%q, err))\n",
			pkg+": "+bind.GoName+": metadata for "+m.Type+": %v")
		b.WriteString("\t}\n")
	}
	// A witness table is a query, not a symbol: a conditional conformance
	// emits no table, so the runtime is asked for one and an absent answer
	// is this call's error rather than a nil word handed to Swift.
	for i, w := range bind.Witnesses {
		fmt.Fprintf(b, "\tw%d, err := lib.witness(m%d.R1, lib.%s, %q, %q)\n",
			i, w.Metadata, protocolVar(w.GoName), w.Type, w.Protocol)
		b.WriteString("\tif err != nil {\n")
		emitBindingFail(b, "\t\t", bind, fmt.Sprintf("fmt.Errorf(%q, err)", pkg+": "+bind.GoName+": %w"))
		b.WriteString("\t}\n")
	}
	if len(bind.Hidden) > 0 {
		b.WriteString("\thidden := []uintptr{")
		for i, h := range bind.Hidden {
			if i > 0 {
				b.WriteString(", ")
			}
			if h.Kind == HiddenWitness {
				fmt.Fprintf(b, "w%d", h.Index)
				continue
			}
			fmt.Fprintf(b, "m%d.R1", h.Index)
		}
		b.WriteString("}\n")
	}

	b.WriteString("\targs := make([]swiftcall.Arg, 0, " + strconv.Itoa(len(bind.Params)) + ")\n")
	if bind.GenericValue != "" {
		for i, name := range names {
			fmt.Fprintf(b, "\tif err := %s.check(lib); err != nil { ", name)
			emitBindingFail(b, "", bind, "err")
			b.WriteString("\t}\n")
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(uintptr(%s.value.Pointer())))\n", name)
			_ = i
		}
	} else {
		arg := emitArg
		if len(bind.Substitution) > 0 {
			// Every parameter of a substituted call travels as an address,
			// whatever the substituted type's own lowering would be.
			arg = emitSubstitutedArg
		}
		for i, s := range bind.ParamShapes {
			if bindingInOutCopied(bind, i) {
				// The word is the address of the storage laid out
				// above, not the value. Measured under controlled
				// variation: inoutInt(inout Int) dereferences x0 while
				// byValInt(Int) reads it, so a value here is a wild
				// pointer the callee writes through.
				//
				// A resilient struct inout does not come through here.
				// Its argument is the handle's own storage address,
				// which is what emitArg already emits for the value
				// case -- the same word, differing only in what the
				// callee is permitted to do to what it addresses.
				fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(uintptr(unsafe.Pointer(&%s))))\n", inOutVar(i))
				continue
			}
			arg(b, names[i], i, s)
		}
	}

	if bind.GenericResult {
		fmt.Fprintf(b, "\ttyp, err := lib.runtime.TypeFromPointer(m%d.R1)\n", bind.GenericValueMetadata)
		b.WriteString("\tif err != nil { return nil, err }\n")
		b.WriteString("\tout, err := swiftruntime.NewManagedValue(typ)\n\tif err != nil { return nil, err }\n")
		fmt.Fprintf(b, "\t_, err = %s.Execute(lib.%s, 0, uintptr(out.Pointer()), args, hidden...)\n", planVar(bind.GoName), symbolVar(bind.GoName))
		b.WriteString("\tif err != nil { out.Discard(); return nil, err }\n")
		b.WriteString("\tout.SetInitialized()\n")
		for _, name := range names {
			fmt.Fprintf(b, "\truntime.KeepAlive(%s)\n", name)
		}
		fmt.Fprintf(b, "\treturn &%s{lib: lib, gen: lib.gen, value: out}, nil\n", bind.GenericValue)
		b.WriteString("}\n\n")
		return
	}

	if bind.ResultShape.kind == shapeOpaque {
		// The value comes back through x8 into a buffer this frame
		// allocates from the underlying type's value witness table.
		emitOpaqueResult(b, pkg, bind, names)
		b.WriteString("}\n\n")
		return
	}
	if bind.ResultShape.kind == shapeExistential {
		// The container comes back through x8 into storage this frame
		// allocates and the caller owns. Nothing after this reads a
		// result register, and the wrapper carries the destroy.
		emitExistentialResult(b, pkg, bind, names)
		b.WriteString("}\n\n")
		return
	}
	if bind.ValueResult != "" {
		out := bind.ValueResultGo
		fmt.Fprintf(b, "\tmeta, err := %s.Execute(lib.%s, 0, 0, nil)\n", planVar("OwnedMetadata"+out), symbolVar("OwnedMetadata"+out))
		b.WriteString("\tif err != nil { return nil, err }\n")
		b.WriteString("\ttyp, err := lib.runtime.TypeFromPointer(meta.R1)\n\tif err != nil { return nil, err }\n")
		if bind.OptionalValue {
			b.WriteString("\toptType, err := lib.runtime.OptionalType(typ)\n\tif err != nil { return nil, err }\n")
			b.WriteString("\toptVal, err := swiftruntime.NewManagedValue(optType)\n\tif err != nil { return nil, err }\n")
			fmt.Fprintf(b, "\t_, err = %s.Execute(lib.%s, %s, uintptr(optVal.Pointer()), args)\n", planVar(bind.GoName), symbolVar(bind.GoName), selfExpr(bind))
			b.WriteString("\tif err != nil { optVal.Discard(); return nil, err }\n\toptVal.SetInitialized()\n")
			emitOptionalOwnedResultTail(b, out, "lib")
			b.WriteString("}\n\n")
			return
		}
		b.WriteString("\tvalue, err := swiftruntime.NewManagedValue(typ)\n\tif err != nil { return nil, err }\n")
		fmt.Fprintf(b, "\t_, err = %s.Execute(lib.%s, %s, uintptr(value.Pointer()), args)\n", planVar(bind.GoName), symbolVar(bind.GoName), selfExpr(bind))
		b.WriteString("\tif err != nil { value.Discard(); return nil, err }\n")
		b.WriteString("\tvalue.SetInitialized()\n")
		fmt.Fprintf(b, "\treturn &%s{lib: lib, gen: lib.gen, value: value}, nil\n", out)
		b.WriteString("}\n\n")
		return
	}
	if bind.Plan.IndirectResult {
		// The callee writes the value through x8 rather than returning it
		// in registers, so the result registers hold nothing to read.
		fmt.Fprintf(b, "\tvar buf [%d]uintptr\n", bind.ResultShape.words)
		b.WriteString("\tpinner.Pin(&buf)\n")
		assign := ":="
		if bindingHasCallErr(bind) {
			assign = "="
		}
		fmt.Fprintf(b, "\t_, err %s %s.Execute(lib.%s, %s, uintptr(unsafe.Pointer(&buf)), args)\n", assign, planVar(bind.GoName), symbolVar(bind.GoName), selfExpr(bind))
	} else {
		hidden := ""
		if len(bind.Hidden) > 0 {
			hidden = ", hidden..."
		}
		// A Void non-throwing binding reads no result register and no
		// error register, so naming the value would not compile.
		lhs := "result"
		if bind.Result == "" && !bind.Throws {
			lhs = "_"
		}
		assign := ":="
		if lhs == "_" && bindingHasCallErr(bind) {
			assign = "="
		}
		fmt.Fprintf(b, "\t%s, err %s %s.Execute(lib.%s, %s, 0, args%s)\n", lhs, assign, planVar(bind.GoName), symbolVar(bind.GoName), selfExpr(bind), hidden)
	}
	b.WriteString("\tif err != nil {\n")
	// swiftcall.Execute rejects a nil target and an out-of-range argument
	// count. Open already refused a nil target, and the count is a constant
	// the generator bounded, so reaching this is a bug in swiftgen rather
	// than a condition the caller can handle.
	fmt.Fprintf(b, "\t\tpanic(fmt.Sprintf(%q, err))\n", pkg+": "+bind.GoName+": %v")
	b.WriteString("\t}\n")

	// inout storage remains initialized even when Swift throws. A callee
	// can mutate the pointee and then throw; the caller observes both the
	// mutation and the error. Copy back after Execute confirms the call,
	// before Swift-error handling can return from this Go binding.
	for i, s := range bind.ParamShapes {
		if !bindingInOutCopied(bind, i) {
			continue
		}
		emitInOutWriteback(b, names[i], i, s)
	}

	// The error box is read and released before anything else can return.
	// It arrives at +1 and this frame owns it, so an earlier return that
	// left it unread would leak it on exactly the path that has one.
	emitThrowCheck(b, pkg, bind)
	// A closure whose handle was closed while Swift held it did not run.
	// The call still returned a value, and that value is not this
	// binding's answer.
	for i, s := range bind.ParamShapes {
		if s.kind != shapeClosure {
			continue
		}
		fmt.Fprintf(b, "\tif %s {\n", closureClosedVar(i))
		emitBindingFail(b, "\t\t", bind, fmt.Sprintf("fmt.Errorf(%q, swiftcall.ErrClosed)",
			pkg+": "+bind.GoName+": parameter "+strconv.Itoa(i)+": closure invoked after its handle was closed: %w"))
		b.WriteString("\t}\n")
	}

	for i, s := range bind.ParamShapes {
		if s.kind == shapeStruct && !s.frozen || s.kind == shapeExistential {
			// The wrapper owns the storage the callee read through; it
			// must outlive the call even if the caller drops it.
			fmt.Fprintf(b, "\truntime.KeepAlive(%s)\n", names[i])
		}
	}
	if bind.GenericValue != "" {
		for _, name := range names {
			fmt.Fprintf(b, "\truntime.KeepAlive(%s)\n", name)
		}
	}
	emitReturn(b, pkg, bind)
	b.WriteString("}\n\n")
}

// arrayVar names the swiftarray.Value built for parameter i.
func arrayVar(i int) string {
	return "a" + strconv.Itoa(i) + "arr"
}

// arrayBuilderVar names the package-level swiftarray.Builder for an element
// type. One Builder serves every binding that moves an Array of that element.
func arrayBuilderVar(s shape) string {
	return "arrayBuilder" + arrayElementName(s.elems[0])
}

// arrayElementName is the identifier fragment that distinguishes one Array
// element type from another in a generated name.
func arrayElementName(e shape) string {
	return exportName(e.goType)
}

// emitArrayBuild writes the construction of an Array argument: the buffer is
// allocated by the standard library's array-literal intrinsic, filled element
// by element at the stride the element's value witness table reports, and
// released when the binding returns.
//
// The release is unconditional. Measured: an Array parameter is +0 guaranteed,
// so the callee neither retains nor releases it and the storage stays this
// frame's to free.
func emitArrayBuild(b *bytes.Buffer, pkg string, bind Binding, name string, i int, s shape) {
	builder := "lib." + arrayBuilderVar(s)
	fmt.Fprintf(b, "\t%s, err := %s.Build(len(%s), func(p unsafe.Pointer) {\n", arrayVar(i), builder, name)
	fmt.Fprintf(b, "\t\tfor i, e := range %s {\n", name)
	fmt.Fprintf(b, "\t\t\tep := swiftarray.ElementPointer(p, i, %s.Stride())\n", builder)
	emitArrayElementStore(b, s.elems[0])
	b.WriteString("\t\t}\n\t})\n")
	b.WriteString("\tif err != nil {\n")
	emitBindingFail(b, "\t\t", bind, fmt.Sprintf("fmt.Errorf(%q, err)",
		pkg+": "+bind.GoName+": parameter "+strconv.Itoa(i)+": %w"))
	b.WriteString("\t}\n")
	fmt.Fprintf(b, "\tdefer func() { _ = %s.Release() }()\n", arrayVar(i))
}

// emitArrayElementStore writes one element into the buffer at ep.
func emitArrayElementStore(b *bytes.Buffer, e shape) {
	fmt.Fprintf(b, "\t\t\t*(*%s)(ep) = e\n", e.goType)
}

// closureVar names the loan lent for parameter i, closureGenVar the handle
// generation it was lent in, and closureClosedVar the flag set when it was
// invoked after that generation ended.
func closureVar(i int) string       { return "c" + strconv.Itoa(i) + "fn" }
func closureGenVar(i int) string    { return "c" + strconv.Itoa(i) + "gen" }
func closureClosedVar(i int) string { return "c" + strconv.Itoa(i) + "closed" }

// emitClosureLend writes the loan of a Go func to Swift for the duration of
// one call.
//
// The generation check inside the loan is not the one at the top of the
// binding. Swift calls back into Go, and Go may close the handle from inside
// the closure; the next invocation is then a closure running on a handle that
// no longer exists. It answers zero to Swift, which cannot be told about a Go
// error, and the binding turns that into ErrClosed on the way out.
func emitClosureLend(b *bytes.Buffer, pkg string, bind Binding, name string, i int) {
	fmt.Fprintf(b, "\tif %s == nil {\n", name)
	emitBindingFail(b, "\t\t", bind, fmt.Sprintf("fmt.Errorf(%q)",
		pkg+": "+bind.GoName+": parameter "+strconv.Itoa(i)+": nil closure"))
	b.WriteString("\t}\n")
	fmt.Fprintf(b, "\t%s := lib.gen\n", closureGenVar(i))
	fmt.Fprintf(b, "\t%s := false\n", closureClosedVar(i))
	fmt.Fprintf(b, "\t%s := swiftclosure.LendIntFunc(func(v int) int {\n", closureVar(i))
	fmt.Fprintf(b, "\t\tif lib.gen == 0 || lib.gen != %s {\n", closureGenVar(i))
	fmt.Fprintf(b, "\t\t\t%s = true\n\t\t\treturn 0\n\t\t}\n", closureClosedVar(i))
	fmt.Fprintf(b, "\t\treturn %s(v)\n\t})\n", name)
	fmt.Fprintf(b, "\tdefer %s.Return()\n", closureVar(i))
}

// bindingHasCallErr reports whether argument setup already declares err in the
// method body. A call with no result must assign that err: blank identifiers
// do not make := introduce a new variable.
func bindingHasCallErr(bind Binding) bool {
	for _, s := range bind.ParamShapes {
		switch s.kind {
		case shapeString, shapeDictionary, shapeSet, shapeArray:
			return true
		}
	}
	return len(bind.Metadata) != 0 || len(bind.Witnesses) != 0
}

// packageUsesClosure reports whether any binding lends a closure, and so
// needs the swiftclosure import.
func packageUsesClosure(res *Result) bool {
	for _, bind := range res.Bound {
		for _, s := range bind.ParamShapes {
			if s.kind == shapeClosure {
				return true
			}
		}
	}
	return false
}

// escapingShapes are the distinct escaping-callback shapes a package uses, in
// a stable order: one generated Callback type per Swift function type.
func escapingShapes(res *Result) []shape {
	var out []shape
	seen := make(map[string]bool)
	for _, bind := range res.Bound {
		for _, s := range bind.ParamShapes {
			if s.kind == shapeEscaping && !seen[s.goType] {
				seen[s.goType] = true
				out = append(out, s)
			}
		}
	}
	for _, receiver := range res.Receivers {
		for _, method := range receiver.Methods {
			for _, s := range method.ParamShapes {
				if s.kind == shapeEscaping && !seen[s.goType] {
					seen[s.goType] = true
					out = append(out, s)
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].goType < out[j].goType })
	return out
}

// packageUsesEscaping reports whether any binding takes an escaping callback.
func packageUsesEscaping(res *Result) bool { return len(escapingShapes(res)) > 0 }

// callbackTypeName is the generated type's name without the pointer, which is
// what a constructor and a doc comment spell.
func callbackTypeName(s shape) string { return strings.TrimPrefix(s.goType, "*") }

// emitCallbackTypes writes the generated escaping-callback types: one per
// Swift function type the package's bindings take.
//
// The type is a value with a lifetime, not a func, and that is the whole of
// the design. A nonescaping closure is lent for the duration of one call and
// the binding can return the loan itself; an escaping one is retained by the
// callee past that call, so somebody has to say when it ends. That somebody
// is the caller, through Close, or the handle, which revokes every callback
// it issued when it closes. Invoking a revoked callback runs no Go func: it
// answers Swift the shape's zero value and is reported by Err as
// [ErrCallbackRevoked].
func (g *Generator) emitCallbackTypes(b *bytes.Buffer, pkg string, res *Result) {
	shapes := escapingShapes(res)
	if len(shapes) == 0 && !packageUsesBlock(res) {
		return
	}
	if len(shapes) > 0 {
		b.WriteString("// ErrCallbackRevoked is what an escaping callback reports after it was\n")
		b.WriteString("// revoked: by its own Close, or by the Close of the handle that issued\n")
		b.WriteString("// it. A revoked callback is refused, not undefined -- an invocation that\n")
		b.WriteString("// arrives from Swift afterwards runs no Go func. A callback with a\n")
		b.WriteString("// result answers zero.\n")
		fmt.Fprintf(b, "var ErrCallbackRevoked = fmt.Errorf(%q, swiftclosure.ErrRevoked)\n\n",
			pkg+": callback invoked after it was revoked: %w")
	}

	// One interface for both tiers. An escaping Swift closure and an
	// Objective-C block are different objects with different runtimes
	// counting them, and the handle's rule is the same for either: a value
	// a callee may hold past the call it was given in ends when the handle
	// that issued it ends.
	b.WriteString("// A callback is one issued callback value, whatever its Swift type and\n")
	b.WriteString("// whichever runtime counts it. The handle keeps these so that Close\n")
	b.WriteString("// revokes what it issued.\n")
	b.WriteString("type callback interface{ Close() error }\n\n")

	for _, s := range shapes {
		name := callbackTypeName(s)
		escapingType := "*swiftclosure.Escaping"
		zero := "0"
		if s.callbackFunc == "func() string" {
			escapingType = "*swiftclosure.EscapingString"
			zero = `""`
		}
		if s.callbackFunc == "func(string)" {
			escapingType = "*swiftclosure.EscapingStringArg"
		}
		fmt.Fprintf(b, "// A %s is a Go %s lent to Swift as an escaping\n", name, s.callbackFunc)
		fmt.Fprintf(b, "// %s closure. It outlives the call that installs it, which is what\n", s.swift)
		b.WriteString("// escaping means, so it is a value with a lifetime rather than a func\n")
		b.WriteString("// argument: it belongs to the handle that created it, no other handle\n")
		b.WriteString("// may pass it, and it ends at Close.\n")
		b.WriteString("//\n")
		b.WriteString("// The zero value is not usable; call [Handle.New" + name + "].\n")
		fmt.Fprintf(b, "type %s struct {\n", name)
		fmt.Fprintf(b, "\tesc    %s\n\tlib    *Handle\n\tgen    uint64\n\tclosed bool\n}\n\n", escapingType)

		fmt.Fprintf(b, "// New%s lends fn to Swift as an escaping %s closure. The\n", name, s.swift)
		b.WriteString("// caller owns the result and owes it a Close; until then Swift may hold\n")
		b.WriteString("// the closure and invoke it long after the call that installed it\n")
		b.WriteString("// returned, including from a thread this program did not create.\n")
		fmt.Fprintf(b, "func (lib *Handle) New%s(fn %s) (*%s, error) {\n", name, s.callbackFunc, name)
		b.WriteString("\tif err := lib.check(); err != nil {\n\t\treturn nil, err\n\t}\n")
		b.WriteString("\tif fn == nil {\n")
		fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%q)\n", pkg+": New"+name+": nil func")
		b.WriteString("\t}\n")
		b.WriteString("\tgen := lib.gen\n")
		// The lent func checks the generation itself: Swift may invoke the
		// closure at any time, including after the handle closed.
		fmt.Fprintf(b, "\tesc, err := swiftclosure.%s(%s {\n", s.callbackLender(), s.callbackLiteral())
		if s.callbackFunc == "func(string)" {
			b.WriteString("\t\tif lib.gen == 0 || lib.gen != gen {\n\t\t\treturn\n\t\t}\n")
			fmt.Fprintf(b, "\t\tfn(%s)\n\t})\n", s.callbackForward())
		} else {
			fmt.Fprintf(b, "\t\tif lib.gen == 0 || lib.gen != gen {\n\t\t\treturn %s\n\t\t}\n", zero)
			fmt.Fprintf(b, "\t\treturn fn(%s)\n\t})\n", s.callbackForward())
		}
		b.WriteString("\tif err != nil {\n")
		fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%q, err)\n", pkg+": New"+name+": %w")
		b.WriteString("\t}\n")
		fmt.Fprintf(b, "\tc := &%s{esc: esc, lib: lib, gen: gen}\n", name)
		b.WriteString("\tlib.callbacks = append(lib.callbacks, c)\n\treturn c, nil\n}\n\n")

		b.WriteString("// Close revokes the callback and gives up this package's reference to\n")
		b.WriteString("// its context. Swift may still hold one, in which case the context\n")
		b.WriteString("// outlives Close; an invocation in that window is revoked, not a use\n")
		b.WriteString("// after free. Close is idempotent.\n")
		fmt.Fprintf(b, "func (c *%s) Close() error {\n", name)
		b.WriteString("\tif c == nil || c.closed {\n\t\treturn nil\n\t}\n")
		b.WriteString("\tc.closed = true\n\tc.esc.Close()\n\treturn nil\n}\n\n")

		b.WriteString("// Destroyed reports whether Swift has released the callback context.\n")
		b.WriteString("// A false result after Close means Swift still holds the context.\n")
		fmt.Fprintf(b, "func (c *%s) Destroyed() bool {\n", name)
		b.WriteString("\treturn c != nil && c.esc != nil && c.esc.Destroyed()\n}\n\n")

		b.WriteString("// Err reports the first failure this callback contained: a panic in the\n")
		b.WriteString("// lent func, or [ErrCallbackRevoked] from an invocation that arrived\n")
		b.WriteString("// after it was revoked. Swift is told nothing of either; a callback\n")
		b.WriteString("// with a result answers zero. This is where the caller finds out.\n")
		b.WriteString("//\n")
		b.WriteString("// The revoked report is one generation deep. A registry slot remembers\n")
		b.WriteString("// the callback most recently revoked on it, so a later revocation on\n")
		b.WriteString("// the same slot displaces this one: a late invocation through a\n")
		b.WriteString("// displaced callback is still refused; one with a result answers zero, and\n")
		b.WriteString("// swiftclosure.EscapingRevoked still counts it, but there is no owner\n")
		b.WriteString("// left to tell and Err stays nil. The refusal is unconditional; only\n")
		b.WriteString("// the report is not.\n")
		fmt.Fprintf(b, "func (c *%s) Err() error {\n", name)
		b.WriteString("\tif c == nil {\n\t\treturn nil\n\t}\n")
		b.WriteString("\terr := c.esc.Err()\n\tif err == nil {\n\t\treturn nil\n\t}\n")
		b.WriteString("\tif errors.Is(err, swiftclosure.ErrRevoked) {\n\t\treturn ErrCallbackRevoked\n\t}\n")
		fmt.Fprintf(b, "\treturn fmt.Errorf(%q, err)\n}\n\n", pkg+": callback: %w")

		b.WriteString("// use is the one rule, applied to a callback about to be passed to a\n")
		b.WriteString("// call: it must be this handle's, of this generation, and not closed.\n")
		fmt.Fprintf(b, "func (c *%s) use(lib *Handle) error {\n", name)
		b.WriteString("\tif c == nil || c.esc == nil {\n")
		fmt.Fprintf(b, "\t\treturn fmt.Errorf(%q, swiftcall.ErrClosed)\n", "nil callback: %w")
		b.WriteString("\t}\n")
		b.WriteString("\tif c.lib != lib {\n\t\treturn swiftcall.ErrForeignHandle\n\t}\n")
		b.WriteString("\tif c.closed || lib.gen == 0 || lib.gen != c.gen {\n\t\treturn ErrCallbackRevoked\n\t}\n")
		b.WriteString("\treturn nil\n}\n\n")
	}
}

// callbackLender is the swiftclosure constructor for this callback's Swift
// function type.
func (s shape) callbackLender() string {
	if s.callbackFunc == "func() string" {
		return "LendEscapingStringFunc"
	}
	if s.callbackFunc == "func(string)" {
		return "LendEscapingStringArgFunc"
	}
	if s.callbackFunc == "func(int) int" {
		return "LendEscapingIntArgFunc"
	}
	return "LendEscapingIntFunc"
}

// callbackLiteral is the func literal header the lent wrapper is written
// with, which unlike the type needs its parameter named.
func (s shape) callbackLiteral() string {
	if s.callbackFunc == "func() string" {
		return "func() string"
	}
	if s.callbackFunc == "func(string)" {
		return "func(v string)"
	}
	if s.callbackFunc == "func(int) int" {
		return "func(v int) int"
	}
	return "func() int"
}

// callbackForward is the argument list the lent wrapper forwards.
func (s shape) callbackForward() string {
	if s.callbackFunc == "func() string" {
		return ""
	}
	if s.callbackFunc == "func(string)" {
		return "v"
	}
	if s.callbackFunc == "func(int) int" {
		return "v"
	}
	return ""
}

// stringVar names the swiftstring.String built for parameter i.
func stringVar(i int) string {
	// Keep these names outside the short names used by generated differential
	// rows. A method can have more than one String argument and its generated
	// test may also declare an s0, so the conversion temporary needs its own
	// namespace.
	return "swiftString" + strconv.Itoa(i)
}

// hashedVar names the swifthashed.Value built for parameter i.
func hashedVar(i int) string {
	return "h" + strconv.Itoa(i)
}

// hashedElemConst is the swifthashed.ElemType constant for a key, element or
// value shape.
func hashedElemConst(s shape) string {
	switch s.kind {
	case shapeString:
		return "swifthashed.String"
	case shapeDouble:
		return "swifthashed.Double"
	default:
		return "swifthashed.Int"
	}
}

// emitHashedBuild writes the construction of a Dictionary or Set argument out
// of the Go map or slice the binding was handed.
//
// Ownership: measured, the callee neither retains nor releases the parameter,
// so the convention is +0 guaranteed and the value built here is this frame's
// to close. The close is deferred rather than written after the call, because
// the call can return early through the error path above it.
func emitHashedBuild(b *bytes.Buffer, pkg string, bind Binding, name string, pos int, s shape) {
	h := hashedVar(pos)
	if s.kind == shapeDictionary {
		fmt.Fprintf(b, "\tk%d := make([]any, 0, len(%s))\n", pos, name)
		fmt.Fprintf(b, "\tv%d := make([]any, 0, len(%s))\n", pos, name)
		// A Go map cannot hold a repeated key, so the trap
		// Dictionary.init(dictionaryLiteral:) takes on one is unreachable
		// from here: the map is the screen.
		fmt.Fprintf(b, "\tfor mk, mv := range %s {\n\t\tk%d = append(k%d, mk)\n\t\tv%d = append(v%d, mv)\n\t}\n", name, pos, pos, pos, pos)
		fmt.Fprintf(b, "\t%s, err := swifthashed.NewDictionary(%s, %s, k%d, v%d)\n",
			h, hashedElemConst(s.elems[0]), hashedElemConst(s.elems[1]), pos, pos)
	} else {
		fmt.Fprintf(b, "\te%d := make([]any, 0, len(%s))\n", pos, name)
		// Repeated elements are passed through: Swift drops one equal to
		// an element already present, and that is the behaviour a caller
		// handing over a slice is entitled to.
		fmt.Fprintf(b, "\tfor _, se := range %s {\n\t\te%d = append(e%d, se)\n\t}\n", name, pos, pos)
		fmt.Fprintf(b, "\t%s, err := swifthashed.NewSet(%s, e%d)\n", h, hashedElemConst(s.elems[0]), pos)
	}
	b.WriteString("\tif err != nil {\n")
	emitBindingFail(b, "\t\t", bind, fmt.Sprintf("fmt.Errorf(%q, err)",
		pkg+": "+bind.GoName+": parameter "+strconv.Itoa(pos)+": %w"))
	b.WriteString("\t}\n")
	fmt.Fprintf(b, "\tdefer func() { _ = %s.Close() }()\n", h)
}

// bindingPins reports whether the binding hands Swift the address of Go
// memory, which must be pinned across the call.
func bindingPins(bind Binding) bool {
	if bind.ValueResult != "" {
		return false
	}
	for _, io := range bind.InOut {
		if io {
			// The word Swift writes through must not move under it.
			// Measured on this exact call: with runtime.Pinner the
			// writeback lands in the caller's storage, and with
			// runtime.KeepAlive alone it is unsound.
			return true
		}
	}
	if bind.Plan.IndirectResult && bind.ResultShape.kind != shapeExistential &&
		bind.ResultShape.kind != shapeOpaque {
		return true
	}
	if substitutedBoxes(bind) {
		return true
	}
	for _, s := range bind.ParamShapes {
		if s.kind == shapeStruct && s.frozen && s.words > 4 {
			return true
		}
	}
	return false
}

// emitSubstitutedArg appends one argument value for a parameter whose type is a
// substituted type parameter. Such a value is passed indirectly whatever its
// size, so the argument is an address rather than the value's words.
//
// A resilient struct is already storage Swift initialized and its wrapper holds
// the address. Everything else this admits is one whole word, which is copied
// into a buffer the caller pins for the duration of the call.
func emitSubstitutedArg(b *bytes.Buffer, name string, pos int, s shape) {
	if s.kind == shapeStruct && !s.frozen {
		fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(uintptr(%s.value.Pointer())))\n", name)
		return
	}
	buf := substitutedVar(pos)
	fmt.Fprintf(b, "\t%s := [1]uintptr{uintptr(%s)}\n", buf, name)
	fmt.Fprintf(b, "\tpinner.Pin(&%s)\n", buf)
	fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(uintptr(unsafe.Pointer(&%s))))\n", buf)
}

// substitutedVar names the one-word buffer a substituted value at position pos
// is copied into.
func substitutedVar(pos int) string { return "g" + strconv.Itoa(pos) + "box" }

// substitutedBoxes reports whether a binding copies any substituted value into
// a buffer of its own, which is what makes it need a pinner and unsafe.
func substitutedBoxes(bind Binding) bool {
	if len(bind.Substitution) == 0 || bind.GenericValue != "" {
		return false
	}
	for _, s := range bind.ParamShapes {
		if s.kind != shapeStruct || s.frozen {
			return true
		}
	}
	return false
}

// emitArg appends one argument value for a parameter of the given shape. The
// position distinguishes the buffers of two wide struct arguments.
func emitArg(b *bytes.Buffer, name string, pos int, s shape) {
	if s.kind == shapeExistential {
		emitExistentialArg(b, name)
		return
	}
	switch s.kind {
	case shapeScalar:
		if s.goType == "bool" {
			// Swift returns a Bool in the low byte of a word; the same
			// convention applies to a Bool argument.
			fmt.Fprintf(b, "\tif %s {\n\t\targs = append(args, swiftcall.Int(1))\n\t} else {\n\t\targs = append(args, swiftcall.Int(0))\n\t}\n", name)
		} else {
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(uintptr(%s)))\n", name)
		}
	case shapeDouble:
		fmt.Fprintf(b, "\targs = append(args, swiftcall.Float(math.Float64bits(%s)))\n", name)
	case shapeFloat:
		fmt.Fprintf(b, "\targs = append(args, swiftcall.Float(uint64(math.Float32bits(%s))))\n", name)
	case shapeSubword:
		// The value travels in the low Width bits of its register or its
		// packed stack bytes; Swift sign-extends on read.
		fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(uintptr(%s)))\n", name)
	case shapeVector:
		// Lanes 0 and 1 in the low half, 2 and 3 in the high half, each
		// lane in its own 32 bits.
		fmt.Fprintf(b, "\targs = append(args, swiftcall.Vector(%s, %s))\n",
			vectorHalf(name, 0), vectorHalf(name, 2))
	case shapeEnum:
		// The tag is the case's declaration index, which is the Go
		// constant's own value.
		fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(uintptr(%s)))\n", name)
	case shapeOptional:
		if s.spare {
			// One word: .none is the spare value the payload cannot
			// take, .some is the payload's own encoding.
			fmt.Fprintf(b, "\tw%d := uintptr(%d)\n", pos, s.noneTag)
			fmt.Fprintf(b, "\tif %s.Some {\n\t\tw%d = %s\n\t}\n", name, pos, optionalPayloadWord(s.elems[0], name+".Value"))
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(w%d))\n", pos)
			return
		}
		if s.tagByte > 0 {
			// One word: the payload's bits in the low bytes and the
			// tag in byte tagByte, 0 for .some and 1 for .none.
			fmt.Fprintf(b, "\tw%d := uintptr(%d) << %d\n", pos, s.noneTag, 8*s.tagByte)
			fmt.Fprintf(b, "\tif %s.Some {\n\t\tw%d = %s\n\t}\n", name, pos, optionalPayloadWord(s.elems[0], name+".Value"))
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(w%d))\n", pos)
			return
		}
		// Two words: the payload, then a tag word that is 0 for .some
		// and 1 for .none.
		fmt.Fprintf(b, "\tpay%d, tag%d := uintptr(0), uintptr(%d)\n", pos, pos, s.noneTag)
		fmt.Fprintf(b, "\tif %s.Some {\n\t\tpay%d, tag%d = %s, 0\n\t}\n", name, pos, pos, optionalPayloadWord(s.elems[0], name+".Value"))
		fmt.Fprintf(b, "\targs = append(args, swiftcall.Arg{Lo: pay%d, Hi: tag%d, Kind: swiftcall.KindInt})\n", pos, pos)
	case shapeArray:
		// One integer word: the buffer. It was built above; here it
		// only takes its register.
		fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(%s.Word()))\n", arrayVar(pos))
	case shapeClosure:
		// Two consecutive integer words, the invocation function first
		// and the context second. The loan was taken above; here it
		// only takes its registers.
		fmt.Fprintf(b, "\targs = append(args, swiftcall.Arg{Lo: %s.Function(), Hi: %s.Context(), Kind: swiftcall.KindInt})\n",
			closureVar(pos), closureVar(pos))
	case shapeEscaping:
		// The same two words a nonescaping closure travels in, the
		// invocation function first and the context second. What
		// differs is what the context is: a reference-counted object
		// the callee may retain past this call, which is why it comes
		// from a value with a lifetime rather than from a loan.
		fmt.Fprintf(b, "\targs = append(args, swiftcall.Arg{Lo: %s.esc.Function(), Hi: %s.esc.Context(), Kind: swiftcall.KindInt})\n",
			name, name)
	case shapeBlock:
		// ONE integer word, the block object. A block carries its
		// context inside itself, at offset 32, where its own invoke
		// slot reads it -- so unlike a thick Swift closure there is no
		// second word, and passing one would displace the next
		// argument.
		fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(%s.blk.Pointer()))\n", name)
	case shapeObjCDelegate:
		// ONE integer word, the object reference. An @objc protocol
		// existential carries no witness table -- the protocol emits no
		// descriptor -- so there is no second word and nothing to
		// resolve; what Swift receives is the object and nothing else.
		// The address was taken when the delegate was realized and is
		// zeroed by Close, and use(lib) above has already refused a
		// closed one, so there is nothing left here that can fail.
		fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(%s.obj))\n", name)
	case shapeString:
		// Two consecutive integer words, the count-and-flags word first.
		// The value was built above; here it only takes its registers.
		fmt.Fprintf(b, "\targs = append(args, swiftcall.Arg{Lo: uintptr(%s.CountAndFlags), Hi: %s.Object, Kind: swiftcall.KindInt})\n", stringVar(pos), stringVar(pos))
	case shapeDictionary, shapeSet:
		// One integer word. The value was built above; here it only takes
		// its register.
		fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(%s.Word()))\n", hashedVar(pos))
	case shapeStruct:
		if !s.frozen {
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(uintptr(%s.value.Pointer())))\n", name)
			return
		}
		if s.words > 4 {
			// A frozen value wider than four words is passed by pointer to
			// a copy the caller lays out.
			buf := fmt.Sprintf("abuf%d", pos)
			fmt.Fprintf(b, "\tvar %s [%d]uintptr\n", buf, s.words)
			for w := 0; w < s.words; w++ {
				fmt.Fprintf(b, "\t%s[%d] = %s\n", buf, w, structWord(s, name, w))
			}
			fmt.Fprintf(b, "\tpinner.Pin(&%s)\n", buf)
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(uintptr(unsafe.Pointer(&%s))))\n", buf)
			return
		}
		switch s.words {
		case 1:
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(%s))\n", structWord(s, name, 0))
		case 2:
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Arg{Lo: %s, Hi: %s, Kind: swiftcall.KindInt})\n", structWord(s, name, 0), structWord(s, name, 1))
		case 3:
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Arg{Lo: %s, Hi: %s, W3: %s, Kind: swiftcall.KindInt})\n", structWord(s, name, 0), structWord(s, name, 1), structWord(s, name, 2))
		case 4:
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Arg{Lo: %s, Hi: %s, W3: %s, W4: %s, Kind: swiftcall.KindInt})\n", structWord(s, name, 0), structWord(s, name, 1), structWord(s, name, 2), structWord(s, name, 3))
		}
	}
}

// optionalPayloadWord is the expression for the payload word of a .some,
// given the Go expression that holds the payload value.
func optionalPayloadWord(p shape, value string) string {
	switch {
	case p.kind == shapeScalar && p.goType == "bool":
		return "boolWord(" + value + ")"
	case p.kind == shapeStruct:
		return fmt.Sprintf("uintptr(%s.%s)", value, exportName(p.fields[0].name))
	case p.kind == shapeDouble:
		// The payload word is the Double's bits, not a d register.
		return "uintptr(math.Float64bits(" + value + "))"
	case p.kind == shapeFloat:
		// The low four bytes of the packed word.
		return "uintptr(math.Float32bits(" + value + "))"
	default:
		return "uintptr(" + value + ")"
	}
}

// vectorHalf is the expression for one 64-bit half of a four-lane float
// vector, holding lanes lane and lane+1.
func vectorHalf(name string, lane int) string {
	return fmt.Sprintf("uint64(math.Float32bits(%s[%d]))|uint64(math.Float32bits(%s[%d]))<<32", name, lane, name, lane+1)
}

// vectorLaneRead reads one lane of a vector result out of result register reg.
func vectorLaneRead(reg, lane int) string {
	if lane%2 == 0 {
		return fmt.Sprintf("math.Float32frombits(uint32(result.F[%d][%d]))", reg, lane/2)
	}
	return fmt.Sprintf("math.Float32frombits(uint32(uint64(result.F[%d][%d]) >> 32))", reg, lane/2)
}

// emitReturn emits the return statement for a binding. A fallible binding
// returns the value and a nil error.
func emitReturn(b *bytes.Buffer, pkg string, bind Binding) {
	if bind.Result == "" {
		// Void. What this binding answers is the error: whether the
		// call threw, and what the callee wrote back through an inout
		// address. Both have already been written above.
		b.WriteString("\treturn nil\n")
		return
	}
	if bind.ResultShape.kind == shapeString {
		emitStringReturn(b, pkg, bind)
		return
	}
	if bind.ResultShape.kind == shapeArray {
		emitArrayReturn(b, pkg, bind)
		return
	}
	if bind.ResultShape.kind == shapeClassRef {
		// The reference arrived at +1 and the wrapper takes it. There
		// is nothing to copy out and nothing to release here: this
		// frame hands the one reference it was given to a value whose
		// Close releases it.
		fmt.Fprintf(b, "\treturn &%s{lib: lib, gen: lib.gen, object: result.R1}, nil\n", ownedClassName(bind.ResultShape))
		return
	}
	fmt.Fprintf(b, "\treturn %s, nil\n", resultExpr(bind))
}

// emitStringReturn reads a String result. Unlike every other shape this is
// not one expression: the bytes have to be copied out of Swift's storage and
// the storage then released, and both steps can report an error.
func emitStringReturn(b *bytes.Buffer, pkg string, bind Binding) {
	b.WriteString("\tret := swiftstring.String{CountAndFlags: uint64(result.R1), Object: result.R2}\n")
	b.WriteString("\ttext, err := ret.GoString()\n")
	b.WriteString("\tif err != nil {\n")
	fmt.Fprintf(b, "\t\treturn \"\", fmt.Errorf(%q, err)\n", pkg+": "+bind.GoName+": result: %w")
	b.WriteString("\t}\n")
	// Measured: the callee retains the object word before returning, so the
	// result arrives at +1 and this frame owes exactly one release. GoString
	// copied the text into Go memory, so the copy outlives the release.
	b.WriteString("\tif err := ret.Release(); err != nil {\n")
	fmt.Fprintf(b, "\t\treturn \"\", fmt.Errorf(%q, err)\n", pkg+": "+bind.GoName+": release result: %w")
	b.WriteString("\t}\n")
	b.WriteString("\treturn text, nil\n")
}

// emitArrayReturn reads an Array result. Like a String it is not one
// expression: the elements are copied out of Swift's buffer and the buffer is
// then released, and both steps can report an error.
func emitArrayReturn(b *bytes.Buffer, pkg string, bind Binding) {
	s := bind.ResultShape
	fmt.Fprintf(b, "\tret := lib.%s.Wrap(result.R1)\n", arrayBuilderVar(s))
	fmt.Fprintf(b, "\tout, err := %s(ret)\n", arrayReaderName(s))
	b.WriteString("\tif err != nil {\n")
	fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%q, err)\n", pkg+": "+bind.GoName+": result: %w")
	b.WriteString("\t}\n")
	// Measured: the callee retains the buffer before returning, so the
	// result arrives at +1 and this frame owes exactly one release. The
	// elements were copied into Go memory above, so the copy outlives it.
	b.WriteString("\tif err := ret.Release(); err != nil {\n")
	fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%q, err)\n", pkg+": "+bind.GoName+": release result: %w")
	b.WriteString("\t}\n")
	b.WriteString("\treturn out, nil\n")
}

// arrayReaderName names the generated function that copies an Array of one
// element type into a Go slice.
func arrayReaderName(s shape) string {
	return "arrayRead" + arrayElementName(s.elems[0])
}

// emitArrayHelpers writes the package-level Builder for every Array element
// type a binding moves, the reader for every one a binding returns, and the
// renderer the differential compares a returned Array with.
func (g *Generator) emitArrayHelpers(b *bytes.Buffer, res *Result) {
	seen := make(map[string]bool)
	for _, s := range arrayResultShapes(res) {
		if seen[s.goType] {
			continue
		}
		seen[s.goType] = true
		emitArrayReader(b, s)
		emitArrayRender(b, s)
	}
}

// emitArrayReader writes the copy out of Swift's buffer into Go memory. The
// count comes from the buffer header, which is where Swift keeps it; nothing
// here tracks a length alongside the word.
func emitArrayReader(b *bytes.Buffer, s shape) {
	e := s.elems[0]
	fmt.Fprintf(b, "// %s copies the elements of a Swift %s into Go memory. The\n", arrayReaderName(s), s.swift)
	b.WriteString("// copy is independent of the Swift value and stays valid after its release.\n")
	fmt.Fprintf(b, "func %s(v swiftarray.Value) (%s, error) {\n", arrayReaderName(s), s.goType)
	b.WriteString("\tn, err := v.Count()\n\tif err != nil {\n\t\treturn nil, err\n\t}\n")
	fmt.Fprintf(b, "\tout := make(%s, n)\n", s.goType)
	b.WriteString("\tfor i := range out {\n")
	b.WriteString("\t\tp, err := v.Element(i)\n\t\tif err != nil {\n\t\t\treturn nil, err\n\t\t}\n")
	if e.kind == shapeString {
		// The element is borrowed at +0 and not consumed: GoString
		// COPIES the bytes into Go memory and releases nothing, so the
		// copy outlives the buffer's release and the buffer still owns
		// every element until its destroy witness runs.
		b.WriteString("\t\tsv := *(*swiftstring.String)(p)\n")
		b.WriteString("\t\tout[i], err = sv.GoString()\n\t\tif err != nil {\n\t\t\treturn nil, err\n\t\t}\n")
	} else {
		fmt.Fprintf(b, "\t\tout[i] = *(*%s)(p)\n", e.goType)
	}
	b.WriteString("\t}\n\treturn out, nil\n}\n\n")
}

// emitArrayRender writes the renderer that reproduces Swift's print of an
// Array: the elements in order, comma-separated, in square brackets.
func emitArrayRender(b *bytes.Buffer, s shape) {
	fmt.Fprintf(b, "// %s renders a %s the way Swift's print does.\n", arrayRenderName(s), s.swift)
	fmt.Fprintf(b, "func %s(v %s) string {\n", arrayRenderName(s), s.goType)
	b.WriteString("\tout := \"[\"\n\tfor i, e := range v {\n")
	b.WriteString("\t\tif i > 0 {\n\t\t\tout += \", \"\n\t\t}\n")
	fmt.Fprintf(b, "\t\tout += %s\n", arrayElementRender(s.elems[0]))
	b.WriteString("\t}\n\treturn out + \"]\"\n}\n\n")
}

// arrayRenderName names the generated renderer for an Array of one element
// type.
func arrayRenderName(s shape) string {
	return "swiftArray" + arrayElementName(s.elems[0])
}

// arrayElementRender is the expression that renders one element the way Swift
// prints it inside a collection. Swift qualifies a nominal with its module
// there, where it prints the same value bare at the top level.
func arrayElementRender(e shape) string {
	switch e.kind {
	case shapeDouble:
		return "swiftFloat(e)"
	case shapeFloat:
		return "swiftFloat32(e)"
	case shapeString:
		// Swift quotes and escapes a String inside a collection where
		// it prints the same value bare at the top level. See
		// swiftStringQuoted.
		return "swiftStringQuoted(e)"
	default:
		return "fmt.Sprint(e)"
	}
}

// arrayResultShapes lists the Array shapes a package reads back: what a
// binding returns and what a receiver property answers.
func arrayResultShapes(res *Result) []shape {
	var out []shape
	for _, bind := range res.Bound {
		if bind.ResultShape.kind == shapeArray {
			out = append(out, bind.ResultShape)
		}
	}
	return append(out, receiverArrayShapes(res)...)
}

// receiverArrayShapes lists the Array shapes receiver properties answer. Their
// shape is carried on the binding because this walk has no Generator to ask.
func receiverArrayShapes(res *Result) []shape {
	var out []shape
	for _, receiver := range res.Receivers {
		for _, property := range receiver.Properties {
			if property.arrayShape.kind == shapeArray {
				out = append(out, property.arrayShape)
			}
		}
	}
	return out
}

// arrayBuilderShapes lists one Array shape per distinct element type the
// package moves, in a stable order, so that each element type gets exactly one
// Builder.
func arrayBuilderShapes(res *Result) []shape {
	seen := make(map[string]bool)
	var out []shape
	for _, s := range arrayShapes(res) {
		name := arrayBuilderVar(s)
		if seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, s)
	}
	return out
}

// packageUsesFloat32Render reports whether the package renders a Float at
// Float's own precision rather than Double's: inside an Array, or as the
// answer of a receiver property or method the verify helpers render.
func packageUsesFloat32Render(res *Result) bool {
	for _, bind := range res.Bound {
		if optionalPayloadKind(bind.ResultShape) == shapeFloat {
			return true
		}
		for _, s := range bind.ParamShapes {
			if optionalPayloadKind(s) == shapeFloat {
				return true
			}
		}
	}
	for _, receiver := range res.Receivers {
		for _, property := range receiver.Properties {
			if property.Type == "float32" || property.Type == "OptionalFloat32" {
				return true
			}
		}
		for _, method := range receiver.Methods {
			if method.Result == "float32" {
				return true
			}
		}
	}
	for _, s := range arrayResultShapes(res) {
		if s.elems[0].kind == shapeFloat {
			return true
		}
	}
	return false
}

// arrayShapes lists every Array shape the package moves, in either direction:
// a binding's arguments and results, and a receiver property's result.
func arrayShapes(res *Result) []shape {
	return append(append(bindingArrayShapes(res), receiverArrayShapes(res)...), receiverStringArrayInputs(res)...)
}

// bindingArrayShapes lists every Array shape a top-level binding moves. It is
// separate from [arrayShapes] because it is what decides the unsafe import: a
// binding BUILDS an Array argument, which names unsafe.Pointer in the fill
// func, where reading one back does not.
func bindingArrayShapes(res *Result) []shape {
	var out []shape
	for _, bind := range res.Bound {
		for _, s := range bind.ParamShapes {
			if s.kind == shapeArray {
				out = append(out, s)
			}
		}
		if bind.ResultShape.kind == shapeArray {
			out = append(out, bind.ResultShape)
		}
	}
	return out
}

// bindingArrayParamShapes lists the Array shapes bindings take as arguments.
// Only that direction needs an address: an Array passed in travels as the
// address of a buffer this package builds, while a returned one arrives in a
// register and is read through the array reader, which takes no address of
// its own.
func bindingArrayParamShapes(res *Result) []shape {
	out := receiverStringArrayInputs(res)
	for _, bind := range res.Bound {
		for _, s := range bind.ParamShapes {
			if s.kind == shapeArray {
				out = append(out, s)
			}
		}
	}
	return out
}

// packageUsesStringArrayRender reports whether the package reads back an Array
// of String, and so needs the renderer that quotes and escapes an element the
// way Swift prints one inside a collection.
func packageUsesStringArrayRender(res *Result) bool {
	for _, s := range arrayResultShapes(res) {
		if s.elems[0].kind == shapeString {
			return true
		}
	}
	return false
}

// packageUsesArray reports whether any binding moves an Array, and so needs the
// swiftarray import and its Builders.
func packageUsesArray(res *Result) bool {
	return packageUsesTemplateVariables(res) || packageUsesQueryItems(res) || len(arrayShapes(res)) > 0
}

// bindingUsesArray reports whether an Array travels in either direction.
func bindingUsesArray(bind Binding) bool {
	if bind.ResultShape.kind == shapeArray {
		return true
	}
	for _, s := range bind.ParamShapes {
		if s.kind == shapeArray {
			return true
		}
	}
	return false
}

// resultExpr is the expression that reads the call's result.
func resultExpr(bind Binding) string {
	s := bind.ResultShape
	switch s.kind {
	case shapeScalar:
		if s.goType == "bool" {
			// Swift returns a Bool in the low byte of x0. The upper bits are
			// not specified, so comparing the whole word to 1 would be
			// reading a register the callee did not write.
			return "result.R1&1 != 0"
		}
		return fmt.Sprintf("%s(result.R1)", s.goType)
	case shapeDouble:
		return "math.Float64frombits(uint64(result.F[0][0]))"
	case shapeFloat:
		return "math.Float32frombits(uint32(result.F[0][0]))"
	case shapeSubword:
		return fmt.Sprintf("%s(result.R1)", s.goType)
	case shapeVector:
		var lanes []string
		for lane := 0; lane < 4; lane++ {
			lanes = append(lanes, vectorLaneRead(0, lane))
		}
		return s.goType + "{" + strings.Join(lanes, ", ") + "}"
	case shapeEnum:
		// The tag is the case index in the low byte of x0. The generated
		// Go type is a uint8, so the conversion keeps exactly the byte
		// the callee wrote and a mask would be the same expression
		// twice.
		return fmt.Sprintf("%s(result.R1)", s.goType)
	case shapeOptional:
		if s.spare {
			return fmt.Sprintf("%sFromSpare(result.R1)", s.goType)
		}
		if s.tagByte > 0 {
			return fmt.Sprintf("%sFromWord(result.R1)", s.goType)
		}
		return fmt.Sprintf("%sFromTag(result.R1, result.R2)", s.goType)
	case shapeTuple:
		var fields []string
		for i, e := range s.elems {
			fields = append(fields, fmt.Sprintf("%s: %s", tupleFieldName(i), tupleWordRead(i, e)))
		}
		return s.goType + "{" + strings.Join(fields, ", ") + "}"
	case shapeStruct:
		var fields []string
		if s.frozen && s.words <= 4 {
			for w, f := range s.fields {
				if f.goType == "float64" {
					fields = append(fields, fmt.Sprintf("%s: math.Float64frombits(uint64(result.F[%d][0]))", exportName(f.name), w))
				} else {
					fields = append(fields, fmt.Sprintf("%s: %s(result.R%d)", exportName(f.name), f.goType, w+1))
				}
			}
		} else {
			// The value was written through x8 into buf, one word per
			// field.
			for w, f := range s.fields {
				fields = append(fields, fmt.Sprintf("%s: int(buf[%d])", exportName(f.name), w))
			}
		}
		return s.goType + "{" + strings.Join(fields, ", ") + "}"
	}
	return ""
}

// tupleFieldName names the generated struct field for tuple element i.
func tupleFieldName(i int) string {
	return string(rune('A' + i))
}

// tupleWordRead reads element i of a tuple result from the Result.
func tupleWordRead(i int, e shape) string {
	switch e.kind {
	case shapeDouble:
		return fmt.Sprintf("math.Float64frombits(uint64(result.F[%d][0]))", i)
	case shapeFloat:
		return fmt.Sprintf("math.Float32frombits(uint32(result.F[%d][0]))", i)
	default:
		return fmt.Sprintf("int(result.R%d)", i+1)
	}
}

// emitValueTypes emits the Go value types the package's bindings pack and
// unpack, each with a String method that reproduces Swift's print output so
// the differential can compare a Go value against a Swift one.
func (g *Generator) emitValueTypes(b *bytes.Buffer, res *Result) {
	seen := make(map[string]bool)
	for _, bind := range res.Bound {
		for _, s := range bind.ParamShapes {
			g.emitValueType(b, s, seen)
		}
		g.emitValueType(b, bind.ResultShape, seen)
	}
	// A receiver property whose getter answers an optional names the same
	// generated type a top-level binding would, and needs it declared
	// whether or not any top-level binding moves one.
	for _, r := range res.Receivers {
		// An initializer or method parameter names the same generated
		// type (an Int? parameter is an OptionalInt) and needs it
		// declared on the same terms.
		for _, t := range receiverParamTypes(r) {
			if t == "OptionalString" && !seen[t] {
				seen[t] = true
				emitOptionalStringType(b)
			}
			if s, ok := propertyValueShape(g, t, ""); ok {
				g.emitValueType(b, s, seen)
			}
		}
		for _, m := range r.Methods {
			if m.Result == "OptionalString" && !seen[m.Result] {
				seen[m.Result] = true
				emitOptionalStringType(b)
			}
		}
		for _, p := range r.Properties {
			if s, ok := propertyValueShape(g, p.Type, p.SwiftType); ok {
				g.emitValueType(b, s, seen)
			}
			if p.Type == "OptionalString" && !seen[p.Type] {
				seen[p.Type] = true
				emitOptionalStringType(b)
			}
		}
	}
}

// emitOptionalStringType declares OptionalString, the lowering of a
// Swift.String? getter. It has no shape of its own: a String is not a value
// the shape path describes, and the decoder lives in receiverResultExpr.
func emitOptionalStringType(b *bytes.Buffer) {
	b.WriteString("// OptionalString is Swift.String?.\n")
	b.WriteString("type OptionalString struct {\n\tValue string\n\tSome  bool\n}\n\n")
	b.WriteString("func (v OptionalString) String() string {\n\tif !v.Some {\n\t\treturn \"nil\"\n\t}\n\treturn \"Optional(\" + fmt.Sprintf(\"%q\", v.Value) + \")\"\n}\n\n")
}

// propertyValueShape is the shape behind a property lowering that names a
// generated value type, so its declaration and decoder can be emitted from
// the one measured description the shape path already has.
//
// goType is the Go lowering and swiftType the interface's own spelling of the
// same type. Callers that hold only the lowering pass "" for the spelling.
// The optionals are named by their lowering alone, but a frozen no-payload
// enum and its optional are named after the declaration, so the Go name does
// not say which shape it is and the spelling has to answer. A receiver
// parameter has no recorded spelling, and therefore never reaches the enum
// case -- which costs nothing today, because a Go parameter type is only ever
// one of the names below.
func propertyValueShape(g *Generator, goType, swiftType string) (shape, bool) {
	switch goType {
	case "OptionalInt":
		s, reason := g.shapeOf("Swift.Int?")
		return s, reason == ""
	case "OptionalInt64":
		s, reason := g.shapeOf("Swift.Int64?")
		return s, reason == ""
	case "OptionalUint64":
		s, reason := g.shapeOf("Swift.UInt64?")
		return s, reason == ""
	case "OptionalBool":
		s, reason := g.shapeOf("Swift.Bool?")
		return s, reason == ""
	case "OptionalFloat64":
		s, reason := g.shapeOf("Swift.Double?")
		return s, reason == ""
	case "OptionalFloat32":
		s, reason := g.shapeOf("Swift.Float?")
		return s, reason == ""
	}
	if swiftType == "" {
		return shape{}, false
	}
	// A frozen no-payload enum or its optional is named after the
	// declaration, so the Go name alone does not say which shape it is;
	// the Swift spelling does.
	return g.propertyEnumShape(swiftType)
}

// enumPropertyResultExpr renders the tail of a getter whose result is a
// frozen no-payload enum or its spare-bit optional: one word in x0 whose low
// byte is the case index, decoded the way the shape path decodes the same
// word for a top-level result. The bare enum masks the byte itself; the
// optional goes through the FromSpare reader emitOptionalValueType declares,
// which also holds the .none byte.
func enumPropertyResultExpr(s shape) string {
	if s.kind == shapeOptional {
		return fmt.Sprintf("\treturn %sFromSpare(result.R1), nil\n}\n\n", s.goType)
	}
	return fmt.Sprintf("\treturn %s(result.R1 & 0xff), nil\n}\n\n", s.goType)
}

// arrayPropertyResultExpr renders the tail of a receiver property whose getter
// answers an Array: the buffer word is wrapped, its elements are copied into Go
// memory, and the buffer is then released.
//
// The order is the contract. The buffer arrives at +1 -- the caller owes one
// release, which is what a Swift caller does with `bl
// _swift_bridgeObjectRelease` after reading the count -- and its destroy
// witness releases every element, so the elements have to be copied first. The
// release is not deferred: an error from it is the method's error.
func arrayPropertyResultExpr(s shape) string {
	return fmt.Sprintf("\tret := v.lib.%s.Wrap(result.R1)\n", arrayBuilderVar(s)) +
		fmt.Sprintf("\tout, err := %s(ret)\n", arrayReaderName(s)) +
		"\tif err != nil { return nil, err }\n" +
		"\tif err := ret.Release(); err != nil { return nil, err }\n" +
		"\treturn out, nil\n}\n\n"
}

// enumPropertyZero is the Go zero literal an early error return names for an
// enum-typed getter.
func enumPropertyZero(s shape) string {
	if s.kind == shapeOptional {
		return s.goType + "{}"
	}
	return "0"
}

func (g *Generator) emitValueType(b *bytes.Buffer, s shape, seen map[string]bool) {
	switch {
	case s.kind == shapeTuple:
		if seen[s.goType] {
			return
		}
		seen[s.goType] = true
		var fields []string
		for i, e := range s.elems {
			fields = append(fields, fmt.Sprintf("\t%s %s", tupleFieldName(i), e.goType))
		}
		fmt.Fprintf(b, "type %s struct {\n%s\n}\n", s.goType, strings.Join(fields, "\n"))
		var parts []string
		for i, e := range s.elems {
			switch e.kind {
			case shapeDouble, shapeFloat:
				parts = append(parts, fmt.Sprintf("swiftFloat(float64(t.%s))", tupleFieldName(i)))
			default:
				parts = append(parts, fmt.Sprintf("fmt.Sprint(t.%s)", tupleFieldName(i)))
			}
		}
		fmt.Fprintf(b, "func (t %s) String() string { return \"(\" + %s + \")\" }\n\n", s.goType, strings.Join(parts, " + \", \" + "))
	case s.kind == shapeEnum:
		if seen[s.goType] {
			return
		}
		seen[s.goType] = true
		emitEnumValueType(b, s)
	case s.kind == shapeOptional:
		g.emitValueType(b, s.elems[0], seen)
		if seen[s.goType] {
			return
		}
		seen[s.goType] = true
		g.emitOptionalValueType(b, s)
	case s.kind == shapeStruct && s.frozen:
		// A frozen struct's value is built by the caller, so it needs a Go
		// type. A resilient one is only ever a receiver wrapper, which the
		// receiver machinery already emitted.
		if seen[s.structName] {
			return
		}
		seen[s.structName] = true
		emitStructValueType(b, s.structName, s)
	}
}

// emitEnumValueType emits the Go type for a no-payload enum: a byte-wide tag
// with one constant per case in declaration order, and a String method that
// reproduces what Swift prints for the case.
func emitEnumValueType(b *bytes.Buffer, s shape) {
	fmt.Fprintf(b, "// %s is %s. The value is the case's declaration index, which is the\n", s.goType, s.swift)
	b.WriteString("// tag Swift passes, not the case's raw value.\n")
	fmt.Fprintf(b, "type %s uint8\n\nconst (\n", s.goType)
	for i, c := range s.enumCases {
		if i == 0 {
			fmt.Fprintf(b, "\t%s%s %s = iota\n", s.goType, exportName(c), s.goType)
			continue
		}
		fmt.Fprintf(b, "\t%s%s\n", s.goType, exportName(c))
	}
	b.WriteString(")\n\n")
	fmt.Fprintf(b, "func (e %s) String() string {\n\tswitch e {\n", s.goType)
	for i, c := range s.enumCases {
		fmt.Fprintf(b, "\tcase %d:\n\t\treturn %q\n", i, c)
	}
	fmt.Fprintf(b, "\t}\n\treturn fmt.Sprintf(%q, uint8(e))\n}\n\n", s.goType+"(tag %d)")
}

// emitOptionalValueType emits the Go type for an optional, its decoder, and a
// String method that reproduces what Swift prints for the value. Swift spells
// a wrapped nominal with its module, so the rendering qualifies an enum or
// struct payload and leaves a standard-library scalar bare.
func (g *Generator) emitOptionalValueType(b *bytes.Buffer, s shape) {
	p := s.elems[0]
	fmt.Fprintf(b, "// %s is %s.\n", s.goType, s.swift)
	fmt.Fprintf(b, "type %s struct {\n\tValue %s\n\tSome  bool\n}\n\n", s.goType, p.goType)

	inner := "fmt.Sprint(v.Value)"
	switch p.kind {
	case shapeDouble:
		// Swift prints Optional(3.0) where fmt.Sprint prints 3.
		inner = "swiftFloat(v.Value)"
	case shapeFloat:
		inner = "swiftFloat32(v.Value)"
	case shapeEnum:
		inner = fmt.Sprintf("%q + fmt.Sprint(v.Value)", g.Module+"."+p.enumName+".")
	case shapeStruct:
		inner = fmt.Sprintf("%q + fmt.Sprint(v.Value)", g.Module+".")
	}
	fmt.Fprintf(b, "func (v %s) String() string {\n\tif !v.Some {\n\t\treturn \"nil\"\n\t}\n\treturn \"Optional(\" + %s + \")\"\n}\n\n", s.goType, inner)

	if s.spare {
		fmt.Fprintf(b, "// %sFromSpare reads a spare-bit optional: one word whose low byte is\n", s.goType)
		fmt.Fprintf(b, "// the payload's own tag, with %d — the first value the payload cannot\n", s.noneTag)
		b.WriteString("// take — standing for .none.\n")
		fmt.Fprintf(b, "func %sFromSpare(w uintptr) %s {\n\tif w&0xff == %d {\n\t\treturn %s{}\n\t}\n\treturn %s{Value: %s, Some: true}\n}\n\n",
			s.goType, s.goType, s.noneTag, s.goType, s.goType, spareValueExpr(p))
		return
	}
	if s.tagByte > 0 {
		fmt.Fprintf(b, "// %sFromWord reads a packed optional: the payload's bits fill the low\n", s.goType)
		fmt.Fprintf(b, "// bytes of one word and the tag is byte %d, %d for .none.\n", s.tagByte, s.noneTag)
		fmt.Fprintf(b, "func %sFromWord(w uintptr) %s {\n\tif (w>>%d)&0xff == %d {\n\t\treturn %s{}\n\t}\n\treturn %s{Value: %s, Some: true}\n}\n\n",
			s.goType, s.goType, 8*s.tagByte, s.noneTag, s.goType, s.goType, packedValueExpr(p))
		return
	}
	fmt.Fprintf(b, "// %sFromTag reads a tag-word optional: the payload fills its word, so\n", s.goType)
	b.WriteString("// .none cannot be spelled inside it and travels as 1 in a tag word of\n// its own.\n")
	fmt.Fprintf(b, "func %sFromTag(lo, tag uintptr) %s {\n\tif tag&0xff == %d {\n\t\treturn %s{}\n\t}\n\treturn %s{Value: %s, Some: true}\n}\n\n",
		s.goType, s.goType, s.noneTag, s.goType, s.goType, tagValueExpr(p))
}

// spareValueExpr reads a spare-bit optional's payload out of its word.
func spareValueExpr(p shape) string {
	if p.kind == shapeScalar && p.goType == "bool" {
		return "w&1 != 0"
	}
	return fmt.Sprintf("%s(w & 0xff)", p.goType)
}

// tagValueExpr reads a tag-word optional's payload out of its own word.
func tagValueExpr(p shape) string {
	if p.kind == shapeStruct {
		return fmt.Sprintf("%s{%s: %s(lo)}", p.goType, exportName(p.fields[0].name), p.fields[0].goType)
	}
	if p.kind == shapeDouble {
		// The word is the Double's bits; a conversion would turn the
		// bit pattern into a huge integer and then into a wrong Double.
		return "math.Float64frombits(uint64(lo))"
	}
	return fmt.Sprintf("%s(lo)", p.goType)
}

// packedValueExpr reads a packed optional's payload out of the low bytes of
// its word.
func packedValueExpr(p shape) string {
	return "math.Float32frombits(uint32(w))"
}

// packageUsesBoolWord reports whether any binding passes an optional Bool,
// whose payload word the generated code builds through the boolWord helper.
func packageUsesBoolWord(res *Result) bool {
	for _, bind := range res.Bound {
		for _, s := range bind.ParamShapes {
			if s.kind == shapeOptional && s.elems[0].kind == shapeScalar && s.elems[0].goType == "bool" {
				return true
			}
		}
	}
	return false
}

func emitStructValueType(b *bytes.Buffer, goName string, s shape) {
	var fields []string
	for _, f := range s.fields {
		fields = append(fields, fmt.Sprintf("\t%s %s", exportName(f.name), f.goType))
	}
	fmt.Fprintf(b, "type %s struct {\n%s\n}\n", goName, strings.Join(fields, "\n"))
	fmt.Fprintf(b, "func (v %s) String() string {\n", goName)
	fmt.Fprintf(b, "\treturn fmt.Sprintf(%q", s.structName+"(")
	var parts []string
	for _, f := range s.fields {
		parts = append(parts, f.name+": %s")
	}
	fmt.Fprintf(b, "+%q", strings.Join(parts, ", ")+")")
	for _, f := range s.fields {
		switch f.goType {
		case "float64":
			fmt.Fprintf(b, ", swiftFloat(v.%s)", exportName(f.name))
		default:
			fmt.Fprintf(b, ", fmt.Sprint(v.%s)", exportName(f.name))
		}
	}
	b.WriteString(")\n}\n\n")
}

// packageUsesString reports whether any binding moves a String, and so needs
// the swiftstring import.
func packageUsesString(res *Result) bool {
	for _, bind := range res.Bound {
		if bindingUsesString(bind) {
			return true
		}
	}
	// A receiver wrapper moves a String too: an initializer parameter
	// spelled Swift.String, and a property whose getter answers one.
	for _, r := range res.Receivers {
		for _, in := range r.Initializers {
			for _, t := range in.Params {
				if t == "string" {
					return true
				}
			}
		}
		for _, t := range r.InitParams {
			if t == "string" {
				return true
			}
		}
		for _, m := range r.Methods {
			if m.Result == "string" || m.Result == "OptionalString" {
				return true
			}
			for _, t := range m.Params {
				if t == "string" {
					return true
				}
			}
		}
		for _, p := range r.Properties {
			if p.Type == "string" || p.Type == "OptionalString" {
				return true
			}
		}
	}
	// An Array-of-String reader reads each element as a
	// swiftstring.String and copies it out with GoString.
	for _, s := range arrayResultShapes(res) {
		if s.elems[0].kind == shapeString {
			return true
		}
	}
	return false
}

// packageUsesKeepAlive reports whether any generated function calls
// runtime.KeepAlive on a receiver or buffer it passed by address.
func packageUsesKeepAlive(res *Result) bool {
	for _, bind := range res.Bound {
		for _, s := range bind.ParamShapes {
			if s.kind == shapeStruct && !s.frozen {
				return true
			}
			if s.kind == shapeStruct && s.frozen && s.words > 4 {
				return true
			}
			// A container's storage is Go memory the callee reads
			// through for the whole call.
			if s.kind == shapeExistential {
				return true
			}
		}
	}
	return false
}

// packageUsesUnsafe reports whether any generated function passes a buffer
// address as an argument or result pointer.
func packageUsesUnsafe(res *Result) bool {
	if packageUsesQueryItems(res) || packageUsesTemplateVariables(res) {
		return true
	}
	if len(bindingArrayParamShapes(res)) > 0 {
		return true
	}
	// A bound hash(into:) takes the address of the Hasher storage it
	// allocates.
	if packageUsesHashInto(res) {
		return true
	}
	// An emitted owned value's StorageBytes reads its buffer. A result
	// nominal that already has a receiver wrapper emits no owned-value
	// wrapper and therefore no StorageBytes method.
	for _, v := range res.OwnedValues {
		if !ownedValueUsesReceiver(res, v) {
			return true
		}
	}
	for _, receiver := range res.Receivers {
		for _, in := range receiver.initializers() {
			if in.bookmarkResolution || in.fileSystemRepresentation {
				return true
			}
		}
		for _, method := range receiver.Methods {
			if valueChainPins(method.Params) {
				return true
			}
		}
	}
	for _, bind := range res.Bound {
		for _, io := range bind.InOut {
			if io {
				// The address of the pinned inout word.
				return true
			}
		}
		if bind.ValueResult == "" && bind.Plan.IndirectResult && !bind.GenericResult && bind.ResultShape.kind != shapeExistential &&
			bind.ResultShape.kind != shapeOpaque {
			return true
		}
		if substitutedBoxes(bind) {
			return true
		}
		if bind.GenericValue != "" && bind.GenericValueType == "Swift.String" {
			return true
		}
		for _, s := range bind.ParamShapes {
			if s.kind == shapeStruct && s.frozen && s.words > 4 {
				return true
			}
		}
	}
	return false
}

// goClosure renders the Go side of a differential case for one binding and
// its argument literals. Every binding returns an error under the handle
// contract, which a differential case cannot express, so every case goes
// through the binding's verify helper.
func goClosure(bind Binding, goArgs string) string {
	return "swiftVerify" + bind.GoName + "(" + goArgs + ")"
}

// bindingUsesHashed reports whether a binding takes a Dictionary or a Set,
// which the generated code has to build before it can pass.
func bindingUsesHashed(bind Binding) bool {
	for _, s := range bind.ParamShapes {
		if s.kind == shapeDictionary || s.kind == shapeSet {
			return true
		}
	}
	return false
}

// packageUsesHashed reports whether any binding moves a Dictionary or a Set,
// and so needs the swifthashed import.
func packageUsesHashed(res *Result) bool {
	for _, r := range res.Receivers {
		for _, m := range r.Methods {
			if m.bookmarkCreation || m.URLResourceKeys || m.URLResourceKey {
				return true
			}
		}
	}
	for _, bind := range res.Bound {
		if bindingUsesHashed(bind) {
			return true
		}
	}
	return false
}

// bindingUsesString reports whether a String travels in either direction.
func bindingUsesString(bind Binding) bool {
	if bind.GenericValueType == "Swift.String" {
		return true
	}
	if bind.ResultShape.kind == shapeString {
		return true
	}
	for _, s := range bind.ParamShapes {
		if s.kind == shapeString {
			return true
		}
	}
	return false
}

// bindingHasResilientParam reports whether a binding takes a resilient struct
// value, which its verify case must construct through the receiver wrapper.
func bindingHasResilientParam(bind Binding) bool {
	for _, s := range bind.ParamShapes {
		if s.kind == shapeStruct && !s.frozen {
			return true
		}
	}
	return false
}

// emitVerifyHelper writes the verify helper for a binding with a resilient
// struct parameter: it constructs the value through its initializer, calls
// the binding, closes the receiver, and renders the result.
func emitVerifyHelper(b *bytes.Buffer, bind Binding) {
	var structShape shape
	for _, s := range bind.ParamShapes {
		if s.kind == shapeStruct && !s.frozen {
			structShape = s
		}
	}
	fmt.Fprintf(b, "func swiftVerify%s(", bind.GoName)
	for i, f := range structShape.fields {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "a%d %s", i, f.goType)
	}
	b.WriteString(") string {\n")
	fmt.Fprintf(b, "\tv, err := lib.New%s(", structShape.structName)
	for i := range structShape.fields {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "a%d", i)
	}
	b.WriteString(")\n\tif err != nil { panic(err) }\n")
	fmt.Fprintf(b, "\tgot, err := lib.%s(v)\n\tif err != nil { panic(err) }\n", bind.GoName)
	b.WriteString("\tif err := v.Close(); err != nil { panic(err) }\n")
	b.WriteString("\treturn fmt.Sprint(got)\n}\n\n")
}

// emitFallibleVerifyHelper writes the verify helper for a binding that returns
// an error alongside its value, which a differential case cannot express: the
// helper turns one into a panic and renders the value the way Swift prints it.
func emitFallibleVerifyHelper(b *bytes.Buffer, bind Binding) {
	fmt.Fprintf(b, "func swiftVerify%s(", bind.GoName)
	for i, t := range bind.Params {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "a%d %s", i, t)
	}
	b.WriteString(") string {\n")
	fmt.Fprintf(b, "\tgot, err := lib.%s(", bind.GoName)
	for i := range bind.Params {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "a%d", i)
	}
	b.WriteString(")\n\tif err != nil { panic(err) }\n")
	fmt.Fprintf(b, "\treturn %s\n}\n\n", resultRender(bind.ResultShape, "got"))
}

// emitEffectVerifyHelper writes the differential helper for a binding whose
// answer is an effect: whether it threw, and what it wrote back through an
// inout address.
//
// The helper takes the inout parameter by value and makes its own storage, so
// that the Go side of a row is spelled exactly the way the Swift side is — a
// fresh var, the call, the value read back — and so that a caller cannot
// accidentally compare two rows against one variable.
//
// A Swift throw becomes the string "threw" and nothing else does. Any other
// error is a handle or plan failure, which is a bug in the generator rather
// than an answer this row is entitled to render, and it panics: turning it
// into "threw" would let a binding that never runs agree with a Swift
// expression that threw.
func emitEffectVerifyHelper(b *bytes.Buffer, bind Binding) {
	// A resilient struct parameter is spelled as its stored fields here,
	// exactly as it is for a by-value one: the Go side cannot write a
	// literal for a value whose layout is not public, so the row's
	// arguments are the field values and the helper builds the value
	// through the type's own initializer. That is also why the parameter
	// list is flattened -- one Go parameter per field, in declaration
	// order -- and the row's call site already passes it that way.
	var params, body strings.Builder
	var args, out, closers []string
	slot := 0
	param := func(goType string) string {
		if slot > 0 {
			params.WriteString(", ")
		}
		name := fmt.Sprintf("a%d", slot)
		slot++
		fmt.Fprintf(&params, "%s %s", name, goType)
		return name
	}
	for i, s := range bind.ParamShapes {
		if s.kind == shapeStruct && !s.frozen {
			var fields []string
			for _, f := range s.fields {
				fields = append(fields, param(f.goType))
			}
			v := fmt.Sprintf("v%d", i)
			fmt.Fprintf(&body, "\t%s, err := lib.New%s(%s)\n\tif err != nil { panic(err) }\n",
				v, s.structName, strings.Join(fields, ", "))
			args = append(args, v)
			closers = append(closers, v)
			continue
		}
		goType := strings.TrimPrefix(bind.Params[i], "*")
		if s.kind == shapeEscaping {
			goType = bind.Params[i]
		}
		name := param(goType)
		if bindingInOut(bind, i) {
			args = append(args, "&"+name)
			continue
		}
		args = append(args, name)
	}
	fmt.Fprintf(b, "func swiftVerify%s(%s) string {\n", bind.GoName, params.String())
	b.WriteString(body.String())
	call := fmt.Sprintf("lib.%s(%s)", bind.GoName, strings.Join(args, ", "))
	// err is already declared when a resilient struct was constructed above.
	assign := ":="
	if len(closers) > 0 {
		assign = "="
	}
	if bind.Result != "" {
		fmt.Fprintf(b, "\tgot, err %s %s\n", assign, call)
	} else {
		fmt.Fprintf(b, "\terr %s %s\n", assign, call)
	}
	b.WriteString("\tif err != nil {\n")
	if bind.Throws {
		b.WriteString("\t\tvar thrown *swiftruntime.SwiftError\n")
		b.WriteString("\t\tif !errors.As(err, &thrown) { panic(err) }\n")
		b.WriteString("\t\treturn \"threw\"\n")
	} else {
		b.WriteString("\t\tpanic(err)\n")
	}
	b.WriteString("\t}\n")
	out = []string{"\"ok\""}
	slot = 0
	for i, s := range bind.ParamShapes {
		if s.kind == shapeStruct && !s.frozen {
			if bindingInOut(bind, i) {
				// The value the callee left behind is read back
				// through the type's own accessors, field by
				// field, and the Swift side of the row
				// interpolates the same fields. Rendering the
				// whole value instead would compare against
				// Swift's description for a resilient struct,
				// which is not part of its ABI and is not what
				// this row is measuring.
				for _, f := range s.fields {
					got := fmt.Sprintf("f%d%s", i, exportName(f.name))
					fmt.Fprintf(b, "\t%s, err := v%d.%s()\n\tif err != nil { panic(err) }\n",
						got, i, exportName(f.name))
					out = append(out, "fmt.Sprint("+got+")")
				}
			}
			slot += len(s.fields)
			continue
		}
		if bindingInOut(bind, i) {
			out = append(out, fmt.Sprintf("fmt.Sprint(a%d)", slot))
		}
		slot++
	}
	for _, v := range closers {
		fmt.Fprintf(b, "\tif err := %s.Close(); err != nil { panic(err) }\n", v)
	}
	if bind.Result != "" {
		out = append(out, resultRender(bind.ResultShape, "got"))
	}
	fmt.Fprintf(b, "\treturn %s\n}\n\n", strings.Join(out, "+\":\"+"))
}

// resultRender renders a binding's result the way Swift's print does.
func resultRender(s shape, expr string) string {
	switch s.kind {
	case shapeDouble:
		return "swiftFloat(" + expr + ")"
	case shapeFloat:
		return "swiftFloat(float64(" + expr + "))"
	case shapeVector:
		return "swiftSIMD4Float(" + expr + ")"
	case shapeArray:
		return arrayRenderName(s) + "(" + expr + ")"
	default:
		return "fmt.Sprint(" + expr + ")"
	}
}

// emitArrayBalance writes the ownership gate for the Array bindings: a loop
// that calls each of them and must own nothing when it finishes, judged
// against a loop that deliberately leaks one Array per cycle.
//
// Like the String gate, this is the only thing in the generated package that
// can see a release. Every Array binding returns the right elements whether or
// not it releases the buffer it built and the buffer Swift returned, so the
// differential is blind to ownership; the block count is not.
func emitArrayBalance(b *bytes.Buffer, bound []Binding) {
	var uses []Binding
	for _, bind := range bound {
		if bindingUsesArray(bind) {
			uses = append(uses, bind)
		}
	}
	if len(uses) == 0 {
		return
	}
	// The control needs a Builder, and the balanced loop needs one row
	// whose Arrays are all non-empty: the empty Array is Swift's shared
	// singleton and allocates nothing, so a cycle that only built empty
	// ones would leak nothing to measure.
	var builder shape
	for _, bind := range uses {
		for _, s := range bind.ParamShapes {
			if s.kind == shapeArray {
				builder = s
			}
		}
		if builder.kind != shapeArray && bind.ResultShape.kind == shapeArray {
			builder = bind.ResultShape
		}
	}
	b.WriteString("\n// TestArrayOwnershipBalance calls every Array binding in a loop and\n")
	b.WriteString("// requires the loop to leave the heap where it found it. A parameter is\n")
	b.WriteString("// +0 guaranteed, so the buffer the binding built for it is the binding's\n")
	b.WriteString("// to release; a result is +1, so the buffer Swift handed over is too.\n")
	b.WriteString("// Dropping either one is invisible in every other test here.\n")
	b.WriteString("//\n")
	b.WriteString("// The loop is ten times the String gate's because an Array cycle allocates\n")
	b.WriteString("// a buffer per binding: the default malloc zone grows by up to a few\n")
	b.WriteString("// thousand blocks of its own under that churn, measured on this machine, and\n")
	b.WriteString("// the count has to be large enough that the zone's own growth is well under\n")
	b.WriteString("// the allowance while a real leak is a hundred times over it.\n")
	b.WriteString("func TestArrayOwnershipBalance(t *testing.T) {\n\trequireImage(t)\n")
	b.WriteString("\tif testing.Short() {\n\t\tt.Skip(\"allocation loop\")\n\t}\n")
	b.WriteString("\tswiftgen.Balance(t, 200000, func(n int) {\n")
	b.WriteString("\t\tfor i := 0; i < n; i++ {\n")
	for _, bind := range uses {
		// Row 3 gives every Array argument three elements, so each
		// cycle allocates a buffer per Array rather than reusing the
		// empty singleton.
		_, goArgs := sampleArgs(bind, 3)
		fmt.Fprintf(b, "\t\t\t_ = %s\n", goClosure(bind, goArgs))
	}
	b.WriteString("\t\t}\n\t}, func(n int) {\n")
	b.WriteString("\t\t// The control: build the same storage and never release it.\n")
	b.WriteString("\t\tfor i := 0; i < n; i++ {\n")
	fmt.Fprintf(b, "\t\t\tif _, err := lib.%s.Build(4, func(p unsafe.Pointer) {}); err != nil {\n\t\t\t\tt.Fatal(err)\n\t\t\t}\n", arrayBuilderVar(builder))
	b.WriteString("\t\t}\n\t})\n}\n")
}

// emitStringBalance writes the ownership gate for the String bindings: a loop
// that calls each of them and must own nothing when it finishes, judged
// against a loop that deliberately leaks one String per cycle.
//
// This is the only gate in the generated package that can see a release. Every
// String binding returns the right text whether or not it releases what it
// built and what Swift handed back, so the differential is blind to ownership;
// the footprint is not.
func emitStringBalance(b *bytes.Buffer, bound []Binding) {
	var uses []Binding
	for _, bind := range bound {
		if bind.GenericValue != "" {
			continue
		}
		if bindingUsesString(bind) {
			uses = append(uses, bind)
		}
	}
	if len(uses) == 0 {
		return
	}
	b.WriteString("\n// balanceText is past the fifteen-byte inline limit, so each cycle of\n")
	b.WriteString("// the leaking loop below leaves one heap-backed String behind.\n")
	fmt.Fprintf(b, "const balanceText = %q\n\n", "a string comfortably past the fifteen-byte inline limit")
	b.WriteString("// TestStringOwnershipBalance calls every String binding in a loop and\n")
	b.WriteString("// requires the loop to leave the heap where it found it. A parameter is\n")
	b.WriteString("// +0 guaranteed, so the storage the binding built for it is the binding's\n")
	b.WriteString("// to release; a result is +1, so the reference Swift handed over is too.\n")
	b.WriteString("// Dropping either one is invisible in every other test here.\n")
	b.WriteString("func TestStringOwnershipBalance(t *testing.T) {\n\trequireImage(t)\n")
	b.WriteString("\tif testing.Short() {\n\t\tt.Skip(\"allocation loop\")\n\t}\n")
	b.WriteString("\tswiftgen.Balance(t, 20000, func(n int) {\n")
	b.WriteString("\t\tfor i := 0; i < n; i++ {\n")
	for _, bind := range uses {
		// Row 5 is the long, multi-byte row, so every String this loop
		// builds is heap-backed and every release it owes is one the
		// block count can see.
		row := sampleRows - 1
		// Foundation's language-support probe allocates/cache-normalizes
		// arbitrary long identifiers internally. Use its empty-string row
		// for the ownership gate so the gate measures the binding's String
		// release rather than Foundation's cache policy; long Unicode cases
		// remain in the differential table.
		if bind.GoName == "MorphologyCustomPronounIsSupported" {
			row = 0
		}
		_, goArgs := sampleArgs(bind, row)
		if bind.ValueResult != "" {
			fmt.Fprintf(b, "\t\t\t{ v, err := lib.%s(%s); if err != nil { t.Fatal(err) }; if v != nil { if err := v.Close(); err != nil { t.Fatal(err) } } }\n", bind.GoName, goArgs)
			continue
		}
		fmt.Fprintf(b, "\t\t\t_ = %s\n", goClosure(bind, goArgs))
	}
	b.WriteString("\t\t}\n\t}, func(n int) {\n")
	b.WriteString("\t\t// The control: build the same storage and never release it.\n")
	b.WriteString("\t\tfor i := 0; i < n; i++ {\n")
	b.WriteString("\t\t\tif _, err := swiftstring.FromUTF8(balanceText); err != nil {\n\t\t\t\tt.Fatal(err)\n\t\t\t}\n")
	b.WriteString("\t\t}\n\t})\n}\n")
}

// emitHashedBalance writes the ownership gate for the Dictionary and Set
// bindings: a loop that calls each of them and must own nothing when it
// finishes, judged against a loop that deliberately leaks one Dictionary per
// cycle.
//
// This is the only gate in the generated package that can see a release. Every
// hashed binding returns the right count whether or not it closes the
// collection it built, so the differential is blind to ownership; the
// footprint is not.
func emitHashedBalance(b *bytes.Buffer, bound []Binding) {
	var uses []Binding
	for _, bind := range bound {
		if bindingUsesHashed(bind) {
			uses = append(uses, bind)
		}
	}
	if len(uses) == 0 {
		return
	}
	b.WriteString("\n// The keys of the leaking loop's Dictionary are past the fifteen-byte\n")
	b.WriteString("// inline limit, so each cycle leaves heap-backed storage behind as well as\n")
	b.WriteString("// the collection itself.\n")
	b.WriteString("var (\n")
	b.WriteString("\tbalanceKeys   = []any{\"a key comfortably past the inline limit\", \"another key past the inline limit\"}\n")
	b.WriteString("\tbalanceValues = []any{1, 2}\n")
	b.WriteString(")\n\n")
	b.WriteString("// TestHashedOwnershipBalance calls every Dictionary and Set binding in a\n")
	b.WriteString("// loop and requires the loop to leave the heap where it found it. A hashed\n")
	b.WriteString("// parameter is +0 guaranteed, so the collection the binding built for it is\n")
	b.WriteString("// the binding's to close. Dropping that close is invisible in every other\n")
	b.WriteString("// test here.\n")
	b.WriteString("func TestHashedOwnershipBalance(t *testing.T) {\n\trequireImage(t)\n")
	b.WriteString("\tif testing.Short() {\n\t\tt.Skip(\"allocation loop\")\n\t}\n")
	b.WriteString("\tswiftgen.Balance(t, 5000, func(n int) {\n")
	b.WriteString("\t\tfor i := 0; i < n; i++ {\n")
	for _, bind := range uses {
		_, goArgs := sampleArgs(bind, sampleRows-1)
		closure := goClosure(bind, goArgs)
		if bind.ValueResult != "" {
			closure = "swiftVerify" + bind.GoName + "Hashed(" + goArgs + ")"
		}
		fmt.Fprintf(b, "\t\t\t_ = %s\n", closure)
	}
	b.WriteString("\t\t}\n\t}, func(n int) {\n")
	b.WriteString("\t\t// The control: build the same storage and never close it.\n")
	b.WriteString("\t\tfor i := 0; i < n; i++ {\n")
	b.WriteString("\t\t\tif _, err := swifthashed.NewDictionary(swifthashed.String, swifthashed.Int, balanceKeys, balanceValues); err != nil {\n\t\t\t\tt.Fatal(err)\n\t\t\t}\n")
	b.WriteString("\t\t}\n\t})\n}\n")
}

// receiverStringArrayInputs exposes only the measured String variadic routes
// to the per-Handle builder inventory. It does not admit other Array parameters.
func receiverStringArrayInputs(res *Result) []shape {
	var out []shape
	for _, r := range res.Receivers {
		for _, in := range r.initializers() {
			if in.templateArrayShape.kind == shapeArray {
				out = append(out, in.templateArrayShape)
			}
		}
		for _, m := range r.Methods {
			if m.appendComponents {
				out = append(out, m.ParamShapes[0])
			}
		}
	}
	return out
}
