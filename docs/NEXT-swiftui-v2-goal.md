# swiftui/v2 — the goal, in dependency order

> **Historical sequencing document.** Use
> [`docs/specs/generic-interop-roadmap-2026-08-14.md`](specs/generic-interop-roadmap-2026-08-14.md) for current status and
> ordering.

Written 2026-08-08, after Gates 1–4 of the API contract closed. Supersedes the
gate list in `docs/specs/swiftui-v2-api-2026-08-08.md` for *sequencing only*;
that document remains the API contract and its ownership, main-thread, and
artifact rules are unchanged.

Read `docs/NEXT-swiftui.md` §0 for the measured state and
`docs/NEXT-swiftui-v2.md` for the zero-artifact constraint before starting.

---

## The goal, as one paragraph

Deliver SwiftUI v2 from Go as a stock-macOS, zero-own-artifact library whose
semantic boundaries are measured rather than assumed. Preserve the existing v2
surface and its oracle fixture. Do not weaken any accepted mutation, artifact
audit, ownership rule, or main-thread invariant. Every gate ends in PROVED,
REFUSED, or UNVERIFIED with checked-in evidence; a clean negative is a result,
not a failure.

**Do not credit structural reachability as public API coverage.** 214 of 299 is
a bound on what the ABI permits. The supported set is what
`swiftui.Supported` lists; at the time this plan was written, that was five
operations.

---

## Why this order

The previous gate list ran composition → interaction → state → hosting →
breadth. That is backwards in two ways.

**Interaction depends on hosting.** A stock-AppKit input oracle and live
callback dispatch need a run loop and a real window. T10's proof was offscreen:
direct action invocation plus an accessibility walk from
`AXUIElementCreateApplication(getpid())`. Routing proved with real clicks cannot
precede visible hosting; scheduled the other way it silently redefines itself
back to the offscreen result.

**Two cheap questions are upstream of everything.** Whether `AnyView` erasure
survives root replacement with identity intact, and whether `Binding`'s
initializer is exported and non-reabstracted, together decide whether the rest
of the roadmap is worth executing. Neither needs new ABI work. Both are
answerable in an afternoon. They go first.

---

## Gate 1 — Identity across rebuilds

**Question.** Does a view tree built entirely from `AnyView` retain SwiftUI's
structural identity when a persistent `NSHostingView`'s `rootView` is replaced?

**Why first.** The erase-first strategy is what made 214 wrappers reachable.
`AnyView` is also the standard way to *defeat* SwiftUI's diffing. If identity
does not survive, every per-view state — cursor position, selection, scroll
offset, focus, in-flight animation — resets on every update, and no amount of
`Binding` work produces a usable text field. This is a hypothesis, not a
finding. It has never been tested. Test it before building on top of it.

**Oracle.** Replace the root with a structurally identical tree and distinguish
"SwiftUI treated this as an update" from "SwiftUI rebuilt from scratch." A
transition or implicit animation that fires only on identity change is one
discriminator; observable per-view internal state is another. Whichever is
chosen must first be shown to *differ* between a genuine update and a genuine
fresh construction — an instrument that cannot tell those apart proves nothing.

**Mutation.** Force an identity break (swap in a different concrete type at the
same position) and require RED at its own assertion.

**Kill criteria.** If no discriminator can be built offscreen, say so and defer
to Gate 2 rather than guessing; a visible host may permit an observation an
offscreen one does not.

**Deliverable.** PROVED, REFUSED, or UNVERIFIED, plus an explicit statement of
what the answer means for Gates 3 and 5. If identity does not survive erasure,
report whether a non-erased path exists for the leaves that need it.

---

## Gate 2 — `Binding` reconnaissance

**Question.** Is `Binding.init(get:set:)` exported, and is its `set` closure a
plain thick closure like the `Button` action T10 proved, or does it need the
compiler-generated reabstraction thunk that refused `ForEach`?

**Why now.** `Binding` is a struct holding two closures. It is *not* `@State`
graph attachment, and it should not be lumped with it. It is the T10 problem a
third time. Without `Binding` there is no `TextField`, `Toggle`, `Slider`, or
`Picker` — no input at all, only display and buttons. That, not `@State`, is
what stands between this library and real users.

**Method.** Two queries, no new code. TBD membership via the existing census
oracle, run against committed bridge sources per
`internal/swiftuiprobe/testdata/census/README.md`. Then the SIL signature of
the initializer.

**Deliverable.** A written verdict with the exact mangled symbol and its
signature. If `set` is reabstracted, that is the third independent appearance of
the same wall, and the report must say so plainly — it would mean reabstraction,
not export visibility, is the true boundary of this project, which is a more
valuable finding than a working text field.

---

## Gate 3 — Visible hosting

**Partly answered by T13 (`839e9df`), independently verified.** See
`docs/specs/swiftui-t13-visible-window-2026-08-08.md`.

