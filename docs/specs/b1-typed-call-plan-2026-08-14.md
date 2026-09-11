# B1 typed call plan — 2026-08-14

Status: milestone roadmap B1 complete. This is the pivotal milestone: it
introduces the one framework-neutral call-plan representation every later ABI
milestone (roadmap B2 through A2) extends, and routes every already-accepted
fixture through it without widening eligibility. [INFERRED: milestone
definition from `docs/specs/generic-interop-roadmap-2026-08-14.md` milestone
table]

Evidence tags are **[PROVED]**, **[READ]**, and **[INFERRED]**. A technical
claim without one of those tags is unsupported.

## The representation

`swiftcall.Plan` is a framework-neutral description of one complete Swift
call. It names the target symbol and the ABI facts only: the x20 self
assignment, the x8 indirect-result assignment, every argument's byte width,
alignment and register-or-stack location, the result convention, ownership
and cleanup, throws, and hidden (metadata/witness) arguments. It names no
module and no declaration. [READ: `swiftcall/plan.go:1-130`]

The executor is `Plan.Execute` in
`swiftcall/plan_execute_darwin_arm64.go`. It validates the plan first (an
incomplete plan is rejected before any call), then places every argument at
the plan's declared register or stack slot, writes self into x20 only when
the plan says SelfPointer or SelfMetatype, writes the result buffer into x8
only when the plan says the result is indirect, and runs the trampoline.
Because the executor reads placement out of the plan rather than deriving it,
a plan that names a different register, a dropped self, a changed indirect
result, or a shifted stack slot produces a different call. [READ:
`swiftcall/plan_execute_darwin_arm64.go:1-55`]

The plan serializes deterministically via `Plan.MarshalJSON`; the generator
emits each plan as a package-level Go literal in the generated package, and
every generated call site is `planX.Execute(symX, self, resultPtr, args)`.
[READ: `swiftgen/swiftgen.go:emitPlan`, `emitFunc`, `emitReceiver`]

### Full field list of the plan type

Package `swiftcall`, type `Plan` (`swiftcall/plan.go`):

| Field | Type | Meaning |
| --- | --- | --- |
| `Symbol` | `string` | the mangled symbol the plan calls; identifies the target for serialization and provenance |
| `Self` | `SelfKind` | the x20 assignment: `SelfNone` (x20 not written), `SelfPointer` (receiver pointer), `SelfMetatype` (type metadata) |
| `IndirectResult` | `bool` | true when the result is written through the address in x8 instead of returned in registers |
| `Args` | `[]ArgSpec` | one placement per explicit argument, in source order |
| `Hidden` | `[]ArgSpec` | metadata, witness and context arguments in ABI order; empty in B1 because no accepted shape has them (roadmap T1, T2 fill it) |
| `Result` | `ResultSpec` | the result convention |
| `Throws` | `bool` | true when x21 must be zeroed before the call and read after; false in B1 (roadmap B4 fills it) |

`ArgSpec` (`swiftcall/plan.go`):

| Field | Type | Meaning |
| --- | --- | --- |
| `Kind` | `Kind` | the register class: `KindInt`, `KindFloat` or `KindVector` |
| `Width` | `int` | byte width of the value (8 for every B1 accepted type) |
| `Align` | `int` | byte alignment of the value (8 for every B1 accepted type) |
| `Reg` | `int` | register index in the argument register file (0-7), or -1 when `Stack` is set |
| `Stack` | `int` | stack slot index (0-7), or -1 when `Reg` is set |
| `Ownership` | `Ownership` | the ownership convention (borrow/copy/take/destroy/retain/release); empty in B1 because every accepted value is trivial |
| `Cleanup` | `Cleanup` | the cleanup action after the call (release/destroy); empty in B1 |

`ResultSpec` (`swiftcall/plan.go`):

| Field | Type | Meaning |
| --- | --- | --- |
| `Kind` | `ResultKind` | `ResultNone` (no register result), `ResultInt`, `ResultFloat` or `ResultVector` |
| `Reg` | `int` | result register index (0-3); used when `Kind` is not `ResultNone` |
| `Ownership` | `Ownership` | ownership convention on the result; empty in B1 |
| `Cleanup` | `Cleanup` | cleanup action on the result after reading; empty in B1 |

