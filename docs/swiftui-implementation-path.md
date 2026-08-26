# Implementation path for the SwiftUI experiments

> **Historical work spec.** Companion to the feasibility proof design; its
> experiment sequence has been executed. Nothing in the repository links here
> any more. Use
> [`docs/specs/generic-interop-roadmap-2026-08-14.md`](specs/generic-interop-roadmap-2026-08-14.md) for current status. The
> OPEN questions below are historical, not an open queue.

Companion to `docs/swiftui-feasibility.md`, written 2026-08-07 at `283514f`.
That document says *what* to test and *what would kill it*; this one says
*where the code goes, which existing APIs carry each step, and what is open*.
It changes nothing about the experiments' order, pass criteria, or kill
criteria — if the two documents disagree, the feasibility document wins.

The original plan was checked against the tree at `283514f`; measured updates
are marked **[PROVED]** and point to their dated specs. Remaining questions
are marked **OPEN** with the command or probe that resolves them — resolve,
don't guess.

---

## 0. Where the code lives

- **Experiment code:** a new `internal/swiftuiprobe` package, tests only.
  Nothing in it is API; if a capability proves out, it graduates into
  `swiftcall`/`swiftruntime` with its own spec. Naming per the house rule:
  explicit, lowercase, no underscores.
- **Findings:** one dated spec per experiment,
  `docs/specs/swiftui-e1-<date>.md` and so on, in the voice and tagging of
  the existing dated specs (`conformance-lookup-2026-08-07.md` is the model).
  A kill-criterion hit gets a spec too — that is the whole point.
- **Scratch:** `~/tmp/claude-tmp/`, never `/tmp` (feasibility §3 standing
  rules).
- **The oracle repo** is `github.com/tmc/swiftui`, a sibling checkout at
  `$GOPATH/src/github.com/tmc/swiftui`. Experiments that compare against the
  bridge import it directly; it is already a Go module.

## 1. Phase 0 — the harness (E0's preconditions, made concrete)

Three pieces, all prerequisite to interpreting any result.

### 1.1 Main-thread runner

`go test` runs test functions on arbitrary goroutines; `runtime.LockOSThread`
in an `init` pins the wrong thread unless it runs in the main goroutine.
The reliable shape is a `TestMain` that locks the main goroutine's thread
before `m.Run` and funnels SwiftUI-touching work back to it:

```go
func init() { runtime.LockOSThread() }          // main goroutine, main thread

var mainThread = make(chan func())

func TestMain(m *testing.M) {
	go func() { os.Exit(m.Run()) }()        // tests run elsewhere
	for f := range mainThread { f() }       // main thread serves calls
}
```

Every call into SwiftUI goes through `mainThread`. This is boilerplate worth
writing once in `internal/swiftuiprobe/main_test.go` and never again.

**Mutation for the harness itself:** run one experiment deliberately off the
main thread and record what the failure looks like, so an accidental
threading mistake later is recognizable instead of being misread as an ABI
result. (If it happens *not* to crash, that is worth a line in the spec too —
it means thread misattribution is a silent risk, not a loud one.)

### 1.2 Loading the frameworks

Per E0: open `SwiftUI`, which re-exports `SwiftUICore`. The existing seam is
`swiftruntime.Runtime.Load` — the package doc already states that
conformances from unloaded frameworks are invisible until `Load` maps them,
which is exactly the E1 failure mode to avoid confounding.

```go
rt, err := swiftruntime.Open()
err = rt.Load("/System/Library/Frameworks/SwiftUI.framework/SwiftUI")
```

`Runtime.Load` accepts the framework binary path as written. **[PROVED]** by
`TestE0LoadSwiftUI`.

### 1.3 The oracle seam

The bridge's render path is reachable from Go for an existing bridge handle:

- `swiftui.ViewFromPointer(ptr uintptr) View` (`view.go:455`) wraps a raw
  handle in the bridge's `View` type.
- `swiftui.RenderPNG(path, root, w, h, scale)` (`render.go:8`) renders it
  through `_SUIRenderPNG`.

