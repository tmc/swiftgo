package swiftgen

import (
	"bytes"
	"fmt"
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

// emitFunc is the plan-driven binding for one top-level declaration.
func (g *Generator) emitFunc(b *bytes.Buffer, pkg string, bind Binding) {
	names := paramNames(len(bind.Params))

	fmt.Fprintf(b, "// %s calls %s.%s.\n//\n// Symbol: %s\n", bind.GoName, g.Module, bind.SwiftName, bind.Symbol)
	fmt.Fprintf(b, "func %s(", bind.GoName)
	for i, t := range bind.Params {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "%s %s", names[i], t)
	}
	// A binding that takes an owned value can be handed a closed one, which
	// is a caller's mistake rather than the generator's, so it returns an
	// error instead of dereferencing the wrapper.
	if bindingFallible(bind) {
		fmt.Fprintf(b, ") (%s, error) {\n", bind.Result)
		for i, s := range bind.ParamShapes {
			if s.kind != shapeStruct || s.frozen {
				continue
			}
			fmt.Fprintf(b, "\tif %s == nil || %s.value == nil {\n", names[i], names[i])
			fmt.Fprintf(b, "\t\tvar zero %s\n", bind.Result)
			fmt.Fprintf(b, "\t\treturn zero, fmt.Errorf(%q)\n", pkg+": "+bind.GoName+": closed "+s.structName+" value")
			b.WriteString("\t}\n")
		}
	} else {
		fmt.Fprintf(b, ") %s {\n", bind.Result)
	}

	// Every address handed to Swift is pinned for the duration of the call:
	// an argument buffer the caller lays out, and the result buffer x8
	// points at.
	if bindingPins(bind) {
		b.WriteString("\tvar pinner runtime.Pinner\n\tdefer pinner.Unpin()\n")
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
		fmt.Fprintf(b, "\t\tvar zero %s\n", bind.Result)
		fmt.Fprintf(b, "\t\treturn zero, fmt.Errorf(%q, err)\n", pkg+": "+bind.GoName+": parameter "+strconv.Itoa(i)+": %w")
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
	b.WriteString("\targs := make([]swiftcall.Arg, 0, " + strconv.Itoa(len(bind.Params)) + ")\n")
	for i, s := range bind.ParamShapes {
		emitArg(b, names[i], i, s)
	}

	if bind.Plan.IndirectResult {
		// The callee writes the value through x8 rather than returning it
		// in registers, so the result registers hold nothing to read.
		fmt.Fprintf(b, "\tvar buf [%d]uintptr\n", bind.ResultShape.words)
		b.WriteString("\tpinner.Pin(&buf)\n")
		fmt.Fprintf(b, "\t_, err := %s.Execute(%s, 0, uintptr(unsafe.Pointer(&buf)), args)\n", planVar(bind.GoName), symbolVar(bind.GoName))
	} else {
		fmt.Fprintf(b, "\tresult, err := %s.Execute(%s, 0, 0, args)\n", planVar(bind.GoName), symbolVar(bind.GoName))
	}
	b.WriteString("\tif err != nil {\n")
	// swiftcall.Execute rejects a nil target and an out-of-range argument
	// count. init already refused a nil target, and the count is a constant
	// the generator bounded, so reaching this is a bug in swiftgen rather
	// than a condition the caller can handle.
	fmt.Fprintf(b, "\t\tpanic(fmt.Sprintf(%q, err))\n", pkg+": "+bind.GoName+": %v")
	b.WriteString("\t}\n")

	for i, s := range bind.ParamShapes {
		if s.kind == shapeStruct && !s.frozen {
			// The wrapper owns the storage the callee read through; it
			// must outlive the call even if the caller drops it.
			fmt.Fprintf(b, "\truntime.KeepAlive(%s)\n", names[i])
		}
	}
	emitReturn(b, pkg, bind)
	b.WriteString("}\n\n")
}

// stringVar names the swiftstring.String built for parameter i.
func stringVar(i int) string {
	return "s" + strconv.Itoa(i)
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
	fmt.Fprintf(b, "\t\tvar zero %s\n", bind.Result)
	fmt.Fprintf(b, "\t\treturn zero, fmt.Errorf(%q, err)\n", pkg+": "+bind.GoName+": parameter "+strconv.Itoa(pos)+": %w")
	b.WriteString("\t}\n")
	fmt.Fprintf(b, "\tdefer func() { _ = %s.Close() }()\n", h)
}

// bindingPins reports whether the binding hands Swift the address of Go
// memory, which must be pinned across the call.
func bindingPins(bind Binding) bool {
	if bind.Plan.IndirectResult {
		return true
	}
	for _, s := range bind.ParamShapes {
		if s.kind == shapeStruct && s.frozen && s.words > 4 {
			return true
		}
	}
	return false
}

// emitArg appends one argument value for a parameter of the given shape. The
// position distinguishes the buffers of two wide struct arguments.
func emitArg(b *bytes.Buffer, name string, pos int, s shape) {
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
		// Two words: the payload, then a tag word that is 0 for .some
		// and 1 for .none.
		fmt.Fprintf(b, "\tpay%d, tag%d := uintptr(0), uintptr(%d)\n", pos, pos, s.noneTag)
		fmt.Fprintf(b, "\tif %s.Some {\n\t\tpay%d, tag%d = %s, 0\n\t}\n", name, pos, pos, optionalPayloadWord(s.elems[0], name+".Value"))
		fmt.Fprintf(b, "\targs = append(args, swiftcall.Arg{Lo: pay%d, Hi: tag%d, Kind: swiftcall.KindInt})\n", pos, pos)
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
	if bind.ResultShape.kind == shapeString {
		emitStringReturn(b, pkg, bind)
		return
	}
	tail := ""
	if bindingFallible(bind) {
		tail = ", nil"
	}
	fmt.Fprintf(b, "\treturn %s%s\n", resultExpr(bind), tail)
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
			for w := 0; w < s.words; w++ {
				fields = append(fields, fmt.Sprintf("%s: int(result.R%d)", exportName(s.fields[w].name), w+1))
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
	return fmt.Sprintf("%s(lo)", p.goType)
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
		parts = append(parts, f.name+": %v")
	}
	fmt.Fprintf(b, "+%q", strings.Join(parts, ", ")+")")
	for _, f := range s.fields {
		fmt.Fprintf(b, ", v.%s", exportName(f.name))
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
		}
	}
	return false
}

