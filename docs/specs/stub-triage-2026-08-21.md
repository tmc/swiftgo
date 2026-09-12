# Triage: five probe helpers that return 0

What currently rests on the five stubbed observation helpers in
`internal/swiftuiprobe/appkit_press_darwin.go:43-60`. Executed 2026-08-21 on
branch `main-pi-session`, HEAD `70bc4df`. Follow-on to
`docs/specs/msgsend-register-file-2026-08-21.md`.

Nothing is ported and nothing is deleted here. This record establishes what
the port-or-delete decision would cost.

**Note for the operator**: `.git/info/exclude:10` excludes `docs/specs`. This
is the **fifth** record from this line of work invisible to `git status`.

## Headline

**`docs/specs/swiftui-t10-2026-08-07.md`'s PROVED status currently has no
witness.** Its single successful observation path is a function that returns 0
without looking at anything. [PROVED]

Two further records — `swiftui-t13-visible-window-2026-08-08.md` and
`zero-cgo-2026-08-11.md` — are also unreproducible today, but for a *different*
reason, and that distinction matters for what to do about them.

## The triage table

| Helper | Called by | What the caller claims | Record resting on it | Status |
| --- | --- | --- | --- | --- |
| `t10ApplicationAccessibilityPress` | `TestT10ButtonInteraction` under `SWIFTUI_T10_INTERACTION=appaccessibility` — which is what **both** `TestT10ButtonInteractionOracle` and `TestT10ButtonInteractionMutation` set; also `TestT10BridgeButtonInteraction` | the **positive** action witness: a direct Button's Go closure fires | `swiftui-t10-2026-08-07.md:57-61`, approach 3, the only approach that worked | **UNEVIDENCED — the record's PROVED rests entirely on this** |
| `t10AccessibilityPress` | `TestT10ButtonInteraction` (default), `TestT10BridgeButtonInteraction` (default) | view-local accessibility walk finds a button | `swiftui-t10-2026-08-07.md:47-52`, approach 1, recorded as a **negative** ("The hosted tree had no actionable button") | Stub returns the same 0 the real code measured. The recorded claim is not contradicted, but it now has no witness either. |
| `t10CGEventPress` | `TestT10ButtonInteraction` under `cgevent`; `TestT16CGEventPostDiagnosis` | a real CGEvent click activates the Button | `swiftui-t10-2026-08-07.md:53-57`, approach 2, recorded as a **negative** ("sentinel remained zero") | Same shape as above. |
| `t16CGEventAccess` | `TestT16CGEventPostDiagnosis` only | CGEvent tap access is available | **none** — no record cites any `TestT16*` name | Safe to delete. |
| `t16CGEventRunLoop` | `TestT16CGEventPostDiagnosis` only | CGEvent delivery with a run-loop turn | **none** | Safe to delete. |

Records were searched by **test name**, not helper name, as instructed:

```sh
grep -rln TestT10ButtonInteraction TestT10BridgeButtonInteraction \
  TestT10PuregoButtonInteraction TestT16CGEventPostDiagnosis \
  TestT16CGEventRunLoop TestT13VisibleButton docs/specs/
```

`TestT16CGEventPostDiagnosis` and `TestT16CGEventRunLoop` return no record at
all. [PROVED]

## The two negatives are the subtle case

`t10AccessibilityPress` and `t10CGEventPress` back approaches the T10 record
wrote down as **failures**. A stub returning 0 produces exactly the value the
real implementation measured. So those two tests still "agree" with the record
while doing nothing at all — the recorded negative cannot be distinguished from
an absent probe.

This is the same species as the tautological mutation tooth and the layer knob
that selects itself: a check that cannot fail is not evidence, and here it
cannot fail *in the direction the record already points*. If either approach
ever started working, nothing in the corpus would notice. [INFERRED]

## A different failure class: the two records that rest on real code

`t10NSEventPress` is **not** a stub. It is real, and
`docs/specs/msgsend-register-file-2026-08-21.md` repaired three register-file
defects in it. Two records depend on it:

- `swiftui-t13-visible-window-2026-08-08.md` — PROVED that an `NSEvent`
  left-down/up pair delivered to a visible window makes the direct Swift
  closure write its Go sentinel. [READ: that record, lines 5-11;
  `visible_button_darwin_test.go:45`]
- `zero-cgo-2026-08-11.md` step 3 — `TestT10PuregoButtonInteraction` drives
  "the existing T10 in-process NSEvent press machinery" and requires the Go
  counter to increment exactly once. [READ: that record, lines 75-81;
  `purego_button_interaction_darwin_test.go:33`]

Both fail today at the same point:

```text
visible_button_darwin_test.go:20: NSEvent Button sentinel = 0, want 1
```

The press is delivered and now carries correct coordinates; the action does not
fire. That is Cause B from the previous record, still OPEN. So these two
records are unreproducible for a reason that has nothing to do with stubs, and
porting the stubs would not help them. [PROVED that they fail; UNEVIDENCED as
to why]

Measured for completeness — the four T10 interaction methods today:

```text
nsevent          FAIL  Button nsevent sentinel = 0, want 1          <- real path, Cause B
appaccessibility FAIL  path found no actionable accessibility element <- stub
accessibility    FAIL  path found no actionable accessibility element <- stub
cgevent          FAIL  path found no actionable accessibility element <- stub
```

[PROVED] The three stub paths die at the stub; the one real path gets past
delivery and dies at Cause B.

## The attribution, upgraded from INFERRED to PROVED by reading the diff

The previous record tagged the `45839e3` attribution [INFERRED] from the commit
subject alone. It is now read from the diff:

```sh
git show 45839e3:internal/swiftuiprobe/t10_appkit_darwin.go
```

All five functions are literally `return 0` at that commit, replacing deleted
Objective-C bodies (the diff removes `accessibilityPerformPress`,
`kAXPressAction` and CGEvent implementations). [PROVED]

The same commit introduced the integer-only float dispatch:

```sh
git log -S 'case float64:' -- internal/swiftuiprobe/t21_appkit_darwin.go
#   45839e3 2026-08-11 swiftuiprobe: lift cgo build tags, port thunks off cgo
```

[PROVED] **One commit both emptied five observation helpers and introduced the
register-file defect.** The two defects that have occupied this whole line of
work share a single origin.

What is NOT proved: that T10 and T13 passed before that commit. Their records
are dated 08-07 and 08-08, before 08-11, and their approaches describe the
Objective-C implementations the commit deleted — but a date plus a plausible
story is not a mechanism. The falsifier is cheap to state and was not run:
check out `45839e3^`, build the bridge fixture there, and run
`TestT10ButtonInteractionOracle`. [INFERRED]

## Recommendation

- **`t16CGEventAccess`, `t16CGEventRunLoop`**: delete, with
  `TestT16CGEventPostDiagnosis*`. No record depends on them.
- **`t10ApplicationAccessibilityPress`**: this one is the owner's call, because
  deleting it deletes the only witness for a PROVED record. Either port it or
  band the T10 record as unevidenced — but the record should not keep asserting
  PROVED while its witness returns 0.
- **`t10AccessibilityPress`, `t10CGEventPress`**: port or delete together with
  the T10 record's approaches 1 and 2. They are cheap to leave only if someone
  writes down that they are inert.
- **T13 and zero-cgo**: do not touch as part of stub work. They need Cause B.

Per the standing rule that dated records are immutable and corrections are
line-count-preserving banners, no existing record was edited here. Banding
`swiftui-t10-2026-08-07.md` is an owner decision.

## Reproduction

```sh
grep -n -A2 -E '^func (accessibilityPress|applicationAccessibilityPress|cgEventPress|cgEventAccess|cgEventPressRunLoop)' internal/swiftuiprobe/accessibility_press_darwin.go internal/swiftuiprobe/cgevent_darwin.go
git show 45839e3:internal/swiftuiprobe/t10_appkit_darwin.go
go test -count=1 -timeout 90m -tags=swiftuioracle -run '^TestT13VisibleButtonOracle$' -v ./internal/swiftuiprobe/
```
