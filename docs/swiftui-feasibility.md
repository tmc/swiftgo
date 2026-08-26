# Can swiftgo replace the SwiftUI bridge? An experiment plan

> **Historical proof design.** The experiments this document proposes were run;
> SwiftUI shipped as a separately gated product. Use
> [`docs/specs/generic-interop-roadmap-2026-08-14.md`](specs/generic-interop-roadmap-2026-08-14.md) for current status and
> remaining release gates. Its kill criteria remain the record of what would
> have stopped the work, and are kept for that reason.

Written 2026-08-07 at `283514f`. This document is a **proof design**, not a
proposal. It exists to answer one question as cheaply as possible, and to fail
fast if the answer is no.

**The claim under test:** Go can construct and compose SwiftUI views by calling
`SwiftUICore`'s exported symbols directly, with no compiled Swift on the call
path, replacing some or all of the 299 `@_cdecl` wrappers in
`github.com/tmc/swiftui/internal/swift/Sources/*.gen.swift`.

Read `docs/specs/spec.md` and `docs/NEXT.md` first. The measurement discipline
there — `[PROVED]`/`[READ]`/`[INFERRED]` tagging, mutation-checking with a
`grep` that confirms the mutation landed, refuse-rather-than-guess — applies to
everything here without exception.

---

## 0. Why this is worth testing at all

An earlier assessment in this project concluded the idea was structurally
impossible, on the grounds that SwiftUI's API is generic and result-builder
based so the needed entry points do not exist as symbols. **That assessment was
wrong, and it was wrong because it reasoned instead of looking.** It also looked
in the wrong image: `SwiftUI.framework` exports little of the core value types,
while `SwiftUICore.framework` exports 46,453 symbols including 1,155 on `Text`
alone.

Measured in `SwiftUICore.tbd` (MacOSX26.sdk), demangled **[PROVED]**:

```text
SwiftUI.AnyView.init<A where A: SwiftUI.View>(A) -> SwiftUI.AnyView
SwiftUI.EmptyView.init() -> SwiftUI.EmptyView
SwiftUI.Text.init(verbatim: Swift.String) -> SwiftUI.Text
SwiftUI.VStack.init(alignment:spacing:content: () -> A) -> SwiftUI.VStack<A>
(extension in SwiftUI):SwiftUI.View.padding(CoreGraphics.CGFloat) -> some
type metadata accessor for SwiftUI.EmptyView      ($s7SwiftUI9EmptyViewVMa)
type metadata accessor for SwiftUI.Text           ($s7SwiftUI4TextVMa)
type metadata accessor for SwiftUI.AnyView        ($s7SwiftUI7AnyViewVMa)
protocol descriptor for SwiftUI.View              ($s7SwiftUI4ViewMp)
```

`AnyView.init<A: View>` is an **unspecialized generic entry point**. That is the
crux: it takes the value plus `A`'s metadata plus `A`'s `View` witness table,
all supplied at run time. swiftgo measured exactly that convention on
2026-08-07 (`docs/specs/conformance-lookup-2026-08-07.md`).

Opaque return types are also reachable: `View.padding` exports an **opaque type
descriptor** alongside the function, so the concrete `some View` type is
resolvable at run time rather than being a compile-time secret.

## 1. What the bridge actually asks of us

Measured over the committed 299 wrappers **[PROVED]**:

| | count |
|---|---|
| bodies with **no nested block** (one construct-and-box) | **181** |
| bodies containing a closure or builder block | **118** |
| signatures taking an opaque view handle | 121 |
| signatures taking `Double` (i.e. `CGFloat`) | 54 |
| signatures taking a C string | 43 |
| signatures taking an array of handles | 13 |
| signatures taking a `@convention(c)` callback | 11 |
| lines mentioning `@State`/`@Binding`/`@Environment` | 14 |

Median body length is 6 lines. The 181/118 split is the shape of the answer:
a large majority of the boundary is one call, and a substantial minority needs
Go to supply a Swift function value.

**The 121 opaque handles are the easy case, not the hard one.** A view pointer
is a boxed value Go passes back and never inspects; it needs retain/release
discipline, which `swiftruntime`'s `ManagedValue` already provides, and no type
knowledge at all.

