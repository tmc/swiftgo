# Q2 experiment — Go-owned state without compiler `@Observable` metadata

The measurement `docs/specs/q2-observable-state-2026-08-21.md` preregistered
and could not run. Executed 2026-08-21 on branch `main-pi-session`, HEAD
`70bc4df`, after `docs/specs/render-harness-requalification-2026-08-21.md`
made the instrument sighted.

**Note for the operator**: `.git/info/exclude:10` excludes `docs/specs`, so
this record — like the two before it — does NOT appear in `git status` and is
invisible to every routine check.

## Verdict

**PARTIAL — measured NO on the routes tested.** [PROVED]

A SwiftUI `TextEditor` bound to a `Binding<String>` over Go-owned memory does
**not** re-render when Go changes that memory, neither on its own nor after
every public AppKit invalidation route, even though SwiftUI's own
`Binding.wrappedValue` accessor returns the new value at that moment.

This is the first half of Q2's stop condition
(`docs/specs/generic-interop-roadmap-2026-08-14.md:266`): "SwiftUI does not
observe updates without compiler-generated observation artifacts". The second
half — "and no public `Binding`/registrar route works" — is **not** fully
tested: a public `ObservationRegistrar` route was not attempted. The stop
condition therefore does not fire on this evidence alone. The exact boundary is
named below.

## Host

macOS 26.6.1 (25G76), arm64, go1.26.3, Xcode 26.6 (17F113), Swift 6.3.3, macOS
SDK 26.5. Identical to the two preceding records.

## What was built

`Binding<String>` over one Go-owned 16-byte cell, through SwiftUI's public
`Binding.init(get:set:)`, with the get/set closures as **assembly
trampolines** — `internal/swiftuiprobe/t38_q2_binding_darwin_arm64.s`.

This is where T22 goes wrong and why its crash is a probe defect rather than a
platform fact. A Swift closure receives its context in **x20** and returns an
indirect value through **x8**; `purego.NewCallback` gives a Go function only x0
and x1, so T22's callbacks read neither. The trampolines here copy the shape
production already uses (`swiftui/swiftui_trampolines_darwin_arm64.s`) and
never enter Go at all. [PROVED — the binding built and round-tripped]

The cell holds a Swift String in its **inline** form only (at most 15 bytes),
which owns nothing, so moving both of its words needs no retain or release.
`t38StoreCell` refuses anything longer rather than silently mishandling ARC.
[READ: `swiftstring/swiftstring.go:63-72`]

`SwiftUI.TextEditor(text:)` is the view: the cheapest public type that re-reads
a `Binding<String>` on every body evaluation, and the selection-bearing text
editor family Q2 names.

## Two ABI facts found while building this

Both cost a segfault each and are worth recording.

1. **`Binding<String>` is 32 bytes — four words — so it is loadable and travels
   DIRECTLY in x0-x3**, not as a pointer. `TextEditor` is 176 bytes and comes
   back indirectly through x8. Passing the binding's address instead of its
   words builds a `TextEditor` over garbage that survives construction and
   faults later inside AppKit at `-setContentView:`.
   [PROVED: `TestT38BindingLayout` reports both layouts]

2. **`Binding` and `View` now live in SwiftUICore**, a separate framework the
   corpus's `openSwiftUI` does not load. Their SwiftUI-mangled aliases still
   resolve — `$s7SwiftUI7BindingVMn` hits, `$s11SwiftUICore7BindingVMn` misses
   — so `@_originallyDefinedIn` keeps the old spelling authoritative.
   `TextEditor.init(text:)`'s real symbol uses substitution compression:
   `$s7SwiftUI10TextEditorV4textAcA7BindingVySSG_tcfC` (`AcA`, not `ACAA`).
   [PROVED: `TestT38SymbolProbe`; symbol read from `dyld_info -exports`]

## The experiment

`internal/swiftuiprobe/t38_q2_observe_darwin_test.go`, `TestQ2ObservableState`.
The tree is hosted ONCE and never rebuilt.

```text
Q2 ink: M1 initial=346, M2 stored-no-invalidation=346, M3 invalidated=346
Q2 cell after the store: "wwwwwwwwwwwww"
Q2 control: Binding.wrappedValue reads "wwwwwwwwwwwww" through SwiftUI's own accessor
```

- **M1** — the hosted `TextEditor` over `"q2-before"`: 346 ink px.
- **M2** — Go writes `"wwwwwwwwwwwww"` into the cell. No invalidation of any
  kind. Render: **346**, unchanged. [PROVED]
