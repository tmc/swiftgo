# Render harness re-qualification

Follow-up to `docs/specs/q2-observable-state-2026-08-21.md`, which found the
probe corpus's render readback blind and recorded Q2 as unmeasurable. Executed
2026-08-21 on branch `main-pi-session`, HEAD `70bc4df`.

**Note for the operator**: `.git/info/exclude:10` excludes `docs/specs`, so
this record and the Q2 record it follows do NOT appear in `git status`. They
are invisible to every routine check. This is evidence in the open exclusion
decision (plans 009 Step 1).

## Verdict

**SIGHTED.** The harness now sees. The cause was a calling-convention defect,
not a platform, permission, or window-visibility problem. [PROVED]

`internal/swiftuiprobe/t21_appkit_darwin.go`'s `probeMsgSend` appends every
argument to a single integer register sequence and hands it to
`purego.SyscallN`, converting a `float64` to its bit pattern in an **integer**
slot. The arm64 procedure call standard passes floating-point arguments in
v0-v7 and integers in x0-x7 as two independent files. For
`-[NSView cacheDisplayInRect:toBitmapImageRep:]` that path therefore delivered
a garbage `NSRect` and placed the bitmap-rep argument four registers past where
the callee reads it. AppKit drew nothing, wrote a well-formed blank PNG, and
returned success.

Nothing about the display, the window, TCC, or macOS 26 was implicated. The
earlier hypothesis list is closed as follows: the caller-allocated rep (H2) was
*also* worth replacing but was not the cause; screen capture was never needed.

## Host

Identical to the Q2 record: macOS 26.6.1 (25G76), arm64, go1.26.3,
Xcode 26.6 (17F113), Swift 6.3.3, macOS SDK 26.5.

## The discriminator

`internal/swiftuiprobe/t37_render_diagnose_darwin_test.go`,
`TestT37RenderDiagnose`. It renders the same hosted view twice — once through
the integer-register convention, once with the `NSRect` in v0-v3 — and counts
ink rather than bytes.

```text
H1 discriminator: integer-register path ink=0, float-register path ink=398
```

[PROVED] The two calls differ in nothing but register file. One draws 398
pixels; the other draws none.

Two details of the corrected call, both necessary:

- `swiftcall`'s own `self` parameter is placed in **x20**, the Swift
  convention. `objc_msgSend` reads its receiver from x0, so the receiver must
  be passed as the first ordinary integer argument. Passing it as `self`
  segfaults with the selector name as the faulting address. [PROVED — observed
  while building this test]
- The rep now comes from `-bitmapImageRepForCachingDisplayInRect:`, so its
  size, scale factor and colour space are AppKit's choices for that view rather
  than this package's guesses. [READ:
  `internal/swiftuiprobe/t10_appkit_darwin.go`]

`TestT37RenderDiagnose` keeps its own deliberately-broken control
(`t37RenderViewIntegerABI`) rather than calling the repaired `t10RenderView`.
Without that, the test would silently degrade into comparing the fixed path
against itself once the fix landed, and would pass forever. It asserts BOTH
that the corrected path draws and that the broken one does not.

## Ink, not bytes

Every render assertion in this work counts non-background pixels
(`t37InkFromPNG`) instead of comparing PNG byte lengths. Different bytes is not
the same as sighted: two PNGs can differ for reasons unrelated to what was
drawn, and a blank render still produces a well-formed file of stable size —
which is exactly how the original defect stayed invisible. [INFERRED]

## The acceptance criterion

`TestQ2RenderReadbackControl` (from the Q2 record) is now GREEN, and it asserts
content:

```text
Q2 harness control: short ink=113 px (4614 bytes), long ink=590 px (5121 bytes)
```

Both roots drew ink, and the much wider string drew about five times more of
it. A harness responding to something other than the view would not order those
two. [PROVED]

## The dead tooth, repaired and proven to bite

`TestStateHostRenderMutation` was tautological: its marker prints from inside
`if bytes.Equal(first, second)`, and a blind harness makes that branch
unconditional, so the tooth fired whether or not root replacement did anything.

The repair adds a precondition that both branches now pass through: the render
must have drawn ink before "equal" is allowed to mean anything.
`internal/swiftuiprobe/t10_appkit_darwin.go` gained
`SWIFTUI_RENDER_INTEGER_ABI=1`, which restores the original defect on demand so
this can be demonstrated rather than argued.

Repaired harness, both green — and the oracle now reports content:

```text
    persistent host renders differ: 5327 and 5252 bytes (488 and 432 ink px)
--- PASS: TestStateHostRender (0.35s)
--- PASS: TestStateHostRenderMutation (0.88s)
```

Same two tests with `SWIFTUI_RENDER_INTEGER_ABI=1` — the anti-tautology proof.
Before this repair, the mutation PASSED in exactly this state:

```text
    state_host_render_darwin_test.go:24: render readback is blind: hosted
      renders drew ink 0 and 0 px; neither this test nor its mutation measures
      root replacement in that state
--- FAIL: TestStateHostRender (0.49s)
    state_host_render_darwin_test.go:106: root-replacement mutation failed for
      the wrong reason: ...
--- FAIL: TestStateHostRenderMutation (0.71s)
```