What T13 settled: a bare `go build` binary *does* present an on-screen
`NSWindow`. The window is found in `CGWindowListCopyWindowInfo` under
`kCGWindowListOptionOnScreenOnly`, matched on pid, window number, and the
onscreen flag — a compositor witness, not `isVisible` self-reporting. No
`Info.plist` was needed: `setActivationPolicy` + `finishLaunching` +
`makeKeyAndOrderFront` + `activateIgnoringOtherApps` and a 0.3s run-loop pump
sufficed. A direct `Button` in that window then fires its Go callback after a
forced GC. The kill criteria below were written expecting the activation dance
to be the hard part. It was not.

**What T13 did not settle, and is now the actual Gate 3 question.** T13
delivers events with `[window sendEvent:]` on a synthesized `NSEvent`. That
performs real hit-testing and responder-chain dispatch — strictly stronger than
`accessibilityPerformPress` — but the event never leaves the process, so it is
not yet evidence that a *user's* click works.

Measured on 2026-08-08, three delivery paths through T10's harness:

| path | result |
|---|---|
| `nsevent` (`[window sendEvent:]`) | sentinel written |
| `appaccessibility` (`AXUIElementPerformAction`) | sentinel written |
| `cgevent` (`CGEventPostToPid`) | post returns; sentinel stays 0 |

`CGEventPostToPid` is the only one of the three that routes through the window
server, and it is the only one that does not reach the Button. T16 confirms
this across three configurations — regular activation, a generated `.app`
bundle, and posts scheduled inside `NSApplication.run` — with the public
non-prompting preflight reporting both accessibility and input-monitoring
access granted. UNVERIFIED for genuine physical input, not REFUSED.

**A correction worth recording, because it cost three false observations.**
This row first read "hangs, killed at 60s, twice." That was wrong.
`CGEventPostToPid` returns normally. The hang was `onMain`
(`internal/swiftuiprobe/main_test.go:32`): it runs the test body on the *main*
goroutine inside `TestMain`'s pump loop, so a `t.Fatalf` there calls
`runtime.Goexit` on the pump itself. The pump dies, no further main-thread work
is serviced, and the process hangs instead of reporting. Only `cgevent` hung
because only `cgevent` failed. Proof: the same call with the mutation env var
set — which takes an `os.Exit` path instead of `t.Fatalf` — completes in 0.87s.

Two consequences. First, **any `t.Fatalf` inside `onMain` turns a real failure
into a timeout**, across T10, T13, T14 and T16; a regression will present as
flake rather than breakage. Fix `onMain` to hand the failure back to the test
goroutine, and witness the fix with a deliberately failing case that goes RED
in under a second. Second, **no positive control may be written as `t.Fatalf`
inside `onMain`** — it would hang rather than fail, which is the bug itself.
Use the `os.Exit`-with-marker pattern the mutation paths already use.

**Remaining question.** Can a bare binary run `NSApplication`, hold a window
across a real event loop, and receive genuine user input, using only what ships
with macOS?

**Two costs the previous goal did not name.**

1. **Ownership conflict.** `Run(f)` owns every value it creates and closes them
   in reverse construction order when the callback returns. That model exists
   because the work is bounded. A visible app inverts it: `Run` must not
   return. Either add a second entry point — and document and test two
   ownership models — or change `Run`'s meaning, and revisit every oracle's
   cleanup assumption. Decide this deliberately; do not let it happen as a side
   effect.
2. **Oracle transfer is not automatic.** Every PNG differential to date uses
   `cacheDisplayInRect` on an offscreen view, which is exactly why none of it
   needed a run loop. A compositor-driven visible window may not produce the
   same bytes. If the recorded signatures shift, say so — the existing
   differentials do not silently carry over.

**Known wart.** A non-bundled binary generally needs
`NSApplicationActivationPolicyRegular` plus `activateIgnoringOtherApps` to show
a window and receive events, and sometimes an `Info.plist`. Budget for this
being either twenty minutes or two days.

**Constraint.** Offscreen `Host` keeps its current meaning. A visible host is a
separately named API that graduates on its own evidence.

**Kill criteria.** Attempts with activation policy, then with a generated
`Info.plist`, then one more approach of the implementer's choosing. Then report
REFUSED with the exact failing call. Do not exceed three approaches.

---

## Gate 4 — Callback routing

**Question.** How do N buttons get N distinct Go closures, and what frees a
context when a rebuild discards the view holding it?

**Bar for a supported event API**, unchanged from the contract and not to be
weakened:

- two independently routed `Button`s, each invoking its own Go closure;
- swapped-registration RED — routing to the wrong closure must fail;
- root-replacement retirement RED — a discarded closure must not fire;
- ownership evidence under forced `runtime.GC()` and Guard Malloc with
  `MallocScribble` and `MallocNanoZone=0`;
