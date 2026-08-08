# Implementation path for the SwiftUI experiments

Companion to `docs/swiftui-feasibility.md`, written 2026-08-07 at `283514f`.
That document says *what* to test and *what would kill it*; this one says
*where the code goes, which existing APIs carry each step, and what is open*.
It changes nothing about the experiments' order, pass criteria, or kill
criteria — if the two documents disagree, the feasibility document wins.

Everything here was checked against the tree at `283514f`. Claims about
package APIs are `[READ]` from source; nothing below has been executed.
Open questions are marked **OPEN** with the command or probe that resolves
them — resolve, don't guess.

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

**OPEN:** whether `Load` accepts a framework path as written or needs the
dyld shared-cache spelling. Resolve by running it, before E1, as its own
tiny test.

### 1.3 The oracle seam

The bridge's render path is reachable from Go today without modification:

- `swiftui.ViewFromPointer(ptr uintptr) View` (`view.go:455`) wraps a raw
  handle in the bridge's `View` type.
- `swiftui.RenderPNG(path, root, w, h, scale)` (`render.go:8`) renders it
  through `_SUIRenderPNG`.

So the level-1 structural comparison is: build the view twice — once via
bridge calls, once via direct symbol calls — then `RenderPNG` both and
compare bytes. A helper in `swiftuiprobe`:

```go
func renderEqual(t *testing.T, goBuilt uintptr, bridgeBuilt swiftui.View) bool
```

**OPEN:** whether `RenderPNG` output is byte-deterministic across two calls
in the same process for the *same* input. Establish this first — render the
same bridge view twice and compare — because if identical inputs differ,
byte comparison is the wrong oracle and the helper must decode and compare
pixels instead. This is a five-minute pre-test that protects every
experiment after it.

**OPEN:** what the bridge's handle actually points to — an `AnyView` boxed
how? Read `bridge_render.gen.swift` and `bridge_views.gen.swift` for the
boxing convention (likely `Unmanaged.passRetained` of a class box or an
`AnyView` in an allocated buffer). E1 step 7 needs the Go-built value in
*the same* boxed form before handing it to `ViewFromPointer`; comparing a
bare `AnyView` buffer against a bridge box would fail for packaging reasons,
not dispatch reasons.

## 2. E1 — generic dispatch (`EmptyView` → `AnyView`)

Each step of the feasibility doc's seven, mapped to an existing API:

