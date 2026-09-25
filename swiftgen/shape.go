package swiftgen

import (
	"fmt"
	"strings"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// shapeKind is the ABI lowering class of one Swift parameter or result type.
// Each class has one measured convention for where its bits travel; the plan
// records the placement and the generated code packs and unpacks the value.
type shapeKind int

const (
	shapeScalar       shapeKind = iota // Int or Bool: one general-purpose word
	shapeDouble                        // Double: one 64-bit floating-point word
	shapeFloat                         // Float: one 32-bit floating-point value
	shapeSubword                       // Int8, Int16 or Int32: one word, value in the low bits
	shapeTuple                         // (T, ...): consecutive words of one register file
	shapeStruct                        // a struct value: frozen words, or a pointer to a buffer
	shapeVector                        // SIMD4<Float>: one whole 128-bit vector register
	shapeEnum                          // a frozen no-payload enum: one word holding the case index
	shapeOptional                      // T?: a single-payload enum, in spare bits or with a tag word
	shapeString                        // String: two integer words, +0 in and +1 out
	shapeDictionary                    // [K : V]: one integer word holding a bridge object
	shapeSet                           // Set<E>: one integer word holding a bridge object
	shapeArray                         // [T]: one integer word addressing a heap buffer, +0 in and +1 out
	shapeClosure                       // a nonescaping (Int) -> Int: two integer words, function then context
	shapeEscaping                      // an @escaping closure: the same two words, over a reference-counted context
	shapeBlock                         // a @convention(block) closure: one word, a fabricated Objective-C block
	shapeExistential                   // any P: one integer word addressing a 40-byte container, +0 in and +1 out
	shapeOpaque                        // some P: an indirect result written into a buffer the underlying type's VWT sizes
	shapeClassRef                      // a reference to a class instance: one integer word, +1 out
	shapeObjCDelegate                  // any P for an @objc protocol: one integer word, a Go-realized Objective-C object
)

// structField is one scalar used to construct and observe a struct value. For
// a frozen struct, offset is also its byte offset in the public layout. A
// resilient struct has no public field layout; its fields are replaced during
// parameter admission by the matching initializer and accessor surface.
type structField struct {
	name   string
	width  int // 1, 2, 4 or 8
	offset int
	goType string // int, int8, int16, int32
}

// shape describes the ABI lowering of one type: the register class, the byte
// width of the value or of each word, how many consecutive words it occupies,
// the Go type that stands for it in generated signatures, and — for a tuple
// or a struct — the element facts the generated code packs and unpacks.
type shape struct {
	kind   shapeKind
	width  int // byte width of one word, or of the packed value (1/2/4/8/16)
	align  int // byte alignment
	words  int // consecutive register words occupied
	file   swiftcall.Kind
	goType string
	// swift is the canonical Swift type spelling, used to render the Swift
	// side of a differential case.
	swift string
	// tuple: element shapes in order.
	elems []shape
	// struct value: the Swift type name and its stored-field layout.
	structName string
	fields     []structField
	frozen     bool
	// enum: the Go type name and the case names in declaration order. The
	// tag a case travels as is its index here, not its raw value.
	enumName  string
	enumCases []string
	// optional: elems[0] is the payload shape. noneTag is the word value
	// .none travels as, and spare says whether that value is an extra
	// inhabitant of the payload — a spare-bit optional is one word, a
	// tag-word one is the payload word followed by a tag word.
	noneTag int
	spare   bool
	// tagByte is set for a packed optional: one integer word carrying a
	// payload narrower than the word in its low bytes and the tag in the
	// byte at this index (Float? carries the Float's bits in the low four
	// bytes and the tag in byte 4). Zero means the optional is not packed.
	tagByte int
	// array: elems[0] is the element shape and elemMangled is the runtime
	// mangled name of the element type, which the generated package hands
	// to swiftarray to resolve the element and Array metadata.
	elemMangled string
	// callbackFunc is the Go func type an escaping callback wraps, the
	// argument the generated constructor takes.
	callbackFunc string
	// existential: the protocol's module-qualified spelling, and the
	// runtime mangled name of the existential type, which the generated
	// package hands to swiftexistential to resolve the container's own
	// metadata and value witnesses.
	protoName    string
	existMangled string
	// delegate: the requirements a Go-realized Objective-C class must
	// answer, in the protocol's printed order.
	delegate []delegateMethod
	// ownedEnum names, module-relative, the resilient enum an owned-enum
	// parameter carries; see [Generator.ownedEnumFor]. Such a shape is a
	// non-frozen shapeStruct in every other respect -- the address of
	// storage the wrapper owns -- and enumCases lists the cases its
	// factories build.
	ownedEnum string
	// variadic marks an Array the declaration spells T... rather than [T].
	// The value and its lowering are the Array's; what differs is the
	// mangling, which swiftmangle writes from the parameter spelling, and
	// the Swift call syntax, which takes the elements loose.
	variadic bool
}

// scalarShape returns the shape of a scalar Swift type, or ok=false for a
// type that has no measured lowering.
func scalarShape(typ string) (shape, bool) {
	switch typ {
	case "Swift.Int", "Int":
		return shape{kind: shapeScalar, width: 8, align: 8, words: 1, file: swiftcall.KindInt, goType: "int", swift: "Int"}, true
	case "Swift.Bool", "Bool":
		return shape{kind: shapeScalar, width: 8, align: 8, words: 1, file: swiftcall.KindInt, goType: "bool", swift: "Bool"}, true
	case "Swift.Double", "Double", "CoreFoundation.CGFloat", "CoreGraphics.CGFloat", "CGFloat":
		return shape{kind: shapeDouble, width: 8, align: 8, words: 1, file: swiftcall.KindFloat, goType: "float64", swift: "Double"}, true
	case "Swift.Float", "Float":
		return shape{kind: shapeFloat, width: 4, align: 4, words: 1, file: swiftcall.KindFloat, goType: "float32", swift: "Float"}, true
	case "Swift.Int8", "Int8":
		return shape{kind: shapeSubword, width: 1, align: 1, words: 1, file: swiftcall.KindInt, goType: "int8", swift: "Int8"}, true
	case "Swift.Int16", "Int16":
		return shape{kind: shapeSubword, width: 2, align: 2, words: 1, file: swiftcall.KindInt, goType: "int16", swift: "Int16"}, true
	case "Swift.Int32", "Int32":
		return shape{kind: shapeSubword, width: 4, align: 4, words: 1, file: swiftcall.KindInt, goType: "int32", swift: "Int32"}, true
	case "Swift.Int64", "Int64":
		return shape{kind: shapeScalar, width: 8, align: 8, words: 1, file: swiftcall.KindInt, goType: "int64", swift: "Int64"}, true
	case "Swift.UInt64", "UInt64":
		// The unsigned width the optional lowering needs, and only
		// that one. UInt64 fills its word exactly as Int64 does --
		// MemoryLayout says size 8, stride 8, align 8 for both -- so
		// what separates them is the Go type the payload is read into
		// and not the register it arrives in. The narrower unsigned
		// widths are absent because no declaration names one through
		// a shape swiftmangle can spell; see stdlibNominals.
		return shape{kind: shapeScalar, width: 8, align: 8, words: 1, file: swiftcall.KindInt, goType: "uint64", swift: "UInt64"}, true
	case "Swift.String", "String":
		// Measured against a probe compiled the way the fixture is: a
		// String occupies two consecutive integer registers, the count
		// and flags word first and the object word second, and the
		// pair is one argument — mixString(Int, String, Int) is x0,
		// x1+x2, x3.
		return shape{kind: shapeString, width: 8, align: 8, words: 2, file: swiftcall.KindInt, goType: "string", swift: "String"}, true
	case "Swift.SIMD4<Swift.Float>", "SIMD4<Float>":
		// Measured against the fixture: the value fills one v register,
		// lane 0 in the low 32 bits of the low half and lane 3 in the high
		// 32 bits of the high half.
		return shape{kind: shapeVector, width: 16, align: 16, words: 1, file: swiftcall.KindVector, goType: "[4]float32", swift: "SIMD4<Float>"}, true
	}
	return shape{}, false
}

// paramShapeOf classifies a parameter. It differs from [Generator.shapeOf] in
// admitting the function types C1a and C2c measured, which only a parameter
// may be: a closure result would have to be invoked after the call returns,
// which is escaping, and a closure inside a tuple or an Array travels in a
// buffer whose ownership is unmeasured.
//
// An @escaping parameter is answered by the escaping rules alone. Every other
// function type it may be spelled with is refused by name rather than by the
// generic lowering message, so a caller passing a shape C2c did not measure is
// told what the escaping path does measure.
func (g *Generator) paramShapeOf(p swiftinterface.Param) (shape, string) {
	// The convention is answered before the escape kind, because it is the
	// more fundamental fact: a block is one pointer to an object whose
	// lifetime the Objective-C runtime owns, whether or not the callee may
	// store it, and describing it with the two words a thick Swift closure
	// travels in would put a context word in a register the callee reads
	// as the next argument.
	if s, ok := blockShape(p.Type); ok {
		return s, ""
	}
	if isBlockType(p.Type) {
		return shape{}, "objc block of an unmeasured shape; D2b-2 measures @convention(block) (Int) -> Int"
	}
	if p.Escaping {
		if s, ok := escapingClosureShape(p.Type); ok {
			return s, ""
		}
		if isFunctionType(p.Type) {
			return shape{}, "escaping closure of an unmeasured shape; C2c measures () -> Int and (Int) -> Int"
		}
	}
	if s, ok := closureShape(p.Type); ok {
		return s, ""
	}
	if e, ok := g.ownedEnumFor(p.Type); ok {
		return e.paramShape(p.Type), ""
	}
	s, reason := g.shapeOf(p.Type)
	if reason == "" && s.kind == shapeArray && s.elems[0].kind == shapeString {
		// The return of one is measured; its passing is not. Reading a
		// Swift-built buffer takes each element at +0 and copies it;
		// BUILDING one means constructing every element's storage into
		// a buffer the callee borrows at +0, and who owns those
		// elements when the call returns is not something anything here
		// has watched. emitArrayElementStore would write a Go string
		// header into Swift's buffer, which is not a String.
		//
		// The sentence is the one arrayShape refused the whole shape
		// with before the result direction was measured, unchanged, so
		// that cmd/sdkcensus classifies the parameter refusal under the
		// rule already written for it.
		return shape{}, "array of String: each element carries its own storage and ownership, which is unmeasured inside a buffer"
	}
	if reason == "" && s.kind == shapeStruct && s.file == swiftcall.KindFloat {
		// The return of one is measured; its passing is not. A struct
		// of two Doubles presumably takes d0 and d1 the way it is
		// returned in them, but nothing here has watched a callee read
		// them, and a guess in the argument path is a call made with
		// the wrong values in the wrong registers.
		return shape{}, fmt.Sprintf("frozen struct %s is all floating-point; as a parameter it would travel in the d registers, which is unmeasured (only its return in d0 and d1 is measured)", s.structName)
	}
	return s, reason
}

// isFunctionType reports whether a spelling is a Swift function type. An
// arrow anywhere in the canonical spelling counts, so a closure nested in a
// tuple or a container is caught along with a bare one; @escaping can only be
// written on a function type, so a parameter carrying it and an arrow is an
// escaping closure of some shape.
func isFunctionType(typ string) bool {
	return strings.Contains(swiftinterface.CanonicalTypeSpelling(typ), "->")
}

// closureShape returns the shape of the one function type C1a measured: a
// nonescaping (Int) -> Int.
//
// Measured on darwin/arm64 against a resilient build: the value is two
// consecutive integer words, the invocation function pointer first and the
// context second, and the invocation function reads the context from x20. See
// the swiftclosure package doc for the disassembly.
func closureShape(typ string) (shape, bool) {
	switch strings.TrimSpace(swiftinterface.CanonicalTypeSpelling(typ)) {
	case "(Swift.Int) -> Swift.Int", "(Int) -> Int":
		return shape{
			kind: shapeClosure, width: 8, align: 8, words: 2,
			file: swiftcall.KindInt, goType: "func(int) int",
			swift: "(Int) -> Int",
		}, true
	}
	return shape{}, false
}

// escapingClosureShape returns the shape of an @escaping function parameter,
// for the two Swift types C2c measures.
//
// The two words are the closure's, unchanged: a Swift function value is the
// invocation function pointer and a context whatever its escape kind. What
// differs is the context. A nonescaping callee neither retains nor releases
// it, so C1a lends an integer token; an escaping callee retains it past the
// call, so the context is a reference-counted heap object swiftclosure
// allocates and whose destruction it is told about. The generated Go type is
// therefore not a func: it is a callback value the caller creates on a
// handle, hands to the call, and closes.
func escapingClosureShape(typ string) (shape, bool) {
	var goType, swift, fn string
	switch strings.TrimSpace(swiftinterface.CanonicalTypeSpelling(typ)) {
	case "(Swift.Int) -> Swift.Int", "(Int) -> Int":
		goType, swift, fn = "*CallbackIntInt", "(Int) -> Int", "func(int) int"
	case "() -> Swift.Int", "() -> Int":
		goType, swift, fn = "*CallbackInt", "() -> Int", "func() int"
	case "() -> Swift.String", "() -> String":
		goType, swift, fn = "*CallbackString", "() -> String", "func() string"
	case "(Swift.String) -> Swift.Void", "(String) -> Swift.Void":
		goType, swift, fn = "*CallbackStringVoid", "(String) -> Void", "func(string)"
	default:
		return shape{}, false
	}
	return shape{
		kind: shapeEscaping, width: 8, align: 8, words: 2,
		file: swiftcall.KindInt, goType: goType, swift: swift,
		callbackFunc: fn,
	}, true
}

// isBlockType reports whether a spelling names an Objective-C block. The
// attribute can only be written on a function type, and it is what the
// classifier reads to give the declaration its callback-block verdict, so a
// spelling carrying it is a block whatever else it says.
func isBlockType(typ string) bool {
	return strings.Contains(swiftinterface.CanonicalTypeSpelling(typ), "@convention(block)")
}

// blockShape returns the shape of the one Objective-C block type D2b-2
// measured: (Int) -> Int, escaping or not.
//
// A block is ONE integer word -- the block object -- where a thick Swift
// closure is two. That is the whole difference at the call boundary, and it is
// why the convention has to be read before the escape kind: an @escaping block
// and an @escaping thick closure are spelled almost alike and lower
// differently.
//
// The escape kind does not change the shape and does not change the mangling
// either; measured, @escaping @convention(block) (Int) -> Int and the same
// spelling without @escaping both mangle S3iXB_SitF. What escaping would
// change is the ownership, and the block tier answers that the same way in
// both cases: the object is reference-counted by the Objective-C runtime, the
// caller owns one reference and gives it up at Close, and a callee that
// retained it keeps the object alive past that.
//
// The generated Go type is therefore not a func: it is a value the caller
// creates on a handle, hands to the call, and closes.
func blockShape(typ string) (shape, bool) {
	spelling := strings.TrimSpace(swiftinterface.CanonicalTypeSpelling(typ))
	spelling = strings.TrimSpace(strings.TrimPrefix(spelling, "@escaping "))
	rest, ok := strings.CutPrefix(spelling, "@convention(block) ")
	if !ok {
		return shape{}, false
	}
	switch strings.TrimSpace(rest) {
	case "(Swift.Int) -> Swift.Int", "(Int) -> Int":
	default:
		return shape{}, false
	}
	return shape{
		kind: shapeBlock, width: 8, align: 8, words: 1,
		file: swiftcall.KindInt, goType: "*BlockIntInt",
		swift: "(Int) -> Int", callbackFunc: "func(int) int",
	}, true
}

// isTupleType reports whether a canonical spelling is a parenthesized tuple.
func isTupleType(typ string) bool {
	return strings.HasPrefix(typ, "(") && strings.HasSuffix(typ, ")")
}

// splitTuple splits "(A, B, C)" into its element spellings.
func splitTuple(typ string) []string {
	inner := strings.TrimSpace(typ[1 : len(typ)-1])
	if inner == "" {
		return nil
	}
	var out []string
	depth := 0
	start := 0
	for i, r := range inner {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(inner[start:i]))
				start = i + 1
			}
		}
	}
	out = append(out, strings.TrimSpace(inner[start:]))
	return out
}

