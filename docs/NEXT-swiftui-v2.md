# swiftui/v2 — a Go SwiftUI API with no artifact of our own

> **Historical work spec.** The implemented package and current remaining gates
> are tracked in [`docs/specs/generic-interop-roadmap-2026-08-14.md`](specs/generic-interop-roadmap-2026-08-14.md).

Work spec. Written 2026-08-07, after E0–E6, T1, T7, T8. Read
`docs/NEXT-swiftui.md` §0 first for the measured state, and
`docs/ffi-memory-debugging.md` before instrumenting anything.

This is a different path from T2–T6. Those tasks incrementally replace bridge
wrappers. This one asks what a *good Go API* looks like when the answer must
ship as a Go package and nothing else.

---

## 0. The constraint, stated exactly

**v2 ships zero build artifacts of our own.** No `@_cdecl` wrappers, no
`libSwiftUIBridge.dylib`, no `swift build` in any consumer's path. `go build`
produces a working binary on a stock macOS install.

What v2 *may* use: anything Apple ships. `dlopen` of
`SwiftUI.framework`, `SwiftUICore.framework`, `AppKit`, the Swift runtime
dylibs in `/usr/lib/swift`. Those are the platform, not our artifact.

### The oracle problem — read this before deleting anything

The existing Swift bridge is what every probe compares against. It is the
reference implementation that makes "direct render byte-matches bridge render"
meaningful. **Do not delete it.** It moves from *dependency* to *test
fixture*: built under a build tag, used only to produce reference PNGs, never
linked by anything a user runs.

The fixture exports live only in the sibling bridge's hand-owned
`bridge_oracle.swift`, behind Swift's `SWIFTUI_ORACLE` compilation condition.
`swiftuioracle`-tagged Go tests build that fixture explicitly. Generated Swift
sources and ordinary bridge builds neither define nor export them.

A v2 that ships no dylib but is tested against no reference is worse than
what we have. State in each task how it is oracled.

### cgo is a separate question

The probes' callback thunks are naked-asm functions inside cgo comments. cgo
is a toolchain requirement, not a shipped dylib, so it does not violate the
constraint above. Removing it is desirable (T12) but not blocking, and it
should not be conflated with the dylib rule.

---

## 1. What v2 already has

From `docs/NEXT-swiftui.md` §0, all independently verified:

| capability | status |
|---|---|
| metadata, conformances, generic dispatch | proved |
| opaque `some View` returns, erase-first | proved |
| `Text` across four string shapes | proved |
| ~12 semantic modifiers | proved |
| single-child container init | proved (E5) |
| arbitrary child counts by arity-two TupleView folding | proved (T1, T9) |
| conditionals | proved, and see below (T7) |
| 96 flat wrappers with exported symbols | census-verified |
| persistent `NSHostingView` root replacement | proved |
| direct `Button` action invocation | proved (T10); routing API not yet designed |

**T7 changed the shape of the API, not just the count.** At the erased
instantiation the `_ConditionalContent` discriminator is inert. v2 therefore
never constructs a conditional: it branches in Go and passes the selected
`AnyView`. SwiftUI's `if`/`else` becomes Go's `if`/`else`, exactly.

`@State` graph attachment remains refused. v2 instead has an immediate-mode
application model: Go owns state, rebuilds the tree, and replaces the root of
a persistent `NSHostingView`. T10 proves a direct action closure can be
invoked, but no general callback-routing API is supported yet.

---

## T9 — Dynamic child counts without `ForEach`

**Decides 23 wrappers. Run this first: cheapest, sharpest oracle.**

T8 refused `ForEach` on two independent grounds — the standard initializer is
not exported, and the exported path needs a compiler-generated reabstraction
closure. But `ForEach`'s job in SwiftUI is *identity for diffing*. Producing N
children is a separate problem, and may not need it.

### The idea

Fold N children into a binary tree of `TupleView<(AnyView, AnyView)>` — the
exact type T1 proved — erasing each interior node to `AnyView`:

```text
[a b c d]  →  Tuple(AnyView(Tuple(a,b)), AnyView(Tuple(c,d)))
```

Every node is the same known-good type. No new mangling, no new metadata, no
arity ceiling.

### The thing that kills it

Whether `AnyView` wrapping a `TupleView` still contributes **multiple**
entries to SwiftUI's view list, or collapses to **one** opaque child. If it
collapses, a 4-child `VStack` becomes a 2-child `VStack` of two 2-child
groups, and spacing diverges.

This is not a judgement call. It is a byte comparison.

### Steps

1. Build a flat 4-child `VStack` through the bridge fixture. Record its bytes.
2. Build the folded tree from Go, render, compare.
3. If they match, extend to 5 (odd, forces an unbalanced fold), 11 (past the
   `@ViewBuilder` arity cap, which is the entire point), and 1 (degenerate —
   must not wrap at all).
4. If they differ, try a right-leaning spine (`Tuple(a, Tuple(b, Tuple(c,d)))`)
   before concluding. The two shapes fail differently if the cause is
   flattening depth rather than flattening at all.

### T9 oracle

Direct render equals bridge render for each N, **and** the N-child render
differs from the (N−1)-child render, **and** it differs from the 178-byte
blank. The middle control is the one that matters: without it, a fold that
silently drops children passes.

### T9 mutation

Drop the last child from the fold and require RED with an asserted message.
Not a crash-based mutation — dropping a child renders happily.

### T9 kill criteria

