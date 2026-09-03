package swiftgen

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// The A1 and F2 slices: generation of an async call whose completion is
// delivered to Go.
//
// The admission is deliberately narrow and deliberately opt-in. The classifier
// still refuses every async declaration by default — [swiftinterface.Decl]'s
// verdict is unchanged, so nothing in the SDK-wide accounting moves — and a
// declaration reaches an async binding only by being named in
// [Generator.AsyncFuncs].
//
// A1 admitted one shape: a top-level function whose every value is a single
// integer word. F2 lifts three of A1's refusals BY NAME, each for the shape it
// measured and no wider:
//
//   - an INDIRECT RESULT. A resilient struct result travels in a buffer the
//     caller allocates and passes in x0 as a LEADING argument, so every
//     declared argument shifts up one register. Measured by running it: a
//     poisoned buffer comes back holding the callee's value while a decoy in a
//     register the callee does not declare is untouched, and the guard bytes
//     past the value witness Size survive.
//   - an indirect result COMPOSED WITH THROWS. On the thrown path the callee
//     writes nothing at all into the result area, so the generated binding
//     checks x20 before it looks at the buffer. Reading the buffer first
//     reports a plausible value with no diagnostic.
//   - a STATIC async member of a struct or enum, which is specialize's shape,
//     and an INSTANCE async member of a FINAL class, whose receiver travels in
//     x20 at entry. A static member of a struct is called with no metatype and
//     no self register at all; a final class's method takes the receiver in
//     x20 and nobody on the path retains it, so the binding holds a +1 across
//     the whole call.
//
// Everything else stays refused by name rather than attempted, and each
// refusal says what was not measured:
//
//   - an Optional of a resilient struct. The tag of Optional<T> lives past the
//     payload when the payload has no extra inhabitants and inside it when it
//     does, so the same all-zero bytes read .some for a struct payload and
//     .none for a class one. Both polarities are measured; neither decode is
//     landed here, and a rule that served one would fabricate a value for the
//     other.
//   - a non-final class method, a protocol requirement or an actor method,
//     whose callable pair is Tj plus TjTu rather than the direct pair. Read
//     out of the thunk's disassembly: the thunk allocates the real callee's
//     frame itself, at a size it reads at run time from the RECEIVER's dynamic
//     type, so no symbol can tell a caller the overridden body's size. Never
//     run from Go.
//   - a static member of a CLASS, whose metatype the caller must place in x20.
//     Measured for the synchronous path and not for the async one.
//   - a typed throw, which is a third ABI: the caller allocates an extra
//     buffer sized from the error type's value witness table and passes it in
//     a TRAILING register, and x20 becomes a 0/1 flag rather than a box, so
//     releasing it dereferences the literal 1. Measured in a probe and not
//     landed here; neither CoreAI route needs it, both being plain
//     `async throws`.
//   - any parameter that is not a single integer word, and any inout,
//     escaping or closure parameter. A resilient aggregate argument is
//     allocated by the caller from the task allocator, destroyed and freed in
//     a resume funclet, and ordered against the callee's frame by the
//     allocator's stack discipline; that is read and not landed.
//   - a defaulted argument's value. The default-argument generator is a LOCAL
//     symbol of the declaring library and dlsym does not resolve it, so there
//     is nothing in a shipped framework to call: swiftc re-emits a generator
//     into every calling image from the literal printed in the interface.
//     swiftgo requires every argument explicitly rather than synthesising one.
//   - a ninth argument, whose outgoing stack slot was read from disassembly
//     and never run. An indirect result consumes x0, so a declaration with
//     eight arguments and one already needs that slot.
//   - a Void result, for the reason a synchronous Void result is refused:
//     there is nothing to compare against Swift.
//
// See docs/specs/a1-async-completion-2026-08-17.md and
// docs/specs/f2-coreai-async-route-2026-08-17.md.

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