`Ownership` and `Cleanup` are string types with documented constants
(`OwnershipBorrow`, `OwnershipCopy`, `OwnershipTake`, `OwnershipDestroy`,
`OwnershipRetain`, `OwnershipRelease`; `CleanupRelease`, `CleanupDestroy`).
B1's accepted set is entirely trivial values, so every B1 plan carries the
empty value; the fields exist so the ownership milestones fill them without
reshaping the plan. [READ: `swiftcall/plan.go:16-70`]

### Serialization format

`Plan.MarshalJSON` renders the plan as JSON with struct fields in declaration
order, slices in source order, and no map iteration — deterministic bytes for
a deterministic plan. The generated package embeds the same plan as a Go
literal `var planX = swiftcall.Plan{...}`; `TestB1PlanSerializationDeterministic`
serializes the plans of two fresh generations and requires byte-identity.
[READ: `swiftcall/plan.go:MarshalJSON`; `swiftgen/typedcall_plan_darwin_test.go`]

### The executor's rejection rule

`Plan.Validate` rejects a plan when: the symbol is empty; the self kind is
unknown; an argument has no byte width or alignment, names neither a register
nor a stack slot, names both, or names an out-of-range register or stack
slot; a stacked value is narrower than a word (the trampoline moves whole
words); a result kind is unknown; a result register is out of range; or an
indirect result names a register kind. `Execute` calls `Validate` first and
returns the plan error before touching the trampoline. Every plan the
generator emits is validated by `TestB1PlansValidate`. [READ:
`swiftcall/plan.go:Validate`; `swiftcall/plan_test.go`]

## Routing

The generator builds one plan per call site:

| Call site | Self | IndirectResult | Args | Result |
| --- | --- | --- | --- | --- |
| top-level function | SelfNone | false | placements of params | R1 for int/bool, F[0][0] for double |
| receiver metadata accessor | SelfNone | false | none | R1 (metatype) |
| receiver initializer (struct) | SelfMetatype | true | placements of init params | ResultNone (written through x8) |
| receiver initializer (class) | SelfMetatype | false | placements of init params | R1 (object) |
| receiver method | SelfPointer | false | placements of method params | R1 |
| property getter | SelfPointer | false | none | R1 |
| property setter | SelfPointer | false | one Int in x0 | ResultNone |

Placements mirror the carrier exactly: integer words fill x0-x7 then the
stack, floating-point words fill v0-v7 then the stack, each register file
consumed independently in source order with a shared stack area. [READ:
`swiftgen/swiftgen.go:planForBinding`, `planPlacements`, `planResult`;
`swiftcall/swiftcall_darwin_arm64.go:Invoke`]

SIMD: the plan type carries `KindVector` placement and the executor handles
vector registers, so roadmap B2 can admit SIMD by widening eligibility. No
SIMD fixture is accepted today (processSIMD and abiScaleSIMD4 are refused as
"float or vector argument needs v0-v7 lowering"), so B1 routes none and does
not widen. [PROVED: refusal reasons in `swiftgen/testdata/swiftfixture.ledger.json`]

## Gate

| Gate | Result |
| --- | --- |
| existing accepted identities and differentials unchanged | B0 ledger total 246, accepted 58, refused 188 unchanged; `TestB0LedgerGate`, `TestB0LedgerMutationTeeth`, `TestGenerateFixture` and the full differential suite pass. [PROVED] |
| plan serialization deterministic | `TestPlanMarshalDeterministic` (same plan → same bytes) and `TestB1PlanSerializationDeterministic` (two fresh generations → identical plan bytes). [PROVED] |
| executor rejects incomplete plans | `TestExecuteRejectsIncompletePlans` (5 rejection paths: no placement, empty target symbol, nil Swift target, wrong argument count, wrong value kind — each rejected before any call) and `TestPlanValidateRejectsIncomplete` (12 shapes). [PROVED] |
| executor honors the plan | `TestExecuteRoutesPlanAgainstFixture` runs the real fixture through plans and matches the direct carrier call: AccS1.init via x8, AccS1.weighted via x20, metadata via R1. [PROVED] |

Full gates on Darwin arm64:

```
$ go build ./...                        exit 0
$ go vet -unsafeptr=false ./...         exit 0
$ gofmt -l cmd swiftgen swiftinterface swiftcall swiftruntime swiftmangle swiftarray swiftstring swiftui internal   (empty)
$ go test -count=1 ./...                all packages ok
```
[PROVED: command output]