| E1 step | carried by |
|---|---|
| 1. dlopen | `swiftruntime.Open` + `Runtime.Load` (§1.2) |
| 2. `EmptyView` metadata | `rt.TypeByMangledName("7SwiftUI9EmptyViewV")` — **OPEN:** confirm accepted spelling; `swiftmangle.MangleMetadataSymbol` produces the symbol if resolution-by-name fails |
| 3. `View` protocol descriptor | `rt.ProtocolBySymbol("$s7SwiftUI4ViewMp")` |
| 4. conformance → witness table | `Type.Conformance(p) (uintptr, bool)` — already returns the table, not just a bool. **This is the kill-criterion call.** |
| 5. construct `EmptyView` | `swiftcall.Invoke` on `$s7SwiftUI9EmptyViewVACycfC`. `EmptyView` is an empty struct; its init should return nothing meaningful. Confirm size via `Type.Layout()` before assuming — a 0-size value needs no result handling at all. |
| 6. `AnyView.init<A: View>` | `swiftcall.Invoke` on `$s7SwiftUI7AnyViewVyACxcAA0D0RzlufC` with value (indirect or by-register per `A`'s layout — for `EmptyView`, nothing), then metadata, then witness table trailing. The generic-trailing convention is measured in `witness-convention-2026-08-07.md`; follow it, don't re-derive. |
| 7. compare | §1.3 oracle seam |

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

- Build the `String` with `swiftstring.FromUTF8`; release with
  `String.Release` per that package's ownership contract.
- **OPEN — ownership at the call:** does `Text.init(verbatim:)` consume the
  string at +1 (caller's release then double-frees) or borrow it (caller
  must still release)? Swift's convention for `__owned` init parameters is
  consume-at-+1, but *measure it*: construct, call, release per each
  hypothesis, and let crashes/leaks under the E6-style GC hammer arbitrate.
  Record the answer in the E2 spec; 44 wrappers will reuse it.
- A 16-byte `String` is two words in registers; `swiftcall.Invoke` with two
  `KindInt` args carries it. The four-case test matrix (ASCII, empty,
  multi-byte, heap-form) is exactly the feasibility doc's.
- `Text` is not `EmptyView`-sized. Get its layout from metadata, construct
  into a `ManagedValue`, wrap in `AnyView` via the E1 recipe, render.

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

Then the SwiftUI half:

- `padding` is a protocol-extension method, generic over `Self`. Its call
  shape is: self (the view value, likely indirect), the `CGFloat` in v0,
  then `Self` metadata and the `View` witness table trailing — the same
  trailing convention E1 proved, plus one float. Nothing new beyond the
  register file.
- The `some View` return: per the feasibility note, **try the
  wrap-in-`AnyView` route first.** The opaque type's metadata is reachable
  via its descriptor if needed, but if `AnyView.init` only needs metadata +
  witness table — both derivable from the opaque descriptor at run time —
  the "resolve the concrete type" machinery may never be built. Decide from
  the E3 measurement, and record which route was taken.
- **OPEN:** where does the opaque return land — indirectly via x8 into a
  caller buffer sized how? The opaque type descriptor names the underlying
  type at run time; size the buffer from *that* metadata. If this proves
  fiddly, that is E3's real finding.

## 5. E4 — ten wrappers, then the census

Order of operations (the feasibility doc's pre-check, made mechanical):

1. **Census first.** Script in `~/tmp/claude-tmp/`: for each of the 184
   no-nested-block wrappers, extract the SwiftUI API it calls (the one
   construct-and-box line), mangle or grep the corresponding symbol in
   `SwiftUICore.tbd` *and* `SwiftUI.tbd`, and emit a CSV:
   `wrapper, api, symbol, exports(bool)`. The Appendix A demangle loop in the
   feasibility doc is the per-API tool; this just runs it 184 times.
   `swiftmangle.MangleFunc` helps where the API is a plain init; grep +
   `swift demangle` covers the rest. **Report the surviving count in the E4
   spec** — that number revises §1 of the feasibility doc whether or not any
   binding is ever written.
2. **Pick ten from the survivors**, spanning handle-in/handle-out, string,
   scalar, enum. Enums are the one shape with no measured precedent —
   **OPEN:** a frozen enum's case is passed as its raw tag; verify against
   one fixture case before trusting it in a SwiftUI call.
3. **Bind and render each against its bridge twin** using the E1–E3
   recipes. No new mechanism should be needed; if one is, that wrapper was
   mis-classified and that, too, goes in the spec.

Kill criterion unchanged: fewer than seven of ten *among confirmed-exporting
wrappers* means the 184 tally measured syntax, and §1 gets revised.

## 6. E5 — a Swift function value from Go

The staged path, smallest ABI surface first. Stages 1–3 never touch SwiftUI.

1. **Fixture, non-escaping `() -> Int`.** Add to
   `internal/fixture/fixture.swift` a function
   `measureCallClosure(_ f: () -> Int) -> Int` that just invokes `f`.
   A thick function value is `{ function pointer, context pointer }` passed
   as two words. For a Go-made closure with no captures, context can be
   null. The callee invokes the function pointer under `swiftcc` with
   context in x20 — the callback must therefore be a piece of code that
   tolerates that convention. **OPEN:** whether a plain C-convention Go
   `cgo` export survives being called with x20 set (it should — arm64 C
   callees ignore x20 — but *the return-value reabstraction is the real
   question*: a non-generic `() -> Int` should be direct, unreabstracted.
   Measure).
2. **Fixture, escaping closure.** Escaping requires a real refcounted
   context object so Swift can retain/release it. This is where
   `swift_allocObject` enters, and where the ObjC block work
   (`internal/objcblock`, `block-lifetime-2026-08-07.md`) is the precedent
   for lifetime discipline but — as the feasibility doc insists — *not the
   ABI*. The heap-object metadata for the context is the hard part;
   `swiftarray`'s Allocator solved the analogous problem by borrowing a
   stdlib intrinsic rather than hand-building metadata. Look for the same
   move here (e.g. a stdlib entry point that boxes a value into a
   refcounted object) before hand-rolling class metadata.
3. **Fixture, generic `() -> A`.** This adds reabstraction: a generic return
   is passed indirectly through a thunk. This stage decides the kill
   criterion — if the reabstraction thunk cannot be expressed without
   compiled Swift, stop here and write it up; the cap is ~61% and that is a
   result.
4. **SwiftUI: `VStack.init(alignment:spacing:content:)`.** Only after 1–3.
   Alignment and spacing add an `HorizontalAlignment` (struct) and
   `CGFloat?` (optional — **OPEN:** optional-of-float lowering, one more
   fixture measurement) on top of the closure.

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
  a leak detector for every experiment before it.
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

The **OPEN** items above, in the order they block:

1. `RenderPNG` byte-determinism (blocks the oracle, so everything). §1.3
2. Bridge handle boxing convention (blocks E1 step 7). §1.3
3. `Runtime.Load` framework-path spelling (blocks E1 step 1). §1.2
4. `TypeByMangledName` spelling for SwiftUI types (blocks E1 step 2). §2
5. `AnyView` layout / return convention (blocks E1 step 6). §2
6. `Text.init(verbatim:)` string ownership (+1 vs borrow) (blocks E2). §3
7. Opaque-return buffer sizing (blocks E3). §4
8. Frozen-enum lowering (blocks one E4 shape). §5
9. x20-tolerance and return reabstraction for a C-convention callback
   (blocks E5 stage 1). §6
10. Optional-of-`CGFloat` lowering (blocks E5 stage 4). §6

None of these is answered in this document, and none should be answered
anywhere except by a measurement with its command recorded.