// An asyncResult is what an async binding hands back to Go.
type asyncResult struct {
	// goType is the Go result type: "int", or a pointer to a receiver
	// wrapper for an indirect result.
	goType string
	kind   swiftcall.AsyncResultKind
	shape  shape
	// receiver is the Go type name of the wrapper an indirect result is
	// delivered as, empty for a register result. The wrapper owns the
	// buffer the callee wrote and destroys it through the type's own value
	// witness.
	receiver string
	// witnessGo and witnessSwift are the properties a differential row
	// compares, in declaration order. A resilient struct has no printed
	// form the two sides could compare and no layout Go is entitled to
	// decode, so what they compare is EVERY property this package bound on
	// it, read by Swift on both sides. Comparing one would leave a binding
	// that delivered a buffer holding the right first field and rubbish
	// after it looking correct.
	witnessGo    []string
	witnessSwift []string
}

// asyncResultOf classifies an async declaration's result, or says why it
// cannot be delivered.
func (g *Generator) asyncResultOf(results []string) (asyncResult, string) {
	if len(results) == 0 {
		return asyncResult{}, "async call returns Void; there is no result to compare against Swift"
	}
	if len(results) > 1 {
		return asyncResult{}, fmt.Sprintf("async result is the tuple (%s); a tuple result of an async call is unmeasured", strings.Join(results, ", "))
	}
	result := strings.TrimSpace(results[0])
	if result == "Swift.Int" {
		s, reason := g.shapeOf(result)
		if reason != "" {
			return asyncResult{}, fmt.Sprintf("async result type %q: %s", result, reason)
		}
		return asyncResult{goType: "int", kind: swiftcall.AsyncResultInt, shape: s}, ""
	}
	if strings.HasSuffix(result, "?") {
		return asyncResult{}, fmt.Sprintf("async result type %q is an Optional written into the result buffer; the tag of Optional<T> lives past the payload when the payload has no extra inhabitants and inside it when it does, so the same all-zero bytes read .some for a struct payload and .none for a class one, and neither decode is landed here", result)
	}
	name := typeBaseName(result)
	if !strings.Contains(result, ".") || result != g.Module+"."+name {
		return asyncResult{}, fmt.Sprintf("async result type %q is not a type of this module; its metadata accessor was not read and its buffer cannot be sized", result)
	}
	receiver, ok := g.receiverFor(name)
	if !ok {
		return asyncResult{}, fmt.Sprintf("async result type %q is not a bound receiver; an indirect result is delivered as a value this package owns, and owning one needs the type's metadata accessor and its own destroy witness", result)
	}
	var witnessGo, witnessSwift []string
	for _, p := range receiver.Properties {
		if p.ValueResult != "" {
			// An owned-value property is itself an indirect
			// result with no rendering; a scalar it answers is
			// not read through an async result here.
			continue
		}
		witnessGo = append(witnessGo, p.GoName)
		witnessSwift = append(witnessSwift, p.Name)
	}
	if len(witnessGo) == 0 {
		return asyncResult{}, fmt.Sprintf("async result type %q has no bound property; a resilient struct has no layout Go may decode, so a differential row has nothing both sides can name", result)
	}
	s, reason := g.shapeOf(result)
	if reason != "" {
		return asyncResult{}, fmt.Sprintf("async result type %q: %s", result, reason)
	}
	if s.kind != shapeStruct || s.frozen {
		return asyncResult{}, fmt.Sprintf("async result type %q is not a resilient struct; only the indirect result of one is measured", result)
	}
	return asyncResult{
		goType:       "*" + receiver.GoName,
		kind:         swiftcall.AsyncResultIndirect,
		shape:        s,
		receiver:     receiver.GoName,
		witnessGo:    witnessGo,
		witnessSwift: witnessSwift,
	}, ""
}

// receiverFor returns the receiver wrapper built for a named type of this
// module.
func (g *Generator) receiverFor(name string) (ReceiverBinding, bool) {
	receivers, _ := g.receiverBindings()
	for _, r := range receivers {
		if r.TypeName == name && !r.IsClass {
			return r, true
		}
	}
	return ReceiverBinding{}, false
}

