package swiftgen

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// The A1 slice: generation of an async call whose completion is delivered to
// Go.
//
// The admission is deliberately narrow and deliberately opt-in. The classifier
// still refuses every async declaration by default — [swiftinterface.Decl]'s
// verdict is unchanged, so nothing in the SDK-wide accounting moves — and a
// declaration reaches an async binding only by being named in
// [Generator.AsyncFuncs]. Everything the ABI measurement did not cover is
// refused here by name rather than attempted:
//
//   - anything with an enclosing type, an actor scope or a global-actor
//     attribute. Isolation is A2 and none of it is measured.
//   - a non-final class method, a protocol requirement or an actor method,
//     whose callable pair is Tj plus TjTu rather than the direct pair, and
//     whose two async function pointers declare DIFFERENT frame sizes.
//     Allocating from the wrong one under-allocates the callee's frame.
//   - a typed throw, which is a third ABI: the caller allocates an extra
//     buffer sized from the error type's value witness table and x20 becomes a
//     0/1 flag rather than a box, so releasing it dereferences the literal 1.
//   - any parameter or result that is not a single integer word, and any
//     inout, escaping or closure parameter.
//   - a ninth argument, whose outgoing stack slot was read from disassembly
//     and never run.
//   - a Void result, for the reason a synchronous Void result is refused:
//     there is nothing to compare against Swift.
//
// See docs/specs/a1-async-completion-2026-08-17.md.

// asyncAdmitted reports whether the generator was told it may bind this async
// declaration.
func (g *Generator) asyncAdmitted(d *swiftinterface.Decl) bool {
	for _, name := range g.AsyncFuncs {
		if name == d.Name {
			return true
		}
	}
	return false
}

// bindAsync builds the binding for one admitted async declaration, or returns
// the reason it cannot.
func (g *Generator) bindAsync(d *swiftinterface.Decl) (Binding, string) {
	if !d.IsAsync {
		return Binding{}, "named in AsyncFuncs but the interface does not declare it async"
	}
	if d.ParentType != "" || d.ScopeName != "" || d.Scope != swiftinterface.ScopeTopLevel {
		return Binding{}, "not a top-level function; an async member's callable pair is the dispatch thunk Tj and TjTu, whose declared frame size differs from the direct pair's"
	}
	if d.ThrowsType != "" {
		return Binding{}, "typed async throw; the caller allocates a second buffer sized from the error type's value witness table and x20 is a flag rather than a box"
	}
	if !goIdentifier(d.Name) {
		return Binding{}, "name is not spellable as a Go identifier"
	}
	if swiftinterface.ActorIsolated(d) {
		return Binding{}, "actor-isolated async declaration; entering a serial executor is unmeasured"
	}
	if len(d.Params) > swiftcall.AsyncMaxArgs {
		return Binding{}, fmt.Sprintf("async call takes %d arguments; the ninth argument's outgoing stack slot was read from disassembly and never run", len(d.Params))
	}
	labels := make([]string, len(d.Params))
	params := make([]string, len(d.Params))
	goParams := make([]string, len(d.Params))
	paramShapes := make([]shape, len(d.Params))
	for i, p := range d.Params {
		if p.InOut || p.Escaping {
			return Binding{}, fmt.Sprintf("parameter %d is inout or escaping; neither is measured across a suspension", i)
		}
		if p.Type != "Swift.Int" {
			return Binding{}, fmt.Sprintf("parameter %d has type %q; only a single integer word is measured for an async call", i, p.Type)
		}
		s, reason := g.paramShapeOf(p)
		if reason != "" {
			return Binding{}, fmt.Sprintf("parameter %d has type %q: %s", i, p.Type, reason)
		}
		labels[i] = p.Label
		params[i] = p.Type
		goParams[i] = s.goType
		paramShapes[i] = s
	}
	if len(d.Results) != 1 || strings.TrimSpace(d.Results[0]) != "Swift.Int" {
		if len(d.Results) == 0 {
			return Binding{}, "async call returns Void; there is no result to compare against Swift"
		}
		return Binding{}, fmt.Sprintf("async result type %q; only a single integer word is measured, and an async indirect result travels in x0 rather than x8, which was read and never run", strings.Join(d.Results, ", "))
	}

	resultShape, reason := g.shapeOf(d.Results[0])
	if reason != "" {
		return Binding{}, fmt.Sprintf("async result type %q: %s", d.Results[0], reason)
	}

	module := g.manglingModuleOf(d)
	if module == "" {
		return Binding{}, "@_originallyDefinedIn names more than one module; which one the symbol uses was not read"
	}
	sym, err := swiftmangle.MangleFunc(swiftmangle.Func{
		Module: module,
		Name:   d.Name,
		Params: params,
		Labels: labels,
		Result: d.Results[0],
		Async:  true,
		Throws: d.IsThrows,
	})
	if err != nil {
		return Binding{}, "cannot be mangled: " + err.Error()
	}
	if ok, why := d.MacOSAvailability(g.MinimumMacOS); !ok {
		return Binding{}, "unavailable: " + why
	}
	// Both symbols are gated, not one. The direct entry is what the call
	// branches to; the async function pointer is where the frame size comes
	// from, and a binding that resolved only the first would have to
	// hardcode the second.
	afp := swiftmangle.AsyncFunctionPointer(sym)
	if err := g.Probe(sym); err != nil {
		return Binding{}, "symbol " + sym + " does not resolve: " + err.Error()
	}
	if err := g.Probe(afp); err != nil {
		return Binding{}, "async function pointer " + afp + " does not resolve: " + err.Error()
	}

	plan := swiftcall.AsyncPlan{
		Symbol: sym,
		Args:   len(d.Params),
		Result: swiftcall.AsyncResultInt,
		// x20, not the x21 a synchronous throw uses, and read only
		// where the callee is declared throws: a non-throwing callee
		// never writes the register, so an unconditional read reports a
		// fabricated error out of whatever it held.
		Throws: d.IsThrows,
	}
	if err := plan.Validate(); err != nil {
		return Binding{}, "no executable async call plan: " + err.Error()
	}

	return Binding{
		GoName:       exportedName(d.Name),
		SwiftName:    d.Name,
		Symbol:       sym,
		Params:       goParams,
		Labels:       labels,
		Throws:       d.IsThrows,
		Result:       "int",
		ParamShapes:  paramShapes,
		ResultShape:  resultShape,
		Async:        true,
		AsyncPlan:    plan,
		AsyncPointer: afp,
	}, ""
}