// shapeOf classifies a Swift type into its ABI shape. Frozen struct types are
// looked up in the generator's declarations for their stored-field layout; a
// resilient struct is identified without inspecting that private layout and
// travels as an address to Swift-owned storage.
func (g *Generator) shapeOf(typ string) (shape, string) {
	typ = strings.TrimSpace(typ)
	if s, ok := scalarShape(typ); ok {
		return s, ""
	}
	// A value of protocol type. The spelling is unambiguous, so it is read
	// before anything else: nothing else in this function can produce a
	// shape for it, and falling through would refuse it for the wrong
	// reason.
	if proto, ok := strings.CutPrefix(typ, "any "); ok {
		return g.existentialShape(typ, strings.TrimSpace(proto))
	}
	if inner, ok := optionalPayload(typ); ok {
		return g.optionalShape(typ, inner)
	}
	if s, reason, ok := hashedShape(typ); ok {
		return s, reason
	}
	if elem, ok := arrayElement(typ); ok {
		return g.arrayShape(typ, elem)
	}
	// A variadic parameter. Swift builds an Array at the call site and
	// hands the callee that one Array, so the lowering below is the
	// Array's, unchanged. See the B3e brief.
	if elem, ok := swiftmangle.VariadicElement(typ); ok {
		s, reason := g.arrayShape("["+elem+"]", elem)
		if reason != "" {
			return shape{}, "variadic of " + elem + ": " + reason
		}
		s.variadic = true
		return s, ""
	}
	if s, reason, ok := g.enumShape(typ); ok {
		return s, reason
	}
	if isTupleType(typ) {
		parts := splitTuple(typ)
		if len(parts) < 2 || len(parts) > 3 {
			return shape{}, "tuple of " + fmt.Sprint(len(parts)) + " elements has no measured Go lowering"
		}
		var elems []shape
		for _, p := range parts {
			s, reason := g.shapeOf(p)
			if reason != "" {
				return shape{}, "tuple element " + p + ": " + reason
			}
			elems = append(elems, s)
		}
		// All elements must share one register file; a mixed tuple is
		// passed by pointer in a way B2 has not measured for arguments.
		file := elems[0].file
		words := 0
		for _, e := range elems {
			if e.file != file {
				return shape{}, "mixed tuple; B2 measures only homogeneous tuples"
			}
			words += e.words
		}
		return shape{kind: shapeTuple, width: 8, align: 8, words: words, file: file,
			goType: tupleGoType(elems), swift: typ, elems: elems}, ""
	}
	// An erasing box. It is refused before the struct path because that
	// path would decline it for having a field it cannot lay out, which is
	// true and is not the reason: the layout is one word and is known.
	if class, ok := g.erasingBox(typ); ok {
		return shape{}, fmt.Sprintf("%s is an erasing box: a frozen struct whose one stored property is the class reference %s, so the value is returned directly in one register at +1 and nothing here runs the release it owes", typeBaseName(typ), class)
	}
	// A struct value: the layout must come from the interface, so the
	// generator's own declarations are the source of truth.
	if fields, frozen, ok := g.structLayout(typ); ok {
		if !frozen {
			// A resilient struct has no ABI layout: the caller never sees
			// its size or field offsets, and the value travels as a
			// pointer to storage Swift itself initialized. The Go side can
			// only produce that storage through the type's own
			// initializer, which the receiver machinery binds.
			return shape{kind: shapeStruct, width: 8, align: 8, words: 1,
				file: swiftcall.KindInt, goType: "*" + typeBaseName(typ),
				swift: typ, structName: typeBaseName(typ), fields: fields, frozen: false}, ""
		}
		for _, f := range fields {
			if f.width != 8 {
				// A frozen struct's fields are laid out at their own
				// alignment, so a narrow field shares a word with its
				// neighbour. Which half it occupies is a packing rule no
				// fixture here measures, so the value is refused rather
				// than assembled from a guess.
				return shape{}, fmt.Sprintf("frozen struct %s packs field %s into part of a word, which is unmeasured", typeBaseName(typ), f.name)
			}
		}
		last := fields[len(fields)-1]
		words := (last.offset + last.width + 7) / 8
		// The register file is the fields' own. Measured on
		// SwiftUICore.UnitPoint (2026-09-02): a frozen struct of two
		// Doubles is returned in d0 and d1, one field per register, the
		// way a struct of two Ints is returned in x0 and x1. A struct
		// that mixes the two files interleaves them in an order nothing
		// here measured, and a wider all-Double struct has been watched
		// at no width but two.
		file := swiftcall.KindInt
		floats := 0
		for _, f := range fields {
			if f.goType == "float64" {
				floats++
			}
		}
		switch {
		case floats == 0:
		case floats < len(fields):
			return shape{}, fmt.Sprintf("frozen struct %s mixes integer and floating-point fields, which travel in different register files; how the two interleave is unmeasured", typeBaseName(typ))
		case words > 2:
			return shape{}, fmt.Sprintf("frozen struct %s is %d floating-point words; an all-floating-point struct is measured only at two words, returned in d0 and d1", typeBaseName(typ), words)
		default:
			file = swiftcall.KindFloat
		}
		return shape{kind: shapeStruct, width: 8, align: 8, words: words,
			file: file, goType: typeBaseName(typ),
			swift: typ, structName: typeBaseName(typ), fields: fields, frozen: true}, ""
	}
	return shape{}, fmt.Sprintf("type %q has no measured Go lowering", typ)
}

