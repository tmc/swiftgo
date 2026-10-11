package swiftgen

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

func (g *Generator) receiverSwiftArgs(receiver ReceiverBinding, row int) string {
	var out []string
	for i, label := range receiver.InitLabels {
		lit, _ := g.receiverSample(receiver, row, i)
		if label != "" {
			lit = label + ": " + lit
		}
		out = append(out, lit)
	}
	return strings.Join(out, ", ")
}

func receiverMethodSwiftArgs(receiver ReceiverBinding, method MethodBinding, row int) string {
	var out []string
	for i, label := range method.Labels {
		lit := receiverMethodSampleSwift(receiver, method, row, i)
		if label != "" {
			lit = label + ": " + lit
		}
		out = append(out, lit)
	}
	return strings.Join(out, ", ")
}

func (g *Generator) receiverGoArgs(receiver ReceiverBinding, method MethodBinding, row int) string {
	var out []string
	for i := range receiver.InitParams {
		_, lit := g.receiverSample(receiver, row, i)
		out = append(out, lit)
	}
	for i := range method.Params {
		out = append(out, receiverMethodSampleGo(receiver, method, row, i))
	}
	return strings.Join(out, ", ")
}

func (g *Generator) receiverPropertyGoArgs(receiver ReceiverBinding, row int) string {
	var out []string
	for i := range receiver.InitParams {
		_, lit := g.receiverSample(receiver, row, i)
		out = append(out, lit)
	}
	return strings.Join(out, ", ")
}

// receiverSampleSwift and receiverSampleGo render one sample value twice, as
// Swift spells it and as Go spells it. Every admission that reaches them --
// receiverParamWhy's scalar list, the func(string) callback, and
// substitutedValue -- names only types with a case here, so the default
// panics: reaching it means an admission let through a type no sample can
// render, and no literal written in its place would compile on both sides.
func receiverSampleSwift(typ string, row, i int) string {
	switch typ {
	case "int", "int64":
		return strconv.Itoa(sampleInt(row, i))
	case "bool":
		return strconv.FormatBool(sampleBool(row, i))
	case "float64":
		return sampleFloat(row, i)
	case "float32":
		// The Double schedule narrowed to a Float on both sides, as
		// sampleShape spells a top-level Float.
		return "Float(" + sampleFloat(row, i) + ")"
	case "OptionalString":
		if (row+i)%4 == 3 {
			return "nil"
		}
		return swiftStringLiteral(receiverSampleText(row, i))
	case "OptionalInt":
		return receiverSampleOptionalInt(row, i, true)
	case "string":
		// Swift source is UTF-8, so the same bytes appear on both
		// sides: this writes the sample out as a Swift literal and
		// receiverSampleGo writes the identical bytes as a Go one.
		return swiftStringLiteral(receiverSampleText(row, i))
	case "*CallbackStringVoid":
		return "{ _ in }"
	default:
		panic(fmt.Sprintf("unhandled receiver sample type for Swift: %s", typ))
	}
}

// receiverSampleOptionalInt is the Int? sample at position i of row row,
// spelled for Swift or for Go. Three of every four rows are .some and one is
// .none, the schedule sampleShape uses for a top-level optional, so a binding
// that confuses the two is wrong on some row whichever way it confuses them.
func receiverSampleOptionalInt(row, i int, swift bool) string {
	if (row+i)%4 == 3 {
		if swift {
			return "nil"
		}
		return "OptionalInt{}"
	}
	v := strconv.Itoa(sampleInt(row, i))
	if swift {
		return v
	}
	return "OptionalInt{Value: " + v + ", Some: true}"
}

// receiverSampleText is the sample String at position i of row row.
//
// It is a PATH rather than an arbitrary word, because the receiver this was
// added for is Foundation.URL and a URL built from a path is what the
// comparison is about. The rows differ in depth, in extension and in whether
// the last component is empty, so a binding that dropped a component, kept the
// trailing slash or lost the extension is a different string on some row.
func receiverSampleText(row, i int) string {
	switch row % 4 {
	case 0:
		return "/tmp/swiftgo-v1"
	case 1:
		return "/usr/share/a long component name/file.txt"
	case 2:
		return "/private/var/tmp"
	default:
		return "/tmp/" + strconv.Itoa(1000*i+row) + "/leaf.dat"
	}
}

