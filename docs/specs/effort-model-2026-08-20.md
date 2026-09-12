# The effort model: admission by property, and tests as the work queue

## Status

DESIGN, 2026-08-20. Nothing here is measured yet. Every claim about the
CURRENT code below is `[READ]` and cited; every claim about what a change
WOULD do is a prediction, written so it can be refuted.

Consolidates the audit at
`~/tmp/agent-collab/swiftgo/20260820-audit-10x-reply.md` (session 297698DB),
with its citations independently re-derived here and one of them corrected.

## The problem, restated

Not "the remaining shapes are unmeasured." The measured capabilities do not
COMPOUND, because admission is by hand-typed name and not by measured
property. So the cost of binding framework N+1 is O(types in N+1) of manual
enumeration for capabilities that were already proved against framework N.

`[READ]` `swiftgen/swiftgen.go:149-157`, the `ConformingReceivers` doc
comment, states this against itself:

> The blanket refusal was conservative rather than measured ... What a
> conformance changes is measured in TestV1ConformanceDoesNotMoveTheSymbols
> -- it changes neither the metadata accessor, nor the value witness Size,
> Stride and alignment, nor the initializer and getter symbols, all of which
> is what a receiver wrapper depends on -- and this field is the admission of
> that measurement, **by name and no wider**.

`[READ]` The refusal that field gates is not a precise instrument.
`swiftinterface/swiftinterface.go:1975`:

```go
frame.inheritance = strings.Contains(rest, ":")
```

One bit, conflating a class supertype with a protocol conformance list. The
74/199 bucket that blocks the LWCR census
(`docs/specs/rung0-census-lwcr-2026-08-20.md:44`) is a count of colons.

`[READ]` The pattern is a family, not one field:
`AsyncFuncs`, `ConformingReceivers`, `ReceiverInitializers`, `Substitutions`,
`ValueChains` (`swiftgen/swiftgen.go:100-175`). Each slice ends by wiring its
new capability behind a fresh name list "so no SDK-wide accounting moves."

`[FOUND, correction]` The audit proposed reusing `Inherited []string` at
`swiftinterface/swiftinterface.go:542-544` to split the clause into protocols
vs a class supertype. That field is on **`type Protocol`**, not on the
nominal frame; nominals carry only `frame.inheritance`, the bool above. The
fix therefore requires a NEW clause parse for nominals. Small, but it is not
reuse, and the design below prices it as its own step.

## Two tiers of ceremony

The single decision that shrinks the program. Today every widening pays
measurement-grade ceremony. Most widenings are not measurements.

**The rule:** ceremony is priced by whether the change asserts something new
about the ABI, not by how much of the ledger moves.

| | Tier 1 -- ABI-unmeasured | Tier 2 -- policy / parser |
|---|---|---|
| what it asserts | a new fact about Swift's runtime layout, ownership or dispatch | that the generator should apply an ALREADY-measured fact more widely |
| examples | witness dispatch as an entry point, non-final class dispatch, coroutine accessors, actors | conformance admission by property, nested nominals, refusal codes |
| measure against the runtime | yes | no -- cite the Tier 1 record that measured it |
| mutation tooth + null control | yes | only if it adds a new gate |
| spec record | yes, but see "records shrink" | no; the commit message and the diff |
| element-wise identity diff | yes | yes -- this one is nearly free, keep it everywhere |

`[LIMIT]` The tier is not self-evident and misfiling it is the failure mode.
A Tier 2 change that turns out to assert an unmeasured fact is a Tier 1
change wearing the wrong ceremony, and the identity diff is what should catch
it: a Tier 2 widening whose accepted set moves in a way its cited measurement
does not license is misfiled by construction.

## Step 1 -- admission by property (Tier 2)

Replace boolean-per-name admission with the property the V1 measurement
licensed.

1. Parse the nominal inheritance clause into entries, distinguishing a class
   supertype from protocol conformances. `swiftinterface/swiftinterface.go`
   near :1975. Today's `frame.inheritance` bool becomes a parsed list; the
   bool is derivable from it, so nothing downstream needs to change at once.
2. In `receiverRefusal` (`swiftgen/swiftgen.go@28c95c6c11fa:1205-1207`) and the
   group-formation gate (:1905-1908), admit a non-frozen, non-generic struct
   parent whose clause contains NO class entry. `ConformingReceivers` stays,
   and stays honoured, so the change is additive.
