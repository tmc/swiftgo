package swiftgen

import (
	"bytes"
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// An async member of a receiver: F2's third lifted shape.
//
// The receiver travels in x20 at entry. Read out of the compiler's own
// output on this fixture, F2xBox.step begins "mov x8, x20; str x8, [x22,
// #0x48]" — the receiver arrives in x20 and is spilled into the callee's own
// async context before the first suspension, and the resume funclet reloads it
// from there. Run from Go with x20 written, the call answers what Swift's own
// awaited answer is; run with the one instruction that writes x20 removed, the
// process segfaults. That is the whole of the placement.
//
// Two things are refused here rather than attempted.
//
// The class must be FINAL. A non-final class's async member is reached through
// the dispatch thunk pair Tj and TjTu, and the thunk allocates the real
// callee's frame ITSELF, at a size it reads at run time out of the receiver's
// dynamic type. So the 32 that TjTu declares is the thunk's own frame and
// nothing else, no symbol can tell a caller the overridden body's size, and
// dlsym of the direct Tu returns nothing at all for such a declaration. The
// rule is decided from the symbol table, which is why a final method of a
// non-final class — which does export its direct pair — is not what finality
// is being read for here: the declaration's own class is.
//
// A struct's async instance member is refused too. A struct method's self is
// not a reference and its placement across a suspension was not measured.

// asyncMethodBinding builds one async method of a receiver.
func (g *Generator) asyncMethodBinding(d *swiftinterface.Decl, gr *receiverGroup, typeName, goName string, params, labels []string, _ string) (MethodBinding, bool) {
	if !gr.isClass || !d.ParentFinal {
		return MethodBinding{}, false
	}
	if g.asyncCommonRefusal(d) != "" {
		return MethodBinding{}, false
	}
	res, why := g.asyncResultOf(d.Results)
	if why != "" || res.kind != swiftcall.AsyncResultInt {
		// An async member returning indirectly composes two placements
		// this slice measured separately — the receiver in x20 and the
		// buffer in x0 — and never in one call.
		return MethodBinding{}, false
	}
	if _, _, _, _, why := g.asyncParams(d, 0); why != "" {
		return MethodBinding{}, false
	}
	fromExtension := d.Scope == swiftinterface.ScopeExtension
	module := g.manglingModuleOf(d)
	if fromExtension {
		module = g.extensionManglingModuleOf(d)
	}
	if module == "" {
		return MethodBinding{}, false
	}
	symbol, err := swiftmangle.MangleFunc(swiftmangle.Func{
		Module:        module,
		NominalModule: gr.manglingModule,
		Name:          d.Name,
		Nominal:       typeName,
		NominalKind:   gr.kind,
		Params:        swiftParamTypes(d.Params),
		Labels:        labels,
		Result:        d.Results[0],
		Async:         true,
		Throws:        d.IsThrows,
		// Reached from methodBinding with the same typeName, so it sees
		// the same nested receivers -- see the note on the literal there.
		TypeKinds: g.manglingTypeKinds(gr.manglingModule, typeName, append(append([]string{}, swiftParamTypes(d.Params)...), d.Results[0])),
	})
	if err != nil || g.Probe(symbol) != nil {
		return MethodBinding{}, false
	}
	afp := swiftmangle.AsyncFunctionPointer(symbol)
	if g.Probe(afp) != nil {
		return MethodBinding{}, false
	}
	plan := swiftcall.AsyncPlan{
		Symbol: symbol,
		Args:   len(params),
		Result: swiftcall.AsyncResultInt,
		Throws: d.IsThrows,
		Self:   true,
	}
	if plan.Validate() != nil {
		return MethodBinding{}, false
	}
	return MethodBinding{
		GoName: goName, SwiftName: d.Name, Symbol: symbol,
		Params: params, Labels: labels, Result: res.goType,
		FromExtension: fromExtension, ManglingModule: module,
		Async: true, AsyncPlan: plan, AsyncPointer: afp,
	}, true
}

// receiverAsyncMethods are the async methods of one receiver.
func receiverAsyncMethods(r ReceiverBinding) []MethodBinding {
	var out []MethodBinding
	for _, m := range r.Methods {
		if m.Async {
			out = append(out, m)
		}
	}
	return out
}

// emitAsyncMethod writes one async method of a receiver wrapper.
//
// The +1 is the whole of the ownership contract and it is taken here, not
// borrowed from the value the caller holds. Measured: NOBODY on the async call
// path retains the receiver — the module that defines and calls an async
// instance method imports no swift_retain at all — so the caller's reference
// is the entire lifetime guarantee, and it must span the COMPLETION and not
// the enqueue. A binding that held only the Go wrapper's reference would be
// correct until the caller closed that wrapper while the call was in flight,
// which is a use-after-free the callee reads out of freed memory: measured, it
// is a segfault in some runs and a wrong answer read out of a reused slot in
// others, so what a gate can key on is the deinit count moving before the
// completion arrives.
func (g *Generator) emitAsyncMethod(b *bytes.Buffer, pkg, typeName string, method MethodBinding) {
	wrap := pkg + ": " + typeName + "." + method.GoName + ": %w"
	fmt.Fprintf(b, "// %s calls the async declaration %s.%s and blocks until it completes.\n//\n", method.GoName, typeName, method.SwiftName)
	b.WriteString("// The receiver travels in x20 at entry, and this call holds a strong\n")
	b.WriteString("// reference to it from before the task is created until the completion\n")
	b.WriteString("// has been delivered. Nothing on the Swift side retains it: a binding\n")
	b.WriteString("// that released at the suspension, or that relied on the caller not\n")
	b.WriteString("// closing this value meanwhile, hands the resumed body freed memory.\n//\n")
	fmt.Fprintf(b, "// Symbol: %s\n", method.Symbol)
	fmt.Fprintf(b, "// Async function pointer: %s\n", method.AsyncPointer)
	fmt.Fprintf(b, "func (v *%s) %s(ctx context.Context", typeName, method.GoName)
	for i, typ := range method.Params {
		fmt.Fprintf(b, ", a%d %s", i, typ)
	}
	b.WriteString(") (int, error) {\n")
	b.WriteString("\tif err := v.check(nil); err != nil { return 0, err }\n")
	b.WriteString("\tif ctx == nil {\n")
	fmt.Fprintf(b, "\t\treturn 0, fmt.Errorf(%q)\n", pkg+": "+typeName+"."+method.GoName+": nil context")
	b.WriteString("\t}\n")
	fmt.Fprintf(b, "\tfn, err := swiftcall.ReadAsyncFunction(v.lib.%s)\n", asyncPointerVar(typeName+method.GoName))
	b.WriteString("\tif err != nil {\n")
	fmt.Fprintf(b, "\t\treturn 0, fmt.Errorf(%q, err)\n", wrap)
	b.WriteString("\t}\n")
	// The keepalive. It is a swift_retain and not a runtime.KeepAlive:
	// KeepAlive holds the Go wrapper, and what the callee dereferences
	// after its suspension is the Swift object, which the wrapper's Close
	// releases independently of Go's collector.
	b.WriteString("\tself, err := v.lib.runtime.Retain(v.object)\n")
	b.WriteString("\tif err != nil {\n")
	fmt.Fprintf(b, "\t\treturn 0, fmt.Errorf(%q, err)\n", wrap)
	b.WriteString("\t}\n")
	b.WriteString("\tdefer v.lib.runtime.Release(self)\n")
	fmt.Fprintf(b, "\targs := make([]uintptr, 0, %d)\n", len(method.Params))
	for i := range method.Params {
		fmt.Fprintf(b, "\targs = append(args, uintptr(a%d))\n", i)
	}
	fmt.Fprintf(b, "\tcall, err := %s.StartWith(v.lib.async, fn, self, 0, args)\n", planVar(typeName+method.GoName))
	b.WriteString("\tif err != nil {\n")
	fmt.Fprintf(b, "\t\treturn 0, fmt.Errorf(%q, err)\n", wrap)
	b.WriteString("\t}\n")
	b.WriteString("\tdefer call.Release()\n")
	b.WriteString("\tif ctx.Err() != nil {\n")
	b.WriteString("\t\tif err := call.Cancel(); err != nil {\n")
	fmt.Fprintf(b, "\t\t\treturn 0, fmt.Errorf(%q, err)\n", wrap)
	b.WriteString("\t\t}\n\t}\n")
	b.WriteString("\tif err := call.Enqueue(); err != nil {\n")
	fmt.Fprintf(b, "\t\treturn 0, fmt.Errorf(%q, err)\n", wrap)
	b.WriteString("\t}\n")
	b.WriteString("\t<-call.Done()\n")
	b.WriteString("\tout := call.Outcome()\n")
	if method.Plan.Throws || method.AsyncPlan.Throws {
		b.WriteString("\tif out.Err != 0 {\n")
		b.WriteString("\t\tthrown := swiftruntime.ExtractError(out.Err)\n")
		b.WriteString("\t\tv.lib.runtime.ErrorRelease(out.Err)\n")
		fmt.Fprintf(b, "\t\treturn 0, fmt.Errorf(%q, thrown)\n", wrap)
		b.WriteString("\t}\n")
	}
	b.WriteString("\treturn int(out.Value), nil\n}\n\n")
}
