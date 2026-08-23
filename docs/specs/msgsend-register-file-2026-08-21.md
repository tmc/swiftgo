# The remaining `probeMsgSend` register-file defects

Follow-on to `docs/specs/render-harness-requalification-2026-08-21.md`, which
found and repaired the render instance of this defect and enumerated four more
without repairing them. Executed 2026-08-21 on branch `main-pi-session`,
HEAD `70bc4df`.

**Note for the operator**: `.git/info/exclude:10` excludes `docs/specs`. This
is now the **fourth** record from this line of work that does not appear in
`git status` and is invisible to every routine check.

## Verdict, in two parts

1. **All four defects are real and are now repaired**, each behind its own
   control that compares the two dispatch paths against an INDEPENDENT
   expectation. [PROVED]
2. **The strong prior is REFUTED.** Repairing them changes nothing about the 22
   failing interaction probes: 22 before, 22 after, the same 22, with no
   regressions. The register-file defect was NOT their cause. [PROVED]

Part 2 is the more important half. The previous record said the 22 failures
were "a hypothesis with a strong prior, not a result", and named these
selectors as the likely cause. That hypothesis has now been tested and is
wrong. It is recorded here as refuted rather than quietly dropped.

## Host

macOS 26.6.1 (25G76), arm64, go1.26.3, Xcode 26.6 (17F113), Swift 6.3.3,
macOS SDK 26.5.

## The four controls

`internal/swiftuiprobe/t39_msgsend_abi_darwin_test.go`. Each selector gets its
own control; none was repaired on the strength of the shared cause. Every
control checks the corrected path against an independent expectation first, so
that "the two paths disagree" cannot be mistaken for "the corrected path is
right", and then asserts the legacy path actually differs — otherwise the
control would prove nothing.

| Control | Corrected path | `probeMsgSend` |
| --- | --- | --- |
| `TestT39DoubleReturn` — `timeIntervalSinceReferenceDate` | `809060159.5`, matching Go's clock | x0 reinterpreted as a double reads **`0`** |
| `TestT39DoubleArgument` — `dateWithTimeIntervalSinceNow:(60)` | `+60.000s` | **`+0.000s`** |
| `TestT39RectArgument` — `initWithContentRect:(320x160)` | window frame `320x192` | **`100x100`** |
| `TestT39PointArgument` — `mouseEventWithType:location:(40,25)` | event reports `(40.0, 25.0)` | **`(4.15e-314, 4.27e-314)`** |

[PROVED, all four]

Two consequences worth stating on their own:

- **Every "pump the run loop" in this package was a no-op.** The interval
  reached `dateWithTimeIntervalSinceNow:` as garbage, the resulting date was
  `+0.000s` from now, and `runUntilDate:` returned immediately. Probes that
  waited 0.3s for AppKit to settle waited for nothing.
- **Synthetic click coordinates were denormals near zero**, not the requested
  point, and the event timestamp was exactly `0`.

## Finding, on its own: every run-loop pump in this package was a no-op

Stated separately from the repair, because its blast radius is larger than the
bug that caused it.

`dateWithTimeIntervalSinceNow:` takes its interval as a Double in v0. Through
`probeMsgSend` the interval arrived as an integer bit pattern, the returned
date was **`+0.000s` from now**, and `runUntilDate:` therefore returned
immediately. [PROVED: `TestT39DoubleArgument`]

Every call site that appears to wait for AppKit to settle waited for nothing:
`t10WindowForHost` (0.3s after hosting, layout and display),
`t21PressAt` (0.08s after sending a click), `t10NSEventPress` (0.2s). Any probe
in this corpus whose result depends on work AppKit does asynchronously — layout,
display, event dispatch, the first render of a hosted tree — was reading state
before that work had a turn to happen.

This silently invalidates the timing assumption under an unknown number of
recorded results. Which results is NOT determined here: it needs a
record-by-record audit of what depends on AppKit settling, and the number could
be zero if every affected probe happened to be synchronous anyway. The
mechanism is proved; the consequence for any specific record is not.
[PROVED that the pump was inert; UNEVIDENCED as to which conclusions it
affected]

The immediate evidence that it mattered at least once is
`TestT1TupleViewMutation` below: with the pump inert it fails 8 times out of 8,
and with the pump real it passes half the time.

## The repairs

Applied only after the controls above, and each carries a `[Measured: ...]`
citation to the control that justifies it.

- `t21PressAt` — Double return for the timestamp, NSPoint argument for the
  location, and the run-loop pump moved onto a new `probeRunLoop` helper.
- `t10NSEventPress` — the same three defects, same three controls.
- `t10WindowForHost` — NSRect argument for `initWithContentRect:`, and the
  `-bounds` / `-setFrame:` pair, which was wrong in BOTH directions: an NSRect
  is returned in v0-v3 and passed in v0-v3, and `probeMsgSend` got each half
  wrong independently.

