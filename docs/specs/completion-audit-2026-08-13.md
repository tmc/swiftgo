# Completion audit

> **Chronological evidence log.** Sections describe the state when each audit
> was run and therefore contradict later sections after milestones landed.
> Current status and ordering live in [`generic-interop-roadmap-2026-08-14.md`](generic-interop-roadmap-2026-08-14.md);
> `completion.md` was superseded on 2026-08-18. Do not read the first matching
> status statement here as the latest one.

This audit began against `docs/specs/completion-2026-08-13.md` after commit
`d4986cc`. That specification was later committed and marked historical.

## SwiftUI lifetime result

The S0 production-topology discriminator is recorded in
`s0-lifetime-discriminator-2026-08-13.md`: control, unhosted-view close,
visible-host close, and cleanup each passed 20/20 with a final `Run returned`
marker. The tagged crash was caused by nesting `Run` inside the test harness's
outer AppKit pump. The harness now dispatches test functions on the process
main thread without that outer pump, and the oracle-only deferred-close flags
were removed. Production and oracle builds therefore share eager `Close`.

## Release gates

| Command | Result |
| --- | --- |
| `go build ./...` | PASS |
| `CGO_ENABLED=0 go build ./...` | PASS |
| `go test -count=1 ./...` | PASS |
| `go test -count=1 -tags swiftuioracle ./swiftui/` | PASS, 151.438s |
| `go test -count=1 -tags swiftuioracle ./example/swiftuicounter` | PASS, 41.711s |
| `go vet ./swiftui/` | PASS |
| `go test -count=1 -run '^TestSwiftUICensusResolves$' -v ./swiftgen` | PASS |

The tagged SwiftUI suite includes the generated 23-operation inventory,
named oracle/mutation tests, and consumer artifact checks. Trampoline constant
mutation results remain in the existing append-only reports; no survivor was
reclassified here.

## Historical checkpoint before G1

This is a release-gate audit, not a claim that every proposed completion
milestone is implemented. The generator milestones G1 scalar `Double`, G2
resilient receivers, G3 properties, G4 witness requirements, and G5 external
user module are not present as completed slices. The exact compatibility set
also remains `{26.6.1}`; no broader K-of-K matrix exists. The completion spec's
generator verdict therefore remains incomplete even though the current build,
test, artifact, and SwiftUI gates pass.

No production lifetime redesign was landed: S0 did not reproduce a
close-during-pump hazard in the production topology, and the tagged failure
was resolved at the test harness boundary.

## G1 eligibility boundary

A history and artifact search found no prior implementation or marker that
selects the two new scalar-`Double` fixture declarations while retaining the
existing scalar-`Double` refusals. The current classifier refuses every float
shape, while making scalar `Double` globally direct would also bind existing
fixture declarations such as `returnDouble` and `abiReturnDouble`, violating
the frozen 12/225 G1 census. No code change was made from that ambiguity; the
fixture eligibility rule remains an external contract input for G1.

The required independent review by iTerm session `56B8` reached the same
verdict. Its full evidence is at
`~/tmp/agent-collab/swiftgo/20260813-56B8ED50-g1-eligibility-verdict.md`.
It confirmed that `returnDouble` and `abiReturnDouble` have the same plain
`Double, Double -> Double` shape as the proposed additions, and found no
selection rule in reachable or unreachable history, WIP patches, or blobs.

The valid next decisions are: support every eligible scalar `Double` and
accept a recomputed 14/225 census; add an explicit public selection
include/manifest/annotation and refuse unselected declarations under that
rule; or separate ABI probes into another emitted module and redefine the
fixture provenance. A `swiftgenx` name-prefix exception is deliberately not a
valid implementation because it encodes test ownership rather than generator
eligibility.

## G1 implementation

The corrected shape-based contract was adopted after the `56B8` recommendation:
a declaration is eligible for `Double` only when each floating-point
occurrence is the scalar type `Double`; `Float`, vectors, tuples, and
stack-spilled forms remain refused. No fixture declarations were added. The
existing `returnDouble` and `abiReturnDouble` declarations are now the two new
bound scalar-`Double` cases, giving a measured 12 bound declarations out of
223.