// packageUsesUnsafe reports whether any generated function passes a buffer
// address as an argument or result pointer.
func packageUsesUnsafe(res *Result) bool {
	for _, bind := range res.Bound {
		if bind.Plan.IndirectResult {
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
// its argument literals.
func goClosure(bind Binding, goArgs string) string {
	if bindingFallible(bind) {
		return "swiftVerify" + bind.GoName + "(" + goArgs + ")"
	}
	return resultRender(bind.ResultShape, bind.GoName+"("+goArgs+")")
}

// bindingFallible reports whether a binding returns an error alongside its
// value. Three shapes make it so: a resilient struct parameter, which the
// caller can hand over closed; a String on either side, whose construction and
// extraction both go through the Swift standard library; and a Dictionary or
// Set parameter, which the generated code builds through the standard
// library's literal initializer.
func bindingFallible(bind Binding) bool {
	return bindingHasResilientParam(bind) || bindingUsesString(bind) || bindingUsesHashed(bind)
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
	for _, bind := range res.Bound {
		if bindingUsesHashed(bind) {
			return true
		}
	}
	return false
}

// bindingUsesString reports whether a String travels in either direction.
func bindingUsesString(bind Binding) bool {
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
	fmt.Fprintf(b, "\tv, err := New%s(", structShape.structName)
	for i := range structShape.fields {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "a%d", i)
	}
	b.WriteString(")\n\tif err != nil { panic(err) }\n")
	fmt.Fprintf(b, "\tgot, err := %s(v)\n\tif err != nil { panic(err) }\n", bind.GoName)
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
	fmt.Fprintf(b, "\tgot, err := %s(", bind.GoName)
	for i := range bind.Params {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "a%d", i)
	}
	b.WriteString(")\n\tif err != nil { panic(err) }\n")
	fmt.Fprintf(b, "\treturn %s\n}\n\n", resultRender(bind.ResultShape, "got"))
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
	default:
		return "fmt.Sprint(" + expr + ")"
	}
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
	b.WriteString("func TestStringOwnershipBalance(t *testing.T) {\n")
	b.WriteString("\tif testing.Short() {\n\t\tt.Skip(\"allocation loop\")\n\t}\n")
	b.WriteString("\tswiftgen.Balance(t, 20000, func(n int) {\n")
	b.WriteString("\t\tfor i := 0; i < n; i++ {\n")
	for _, bind := range uses {
		// Row 5 is the long, multi-byte row, so every String this loop
		// builds is heap-backed and every release it owes is one the
		// block count can see.
		_, goArgs := sampleArgs(bind, sampleRows-1)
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
	b.WriteString("func TestHashedOwnershipBalance(t *testing.T) {\n")
	b.WriteString("\tif testing.Short() {\n\t\tt.Skip(\"allocation loop\")\n\t}\n")
	b.WriteString("\tswiftgen.Balance(t, 5000, func(n int) {\n")
	b.WriteString("\t\tfor i := 0; i < n; i++ {\n")
	for _, bind := range uses {
		_, goArgs := sampleArgs(bind, sampleRows-1)
		fmt.Fprintf(b, "\t\t\t_ = %s\n", goClosure(bind, goArgs))
	}
	b.WriteString("\t\t}\n\t}, func(n int) {\n")
	b.WriteString("\t\t// The control: build the same storage and never close it.\n")
	b.WriteString("\t\tfor i := 0; i < n; i++ {\n")
	b.WriteString("\t\t\tif _, err := swifthashed.NewDictionary(swifthashed.String, swifthashed.Int, balanceKeys, balanceValues); err != nil {\n\t\t\t\tt.Fatal(err)\n\t\t\t}\n")
	b.WriteString("\t\t}\n\t})\n}\n")
}