// asyncBindings are the async bindings of a result, in emission order.
func asyncBindings(res *Result) []Binding {
	var out []Binding
	for _, b := range res.Bound {
		if b.Async {
			out = append(out, b)
		}
	}
	return out
}

// packageUsesAsync reports whether any binding is async, which is what pulls
// the concurrency runtime and the context import into the generated package.
func packageUsesAsync(res *Result) bool { return len(asyncBindings(res)) > 0 }

// asyncPointerVar is the handle field holding one callee's async function
// pointer.
func asyncPointerVar(goName string) string { return "afp" + goName }

// emitAsyncPlan writes one async call plan as a package-level variable.
//
// The plan carries no context size. That is the point: the size is read from
// the callee's own async function pointer at call time, because it is a
// property of the callee's body — 16, 48 and 80 bytes all occur among this
// fixture's six async declarations, and the same declaration compiled at -O
// and at -Onone gives two different numbers.
func emitAsyncPlan(b *bytes.Buffer, name string, p swiftcall.AsyncPlan) {
	fmt.Fprintf(b, "var %s = swiftcall.AsyncPlan{\n", name)
	fmt.Fprintf(b, "\tSymbol: %q,\n", p.Symbol)
	fmt.Fprintf(b, "\tArgs:   %d,\n", p.Args)
	b.WriteString("\tResult: swiftcall.AsyncResultInt,\n")
	if p.Throws {
		b.WriteString("\tThrows: true,\n")
	}
	b.WriteString("}\n\n")
}