func receiverSampleGo(typ string, row, i int) string {
	switch typ {
	case "int", "int64":
		return strconv.Itoa(sampleInt(row, i))
	case "bool":
		return strconv.FormatBool(sampleBool(row, i))
	case "float64":
		return sampleGoFloat(row, i)
	case "float32":
		return "float32(" + sampleGoFloat(row, i) + ")"
	case "OptionalString":
		if (row+i)%4 == 3 {
			return "OptionalString{}"
		}
		return "OptionalString{Some:true, Value:" + strconv.Quote(receiverSampleText(row, i)) + "}"
	case "OptionalInt":
		return receiverSampleOptionalInt(row, i, false)
	case "string":
		return strconv.Quote(receiverSampleText(row, i))
	case "*CallbackStringVoid":
		return "sampleCallbackStringVoid(func(string) {})"
	default:
		panic(fmt.Sprintf("unhandled receiver sample type for Go: %s", typ))
	}
}

func isHomeDirectoryForUser(bind Binding) bool {
	return bind.OptionalValue && bind.GoName == "URLHomeDirectoryForUser"
}

// sampleArgsAbsent reports whether sampleArgs chose row so that bind answers
// nil: URL.homeDirectory(forUser:) is asked about a user that does not exist
// on odd rows, so that the absent branch of the optional is compared too.
// Such a row has no value, so a witness read through it compares the
// rendering "nil" on both sides and nothing else.
func sampleArgsAbsent(bind Binding, row int) bool {
	return isHomeDirectoryForUser(bind) && row%2 != 0
}

// sampleArgs renders one argument row twice: as Swift spells the call, with
// argument labels, and as Go spells it, without them.
func sampleArgs(bind Binding, row int) (swift, goCall string) {
	if bind.mapRows != nil {
		return mapSampleArgs(bind, row)
	}
	if isHomeDirectoryForUser(bind) {
		user := "root"
		if sampleArgsAbsent(bind, row) {
			user = "swiftgo-user-that-does-not-exist-20260912"
		}
		return "forUser: " + strconv.Quote(user), strconv.Quote(user)
	}
	var sw, gc []string
	for i, s := range bind.ParamShapes {
		if s.kind == shapeObjCDelegate {
			// The Swift side builds the conformer the preamble
			// declared; the Go side realizes a class whose method
			// answers the same number. The two conformers are
			// DIFFERENT implementations of one protocol -- Swift's
			// compiled class and Go's runtime-realized one -- so
			// the row compares the boundary's treatment of them
			// rather than two spellings of a literal.
			n := sampleInt(row, i)
			sw = append(sw, delegateConformerName(s)+"("+strconv.Itoa(n)+")")
			gc = append(gc, "sample"+delegateTypeName(s.structName)+"("+strconv.Itoa(n)+")")
			continue
		}
		if s.kind == shapeExistential {
			// A container is not a literal: it is obtained by calling
			// something that returns one. Rotating through the
			// producers by row is what puts both residencies through
			// the same generated binding, since which one a payload
			// lands in is the payload's property and not the call's.
			made := bind.Producers[i]
			p := made[row%len(made)]
			n := sampleInt(row, i)
			sw = append(sw, p.SwiftName+"("+strconv.Itoa(n)+")")
			gc = append(gc, existentialProducerCall(s, p, n))
			continue
		}
		lit, goLit := sampleShape(s, row, i)
		if bind.Throws && s.kind == shapeScalar && s.goType != "bool" {
			// sampleInt is negative in row 1 and the same positive
			// value in every other row, which for a throwing
			// declaration means whichever branch its predicate takes
			// on a positive argument is the only branch five of the
			// six rows exercise, and a zero — the argument
			// swifterrorxNative succeeds on — is never tried at all.
			// A differential that only ever saw the thrown path
			// would agree with Swift about the error and never once
			// compare a returned value.
			v := strconv.Itoa(throwSampleInt(row, i))
			lit, goLit = v, v
		}
		gc = append(gc, goLit)
		if s.variadic && lit == "" {
			// A variadic passed no elements is written by leaving
			// the argument out altogether. Rendering it as an empty
			// literal, or as a label with nothing after it, is not
			// Swift; the Go side still passes an empty slice, and
			// the Array Swift builds for the call is the empty
			// singleton either way.
			continue
		}
		if label := bind.Labels[i]; label != "" {
			sw = append(sw, label+": "+lit)
		} else {
			sw = append(sw, lit)
		}
	}
	return strings.Join(sw, ", "), strings.Join(gc, ", ")
}