// existentialShape classifies a value of protocol type, "any Module.P".
//
// The one shape admitted is the opaque container: a single protocol of this
// module that is not class-constrained, refines nothing, declares no associated
// type, is not @objc, and has a protocol descriptor in the image. Everything
// else is refused by name, because every one of them is a different container
// and writing the opaque layout into one of the others scribbles past the
// value rather than failing.
//
// The container itself is not described here. Its size and its value witnesses
// come from the existential type's own metadata, which the generated package
// resolves through swiftexistential and which refuses anything that is not the
// forty-byte form. What this function decides is which spellings are allowed
// to get that far.
func (g *Generator) existentialShape(typ, proto string) (shape, string) {
	if strings.Contains(proto, "&") {
		return shape{}, fmt.Sprintf("existential %s is a composition; it carries one witness table per protocol and the order they take in the container is unmeasured", typ)
	}
	i := strings.LastIndex(proto, ".")
	if i <= 0 || i == len(proto)-1 {
		return shape{}, fmt.Sprintf("existential %s does not name a module-qualified protocol", typ)
	}
	module, name := proto[:i], proto[i+1:]
	if module != g.Module {
		return shape{}, fmt.Sprintf("protocol %s is declared in module %s, whose protocol declarations this interface does not print", proto, module)
	}
	p, ok := g.protocolNamed(name)
	if !ok {
		return shape{}, fmt.Sprintf("no protocol declaration of this module names %s", proto)
	}
	if p.ClassConstrained() {
		// Measured, not feared: any swiftfixture.T2axClassOnly is
		// sixteen bytes and any swiftfixture.T2axValue is forty. The
		// class container holds a reference and its witness tables and
		// has no value buffer at all.
		return shape{}, fmt.Sprintf("protocol %s is class-constrained; its existential is a sixteen-byte class container rather than the forty-byte opaque one", proto)
	}
	if len(p.Inherited) > 0 {
		return shape{}, fmt.Sprintf("protocol %s refines %s; a refined protocol's own constraints are not read here, so neither the container's shape nor how many witness tables it carries is known", proto, strings.Join(p.Inherited, ", "))
	}
	if len(p.AssociatedTypes) > 0 {
		// The container is the same forty bytes; what is missing is the
		// associated-type walk, which is not built. Saying the layout is
		// unmeasured would be false.
		return shape{}, fmt.Sprintf("protocol %s has associated type %s; the container is the same size and nothing here derives the associated type, which needs the associated-type walk", proto, strings.Join(p.AssociatedTypes, ", "))
	}
	if p.HasAttribute("@objc") {
		// An @objc protocol's existential is not a container and never
		// reaches the descriptor probe below: it is a bare object
		// reference, which the delegate route answers by realizing the
		// object from Go. A protocol whose requirements that route has
		// not measured keeps a refusal, narrowed to say which.
		return g.objcDelegateShape(typ, proto, module, name, p)
	}
	// The existential's runtime name and the protocol's descriptor symbol are
	// written from the same two identifiers, so they succeed and fail
	// together and share one refusal. The existential's is written first
	// because it is the stricter of the two: it also turns away the standard
	// library, whose protocols are spelled with abbreviations and whose
	// existential form nothing here has measured.
	mangled, err := swiftmangle.MangleExistentialType(module, name)
	if err != nil {
		return shape{}, fmt.Sprintf("existential %s cannot be mangled: %v", typ, err)
	}
	descriptor, err := swiftmangle.MangleProtocolDescriptor(module, name)
	if err != nil {
		return shape{}, fmt.Sprintf("existential %s cannot be mangled: %v", typ, err)
	}
	if err := g.Probe(descriptor); err != nil {
		// A marker protocol emits no descriptor at all, so there is no
		// conformance to find and no witness table to carry. This is the
		// measurement, not a reading of the source: @_marker is an
		// attribute the interface happens to print, and the image is
		// what settles it.
		// The probe's error is deliberately not quoted: it names the
		// image handle, whose address differs from run to run, and this
		// string is a checked-in ledger entry.
		return shape{}, fmt.Sprintf("protocol %s emits no descriptor %s, so it names no witness table its existential could carry", proto, descriptor)
	}
	// One integer word: the parameter travels as the address of the
	// container, and the result is written through the indirect-result
	// register into a container the caller owns.
	return shape{kind: shapeExistential, width: 8, align: 8, words: 1,
		file: swiftcall.KindInt, goType: "*" + existentialTypeName(name),
		swift: typ, protoName: proto, existMangled: mangled}, ""
}