[PROVED] The tooth can no longer pass on a blind harness.

And it still bites for its actual purpose — root replacement suppressed on a
sighted harness:

```text
$ SWIFTUI_STATE_KEEP_ROOT=1 go test -count=1 -tags=swiftuioracle -run '^TestStateHostRender$' ./internal/swiftuiprobe/
swiftgo state root-replacement mutation active
FAIL
```

[PROVED] Movement, not independence: it goes red when the thing it guards is
disabled, and green when it is not.

## Whole-corpus A/B: what the repair bought, and what it cost

The knob makes a controlled comparison possible in one tree, with the compiled
bridge fixture present in both arms. A worktree at `70bc4df` was tried first
and rejected as a baseline: it lacks the in-tree bridge build, so every
`openBridge` test fails there for an unrelated reason. [PROVED]

```sh
go test -count=1 -timeout 90m -tags=swiftuioracle ./internal/swiftuiprobe/                                # 22 failures
SWIFTUI_RENDER_INTEGER_ABI=1 go test -count=1 -timeout 90m -tags=swiftuioracle ./internal/swiftuiprobe/   # 29 failures
```

Fail blind, pass repaired — seven tests the harness defect was holding down:

```text
TestStateHostRender                  TestT18NestedIdentityOracle
TestStateHostRenderMutation          TestT18NestedIdentityMutation
TestT14AnyViewIdentity               TestT29CompiledKeyedIdentityControl
TestT14AnyViewIdentityMutation
```

Fail repaired, pass blind: **none**. [PROVED] The repair introduced no
regression.

The 22 that still fail do so identically in both arms, so they are unrelated to
the render harness and were failing before this work: the T10, T13, T16, T17,
T21 and T23 interaction probes, and the two T22 binding tests. [PROVED]

That list is almost exactly the set of probes that drive synthetic clicks and
window geometry — the selectors enumerated below as the still-live instances of
this same register-file defect. That is a hypothesis with a strong prior, not a
result; it is the next thing to test. [INFERRED]

**That prediction was tested and is WRONG.** All four selectors were real
defects and were repaired; the 22 interaction failures did not change. See
`docs/specs/msgsend-register-file-2026-08-21.md`. The prediction is left standing
above, beside its refutation, rather than edited away — a refuted prediction kept
visible is worth more than one that was never written down. [PROVED]

## Precision of the A/B above — qualified by a later finding

The 22-vs-29 comparison above is **two single runs**.
`docs/specs/msgsend-register-file-2026-08-21.md` later found that
`TestT1TupleViewMutation` is nondeterministic (4 pass / 4 fail in 8 samples),
so counts from this suite carry a ±1 tolerance and whether other members are
flaky is not measured.

What survives: the seven tests listed as recovered were checked individually,
and "fail repaired, pass blind: none" is the claim this record actually rests
on. The exact totals should be re-derived, not inherited. [INFERRED]

## Corpus claims that were proved through the blind harness

Any image-diffing conclusion recorded while the harness was blind is
unevidenced until re-derived. The affected call sites are
`state_host_render_darwin_test.go`, `t14_identity_darwin_test.go:104`, and the
bridge `renderPNG`/`renderPNGSize` family used by `e2`, `e3` and `e6`.
[PROVED: `grep -rn 't10RenderView\|renderStateHost\|renderPNG'`]

`docs/specs/swiftui-t31-observation-registrar-2026-08-09.md` is the record most
exposed: its central claim is that "the before and after host PNGs differ"
(that record, line 22). That is a byte comparison over the readback path this
work just repaired.

Re-derived on the sighted harness, it holds:

```text
--- PASS: TestT31DirectRegistrarOracle (2.71s)
--- PASS: TestT31DirectRegistrarMutation (1.81s)
--- PASS: TestT31CompiledObservationOracle (2.53s)
--- PASS: TestT31CompiledObservationMutation (1.43s)
--- SKIP: TestT31CompiledObservationControl
--- SKIP: TestT31DirectRegistrarControl
```

[PROVED] Both oracles and both mutation teeth pass. The T31 record's
measurements stand. The two SKIPs were not investigated and are not claimed
either way here.

`t14_identity_darwin_test.go` and `t18_nested_identity_darwin_test.go` were
FAILING under the blind harness and now pass (see the A/B above), so their
conclusions are newly evidenced rather than newly doubted.

## Minor finding: the layer route is named but not implemented

`state_host_render_darwin_test.go` selects a renderer through
`SWIFTUI_STATE_RENDERER=layer`, which calls `t10RenderLayer`. That function is:

```go
func t10RenderLayer(view uintptr, path string) int {
	return t10RenderView(view, path)
}
```

[PROVED: `internal/swiftuiprobe/t10_appkit_darwin.go:151`] There is no
`CALayer`/`renderInContext:` path in this package. The knob offers a choice
between one implementation and itself, so a run with `layer` set is not a
second, independent readback and must not be cited as corroboration of the
default one. It is left as-is: implementing a real layer route is only worth
doing if a second independent readback is actually wanted, and the repaired
bitmap route now works.

