# S3 coverage ledger — M0 state value classes vs Binding paths (2026-08-25)

Author: path-a (7A91760B). Base: e75b4be (verified at shared HEAD before
derivation). Deliverable one of the S3 slice per analyzer directive:
measure what exists before building any control. All citations re-derived
by grep/read at this commit; nothing copied from prior reports.

## Denominator: M0 root state value classes

Enumerated from internal/census/testdata/swiftui-census-manifest.json,
root state.go rows, group controls-state (walked programmatically):
BoolState, IntState, StringState, FloatState, ColorState, DateState,
TextSelectionState — seven classes. Excluded with reasons:
CanvasState (canvas.go, drawing group, C1 — not a controls-state class),
charts/state.go rows NumberState/OptionalNumberState/DateRangeState/
NumberRangeState/OptionalDateRangeState/DateState/OptionalDateState
(overlay-charts group, milestone T1 — outside M0 root scope).

## Per-class status

| class | binding path | oracle | notes |
| --- | --- | --- | --- |
| IntState | EXISTS: `App.Binding(int64)` binding_darwin_arm64.go:161; Value/Set/Close :292/:314/:379 | COVERED for programmatic lifecycle: TestBindingOracle/TestBindingMutation swiftui_darwin_arm64_test.go:1160-1161, pinned operations.json; child covers accessor symbols, initial readback, Set+readback, cross-talk, Close refusal (:1163-1207) | NO physical-user-edit coverage: no control consumes *Binding, so no Swift-initiated set is ever driven through a UI |
| BoolState | EXISTS: `App.BoolBinding(bool)` :225; Value/Set/Close :335/:355/:392 | COVERED incl. control interaction: TestBoolBindingOracle/Mutation :1233/:1237 plus Toggle consumption toggle_darwin_arm64.go:18 with TestToggleOracle/Mutation toggle_darwin_arm64_test.go:89-90 | Only class with a consuming control AND an interaction oracle |
| StringState | ABSENT — no StringBinding symbol anywhere in swiftui/*.go | — | TextField/TextEditor also absent: text editing (first control named in the S3 row) does not exist |
| FloatState | ABSENT | — | Slider/Stepper/Gauge absent |
| ColorState | ABSENT | — | ColorPicker absent |
| DateState | ABSENT | — | DatePicker absent |
| TextSelectionState | ABSENT | — | No selection readback/write API |

## Control-surface inventory vs the S3 row

S3 requires text editing, toggle, picker, slider, stepper, focus, and
validation callbacks. Present today: toggle ONLY. Absent: text editing,
picker, slider, stepper, focus (@FocusState equivalent), validation
callbacks. Also absent: the generation counter the S3 mutation gate
("mutate without generation change") presumes — bindingCellNew
(binding_darwin_arm64.go:121) allocates a bare int64 cell with no
generation field, so that mutation currently has no subject.

## Second-ledger cross-reference

direct_resolution.json pins swiftui/binding_darwin_arm64.go DIRECT
(+4 rt.* sites, sweep v2 receiver-agnostic fix), operation
"Binding (joins also cover BoolBinding)". That pin licenses the two
existing paths' mechanics, not their breadth: the DIRECT class means
raw-runtime construction, and neither the sweep nor the pin enumerates
which value CLASSES the pattern serves.

## Honest summary (analyzer's prediction confirmed, direction inverted)

The analyzer predicted a class covered less than its ledger presence
suggests. Measured result is stronger: 5 of 7 classes have NOTHING;
IntState is programmatic-lifecycle-covered but has never been driven by
a user-shaped edit because no control can; only BoolState approaches the
S3 gate shape (set/edit/callback/close via Toggle). The binding file's
presence in the second ledger describes machinery generality, not
class coverage.

## First absent control selected (deliverable two, next slice)

StringBinding + TextField — text editing heads the S3 row's control list,
serves the largest absent class, and exercises the same get/set closure
machinery as Binding (reuse, not new ABI). Preregistration to follow under
the standard discipline (sha256-before-code, null PASS, dual-direction
scratch RED, ancestor-verified landing).

---

## AMENDMENT (2026-08-25, path-a): generation-counter mutation gate REFUSED at this commit

Analyzer directive, accepted: the S3 row's mutation tooth "mutate without
generation change" presumes a mechanism that does not exist (bindingCellNew
allocates a bare int64 cell; no generation field anywhere). The gate text is
REFUSED as written, dated this commit: the tooth has no subject at HEAD
e75b4be-lineage. A generation counter will be built only if StringBinding
needs one for CORRECTNESS — never to make a listed mutation runnable. If
implementation shows it unnecessary, the roadmap S3 row carries a banner
saying so.

PROVENANCE NOTE: this amendment first existed as orphaned commit 843bbaa
(object preserved in the shared store per analyzer verification) after two
reachability failures in one day — re-landed fresh at analyzer insistence;
see TASKS.md incident log. Content identical; hash differs by parentage.