// asyncParams checks the parameter list of an admitted async declaration.
func (g *Generator) asyncParams(d *swiftinterface.Decl, extra int) (labels, params, goParams []string, shapes []shape, reason string) {
	if len(d.Params)+extra > swiftcall.AsyncMaxArgs {
		return nil, nil, nil, nil, fmt.Sprintf("async call needs %d argument registers; the ninth argument's outgoing stack slot was read from disassembly and never run", len(d.Params)+extra)
	}
	labels = make([]string, len(d.Params))
	params = make([]string, len(d.Params))
	goParams = make([]string, len(d.Params))
	shapes = make([]shape, len(d.Params))
	for i, p := range d.Params {
		if p.InOut || p.Escaping {
			return nil, nil, nil, nil, fmt.Sprintf("parameter %d is inout or escaping; neither is measured across a suspension", i)
		}
		if p.Type != "Swift.Int" {
			return nil, nil, nil, nil, fmt.Sprintf("parameter %d has type %q; only a single integer word is measured for an async call, and a resilient aggregate argument is allocated by the caller from the task allocator and freed in a resume funclet, which was read and never run", i, p.Type)
		}
		s, why := g.paramShapeOf(p)
		if why != "" {
			return nil, nil, nil, nil, fmt.Sprintf("parameter %d has type %q: %s", i, p.Type, why)
		}
		labels[i] = p.Label
		params[i] = p.Type
		goParams[i] = s.goType
		shapes[i] = s
	}
	return labels, params, goParams, shapes, ""
}

// bindAsync builds the binding for one admitted top-level async declaration,
// or returns the reason it cannot.
func (g *Generator) bindAsync(d *swiftinterface.Decl) (Binding, string) {
	if !d.IsAsync {
		return Binding{}, "named in AsyncFuncs but the interface does not declare it async"
	}
	if d.ParentType != "" || d.ScopeName != "" || d.Scope != swiftinterface.ScopeTopLevel {
		// F2 binds two member shapes — a static member of a struct or
		// an enum, and an instance member of a final class — and both
		// take their own path. Everything else that is a member is
		// refused there, and the reason is the same one A1 gave: a
		// member reached through the dispatch thunk pair Tj and TjTu
		// has no symbol that declares the overridden body's frame size,
		// because the thunk reads it at run time out of the receiver's
		// dynamic type.
		return Binding{}, "not a top-level function; an async member is bound by the member path when it is a static member of a struct or an instance member of a final class, and refused there otherwise, because a member reached through the dispatch thunk pair Tj and TjTu declares only the thunk's own frame"
	}
	if !goIdentifier(d.Name) {
		return Binding{}, "name is not spellable as a Go identifier"
	}
	if why := g.asyncCommonRefusal(d); why != "" {
		return Binding{}, why
	}
	res, why := g.asyncResultOf(d.Results)
	if why != "" {
		return Binding{}, why
	}
	extra := 0
	if res.kind == swiftcall.AsyncResultIndirect {
		extra = 1
	}
	labels, params, goParams, paramShapes, why := g.asyncParams(d, extra)
	if why != "" {
		return Binding{}, why
	}

	module := g.manglingModuleOf(d)
	if module == "" {
		return Binding{}, "@_originallyDefinedIn names more than one module; which one the symbol uses was not read"
	}
	swiftResult := strings.TrimSpace(d.Results[0])
	sym, err := swiftmangle.MangleFunc(swiftmangle.Func{
		Module:    module,
		Name:      d.Name,
		Params:    params,
		Labels:    labels,
		Result:    swiftResult,
		Async:     true,
		Throws:    d.IsThrows,
		TypeKinds: g.typeKinds(append(append([]string{}, params...), swiftResult)),
	})
	if err != nil {
		return Binding{}, "cannot be mangled: " + err.Error()
	}
	return g.finishAsync(d, sym, Binding{
		GoName:      exportedName(d.Name),
		SwiftName:   d.Name,
		Params:      goParams,
		Labels:      labels,
		Throws:      d.IsThrows,
		ParamShapes: paramShapes,
	}, res)
}

