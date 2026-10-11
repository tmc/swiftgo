package swiftgen

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

// emitReceiver writes one owned value type: the wrapper, the constructor that
// is a method of the handle, the value's own methods, and the check that is
// the handle rule applied to a value.
func (g *Generator) emitReceiver(b *bytes.Buffer, pkg string, receiver ReceiverBinding) {
	typeName := receiver.GoName
	storage, empty := "value", "nil"
	if receiver.IsClass {
		storage, empty = "object", "0"
	}
	fmt.Fprintf(b, "// %s owns one initialized %s value. It belongs to the handle that\n", typeName, receiver.TypeName)
	fmt.Fprintf(b, "// created it, and it is not safe for concurrent use.\n")
	fmt.Fprintf(b, "type %s struct {\n\tlib *Handle\n\tgen uint64\n", typeName)
	if receiver.IsClass {
		b.WriteString("\tobject uintptr\n}\n\n")
	} else {
		b.WriteString("\tvalue *swiftruntime.ManagedValue\n}\n\n")
	}

	closed := pkg + ": " + typeName + ": %w"
	fmt.Fprintf(b, "// check is the handle rule applied to this value. A binding handed the\n")
	fmt.Fprintf(b, "// value passes its own handle, which is how a value from another handle\n")
	fmt.Fprintf(b, "// is refused; a method of the value passes nil, which asks only that the\n")
	fmt.Fprintf(b, "// handle that created it still holds the generation it was created in.\n")
	fmt.Fprintf(b, "func (v *%s) check(lib *Handle) error {\n", typeName)
	fmt.Fprintf(b, "\tif v == nil || v.lib == nil || v.%s == %s {\n", storage, empty)
	fmt.Fprintf(b, "\t\treturn fmt.Errorf(%q, swiftcall.ErrClosed)\n\t}\n", closed)
	b.WriteString("\tif lib != nil && v.lib != lib {\n")
	fmt.Fprintf(b, "\t\treturn fmt.Errorf(%q, swiftcall.ErrForeignHandle)\n\t}\n", closed)
	b.WriteString("\tif v.lib.gen == 0 || v.gen != v.lib.gen {\n")
	fmt.Fprintf(b, "\t\treturn fmt.Errorf(%q, swiftcall.ErrClosed)\n\t}\n", closed)
	b.WriteString("\treturn nil\n}\n\n")

	if receiver.IsClass {
		emitClassInspectionMethods(b, pkg, typeName)
	}

	g.emitReceiverInitializers(b, pkg, receiver, typeName+"Metadata")

	self := "uintptr(v.object)"
	if !receiver.IsClass {
		self = "uintptr(v.value.Pointer())"
	}
	for _, method := range receiver.Methods {
		if method.appendComponents {
			emitAppendComponents(b, receiver, method)
			continue
		}
		if method.appendScalar {
			emitStringAppendMutation(b, receiver, method)
			continue
		}
		if method.appendingPath || method.appendingComponent {
			emitStringAppending(b, receiver, method)
			continue
		}
		if method.bookmarkCreation {
			emitBookmarkCreation(b, receiver, method)
			continue
		}
		if receiver.foundationData && method.GoName == "Append" {
			emitDataAppend(b)
			continue
		}
		if method.Async {
			g.emitAsyncMethod(b, pkg, typeName, method)
			continue
		}
		if method.Mutating || method.ValueResult != "" {
			g.emitValueChainMethod(b, pkg, receiver, method, self)
			continue
		}
		if method.HashInto {
			g.emitHashIntoMethod(b, pkg, receiver, method, self)
			continue
		}
		if voidMethod(method) {
			emitVoidMethod(b, receiver, method, self)
			continue
		}
		// The doc comment names the Swift declaration this method calls
		// and the module its symbol is mangled in. An overload set is
		// several methods of one Swift name, so the Go name alone does
		// not say which signature was bound, and a member moved by
		// @_originallyDefinedIn names a module the package's own is not.
		fmt.Fprintf(b, "// %s calls %s.%s(%s).\n", method.GoName, receiver.TypeName, method.SwiftName, swiftSelector(method.Labels))
		if method.FromExtension {
			fmt.Fprintf(b, "// It is declared in an extension of %s.\n", receiver.TypeName)
		}
		fmt.Fprintf(b, "// Its symbol is mangled in module %s.\n", method.ManglingModule)
		methodName := method.GoName
		if method.Symbol == "$s10Foundation3URLV9formattedSSyF" && receiver.TypeName == "URL" {
			b.WriteString("// The call runs in an autorelease pool.\n")
			fmt.Fprintf(b, "func (v *%s) %s() (string, error) {\n", typeName, method.GoName)
			b.WriteString("\tvar text string\n\terr := swiftruntime.WithAutoreleasePool(func() error {\n\t\tvar err error\n\t\ttext, err = v.swiftFormatted()\n\t\treturn err\n\t})\n\treturn text, err\n}\n\n")
			methodName = "swiftFormatted"
		}
		fmt.Fprintf(b, "func (v *%s) %s(", typeName, methodName)
		for i, typ := range method.Params {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(b, "a%d %s", i, typ)
		}
		zero := zeroValue(method.Result)
		fmt.Fprintf(b, ") (%s, error) {\n", method.Result)
		fmt.Fprintf(b, "\tif err := v.check(nil); err != nil { return %s, err }\n", zero)
		for i, shape := range method.ParamShapes {
			if shape.kind != shapeEscaping {
				continue
			}
			fmt.Fprintf(b, "\tif err := a%d.use(v.lib); err != nil { return %s, fmt.Errorf(%q, err) }\n", i, zero, pkg+": "+typeName+"."+method.GoName+": parameter "+strconv.Itoa(i)+": %w")
		}
		b.WriteString("\targs := make([]swiftcall.Arg, 0, " + strconv.Itoa(len(method.Params)) + ")\n")
		emitReceiverArgs(b, method.Params, "a", zero, callerDestroysAll(method.Params), "", "v.lib")
		fmt.Fprintf(b, "\tresult, err := %s.Execute(v.lib.%s, %s, 0, args)\n\truntime.KeepAlive(v)\n", planVar(typeName+method.GoName), symbolVar(typeName+method.GoName), self)
		fmt.Fprintf(b, "\tif err != nil { return %s, err }\n", zero)
		if method.Throws {
			// The same contract emitThrowCheck writes for a
			// top-level function: the box in x21 is the caller's
			// at +1, exactly one release destroys it, and nothing
			// is read out of the result registers before the
			// check, because a thrown call leaves them holding
			// whatever the callee last spilled.
			b.WriteString("\tif result.Err != 0 {\n")
			b.WriteString("\t\tthrown := swiftruntime.ExtractError(result.Err)\n")
			b.WriteString("\t\tv.lib.runtime.ErrorRelease(result.Err)\n")
			fmt.Fprintf(b, "\t\treturn %s, fmt.Errorf(%q, thrown)\n\t}\n", zero, pkg+": "+typeName+"."+method.GoName+": %w")
		}
		b.WriteString(receiverResultExpr(method.Result))
	}
	for _, property := range receiver.Properties {
		if property.ImportedRawType != "" {
			emitImportedRawProperty(b, receiver, property, self)
			continue
		}
		if property.resourceTagNames {
			emitURLResourceTagNamesProperty(b, receiver, property, self)
			continue
		}
		if property.queryItems {
			emitQueryItemsProperty(b, receiver, property)
			continue
		}
		if property.ValueResult != "" {
			g.emitOwnedValueProperty(b, pkg, receiver, property, self)
			continue
		}
		typ := property.Type
		if typ == "" {
			typ = "int"
		}
		zero, resultExpr := zeroValue(typ), receiverResultExpr(typ)
		if typeName == "URLTemplate" && property.GoName == "Description" {
			resultExpr = "\tret := swiftstring.String{CountAndFlags: uint64(result.R1), Object: result.R2}\n\ttext, err := ret.GoString()\n\treturn text, errors.Join(err, ret.Release())\n}\n\n"
		}
		if s, ok := g.propertyEnumShape(property.SwiftType); ok {
			zero, resultExpr = enumPropertyZero(s), enumPropertyResultExpr(s)
		}
		if property.arrayShape.kind == shapeArray {
			// A slice, so the zero is nil and not "0".
			// receiverResultExpr is deliberately left without an
			// Array case: the subscript path shares it and returns
			// a bare 0 on error, which no slice-typed member can.
			zero, resultExpr = "nil", arrayPropertyResultExpr(property.arrayShape)
		}
		fmt.Fprintf(b, "func (v *%s) %s() (%s, error) {\n", typeName, property.GoName, typ)
		fmt.Fprintf(b, "\tif err := v.check(nil); err != nil { return %s, err }\n", zero)
		propertySelf, args := self, "nil"
		if receiver.directSelfWords > 0 {
			fmt.Fprintf(b, "\targs := make([]swiftcall.Arg, 0, %d)\n", receiver.directSelfWords)
			emitDirectSelf(b, receiver.directSelfWords)
			propertySelf, args = "0", "args"
		}
		fmt.Fprintf(b, "\tresult, err := %s.Execute(v.lib.%s, %s, 0, %s)\n\truntime.KeepAlive(v)\n", planVar(typeName+property.GoName+"Getter"), symbolVar(typeName+property.GoName+"Getter"), propertySelf, args)
		fmt.Fprintf(b, "\tif err != nil { return %s, err }\n", zero)
		b.WriteString(resultExpr)
		if property.HasSetter {
			fmt.Fprintf(b, "func (v *%s) Set%s(x %s) error {\n", typeName, property.GoName, setterParamType(typ))
			b.WriteString("\tif err := v.check(nil); err != nil { return err }\n")
			b.WriteString(setterArgPrelude(typ))
			assign := ":="
			if typ == "string" {
				assign = "="
			}
			fmt.Fprintf(b, "\t_, err %s %s.Execute(v.lib.%s, %s, 0, []swiftcall.Arg{%s})\n\truntime.KeepAlive(v)\n", assign, planVar(typeName+property.GoName+"Setter"), symbolVar(typeName+property.GoName+"Setter"), self, setterArgExpr(typ))
			if typ == "string" || typ == "OptionalString" {
				// Execute errors precede the call. On success the setter consumed
				// the fresh +1 String; releasing it here would free its storage.
				b.WriteString("\tif err != nil { return errors.Join(err, text.Release()) }\n")
			}
			b.WriteString("\treturn err\n}\n\n")
		}
	}
	for _, subscript := range receiver.Subscripts {
		fmt.Fprintf(b, "func (v *%s) %s(", typeName, subscript.GoName)
		for i, typ := range subscript.Indices {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(b, "a%d %s", i, typ)
		}
		resultType := subscript.Type
		if resultType == "" {
			resultType = "int"
		}
		fmt.Fprintf(b, ") (%s, error) {\n\tif err := v.check(nil); err != nil { return 0, err }\n", resultType)
		if subscript.boundsCount != "" {
			fmt.Fprintf(b, "\tcount, err := v.%s()\n\tif err != nil { return 0, err }\n\tif a0 < 0 || a0 >= count { return 0, fmt.Errorf(%q, a0, count) }\n", subscript.boundsCount, pkg+": "+typeName+"."+subscript.GoName+": index %d outside [0,%d)")
		}
		fmt.Fprintf(b, "\targs := make([]swiftcall.Arg, 0, %d)\n", len(subscript.Indices)+receiver.directSelfWords)
		emitReceiverArgs(b, subscript.Indices, "a", "0", callerDestroysAll(subscript.Indices), "", "v.lib")
		subscriptSelf := self
		if receiver.directSelfWords > 0 {
			emitDirectSelf(b, receiver.directSelfWords)
			subscriptSelf = "0"
		}
		fmt.Fprintf(b, "\tresult, err := %s.Execute(v.lib.%s, %s, 0, args)\n\truntime.KeepAlive(v)\n\tif err != nil { return 0, err }\n", planVar(typeName+subscript.GoName+"Getter"), symbolVar(typeName+subscript.GoName+"Getter"), subscriptSelf)
		b.WriteString(receiverResultExpr(resultType))
		if subscript.HasSetter {
			fmt.Fprintf(b, "func (v *%s) Set%s(", typeName, subscript.GoName)
			for i, typ := range subscript.Indices {
				if i > 0 {
					b.WriteString(", ")
				}
				fmt.Fprintf(b, "a%d %s", i, typ)
			}
			if len(subscript.Indices) > 0 {
				b.WriteString(", ")
			}
			b.WriteString("x int) error {\n\tif err := v.check(nil); err != nil { return err }\n\targs := make([]swiftcall.Arg, 0, ")
			fmt.Fprintf(b, "%d)\n", len(subscript.Indices)+1)
			b.WriteString("args = append(args, swiftcall.Int(uintptr(x)))\n")
			emitReceiverArgs(b, subscript.Indices, "a", "0", callerDestroysAll(subscript.Indices), "", "v.lib")
			fmt.Fprintf(b, "\t_, err := %s.Execute(v.lib.%s, %s, 0, args)\n\truntime.KeepAlive(v)\n\treturn err\n}\n\n", planVar(typeName+subscript.GoName+"Setter"), symbolVar(typeName+subscript.GoName+"Setter"), self)
		}
	}
	fmt.Fprintf(b, "// Close ends this value's life, exactly once. Destruction is the one\n")
	fmt.Fprintf(b, "// operation exempt from the generation check every other method makes:\n")
	fmt.Fprintf(b, "// a value whose handle was closed first still owns a live Swift object,\n")
	fmt.Fprintf(b, "// and the image stays mapped for the life of the process, so the entry\n")
	fmt.Fprintf(b, "// point that ends it is still callable. Close in either order therefore\n")
	fmt.Fprintf(b, "// ends the value; ordinary calls on it stay [swiftcall.ErrClosed].\n")
	fmt.Fprintf(b, "// A value that holds nothing — closed once before — reports nothing.\n")
	fmt.Fprintf(b, "func (v *%s) Close() error {\n", typeName)
	fmt.Fprintf(b, "\tif v == nil || v.lib == nil || v.%s == %s { return nil }\n", storage, empty)
	if receiver.IsClass {
		b.WriteString("\tv.lib.runtime.Release(v.object)\n\tv.object = 0\n\treturn nil\n}\n\n")
	} else {
		b.WriteString("\terr := v.value.Destroy()\n\tv.value = nil\n\treturn err\n}\n\n")
	}
}