## 2. The oracle

Do not invent a way to check the answer. **`github.com/tmc/swiftui`'s existing
bridge is the differential oracle.** For any view Go builds directly, the bridge
can build the same view through compiled Swift, and the two can be compared.
This is the same discipline as `swiftgen`'s differential harness: compare
against Swift, never against a Go-side expectation.

Two comparison levels, in increasing strength:

1. **Structural** — hand both pointers to the bridge's own render path
   (`render.go`, `SUIRender*`) and compare output bytes.
2. **Behavioural** — display both and compare a screenshot.

Level 1 is enough for every experiment below. If a Go-built `AnyView` renders
byte-identically to a bridge-built one, the value is indistinguishable to
SwiftUI, which is the only definition of correct that matters.

## 3. The experiments

Ordered by **cheapest disproof first**, not by pipeline order. Each states a
kill criterion. If an experiment fails on its own terms, stop and record it;
do not route around it.

Every experiment carries the standing rules: mutation-check each assertion,
`grep` to confirm the mutation landed before believing a survivor, never
`git checkout --` to revert, scratch in `~/tmp/claude-tmp/`.

### E0 — Preconditions that must hold before any result is interpreted

Not an experiment. Two ways to spend a day misreading a failure.

**Run on the real main thread.** SwiftUI construction, and certainly the render
path, are main-actor bound. A call from an arbitrary goroutine thread can crash
or behave nondeterministically, and the symptom is indistinguishable from an ABI
error — you will "discover" that the calling convention is wrong when it is not.
`runtime.LockOSThread()` in `init()` is necessary but **not sufficient**: it
pins the goroutine to *a* thread, not to *the* main thread. Go's main goroutine
starts on the process main thread, so the experiments must run there directly —
not in a `go func`, and not in a `testing` goroutine unless it has been
established that the test binary's main thread is the one executing.
`swiftui`'s own examples call `runtime.LockOSThread()` in `init()` for exactly
this reason; follow that pattern. **Until this is settled, no failure below is
attributable.**

**`dlopen` SwiftUI, not SwiftUICore.** The construction symbols live in
SwiftUICore, but `SwiftUI.tbd` lists SwiftUICore under `reexported-libraries`
**[PROVED]**, so opening SwiftUI gets both. The oracle in §2 goes through the
bridge's render path, which links SwiftUI proper and drags in the wider
framework stack. Opening only SwiftUICore satisfies steps 2–6 of E1 and then
strands step 7 on a missing image.

### E1 — Generic dispatch into SwiftUI, with nothing else in the way

**The single most informative experiment, and the one that can kill the idea.**

`EmptyView.init()` takes no arguments, so this tests generic dispatch and
nothing else: no String, no floats, no closures, no collections.

1. `dlopen` SwiftUI (which re-exports SwiftUICore; see E0), on the main thread.
2. Call `$s7SwiftUI9EmptyViewVMa` to get `EmptyView` metadata.
3. Resolve `$s7SwiftUI4ViewMp` for the `View` protocol descriptor.
4. `swift_conformsToProtocol2(EmptyViewMetadata, ViewDescriptor)` → witness
   table. **This is the step that decides everything.**
5. Call `$s7SwiftUI9EmptyViewVACycfC` to construct the value.
6. Call `AnyView.init<A: View>` with the value, the metadata and the witness
   table in the trailing positions.
7. Compare the resulting `AnyView` against one the bridge produced.

**Passes if** the conformance lookup returns non-nil and the resulting `AnyView`
is structurally identical to the bridge's.

**Kill criterion:** if `swift_conformsToProtocol2` returns nil for
`EmptyView: View`, stop. It would mean SwiftUI's conformances are not
discoverable by the ordinary runtime path — perhaps registered lazily, perhaps
in a form the lookup does not serve — and every downstream experiment depends on
this working. Investigate *why* before continuing; do not work around it.

**Mutation:** pass the metadata and witness table *first* rather than trailing.
Must go RED. If it stays green, the test is not exercising what it claims —
this is the exact failure mode that made three witness tests toothless on
2026-08-07.

**Unblocks:** everything.

### E2 — A String crosses the boundary