// emitAsyncFunc writes the binding for one async declaration.
//
// The generated function blocks the calling goroutine and returns the
// completion, which is the shape a Go caller of a Swift async function wants.
// It does not block an OS thread: the goroutine parks on a channel and the
// completion arrives on a thread the runtime chose and the Go scheduler never
// sees.
//
// The context is not decoration, and it is also not the whole of
// cancellation. Swift cancellation is cooperative and never severs the
// completion, so a cancelled call still completes and this function still
// returns the callee's own answer; what the context buys is that the callee is
// told.
//
// It is honoured only at entry: a context already cancelled when the binding
// is called cancels the task before it is enqueued. A context that becomes
// cancelled while the call is in flight is NOT acted on, and that is a
// refusal rather than an omission. Cancelling concurrently with completion
// means calling swift_task_cancel on an AsyncTask that may already have
// completed, and the lifetime of the task object across its own completion is
// unmeasured; an earlier revision of this generator did exactly that from a
// watcher goroutine and produced a call that answered -1 for an uncancelled
// context, intermittently, because the cancel landed on whatever the runtime
// had put at that address next. Cancelling before enqueue is also the only
// arrangement that makes a callee's first Task.isCancelled read
// deterministic.
func (g *Generator) emitAsyncFunc(b *bytes.Buffer, pkg string, bind Binding) {
	names := paramNames(len(bind.Params))
	fail := func(indent, expr string) {
		b.WriteString(indent + "return 0, " + expr + "\n")
	}

	fmt.Fprintf(b, "// %s calls the async declaration %s.%s and blocks until it completes.\n//\n", bind.GoName, g.Module, bind.SwiftName)
	b.WriteString("// The completion arrives on a thread the Swift runtime chose, never on the\n")
	b.WriteString("// caller's. Cancelling ctx cancels the Swift task; cancellation is\n")
	b.WriteString("// cooperative, so the call still completes and returns whatever the callee\n")
	b.WriteString("// decided to answer.\n//\n")
	fmt.Fprintf(b, "// Symbol: %s\n", bind.Symbol)
	fmt.Fprintf(b, "// Async function pointer: %s\n", bind.AsyncPointer)
	fmt.Fprintf(b, "func (lib *Handle) %s(ctx context.Context, ", bind.GoName)
	for i, t := range bind.Params {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "%s %s", names[i], t)
	}
	b.WriteString(") (int, error) {\n")
	b.WriteString("\tif err := lib.check(); err != nil {\n")
	fail("\t\t", "err")
	b.WriteString("\t}\n")
	b.WriteString("\tif ctx == nil {\n")
	fmt.Fprintf(b, "\t\treturn 0, fmt.Errorf(%q)\n", pkg+": "+bind.GoName+": nil context")
	b.WriteString("\t}\n")

	// The frame size is read from the image on every call rather than
	// baked into the plan. Hardcoding it aborts the process with "freed
	// pointer was not the last allocation" the first time a callee whose
	// frame is larger writes past the end of it.
	fmt.Fprintf(b, "\tfn, err := swiftcall.ReadAsyncFunction(lib.%s)\n", asyncPointerVar(bind.GoName))
	b.WriteString("\tif err != nil {\n")
	fmt.Fprintf(b, "\t\treturn 0, fmt.Errorf(%q, err)\n", pkg+": "+bind.GoName+": %w")
	b.WriteString("\t}\n")

	fmt.Fprintf(b, "\targs := make([]uintptr, 0, %d)\n", len(bind.Params))
	for i := range bind.Params {
		fmt.Fprintf(b, "\targs = append(args, uintptr(%s))\n", names[i])
	}
	fmt.Fprintf(b, "\tcall, err := %s.Start(lib.async, fn, args)\n", planVar(bind.GoName))
	b.WriteString("\tif err != nil {\n")
	fmt.Fprintf(b, "\t\treturn 0, fmt.Errorf(%q, err)\n", pkg+": "+bind.GoName+": %w")
	b.WriteString("\t}\n")
	// The registry entry is given up on every path out, including the ones
	// that fail before the task is ever enqueued. Without it the shutdown
	// gate reads a live entry for a call nobody is waiting on.
	b.WriteString("\tdefer call.Release()\n")

	// Cancellation is decided before the task is enqueued and never after.
	// See the doc comment: cancelling a task that may already have
	// completed is a use of an object whose lifetime across its own
	// completion is unmeasured.
	b.WriteString("\tif ctx.Err() != nil {\n")
	b.WriteString("\t\tif err := call.Cancel(); err != nil {\n")
	fmt.Fprintf(b, "\t\t\treturn 0, fmt.Errorf(%q, err)\n", pkg+": "+bind.GoName+": %w")
	b.WriteString("\t\t}\n\t}\n")
	b.WriteString("\tif err := call.Enqueue(); err != nil {\n")
	fmt.Fprintf(b, "\t\treturn 0, fmt.Errorf(%q, err)\n", pkg+": "+bind.GoName+": %w")
	b.WriteString("\t}\n")

	// The wake. Reading the outcome without waiting for it is a zero, not
	// a race: the outcome is written once, before Done is closed.
	b.WriteString("\t<-call.Done()\n")
	b.WriteString("\tout := call.Outcome()\n")
	if bind.Throws {
		b.WriteString("\tif out.Err != 0 {\n")
		b.WriteString("\t\tthrown := swiftruntime.ExtractError(out.Err)\n")
		b.WriteString("\t\tlib.runtime.ErrorRelease(out.Err)\n")
		fmt.Fprintf(b, "\t\treturn 0, fmt.Errorf(%q, thrown)\n", pkg+": "+bind.GoName+": %w")
		b.WriteString("\t}\n")
	}
	b.WriteString("\treturn int(out.Value), nil\n}\n\n")
}