// emitVoidMethod writes one Void method of a receiver: the same call an
// ordinary method makes, with no result register read. What the call did is
// read back through the receiver's properties, which is how the differential
// compares it (see [voidMethod]).
func emitVoidMethod(b *bytes.Buffer, receiver ReceiverBinding, method MethodBinding, self string) {
	typeName := receiver.GoName
	fmt.Fprintf(b, "// %s calls %s.%s(%s), which answers Void; its effect is read back\n", method.GoName, receiver.TypeName, method.SwiftName, swiftSelector(method.Labels))
	fmt.Fprintf(b, "// through the value's properties.\n")
	if method.FromExtension {
		fmt.Fprintf(b, "// It is declared in an extension of %s.\n", receiver.TypeName)
	}
	fmt.Fprintf(b, "// Its symbol is mangled in module %s.\n", method.ManglingModule)
	fmt.Fprintf(b, "func (v *%s) %s(", typeName, method.GoName)
	for i, typ := range method.Params {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "a%d %s", i, typ)
	}
	b.WriteString(") error {\n")
	b.WriteString("\tif err := v.check(nil); err != nil { return err }\n")
	b.WriteString("\targs := make([]swiftcall.Arg, 0, " + strconv.Itoa(len(method.Params)) + ")\n")
	emitReceiverArgs(b, method.Params, "a", "", callerDestroysAll(method.Params), "", "v.lib")
	fmt.Fprintf(b, "\t_, err := %s.Execute(v.lib.%s, %s, 0, args)\n\truntime.KeepAlive(v)\n\treturn err\n}\n\n", planVar(typeName+method.GoName), symbolVar(typeName+method.GoName), self)
}