- **M3** — `setNeedsDisplay:`, `setNeedsLayout:`, `layoutSubtreeIfNeeded`,
  `displayIfNeeded`, and a 0.3s run-loop turn on the hosting view. No root
  replacement. Render: **346**, unchanged. [PROVED]
- **M4** — control: `Binding.wrappedValue` read back through SwiftUI's own
  exported accessor returns `"wwwwwwwwwwwww"`. [PROVED]

M4 is what makes M2 and M3 mean anything. Without it, "the render did not
change" is equally explained by SwiftUI not observing and by the binding never
returning the new value — opposite answers to Q2. The store *is* visible to
SwiftUI; the persistent tree simply never re-evaluated.

## The control that had to exist before the negative could be reported

Three equal ink counts are also what a working observation edge would produce
if a `TextEditor`'s pixels did not depend on its bound string at all. That
possibility is closed by `TestQ2TextEditorRendersItsBinding`, which hosts two
independent `TextEditor`s over the SAME cell holding DIFFERENT values:

```text
Q2 view control: TextEditor over "" ink=0, over "wwwwwwwwwwwww" ink=679
```

[PROVED] The rendered pixels track the bound string. So M1-M3 holding at 346 —
the ink of `"q2-before"` — is the persistent tree still displaying the OLD
value while the binding returns the new one.

## What this does not establish

Named explicitly, because the verdict is PARTIAL and these are the ways it
could be wrong:

- **A public registrar route was not tried.** Q2's stop condition requires that
  no public `Binding`/registrar route works. `ObservationRegistrar`'s exported
  `willSet`/`didSet` are reachable — T31 calls them directly — but doing so
  needs an `Observable` conformance and a key path, which are the
  compiler-emitted artifacts Q2 is asking to avoid. Whether a *public*
  registrar route exists that does not require them is untested. [INFERRED]
- **`TextEditor` is a control with its own internal storage.** It wraps an
  `NSTextView`. An alternative explanation for M2/M3 is that SwiftUI *did*
  re-evaluate the body but the control kept its own cached text. This
  experiment cannot separate "SwiftUI did not observe" from "this control did
  not adopt the re-read value". Separating them needs a non-control view that
  reads a `Binding`, and no public SwiftUI view of that shape was identified.
  This is the single biggest caveat on the verdict. [INFERRED]
- **Root replacement was not measured here.** It is known to work
  (`TestStateHostRender`), and it is not observation. An S3 built on
  immediate-mode re-hosting remains available and is untouched by this result.
  [READ: `internal/swiftuiprobe/state_host_render_darwin_test.go:21-22`]
- **One host, one SDK, DEV only.**

## Candidate next experiments

Not claims that any of these work.

1. Find or refute a **non-control public view driven by a `Binding`**, to
   separate SwiftUI's re-evaluation from `TextEditor`'s internal state. Until
   that is done the verdict stays PARTIAL rather than a clean NO. UNEVIDENCED.
2. The §9 amendment's **runtime-emitted observation conformances** — build an
   `Observable` conformance and key path at runtime rather than taking them
   from a compiled fixture. T33/T34 make this plausible; nothing here says it
   works. UNEVIDENCED.
3. **Repair T22** with the trampoline shape this record establishes. Its
   `purego.NewCallback` closures cannot see x8 or x20 and that is the whole
   crash. Independent of Q2 and cheap now. [INFERRED]

## Files

New: `t38_q2_binding_darwin_arm64.s`, `t38_q2_binding_darwin_arm64.go`,
`t38_q2_observe_darwin_test.go`, `t38_symbols_darwin_test.go` (symbol/layout
diagnostics kept as living documentation of the two ABI facts above).

`t38HostWindow` deliberately does not reuse `t10HostWindow`: that helper reads
`-[NSView bounds]` through `probeMsgSend` and feeds it to `-setFrame:`, and an
NSRect is both returned and passed in v0-v3. With a `Text` root the resulting
garbage frame is survivable; with a `TextEditor` it segfaults. Measured — a
`Text` root through `t38HostWindow` hosts fine
(`TestT38HostDiscriminator`). This is the same still-live register-file defect
enumerated in the harness record.

No `swiftui/` production file was modified. No existing `docs/specs` record was
modified. The roadmap was not edited: the stop condition did not fire.

## Reproduction

```sh
go test -count=1 -timeout 90m -tags=swiftuioracle -run '^(TestQ2|TestT38)' -v ./internal/swiftuiprobe/
```