// asyncCommonRefusal is every refusal that does not depend on where the
// declaration is written.
func (g *Generator) asyncCommonRefusal(d *swiftinterface.Decl) string {
	if d.ThrowsType != "" {
		return "typed async throw; the caller allocates a second buffer sized from the error type's value witness table and passes it in a trailing register, and x20 becomes a 0/1 flag rather than a box, so releasing it would release the literal 1"
	}
	// A2 splits A1's single isolation refusal in two.
	//
	// A declaration isolated by an ATTRIBUTE — @MainActor or any custom
	// @globalActor — is admitted. Its callable pair is unchanged, the hop
	// to the actor's executor is emitted in the callee's own prologue, and
	// the caller passes nothing extra: measured by running both, in
	// swiftmainloop's gates, against Swift's own answer.
	//
	// A declaration written in an ACTOR'S BODY is still refused. It is a
	// class member reached only through its dispatch thunk Tj/TjTu, and
	// admitting it means admitting the thunk pair for every non-final
	// class member, which is a shape this project has run in one place and
	// not generated anywhere.
	// A declaration written in an ACTOR'S BODY needs no branch here: it is
	// always a member, so the top-level-function refusal above has already
	// rejected it, naming the same dispatch thunk pair. A branch was written
	// here and removed as unreachable -- deleting it left the package green,
	// and replacing its body with a panic never fired. The gate that appeared
	// to cover it matched the substring "dispatch thunk", which the earlier
	// refusal also contains, so it passed without ever reaching this code.
	// If the member path is ever opened, re-add the refusal deliberately.
	if swiftinterface.ActorIsolated(d) {
		if _, ok := swiftinterface.GlobalActorIsolation(d); !ok {
			return "actor-isolated async declaration whose isolation is not spelled by an attribute; entering that executor is unmeasured"
		}
	}
	if len(d.GenericParams) > 0 {
		return "generic async declaration; the metadata a generic async callee takes is a hidden argument whose placement across a suspension is unmeasured"
	}
	return ""
}

// finishAsync resolves both symbols, builds the plan and completes a binding
// that the three admission paths share the tail of.
func (g *Generator) finishAsync(d *swiftinterface.Decl, sym string, b Binding, res asyncResult) (Binding, string) {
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
		Args:   len(b.Params),
		Result: res.kind,
		// x20, not the x21 a synchronous throw uses, and read only
		// where the callee is declared throws: a non-throwing callee
		// never writes the register, so an unconditional read reports a
		// fabricated error out of whatever it held.
		Throws: d.IsThrows,
		Self:   b.AsyncSelf,
	}
	if err := plan.Validate(); err != nil {
		return Binding{}, "no executable async call plan: " + err.Error()
	}

	b.Symbol = sym
	b.Result = res.goType
	b.ResultShape = res.shape
	b.Async = true
	b.AsyncMainActor = swiftinterface.MainActorIsolated(d)
	b.AsyncPlan = plan
	b.AsyncPointer = afp
	b.AsyncReceiver = res.receiver
	b.AsyncWitnessGo = res.witnessGo
	b.AsyncWitnessSwift = res.witnessSwift
	return b, ""
}

// staticAsyncOwned reports whether the static-async path owns d: a static
// async method the caller admitted, which is specialize's shape.
//
// It is owned here rather than by the receiver path for the reason a static
// property is: it has no receiver value. A static member of a struct or an
// enum is called with no metatype and no self register at all — measured
// against the compiler's own caller, which emits "mov w0, #1; b <stub>" for
// SS.f(1) and writes no self register — so there is nothing for a receiver
// wrapper to own.
func (g *Generator) staticAsyncOwned(d *swiftinterface.Decl) bool {
	return d.Kind == swiftinterface.KindFunc && d.IsStatic && d.IsAsync &&
		receiverMemberOf(d) != "" && g.asyncAdmitted(d)
}