Two new readers live beside `probeMsgSendABI` in `t21_appkit_darwin.go`:
`probeMsgSendDouble` (reads v0) and `probeMsgSendRect` (reads v0-v3, an NSRect
being a homogeneous floating-point aggregate). `probeMsgSend` is unchanged and
still integer-only; call sites move to the correct dispatcher one control at a
time rather than by a sweeping edit.

## The refutation

```sh
go test -count=1 -timeout 90m -tags=swiftuioracle ./internal/swiftuiprobe/
```

- Before these repairs: 22 failures.
- After: **22 failures — the identical set.** Newly passing: none. Newly
  failing: none. [PROVED, by set difference]

So the four defects were real, were measured, and were not what was breaking
the interaction corpus.

## What is actually breaking them — two causes, one confirmed

**Cause A, confirmed: five helpers are stubs that return 0.** [PROVED:
`internal/swiftuiprobe/t10_appkit_darwin.go`]

```go
func t10AccessibilityPress(window uintptr) int            { return 0 }
func t10ApplicationAccessibilityPress() int               { return 0 }
func t10CGEventPress(window uintptr) int                  { return 0 }
func t16CGEventAccess() int                               { return 0 }
func t16CGEventRunLoop(window uintptr) int                { return 0 }
```

The T10, T13 and T16 probes exercise functions that do nothing at all. The
failure reads `Button appaccessibility path found no actionable accessibility
element`, which is what a stub produces. These appear to be fallout from
`45839e3` ("swiftuiprobe: lift cgo build tags, port thunks off cgo") — the
thunks were removed and the bodies were never ported. That is a reading of the
commit subject, not a measurement of when they were emptied. [INFERRED]

**Cause B, not yet explained: delivery succeeds, routing does not.** T21 now
fails with:

```text
press-at-point control = 1, sentinel = 0, want 1
```

The press is *delivered* — `t21PressAt` returns 1, and its event now carries
the correct coordinates — but the Button's action never fires. So a correctly
constructed `NSEvent` sent through `-sendEvent:` does not reach SwiftUI's
hit-testing on this host. Why is unknown. This affects T17, T21 and T23.
[PROVED that it happens; UNEVIDENCED as to cause]

## A flaky test, and what it costs the numbers above

`TestT1TupleViewMutation` is **nondeterministic**. Sampled 8 times on the
repaired tree: 4 pass, 4 fail. [PROVED]

`SWIFTUI_RUNLOOP_NOOP=1` was added to `probeRunLoop` to attribute this rather
than argue about it — it restores the pre-repair behaviour in which the pump
returned immediately. Sampled 8 times with the pump disabled: **8 fail, 0
pass**. [PROVED]

So the repair did not cause this failure; it made a deterministically-failing
test intermittently pass. Making a no-op pump real changes timing everywhere it
is called, and this is where that shows.

**This qualifies the set comparisons in this record and in the harness record.**
They were single runs. With a flaky member, a 22-vs-23 difference between two
single runs is not necessarily a change in behaviour. The conclusions that
survive are the ones resampled:

- **The refutation SURVIVES.** It rests on the 20 interaction failures, which
  are **deterministic** — `TestT21TwoButtonsOneTreeOracle` and
  `TestT10ButtonInteractionOracle` each fail 5 times out of 5 [PROVED] — and
  not on the total count. Repairing the four register-file defects still fixed
  none of them.
- **The total "22" reads as "22 ± this one flaky test."** Any comparison in
  these records phrased as an exact count carries that tolerance.
- **Whether other corpus members are flaky is NOT MEASURED.** Until someone
  samples the suite, single-run pass/fail comparisons of it are untrustworthy
  at ±1 — including the ones in this record and in
  `docs/specs/render-harness-requalification-2026-08-21.md`. [INFERRED]

A record that states its own precision is worth more than a more precise record
that does not. The next person should re-derive any margin-width claim here
rather than inherit it.

## Candidate next experiments

Not claims that any of these work.

0. **Sample the corpus for other flaky members.** Until that is done, no
   single-run pass/fail comparison of this suite is reliable at the margin.
1. **Port the five stubs**, or delete the probes that depend on them. A probe
   whose subject is `return 0` is worse than no probe: T10/T13/T16 currently
   report on nothing. Deleting is an investigate task — one of them may be the
   only witness for a recorded fact.
2. **Cause B**: determine whether SwiftUI hit-testing requires a real event tap
   / active application rather than a synthesized `-sendEvent:`. The corpus's
   `SWIFTUI_TEST_ACTIVATE` knob and the disabled CGEvent path suggest this was
   explored before; `docs/specs` may already hold the answer, and the T16
   record is the place to look first.
None of the three is blocked on anything in this record. (0) comes first: it
decides how much any of the counts above can be leaned on.

## Files

New: `t39_msgsend_abi_darwin_test.go`. Modified: `t21_appkit_darwin.go` (two
new readers, `probeRunLoop`, `t21PressAt`), `t10_appkit_darwin.go`
(`t10WindowForHost`, `t10NSEventPress`).

