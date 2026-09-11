# G2h close order: destruction is exempt from the generation check

## The defect

The generator emitted `Handle.Close` as `lib.gen = 0`, and a value's `Close` as

    if err := v.check(nil); err != nil { return nil }
    v.lib.runtime.Release(v.object)   // class receiver
    err := v.value.Destroy()          // resilient value

`v.check(nil)` refuses a value whose handle generation is zero, so

    v, _ := h.NewT(...); _ = h.Close(); _ = v.Close()

returned nil and neither released nor destroyed anything. Wrong close order was
a silent leak. The emitted doc comment claimed such a value "has nothing left to
end", which was exactly wrong: it still owned a live Swift object.
`TestValueOutlivesItsHandle` never closes the value, so no gate saw this
[READ: swiftgen/swiftgen.go at b36f200].

## The contract chosen

Option 1 of the two on the table: **destruction is exempt from the
call-generation check.** A value's `Close` now guards only on whether it still
holds anything:

    if v == nil || v.lib == nil || v.object == 0 { return nil }   // or v.value == nil

Ordinary calls are unchanged and still report `swiftcall.ErrClosed`. The
exemption is safe because `swiftcall` deliberately keeps the image mapped for
the life of the process, so the release/destroy entry point is still callable
after `Handle.Close`.

Option 2 (`Handle.Close` reports `ErrLiveValues` until every owned value is
closed) was not taken: it needs handle-side live-value accounting, it makes
`Handle.Close` fallible in a way `defer h.Close()` handles badly, and it turns
a legal-looking order into an error rather than making it work.

## Gates

`swiftgen/testdata/g2hcloseorder/zz_closeorder_test.go` is copied into every
generated fixture package by `generate` (swiftgen/swiftgen_darwin_test.go), so
it runs inside the generated package's own `go test` and therefore in front of
the mutation teeth. It is not emitted by the generator: the counters it reads
are the fixture's own Swift statics, which swiftgen cannot know for an
arbitrary module.

Two trackers, both:

- class — `AccClass.deinit` increments a count read through
  `swiftaccxClassDeinitCount`; the object dies when its last reference is
  released.
- resilient value — `NonTrivialValue` holds a `DestroyTracker` whose `deinit`
  increments the count read through `getDestroyCount`; it runs when the value's
  destroy witness does.

Cases (each subtest runs for both trackers):

- `TestG2hCloseOrderValueThenHandle` — the ordinary order, +1.
- `TestG2hCloseOrderHandleThenValue` — the new one: handle first, value second,
  still +1.
- `TestG2hCloseOrderDoubleClose` — two `Close` calls destroy exactly once.
- `TestG2hCloseOrderTwoHandles` — closing one handle and its value destroys one;
  the other handle's value is untouched until it is closed.
- `TestG2hCloseOrderCallsStayClosed` — the exemption covers destruction only:
  a call on a value whose handle is closed, and on a closed value, is still
  `swiftcall.ErrClosed`.

Every case runs `g2hCycle` — a whole open/allocate/close-value/close-handle
cycle on its own handle, itself asserted to move the tracker by exactly one —
between the value under test and the close that measures it. This is the C2a
window lesson: a rule that only holds for the newest value, or for a slot
nothing has reused, passes without an intervening operation of the same class.

The gate file's name sorts after the generated differential's. `getDestroyCount`
is itself a binding the differential compares against a value recorded at
generation time, so destroying anything before that comparison changes the
answer. A rename that reorders the file fails the differential loudly rather
than silently [PROVED: observed exactly this failure — `getDestroyCount/0: Go =
9, Swift = 0` — when the file sorted first].

## Teeth

Two cases added to `TestG2hHandleMutationTeeth`
(swiftgen/handle_teeth_darwin_test.go), both restoring the early-return guard this
change removed, and both recorded in `mutationManifest`:

- "class Close refused after its handle closed"
- "resilient value Close refused after its handle closed"

Null control first: `runGateTeeth` requires the unmutated generated package to
pass and requires `--- PASS: <gate>` for every named gate before any mutation is
read as evidence [PROVED].

RULE 3 evidence — a named tracker imbalance, not a crash and not a generic
failure. With the class guard restored:

    zz_closeorder_test.go:138: class tracker: closing the handle first left 0 destroyed, want 1 (10 -> 10)
    --- FAIL: TestG2hCloseOrderHandleThenValue/class

With the resilient-value guard restored:

    zz_closeorder_test.go:138: resilient value tracker: closing the handle first left 0 destroyed, want 1 (9 -> 9)
    --- FAIL: TestG2hCloseOrderHandleThenValue/resilient_value

Discrimination: each mutation reddens only its own tracker's subtest, and
`TestG2hCloseOrderValueThenHandle` stays green under both — that order worked
with the defect, which is why the defect survived [PROVED].

Runs (all on this machine, 2026-08-16):

- `gofmt -l swiftgen | wc -l` → `0`.
- `go test -count=1 -v -timeout 20m ./swiftgen/` → `ok`, `--- SKIP` count `0`.
- `go test -count=1 -tags swiftgenmutation -timeout 60m -v -run
  TestG2hHandleMutationTeeth ./swiftgen/` → all eight cases PASS.
- `go test -count=1 -v -run TestMutationManifest ./swiftgen/` → PASS.

## Not gated

The idempotence of the exemption has a gate (`TestG2hCloseOrderDoubleClose`) but
no tooth. A mutation that drops `v.object = 0` from the class `Close` faults
(`SIGSEGV`) in an earlier test in the generated package, before the double-close
gate runs, so the harness correctly refuses to credit it: the failure would be
attributed to a gate that never ran [PROVED: `TestG2hCloseOrderDoubleClose never
ran under this mutation`]. The case was removed rather than credited.

## Changed expectations

No checked-in expectation was deleted; these changed value:

- `swiftgen/swiftgen.go`, emitted doc comment on a receiver's `Close`: "A value
  the handle rule already refuses ... has nothing left to end, so Close reports
  nothing" → the destruction-exemption wording. The old sentence described the
  defect as if it were the design.
- `swiftgen/swiftgen.go`, emitted `Close` body: `if err := v.check(nil); err !=
  nil { return nil }` → `if v == nil || v.lib == nil || v.<storage> == <empty>
  { return nil }`.
- `docs/specs/g2h-handle-2026-08-15.md`: the sentence "A value whose handle is
  closed is refused rather than destroyed, and `Close` on such a value reports
  nothing" now states the exemption; the rule table gained a row; the teeth
  count "six mutations" became "eight mutations", and the list of restored
  shapes gained the two `Close` guards.
- `swiftgen/mutationmanifest_test.go`, `mutationManifest`: two entries added
  under `TestG2hHandleMutationTeeth`.
- `swiftgen/swiftgen_darwin_test.go`, `generate`: every generated package
  directory now also receives `zz_closeorder_test.go`.

## Not measured

Nothing here was measured about the frozen SwiftUI SDK at ../swiftui; this slice
did not read it and makes no claim about it. No claim is made about generated
packages outside the fixture: no committed generated code in this repository
contains a receiver `Close` [PROVED: `grep -rln "Close ends this value's life"
--include=*.go .` names only swiftgen/swiftgen.go].