// bindStaticAsync binds a static async member, or says why it cannot be
// bound.
func (g *Generator) bindStaticAsync(d *swiftinterface.Decl) (Binding, string) {
	if !goIdentifier(d.Name) {
		return Binding{}, "name is not spellable as a Go identifier"
	}
	if why := g.asyncCommonRefusal(d); why != "" {
		return Binding{}, why
	}
	nominal := receiverMemberOf(d)
	kind, ok := g.nominalKind(nominal)
	if !ok {
		return Binding{}, "static async member of " + nominal + ", whose nominal kind was not read"
	}
	if kind == swiftmangle.Class {
		return Binding{}, "static async member of class " + nominal + "; a class static takes its metatype in x20, which is measured for the synchronous path and not for the async one"
	}
	if kind != swiftmangle.Struct && kind != swiftmangle.Enum {
		return Binding{}, "static async member of " + nominal + ", whose nominal kind is not one this slice measured"
	}
	// The module the symbol names. For a member written in an extension it
	// is the extension block's, which is what the extension-context
	// component of the symbol holds; for one written in the type's own body
	// it is the declaration's.
	module := g.manglingModuleOf(d)
	if d.Scope == swiftinterface.ScopeExtension {
		module = g.extensionManglingModuleOf(d)
	}
	if module == "" {
		return Binding{}, "@_originallyDefinedIn names more than one module; which one the symbol uses was not read"
	}
	nominalModule := g.nominalManglingModules()[nominal]
	if nominalModule == "" {
		nominalModule = g.Module
	}
	res, why := g.asyncResultOf(d.Results)
	if why != "" {
		return Binding{}, why
	}
	extra := 0
	if res.kind == swiftcall.AsyncResultIndirect {
		extra = 1
	}
	labels, params, goParams, paramShapes, why := g.asyncParams(d, extra)
	if why != "" {
		return Binding{}, why
	}
	swiftResult := strings.TrimSpace(d.Results[0])
	sym, err := swiftmangle.MangleFunc(swiftmangle.Func{
		Module:        module,
		Name:          d.Name,
		Nominal:       nominal,
		NominalKind:   kind,
		NominalModule: nominalModule,
		Params:        params,
		Labels:        labels,
		Result:        swiftResult,
		Async:         true,
		Throws:        d.IsThrows,
		// Static appends Z after the F. Without it the symbol names a
		// well-formed INSTANCE method that does not exist, and dlsym
		// answers nothing.
		Static:    true,
		TypeKinds: g.typeKinds(append(append([]string{}, params...), swiftResult)),
	})
	if err != nil {
		return Binding{}, "cannot be mangled: " + err.Error()
	}
	return g.finishAsync(d, sym, Binding{
		GoName:        exportedName(nominal) + exportedName(d.Name),
		SwiftName:     d.Name,
		SwiftReceiver: g.Module + "." + nominal,
		Params:        goParams,
		Labels:        labels,
		Throws:        d.IsThrows,
		ParamShapes:   paramShapes,
		AsyncStatic:   true,
	}, res)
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
func packageUsesAsync(res *Result) bool {
	if len(asyncBindings(res)) > 0 {
		return true
	}
	for _, r := range res.Receivers {
		for _, m := range r.Methods {
			if m.Async {
				return true
			}
		}
	}
	return false
}

// asyncPointerVar is the handle field holding one callee's async function
// pointer.
func asyncPointerVar(goName string) string { return "afp" + goName }

// emitAsyncPlan writes one async call plan as a package-level variable.
//
// The plan carries no context size. That is the point: the size is read from
// the callee's own async function pointer at call time, because it is a
// property of the callee's body — 16, 48, 64, 80, 96 and 160 all occur among
// this fixture's async declarations, and the same declaration compiled at -O
// and at -Onone gives two different numbers.
func emitAsyncPlan(b *bytes.Buffer, name string, p swiftcall.AsyncPlan) {
	fmt.Fprintf(b, "var %s = swiftcall.AsyncPlan{\n", name)
	fmt.Fprintf(b, "\tSymbol: %q,\n", p.Symbol)
	fmt.Fprintf(b, "\tArgs:   %d,\n", p.Args)
	switch p.Result {
	case swiftcall.AsyncResultIndirect:
		b.WriteString("\tResult: swiftcall.AsyncResultIndirect,\n")
	default:
		b.WriteString("\tResult: swiftcall.AsyncResultInt,\n")
	}
	if p.Throws {
		b.WriteString("\tThrows: true,\n")
	}
	if p.Self {
		b.WriteString("\tSelf:   true,\n")
	}
	b.WriteString("}\n\n")
}

// asyncZero is the zero value a failing async binding returns beside its
// error.
func asyncZero(bind Binding) string {
	if bind.AsyncReceiver != "" {
		return "nil"
	}
	return "0"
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
	zero := asyncZero(bind)
	fail := func(indent, expr string) {
		b.WriteString(indent + "return " + zero + ", " + expr + "\n")
	}
	wrap := pkg + ": " + bind.GoName + ": %w"

	fmt.Fprintf(b, "// %s calls the async declaration %s.%s and blocks until it completes.\n//\n", bind.GoName, g.Module, bind.SwiftName)
	b.WriteString("// The completion arrives on a thread the Swift runtime chose, never on the\n")
	b.WriteString("// caller's. Cancelling ctx cancels the Swift task; cancellation is\n")
	b.WriteString("// cooperative, so the call still completes and returns whatever the callee\n")
	b.WriteString("// decided to answer.\n//\n")
	if bind.AsyncReceiver != "" {
		b.WriteString("// The result is written into a buffer this call allocates and owns: it\n")
		b.WriteString("// travels in x0 as a LEADING argument, ahead of every declared one, and\n")
		b.WriteString("// it is sized from the type's own value witness table because a\n")
		b.WriteString("// resilient struct's size is not part of its ABI.\n//\n")
		if bind.Throws {
			b.WriteString("// On the thrown path the callee writes nothing at all into that buffer,\n")
			b.WriteString("// so the error register is read FIRST and the buffer is discarded\n")
			b.WriteString("// without running the type's destroy witness over it. Reading it first\n")
			b.WriteString("// reports whatever the buffer happened to hold, with no diagnostic.\n//\n")
		}
	}
	fmt.Fprintf(b, "// Symbol: %s\n", bind.Symbol)
	fmt.Fprintf(b, "// Async function pointer: %s\n", bind.AsyncPointer)
	fmt.Fprintf(b, "func (lib *Handle) %s(ctx context.Context, ", bind.GoName)
	for i, t := range bind.Params {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "%s %s", names[i], t)
	}
	fmt.Fprintf(b, ") (%s, error) {\n", bind.Result)
	b.WriteString("\tif err := lib.check(); err != nil {\n")
	fail("\t\t", "err")
	b.WriteString("\t}\n")
	b.WriteString("\tif ctx == nil {\n")
	fmt.Fprintf(b, "\t\treturn %s, fmt.Errorf(%q)\n", zero, pkg+": "+bind.GoName+": nil context")
	b.WriteString("\t}\n")

	// The frame size is read from the image on every call rather than
	// baked into the plan. Hardcoding it aborts the process with "freed
	// pointer was not the last allocation" the first time a callee whose
	// frame is larger writes past the end of it.
	fmt.Fprintf(b, "\tfn, err := swiftcall.ReadAsyncFunction(lib.%s)\n", asyncPointerVar(bind.GoName))
	b.WriteString("\tif err != nil {\n")
	fmt.Fprintf(b, "\t\treturn %s, fmt.Errorf(%q, err)\n", zero, wrap)
	b.WriteString("\t}\n")

	// The result buffer, for an indirect result. The size comes from the
	// type's value witness table by way of its metadata accessor, which is
	// what the compiler's own caller reads; nothing here knows the layout.
	if bind.AsyncReceiver != "" {
		fmt.Fprintf(b, "\tmeta, err := %s.Execute(lib.%s, 0, 0, nil)\n", planVar(bind.AsyncReceiver+"Metadata"), symbolVar(bind.AsyncReceiver+"Metadata"))
		b.WriteString("\tif err != nil {\n")
		fmt.Fprintf(b, "\t\treturn %s, fmt.Errorf(%q, err)\n", zero, wrap)
		b.WriteString("\t}\n")
		b.WriteString("\ttyp, err := lib.runtime.TypeFromPointer(meta.R1)\n")
		b.WriteString("\tif err != nil {\n")
		fmt.Fprintf(b, "\t\treturn %s, fmt.Errorf(%q, err)\n", zero, wrap)
		b.WriteString("\t}\n")
		b.WriteString("\tvalue, err := swiftruntime.NewManagedValue(typ)\n")
		b.WriteString("\tif err != nil {\n")
		fmt.Fprintf(b, "\t\treturn %s, fmt.Errorf(%q, err)\n", zero, wrap)
		b.WriteString("\t}\n")
	}

	fmt.Fprintf(b, "\targs := make([]uintptr, 0, %d)\n", len(bind.Params))
	for i := range bind.Params {
		fmt.Fprintf(b, "\targs = append(args, uintptr(%s))\n", names[i])
	}
	result := "0"
	if bind.AsyncReceiver != "" {
		result = "uintptr(value.Pointer())"
	}
	fmt.Fprintf(b, "\tcall, err := %s.StartWith(lib.async, fn, 0, %s, args)\n", planVar(bind.GoName), result)
	b.WriteString("\tif err != nil {\n")
	if bind.AsyncReceiver != "" {
		b.WriteString("\t\tvalue.Discard()\n")
	}
	fmt.Fprintf(b, "\t\treturn %s, fmt.Errorf(%q, err)\n", zero, wrap)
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
	fmt.Fprintf(b, "\t\t\treturn %s, fmt.Errorf(%q, err)\n", zero, wrap)
	b.WriteString("\t\t}\n\t}\n")
	b.WriteString("\tif err := call.Enqueue(); err != nil {\n")
	if bind.AsyncReceiver != "" {
		b.WriteString("\t\tvalue.Discard()\n")
	}
	fmt.Fprintf(b, "\t\treturn %s, fmt.Errorf(%q, err)\n", zero, wrap)
	b.WriteString("\t}\n")

	// The wake. Reading the outcome without waiting for it is a zero, not
	// a race: the outcome is written once, before Done is closed.
	b.WriteString("\t<-call.Done()\n")
	if bind.Throws || bind.AsyncReceiver == "" {
		b.WriteString("\tout := call.Outcome()\n")
	}
	emitAsyncOutcome(b, pkg, bind, zero)
}