// throwSampleInt is the integer argument a throwing declaration is compared on
// at parameter position i in row r.
//
// The schedule is chosen so that both branches of every throwing predicate in
// the fixture are taken. Zero is included because swifterrorxNative throws on
// any non-zero code and succeeds only there; the negatives are included
// because swifterrorxVoid and swifterrorxBoxed throw on a negative code and
// succeed on zero and above. Which branch a given declaration takes is not
// this function's business — Swift's own answer is the expectation — but a
// schedule that never crossed a predicate would compare one branch six times.
func throwSampleInt(r, i int) int {
	schedule := [...]int{0, -1, 3, -7, 11, -13}
	v := schedule[r%len(schedule)]
	if v == 0 {
		return 0
	}
	// The position shifts the magnitude so that two arguments delivered to
	// the wrong registers are different numbers, without crossing zero.
	if v < 0 {
		return v - i
	}
	return v + i
}

// effectSwiftExpr renders the Swift side of a differential row for a binding
// whose answer is an effect: whether it threw, and what it wrote back through
// an inout address.
//
// It is a closure expression rather than a call because both facts need
// statements. An inout argument needs a var to take the address of, and a
// throw needs a do/catch — and the rendered string is the whole point of the
// comparison: Swift decides what "ok:42" and "threw" mean for this
// declaration, and Go has to arrive at the same string by its own route.
func effectSwiftExpr(bind Binding, row int) string {
	var pre, args, tail strings.Builder
	pre.WriteString("{ () -> String in ")
	tail.WriteString("\"ok")
	for i, s := range bind.ParamShapes {
		if i > 0 {
			args.WriteString(", ")
		}
		lit, _ := sampleShape(s, row, i)
		if bind.Throws && s.kind == shapeScalar && s.goType != "bool" {
			lit = strconv.Itoa(throwSampleInt(row, i))
		}
		spelling := lit
		if bindingInOut(bind, i) {
			fmt.Fprintf(&pre, "var a%d = %s; ", i, lit)
			spelling = fmt.Sprintf("&a%d", i)
			if s.kind == shapeStruct && !s.frozen {
				// Field by field, because the Go side reads the
				// value back through the type's accessors and
				// cannot render a resilient struct whole. The
				// alternative is comparing against Swift's
				// description, which is not part of the ABI.
				for _, f := range s.fields {
					fmt.Fprintf(&tail, ":\\(a%d.%s)", i, f.name)
				}
			} else {
				fmt.Fprintf(&tail, ":\\(a%d)", i)
			}
		}
		if label := bind.Labels[i]; label != "" {
			args.WriteString(label + ": " + spelling)
		} else {
			args.WriteString(spelling)
		}
	}
	call := bind.SwiftName + "(" + args.String() + ")"
	var body strings.Builder
	if bind.Throws {
		body.WriteString("do { ")
		if bind.Result != "" {
			fmt.Fprintf(&body, "let r = try %s; ", call)
		} else {
			fmt.Fprintf(&body, "try %s; ", call)
		}
	} else if bind.Result != "" {
		fmt.Fprintf(&body, "let r = %s; ", call)
	} else {
		fmt.Fprintf(&body, "%s; ", call)
	}
	if bind.Result != "" {
		tail.WriteString(":\\(r)")
	}
	tail.WriteString("\"")
	fmt.Fprintf(&body, "return %s", tail.String())
	if bind.Throws {
		body.WriteString(" } catch { return \"threw\" }")
	}
	return pre.String() + body.String() + " }()"
}

// bindingIsEffect reports whether a binding's differential answer is an effect
// rather than a plain value.
func bindingIsEffect(bind Binding) bool {
	if bind.Throws || bind.Result == "" {
		return true
	}
	for _, io := range bind.InOut {
		if io {
			return true
		}
	}
	return false
}