// emitReceiverArgs builds the argument words. callerDestroys says, per
// parameter, whether a String temporary is released after the call: a
// method or subscript argument always is (+0 guaranteed), an initializer
// argument only when the interface spells it __shared or borrowing; a
// plain initializer parameter is consumed by the callee and releasing it
// here destroys storage the value now owns. The two String words go in one
// Arg, count-and-flags first. An empty fail is a method that answers only an
// error.
//
// selfOptional is the Go type name whose pointer parameters carry an Optional
// of the receiver's own type, empty for a member that takes none. Only an
// initializer passes it: the .none arm reads the payload's metadata from meta,
// which the initializer has already executed and a method has not.
//
// Any other pointer parameter but a callback is an owned value wrapper
// ([Generator.receiverOwnedOptionParam], [Generator.formatStyleURLParam]),
// and handle is the expression naming the package handle it must belong to.
// A borrowed one lends the wrapper's own storage. A consumed one is copied
// into a fresh buffer whose address the callee takes @in; the returned names
// are the flags the caller sets once Execute has made the call, after which
// that buffer is only discarded, because the callee has destroyed or moved
// the value in it. Until then the deferred cleanup destroys the copy, so a
// call that never happened neither leaks it nor strands its pin. A consumed
// String or String? returns a flag on the same terms ([emitStringRelease]).
//
// Every other admission that reaches it -- receiverParamWhy's scalar list,
// the func(string) callback, and an initializer's Optional<Self> -- names
// only types with a case here, so the default panics: reaching it means an
// admission let through a type this switch cannot pass, and falling through
// would emit a call that compiles and never appends the argument.
func emitReceiverArgs(b *bytes.Buffer, params []string, prefix, fail string, callerDestroys []bool, selfOptional, handle string) (consumed []string) {
	ret := "return " + fail + ", err"
	if fail == "" {
		ret = "return err"
	}
	for i, typ := range params {
		name := fmt.Sprintf("%s%d", prefix, i)
		if selfOptional == "URL" && typ == "*Data" && i < len(callerDestroys) && callerDestroys[i] {
			// Two direct words, borrowed: see
			// [Generator.urlDataRepresentationParam].
			emitDataArg(b, name, handle, i, ret)
			continue
		}
		if strings.HasPrefix(typ, "*") && typ != "*CallbackStringVoid" && typ != "*"+selfOptional {
			fmt.Fprintf(b, "\tif err := %s.check(%s); err != nil { %s }\n", name, handle, ret)
			if i < len(callerDestroys) && callerDestroys[i] {
				fmt.Fprintf(b, "\tdefer runtime.KeepAlive(%s)\n", name)
				fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(uintptr(%s.value.Pointer())))\n", name)
				continue
			}
			owned, flag := fmt.Sprintf("ownedArg%d", i), fmt.Sprintf("consumed%d", i)
			fmt.Fprintf(b, "\t%s, err := swiftruntime.NewManagedValue(%s.value.Type())\n\tif err != nil { %s }\n", owned, name, ret)
			fmt.Fprintf(b, "\tif err := %s.InitializeCopy(%s.value.Pointer()); err != nil { %s.Discard(); %s }\n", owned, name, owned, ret)
			fmt.Fprintf(b, "\truntime.KeepAlive(%s)\n", name)
			fmt.Fprintf(b, "\t%s := false\n", flag)
			fmt.Fprintf(b, "\tdefer func() {\n\t\tif %s {\n\t\t\t%s.Discard()\n\t\t} else {\n\t\t\t_ = %s.Destroy()\n\t\t}\n\t}()\n", flag, owned, owned)
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(uintptr(%s.Pointer())))\n", owned)
			consumed = append(consumed, flag)
			continue
		}
		if selfOptional != "" && typ == "*"+selfOptional {
			// One integer word: the address of an Optional<Self>
			// buffer this call owns. .some copies the payload in
			// and writes the payload witness's tag 0; .none writes
			// tag 1 into a buffer that is never otherwise
			// initialized. For a borrowed parameter the destroy
			// after the call is the outlined destroy of
			// Optional<Self> a Swift caller runs. A consumed one
			// (@in, measured in SIL for
			// URL.init(filePath:directoryHint:relativeTo:)) is the
			// callee's from the call on, so once Execute has made
			// the call the buffer is only freed.
			fmt.Fprintf(b, "\toptType%d, err := lib.runtime.TypeFromPointer(meta.R1)\n\tif err != nil { %s }\n", i, ret)
			fmt.Fprintf(b, "\tvar optArg%d *swiftruntime.ManagedValue\n", i)
			fmt.Fprintf(b, "\tif %s == nil {\n\t\toptArg%d, err = lib.runtime.NewOptionalNone(optType%d)\n\t} else {\n", name, i, i)
			fmt.Fprintf(b, "\t\tif err := %s.check(lib); err != nil { %s }\n", name, ret)
			fmt.Fprintf(b, "\t\toptArg%d, err = lib.runtime.NewOptionalSome(%s.value)\n\t}\n", i, name)
			fmt.Fprintf(b, "\tif err != nil { %s }\n", ret)
			if i < len(callerDestroys) && !callerDestroys[i] {
				flag := fmt.Sprintf("consumed%d", i)
				fmt.Fprintf(b, "\t%s := false\n", flag)
				fmt.Fprintf(b, "\tdefer func() {\n\t\tif %s {\n\t\t\toptArg%d.Discard()\n\t\t} else {\n\t\t\t_ = optArg%d.Destroy()\n\t\t}\n\t}()\n", flag, i, i)
				consumed = append(consumed, flag)
			} else {
				fmt.Fprintf(b, "\tdefer func() { _ = optArg%d.Destroy() }()\n", i)
			}
			fmt.Fprintf(b, "\tdefer runtime.KeepAlive(%s)\n", name)
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(uintptr(optArg%d.Pointer())))\n", i)
			continue
		}
		switch typ {
		case "string":
			fmt.Fprintf(b, "\t%s, err := swiftstring.FromUTF8(%s)\n", stringVar(i), name)
			fmt.Fprintf(b, "\tif err != nil { %s }\n", ret)
			consumed = append(consumed, emitStringRelease(b, i, callerDestroys)...)
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Arg{Lo: uintptr(%s.CountAndFlags), Hi: %s.Object, Kind: swiftcall.KindInt})\n",
				stringVar(i), stringVar(i))
		case "OptionalString":
			fmt.Fprintf(b, "\tvar %s swiftstring.String\n", stringVar(i))
			fmt.Fprintf(b, "\tif %s.Some {\n\t\tvar err error\n\t\t%s, err = swiftstring.FromUTF8(%s.Value)\n\t\tif err != nil { %s }\n\t}\n", name, stringVar(i), name, ret)
			consumed = append(consumed, emitStringRelease(b, i, callerDestroys)...)
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Arg{Lo: uintptr(%s.CountAndFlags), Hi: %s.Object, Kind: swiftcall.KindInt})\n", stringVar(i), stringVar(i))

		case "int", "int64", "uint8":
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(uintptr(%s)))\n", name)
		case "bool":
			fmt.Fprintf(b, "\tif %s { args = append(args, swiftcall.Int(1)) } else { args = append(args, swiftcall.Int(0)) }\n", name)
		case "float64":
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Float(math.Float64bits(%s)))\n", name)
		case "float32":
			// The bits of the Float in the low 32 of its s register,
			// as emitArg writes a top-level one.
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Float(uint64(math.Float32bits(%s))))\n", name)
		case "OptionalInt":
			// Two words: the payload, then a tag word that is 0 for
			// .some and 1 for .none, as emitArg writes a top-level
			// Int? (the shape path's optional of a one-word payload).
			fmt.Fprintf(b, "\tpay%d, tag%d := uintptr(0), uintptr(1)\n", i, i)
			fmt.Fprintf(b, "\tif %s.Some {\n\t\tpay%d, tag%d = uintptr(%s.Value), 0\n\t}\n", name, i, i, name)
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Arg{Lo: pay%d, Hi: tag%d, Kind: swiftcall.KindInt})\n", i, i)
		case "*CallbackStringVoid":
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Arg{Lo: %s.esc.Function(), Hi: %s.esc.Context(), Kind: swiftcall.KindInt})\n", name, name)
		default:
			panic(fmt.Sprintf("unhandled receiver argument type: %s", typ))
		}
	}
	return consumed
}

// emitStringRelease writes the release owed on the String built for
// parameter i and returns the flag, if any, the caller must set once Execute
// has made the call. A borrowed String is the caller's for good and is
// released on every exit. A consumed one is the callee's from the call on,
// but only from the call on: every exit before Execute -- a metadata or
// buffer failure, or Execute refusing before it calls -- still holds the +1
// FromUTF8 answered, and releases it here
// (TestOwnedStringReleasedBeforeCall).
func emitStringRelease(b *bytes.Buffer, i int, callerDestroys []bool) []string {
	if i < len(callerDestroys) && callerDestroys[i] {
		fmt.Fprintf(b, "\tdefer func() { _ = %s.Release() }()\n", stringVar(i))
		return nil
	}
	flag := fmt.Sprintf("consumed%d", i)
	fmt.Fprintf(b, "\t%s := false\n", flag)
	fmt.Fprintf(b, "\tdefer func() {\n\t\tif !%s {\n\t\t\t_ = %s.Release()\n\t\t}\n\t}()\n", flag, stringVar(i))
	return []string{flag}
}

// emitConsumed marks the consumed arguments [emitReceiverArgs] copied as
// taken by the callee. It is written directly after the Execute error check:
// a plan that returned no error made the call, and the callee owns an @in
// argument from its entry, whatever it answers. That includes a throw, so the
// mark precedes the x21 check (TestOwnedArgumentConsumedOnThrow,
// TestConsumedMarkedBeforeThrowCheck).
func emitConsumed(b *bytes.Buffer, consumed []string) {
	for _, flag := range consumed {
		fmt.Fprintf(b, "\t%s = true\n", flag)
	}
}