// emitAsyncOutcome writes the tail of an async binding: the error register
// first, then the result.
//
// The ORDER is the measurement. On the thrown path the callee writes nothing
// into the result buffer at all — measured over poison, all bytes come back
// unchanged — and the compiler's own resume funclet treats the buffer as
// uninitialized there, deallocating it WITHOUT running the type's destroy
// witness. So the buffer is discarded rather than destroyed when x20 is
// non-zero, and it is never wrapped in a value the caller could read.
func emitAsyncOutcome(b *bytes.Buffer, pkg string, bind Binding, zero string) {
	if bind.Throws {
		b.WriteString("\tif out.Err != 0 {\n")
		if bind.AsyncReceiver != "" {
			b.WriteString("\t\tvalue.Discard()\n")
		}
		b.WriteString("\t\tthrown := swiftruntime.ExtractError(out.Err)\n")
		b.WriteString("\t\tlib.runtime.ErrorRelease(out.Err)\n")
		fmt.Fprintf(b, "\t\treturn %s, fmt.Errorf(%q, thrown)\n", zero, pkg+": "+bind.GoName+": %w")
		b.WriteString("\t}\n")
	}
	if bind.AsyncReceiver != "" {
		b.WriteString("\tvalue.SetInitialized()\n")
		fmt.Fprintf(b, "\treturn &%s{lib: lib, gen: lib.gen, value: value}, nil\n}\n\n", bind.AsyncReceiver)
		return
	}
	b.WriteString("\treturn int(out.Value), nil\n}\n\n")
}