## A second instance of the same defect, still live

The register-file defect is not confined to the render path. `probeMsgSend` is
still the dispatcher for these float-taking or float-returning selectors, and
each is wrong in the same way. None is repaired here, because each needs its
own control before its behavior can be trusted, and this record's scope is the
render harness. [PROVED: enumerated by grep]

| Selector | Consequence |
| --- | --- |
| `initWithContentRect:styleMask:backing:defer:` | window geometry is garbage |
| `dateWithTimeIntervalSinceNow:` | the run-loop pump duration is garbage |
| `mouseEventWithType:location:...` | synthetic click coordinates are garbage |
| `timeIntervalSinceReferenceDate` | a **double return** read out of x0 rather than v0 |

The last one is a returning-value instance rather than an argument one:
`probeMsgSend` returns x0, and the caller reinterprets those bits as a
`float64` (`t21_appkit_darwin.go`, `t21PressAt`). Doubles return in v0.

This bears directly on the corpus's interaction probes (t10/t21 button
presses). Whether those probes currently prove what they claim is an open
question this record does not answer. It should be the next one asked.

## Files changed

- `internal/swiftuiprobe/t21_appkit_darwin.go` — new `probeMsgSendABI`, which
  routes integer and floating-point arguments to their own register files
  through `swiftcall.Invoke`. `probeMsgSend` is left in place and documented as
  integer-only.
- `internal/swiftuiprobe/t10_appkit_darwin.go` — `t10RenderView` uses the
  corrected dispatcher and an AppKit-chosen rep; adds
  `SWIFTUI_RENDER_INTEGER_ABI`; removes the now-unused manual colour-space
  setup.
- `internal/swiftuiprobe/state_host_render_darwin_test.go` — ink precondition
  ahead of both branches; renders reported in ink as well as bytes.
- `internal/swiftuiprobe/t37_q2_harness_darwin_test.go` — control now asserts
  ink and ink ordering rather than byte inequality.
- `internal/swiftuiprobe/t37_render_diagnose_darwin_test.go` — new; the
  discriminator and its self-contained broken control.

No `swiftui/` production file was modified. No existing `docs/specs` record was
modified.

## Reproduction

```sh
go test -count=1 -timeout 90m -tags=swiftuioracle -run '^(TestT37RenderDiagnose|TestQ2RenderReadbackControl|TestStateHostRender|TestStateHostRenderMutation)$' -v ./internal/swiftuiprobe/
SWIFTUI_RENDER_INTEGER_ABI=1 go test -count=1 -timeout 90m -tags=swiftuioracle -run '^TestStateHostRender(Mutation)?$' ./internal/swiftuiprobe/   # must FAIL
SWIFTUI_STATE_KEEP_ROOT=1   go test -count=1 -timeout 90m -tags=swiftuioracle -run '^TestStateHostRender$'         ./internal/swiftuiprobe/   # must FAIL with the marker
```

---

## Correction appended 2026-08-23 (session AE0DCC58)

Two updates to this document's findings. Neither changes a measurement above;
both change what is now in the tree.

**The layer route is removed, not merely noted.** The "Minor finding: the layer
route is named but not implemented" section left `SWIFTUI_STATE_RENDERER=layer`
and `t10RenderLayer` in place. Leaving them was wrong: an unexercised knob that
names a second readback is worse than a missing one, because the name invites a
future run with it set to be cited as independent corroboration of the default
path, which it can never be. `t10RenderLayer` and the `switch` in
`renderStateHost` are deleted. The conclusion that there is no
`CALayer`/`renderInContext:` path in this package is unchanged.

**`SWIFTUI_RENDER_INTEGER_ABI` is now exercised by a test.** This document
recorded the anti-tautology A/B as a manual command line, and no test ran it,
so between 2026-08-21 and 2026-08-23 no render assertion in the suite was
actually shown to fail when the harness went blind. `TestRenderBlindnessIsCaught`
in `render_blindness_darwin_test.go` now runs all five `t10RenderView`
consumers under the knob in one child and requires each to fail by naming the
blindness:

    TestStateHostRender                 render readback is blind
    TestT14AnyViewIdentity              identity discriminator is blind
    TestQ2RenderReadbackControl         Q2 render readback is blind
    TestQ2ObservableState               the hosted TextEditor drew no ink
    TestQ2TextEditorRendersItsBinding   does not track its Binding on this host

Measured 2026-08-23: all five red under the knob in 4.07s, all five green
without it in 4.26s, so the test's pass and fail branches are both reachable.

**Correction to the "29 failures" figure at line 145.** That was a whole-suite
count and is not the scope of the knob. The knob only reaches `t10RenderView`,
so its true blast radius is the five tests above; the remaining failures in a
blind whole-suite run come from downstream tests consuming those results.
`TestT9TupleFold` in particular PASSES under the knob and is not tautological:
it renders through the Swift bridge's own `renderPNGSize`, an independent
readback the knob cannot reach.