## Mutation teeth

`TestB1PlanMutationTeeth` applies each of the four required mutations to a
scratch copy of the generated package and requires the differential to go
RED. Each tooth fails if its `old` string is absent, reads the mutated file
back from disk, and fails if the differential passed after the mutation.
[READ: `swiftgen/typedcall_plan_darwin_test.go`]

| Tooth | Mutation | Observed RED |
| --- | --- | --- |
| drop x20 | `planAccS1Weighted` Self `SelfPointer` → `SelfNone`; the executor no longer writes the receiver into x20 | SIGSEGV: the method dereferences a null receiver. [PROVED] |
| change x8 | `planAccS1Init` `IndirectResult: true` → `false`; the executor no longer writes the result buffer into x8 | SIGSEGV: the initializer writes through a null x8. [PROVED] |
| swap F[0][0] with R1 | generated Double read `result.F[0][0]` → `result.R1` | `returnDouble/0: Go = 0.0, Swift = 2.1875` — reads the integer register the callee did not write. [PROVED] |
| shift one stack slot | `planAbiSumTenDoubles` ninth double `Stack: 0` → `Stack: 1`; collides with the tenth | `abiSumTenDoubles/0: Go = 186.5, Swift = 233.75` — the weighted sum reads the wrong stack slot. [PROVED] |

Observed output:

```
=== RUN   TestB1PlanMutationTeeth
=== RUN   TestB1PlanMutationTeeth/drop_x20
=== RUN   TestB1PlanMutationTeeth/change_x8
=== RUN   TestB1PlanMutationTeeth/swap_F[0][0]_with_R1
=== RUN   TestB1PlanMutationTeeth/shift_one_stack_slot
--- PASS: TestB1PlanMutationTeeth (3.90s)
    --- PASS: TestB1PlanMutationTeeth/drop_x20 (0.96s)
    --- PASS: TestB1PlanMutationTeeth/change_x8 (0.94s)
    --- PASS: TestB1PlanMutationTeeth/swap_F[0][0]_with_R1 (0.97s)
    --- PASS: TestB1PlanMutationTeeth/shift_one_stack_slot (1.04s)
```
[PROVED: `go test -count=1 ./swiftgen/ -run '^TestB1PlanMutationTeeth$' -v`]

A PASS means each tooth's mutation made the differential RED. The two crash
teeth fail loudly in the generated differential subprocess; the two
value teeth fail on mismatched Go-vs-Swift results. [INFERRED: the test
asserts `runDifferential` returns failure after each mutation]

The pre-B1 differential teeth were re-anchored to the plan-driven generated
shape and all still bite. [PROVED: `TestDifferentialCatchesAWrongBinding`,
13/13 pass]

## Files changed

- `swiftcall/plan.go` — the `Plan`, `ArgSpec`, `ResultSpec`, `Ownership`,
  `Cleanup`, `ResultKind` types, `Validate`, `MarshalJSON`.
- `swiftcall/plan_execute_darwin_arm64.go` — `Plan.Execute`.
- `swiftcall/plan_test.go` — validation and serialization tests.
- `swiftcall/plan_execute_darwin_arm64_test.go` — executor tests.
- `swiftgen/swiftgen.go` — plan builders, plan emission, plan-driven calls;
  removed the dead `emitReceiverLegacy`, `receiverResult` and `zeroValue`.
- `swiftgen/swiftgen_darwin_test.go` — re-anchored the differential teeth to
  plan-driven calls.
- `swiftgen/typedcall_plan_darwin_test.go` — the four B1 teeth, plan validation, and
  serialization determinism tests.

## For the next milestone

The plan type's full field list is in the table above. Later milestones
extend `Plan` additively: roadmap B2 fills `Width`/`Align` for packed
sub-word values and admits `KindVector`; roadmap B3 fills `Ownership`/
`Cleanup` and `Hidden` for collections and existentials; roadmap B4 fills
`Throws`; roadmap T1/T2 fill `Hidden` with metadata and witness arguments;
roadmap C1 fills closure context; roadmap A1 fills the async context. The
serialization format is JSON in declaration order; the executor's rejection
rule is `Validate` first, then argument-count and kind checks before the
trampoline. [INFERRED: extension surface]