3. Every downstream refusal is untouched: symbol probe, initializer
   ambiguity, property shape. A parent admitted here is still refused for
   every other reason it was refused for.

**Prediction, falsifiable, AS RECORDED 2026-08-20 BEFORE THE WORK:** LWCR
accepted goes from 0 to nonzero with NO new ABI measurement, and no existing
fixture identity changes verdict. If a fixture identity DOES change verdict,
the V1 measurement was mis-scoped and this whole tier-2 framing fails with it
-- that is the refutation, and it is recorded here in advance so it cannot be
quietly reinterpreted later.

### REFUTED the same day. What actually happened.

`[PROVED]` The second clause is false. `TestB0LedgerGate`,
`TestC6ReplayFromRecordedInputs`, `TestC6ReplayMutationTeeth` and
`TestGenerateFixture` all go red naming index 45,
`swiftfixture.ConcreteCustomValue.val.getter`, refused -> accepted.

`[FOUND]` The SIZE of the delta was then got wrong twice, and how is worth
recording because both errors have the same shape.

- I first read it as "three identities, all `ConcreteCustomValue`". That
  number came from a grep filtered on the string `ConcreteCustomValue`, so it
  could not have returned anything else. **It was not a diff.**
- The implementing session first reported 13 gained, then re-measured and
  reported 56, which reconciles with the counts: ledger 271 accepted, fresh
  325.

`[LIMIT]` `Ledger.Check` stops at the first difference, so the gate names
index 45 and stops. **The gate cannot measure blast radius**, and reading a
count off it is reading something it does not report. This is the same
limitation the b4b record already flagged, met again here.

The 56 are not over-admission. `internal/fixture/fixture.swift` is full of the
target shape:

```swift
150: public struct ConcreteCustomValue: CustomValueProtocol
487: public struct SwifterrorxNativeError: Error, CustomStringConvertible
536: public struct SwiftwitnessxImpl: SwiftwitnessxThree
790: public struct SwiftwitnessyImpl: SwiftwitnessyShapes
```

A widening that admitted ONLY `ConcreteCustomValue` would have been the
suspicious result: it would mean the gate was keyed on something other than
the property.

`[FOUND]` The operational lesson, which cost two blocked turns: **an exact
expected count handed to an implementer is itself a claim, and it must be
measured before it is issued.** Both of my counts were asserted, not computed,
and the implementing session was blocked twice by a gate it could not meet
without fudging. It correctly refused to fudge it. A gate derived from an
unmeasured number is worse than no gate, because the implementer cannot tell
it from a real constraint.

`[FOUND]` **The refutation is of the prediction, not of the tier-2 framing,
and the prediction was mis-specified when it was written.**
`internal/fixture/fixture.swift:150`:

```swift
public struct ConcreteCustomValue: CustomValueProtocol {
    public var val: Int
    ...
}
```

A non-frozen, non-generic public struct whose one inheritance-clause entry is
a protocol conformance. That is not an accident of the widening -- it is the
CANONICAL CASE the widening exists to admit. The fixture contained the target
shape all along, and a prediction that no fixture identity would move could
only have held if it did not.

`[LIMIT]` The error is mine and it is worth naming precisely, because it is a
reusable failure mode: the prediction was adopted from the audit verbatim
without first checking whether the fixture contained a qualifying type. **A
prediction of inertness must be preceded by a search for the thing it claims
will not move.** Otherwise "no existing identity changes" is not a
measurement of the change, it is a measurement of the fixture.

### The corrected prediction

The original stands above, refuted, and is not edited. Its replacement, to be
tested the same way:

1. No accepted identity is LOST. `[PROVED]` 0 lost, element-wise over all 687
   fixture identities; the identity set itself is unchanged.
2. Every newly-accepted identity belongs to a non-frozen, non-generic struct
   whose clause contains no class entry. `[PROVED]` All 54 gains fall in
   fourteen types, each checked at its declaration site in
   `internal/fixture/fixture.swift`: every one is `public struct X: <protocols
   only>`, none `@frozen`, none generic.
3. **The newly-accepted lowerings are CORRECT.** `[PROVED]` Full
   `go test -timeout 90m ./...` green at 56f0e88, including the teeth suites.

### Settled at 56f0e88

`[PROVED]` The gain is **54**, not the 56 reported: 325 - 271 = 54 with zero
lost. Three counts were issued in this slice before one was measured -- my 3,
the implementer's 13, then its 56. Only the element-wise diff was ever right.
**A printed total is not a delta.**

