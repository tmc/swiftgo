# B3's over-release direction

Date: 2026-08-19. Branch: main-pi-session. Host: DEV.

B3's row names "double-destroy a copy" as its mutation. The balance instruments
in `swiftstring`, `swiftarray` and `swifthashed` cover the balanced direction
only: an over-release kills the process before any balance can be read, so
green balance is not evidence about this direction and must not be read as
covering it. This slice measures the over-release, then gates it.

`[LIMIT]` DEV only, on every claim below. Nothing here has run on H27.

## The measurement, taken before the gate was written

`[PROVED]` Every shape faults. Five runs per shape per direction, through a
throwaway probe (`scratch/b3over`, git-ignored, not committed):

| shape | balanced: exit 0 with the marker | over-release |
|---|---|---|
| String, heap form | 5/5 | FAULTS 5/5, marker present |
| Array, `[Int]`, four elements | 5/5 | FAULTS 5/5, marker present |
| Dictionary, `[Int: Int]` | 5/5 | FAULTS 5/5, marker present |
| Set, `Set<Int>` | 5/5 | FAULTS 5/5, marker present |

Nothing is invisible and nothing merely moves a refcount, so a fault is the
instrument. Reporting this before building is what chose the instrument: had
one shape been invisible rather than faulting, that shape would have needed a
different one, and assuming the storage classes behave alike would have hidden
it.

## The fifth shape has no referent in the fixture

**CLOSED 2026-08-20.** The fixture now declares one, the shape is measured, and
it faults like the other four. See [b3f-indirect-enum-2026-08-20.md](b3f-indirect-enum-2026-08-20.md).
The finding below is kept as it was written, because it is what the closing
slice was measured against.

`[FOUND]` B3's row names five shapes. The indirect enum is not one that was
measured and found sound — it does not exist to measure.
`internal/fixture/fixture.swift` declares no `indirect enum` and no
`indirect case` across its 3218 lines, so no enum payload is ever boxed and
there is nothing to over-release. B3a's four enums (`SimpleEnum`,
`B3aResilientChoice`, `B3aPayload`, `B3aEmpty`) are all direct.

This is a FIXTURE GAP, not an evidence gap. Adding an indirect enum is its own
slice: it moves the fixture, and the fixture is the denominator of every ledger
in the tree, so it needs the denominator delta stated and both packages
regenerated.

A bare `grep` for `indirect` returns ten hits and all ten are prose about the
register/indirect RETURN cutover (`:980`, `:1000`, `:1007`, `:1738`, `:2153`,
`:2767`, `:2975`, `:2988`, `:2999`, `:3013`) — a different meaning of the same
word, and the reason this was re-derived from the exact strings rather than
accepted from the first search.

## What the fault is, and what it is not

`[PROVED]` The stack is the same on all four shapes:

    runtime.cgocall -> swiftcall.do -> swiftcall.CallIndirect -> Type.Destroy

This is OUR code reading the value witness table off freed and poisoned
storage, before any refcount is touched. It is not the Swift runtime's
over-release diagnostic. There is no error to match and no message to test, and
anyone who later goes looking for one needs that sentence.

`[PROVED]` The fault ADDRESS is poison, not a contract, and it is not asserted.
It was measured moving across sessions, across shapes, and across two runs of
the same case: `0xe7f2ab4bf5f987ee` (an earlier session), `0xfffffffffffffff0`
(String, Array and Set), and `0x7cac1f19e2bea75b` and `0xd71e77e23844af00` on
two runs of the Dictionary case alone. A measurement that varies run to run is
the cleanest possible proof that it is not a contract.

`[FOUND]` The child is not signalled. Go's runtime installs its own SIGSEGV
handler, prints the traceback and calls `exit(2)`, so the parent sees
`WaitStatus.Exited() == true` and `ExitStatus() == 2`; `Signaled()` is FALSE
and `Signal()` is not SIGSEGV. The obvious gate — assert the wait status
carries SIGSEGV — could never pass, on any of the four shapes. It is recorded
because that is the shape of gate that gets shipped and then quietly weakened
until it goes green.

## The gate

`internal/b3release`, `TestB3OverReleaseFaults`. The package holds no
production code; it exists because the measurement spans four shapes owned by
three packages and belongs to none of them.

Each shape runs two children. Dictionary and Set go through a struct COPY,
because `swifthashed.Value.Close` has a pointer receiver and zeroes what it
closed, so a second `Close` through the same variable returns "close of a zero
Value" and measures nothing — the copy is exactly what B3's row calls
double-destroying a copy. `swiftstring.String.Release` and
`swiftarray.Value.Release` have value receivers and do not zero, so a second
call on the same variable is already a genuine double-destroy.

- **The marker.** Every child prints `REACHED-THE-OVER-RELEASE` on stdout AFTER
  the correct first release and BEFORE the second. A dead child on its own
  passes for a build failure, an allocation failure, a fault in setup, or a
  panic anywhere earlier; the marker is what separates "died at the second
  release" from "died on the way to it".
- **The null control.** The same child with the second release removed must
  exit 0 AND print the marker AND not fault. It runs first.
- **The verdict is a CONJUNCTION of four**, never any two, never "or": the
  marker on stdout; exit status 2; the first stderr line exactly
  `SIGSEGV: segmentation violation`; `sigcode=2`. A gate that accepts a
  disjunction can pass on a path nobody meant and can fire a different member
  each run while looking stable.

Exit 2 alone would be no gate at all — Go exits 2 for an unrecovered panic too,
so on its own it cannot tell a fault from a panic in setup. That is written
next to the assertion in the source as well, because a later reader will be
tempted to simplify the four down to the exit code.

`[PROVED]` Green, and sampled ten times rather than once.

`[LIMIT]` The oracle is Go's own traceback FORMAT, not a contract.
`SIGSEGV: segmentation violation` and `sigcode=2` are runtime output that a Go
release may reword, and if it does this gate goes red for a reason that has
nothing to do with swiftgo. Read a format change as a format change, not as an
over-release regression.

## The teeth

`swiftgen/b3_overrelease_teeth_darwin_test.go`,
`TestB3OverReleaseMutationTeeth`, three cases, all in the manifest, all
`[PROVED]` caught by an assertion with a green null control.

The tooth is on the CODE, not on the test. The gate over-releases in a child on
purpose, so it would be easy and worthless to give it teeth by deleting a line
from that child: a gate whose only tooth is editing its own test is testing the
harness. Each mutation instead makes the lowering release twice, which turns
the gate's BALANCED null control into a fault — a correct single release stops
surviving, and that is what reddens.

1. a heap String is released twice (`swiftstring/swiftstring.go`)
2. an Array's destroy witness runs twice (`swiftarray/value_darwin_arm64.go`)
3. a hashed collection's destroy witness runs twice
   (`swifthashed/build_darwin_arm64.go`)

Three mutations for four shapes because there are three destroy sites:
Dictionary and Set share `swiftType.destroy`, so one mutation reddens both and
neither shape carries a tooth the other does not.

## Changed expectations

None. No checked-in expectation was deleted or adjusted.

## Release

`[PROVED]` `go build ./...` and `go test -count=1 ./...` green.
`[PROVED]` the three new teeth run green under `-tags swiftgenmutation`; the
full tagged suite has not been re-run end to end in this slice.