// setterParamType preserves each measured setter's public argument type.
// Optional values must retain their Some bit rather than accept raw tag words.
func setterParamType(goType string) string {
	switch goType {
	case "float32", "float64", "OptionalBool", "string", "OptionalString", "OptionalInt":
		return goType
	}
	return "int"
}

// setterArgPrelude builds an owned String or the measured optional tag.
// String storage is transferred to a consuming setter only after Execute
// accepts the call. Optional<String>.none is two zero words; Int?.none has
// tag one; Bool?.none uses the spare byte value two.
func setterArgPrelude(goType string) string {
	switch goType {
	case "string":
		return "\ttext, err := swiftstring.FromUTF8(x)\n\tif err != nil { return err }\n"
	case "OptionalString":
		return "\tvar text swiftstring.String\n\tif x.Some {\n\t\tvar err error\n\t\ttext, err = swiftstring.FromUTF8(x.Value)\n\t\tif err != nil { return err }\n\t}\n"
	case "OptionalInt":
		return "\ttag := uintptr(1)\n\tif x.Some { tag = 0 }\n"
	case "OptionalBool":
		return "\tword := uintptr(2)\n\tif x.Some {\n\t\tword = 0\n\t\tif x.Value {\n\t\t\tword = 1\n\t\t}\n\t}\n"
	}
	return ""
}

// setterArgExpr renders one logical argument, which may occupy two words.
// Its register class and word count must agree with the setter plan.
func setterArgExpr(goType string) string {
	switch goType {
	case "string", "OptionalString":
		return "swiftcall.Arg{Kind: swiftcall.KindInt, Lo: uintptr(text.CountAndFlags), Hi: text.Object}"
	case "OptionalInt":
		return "swiftcall.Arg{Kind: swiftcall.KindInt, Lo: uintptr(x.Value), Hi: tag}"
	case "float32":
		return "swiftcall.Float(uint64(math.Float32bits(x)))"
	case "float64":
		return "swiftcall.Float(math.Float64bits(x))"
	case "OptionalBool":
		// The word setterArgPrelude built, in x0 and nothing in x1.
		return "swiftcall.Int(word)"
	}
	return "swiftcall.Int(uintptr(x))"
}

// receiverResultExpr renders the tail of a receiver member: how the words the
// call answered in become the member's Go result, and the closing brace.
//
// Every case reads the SAME `result`, so the register the value comes back in
// is the plan's business and not this function's. What differs is the decode
// and, for a String, the release: a String result arrives at +1, so its bytes
// are copied into Go memory first and the one reference is released after,
// which is the order the shape-driven path measured.
func receiverResultExpr(goType string) string {
	switch goType {
	case "OptionalInt":
		return "\treturn OptionalIntFromTag(result.R1, result.R2), nil\n}\n\n"
	case "OptionalInt64":
		// Int64 fills its word exactly as Int does, so the payload is
		// in x0 and the tag in x1, the same two registers.
		return "\treturn OptionalInt64FromTag(result.R1, result.R2), nil\n}\n\n"
	case "OptionalUint64":
		return "\treturn OptionalUint64FromTag(result.R1, result.R2), nil\n}\n\n"
	case "OptionalBool":
		// One word: the low byte is 0, 1 or the .none byte 2.
		return "\treturn OptionalBoolFromSpare(result.R1), nil\n}\n\n"
	case "OptionalFloat64":
		// The Double's bits in x0 and the tag in x1; d0 carries nothing.
		return "\treturn OptionalFloat64FromTag(result.R1, result.R2), nil\n}\n\n"
	case "OptionalFloat32":
		// One packed word: the Float's bits low, the tag in byte 4.
		return "\treturn OptionalFloat32FromWord(result.R1), nil\n}\n\n"
	case "OptionalString":
		// .none is the one two-word value whose object word is zero.
		return "\tif result.R2 == 0 {\n\t\treturn OptionalString{}, nil\n\t}\n" +
			"\tret := swiftstring.String{CountAndFlags: uint64(result.R1), Object: result.R2}\n" +
			"\ttext, err := ret.GoString()\n\tif err != nil { return OptionalString{}, err }\n" +
			"\tif err := ret.Release(); err != nil { return OptionalString{}, err }\n" +
			"\treturn OptionalString{Value: text, Some: true}, nil\n}\n\n"
	case "string":
		return "\tret := swiftstring.String{CountAndFlags: uint64(result.R1), Object: result.R2}\n" +
			"\ttext, err := ret.GoString()\n\tif err != nil { return \"\", err }\n" +
			"\tif err := ret.Release(); err != nil { return \"\", err }\n" +
			"\treturn text, nil\n}\n\n"
	case "bool":
		// Swift answers a Bool in the low byte of the word.
		return "\treturn result.R1&1 != 0, nil\n}\n\n"
	case "float64":
		return "\treturn math.Float64frombits(uint64(result.F[0][0])), nil\n}\n\n"
	case "float32":
		return "\treturn math.Float32frombits(uint32(result.F[0][0])), nil\n}\n\n"
	case "int64":
		return "\treturn int64(result.R1), nil\n}\n\n"
	case "int32":
		return "\treturn int32(result.R1), nil\n}\n\n"
	case "int16":
		return "\treturn int16(result.R1), nil\n}\n\n"
	case "int8":
		return "\treturn int8(result.R1), nil\n}\n\n"
	case "uint":
		return "\treturn uint(result.R1), nil\n}\n\n"
	case "uint64":
		return "\treturn uint64(result.R1), nil\n}\n\n"
	case "uint32":
		return "\treturn uint32(result.R1), nil\n}\n\n"
	case "uint16":
		return "\treturn uint16(result.R1), nil\n}\n\n"
	case "uint8":
		return "\treturn uint8(result.R1), nil\n}\n\n"
	default:
		return "\treturn int(result.R1), nil\n}\n\n"
	}
}

// zeroValue is the Go zero literal for a receiver member's result type, which
// an early error return in a generated method has to name.
func zeroValue(goType string) string {
	switch goType {
	case "string":
		return `""`
	case "OptionalInt", "OptionalInt64", "OptionalUint64", "OptionalString", "OptionalBool", "OptionalFloat64", "OptionalFloat32":
		return goType + "{}"
	case "bool":
		return "false"
	case "float64", "float32":
		return "0"
	default:
		return "0"
	}
}

// paramNames returns Go parameter names a, b, c ... for a parameter list.
// Swift parameter names are not used: they are frequently Go keywords, and a
// positional name cannot collide with anything the generator emits.
func paramNames(n int) []string {
	out := make([]string, n)
	for i := range out {
		if i < 26 {
			out[i] = string(rune('a' + i))
			continue
		}
		out[i] = "a" + strconv.Itoa(i)
	}
	return out
}

// generatedTestUsesErrors reports whether emitVerify writes errors.Is or
// errors.As for this package. Keeping the import tied to those gates lets a
// Void-only package compile its generated differential test.
func generatedTestUsesErrors(bound []Binding, receivers []ReceiverBinding) bool {
	if packageUsesThrows(&Result{Bound: bound, Receivers: receivers}) || len(receivers) != 0 {
		return true
	}
	if _, _, ok := plainBinding(bound); ok {
		return true
	}
	if len(closureBindings(bound)) != 0 {
		return true
	}
	_, _, _, ok := ownedBinding(bound)
	return ok
}

// plainBinding is a binding whose Go call takes no owned value, used by the
// handle gates as a call that either succeeds or reports the handle rule.
// It returns the binding and the Go argument list for sample row 0.
func plainBinding(bound []Binding) (Binding, string, bool) {
	for _, bind := range bound {
		if bind.Result == "" || bind.bookmarkRead || bind.bookmarkResourceValues || bindingHasResilientParam(bind) {
			continue
		}
		_, goArgs := sampleArgs(bind, 0)
		return bind, goArgs, true
	}
	return Binding{}, "", false
}

// ownedBinding is a binding that takes a value another handle could have
// created. It returns the binding, the owned value's type name, and the
// arguments its constructor takes for sample row 0.
func ownedBinding(bound []Binding) (bind Binding, typeName, ctorArgs string, ok bool) {
	for _, b := range bound {
		// The gate's template spells one argument and one result, so
		// the binding it picks has to have exactly that. The constraint
		// used to be incidental -- every binding with a resilient
		// struct parameter took only that parameter and returned a
		// value -- and B4's inout is the first that does not: it takes
		// the value plus two scalars and answers with an effect.
		if len(b.ParamShapes) != 1 || b.Result == "" {
			continue
		}
		for i, s := range b.ParamShapes {
			if s.kind == shapeStruct && !s.frozen {
				return b, s.structName, structGoFields(s, 0, i), true
			}
		}
	}
	return Binding{}, "", "", false
}