The generator uses `swiftcall.Invoke`, `swiftcall.Float(math.Float64bits(x))`
for arguments, and `result.F[0][0]` for results. The generated differential
normalizes Swift's `0.0`, `inf`, and `nan` spellings and passes finite,
negative, signed-zero, infinity, and NaN rows.

`TestDifferentialCatchesAWrongBinding` now includes and passes two additional
mutations: moving a `Double` argument to the integer register file and reading
a `Double` result from `R1` instead of `F[0][0]`. Each mutation was read back
from its generated file before the differential run and went RED.

Post-G1 release run after `4b16bb2`:

| Command | Result |
| --- | --- |
| `go build ./...` | PASS |
| `CGO_ENABLED=0 go build ./...` | PASS |
| `go test -count=1 ./...` | PASS |
| `go vet ./swiftui/` | PASS |
| `go test -count=1 -tags swiftuioracle ./swiftui/` | PASS, 68.671s |
| `go test -count=1 -tags swiftuioracle ./example/swiftuicounter` | PASS, 35.876s |

## G2 receiver contract

The G2 ABI evidence is present: lower-level tests establish that a resilient
struct instance method receives an addressable receiver through `x20`, and
the mangler can encode a nominal struct context. The generator still has no
receiver representation, constructor emission, or ownership/lifetime policy.

The independent `56B8` review recommended the smallest slice as one owning,
trivial resilient-struct wrapper backed by the existing pinned, aligned,
destroyable runtime storage, with one-word and five-word receiver tests and a
wrong-self/address mutation. A borrowed raw pointer is not acceptable because
it would export the unmeasured lifetime gap. This requires an explicit public
generator receiver API decision before G2 can be implemented; no G2 source
change was made.

## G1 spilled `Double` resolution

The previously unresolved G1 contract is now implemented rather than narrowed.
`swiftinterface.Classify` admits a declaration with stack arguments only when
the independently allocated spill slots are all scalar `Double` values and the
total fits the measured eight-word spill area. Integer spills, vector spills,
and the eight-register no-spill boundary remain named refusals. [READ:
`swiftinterface/swiftinterface.go:925-1087`; PROVED by the fixture census]

The fixture's existing `abiSumTenDoubles` is now bound, making the census
13/223. Its generated differential passes finite, negative, signed-zero,
infinity, and NaN rows. Mutating the ninth and tenth generated `Double`
arguments independently to a different value makes the differential RED; the
mutation test reads the generated file back from disk before running it. [PROVED:
`swiftgen/swiftgen_darwin_test.go:288-337`]

The first G1 implementation was therefore incomplete against the approved
spilled-`Double` clause; this entry records the implementation and its two
stack-slot witnesses rather than relabeling the earlier 12/223 run.

## G2 resilient receiver resolution

G2 now has an owning generated surface for the two measured resilient receiver
shapes: `NewAccS1`/`AccS1.Weighted` and `NewAccS5`/`AccS5.Weighted`, each with
idempotent `Close`. The generated type owns `swiftruntime.ManagedValue`, is
documented as not safe for concurrent use, resolves complete metadata, calls
the indirect initializer with metadata in `x20` and storage in `x8`, marks the
value initialized only after success, discards failed constructions, and calls
the method with the storage address in `x20`. [READ:
`swiftgen/swiftgen.go:58-87,560-650`; PROVED by generated differential]

The fixture census is countable at 17/225: 13 top-level bindings, four
receiver declarations (two initializers and two methods), and all remaining
declarations represented by named refusals. The generated Swift differential
exercises both one-word and five-word receivers. Mutations of the receiver
address, initializer result pointer, and post-close guard each make the
generated suite RED; each mutation asserts and rereads its on-disk anchor.
[PROVED: `swiftgen/swiftgen_darwin_test.go:178-200,288-355`]