That is not enough for a bare `AnyView` constructed through direct symbols:
`ViewFromPointer` expects the bridge-private `Box<AnyView>` handle, not an
`AnyView` value. `SUIBoxAnyView` was added to the sibling bridge as explicit
test scaffolding to copy a borrowed direct value into that handle. The
original claim of a clean pre-existing `ViewFromPointer` + `RenderPNG` seam
was incorrect.

So the level-1 structural comparison is: build the view twice — once via
bridge calls, once via direct symbol calls plus the packaging adapter — then
`RenderPNG` both and compare bytes. A helper in `swiftuiprobe`:

```go
func renderEqual(t *testing.T, goBuilt uintptr, bridgeBuilt swiftui.View) bool
```

`RenderPNG` is byte-deterministic for two same-process renders of a bridge
`EmptyView`. **[PROVED]** by `docs/specs/swiftui-e0-2026-08-07.md`.

The bridge handle is an `Unmanaged.passRetained(Box<AnyView>)` pointer.
`SUIBoxAnyView` is the new explicit oracle adapter: it copies a borrowed bare
`AnyView` into that retained box. It is used only at the render boundary, not
on the direct SwiftUI construction path. It is scaffolding, not a proof of the
old `ViewFromPointer` + `RenderPNG` seam.

## 2. E1 — generic dispatch (`EmptyView` → `AnyView`)

Each step of the feasibility doc's seven, mapped to an existing API:

| E1 step | carried by |
|---|---|
| 1. dlopen | `swiftruntime.Open` + `Runtime.Load` (§1.2) |
| 2. `EmptyView` metadata | `rt.TypeByMangledName("7SwiftUI9EmptyViewV")` — **[PROVED]** |
| 3. `View` protocol descriptor | `rt.ProtocolBySymbol("$s7SwiftUI4ViewMp")` |
| 4. conformance → witness table | `Type.Conformance(p) (uintptr, bool)` — already returns the table, not just a bool. **This is the kill-criterion call.** |
| 5. construct `EmptyView` | `swiftcall.Invoke` on `$s7SwiftUI9EmptyViewVACycfC`. `EmptyView` is an empty struct; its init returns nothing meaningful. Confirm size via `Type.Layout()` before assuming. |
| 6. `AnyView.init<A: View>` | `swiftcall.Invoke` on `$s7SwiftUI7AnyViewVyACxcAA0D0RzlufC` with an addressable, pinned value buffer for `A`, then metadata, then witness table trailing. **[PROVED] for `EmptyView`:** even though its layout is zero-sized, the unspecialized generic entry point takes an indirect value slot; omitting that slot segfaults. The generic-trailing convention is measured in `witness-convention-2026-08-07.md`; follow it, don't re-derive. |
| 7. compare | No E1 render claim: `EmptyView` renders the 178-byte blank canvas. E1 is proved by its conformance, generic-dispatch, and RED argument-order mutation tests. |

**Result handling for step 6:** `AnyView` is a struct; whether it returns in
registers or indirectly via x8 depends on its layout. Get it from
`Type.Layout()` on the `AnyView` metadata (step 2 pattern, mangled
`7SwiftUI7AnyViewV`) *before* the call, and allocate the result with
`swiftruntime.NewManagedValue` so ownership and pinning are handled by the
existing discipline. Expectation to verify, not assume: one refcounted
pointer, 8 bytes, register return.

**Mutation (from feasibility E1):** metadata and witness table first instead
of trailing; must go RED at the oracle. Also mutate the witness table to the
conformance of some *other* type if one is handy — a crash or wrong render
both count as RED; silent green kills the test's credibility.

Deliverable: `docs/specs/swiftui-e1-<date>.md` with the raw register-level
call recipe, so E2 onward copy a measured convention instead of a remembered
one.

## 3. E2 — String (`Text.init(verbatim:)`)

- Build the `String` with `swiftstring.FromUTF8`. `Text.init(verbatim:)`
  consumes the owned two-word String in x0/x1; do not release that copy after
  the call. **[PROVED]** by the compiled caller and E2's four-case oracle.
- A 16-byte `String` is two words in registers; `swiftcall.Invoke` with two
  `KindInt` args carries it. The four-case test matrix (ASCII, empty,
  multi-byte, heap-form) is exactly the feasibility doc's.