`Text.init(verbatim: Swift.String)`. Adds exactly one new variable to E1.

Construct a Swift `String` from Go (`swiftstring`; see `stdlib-types.md` for
what is measured and what is not), pass it, wrap the `Text` in `AnyView`,
compare against the bridge's `SUIText` for the same input.

**Passes if** the rendered output matches for ASCII, empty, multi-byte UTF-8,
and a string long enough to be heap-allocated rather than small-form.

**Kill criterion:** if only small-form strings work, record it as a gap — this
does not kill the project, it bounds it. 43 of 299 wrappers take strings.

**Mutation:** pass a string with the wrong length; must go RED.

### E3 — A float reaches a register

`View.padding(CoreGraphics.CGFloat)`.

**Correction, 2026-08-07.** This section originally said `swiftcall` has no
float path and that E3 would therefore be mostly work in `swiftcall`. That was
wrong, and it was wrong because it trusted `abi-shapes.md` §8 instead of reading
the code. `swiftcall` lowers `KindFloat` and `KindVector` through v0–v7 with
stack spill, reads back v0–v3, and is differentially tested against a compiled
Swift fixture — seven passing tests including mixed register files and float
stack spill **[PROVED]**. `abi-shapes.md` §8 was stale and has been corrected.

So **E3's first step is reconciliation, not construction**: `Classify` still
refuses a float parameter as `unsupported-type` on the type name, which is now
a *classifier* gap rather than a lowering gap. Connect the existing lowering to
the verdict; do not write new lowering. Check for an existing implementation
before building anything this plan calls for — this was the second stale-spec
surprise in one document.

**Passes if** `padding(20)` on a Go-built view renders identically to the
bridge's `SUIViewPadding(view, 20)`.

**Kill criterion:** none — this is mechanical. If it fails, `swiftcall`'s float
lowering is wrong and must be fixed regardless; 54 of 299 wrappers need it. That
lowering is already measured, so a failure here more likely means `CGFloat`
reaches the callee differently than a bare `Double` does — check that before
suspecting the register path.

**Note:** `padding` returns `some View`. Resolving the opaque type descriptor to
get the concrete type is the new capability here, and it may prove unnecessary —
if the result is immediately wrapped in `AnyView`, the concrete type may never
need naming. **Determine which before building the general mechanism.** This is
the most likely place to over-build.

### E4 — The 181-wrapper claim, end to end

Pick ten wrappers from the no-nested-block set spanning different shapes
(handle-in/handle-out, string, scalar, enum) and bind all ten directly. Render
each against its bridge equivalent.

**Do the symbol pre-check first, before binding anything.** Symbol existence is
a *per-API* question, not one settled by the four APIs sampled in §0. Much of
SwiftUI's public API is `@inlinable`, and `inlinable-linkage-2026-08-07.md`
measured that roughly a quarter of `@inlinable public` declarations have no
exported symbol at all — the body lives in the client binary. So for each of the
ten, grep the `.tbd` for the underlying initializer or modifier and confirm it
exports before writing any Go. Then extend the check to all 181 and **report the
surviving count**.

This is the most likely way the §1 estimate shrinks, and it would shrink for a
reason that has nothing to do with dispatch working. Finding that only, say, 120
of the 181 export is a *result*, not a setback — but discovering it one wrapper
at a time during implementation would be.

**Passes if** all ten match.

**Kill criterion:** if fewer than seven match *among wrappers whose symbols were
confirmed to exist*, the "181 are simple" tally is measuring syntax rather than
semantics, and the estimate in §1 is wrong. Revise the number before proceeding.

**Unblocks:** the go/no-go decision on ~61% of the boundary.

### E5 — A Swift closure made in Go

**The gate on the remaining nested wrappers.** T1 now proves a
Go-constructed `TupleView<(AnyView, AnyView)>` and nested `VStack` at arities
2, 3 and 10. T7 proves erased-`AnyView` payload selection for 56 conditional
wrappers; its same-type `_ConditionalContent` discriminator is inert in the
render path and general `buildEither` semantics remain unproved. The 23
dynamic wrappers need `ForEach` plus a generic content closure; T8 refuses
them under the no-shim rule because that closure needs compiler-generated
reabstraction. Their individual APIs still need measured ABI lowerings.
Escaping SwiftUI event callbacks remain a separate ownership boundary.