`[PROVED]` **The design's central prediction fails.** LWCR is still
`0 accepted, 199 refused`, re-run by me on the changed tree. Both steps did
exactly what they were built to do and admitted nothing on either real
framework:

- LWCR: the 74-entry `receiver parent has inheritance or conformance` bucket
  is GONE, redistributed into metatype-self (18 -> 38), throwing init
  (0 -> 21), throwing receiver method (0 -> 15) and ambiguous initializer
  (2 -> 16). The 41 `ValueSet`/`Value` parser refusals are gone too -- those
  types are now FOUND, and refused as resilient structs whose size is not
  part of their ABI.
- CryptoKit: accepted 28 -> 28, zero gained, zero lost. Sixteen reasons moved
  off the conformance gate to the next one.

`[FOUND]` So the 54 gains are confined to the fixture -- the one place we
wrote types that clear the downstream gates as well. The corollary, measured
twice on real frameworks: **a refusal removed does not reveal a binding, it
reveals the next refusal.** Admission-by-property is still the right change;
what it refutes is the claim that removing the WIDEST refusal bucket is where
the leverage is. The LWCR bucket ranking predicted nothing about yield.

`[FOUND]` Step 2 paid in correctness rather than count:
`CryptoKit.EncapsulationResult.*` is now `CryptoKit.KEM.EncapsulationResult.*`.
The old spelling had silently dropped the parent, and no gate caught it.

`[LIMIT]` Clause 3 does not trip this design's own tier tripwire. It runs an
EXISTING kind of gate on a newly admitted type; it does not measure a new fact
about the ABI. V1 already measured that fact. If clause 3 fails, THEN the V1
measurement was mis-scoped and the tier-2 framing does fail -- that is the
real falsifier, and it is the one that should have been written down first.

`[FOUND]` One claim in the implementation report did not survive checking:
CryptoKit was reported as pre-existing host drift. `internal/cryptokit` passes
on the clean tree (`../swiftgo-attic` at 287efa6) AND in the working tree.
There is no CryptoKit drift on this host, pre-existing or caused.

Gate: regenerate, diff accepted identities element-wise, re-run the mutation
suite, re-run the LWCR census and diff the reason histogram.

## Step 2 -- nested nominals (Tier 2)

`[READ]` 41/199 LWCR refusals are "no top-level declaration names
ValueSet/Value" (`docs/specs/rung0-census-lwcr-2026-08-20.md:57-87`) -- a
struct nested inside another nominal, invisible to the parser. A struct
wrapping one Int64 is squarely inside an already-measured rung.

Steps 1 and 2 together address 115/199 of the only census ever run against a
real Apple framework. Neither is a measurement.

## Step 3 -- the work queue is the test output

This is the "dumb agent" engine. Three pieces, in build order; each is
useless without the one before it.

### 3a. Typed refusal codes

`[READ]` A refusal `Reason` is today a free-form English string with
interpolated type names (`swiftgen/swiftgen.go:491-499`) -- unbounded,
unsortable, and un-actionable by a machine. The B3f slice's whole finding was
that two different shapes drew the same string; a code would have made that
visible without a human reading both.

Make it `{Code RefusalCode, Detail string}`, `Code` a closed enum.
`swiftinterface.Verdict` is already a typed enum covering much of this;
finishing the job means `receiverRefusal` stops composing strings ad hoc.

Mechanical. It is the prerequisite for everything below, and it also makes
the ledger diff read as a code histogram rather than as prose.

### 3b. `swiftgo next`

Reads census ledgers, sorts the refusal histogram by code, subtracts codes
blocked by a lower rung, and prints the biggest UNBLOCKED bucket with the
rung, the fixture file to extend, and the gate template.

`[READ]` `docs/binding-a-framework.md:74` already says "the reason_histogram
is your work queue." This turns that from prose an agent must interpret into
output an agent obeys. The rung ladder in that document becomes DATA -- a
histogram-code to rung mapping -- rather than something re-derived by reading
every session.

### 3c. Frontier manifests that are supposed to be red

Check in, per target framework, a goal manifest: "accepted must include these
N identities." The test fails listing, per missing identity, its refusal code
and the rung that clears it.

`go test ./frontiers/lwcr` failing IS the task list. It goes green when the
framework binds.

This inverts the current shape, in which every checked-in expectation must
pass. A red-by-design expectation needs skip-until-rung accounting so CI
stays interpretable, and that accounting is the only new machinery here.