- `Text` is 32 bytes and returns directly in x0-x3 on this target. Place the
  four words in an indirect buffer; `AnyView.init` consumes that buffer.
  **[PROVED]** by E2's four-case oracle.

**Mutation:** wrong length word; must go RED.

## 4. E3 — floats (`View.padding(CGFloat)`)

A delta discovered while writing this document: the feasibility doc says
"`swiftcall` has no float path today (`abi-shapes.md`)", and `abi-shapes.md`
§8 agrees — but the current `swiftcall` package doc and `Invoke`
(`swiftcall_darwin_arm64.go`) already carry `KindFloat` in v0–v7. The spec
is stale relative to the code, or the float path exists but is unmeasured.
**First step of E3 is therefore documentation reconciliation, not new
lowering:** exercise `KindFloat` against `internal/fixture/fixture.swift`
(which already has float-shaped measurement functions), mutation-test it,
and update `abi-shapes.md` §8 and its open question 4 to match reality.

Then the SwiftUI half passes by the erase-first route:

- `View.padding` receives its indirect `Self` value in x20, `CGFloat` in v0,
  `Self` metadata in x0, and the `View` witness table in x1. Its opaque result
  is written through x8. **[PROVED]** by a compiled Swift caller and
  `TestE3PaddingEraseFirst`.
- Resolve the exported opaque descriptor
  `$s7SwiftUI4ViewPAAE7paddingyQr12CoreGraphics7CGFloatVFQOMQ`; call
  `swift_getOpaqueTypeMetadata` with request `Complete`, the measured generic
  argument vector `[Self metadata, Self: View witness]`, and index zero.
  `Runtime.OpaqueType` carries this measured ABI. Ask the normal runtime for
  the resulting type's `View` conformance, then pass the value, metadata, and
  witness directly to `AnyView.init`. No nameable concrete type or general
  resolver is needed. **[PROVED]** by a `Text("x")` direct/bridge render and
  an unpadded negative control that differs.

## 5. E4 — ten wrappers, then the census