// protocolNamed finds a protocol this module's interface declares.
func (g *Generator) protocolNamed(name string) (swiftinterface.Protocol, bool) {
	for _, p := range g.Protocols {
		if p.Name == name {
			return p, true
		}
	}
	return swiftinterface.Protocol{}, false
}

// opaqueResultShape classifies a result declared "some P".
//
// An opaque result is resolved statically by the compiler and recovered
// dynamically from the opaque type descriptor emitted beside the symbol. The
// protocol in the spelling is neither the answer nor part of the lowering, and
// is not consulted for one: swiftfixture declares three functions spelled
// "(Swift.Int) -> some swiftfixture.CustomValueProtocol" whose underlying types
// are eight bytes and trivial, forty bytes and non-inline, and eight bytes and
// non-trivial. What the protocol decides is only whether the shape
// is one this slice measured, which is what the refusals below are about.
//
// The lowering is one word in the plan's terms — the indirect-result register —
// and the buffer behind it is sized and aligned by the underlying type's value
// witness table at run time. That is the convention whatever the underlying
// type's size, measured on an eight-byte underlying struct and a forty-byte
// one, in a resilient module and a fragile one alike.
func (g *Generator) opaqueResultShape(typ string) (shape, string) {
	proto := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(typ), "some "))
	i := strings.LastIndex(proto, ".")
	name := proto
	module := ""
	if i > 0 && i < len(proto)-1 {
		module, name = proto[:i], proto[i+1:]
	}
	p, ok := g.protocolNamed(name)
	if module != g.Module || !ok {
		// The refusals below are read off this module's own protocol
		// declaration: whether it is class-constrained, refines
		// another, or declares an associated type. The interface prints
		// no declaration for a protocol of another module, so admitting
		// one would be a guess about a header this generator never saw.
		return shape{}, fmt.Sprintf("opaque result %s names protocol %s, which this module does not declare", typ, proto)
	}
	if p.ClassConstrained() {
		// The underlying type of some T2axClassOnly is a class, so the
		// value is a reference rather than a buffer. Whether the result
		// is still returned indirectly is a separate measurement.
		return shape{}, fmt.Sprintf("opaque result %s is constrained to a class; its underlying type is a reference and the return convention for one is unmeasured", typ)
	}
	if len(p.Inherited) > 0 {
		return shape{}, fmt.Sprintf("protocol %s refines %s; nothing here reads a refined protocol's own requirements, so the conformance the underlying type carries is not known", proto, strings.Join(p.Inherited, ", "))
	}
	if len(p.AssociatedTypes) > 0 {
		// The descriptor still names the underlying type. What is
		// missing is the associated-type walk, which is not built, so
		// saying the value is unreadable would be false and saying it
		// is readable would be a guess.
		return shape{}, fmt.Sprintf("protocol %s has associated type %s; the underlying type is in the descriptor and its associated type is not, which needs the associated-type walk", proto, strings.Join(p.AssociatedTypes, ", "))
	}
	return shape{kind: shapeOpaque, width: 8, align: 8, words: 1,
		file: swiftcall.KindInt, goType: "*" + opaqueTypeName(name),
		swift: typ, protoName: proto}, ""
}