No `swiftui/` production file was modified — that package is another agent's.
No existing `docs/specs` record was modified.

## Reproduction

```sh
go test -count=1 -timeout 90m -tags=swiftuioracle -run '^TestT39' -v ./internal/swiftuiprobe/
go test -count=1 -timeout 90m -tags=swiftuioracle ./internal/swiftuiprobe/
```

---

## Correction appended 2026-08-23 (session AE0DCC58)

`SWIFTUI_RUNLOOP_NOOP` is removed. This document records it as added "to
attribute this rather than argue about it", but nothing ever set it, so it was
a knob with no caller for the same reason `SWIFTUI_RENDER_INTEGER_ABI` and
`SWIFTUI_T9_RIGHT_SPINE` were.

Unlike those two it was deleted rather than wired up, and the measurement is
why. Whole tagged suite with the pump forced dead, 2026-08-23:

    PASS=136  SKIP=19  FAIL=3   (2 clean runs, identical)

    TestT13HostAsContentViewMutation  host-as-content-view mutation unexpectedly passed
    TestT13PressPointMutation         press-point mutation unexpectedly passed
    TestT16CGEventPostReaches         posted mouse move did not reach the WindowServer

### The first measurement was contaminated; this is the re-measured set

The first blind run overlapped a concurrent tagged run by another session,
which was later terminated. It produced the SAME three tests, but it could not
be relied on: a loaded host is a second candidate cause for a mutation going
undetected, and the T13 pair is what decides the branch.

Contamination was established from `~/tmp/swiftgo/probe-child-durations.jsonl`,
which every tagged run on this host appends to, so a foreign run is visible in
it. The blind window held 8 NON-NESTED overlapping child intervals -- adjacent
children overlapping by tenths of a second, impossible in one sequential suite
-- against ZERO in two known-clean runs in the same log. The three failures ran
about 10s after the last detected overlap, but a detector that only fires when
two children coincide cannot prove the foreign process had exited, so the
verdict recorded at the time was OVERLAPPED-AND-UNKNOWN rather than clean.

Re-measured in a detached worktree with the host serialised: identical result,
twice, with zero non-nested overlaps in both windows. Both sets are recorded
here rather than the second replacing the first.

    contaminated  3 failures, same three tests, attribution suspect
    re-measured   3 failures, same three tests, 2/2, windows verified clean

Two measurement artifacts were rejected along the way, both of which looked
like results: `GOWORK=off` is required in a detached worktree (without it 0
tests ran and reported FAIL=0), and the oracle bridge path is derived from the
source file's location, so a worktree at a different depth fails to build it
and reports 58 failures that are all bridge errors. A blind measurement needs a
guard on the test COUNT, not just the failure count.

Three results change and none of the two that decide it names the pump. The two T13 reports are actively
misleading rather than merely unhelpful: a dead pump makes those mutations
undetectable, so each accuses its own mutation of having stopped biting when
the harness is what moved. Wiring a test to that fallout would have asserted
misattribution.

One entry, TestT16CGEventPostReaches, was expected to stay UNRESOLVED: it has
a known intermittency against the physical cursor, so a single blind run could
not separate "the dead pump broke this" from "the cursor moved". The
re-measurement resolved it as a genuine consumer -- it failed 2/2 blind and
passes in every normal run. It is the one entry whose message is pump-shaped.
It is still a poor thing to build a test on alone, because doing so would
import that intermittency into the blindness check.

The prediction that the fallout would be diffuse -- "it changes timing
everywhere probeRunLoop is called" -- was WRONG. Eight call sites in four
files, three affected tests. Recorded because it was the stated risk that
justified measuring before building, and measuring is what refuted it.

Deletion costs no coverage. Those same three tests are what a genuine
regression of this pump would redden, so the protection was always the suite's
existing mutation and witness teeth; the knob duplicated that signal and
mislabelled it. The reasoning now lives in the comment on `probeRunLoop`.

### RULE: a measurement asserts its test count

Stated as a rule rather than a story, because it cost two cycles here and the
failure is silent.

**Every blind, mutation, or gate measurement asserts the expected TEST COUNT
before anything is read into the pass/fail split.**

`go test -run` exits 0 when its pattern matches nothing, and a build or harness
failure can yield zero tests. Both are indistinguishable from a clean run if
only failures are counted:

    $ go test -count=1 ./swiftui -run 'Test(NoSuchTest)$'
    ok  github.com/tmc/swiftgo/swiftui  0.404s [no tests to run]
    EXIT=0

Observed here in three distinct forms on 2026-08-23: a missing `GOWORK=off` in
a detached worktree (0 tests, reported `FAIL=0`); a bridge path that does not
resolve in a worktree (58 failures, all environmental, none from the thing
under measurement); and the `-run` alternation above.

Count `--- PASS` and `--- FAIL` lines and compare against the expected total.
Reject the run when the count is wrong, or when the failure count is far above
what the thing under test could plausibly cause. A measurement that cannot
distinguish "no failures" from "no tests" is not a measurement.