- a stock-AppKit input oracle with a known-good bridge control. **The control is
  mandatory.** T10 was reported REFUSED, then UNVERIFIED, before a positive
  control revealed the harness could not press *any* button, including a
  working one.

**The shippable middle.** The hard part is lifetime, not multiplicity. Contexts
may live for the lifetime of the `App` and never be freed individually, if the
docs state it. Leakage is bounded by process lifetime, the ownership story stays
trivially correct, and the retirement mutation still has meaning. Take this
rather than blocking events on the general lifetime question — but say in the
docs that it is what shipped.

**If any prerequisite fails**, events stay absent from the API and the report
states the exact boundary.

---

## Gate 5 — Composition gaps

**Only one open question remains here.** Do not re-derive the closed ones.

- **Conditionals are settled.** T7 found the `_ConditionalContent`
  discriminator inert at the erased instantiation. The answer is: branch in Go,
  pass the selected `AnyView`. Nothing to determine — generate it.
- **`ForEach` is refused on two independent grounds**: the standard initializer
  is not exported, and the exported path needs a compiler-generated
  reabstraction closure. T9's fold covers the need it served. Cite T8 and move
  on. Re-probing a bounded refusal is the least valuable work available.
- **Open: dynamic child identity across rebuilds.** Whether the folded
  `TupleView` tree lets SwiftUI track children as stable across an update. This
  is a Gate 1 question in disguise; sequence it after Gate 1 answers.

---

## Gate 6 — Modifiers, bounded

**First batch only: the ~12 semantic modifiers with existing E-series
evidence.** They are proved and merely unplumbed. This is the cheapest breadth
available and it is what makes a demo look like an API rather than two
constructors.

**Then stop and report before touching the tail.** The 214 roadmap has no
natural stopping point, and a gate without a bound is how a goal stalls.

**Per-row evidence bar**, all five required:

1. exported-symbol evidence from the pristine census;
2. availability and SDK-range evidence — *new, and a real gap*: everything
   proved so far is proved on one machine at one OS version;
3. a direct/bridge differential;
4. a non-vacuous semantic control that the bridge is first shown to
   distinguish;
5. its own RED mutation, asserting its own failure message.

Unsupported rows are absent. Never stubs, never error-returning placeholders.

**Deliverable.** A generated coverage report that separates supported API from
the 214/299 reachability roadmap, and never conflates them.

---

## Gate 7 — Portability and artifact closure

- Audit consumer builds across supported macOS and Swift-runtime ranges.
- Keep the external-consumer source, build, link, and loader audits, with an
  independently witnessed mutation for **every** stage.
- Decide whether cgo can be removed without replacing it with an artifact of our
  own. Note that the spec calls this "purely mechanical"; Go assembly has no
  direct equivalent of a naked function, so frame sizes and `NOSPLIT` are hand-
  managed. Treat it as a probe with a kill criterion, not a chore.

**Carried forward, still open:** `TestConsumerArtifactMutation` asserts
`marker + ": " + stage + ":"`, where the stage label comes from the environment
variable the test itself set. The error is printed but never asserted. A
regression that made one stage fail at another stage's check would still pass.
Assert that the error names its own stage.

---

## Done

- Every gate has a PROVED, REFUSED, or UNVERIFIED verdict backed by checked-in
  evidence.
- Docs and API match those verdicts exactly. Refusals are explicit in the docs
  and absent from the API.
- All mutations, generator checks, `go vet ./swiftui`, tagged oracle tests, and
  external-consumer artifact audits pass.

Done does **not** require every reachable operation to be generated. Gate 6 is
bounded on purpose.

Do not claim broad SwiftUI support, visible hosting, state graphs, or callback
routing before the specific gate proving it has closed.

---

## Standing protocol

Unchanged. Restated because it is what has caught every error in this arc.

- Every task lands only with a mutation that goes RED **at its own assertion**.
  Verify the mutation is on disk before believing a survivor. Twice now a
  mutation has fired at an earlier check than intended and looked like proof.
- Any test treating a render as evidence that it distinguishes N instances must
  first prove the bridge oracle distinguishes those N instances. Size the canvas
  for that quantity; keep 32x32 only for one-`Text` modifier probes, whose
  recorded signatures depend on it.
- **Never believe a negative without checking the instrument.** Three refusals
  in this project dissolved once a positive control proved the instrument could
  produce a success.
- Report negatives with the same energy as positives. T8's refusal is one of the
  more valuable results here.
- Do not restate a percentage until the mechanism behind it is settled.
- Never `git checkout --` to revert; copy to `~/tmp/claude-tmp/` and restore.
- Scratch files go in `~/tmp/claude-tmp/`, never `/tmp`.
- Census runs against committed bridge sources, never the working tree; our own
  oracle wrappers are `@_cdecl` and inflate the count.
- Report at the end of each gate and wait for independent verification before
  opening the next.