// sampleShape renders one argument's sample value as a Swift literal and a
// Go literal for the same row. A resilient struct parameter is rendered by
// the binding's verify helper, whose arguments are the struct's field values;
// sampleArgs returns the field values and the caller routes them through the
// helper.
func sampleShape(s shape, row, i int) (swift, goLit string) {
	switch s.kind {
	case shapeScalar:
		if s.goType == "bool" {
			b := sampleBool(row, i)
			return strconv.FormatBool(b), strconv.FormatBool(b)
		}
		v := sampleInt(row, i)
		return strconv.Itoa(v), strconv.Itoa(v)
	case shapeDouble:
		return sampleFloat(row, i), sampleGoFloat(row, i)
	case shapeFloat:
		v := sampleFloat(row, i)
		return "Float(" + v + ")", "float32(" + sampleGoFloat(row, i) + ")"
	case shapeSubword:
		v := sampleInt(row, i)
		return s.swift + "(" + strconv.Itoa(v) + ")", s.goType + "(" + strconv.Itoa(v) + ")"
	case shapeVector:
		// Each lane gets its own sample so that a lane delivered to the
		// wrong half of the register is a wrong number, not the same one.
		var sw, gc []string
		for lane := 0; lane < 4; lane++ {
			s, g := sampleFloatLane(row, i*4+lane)
			sw = append(sw, s)
			gc = append(gc, g)
		}
		return "SIMD4<Float>(" + strings.Join(sw, ", ") + ")",
			"[4]float32{" + strings.Join(gc, ", ") + "}"
	case shapeArray:
		// The lengths run 0 through 3 across the rows, so the empty
		// Array — which is Swift's shared singleton rather than an
		// allocation — is compared as well as the allocating cases.
		n := (row + i) % 4
		var sw, gc []string
		for k := 0; k < n; k++ {
			es, eg := sampleArrayElement(s.elems[0], row, i, k)
			sw = append(sw, es)
			gc = append(gc, eg)
		}
		if s.variadic {
			// A variadic takes its elements loose: f(1, 2, 3),
			// never f([1, 2, 3]), which does not compile.
			return strings.Join(sw, ", "),
				s.goType + "{" + strings.Join(gc, ", ") + "}"
		}
		return "[" + strings.Join(sw, ", ") + "]",
			s.goType + "{" + strings.Join(gc, ", ") + "}"
	case shapeClosure:
		// The body differs by row and by position, so a binding that
		// lends the wrong loan, or the same loan twice, computes with
		// the wrong one. Swift's &* and &+ wrap, which is what Go's
		// arithmetic does, so the two sides agree on overflow too.
		m, a := 3+row, 7+i
		return fmt.Sprintf("{ x in x &* %d &+ %d }", m, a),
			fmt.Sprintf("func(x int) int { return x*%d + %d }", m, a)
	case shapeEscaping:
		// The Swift side is a closure literal, as it is for a
		// nonescaping one; the Go side is a callback value, because
		// that is what the generated signature takes. The helper is
		// emitted into the generated test file and registers the
		// callback with the handle, which revokes it at Close.
		m, a := 3+row, 7+i
		if s.callbackFunc == "func() int" {
			return fmt.Sprintf("{ %d }", m*1000+a),
				fmt.Sprintf("sample%s(func() int { return %d })", callbackTypeName(s), m*1000+a)
		}
		if s.callbackFunc == "func() string" {
			v := sampleString(row, i)
			return "{ " + swiftStringLiteral(v) + " }",
				fmt.Sprintf("sample%s(func() string { return %s })", callbackTypeName(s), strconv.Quote(v))
		}
		if s.callbackFunc == "func(string)" {
			return "{ _ in }",
				fmt.Sprintf("sample%s(func(string) {})", callbackTypeName(s))
		}
		return fmt.Sprintf("{ x in x &* %d &+ %d }", m, a),
			fmt.Sprintf("sample%s(func(x int) int { return x*%d + %d })", callbackTypeName(s), m, a)
	case shapeBlock:
		// Swift writes a block argument as an ordinary closure literal
		// and converts it at the call site, so the Swift side of the
		// row is spelled exactly as the closure tiers are; what differs
		// is the object the Go side builds. The body varies by row and
		// by position, so a binding that passed the wrong block, or the
		// same block twice, computes with the wrong one.
		m, a := 3+row, 7+i
		return fmt.Sprintf("{ x in x &* %d &+ %d }", m, a),
			fmt.Sprintf("sample%s(func(x int) int { return x*%d + %d })", blockTypeName(s), m, a)
	case shapeString:
		v := sampleString(row, i)
		// The same bytes on both sides: Swift source is UTF-8, so the
		// literal is written out as it is, and strconv.Quote escapes
		// the non-ASCII scalars into the identical Go bytes.
		return swiftStringLiteral(v), strconv.Quote(v)
	case shapeEnum:
		// Every case is reached across the rows, so a tag read from the
		// wrong byte or offset by one is a different case.
		c := s.enumCases[row%len(s.enumCases)]
		return s.enumName + "." + c, s.goType + exportName(c)
	case shapeOptional:
		// Three of every four rows are .some and one is .none, so a
		// binding that confuses the two is wrong on some row whichever
		// way it confuses them, and the .some rows still reach every
		// case of an enum payload.
		if (row+i)%4 == 3 {
			return "nil", s.goType + "{}"
		}
		sw, gc := sampleShape(s.elems[0], row, i)
		return sw, s.goType + "{Value: " + gc + ", Some: true}"
	case shapeDictionary:
		return sampleDictionary(s, row, i)
	case shapeSet:
		return sampleSet(s, row, i)
	case shapeStruct:
		if s.ownedEnum != "" {
			return ownedEnumSample(s, row, i)
		}
		if !s.frozen {
			// The Swift side constructs the value; the Go side routes the
			// same field values through the verify helper.
			return structSwiftLiteral(s, row), structGoFields(s, row, i)
		}
		return structSwiftLiteral(s, row), structGoLiteral(s, row, i)
	}
	return "0", "0"
}

