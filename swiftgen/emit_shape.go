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
	if bindingHasResilientParam(bind) {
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
	emitReturn(b, bind)
	b.WriteString("}\n\n")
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
func emitReturn(b *bytes.Buffer, bind Binding) {
	tail := ""
	if bindingHasResilientParam(bind) {
		tail = ", nil"
	}
	fmt.Fprintf(b, "\treturn %s%s\n", resultExpr(bind), tail)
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
	if bindingHasResilientParam(bind) {
		return "swiftVerify" + bind.GoName + "(" + goArgs + ")"
	}
	call := bind.GoName + "(" + goArgs + ")"
	switch {
	case bind.ResultShape.kind == shapeDouble:
		return "swiftFloat(" + call + ")"
	case bind.ResultShape.kind == shapeFloat:
		return "swiftFloat(float64(" + call + "))"
	case bind.ResultShape.kind == shapeVector:
		return "swiftSIMD4Float(" + call + ")"
	default:
		return "fmt.Sprint(" + call + ")"
	}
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