The loop for an agent with no judgment: run the red frontier test, read the
named rung, follow that rung's template, run `swiftgo next` to confirm the
bucket shrank. The intelligence lives in the codes, the rung mapping and the
manifests -- each reviewed once by a human -- not in the agent.

## Step 4 -- retire the ceremony that does not pay

Audited across 420 commits and 151 spec files. Counts below are the audit's,
spot-checked, and are `[FOUND]` not `[PROVED]`: they come from reading
records, and a record can omit a catch it never wrote down.

**Keep, load-bearing:**

- **Mutation teeth**, ~9 recorded real catches. Note what they have in
  common: the mutant almost always catches a defect in the TEST, not in the
  code (`docs/specs/conformance-lookup-2026-08-07.md:306-350` found three
  toothless tests in one slice; K3's surviving mutant refuted a shipped claim
  about `Plan.Symbol`, commit 6381f2d). That is the ritual's real function.
  It pays at admission time, once per gate.
- **Null controls**, ~5 real catches, and cheap. Keep unconditionally.
- **Element-wise identity diffs.** "A count is satisfied when one binding is
  gained and another silently lost. This has happened."
  (`docs/binding-a-framework.md:83-85`).
- **Recorded predictions and their refutations.** This is what makes the
  repository auditable at all, and it is why Step 1 above states its
  refutation in advance.

**Retire or demote:**

- **The hand-refrozen ledger as a separate artifact.** 31 ledger-touching
  commits, 18 of them pure expected-delta re-freezes, and ~1-2 real catches
  ever -- one of which was the ledger being unfaithful at clean HEAD
  (`docs/specs/b2-aggregate-lowering-2026-08-15.md:98-112`) and the other the
  ledger freezing two parser-corrupted identities without complaint
  (`docs/specs/b0-fixture-ledger-2026-08-14.md:190-205`).
  Replace with: `conformance.json` committed to git, plus a
  byte-identical-regeneration gate. Then `git diff` IS the element-wise
  delta, code review IS the freeze approval, and the manual
  `swiftgo ledger write` step -- which the B3f slice already got wrong once,
  by freezing from the CLI instead of the harness and being off by fifteen
  declarations -- disappears entirely.
  **The invariant survives; only the ceremony dies.**
- **Line-count-preserving spec corrections** (`docs/specs/README.md:11-14`).
  An evidence format so brittle it constrains future edits' whitespace,
  because other records cite by line range. Cite by heading anchor instead.
- **One prose record per slice at current size.** 122 records. The refutation
  content is the valuable part and it is perhaps 15 lines; the rest
  re-narrates what the test already encodes. The record becomes the test plus
  a short LIMITS/REFUTED note. This is the single largest per-slice context
  cost.
- **Unbounded mutation-suite accumulation**, 1300-1900s serial and growing
  linearly with slices. Teeth prove a gate discriminates AT ADMISSION; as
  permanent regression insurance they pay rent forever on code that stopped
  changing. Full suite in a CI tier; a slice re-runs only the teeth its diff
  touches.

## The calibration that keeps this honest

`[READ]` The worst defect on record -- the x27 clobber, commit 42b1577 --
was caught by NONE of these rituals: "every automated gate here passed
straight through." It was caught by a physical, end-to-end checklist.

The rituals verify what someone thought to measure. No amount of tiering,
coding or queueing changes that, and this design should not be read as
claiming the gates are sufficient. The end-to-end physical gate is
load-bearing and under-invoked, and nothing above replaces it.

## Step 5 -- the fuzzer, which is far cheaper than assumed

`[READ]` No fuzz target exists anywhere on the accept/refuse path. The four
that exist are parser- and mangler-side: `swiftinterface/fuzz_test.go:65,122,153`
and `swiftmangle/fuzz_test.go:12`.

The structural point: the ledger by construction audits VERDICTS, never
VALUES. "Accepted, and lowered wrongly" is a class no ledger refreeze can
catch, and it is exactly the class a fuzz harness owns.

### The load-bearing measurement

`[PROVED: scratch/vwtprobe, this host, 2026-08-20]` The Swift runtime
instantiates metadata for arbitrary stdlib-COMPOSED types from a mangled name
alone, with no fixture dylib and no compiler loaded, in microseconds:

```
SiSgSg       Optional<Optional<Int>>          size=10 stride=16 align=8 triv=true
Si_Sd_Sbtt   (Int, (Double, Bool))            size=17 stride=24 align=8 triv=true
SaySi_SdtG   Array<(Int, Double)>             size= 8 stride= 8 align=8 triv=false
SDySSSiG     Dictionary<String, Int>          size= 8 stride= 8 align=8 triv=false
Sf_Sft       (Float, Float)                   size= 8 stride= 8 align=4 triv=true
yycXA        ERR: not found in loaded images
```

The last line is the negative control, and it is what makes the oracle an
oracle: a name with no valid type FAILS rather than returning garbage.
Without it the oracle would accept everything.

This overturns the assumption that a shape fuzzer needs `swiftc` in the loop
at ~6s per case (`internal/fixture/build_darwin.go:8-11`). It does not. It is
an ordinary in-process fuzz target, and that moves fuzzing from "overnight
soak, sequence it last" to "cheap, build it early."

### What the oracle can and cannot decide

This is the part not to get wrong. The value-witness table is authoritative
for **storage** -- size, stride, alignment, triviality, bitwise-takability,
extra inhabitants, fixed-buffer inlineness (`swiftruntime/swiftruntime.go:544,570`).

It is authoritative for **none of the calling convention**: not which register
file a value travels in, not how many registers, not x8 indirect results, not
the self register, not the error register, not async context.

`[LIMIT]` So a VWT-backed test is an UPPER BOUND on correctness. **It proves a
lowering wrong; it never proves one right.** It covers the aggregate,
collection, optional and tuple half of the roadmap and roughly none of the
dispatch, throws, async and actor half. Every one of those has been a slice
and the fuzzer replaces none of them.

`[LIMIT]` A trap worth recording because it was nearly written as an
invariant: `swiftruntime.go:518-529` documents that `Layout.Inline` is about
fixed-size-buffer residency and "is not a size comparison". `(String, String)`
is inline=false at 32 bytes; `(Array<Int>, Array<Int>)` is inline=true at 16.
**Inline says nothing about the return convention.** Coupling them would
redden on a correct lowering.

### The SUT is the type tree, not the generator

`Generator.shapeOf` is a pure function of a spelling, so a Machine over it has
one op and is just `f.Fuzz`. The stateful thing worth building is the type
tree: ops are constructors on a stack of nodes, RPN-style. `Machine.shrink`
(`fuzztape/machine.go:393,419-435`) deletes whole OPS at op boundaries, so a
failure shrinks to the smallest TYPE CONSTRUCTOR SEQUENCE -- reported as
`pushString; wrapOptional; makeTuple2`, not as 41 bytes of hex. That property
is the Q3 requirement, delivered by the shrinker rather than by prose.

The tree renders three ways -- interface spelling, runtime mangling, and
modelled facts -- all produced by the harness and none by the code under test.
`swiftinterface/fuzz_test.go:212` already states the discipline: written
independently "so that agreeing with it is evidence rather than a tautology."

`[FOUND]` The single highest-value op is `addConformance`, because the 74/199
census bucket becomes a dimension the fuzzer sweeps rather than a slice.
Note this composes with Step 1: after admission-by-property, that op tests the
widening instead of the allowlist.

### Two defects already found, both reproduced here

`[FOUND]` **The tuple width/align contradiction.** `swiftgen/shape.go:371`
builds every tuple with `width: 8, align: 8` unconditionally, discarding the
element widths `scalarShape` established at `shape.go:115`.

| spelling | swiftgen ArgSpec | runtime |
|---|---|---|
| `Swift.Float` | `Kind:Float Width:4 Align:4` | size 4 align 4 |
| `(Float, Float)` | `Kind:Float Width:8 Align:8 Count:2` | size 8 align **4** |
| `(Int8, Int8)` | `Kind:Int Width:8 Align:8 Count:2` | size 2 align **1** |

`[LIMIT]` This is NOT a proven miscompile. Whether an 8-byte move into `s0`
differs observably from a 4-byte one is a question for `swiftcall`'s assembly,
and no differential call was run. The claim is narrower and still worth
acting on: the generator holds two contradictory widths for one Swift type,
and no test says which is right.

`[FOUND]` **Ownership is not on the plan.** swiftgen never assigns
`ArgSpec.Ownership` anywhere; the only non-test hit is a comment at
`emit_shape.go:709`. Ownership lives in emitted retain/release and in
`Test*OwnershipBalance` emitters (`emit_shape.go:1761,1811,1860`) enumerated
BY HAND for Array, String and Hashed only. So the ownership invariant lands on
emitted source, not on the plan:

> If `Layout.Trivial` is false for an accepted parameter or result type, the
> emitted binding must carry a balancing cleanup for it.

That is the whole B3 over-release family -- five slices -- restated as one
property holding for every shape the generator will ever admit. A new
non-trivial shape with no cleanup goes red the day it is ADMITTED rather than
the day someone writes its slice.

`[LIMIT]` It catches "no cleanup at all". It cannot catch "the cleanup runs
twice" or "runs on the wrong branch" -- which is B3's actual bug class and
needs a live retain-count differential. The fuzzer says a balance test is
MISSING; it cannot say an existing one is WRONG.

### frontier.json: the ranked queue

`swiftgen/frontier_test.go` + `swiftgen/testdata/frontier.json`. Run the shape
machine over a fixed seed budget, collect every distinct refusal with a
minimal shrunk constructor sequence and a count of how many generated shapes
it blocks, compare against the frozen file. Passing output IS the queue:

```
frontier: 12 refusal classes block 4,318 of 5,000 generated shapes
  1. 1,204  "mixed tuple; B2 measures only homogeneous tuples"
            minimal: pushInt; pushDouble; makeTuple2
```

It fails in exactly two ways and both are instructions: a refusal DISAPPEARED
(you raised the floor -- re-freeze, and the delta is this set of newly-admitted
shapes), or a refusal APPEARED (a regression, with a minimal reproducer
attached).

This subsumes Step 3b: `swiftgo next` and `frontier.json` are the same tool,
one ranked by a framework's API surface and the other by shape space. Build
the frontier ranking, then weight its leaf distribution from the Rung-0
census's observed type frequencies so it ranks by both. `[LIMIT]` Do this in
the first commit -- retrofitting the weighting means re-freezing the frontier.

`[LIMIT]` Unweighted, it will happily report that `Set<(Int, Double)>` blocks
200 generated shapes when no Apple framework has ever declared one. It
generates spellings, not programs.

`[LIMIT]` Every layout measured is a fact about THIS host's Swift runtime.
`frontier.json` will move under an Xcode upgrade; stamp it with the toolchain
the way `cmd/swiftgo/census.go:185` does and expect to re-freeze.

`[LIMIT]` Resilient types make I5 vacuous by construction: their layout is
deliberately hidden, the VWT is the only answer, so oracle and code under test
agree by definition (`shape.go:384-397` already routes them to a pointer).
Wire in `fuzztape/stats` from the start so an op that has silently stopped
exercising anything is visible; a green run over resilient types is not
coverage.

### Where the two designs disagree, and the resolution

The audit wanted typed refusal CODES; the harness design observes the refusal
STRINGS are already excellent work-queue entries and that nobody harvests
them (`shape.go:802` names the shape, the missing measurement, AND the
boundary of what is measured).

Both are right about different halves, and `{Code, Detail}` from Step 3a is
already the shape that holds both: the Code gives a stable identity that
survives a re-freeze and can be grouped and mapped to a rung; the Detail
carries the instruction a human or agent acts on. Neither replaces the other.
Do not let the codes flatten the strings -- the strings are the product.

## Order

Revised: fuzzing moves up, because it turned out to be cheap.

1. Nominal clause parse + admission by property (Step 1) -- unblocks 74/199
2. Nested nominals (Step 2) -- unblocks 41/199
3. `{Code, Detail}` refusals (Step 3a)
4. The shape machine + `frontier.json` (Step 5) -- this IS the work queue, and
   it makes the ledger's element-wise delta automatic and minimal
5. Red frontier manifests per target framework (Step 3c)
6. Ledger -> committed conformance + regen gate; records shrink; mutation
   suite to a CI tier (Step 4)

Steps 1 and 2 are worth doing first anyway: they are days of tier-2 work
against 58% of the only real census, and they change what the fuzzer in step 4
is measuring against.

`[LIMIT]` What none of this touches: the convention half. Dispatch, throws,
async and actors still cost a measured slice each, and the worst defect on
record was caught by no automated gate at all. This design shortens the
program; it does not end it.

The program is long only if every widening is charged as a measurement. Most
of what remains is not a measurement.

## Errata — 2026-09-11, swiftgen.go split

[CORRECTED] Citations above name line positions in `swiftgen/swiftgen.go`
that the 2026-09-11 split of that file moved into other files of the same
package. See `docs/specs/swiftgen-split-errata-2026-09-11.md` for the complete mapping
and the status of each cited line range. The original record is preserved
above.