// hashedCounts is how many distinct entries each row's hashed collection
// holds. Row 0 is empty, because an empty collection is the one the array
// intrinsic answers with a shared singleton rather than a buffer.
var hashedCounts = [sampleRows]int{0, 1, 2, 3, 2, 3}

// sampleDictionary renders a Dictionary argument. The keys are distinct: a
// dictionary literal with a repeated key does not replace the value, it traps,
// so a duplicate belongs in the Set rows and in b3dxUpsertCount rather than
// here.
func sampleDictionary(s shape, row, pos int) (swift, goLit string) {
	n := hashedCounts[row]
	if n == 0 {
		return "[:]", s.goType + "{}"
	}
	var sw, gc []string
	for j := 0; j < n; j++ {
		ks, kg := hashedKeySample(s.elems[0], row, pos, j)
		vs, vg := hashedValueSample(s.elems[1], row, pos, j)
		sw = append(sw, ks+": "+vs)
		gc = append(gc, kg+": "+vg)
	}
	return "[" + strings.Join(sw, ", ") + "]",
		s.goType + "{" + strings.Join(gc, ", ") + "}"
}

// sampleSet renders a Set argument. Every non-empty row repeats its first
// element, so the differential itself asks Swift what an equal element does to
// the count. A row of distinct elements alone would pass against a lowering
// that appended, which is the wrong implementation this repetition catches.
func sampleSet(s shape, row, pos int) (swift, goLit string) {
	n := hashedCounts[row]
	if n == 0 {
		return "[]", s.goType + "{}"
	}
	var sw, gc []string
	for j := 0; j < n; j++ {
		es, eg := hashedKeySample(s.elems[0], row, pos, j)
		sw = append(sw, es)
		gc = append(gc, eg)
	}
	sw = append(sw, sw[0])
	gc = append(gc, gc[0])
	return "[" + strings.Join(sw, ", ") + "]",
		s.goType + "{" + strings.Join(gc, ", ") + "}"
}

// hashedKeySample is entry j's key or element. Row 3 makes its last String
// long enough to be heap-backed, so the rows cover both String storage forms.
func hashedKeySample(s shape, row, pos, j int) (swift, goLit string) {
	if s.kind == shapeString {
		text := fmt.Sprintf("k%d-%d", pos, j)
		if row == 3 && j == hashedCounts[row]-1 {
			text = fmt.Sprintf("a key %d-%d comfortably past the inline limit", pos, j)
		}
		return swiftStringLiteral(text), strconv.Quote(text)
	}
	v := strconv.Itoa(100*pos + 3*j + row)
	return v, v
}

// hashedValueSample is entry j's value.
func hashedValueSample(s shape, row, pos, j int) (swift, goLit string) {
	switch s.kind {
	case shapeString:
		text := fmt.Sprintf("v%d-%d-%d", pos, row, j)
		return swiftStringLiteral(text), strconv.Quote(text)
	case shapeDouble:
		// Plain finite values: a Dictionary's value is only ever compared
		// through a lookup here, and infinity and NaN belong to the rows
		// that measure Double itself.
		v := strconv.FormatFloat(1.5+float64(j)+float64(row)/4, 'f', -1, 64)
		return v, v
	default:
		v := strconv.Itoa(1000*pos + 11*j + row)
		return v, v
	}
}

// sampleArrayElement renders element k of the Array at parameter position i in
// row r, as a Swift literal and as a Go literal for the same value.
//
// The values vary with k so that an element written at the wrong stride, or
// read back from the wrong offset, is a different number rather than the same
// one repeated. Infinities and NaN are left to the scalar rows: what an Array
// turns on is the buffer, not the encoding of one float.
func sampleArrayElement(e shape, row, i, k int) (swift, goLit string) {
	switch e.kind {
	case shapeDouble:
		v := 1.25 + float64(k)/4
		if row%2 == 1 {
			v = -v
		}
		lit := strconv.FormatFloat(v, 'f', -1, 64)
		return lit, lit
	case shapeFloat:
		v := float32(1.5 + float64(k)/4)
		if row%2 == 1 {
			v = -v
		}
		lit := strconv.FormatFloat(float64(v), 'f', -1, 32)
		return "Float(" + lit + ")", "float32(" + lit + ")"
	default:
		v := sampleInt(row, i) + 11*k
		return strconv.Itoa(v), strconv.Itoa(v)
	}
}