Parent eligibility is fail-closed: frozen, generic, conforming/inheriting,
class, enum, extension, and ambiguous-initializer members receive stable named
refusals rather than disappearing from the census. [READ:
`swiftinterface/swiftinterface.go:103-125,410-475,610-635`; PROVED by fixture
and `TestReceiverRefusesAmbiguousInitializers`]

## G3 parser prerequisite

The parser now retains property names, scalar property types, explicit
accessor sets, and declaration-level `final`, alongside the enclosing nominal
kind. This is prerequisite metadata only; no generated property getter/setter
surface is claimed by this entry. [PROVED: `swiftinterface/scope_test.go`]

## G3 property accessors

The owning G2 nominal wrapper now also carries measured scalar `Int` property
accessors. Resilient structs use the existing pinned `ManagedValue` storage;
final accessors use the same receiver address for getter and setter. The
generated surface includes stored `AccS1.a`, computed `AccComputed.v`, and
getter-only properties without emitting a setter. A final/direct class property
is represented by an owned object pointer, with metadata plus allocating
initializer construction and `swift_release` on `Close`; non-final class
dispatch remains a named refusal. [READ:
`swiftgen/swiftgen.go:80-100,330-390,795-930`; PROVED by generated differential]

The generated differential exercises property reads against Swift and a
dedicated setter test checks both the computed body (`SetV(11)` followed by
`V()==165`) and stored round-trip. Replacing the computed getter with the
same-typed `base` getter makes the differential RED; swapping setter
self/value makes the setter test RED. Both mutations assert and reread their
generated source anchors. [PROVED: `swiftgen/swiftgen_darwin_test.go`]

Parent finality is retained separately from property finality, so ordinary
properties on a final class can be distinguished from non-final dispatch.
Coroutine and addressor accessors, unsupported types, extension/static/unknown
parents, and unresolved symbols remain named refusals. The class deinit-count
release-lifetime tooth is still pending and is not claimed complete here.

## G3 class lifetime resolution

The class receiver fixture now exposes a deinit counter. The generated
`TestClassReceiverLifetime` constructs `AccClass`, requires exactly one deinit
after the first `Close`, and requires the count to remain unchanged after the
second idempotent `Close`. The counter is read through the bound
`swiftaccxClassDeinitCount` function, so this witnesses native object release
rather than only Go-side state changes.

Deleting the generated `runtimeState.Release(v.object)` call was applied to
the generated file, reread from disk, and made the generated suite RED. The
class release lifetime tooth is therefore PROVED. [PROVED:
`swiftgen/swiftgen.go` and `swiftgen/swiftgen_darwin_test.go`]

## G3 census correction

A fresh one-off generator audit compiled `internal/fixture/fixture.swift` with
the same library-evolution flags as `TestGenerateFixture`, parsed the emitted
interface, ran `Generator.Generate`, and applied the receiver-declaration count
used by the test. [READ: `swiftgen/swiftgen_darwin_test.go:50-95,188-198`]

```text
bound=14 receiver-decls=45 accepted=59 refused=168 total=227
```

[PROVED: live run on 2026-08-13 at `4cce929`]

This is not yet a publishable 59/227 census. A receiver with no generated
method has an empty `SwiftMethodName`. Both generation and the census test
compare a declaration name with that empty string, so the nameless
`AccClass.deinit` is credited as an accepted receiver declaration instead of
appearing once as a named deinitializer refusal. [READ:
`swiftgen/swiftgen.go:153-175`; `swiftgen/swiftgen_darwin_test.go:188-198`]
The current refusal test also does not pin the G3 static, coroutine, addressor,
non-final-class, extension, and unsupported-type boundaries named by the
milestone. [READ: `swiftgen/swiftgen_darwin_test.go:215-278`]

G3 therefore remains partial until empty method names cannot match members,
the full accepted receiver/member set and every excluded-shape reason are
pinned, and a corrected census accounts for every declaration exactly once.
[INFERRED: completion gate]