// opaqueTypeName is the generated Go type standing for a value of one opaque
// result type. There is one per protocol: the Go type says which requirements
// the value satisfies, and the value itself carries the underlying type the
// descriptor named.
func opaqueTypeName(protoName string) string {
	return exportedName(protoName) + "Opaque"
}

// existentialTypeName is the generated Go type standing for a value of one
// protocol type. There is one per protocol, so a container built for one
// protocol cannot be handed to a call expecting another.
func existentialTypeName(protoName string) string {
	return exportedName(protoName) + "Existential"
}

// hashedShape classifies Swift's two hashed collections, [K : V] and Set<E>.
// The third result says whether the spelling names one at all.
//
// Measured by disassembling a fixture built the way the module is: each of
// them travels as a single integer register holding a bridge object — a
// function taking (Int, [String : Int], Int) reads x0, x1 and x2 — and the
// callee neither retains nor releases the parameter, so the convention is +0
// guaranteed and the storage stays the caller's to release. An owned reference
// is not a plain heap object: a Swift caller retains one with
// swift_bridgeObjectRetain, so the word is tagged and releasing it as an
// object reference would be wrong.
//
// The key and element types admitted are Int and String, and the value types
// Int, Double and String. Anything else is refused by name, because the value
// swifthashed builds is only as good as the layout it wrote and the Hashable
// conformance it looked up.
func hashedShape(typ string) (shape, string, bool) {
	if key, value, ok := splitDictionary(typ); ok {
		k, reason := hashedElem(key)
		if reason != "" {
			return shape{}, "dictionary key " + key + ": " + reason, true
		}
		if !hashedKeyType(k) {
			return shape{}, fmt.Sprintf("dictionary key %s is not a measured key; Int and String are", key), true
		}
		v, reason := hashedElem(value)
		if reason != "" {
			return shape{}, "dictionary value " + value + ": " + reason, true
		}
		return shape{kind: shapeDictionary, width: 8, align: 8, words: 1, file: swiftcall.KindInt,
			goType: "map[" + k.goType + "]" + v.goType, swift: typ, elems: []shape{k, v}}, "", true
	}
	if elem, ok := splitSet(typ); ok {
		e, reason := hashedElem(elem)
		if reason != "" {
			return shape{}, "set element " + elem + ": " + reason, true
		}
		if !hashedKeyType(e) {
			return shape{}, fmt.Sprintf("set element %s is not a measured element; Int and String are", elem), true
		}
		// A Go slice, not a map: Swift's Set drops an element equal to one
		// already present, and passing a slice is what lets a binding hand
		// over repeated elements and see that happen.
		return shape{kind: shapeSet, width: 8, align: 8, words: 1, file: swiftcall.KindInt,
			goType: "[]" + e.goType, swift: typ, elems: []shape{e}}, "", true
	}
	return shape{}, "", false
}

// hashedElem classifies one key, element or value type of a hashed collection.
// Only the standard-library scalars and String reach the builder, so a nested
// collection or a module type is refused here rather than deeper.
func hashedElem(typ string) (shape, string) {
	s, ok := scalarShape(typ)
	if !ok {
		return shape{}, fmt.Sprintf("type %q is not one swifthashed can build", typ)
	}
	switch s.kind {
	case shapeScalar:
		if s.goType != "int" {
			return shape{}, fmt.Sprintf("type %q is not one swifthashed can build", typ)
		}
	case shapeDouble, shapeString:
	default:
		return shape{}, fmt.Sprintf("type %q is not one swifthashed can build", typ)
	}
	return s, ""
}

// hashedKeyType reports whether a shape is a measured Dictionary key or Set
// element. Double is Hashable in Swift, but its hash is not one this engine
// measured, and a key admitted on the strength of the spelling parsing is a
// key nothing checked.
func hashedKeyType(s shape) bool {
	return s.kind == shapeString || (s.kind == shapeScalar && s.goType == "int")
}

// splitDictionary splits "[K : V]" into its key and value spellings. An Array
// spelling "[T]" has no top-level colon and is not one.
func splitDictionary(typ string) (key, value string, ok bool) {
	if !strings.HasPrefix(typ, "[") || !strings.HasSuffix(typ, "]") {
		return "", "", false
	}
	inner := typ[1 : len(typ)-1]
	depth := 0
	for i, r := range inner {
		switch r {
		case '[', '<', '(':
			depth++
		case ']', '>', ')':
			depth--
		case ':':
			if depth == 0 {
				return strings.TrimSpace(inner[:i]), strings.TrimSpace(inner[i+1:]), true
			}
		}
	}
	return "", "", false
}

// splitSet returns the element spelling of "Swift.Set<E>".
func splitSet(typ string) (string, bool) {
	for _, prefix := range []string{"Swift.Set<", "Set<"} {
		if strings.HasPrefix(typ, prefix) && strings.HasSuffix(typ, ">") {
			return strings.TrimSpace(typ[len(prefix) : len(typ)-1]), true
		}
	}
	return "", false
}