// structSwiftLiteral renders a struct value as Swift constructs it:
// TypeName(field: value, ...).
func structSwiftLiteral(s shape, row int) string {
	var parts []string
	for _, f := range s.fields {
		parts = append(parts, f.name+": "+structFieldSample(f, row))
	}
	return s.structName + "(" + strings.Join(parts, ", ") + ")"
}

// structGoLiteral renders a frozen struct value as a Go composite literal.
func structGoLiteral(s shape, row, pos int) string {
	var parts []string
	for _, f := range s.fields {
		parts = append(parts, exportName(f.name)+": "+structFieldSample(f, row))
	}
	return s.structName + "{" + strings.Join(parts, ", ") + "}"
}

// structGoFields renders the field values of a struct parameter, used as the
// arguments of a verify helper that constructs the value through its
// initializer.
func structGoFields(s shape, row, pos int) string {
	var parts []string
	for _, f := range s.fields {
		parts = append(parts, structFieldSample(f, row))
	}
	return strings.Join(parts, ", ")
}

// structFieldSample is the sample value for one stored field.
func structFieldSample(f structField, row int) string {
	v := sampleInt(row, f.offset/8)
	if f.goType != "int" {
		return f.goType + "(" + strconv.Itoa(v) + ")"
	}
	return strconv.Itoa(v)
}

// stringSlice renders a []string as a Go composite literal, using nil for an
// empty one so that gofmt has nothing to complain about.
func stringSlice(in []string) string {
	if len(in) == 0 {
		return "nil"
	}
	var b strings.Builder
	b.WriteString("[]string{")
	for i, s := range in {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%q", s)
	}
	b.WriteString("}")
	return b.String()
}

// asyncSwiftExpr renders the Swift side of a differential row for an async
// binding.
//
// It is a closure expression for the reason effectSwiftExpr is: a throwing
// async call needs a do/catch, and the rendered string is the comparison.
// Swift decides what "ok:22" and "threw" mean for this declaration, and Go has
// to arrive at the same string by its own route -- through a task it created,
// a frame it allocated, and a resume funclet it wrote.
func asyncSwiftExpr(bind Binding, row int) string {
	var args strings.Builder
	for i, s := range bind.ParamShapes {
		if i > 0 {
			args.WriteString(", ")
		}
		lit, _ := sampleShape(s, row, i)
		if bind.Throws {
			lit = strconv.Itoa(throwSampleInt(row, i))
		}
		if label := bind.Labels[i]; label != "" {
			args.WriteString(label + ": " + lit)
		} else {
			args.WriteString(lit)
		}
	}
	call := bind.SwiftName + "(" + args.String() + ")"
	if bind.AsyncStatic {
		// A static member is written on its type, module-qualified, so
		// the expectation names the same declaration the symbol does.
		call = bind.SwiftReceiver + "." + call
	}
	// What the two sides compare for an indirect result is one of the
	// value's own properties. A resilient struct has no printed form Go
	// could reproduce and no layout Go is entitled to decode, so Swift
	// reads the property on both sides: here directly, and on the Go side
	// through the same getter on the buffer this package owns.
	read := "\\(r)"
	if len(bind.AsyncWitnessSwift) > 0 {
		var parts []string
		for _, p := range bind.AsyncWitnessSwift {
			parts = append(parts, "\\(r."+p+")")
		}
		read = strings.Join(parts, "|")
	}
	if bind.Throws {
		return "await { () async -> String in do { let r = try await " + call +
			"; return \"ok:" + read + "\" } catch { return \"threw\" } }()"
	}
	return "await { () async -> String in let r = await " + call + "; return \"ok:" + read + "\" }()"
}