// emitHandleGates writes the tests that hold the handle contract: that
// importing the package loads nothing, that a missing image and a missing
// symbol are errors rather than panics, that two handles over one image are
// independent, and that a call after Close, a second Close and a value used
// across handles each land where the one rule puts them.
func (g *Generator) emitHandleGates(b *bytes.Buffer, bound []Binding, receivers []ReceiverBinding) {
	b.WriteString("// lib is the handle every case in this file runs on. It is opened in\n")
	b.WriteString("// TestMain rather than at import, which is the whole of the contract\n")
	b.WriteString("// TestImportOpensNothing measures.\n")
	b.WriteString("var (\n\tlib *Handle\n\timageErr error\n\timportImageOpens int64\n")
	b.WriteString("\t// hashSeedFromEnv records whether the RUN asked for a\n")
	b.WriteString("\t// deterministic Hasher seed, read before TestMain sets the\n")
	b.WriteString("\t// variable for this process.\n\thashSeedFromEnv bool\n")
	if len(receivers) > 0 {
		b.WriteString("\timportRuntimeOpens int64\n")
	}
	b.WriteString(")\n\n")

	if packageUsesMainActor(&Result{Bound: bound}) {
		b.WriteString("// mainLoop drains libdispatch's main queue for the @MainActor\n")
		b.WriteString("// bindings in this package. init locks this goroutine to the main\n")
		b.WriteString("// thread before anything can move it off.\n")
		b.WriteString("var mainLoop *swiftmainloop.Loop\n\n")
		b.WriteString("func init() { runtime.LockOSThread() }\n\n")
	} else if packageReadsAmbientThreadState(&Result{Bound: bound}) {
		// A binding that reads ambient thread state is compared against
		// an oracle that is on its own process's main thread. Pinning
		// the main goroutine here takes the main thread out of the
		// scheduler's pool, so no test goroutine can land on it and the
		// comparison stops depending on which thread the scheduler
		// happened to pick. See emitAmbientThreadDifferential.
		b.WriteString("// init locks the main goroutine to the main OS thread, which takes\n")
		b.WriteString("// that thread out of the pool the scheduler draws test goroutines\n")
		b.WriteString("// from. TestAmbientThreadStateDifferential rests on that: it is what\n")
		b.WriteString("// makes this process's answer about the main thread a constant\n")
		b.WriteString("// rather than a race with the scheduler.\n")
		b.WriteString("func init() { runtime.LockOSThread() }\n\n")
	}
	b.WriteString("func TestMain(m *testing.M) {\n")
	if packageUsesMainActor(&Result{Bound: bound}) {
		b.WriteString("\truntime.LockOSThread()\n")
		b.WriteString("\tvar loopErr error\n\tmainLoop, loopErr = swiftmainloop.New()\n")
		b.WriteString("\tif loopErr != nil {\n\t\tfmt.Fprintln(os.Stderr, loopErr)\n\t\tos.Exit(1)\n\t}\n")
	}
	// Swift's Hasher reads SWIFT_DETERMINISTIC_HASHING once, when
	// libswiftCore loads, and without it seeds the process from random
	// bytes. Anything the stdlib prints in a Set's or Dictionary's
	// iteration order then renders differently here and in the oracle
	// process, which is a fact about two seeds rather than about the
	// binding. Setting it here, before Open brings libswiftCore in, fixes
	// this process's seed; the oracle inherits the variable through the
	// environment Verify gives its subprocess, so both sides iterate in
	// one order. The hash differential is the one test that wants the
	// seeds to differ by default, and it reads hashSeedFromEnv rather
	// than the environment this line has just written.
	b.WriteString("\t_, hashSeedFromEnv = os.LookupEnv(\"SWIFT_DETERMINISTIC_HASHING\")\n")
	b.WriteString("\tos.Setenv(\"SWIFT_DETERMINISTIC_HASHING\", \"1\")\n")
	b.WriteString("\t// Read before opening anything: TestMain runs after every package\n")
	b.WriteString("\t// init, so a non-zero count here is init-time loading.\n")
	b.WriteString("\timportImageOpens = swiftcall.OpenCount()\n")
	if len(receivers) > 0 {
		b.WriteString("\timportRuntimeOpens = swiftruntime.OpenCount()\n")
	}
	b.WriteString("\tvar err error\n\tlib, err = Open(libraryPath)\n")
	// A host without the image is not a failure of this package and it is
	// not a pass either. Exiting non-zero would report a broken package on
	// every host that does not ship the library; exiting zero in silence
	// would report success for a package that called nothing. So the
	// failure is recorded, printed once, and turned into a skip in every
	// test that needs the image -- a skip go test counts and prints.
	b.WriteString("\tif err != nil {\n\t\timageErr = err\n")
	fmt.Fprintf(b, "\t\tfmt.Fprintf(os.Stderr, %q, libraryPath, err)\n",
		"swiftgen: the image this package binds is not on this host, so every test that calls it is skipped: %s: %v\n")
	b.WriteString("\t}\n")
	if packageUsesMainActor(&Result{Bound: bound}) {
		// This package binds at least one @MainActor declaration. Its
		// executor is libdispatch's main queue, and a call to one in a
		// process whose main thread does not drain that queue does not
		// fail: it never resumes. So the suite runs on another
		// goroutine and this thread — the main one — drains.
		b.WriteString("\tdone := make(chan int, 1)\n")
		b.WriteString("\tgo func() {\n\t\tc := m.Run()\n\t\tmainLoop.Stop()\n\t\tdone <- c\n\t}()\n")
		b.WriteString("\tif err := mainLoop.Run(); err != nil {\n\t\tfmt.Fprintln(os.Stderr, err)\n\t\tos.Exit(1)\n\t}\n")
		b.WriteString("\tcode := <-done\n")
	} else {
		b.WriteString("\tcode := m.Run()\n")
	}
	b.WriteString("\tif lib != nil {\n\t\tif err := lib.Close(); err != nil {\n\t\t\tfmt.Fprintln(os.Stderr, err)\n\t\t\tos.Exit(1)\n\t\t}\n\t}\n")
	b.WriteString("\tos.Exit(code)\n}\n\n")

	if packageUsesMainActor(&Result{Bound: bound}) {
		b.WriteString("// TestMainActorPumpIsRunning is the control for every @MainActor row\n")
		b.WriteString("// in this package's differential. Those rows do not fail without the\n")
		b.WriteString("// pump, they hang, and a hang is a timeout with no name attached.\n")
		b.WriteString("func TestMainActorPumpIsRunning(t *testing.T) {\n")
		b.WriteString("\tran := make(chan bool, 1)\n")
		b.WriteString("\tmainLoop.Do(func() { ran <- swiftmainloop.OnMainThread() })\n")
		b.WriteString("\tselect {\n\tcase onMain := <-ran:\n")
		b.WriteString("\t\tif !onMain {\n\t\t\tt.Fatal(\"the pump ran a block off the main thread\")\n\t\t}\n")
		b.WriteString("\tcase <-time.After(60 * time.Second):\n")
		b.WriteString("\t\tt.Fatal(\"the main-thread pump did not run a block; every @MainActor row in this package would hang\")\n\t}\n}\n\n")
	}

	b.WriteString("// requireImage skips a test that cannot run without the image this\n")
	b.WriteString("// package was generated against. The skip names the image and the error\n")
	b.WriteString("// Open gave, so a run on a host that does not have it is loud: a test\n")
	b.WriteString("// that reported success there would be reporting that it did nothing.\n")
	b.WriteString("func requireImage(t *testing.T) {\n\tt.Helper()\n")
	if g.Module == "CoreAIDelegates" {
		b.WriteString("\tif lib == nil {\n\t\tfixture.Foreign(t, \"%s did not open on this host, so no call in this package can be made: %v\", libraryPath, imageErr)\n\t}\n}\n\n")
	} else {
		b.WriteString("\tif lib == nil {\n\t\tt.Skipf(\"%s did not open on this host, so no call in this package can be made: %v\", libraryPath, imageErr)\n\t}\n}\n\n")
	}

	b.WriteString("// TestImportOpensNothing requires that importing this package opened no\n")
	b.WriteString("// image and did no runtime work. A generated package that resolved its\n")
	b.WriteString("// symbols in an init would report a missing image by panicking inside a\n")
	b.WriteString("// package the caller only imported.\n")
	b.WriteString("func TestImportOpensNothing(t *testing.T) {\n\trequireImage(t)\n")
	b.WriteString("\tif importImageOpens != 0 {\n\t\tt.Errorf(\"importing this package opened %d images, want 0\", importImageOpens)\n\t}\n")
	if len(receivers) > 0 {
		b.WriteString("\tif importRuntimeOpens != 0 {\n\t\tt.Errorf(\"importing this package opened the Swift runtime %d times, want 0\", importRuntimeOpens)\n\t}\n")
	}
	b.WriteString("}\n\n")

	b.WriteString("// TestOpenMissingImage requires a missing image to be an error from Open.\n")
	b.WriteString("func TestOpenMissingImage(t *testing.T) {\n")
	b.WriteString("\th, err := Open(filepath.Join(t.TempDir(), \"libnotthere.dylib\"))\n")
	b.WriteString("\tif err == nil {\n\t\th.Close()\n\t\tt.Fatal(\"Open of a missing image returned no error\")\n\t}\n}\n\n")

	b.WriteString("// TestOpenRefusesAHostBelowTheDeploymentTarget requires the version check\n")
	b.WriteString("// Open makes to have both directions: this host satisfies the target this\n")
	b.WriteString("// package was generated for, and a target above the host is refused. A\n")
	b.WriteString("// check that refused everything would satisfy the second alone.\n")
	b.WriteString("func TestOpenRefusesAHostBelowTheDeploymentTarget(t *testing.T) {\n")
	b.WriteString("\tif err := swiftcall.RequireMacOS(minimumMacOS); err != nil {\n")
	b.WriteString("\t\tt.Skipf(\"foreign environment: this host does not satisfy the target this package was generated for: %v\", err)\n\t}\n")
	b.WriteString("\tif err := swiftcall.RequireMacOS(\"99.0\"); err == nil {\n")
	b.WriteString("\t\tt.Fatal(\"a target of macOS 99.0 was accepted on this host, so Open compares nothing\")\n\t}\n}\n\n")

	b.WriteString("// TestOpenMissingSymbol requires an image that opens but does not hold\n")
	b.WriteString("// this module's symbols to be an error from Open, not a call that faults\n")
	b.WriteString("// later against a null address.\n")
	b.WriteString("func TestOpenMissingSymbol(t *testing.T) {\n")
	b.WriteString("\tif err := swiftcall.RequireMacOS(minimumMacOS); err != nil {\n")
	b.WriteString("\t\tt.Skipf(\"foreign environment: this host does not satisfy the target this package was generated for: %v\", err)\n\t}\n")
	b.WriteString("\th, err := Open(\"/usr/lib/libSystem.B.dylib\")\n")
	b.WriteString("\tif err == nil {\n\t\th.Close()\n\t\tt.Fatal(\"Open of an image without this module returned no error\")\n\t}\n")
	b.WriteString("\tif !strings.Contains(err.Error(), \"resolve \") {\n\t\tt.Fatalf(\"Open reported %v, want a symbol resolution failure\", err)\n\t}\n}\n\n")

	bind, goArgs, hasCall := plainBinding(bound)
	if hasCall {
		call := fmt.Sprintf("%s(%s)", bind.GoName, goArgs)
		b.WriteString("// TestHandlesAreIndependent requires two handles over the same image to\n")
		b.WriteString("// share no state: distinct generations, and closing one leaves the other\n")
		b.WriteString("// calling.\n")
		b.WriteString("func TestHandlesAreIndependent(t *testing.T) {\n\trequireImage(t)\n")
		b.WriteString("\tfirst, err := Open(libraryPath)\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n")
		b.WriteString("\tsecond, err := Open(libraryPath)\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n")
		b.WriteString("\tif first.gen == second.gen {\n\t\tt.Fatalf(\"two handles share generation %d\", first.gen)\n\t}\n")
		b.WriteString("\tif err := first.Close(); err != nil {\n\t\tt.Fatal(err)\n\t}\n")
		if strings.HasPrefix(bind.Result, "*") {
			// The call answers an owned value, and this is the one
			// call in the gate that succeeds. Discarding it drops a
			// ManagedValue with its buffer still pinned, and
			// runtime.Pinner panics the process at the next
			// collection -- from the finalizer goroutine, so the
			// report names neither this test nor the value. Measured
			// 2026-09-19: this is the whole of the Pinner panic the
			// foundation package raised.
			fmt.Fprintf(b, "\tkept, err := second.%s\n\tif err != nil {\n\t\tt.Fatalf(\"closing one handle broke another: %%v\", err)\n\t}\n\tif err := kept.Close(); err != nil {\n\t\tt.Fatal(err)\n\t}\n", call)
		} else {
			fmt.Fprintf(b, "\tif _, err := second.%s; err != nil {\n\t\tt.Fatalf(\"closing one handle broke another: %%v\", err)\n\t}\n", call)
		}
		fmt.Fprintf(b, "\tif _, err := first.%s; !errors.Is(err, swiftcall.ErrClosed) {\n\t\tt.Fatalf(\"call on the closed handle = %%v, want swiftcall.ErrClosed\", err)\n\t}\n", call)
		b.WriteString("\tif err := second.Close(); err != nil {\n\t\tt.Fatal(err)\n\t}\n}\n\n")

		b.WriteString("// TestCallAfterClose requires a call on a closed handle to report\n")
		b.WriteString("// swiftcall.ErrClosed, and a new value from one to be refused by the\n")
		b.WriteString("// same rule.\n")
		b.WriteString("func TestCallAfterClose(t *testing.T) {\n\trequireImage(t)\n")
		b.WriteString("\th, err := Open(libraryPath)\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n")
		b.WriteString("\tif err := h.Close(); err != nil {\n\t\tt.Fatal(err)\n\t}\n")
		fmt.Fprintf(b, "\tif _, err := h.%s; !errors.Is(err, swiftcall.ErrClosed) {\n\t\tt.Fatalf(\"call after Close = %%v, want swiftcall.ErrClosed\", err)\n\t}\n", call)
		if len(receivers) > 0 {
			r := receivers[0]
			ctor := "New" + r.GoName
			if len(r.Initializers) > 0 {
				ctor = r.Initializers[0].GoName
			}
			fmt.Fprintf(b, "\tif _, err := h.%s(%s); !errors.Is(err, swiftcall.ErrClosed) {\n\t\tt.Fatalf(\"new value after Close = %%v, want swiftcall.ErrClosed\", err)\n\t}\n",
				ctor, g.receiverPropertyGoArgs(r, 0))
		}
		b.WriteString("}\n\n")
	}

	b.WriteString("// TestDoubleClose requires the second Close to report nothing: the rule\n")
	b.WriteString("// finds the generation already dropped.\n")
	b.WriteString("func TestDoubleClose(t *testing.T) {\n\trequireImage(t)\n")
	b.WriteString("\th, err := Open(libraryPath)\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n")
	b.WriteString("\tif err := h.Close(); err != nil {\n\t\tt.Fatal(err)\n\t}\n")
	b.WriteString("\tif err := h.Close(); err != nil {\n\t\tt.Fatalf(\"second Close = %v, want nil\", err)\n\t}\n}\n\n")

	if len(receivers) > 0 {
		r := receivers[0]
		ctor := "New" + r.GoName
		if len(r.Initializers) > 0 {
			ctor = r.Initializers[0].GoName
		}
		read := ""
		// valued says whether the expression yields a value before its
		// error. A property always does. A method does not when its
		// wrapper answers an error alone, which is what emitVoidMethod
		// and the value chain's mutating route both write: a guard that
		// discards a first result there does not compile. It went
		// unnoticed while every receiver reaching this gate had a
		// property, or a method that answered something; the first one
		// whose members were a mutating Void method and an owned-result
		// one generated a package that would not build.
		valued := true
		switch {
		case len(r.Properties) > 0:
			read = r.Properties[0].GoName + "()"
		case len(r.Methods) > 0:
			m := r.Methods[0]
			read = m.GoName + "(" + receiverMethodGoArgs(r, m, 0) + ")"
			valued = m.Async || m.Result != "" || m.ValueResult != ""
		}
		if read != "" {
			b.WriteString("// TestValueOutlivesItsHandle requires a borrowed value to stop working\n")
			b.WriteString("// when the handle that owns it is closed: the value's generation no\n")
			b.WriteString("// longer matches its handle's.\n")
			b.WriteString("func TestValueOutlivesItsHandle(t *testing.T) {\n\trequireImage(t)\n")
			b.WriteString("\th, err := Open(libraryPath)\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n")
			fmt.Fprintf(b, "\tv, err := h.%s(%s)\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n", ctor, g.receiverPropertyGoArgs(r, 0))
			// The value deliberately outlives its handle, and it
			// still owns Swift storage. Dropping it leaks, and for
			// a resilient struct the leak is loud: the buffer is
			// pinned, so the next collection panics the process
			// with "runtime.Pinner: found leaking pinned pointer".
			// Close is exempt from the generation check for
			// exactly this case, which is what makes closing it
			// after the handle legal.
			//
			// This was invisible until K2. The only receivers this
			// gate had ever been emitted for were classes, whose
			// value holds a reference and no pinner; the first
			// resilient-struct receiver turned the same omission
			// into a panic.
			b.WriteString("\tdefer func() {\n\t\tif err := v.Close(); err != nil {\n\t\t\tt.Error(err)\n\t\t}\n\t}()\n")
			b.WriteString("\tif err := h.Close(); err != nil {\n\t\tt.Fatal(err)\n\t}\n")
			assign := "_, err :="
			if !valued {
				assign = "err :="
			}
			fmt.Fprintf(b, "\tif %s v.%s; !errors.Is(err, swiftcall.ErrClosed) {\n\t\tt.Fatalf(\"value read after its handle closed = %%v, want swiftcall.ErrClosed\", err)\n\t}\n}\n\n", assign, read)
		}
	}

	if closures := closureBindings(bound); len(closures) > 0 {
		b.WriteString("// TestClosureAfterHandleClosed requires a closure whose handle was\n")
		b.WriteString("// closed while Swift held it not to run the caller's func again. The\n")
		b.WriteString("// callee is nonescaping, so the only way to reach that state is from\n")
		b.WriteString("// inside the closure: Swift calls Go, and Go closes the handle.\n")
		b.WriteString("//\n")
		b.WriteString("// A callee that invokes the closure once has nothing to suppress and\n")
		b.WriteString("// answers normally; one that invokes it again must not reach the\n")
		b.WriteString("// caller's func, and must say so with swiftcall.ErrClosed.\n")
		b.WriteString("func TestClosureAfterHandleClosed(t *testing.T) {\n\trequireImage(t)\n")
		for _, c := range closures {
			fmt.Fprintf(b, "\tt.Run(%q, func(t *testing.T) {\n", c.bind.GoName)
			b.WriteString("\t\th, err := Open(libraryPath)\n\t\tif err != nil {\n\t\t\tt.Fatal(err)\n\t\t}\n")
			b.WriteString("\t\tdefer h.Close()\n")
			b.WriteString("\t\tcalls, after := 0, 0\n")
			fmt.Fprintf(b, "\t\t_, err = h.%s(%s)\n", c.bind.GoName, closureCallArgs(c.bind, c.param,
				"func(x int) int {\n\t\t\tif calls > 0 {\n\t\t\t\tafter++\n\t\t\t}\n\t\t\tcalls++\n\t\t\tif err := h.Close(); err != nil {\n\t\t\t\tt.Error(err)\n\t\t\t}\n\t\t\treturn x\n\t\t}"))
			b.WriteString("\t\tif calls == 0 {\n\t\t\tt.Fatal(\"the closure never ran\")\n\t\t}\n")
			b.WriteString("\t\tif after != 0 {\n\t\t\tt.Fatalf(\"the closure ran %d times after its handle was closed\", after)\n\t\t}\n")
			b.WriteString("\t\tif err != nil && !errors.Is(err, swiftcall.ErrClosed) {\n\t\t\tt.Fatalf(\"call with a closed handle = %v, want nil or swiftcall.ErrClosed\", err)\n\t\t}\n")
			b.WriteString("\t})\n")
		}
		b.WriteString("}\n\n")

		b.WriteString("// TestClosureLoansAreReturned requires every closure a binding lends\n")
		b.WriteString("// to be returned when that binding returns. A leaked loan keeps a Go\n")
		b.WriteString("// func reachable from a token Swift no longer holds, which is the\n")
		b.WriteString("// nonescaping contract read backwards.\n")
		b.WriteString("func TestClosureLoansAreReturned(t *testing.T) {\n\trequireImage(t)\n")
		b.WriteString("\tbefore := swiftclosure.Loans()\n")
		for _, c := range closures {
			fmt.Fprintf(b, "\tif _, err := lib.%s(%s); err != nil {\n\t\tt.Fatal(err)\n\t}\n",
				c.bind.GoName, closureCallArgs(c.bind, c.param, "func(x int) int { return x }"))
		}
		b.WriteString("\tif after := swiftclosure.Loans(); after != before {\n")
		b.WriteString("\t\tt.Fatalf(\"live loans went from %d to %d\", before, after)\n\t}\n}\n\n")
	}

	if ob, typeName, ctorArgs, ok := ownedBinding(bound); ok {
		b.WriteString("// TestCrossHandleValue requires a value created by one handle to be\n")
		b.WriteString("// refused by another. Two handles over one image resolve the same\n")
		b.WriteString("// symbols, so nothing about the call would fault; only the rule\n")
		b.WriteString("// separates them.\n")
		b.WriteString("func TestCrossHandleValue(t *testing.T) {\n\trequireImage(t)\n")
		b.WriteString("\tother, err := Open(libraryPath)\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n")
		ctor := "New" + typeName
		for _, r := range receivers {
			if r.GoName == typeName {
				ctor = r.primaryConstructor()
				break
			}
		}
		fmt.Fprintf(b, "\tv, err := other.%s(%s)\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n", ctor, ctorArgs)
		fmt.Fprintf(b, "\tif _, err := lib.%s(v); !errors.Is(err, swiftcall.ErrForeignHandle) {\n\t\tt.Fatalf(\"another handle's value = %%v, want swiftcall.ErrForeignHandle\", err)\n\t}\n", ob.GoName)
		fmt.Fprintf(b, "\tif _, err := other.%s(v); err != nil {\n\t\tt.Fatalf(\"its own handle's value = %%v, want no error\", err)\n\t}\n", ob.GoName)
		b.WriteString("\tif err := v.Close(); err != nil {\n\t\tt.Fatal(err)\n\t}\n")
		b.WriteString("\tif err := other.Close(); err != nil {\n\t\tt.Fatal(err)\n\t}\n}\n\n")
	}
}