`VStack.init(alignment:spacing:content: () -> A)` takes a closure. A Swift
function value is a `{ function pointer, context }` pair under `swiftcc`, with
reabstraction rules for generic returns. The nearest measured thing is the
Objective-C block work (`block-lifetime-2026-08-07.md`), which is *related but
not the same ABI*.

Start smaller than SwiftUI: find a stdlib or fixture function taking a
non-escaping `() -> Int` and call it with a Go-made closure. Only once that
works should SwiftUI be attempted.

**Passes if** `VStack` built with a Go-supplied content closure renders
identically to `SUIVStack`.

**Kill criterion:** if the reabstraction thunk cannot be constructed without
compiled Swift, **record it and stop**. That is a real wall, and it caps the
project at ~61% of the boundary — which is still a result worth having, not a
failure.

**Mutation:** return the wrong value from the closure; must go RED. A closure
that is never invoked will otherwise look like success.

### E6 — Lifetime under composition

Not optional, and easy to defer wrongly. The bridge's modifier path calls
`retainDerivedView(from:)`, implying parent/child ownership a direct binding
must reproduce exactly. Getting this wrong is a use-after-free, not a compile
error, and it will not show up in E1–E5, which build one view and drop it.

Build a nested tree, release the intermediate handles, force a Go GC, and render.

**Passes if** the tree renders correctly after the intermediates are dropped and
a `runtime.GC()` has run.

**Kill criterion:** none — this must be solved, not routed around. See
`ownership.md` and the `ManagedValue` pin discipline.

## 4. What would make us stop

State these now, while it is cheap to be honest.

- **E1's conformance lookup returns nil.** Fatal to the whole approach.
- **An escaping SwiftUI event callback needs compiled Swift.** Not fatal; it
  caps the result near the direct-wrapper subset and means the bridge shrinks
  rather than disappears.
- **`@State` and property wrappers turn out to be load-bearing.** Only 14 lines
  touch them today, which suggests they are not — but that count is of the
  *bridge*, not of what a real app needs. If Go-side state cannot drive SwiftUI
  invalidation, views will render once and never update, which is not a usable
  binding no matter how many wrappers were replaced.
- **The effort exceeds the benefit.** The bridge is generated and vendored as a
  prebuilt dylib. If a no-shim binding is slower, more fragile, or merely
  equal-but-different, the honest answer is to keep the bridge. This document
  tests feasibility, which is not the same as desirability.

## 5. What success would actually look like

Not "SwiftUI works from Go with no Swift." Realistically:

- **E1–E4 pass**: the measured direct sample passes and the export census
  identifies 96 selected operation symbols among 181 flat wrappers. That is
  evidence for a direct subset, not a claim that all 181 have a measured ABI
  and dependency closure. The bridge can shrink toward the closure-taking
  core, but `swift build` remains required.
- **E5/T1/T7 builder paths pass**: direct multi-child `VStack` construction
  works for static and erased-payload conditional composition, lifting
  structural reachability to 191/299 (63.9%). T7 does not establish general
  conditional discriminator semantics. T8 refuses dynamic composition because
  its `ForEach` content needs compiler-generated generic reabstraction.
  The bridge cannot yet be deleted because escaping event callbacks remain
  unmeasured.
- **E1 fails**: the constraint does not reach SwiftUI, and `docs/NEXT.md`'s
  advice to target frameworks with concrete, non-generic entry points stands
  unchanged.

Each outcome is worth knowing, and E1 is a day's work rather than a project's.
That asymmetry is the entire argument for running it.

## 6. Provenance

Symbol measurements taken 2026-08-07 from
`/Library/Developer/CommandLineTools/SDKs/MacOSX26.sdk/System/Library/Frameworks/SwiftUICore.framework/SwiftUICore.tbd`,
demangled with `swift demangle`. Wrapper tallies computed over
`github.com/tmc/swiftui/internal/swift/Sources/*.gen.swift` at that date.
Every count in this document is reproducible with the commands in
Appendix A; a `[PROVED]` tally without its command is not reproducible and
does not meet this project's own standard.
The original document was a symbol-and-source proof design. Runtime results
live in the dated E0–E6 specs: E4's ten semantic samples and E5's nonescaping
`VStack` builder pass by their recorded commands; the escaping event-callback
boundary remains open.