Order of operations (the feasibility doc's pre-check, made mechanical):

1. **Census first.** The live source census found 301 C exports: 183 with no
   nested lexical block and 118 with one or more. **[PROVED]** by
   `docs/specs/swiftui-e4-2026-08-07.md`. For each of the 183
   no-nested-block wrappers, extract the SwiftUI API it calls (the one
   construct-and-box line), mangle or grep the corresponding symbol in
   `SwiftUICore.tbd` *and* `SwiftUI.tbd`, and emit a CSV:
   `wrapper, api, symbol, exports(bool)`. The Appendix A demangle loop in the
   feasibility doc is the per-API tool; this just runs it 183 times.
   `swiftmangle.MangleFunc` helps where the API is a plain init; grep +
   `swift demangle` covers the rest. **Report the surviving count in the E4
   spec** — that number revises §1 of the feasibility doc whether or not any
   binding is ever written. The SwiftUICore-only exact census now exists:
   **96 of 181** selected operation symbols are in the SDK TBD. Its rows are
   generated from bridge SIL function references; auxiliary dependencies are
   recorded but not yet a full callable-closure verdict.
2. **Pick ten from the survivors**, spanning handle-in/handle-out, string,
   scalar, enum. The frozen-enum case is now measured: the direct
   `foregroundStyle(Color)` path initializes `Color.RGBColorSpace.sRGB` as
   tag zero in its trivial buffer before calling `Color`'s exported
   initializer. **[PROVED]** by `TestE4ForegroundStyleEraseFirst` and
   `docs/specs/swiftui-e4-2026-08-07.md`.
3. **Bind and render each against its bridge twin** using the E1–E3
   recipes. No new mechanism should be needed; if one is, that wrapper was
   mis-classified and that, too, goes in the spec.

Kill criterion unchanged: fewer than seven of ten *among confirmed-exporting
wrappers* means the 183 tally measured syntax, and §1 gets revised.

## 6. E5 — a Swift function value from Go

The staged path, smallest ABI surface first. Stages 1–3 never touch SwiftUI.

1. **Fixture, non-escaping `() -> Int`.** Added to
   `internal/fixture/fixture.swift` a function
   `swiftclosurexCall(_ f: () -> Int) -> Int` that just invokes `f`.
   A thick function value is `{ function pointer, context pointer }` passed
   as two words. For a Go-made closure with no captures, context can be
   null. The callee invokes the function pointer under `swiftcc` with
   context in x20 — the callback must therefore be a piece of code that
   tolerates that convention. **OPEN:** whether a plain C-convention Go
   `cgo` export survives being called with x20 set (it should — arm64 C
   callees ignore x20 — but *the return-value reabstraction is the real
   question*: a non-generic `() -> Int` should be direct, unreabstracted.
   Measure). **[PROVED]** by `TestE5NonescapingClosure`: a C callback address
   in x0 with nil x1/x20 context returns 4242.
2. **Fixture, escaping closure.** `swiftclosurexEscapingContext` now captures
   a nonnil raw context in a thick Swift closure, stores it in a heap box, and
   invokes it. **[PROVED]** by `TestE5EscapingContextClosure` and its wrong-
   context RED mutation. The fixture creates the thick closure; this does not
   prove a Go-created generic closure or an `@escaping` SwiftUI callback.
   Those still need a real refcounted Swift context object before Go can hand
   one directly to Swift.
3. **Fixture, generic `() -> A`.** This adds reabstraction: a generic return
   is passed indirectly through x8. **[PROVED]** for `A == Int` by
   `TestE5GenericClosure`: Go passes a SwiftCC callback plus Int metadata;
   the callback stores 4242 through x8 and the wrong callback mutation goes
   RED. This is a no-capture closure, not an escaping SwiftUI builder.
4. **SwiftUI: `VStack.init(alignment:spacing:content:)`.** **[PROVED]** by
   `TestE5VStackBuilder`: `HorizontalAlignment.center` returns in x0; a none
   `CGFloat?` is payload x1 zero and tag x2 one; the `() -> AnyView` callback
   and context are x3/x4; `AnyView` metadata and `View` witness trail in x5/x6.
   The callback writes its `AnyView` result through x8. Direct
   `VStack<AnyView>` metadata and conformance then permit erasure to
   `AnyView`, whose 745-byte render matches the bridge. A zero-result callback
   mutation goes RED. This proves the nonescaping result-builder shape, not an
   escaping event callback.

**Mutation:** the closure returns the wrong view/value; must go RED at the
oracle. A never-invoked closure otherwise looks like success (feasibility
E5).

## 7. E6 — lifetime under composition

- Build `VStack { Text("a"); Text("b") }` (or, if E5 stopped, a
  modifier-chained tree via E3/E4 shapes only — E6 does not depend on E5).
- Drop every intermediate: release the Go-side handles, `runtime.GC()`,
  then render the root.
- The discipline to reproduce is the bridge's `retainDerivedView(from:)`
  parent/child ownership and `swiftruntime.ManagedValue`'s pin/Destroy
  contract — note that dropping a `ManagedValue` without `Destroy` is a
  *process panic at next GC* by design, which makes E6's GC hammer double as
  a leak detector for every experiment before it. E6 exposed and led to a fix
  for an E3/E4 consumed-value pinner leak; focused probes alone had missed it.
- Run the whole suite under `-count=10` and, once green, with
  `GODEBUG=clobberfree=1` if the use-after-free needs flushing out.

## 8. Reporting and exit

- Each experiment lands as a dated spec in `docs/specs/`, pass or fail,
  with its mutation-check evidence inline (the command, the RED output).
- The feasibility doc's §1 table gets revised in place when E4's census
  lands, with the census command added to its Appendix A.
- `docs/NEXT.md` gets the verdict: which of the three §5 outcomes occurred,
  and what it unblocks or closes.
- Anything that graduated out of `internal/swiftuiprobe` (float lowering
  updates, closure synthesis, opaque-type resolution) moves into its owning
  package with tests; the probe package keeps only what is
  SwiftUI-specific.

## 9. Open questions, collected

The remaining open item is escaping SwiftUI event-callback ownership, which
blocks controls that retain a Go-provided action. The nonescaping result-builder
case is proved; it must not be generalized to this distinct ownership shape.
Resolve it only with a measurement and recorded command.