// emitAsyncVerifyHelper writes the Go side of an async differential row.
//
// A Swift throw becomes the string "threw" and nothing else does, for the
// reason emitEffectVerifyHelper gives: any other error is a handle, plan or
// task failure, which is a bug in the generator rather than an answer this row
// is entitled to render, and turning it into "threw" would let a binding that
// never ran agree with a Swift expression that threw.
func emitAsyncVerifyHelper(b *bytes.Buffer, bind Binding) {
	fmt.Fprintf(b, "func swiftVerify%s(", bind.GoName)
	for i, t := range bind.Params {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "a%d %s", i, t)
	}
	b.WriteString(") string {\n")
	var args []string
	for i := range bind.Params {
		args = append(args, fmt.Sprintf("a%d", i))
	}
	call := "context.Background()"
	if len(args) > 0 {
		call += ", " + strings.Join(args, ", ")
	}
	fmt.Fprintf(b, "\tgot, err := lib.%s(%s)\n", bind.GoName, call)
	b.WriteString("\tif err != nil {\n")
	if bind.Throws {
		b.WriteString("\t\tvar thrown *swiftruntime.SwiftError\n")
		b.WriteString("\t\tif !errors.As(err, &thrown) { panic(err) }\n")
		b.WriteString("\t\treturn \"threw\"\n")
	} else {
		b.WriteString("\t\tpanic(err)\n")
	}
	b.WriteString("\t}\n")
	if len(bind.AsyncWitnessGo) > 0 {
		// The value the buffer holds, read back by Swift through the
		// type's own property, and then destroyed through the type's
		// own witness. Dropping it instead would leak the buffer, and
		// a differential row is run six times.
		var parts []string
		for i, name := range bind.AsyncWitnessGo {
			fmt.Fprintf(b, "\tv%d, err := got.%s()\n\tif err != nil { panic(err) }\n", i, name)
			parts = append(parts, fmt.Sprintf("fmt.Sprint(v%d)", i))
		}
		b.WriteString("\tif err := got.Close(); err != nil { panic(err) }\n")
		fmt.Fprintf(b, "\treturn \"ok:\" + %s\n}\n\n", strings.Join(parts, ` + "|" + `))
		return
	}
	b.WriteString("\treturn \"ok:\" + fmt.Sprint(got)\n}\n\n")
}

// receiverSelfOptionalIndex is the position of an initializer parameter
// carrying an Optional of the receiver's own type, and whether there is one.
func receiverSelfOptionalIndex(params []string, goName string) (int, bool) {
	for i, t := range params {
		if t == "*"+goName {
			return i, true
		}
	}
	return 0, false
}

// receiverBaseValueText is the base value the .some rows carry. It is a
// DIRECTORY and it is distinct from every path row, because relativeString and
// relativePath differ from absoluteString only when the base is a different
// string from the path; a base equal to a path row would make those two
// comparisons stop depending on the base.
const receiverBaseValueText = "/base/"

// receiverSampleRelativeText is the sample String at position i of row row for
// an initializer that also takes a base value.
//
// The paths are RELATIVE, and that is load-bearing rather than cosmetic.
// Measured with swiftc: Foundation's URL(fileURLWithPath:relativeTo:) IGNORES
// the base when the path is absolute. Every one of the eight bound properties
// of
//
//	URL(fileURLWithPath: "/tmp/swiftgo-v1", relativeTo: URL(fileURLWithPath: "/base/"))
//
// equals the same property with relativeTo: nil. A schedule of absolute paths
// would therefore agree with Swift whatever the base argument did, including
// not arriving at all, so it would measure nothing about this parameter.
//
// A relative path with no base resolves against the process's current
// directory, and both sides resolve it in the same directory: the oracle
// binary is run with the test's working directory, which is the generated
// package's own.
//
// The rows differ in depth, in extension and in whether the last component is
// empty, as the absolute schedule's do.
func receiverSampleRelativeText(row, i int) string {
	switch row % 4 {
	case 0:
		return "swiftgo-v1"
	case 1:
		return "share/a long component name/file.txt"
	case 2:
		return "private/var/tmp/"
	default:
		return strconv.Itoa(1000*i+row) + "/leaf.dat"
	}
}

// receiverBaseSample is the sample schedule for an initializer that takes an
// Optional of the receiver's own type: one value of that type for the call to
// resolve against, or .none.
//
// Three rows in four are .some and one is .none, the schedule
// receiverSampleOptionalInt uses, so a binding that confuses the two is wrong
// on some row whichever way it confuses them. The .some value is built through
// the SAME initializer under measurement with a .none base, on both sides, so
// the row compares one value against itself rather than two spellings of a
// base.
func (g *Generator) receiverBaseSample(receiver ReceiverBinding, row, pos int) (string, string) {
	typ := receiver.InitParams[pos]
	switch typ {
	case "*" + receiver.GoName:
		if (row+pos)%4 == 3 {
			return "nil", "nil"
		}
		return g.receiverBaseSwiftExpr(receiver), receiverBaseGoName(receiver) + "()"
	case "string":
		s := receiverSampleRelativeText(row, pos)
		return swiftStringLiteral(s), strconv.Quote(s)
	case "*Data":
		s := urlDataRepresentationText(row)
		return urlDataSwiftExpr(s), urlDataGoExpr(s)
	}
	if swift, goExpr, ok := g.ownedEnumReceiverSample(typ, row, pos); ok {
		return swift, goExpr
	}
	return receiverSampleSwift(typ, row, pos), receiverSampleGo(typ, row, pos)
}