## Appendix A — reproduction commands

Every `[PROVED]` count in this document, with the command that produced it. A
tally without its command cannot be re-run and does not meet this project's own
standard; two readers counting "symbols" different ways will disagree and both
be right.

    TBD=/Library/Developer/CommandLineTools/SDKs/MacOSX26.sdk/System/Library/\
    Frameworks/SwiftUICore.framework/SwiftUICore.tbd
    SRC=$GOPATH/src/github.com/tmc/swiftui/internal/swift/Sources

**Symbol counts.** Note what is being counted: unique *mangled symbols*, and
for `Text`, symbols whose **context is** `SwiftUI.Text` — its members — not
every symbol that mentions `Text` somewhere in a parameter type.

    # 46453 -- all unique mangled symbols in the image
    grep -o "_[$]s[0-9A-Za-z_]*" $TBD | sort -u | wc -l

    # 1155 -- members OF SwiftUI.Text
    grep -o "_[$]s7SwiftUI4TextV[0-9A-Za-z_]*" $TBD | sort -u | wc -l

    # 1349 -- any symbol mentioning Text, incl. as a parameter type
    grep -o "_[$]s[0-9A-Za-z_]*4TextV[0-9A-Za-z_]*" $TBD | sort -u | wc -l

Counting every token that mentions `SwiftUI` anywhere gives the same 46453,
because the module qualifies nearly every symbol in the image. A reader counting
"symbols mentioning Text" will get 1349 rather than 1155; both are correct
answers to different questions, which is precisely why the command is recorded.

**Wrapper tallies.** All operate on the concatenated bridge sources:

    cat $SRC/*.gen.swift > /tmp/bridge.swift    # use ~/tmp/claude-tmp in practice

    # 299 -- total wrappers (anchor the annotation; comments may mention @_cdecl)
    rg -N '^\s*@_cdecl\("' $SRC/*.gen.swift | wc -l

    # signature shapes: 43 strings, 54 Double, 121 handles, 11 callbacks, 13 arrays
    rg -N -A1 '^\s*@_cdecl\("' $SRC/*.gen.swift | rg -c 'UnsafePointer<CChar>'
    rg -N -A1 '^\s*@_cdecl\("' $SRC/*.gen.swift | rg -c 'Double'
    rg -N -A1 '^\s*@_cdecl\("' $SRC/*.gen.swift | rg -c '_ [a-zA-Z]*: UnsafeMutableRawPointer'
    rg -N -A1 '^\s*@_cdecl\("' $SRC/*.gen.swift | rg -c '@convention\(c\)'
    rg -N -A1 '^\s*@_cdecl\("' $SRC/*.gen.swift | rg -c 'UnsafePointer<UnsafeMutableRawPointer>'

These signature counts are **not disjoint** — a wrapper taking a handle and a
`Double` is counted in both rows. They do not sum to 299 and are not meant to.

    # 181 simple / 118 with a closure or block
    awk '/@_cdecl/{f=1;started=0;body="";next}
         f&&!started&&/\{[ ]*$/{started=1;next}
         f&&started&&/^}/{ if(index(body,"{")==0) s++; else c++; f=0; next }
         f&&started{body=body $0 "\n"}
         END{print "simple:",s; print "block:",c}' bridge.swift

**The 181/118 split is a syntactic proxy**, and E4 exists partly to test it. It
asks whether a wrapper body contains a nested `{`, which is a good signal for
"one construct-and-box call" and a poor one for "Go could express this". Treat
181 as an upper bound on the easy set, never as a count of wrappers already
known to be bindable.

**Symbol existence for a specific API** (the E4 pre-check):

    grep -o "_[$]s7SwiftUI[0-9A-Za-z_]*" $TBD | sort -u \
      | while read s; do echo "${s#_} => $(echo ${s#_} | swift demangle -compact)"; done \
      | grep 'YourType.init'