// A closureBinding is a binding that lends one closure, and which parameter
// that is.
type closureBinding struct {
	bind  Binding
	param int
}

// closureBindings are the bindings whose lifetime gate can be written: one
// closure parameter, and every other parameter one the sample rows can
// spell.
func closureBindings(bound []Binding) []closureBinding {
	var out []closureBinding
	for _, bind := range bound {
		found := -1
		ok := true
		for i, s := range bind.ParamShapes {
			switch {
			case s.kind == shapeClosure && found < 0:
				found = i
			case s.kind == shapeScalar || s.kind == shapeSubword || s.kind == shapeDouble || s.kind == shapeFloat:
			default:
				ok = false
			}
		}
		if ok && found >= 0 {
			out = append(out, closureBinding{bind: bind, param: found})
		}
	}
	return out
}

// closureCallArgs renders a call's Go arguments for sample row 0 with the
// closure at index k replaced by the given expression.
func closureCallArgs(bind Binding, k int, fn string) string {
	var out []string
	for i, s := range bind.ParamShapes {
		if i == k {
			out = append(out, fn)
			continue
		}
		_, goLit := sampleShape(s, 0, i)
		out = append(out, goLit)
	}
	return strings.Join(out, ", ")
}

// receiverMethodSampleSwift and receiverMethodSampleGo render the sample
// value of a method's parameter i in row r, as a Swift and as a Go literal.
//
// A throwing method's integer parameters follow throwSampleInt rather than
// the ordinary schedule, so that both branches of the method's predicate are
// taken across the rows; a differential that only ever saw the success
// branch would agree with a binding that never read x21.
func receiverMethodSampleSwift(receiver ReceiverBinding, method MethodBinding, row, i int) string {
	if method.URLResourceKeys {
		return "[.isDirectoryKey]"
	}
	if len(method.formatURLRows) > 0 {
		swift, _ := formatURLSample(method, row)
		return swift
	}
	typ := method.Params[i]
	if method.Throws && (typ == "int" || typ == "int64") {
		return strconv.Itoa(throwSampleInt(row, i))
	}
	return receiverSampleSwift(typ, row, i+len(receiver.InitParams))
}