// optionalPayload returns the wrapped type of an optional spelling and whether
// the spelling is one.
//
// Only the sugar is read, because the sugar is what a .swiftinterface prints:
// swiftc spells the type "Swift.Int64?" even where the source wrote
// Optional<Int64>. A question mark inside a nested spelling —
// "(Swift.Int?, Swift.Int)" — is not the outermost type and is left to the
// tuple path.
func optionalPayload(typ string) (string, bool) {
	if strings.HasSuffix(typ, "?") && !isTupleType(typ) {
		return strings.TrimSpace(typ[:len(typ)-1]), true
	}
	return "", false
}

// enumShape classifies an enum declared in the bound module. The third result
// says whether the spelling names an enum at all; a spelling that does not is
// left to the paths after it.
//
// Measured by disassembling a fixture built the way the module is: a
// no-payload enum travels as one word whose low byte is the case's declaration
// index — not its raw value — so Tri.alpha is 0 and Tri.gamma is 2 even where
// the source writes 10 and 30.
func (g *Generator) enumShape(typ string) (shape, string, bool) {
	name := typeBaseName(typ)
	var decl *swiftinterface.Decl
	for i := range g.Decls {
		d := &g.Decls[i]
		if d.Kind == swiftinterface.KindEnum && d.Name == name && d.Scope == swiftinterface.ScopeTopLevel {
			decl = d
			break
		}
	}
	if decl == nil {
		return shape{}, "", false
	}
	frozen := false
	for _, a := range decl.Attributes {
		if strings.Contains(a, "frozen") {
			frozen = true
		}
	}
	if !frozen {
		// A resilient enum may gain a case in a later version of the
		// library, so neither the case count nor the tag width is part
		// of its ABI, and the caller is required to route unknown tags
		// through the runtime rather than name them.
		return shape{}, fmt.Sprintf("enum %s is not frozen; its cases are not part of its ABI", name), true
	}
	if len(decl.Cases) == 0 {
		return shape{}, fmt.Sprintf("enum %s declares no case the interface printed", name), true
	}
	for _, c := range decl.Cases {
		if strings.Contains(c, "(") {
			if decl.Indirect {
				// An indirect enum's payload is behind a box, so
				// the value is one refcounted word whatever the
				// payload contains, and the layout is NOT the
				// open question: swiftfixture.B3fList measures
				// size 8, stride 8, align 8, non-trivial and
				// bitwise-takable, its result comes back +1 and
				// its parameter is borrowed.
				//
				// What is missing is a lowering. This shape has
				// no Go representation that owns a release, and
				// an accepted binding that returned the word
				// without one would leak the chain on every call.
				// So it is refused for the reason that is true
				// rather than for the reason its direct sibling
				// is refused for.
				return shape{}, fmt.Sprintf("enum %s is indirect, so case %s is boxed and the value is one "+
					"refcounted word; the layout is measured but no owning representation is generated for it",
					name, c), true
			}
			// A payload case makes this a single- or multi-payload
			// enum, whose layout depends on the payload's spare
			// bits. Only Optional is measured in that family.
			return shape{}, fmt.Sprintf("enum %s case %s carries a payload, whose layout is unmeasured", name, c), true
		}
	}
	return shape{kind: shapeEnum, width: 8, align: 8, words: 1, file: swiftcall.KindInt,
		goType: name, swift: typ, enumName: name, enumCases: decl.Cases}, "", true
}

// optionalShape classifies T? — the single-payload enum the Swift ABI lays out
// two different ways, which is the fact this slice turns on.
//
// Measured by disassembling a fixture: a payload with spare bits carries the
// tag inside them, so the whole optional is one word whose low byte is the
// case index and whose .none is the first value the payload cannot take. A
// payload that fills its word has no spare bits, so .none needs a tag word of
// its own: the value travels in one register and a tag — 0 for .some, 1 for
// .none — in the next.
func (g *Generator) optionalShape(typ, inner string) (shape, string) {
	p, reason := g.shapeOf(inner)
	if reason != "" {
		return shape{}, "optional payload " + inner + ": " + reason
	}
	s := shape{kind: shapeOptional, width: 8, align: 8, file: swiftcall.KindInt,
		swift: typ, elems: []shape{p}}
	switch {
	case p.kind == shapeEnum:
		// The payload's own tags run 0..n-1, so n is the first value it
		// cannot take and .none takes it.
		s.spare, s.words, s.noneTag = true, 1, len(p.enumCases)
	case p.kind == shapeScalar && p.goType == "bool":
		// A Bool occupies a byte and takes only 0 and 1, so .none is 2.
		s.spare, s.words, s.noneTag = true, 1, 2
	case p.kind == shapeScalar && (p.goType == "int" || p.goType == "int64" || p.goType == "uint64"):
		// UInt64 is here on a measurement, not on the assumption that
		// signedness cannot matter: MemoryLayout puts UInt64? at size
		// 9, stride 16, align 8, byte-identical to Int64? and Int?,
		// and the tag byte at +8 reads 0 for .some and 1 for .none.
		// A narrower unsigned type does NOT belong here -- UInt32
		// leaves four spare bytes in its word, so UInt32? packs the
		// tag at byte 4 the way Float? does, which is a different
		// placement this has not measured. Swift.UInt is absent for a
		// different reason: swiftmangle has no measured mangling for
		// it, so no UInt? accessor can be named and a shape for it
		// would be unreachable.
		s.spare, s.words, s.noneTag = false, 2, 1
	case p.kind == shapeDouble:
		// A Double fills its word and has no spare bits, so Double? is
		// a tag-word optional like Int?: the payload's BITS travel in
		// x0 and the tag in x1, and nothing travels in d0. Measured
		// with swiftc -O -emit-assembly on the fixture's TlxOptFloat
		// getters (`fmov x0, d0; mov w1, #0` for .some, `mov x0, #0;
		// mov w1, #1` for .none) and on takeOptDouble, whose nil test
		// is `and w8, w1, #0xff; cmp w8, #1` and whose payload read is
		// `fmov d0, x0`. The prediction this refuted was payload in
		// d0 with the tag in x0; see docs/specs/optfloat-prop-2026-09-03.md.
		s.spare, s.words, s.noneTag = false, 2, 1
	case p.kind == shapeFloat:
		// A Float is four bytes, so Float? is five: the Float's bits
		// in the low four and the tag byte at index 4, and the whole
		// five bytes travel packed in ONE integer word. Measured the
		// same way: halfNever answers `mov x0, #0x100000000`,
		// halfAlways `fmov w0, s0`, and takeOptFloat's nil test is
		// `and x8, x0, #0xff00000000; cmp x8, #0x100000000`.
		s.spare, s.words, s.noneTag, s.tagByte = false, 1, 1, 4
	case p.kind == shapeStruct && p.file == swiftcall.KindFloat:
		return shape{}, fmt.Sprintf("optional of %s has a floating-point payload; where the tag travels beside a payload in the d registers is unmeasured", inner)
	case p.kind == shapeStruct && p.frozen && p.words == 1:
		s.spare, s.words, s.noneTag = false, 2, 1
	default:
		return shape{}, fmt.Sprintf("optional of %s has no measured tag placement; a spare-bit payload (Bool or a no-payload enum) and a one-word payload (Int, Int64, UInt64 or a one-word frozen struct) are what is measured", inner)
	}
	s.goType = "Optional" + optionalPayloadName(p)
	return s, ""
}