// receiverBaseSwiftExpr is the Swift spelling of the base value: the
// receiver's own initializer over the base path and a .none base.
func (g *Generator) receiverBaseSwiftExpr(receiver ReceiverBinding) string {
	if receiver.init != nil && receiver.init.templateVariables {
		return g.receiverSwiftExpr(receiver, g.receiverSwiftArgs(receiver, 0))
	}
	var out []string
	for i, label := range receiver.InitLabels {
		var lit string
		switch typ := receiver.InitParams[i]; typ {
		case "*" + receiver.GoName:
			lit = "nil"
		case "string":
			lit = swiftStringLiteral(receiverBaseValueText)
		case "*Data":
			lit = urlDataSwiftExpr(receiverBaseValueText)
		default:
			if swift, _, ok := g.ownedEnumReceiverSample(typ, 0, i); ok {
				lit = swift
			} else {
				lit = receiverSampleSwift(typ, 0, i)
			}
		}
		if label != "" {
			lit = label + ": " + lit
		}
		out = append(out, lit)
	}
	return g.receiverSwiftExpr(receiver, strings.Join(out, ", "))
}

// receiverBaseGoName is the generated helper that builds the base value in Go.
func receiverBaseGoName(receiver ReceiverBinding) string {
	return "sampleBase" + receiver.GoName + receiver.arm
}

// emitReceiverBaseSample writes the Go helper the .some rows call. It builds
// the base through the receiver's own constructor with a .none base, which is
// the same expression receiverBaseSwiftExpr writes for Swift.
func (g *Generator) emitReceiverBaseSample(b *bytes.Buffer, receiver ReceiverBinding) {
	if receiver.init != nil && receiver.init.templateVariables {
		fmt.Fprintf(b, "func %s() *URL {\n", receiverBaseGoName(receiver))
		for i := range receiver.InitParams {
			_, arg := g.receiverSample(receiver, 0, i)
			fmt.Fprintf(b, "a%d:=%s\n", i, arg)
		}
		fmt.Fprintf(b, "v,err:=lib.%s(a0,a1);if err!=nil{panic(err)}\n", receiver.primaryConstructor())
		emitCloseValueArgs(b, receiver, receiver.InitParams, "a")
		b.WriteString("return v\n}\n\n")
		return
	}

	if receiver.init != nil && (receiver.init.fileSystemRepresentation || receiver.init.searchPath) {
		return
	}
	fmt.Fprintf(b, "// %s builds the base value the differential's .some rows carry.\n", receiverBaseGoName(receiver))
	fmt.Fprintf(b, "func %s() *%s {\n", receiverBaseGoName(receiver), receiver.GoName)
	// An owned enum argument is a value the caller owns. The initializer
	// copies it, so it is closed here after the call; left inline, its
	// storage stayed pinned until a finalizer found the leak and panicked.
	args := make([]string, len(receiver.InitParams))
	for i, typ := range receiver.InitParams {
		switch typ {
		case "*" + receiver.GoName:
			args[i] = "nil"
		case "string":
			args[i] = strconv.Quote(receiverBaseValueText)
		case "*Data":
			args[i] = fmt.Sprintf("a%d", i)
			fmt.Fprintf(b, "\ta%d := %s\n", i, urlDataGoExpr(receiverBaseValueText))
			fmt.Fprintf(b, "\tdefer func() {\n\t\tif err := a%d.Close(); err != nil {\n\t\t\tpanic(err)\n\t\t}\n\t}()\n", i)
		default:
			if _, goExpr, ok := g.ownedEnumReceiverSample(typ, 0, i); ok {
				args[i] = fmt.Sprintf("a%d", i)
				fmt.Fprintf(b, "\ta%d := %s\n", i, goExpr)
				fmt.Fprintf(b, "\tdefer func() {\n\t\tif err := a%d.Close(); err != nil {\n\t\t\tpanic(err)\n\t\t}\n\t}()\n", i)
				continue
			}
			args[i] = receiverSampleGo(typ, 0, i)
		}
	}
	fmt.Fprintf(b, "\tv, err := lib.%s(", receiver.primaryConstructor())
	b.WriteString(strings.Join(args, ", "))
	b.WriteString(")\n\tif err != nil { panic(err) }\n\treturn v\n}\n\n")
}