func receiverMethodSampleGo(receiver ReceiverBinding, method MethodBinding, row, i int) string {
	if method.URLResourceKeys {
		return "[]string{\"NSURLIsDirectoryKey\"}"
	}
	if len(method.formatURLRows) > 0 {
		_, goExpr := formatURLSample(method, row)
		return goExpr
	}
	typ := method.Params[i]
	if method.Throws && (typ == "int" || typ == "int64") {
		return strconv.Itoa(throwSampleInt(row, i))
	}
	return receiverSampleGo(typ, row, i+len(receiver.InitParams))
}

// receiverMethodGoArgs renders the Go arguments of one method of a receiver for
// one sample row.
func receiverMethodGoArgs(receiver ReceiverBinding, method MethodBinding, row int) string {
	var out []string
	for i := range method.Params {
		out = append(out, receiverMethodSampleGo(receiver, method, row, i))
	}
	return strings.Join(out, ", ")
}

// swiftSelector renders an argument label list the way Swift writes a
// declaration's selector: "a:b:" for two labelled arguments, "_:" for a
// wildcard. It is what distinguishes the members of an overload set from one
// another, so it is what the generated doc comment names them by.
func swiftSelector(labels []string) string {
	var b strings.Builder
	for _, label := range labels {
		if label == "" {
			b.WriteString("_:")
			continue
		}
		b.WriteString(label)
		b.WriteString(":")
	}
	return b.String()
}