// arrayElement returns the element spelling of [T] and whether the spelling is
// one. Only the sugar is read, because the sugar is what a .swiftinterface
// prints. A bracket pair holding a top-level colon spells a Dictionary, which
// is not an Array and is left to the paths after it.
func arrayElement(typ string) (string, bool) {
	s := strings.TrimSpace(typ)
	if len(s) < 3 || s[0] != '[' || s[len(s)-1] != ']' {
		return "", false
	}
	inner := s[1 : len(s)-1]
	depth := 0
	for i := 0; i < len(inner); i++ {
		switch inner[i] {
		case '[', '<', '(':
			depth++
		case ']', '>', ')':
			depth--
		case ':':
			if depth == 0 {
				return "", false
			}
		}
	}
	return strings.TrimSpace(inner), true
}

// arrayShape classifies [T] — a single word addressing a reference-counted
// heap buffer, which is the fact this slice turns on.
//
// Measured on darwin/arm64 by disassembling the fixture and by handing Swift
// buffers built from Go: the value is one integer word and the element count
// lives inside the buffer, not in a second register; a parameter is +0
// guaranteed, so the callee neither retains nor releases it; and a result is
// returned at +1, retained by the callee before it returns. See swiftarray,
// where each of those is a named test.
//
// The element types admitted are the scalars whose in-memory layout is already
// measured and whose stride the value witness table reports, and Swift.String.
// Every other element is refused by name: an element whose stride is not part
// of its ABI is a different problem from the Array. A nominal element never
// reaches here — swiftinterface refuses it, because the interface line does
// not say whether its stride is part of its ABI.
//
// A String element owns a reference, which the scalars do not, so it is
// measured separately and only as a RESULT; see [Generator.paramShapeOf] for
// the argument direction, which is not measured. What was established, on
// darwin/arm64: the element stride is the element type's own, read from its
// value witness table rather than assumed (16 for String — swiftarray.NewBuilder
// refuses a zero stride, and swiftarray's TestStringValueElements asserts the
// 16); an element is read at +0 without being consumed and its bytes are copied
// out with swiftstring.String.GoString, which copies and does not release, so
// the copy outlives the buffer; and the buffer itself arrives at +1, so the
// frame that read it owes exactly one release, which also releases every
// element. swiftarray.Value.Release runs Array<Element>'s own destroy witness
// for that. The buffer word and the count's place inside it were read off a
// Swift caller: `bl _$s10Foundation3URLV14pathComponentsSaySSGvg; ldr x19, [x0,
// #16]; bl _swift_bridgeObjectRelease` — one integer word in x0, no indirect
// result, the count at +16, and the caller releasing it.
func (g *Generator) arrayShape(typ, elem string) (shape, string) {
	e, reason := g.shapeOf(elem)
	if reason != "" {
		return shape{}, "array element " + elem + ": " + reason
	}
	switch {
	case e.kind == shapeScalar && (e.goType == "int" || e.goType == "int64"):
	case e.kind == shapeDouble || e.kind == shapeFloat:
	case e.kind == shapeString:
	case e.kind == shapeArray:
		return shape{}, "array of Array: each element is itself a reference-counted buffer, which is unmeasured inside a buffer"
	default:
		return shape{}, fmt.Sprintf("array of %s has no measured element layout; Int, Int64, Double and Float are what is measured", elem)
	}
	mangled, err := swiftmangle.EncodeType(elem)
	if err != nil {
		return shape{}, "array element " + elem + ": " + err.Error()
	}
	return shape{kind: shapeArray, width: 8, align: 8, words: 1, file: swiftcall.KindInt,
		goType: "[]" + e.goType, swift: typ, elems: []shape{e}, elemMangled: mangled}, ""
}

// optionalPayloadName names the generated Go optional type after its payload,
// so two optionals of different payloads never collide.
func optionalPayloadName(p shape) string {
	if p.kind == shapeStruct || p.kind == shapeEnum {
		return typeBaseName(p.swift)
	}
	return strings.ToUpper(p.goType[:1]) + p.goType[1:]
}

// tupleGoType names the generated Go struct for a homogeneous tuple after its
// arity and element type, so two tuples of different shape never collide.
func tupleGoType(elems []shape) string {
	return [...]string{2: "Two", 3: "Three"}[len(elems)] + elems[0].swift + "Tuple"
}

// typeBaseName returns the final identifier of a canonical Swift type
// spelling, the name the generated Go type uses.
func typeBaseName(typ string) string {
	t := typ
	if i := strings.LastIndex(t, "."); i >= 0 {
		t = t[i+1:]
	}
	if i := strings.Index(t, "<"); i >= 0 {
		t = t[:i]
	}
	return t
}

// structLayout returns the stored-field layout of a frozen struct type from
// the generator's parsed declarations. For a resilient struct it reports the
// nominal but no fields: those fields are private ABI state, and parameter
// construction and observation are derived separately from the receiver's
// bound initializer and accessors.
func (g *Generator) structLayout(typ string) ([]structField, bool, bool) {
	qualified := typ
	if dot := strings.Index(qualified, "."); dot >= 0 {
		qualified = qualified[dot+1:]
	}
	var typeDecl *swiftinterface.Decl
	for i := range g.Decls {
		d := &g.Decls[i]
		declName := d.Name
		if d.Scope == swiftinterface.ScopeType && d.ParentType != "" {
			declName = d.ParentType + "." + declName
		}
		if d.Kind == swiftinterface.KindStruct && declName == qualified {
			typeDecl = d
			break
		}
	}
	if typeDecl == nil {
		return nil, false, false
	}
	frozen := false
	for _, a := range typeDecl.Attributes {
		if strings.Contains(a, "frozen") {
			frozen = true
		}
	}
	if !frozen {
		return nil, false, true
	}
	// A stored property is a var with no accessor block; the interface
	// prints its type as the declaration's single result.
	var vars []*swiftinterface.Decl
	for i := range g.Decls {
		d := &g.Decls[i]
		if d.Kind == swiftinterface.KindVar && d.ParentType == qualified && !d.IsStatic && len(d.Accessors) == 0 {
			vars = append(vars, &g.Decls[i])
		}
	}
	var fields []structField
	offset := 0
	for _, v := range vars {
		if len(v.Results) != 1 {
			return nil, false, false
		}
		es, reason := g.shapeOf(v.Results[0])
		if reason != "" || (es.kind != shapeScalar && es.kind != shapeSubword && es.kind != shapeDouble) {
			return nil, false, false
		}
		offset = alignUp(offset, es.align)
		fields = append(fields, structField{name: v.Name, width: es.width, offset: offset, goType: es.goType})
		offset += es.width
	}
	if len(fields) == 0 {
		return nil, false, false
	}
	return fields, frozen, true
}