If neither fold shape byte-matches at N=4, T9 fails and the 23 dynamic
wrappers stay refused. Report the negative with the same energy as a positive;
it converts an open question into a bound.

---

## T10 — The closure wall, as one question

**This is the pivotal task of v2.** Two separate refusals — escaping event
callbacks (`Button(action:)`) and `ForEach`'s reabstraction closure — are the
same problem wearing different clothes.

A Swift thick closure is `{function pointer, context pointer}`. We can already
write the entry thunk (the probes do, in naked asm). The context must be a
heap object the Swift runtime will `swift_retain` and `swift_release`
correctly, and eventually deallocate.

### The question, precisely

**Can Go synthesize a heap object that Swift's runtime refcounts correctly,
using only symbols Apple exports?**

T10 now proves that a direct action closure with a borrowed stock-Swift
context is viable. Per-callback identity, routing, and replacement-time
lifetime are engineering work still to be designed and witnessed; the public
API omits events until a two-action routing mutation proves them. `ForEach`'s
reabstraction closure remains a separate boundary.

### Approaches, in order of preference

1. **Borrow metadata.** Find an existing exported Swift class whose instances
   are inert (no deinit side effects), allocate one via its exported
   allocating initializer, and use it as an opaque context. Cheapest if it
   works; the context need only be *valid*, not *ours*.
2. **`swift_allocObject` with borrowed metadata.** Allocate directly against a
   known class's metadata, sized to hold our payload. Requires the payload to
   fit within the class's instance size, or the size passed to be honoured —
   measure, do not assume.
3. **Synthesized class metadata.** Construct a class metadata record from Go.
   Highest risk; the layout is a runtime implementation detail. Only attempt
   after 1 and 2 fail, and record exactly which field defeated it.

### T10 oracle

A `Button(action:)` whose action, when invoked, writes a sentinel Go-side.
Required: the sentinel is written; the button's render byte-matches the
bridge's; the closure survives at least one forced `runtime.GC()` **and** one
render cycle before invocation.

### T10 mutation

Two, and both are needed because they fail differently:

- **Wrong sentinel** — proves the callback is ours and not a coincidence.
- **Release-early** — drop a retain the runtime expects, run under
  `MallocScribble` + `MallocNanoZone=0` and Guard Malloc, and require the
  failure. If this does *not* fail, the ownership claim is unproven regardless
  of how clean the happy path looks. `clobberfree` cannot see this; it only
  fills Go spans (`runtime/mgcsweep.go:970`).

### T10 kill criteria

Three genuine attempts across approaches 1–3, then report. The outcome must
separate closure allocation, action invocation, callback routing, and
reabstraction; they are related ABI questions, not interchangeable claims.

---

## T11 — The API surface

Do not start before T9 and T10 report. Their answers change what is
expressible, and an API designed around a capability we do not have is worse
than no API.

The current API contract is
[`swiftui-v2-api-2026-08-08.md`](specs/swiftui-v2-api-2026-08-08.md). It
fixes the ownership, main-thread, artifact, and callback-absence boundaries
before generated constructors are introduced.

### Shape

With `@State` graph attachment refused and persistent root replacement proved,
design an honest **immediate-mode** tree rather than faking a `@State`
analogue:

```go
v := swiftui.VStack(
    swiftui.Text("hello").Bold(),
    swiftui.Text(name).Opacity(0.5),
)
```

Conditionals are Go conditionals (T7 makes this exact, not an approximation).
Lists are Go slices, if T9 lands. This is a *better* Go API than a faithful
port of `@ViewBuilder` would be, because SwiftUI's builder ergonomics exist to
work around Swift's lack of ordinary control flow in expression position — a
problem Go does not have.

### Constraints on the design

- Every view value owns exactly one Swift-side allocation, released
  deterministically. `ManagedValue` semantics, not finalizers.
- Main-thread discipline is not optional and must be enforced by the API, not
  documented in a comment (E0).
- Do not expose event registration until a callback identity/routing primitive
  has a separate ownership and wrong-target mutation witness. The eventual
  addition must be additive to this immediate-mode API.
- The 37 non-exported APIs are permanent refusals. They should be absent from
  the API, not present and returning errors.
- Nothing generated from a census taken over a dirty tree — see
  `internal/swiftuiprobe/testdata/census/README.md`.

---

## T12 — Drop cgo (optional, last)

Port the naked-asm thunks from cgo comments to Go assembly (`.s` files with
`//go:linkname` or plain `TEXT` symbols). Purely mechanical once T10 fixes the
thunk's shape, and pointless before then.

Oracle: identical probe results with `CGO_ENABLED=0`.

---

## Reporting protocol

Unchanged from `docs/NEXT-swiftui.md`:

- Every task lands only with a mutation that goes RED. Verify the mutation is
  on disk before believing a survivor.
- Any test that treats a render as evidence that it distinguishes N instances
  must first prove the bridge oracle distinguishes those N instances. Size the
  canvas for that quantity; retain 32x32 for one-Text modifier probes, whose
  recorded byte signatures depend on it.
- Report negatives with the same energy as positives. T8's refusal is one of
  the more valuable results this project has produced.
- Do not restate a percentage until the mechanism behind it is settled.
- Never `git checkout --` to revert; copy to `~/tmp/claude-tmp/` and restore.
- Scratch files go in `~/tmp/claude-tmp/`, never `/tmp`.
- Any census runs against committed bridge sources, never the working tree.
  Our own oracle wrappers are `@_cdecl` and inflate the count.