// emitReceiverInitializers writes constructors sharing owned value storage.
func (g *Generator) emitReceiverInitializers(b *bytes.Buffer, pkg string, receiver ReceiverBinding, metadataName string) {
	typeName := receiver.GoName
	for _, in := range receiver.initializers() {
		if in.templateVariables {
			emitTemplateVariables(b, in, metadataName)
			continue
		}
		if in.InitIdentity == templateConstructorIdentity {
			emitTemplateConstructor(b, in, metadataName)
			continue
		}
		if in.searchPath {
			emitSearchPath(b, in, metadataName)
			continue
		}
		if in.fileSystemRepresentation {
			emitFileSystemRepresentation(b, in, metadataName)
			continue
		}
		if in.templateArrayShape.kind == shapeArray {
			emitTemplateArrayLiteral(b, in, metadataName)
			continue
		}
		if in.bookmarkResolution {
			emitURLBookmarkResolution(b, in, metadataName)
			continue
		}
		if in.InitIdentity == aliasResolutionIdentity {
			emitAliasResolutionInitializer(b, receiver, in)
			continue
		}
		words, _ := receiverInitWords(receiver.IsClass, in.Plan)
		fmt.Fprintf(b, "func (lib *Handle) %s(", in.GoName)
		for i, typ := range in.Params {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(b, "a%d %s", i, typ)
		}
		fmt.Fprintf(b, ") (*%s, error) {\n", typeName)
		b.WriteString("\tif err := lib.check(); err != nil { return nil, err }\n")
		for _, i := range in.nonnegative {
			fmt.Fprintf(b, "\tif a%d < 0 { return nil, fmt.Errorf(%q) }\n", i, pkg+": "+in.GoName+": negative count")
		}
		b.WriteString("\tmeta, err := " + planVar(metadataName) + ".Execute(lib." + symbolVar(metadataName) + ", 0, 0, nil)\n\tif err != nil { return nil, err }\n")
		b.WriteString("\targs := make([]swiftcall.Arg, 0, " + strconv.Itoa(len(in.Params)) + ")\n")
		consumed := emitReceiverArgs(b, in.Params, "a", "nil", in.CallerDestroys, typeName, "lib")
		thrownErr := fmt.Sprintf("%q", pkg+": "+in.GoName+": %w")
		if receiver.IsClass {
			fmt.Fprintf(b, "\tobject, err := %s.Execute(lib.%s, meta.R1, 0, args)\n", planVar(in.PlanName), symbolVar(in.PlanName))
			b.WriteString("\tif err != nil { return nil, err }\n")
			emitConsumed(b, consumed)
			if in.Throws {
				// A failing allocating initializer has already
				// released the instance it allocated, so x0 is
				// not an object and is not read; the box in x21
				// is the caller's at +1 and one release destroys
				// it.
				b.WriteString("\tif object.Err != 0 {\n")
				b.WriteString("\t\tthrown := swiftruntime.ExtractError(object.Err)\n")
				b.WriteString("\t\tlib.runtime.ErrorRelease(object.Err)\n")
				fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%s, thrown)\n\t}\n", thrownErr)
			}
			fmt.Fprintf(b, "\treturn &%s{lib: lib, gen: lib.gen, object: object.R1}, nil\n}\n\n", typeName)
		} else if in.Failable {
			b.WriteString("\ttyp, err := lib.runtime.TypeFromPointer(meta.R1)\n\tif err != nil { return nil, err }\n")
			b.WriteString("\toptType, err := lib.runtime.OptionalType(typ)\n\tif err != nil { return nil, err }\n")
			b.WriteString("\toptVal, err := swiftruntime.NewManagedValue(optType)\n\tif err != nil { return nil, err }\n")
			fmt.Fprintf(b, "\t_, err = %s.Execute(lib.%s, 0, uintptr(optVal.Pointer()), args)\n", planVar(in.PlanName), symbolVar(in.PlanName))
			b.WriteString("\tif err != nil { optVal.Discard(); return nil, err }\n")
			emitConsumed(b, consumed)
			b.WriteString("\toptVal.SetInitialized()\n")
			b.WriteString("\ttag, err := typ.SinglePayloadTag(optVal.Pointer(), 1)\n")
			b.WriteString("\tif err != nil {\n\t\tif dErr := optVal.Destroy(); dErr != nil { err = errors.Join(err, dErr) }\n\t\treturn nil, err\n\t}\n")
			b.WriteString("\tif tag > 1 {\n\t\terr := fmt.Errorf(\"invalid optional tag %d\", tag)\n\t\tif dErr := optVal.Destroy(); dErr != nil { err = errors.Join(err, dErr) }\n\t\treturn nil, err\n\t}\n")
			b.WriteString("\tif tag == 1 {\n\t\tif err := optVal.Destroy(); err != nil { return nil, err }\n\t\treturn nil, nil\n\t}\n")
			b.WriteString("\tvalue, err := swiftruntime.NewManagedValue(typ)\n\tif err != nil {\n\t\tif dErr := optVal.Destroy(); dErr != nil { err = errors.Join(err, dErr) }\n\t\treturn nil, err\n\t}\n")
			b.WriteString("\tif err := value.InitializeCopy(optVal.Pointer()); err != nil {\n")
			b.WriteString("\t\tvalue.Discard()\n\t\tif dErr := optVal.Destroy(); dErr != nil { err = errors.Join(err, dErr) }\n\t\treturn nil, err\n\t}\n")
			b.WriteString("\tif err := optVal.Destroy(); err != nil {\n\t\tif dErr := value.Destroy(); dErr != nil { err = errors.Join(err, dErr) }\n\t\treturn nil, err\n\t}\n")
			fmt.Fprintf(b, "\treturn &%s{lib: lib, gen: lib.gen, value: value}, nil\n}\n\n", typeName)
		} else {
			b.WriteString("\ttyp, err := lib.runtime.TypeFromPointer(meta.R1)\n\tif err != nil { return nil, err }\n")
			if words > 0 {
				emitDirectResultGuard(b, words, "typ", pkg+": "+in.GoName+": direct result layout mismatch: %v")
			}
			b.WriteString("\tvalue, err := swiftruntime.NewManagedValue(typ)\n\tif err != nil { return nil, err }\n")
			if in.Throws {
				// Only the returning path initializes a value. A
				// throw discards storage without a witness and
				// releases the box in x21 before any result read.
				fmt.Fprintf(b, "\tresult, err := %s.Execute(lib.%s, meta.R1, uintptr(value.Pointer()), args)\n", planVar(in.PlanName), symbolVar(in.PlanName))
				b.WriteString("\tif err != nil { value.Discard(); return nil, err }\n")
				emitConsumed(b, consumed)
				b.WriteString("\tif result.Err != 0 {\n")
				b.WriteString("\t\tvalue.Discard()\n")
				b.WriteString("\t\tthrown := swiftruntime.ExtractError(result.Err)\n")
				b.WriteString("\t\tlib.runtime.ErrorRelease(result.Err)\n")
				fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%s, thrown)\n\t}\n", thrownErr)
			} else {
				result := "_, err ="
				if words > 0 {
					result = "result, err :="
				}
				fmt.Fprintf(b, "\t%s %s.Execute(lib.%s, meta.R1, uintptr(value.Pointer()), args)\n", result, planVar(in.PlanName), symbolVar(in.PlanName))
				b.WriteString("\tif err != nil { value.Discard(); return nil, err }\n")
				emitConsumed(b, consumed)
			}
			if words > 0 {
				emitDirectResultStore(b, words, "value", "result")
			}
			b.WriteString("\tvalue.SetInitialized()\n")
			if words > 0 {
				b.WriteString("\truntime.KeepAlive(value)\n")
			}
			fmt.Fprintf(b, "\treturn &%s{lib: lib, gen: lib.gen, value: value}, nil\n}\n\n", typeName)
		}
	}
}