// erasingBox reports whether a type is the shape SwiftUI.AnyView is: a frozen
// struct of this module whose only stored property is a reference to a class of
// this module. It returns that class's name.
//
// The shape is worth naming because it is the other way a Swift API declines to
// name a result, and it is not the opaque one. An opaque result is resolved
// statically through a descriptor and returned indirectly; an erasing box is a
// nominal type with no descriptor at all, returned directly in one register
// because @frozen makes its layout public, and its child's type is gone.
// Measured on swiftfixture.T2bxAnyValue and on SwiftUI.AnyView, which agree:
// eight bytes, non-trivial, inline, value witness flags 0x00010007.
func (g *Generator) erasingBox(typ string) (string, bool) {
	name := typeBaseName(typ)
	if !g.frozenStruct(name) {
		return "", false
	}
	var stored []*swiftinterface.Decl
	for i := range g.Decls {
		d := &g.Decls[i]
		if d.Kind == swiftinterface.KindVar && d.ParentType == name && !d.IsStatic && len(d.Accessors) == 0 {
			stored = append(stored, d)
		}
	}
	if len(stored) != 1 || len(stored[0].Results) != 1 {
		return "", false
	}
	field := strings.TrimSpace(stored[0].Results[0])
	for i := range g.Decls {
		d := &g.Decls[i]
		if d.Kind == swiftinterface.KindClass && d.Name == typeBaseName(field) && d.Scope == swiftinterface.ScopeTopLevel {
			return field, true
		}
	}
	return "", false
}

// frozenStruct reports whether this module declares name as a frozen struct.
func (g *Generator) frozenStruct(name string) bool {
	for i := range g.Decls {
		d := &g.Decls[i]
		if d.Kind != swiftinterface.KindStruct || d.Name != name || d.Scope != swiftinterface.ScopeTopLevel {
			continue
		}
		for _, a := range d.Attributes {
			if strings.Contains(a, "frozen") {
				return true
			}
		}
	}
	return false
}

func alignUp(v, align int) int {
	return (v + align - 1) / align * align
}

// alloc tracks the two register files and the packed stack area as a plan
// assigns placements in source order.
type alloc struct {
	ints   int
	floats int
	stack  int // bytes consumed in the stack area
}

// place assigns the next registers or stack bytes to a shape, using the
// measured Swift convention: each register file fills independently, and
// values overflow into a shared stack area packed to natural alignment.
func (a *alloc) place(s shape) swiftcall.ArgSpec {
	width, align, words := s.width, s.align, s.words
	if indirectStruct(s) {
		// A struct too wide for the four argument registers, and a
		// resilient one of any width, travels as the address of storage
		// the caller owns: one integer word.
		width, align, words = 8, 8, 1
	}
	spec := swiftcall.ArgSpec{
		Kind:  s.file,
		Width: width,
		Align: align,
		Reg:   -1,
		Stack: -1,
		Count: words,
	}
	switch s.file {
	case swiftcall.KindInt:
		if a.ints+words <= 8 {
			spec.Reg = a.ints
			a.ints += words
			return spec
		}
	case swiftcall.KindFloat:
		if a.floats+words <= 8 {
			spec.Reg = a.floats
			a.floats += words
			return spec
		}
	case swiftcall.KindVector:
		// Measured: a vector consumes one index of the same file the
		// scalars fill, so mixv(Double, SIMD4<Float>, Double) is d0, q1, d2.
		// A vector has no stack placement, since the spill area moves words
		// and a 16-byte value needs a slot it cannot express. An index past
		// the file is out of range, which Plan.Validate refuses rather than
		// spilling.
		spec.Reg = a.floats
		a.floats++
		return spec
	}
	// Stack: packed at the natural alignment of the value.
	offset := alignUp(a.stack, align)
	spec.Stack = offset / 8
	spec.StackByte = offset % 8
	a.stack = offset + width*words
	return spec
}

// placeInOut assigns the next integer register to an inout parameter: one
// whole word holding the address of the caller's storage, whatever the
// pointee's own lowering would be.
//
// It shares the counter [alloc.place] uses, because measured that is one
// counter: mixed(Int, inout S2, Int, inout Int) fills x0 through x3 in
// declaration order, with the two-word S2 taking one register as an inout
// where it would take two by value. An address that does not fit the file
// falls through to a stack placement, which [swiftcall.Plan.Validate] refuses
// by name rather than executing, because whether an inout address past x7
// spills as a pointer was not measured.
func (a *alloc) placeInOut() swiftcall.ArgSpec {
	spec := a.place(shape{file: swiftcall.KindInt, width: 8, align: 8, words: 1})
	spec.InOut = true
	return spec
}

// indirectStruct reports whether a struct value travels as an address rather
// than in registers.
func indirectStruct(s shape) bool {
	return s.kind == shapeStruct && (!s.frozen || s.words > 4)
}

// planResult is the result convention for a shape.
func planResultShape(s shape) swiftcall.ResultSpec {
	switch {
	case s.kind == shapeVector:
		return swiftcall.ResultSpec{Kind: swiftcall.ResultVector, Reg: 0, Count: 1}
	case s.kind == shapeDouble || s.kind == shapeFloat:
		return swiftcall.ResultSpec{Kind: swiftcall.ResultFloat, Reg: 0, Count: s.words}
	case s.kind == shapeTuple && s.file == swiftcall.KindFloat:
		return swiftcall.ResultSpec{Kind: swiftcall.ResultFloat, Reg: 0, Count: s.words}
	case s.kind == shapeEnum || s.kind == shapeOptional:
		return swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: s.words}
	case s.kind == shapeArray:
		// One word, the buffer the Array addresses, returned at +1.
		return swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: 1}
	case s.kind == shapeClassRef:
		// One word, the instance address, returned at +1.
		return swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: 1}
	case s.kind == shapeString:
		// x0 holds the count-and-flags word and x1 the object word,
		// and the reference the object word names arrives at +1.
		return swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: 2}
	case s.kind == shapeTuple || s.kind == shapeScalar || s.kind == shapeSubword:
		return swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: s.words}
	case s.kind == shapeStruct && s.frozen && s.words <= 4:
		if s.file == swiftcall.KindFloat {
			return swiftcall.ResultSpec{Kind: swiftcall.ResultFloat, Reg: 0, Count: s.words}
		}
		return swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: s.words}
	default:
		// A struct value wider than four words, resilient or frozen, is
		// returned through x8; the plan marks the result indirect.
		return swiftcall.ResultSpec{Kind: swiftcall.ResultNone}
	}
}
