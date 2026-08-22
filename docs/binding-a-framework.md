# Binding a Swift framework: a rung ladder

This is a working guide for an agent asked to "add bindings for framework X".
It assumes you can read Go and assembly and that you have never seen this
repository before.

The short version: **you do not write bindings. You raise the floor of what the
generator admits, and the bindings fall out.** Every rung below is a property
the generator does not yet have. You close one rung at a time, and the accepted
set grows because the generator got smarter, never because someone hand-wrote a
wrapper.

If you find yourself writing a Go function that calls one specific Swift symbol
by name, stop. That is the failure mode this whole document exists to prevent.

## The invariants

These are not style preferences. A change that violates one is rejected no
matter what it makes work.

- **No cgo.** Generated packages build and test under `CGO_ENABLED=0`.
- **No generated Swift source in the binding path.** Swift may be compiled for
  a *differential test* — a control that tells you what the real compiler does —
  but never as part of what ships.
- **No project-owned dylib.** You call frameworks already on the machine.
- **No `_cdecl` bridge.**
- **No module-specific branch in the ABI engine.** If `swiftcall` or `swiftgen`
  needs to know the name of the framework you are binding, the design is wrong.
  Renaming an isomorphic module must change symbols and identities but not
  eligibility or lowering.

## The loop

    .swiftinterface  →  parse  →  lower  →  Plan  →  emit Go  →  execute
                                    │
                                    └─→ refusal, with a reason

Five stages. Stages 1–4 run on a developer machine; only `execute` ships.

- `swiftinterface` parses Apple's textual interface into declarations, each
  with a stable identity string.
- `swiftgen/shape.go` decides how each type crosses the boundary — registers or
  address, word count, trivial or needing retain/release. **Most refusals happen
  here**, and each names the property it could not establish.
- `swiftcall.Plan` is a framework-neutral data value: target symbol, argument
  placements, hidden arguments, result convention, minimum OS.
- `swiftgen` emits Go source: the plans plus an idiomatic API.
- `swiftcall` executes: a trampoline loads the registers the plan names and
  branches to the resolved symbol.

Generate with:

    swiftgo gen -macos <version> [-arch arm64|arm64e] [-select manifest.json]
      [-imports Module=path,...] [-substitutions subs.json]
      [-valuechains Type,...] <interface> <Module> <library> -o <dir>

`-macos` is required: availability cannot be decided without a target.
`-arch arm64e` is admitted only when explicitly asked for — it adds pointer
authentication, which this project has not measured.

## The ledger is the instrument

Every declaration in a selected interface is **accepted or refused with a
non-empty reason**, and the totals are checked in. The pattern is one ledger
per selected module; today exactly one is checked in, the fixture's
(`swiftgen/testdata/swiftfixture.ledger.json`). Write one with
`swiftgo ledger write -conformance <conformance.json> -o <module>.ledger.json`
and check a later generation against it with `swiftgo ledger check`:

```json
{ "module": "...", "total": 683,
  "declarations": [ { "index": 27, "identity": "...", "verdict": "refused",
                      "reason": "result type NonTrivialValue is a resilient struct; its size is not part of its ABI" } ],
  "reason_histogram": { ... } }
```

**The `reason_histogram` is your work queue.** Sort it descending; the largest
bucket is the rung with the most leverage. That is how you choose what to do
next, not by reading the framework's documentation and guessing what looks
important.

Two hard rules about this file:

- **A denominator changes only through a reviewed parser or input change** —
  never by editing an expected number to match what you observed.
- **Compare accepted sets as element-wise identity lists, never counts.** A
  count is satisfied when one binding is gained and another silently lost. This
  has happened. Print both lists and diff them.

## The universal procedure for one rung

1. **Census first.** Run the generator against the real interface with nothing
   selected. Read the histogram. Do not write code yet.
2. **Pick the cheapest bucket that is not blocked by a lower rung.**
3. **Write the gate before the feature.** State what would prove the property,
   including a negative control that is distinguishable both from success and
   from a crash.
4. **Add a fixture declaration if the shape is not already represented.** Fixture
   changes move the frozen denominator and need owner review — flag it, do not
   just do it.
5. **Implement the lowering.** Expect to hit *several* refusals in sequence;
   see "the refusal chain" below.
6. **Regenerate and diff identity lists.** State gained and lost separately.
7. **Add teeth**: an on-disk mutation that must make your new gate fail, plus a
   null control that must stay green.
8. **Write the record**: what is proved, what is read, what is inferred, what is
   limited, and *what you did not claim*.

---

# The rungs

Each rung states its entry condition, the property to establish, the gate, the
mutation that must redden it, and what it explicitly does not buy you.

## Rung 0 — Census and accounting

**Entry:** a framework name.
**Property:** every public declaration is counted and given a verdict, including
the ones you have no intention of binding.

Build the interface list, run `swiftgo gen`, write the ledger. Bind nothing.

**Gate:** total count is stable across two runs; no declaration has an empty
reason; regeneration is byte-stable.
**Mutation:** delete one declaration from the input; the total must move.
**Does not buy:** a single working call.

This rung feels like nothing and is the most commonly skipped step. Everything
downstream is measured as a delta against it, so an unrun census means no later
claim can be quantified.

## Rung 1 — The scalar free function

**Entry:** rung 0.
**Property:** one Swift function taking and returning integers can be called,
and the answer comes from Swift rather than from the test.

**Gate:** call it with two values whose result cannot be a coincidence (not
`0`, not `1`, not equal operands). Assert the exact value.
**Mutation:** change the addend in the fixture; the gate must fail.
**Does not buy:** anything about memory. Every value here is trivially copyable.

Watch for: the symbol resolving but the *mangling* being wrong, so you called a
different overload. Assert the mangled name you looked up, not just that lookup
succeeded.

## Rung 2 — Aggregates, subwords, packing

**Entry:** rung 1.
**Property:** structs of scalars lower correctly — which fields share a
register, which spill to the stack, how `Bool` and `Int8` pack.

**Gate:** a struct whose field values are distinguishable if any two are
swapped or truncated. Use values that differ in the high byte.
**Mutation:** reorder two fields in the fixture; the gate must fail.
**Does not buy:** non-trivial types. Everything here is still plain bytes.

The classic bug is a test that passes because every field happens to be `1`.

## Rung 3 — Ownership: handles, `Close`, value witness tables

**Entry:** rung 2.
**Property:** a Swift value that owns a reference is copied and destroyed
correctly.

Swift types describe copy/destroy through a **value witness table**, reachable
from the type's metadata at runtime. Read it; do not assume values are bytes.

Build: an owned handle type with an idempotent `Close` that calls the type's
own destroy; Go storage for by-address values, **pinned** for the call so the
collector cannot move it while Swift holds the pointer; a borrowed form that
cannot outlive its owner.

**Gate:** a destroy counter in the fixture. One operation must change it by
**exactly one** — not "more than zero".
**Mutation:** drop the pin; drop the `Close`; double the destroy. Each must
redden a distinct gate.
**Does not buy:** anything about aggregates *containing* other non-trivial
values.

This is the rung where a wrong design survives longest, because leaks and
double-releases both look like passing tests until something faults. If your
only instrument is a balance count, ask what a *negative* balance would look
like — an over-release may fault rather than register.

## Rung 4 — The standard library value vocabulary

**Entry:** rung 3.
**Property:** `String`, `Array`, `Dictionary`, `Set`, `Optional`, and enums
cross correctly in both directions.

Do these as separate slices, not one. Each has its own representation question,
and `String` in particular has small-form and heap-form paths that a short test
string will never exercise.

**Gate:** round-trip with content that breaks naive handling — a string longer
than the small form, an empty collection, a collection of one, a `nil`
optional distinguished from a zero value.
**Mutation:** truncate at the boundary length; the gate must fail.
**Does not buy:** payload enums with non-trivial payloads (rung 7).

## Rung 5 — Receivers

**Entry:** rung 3.
**Property:** instance methods, initializers, accessors, and static methods
dispatch to the right entity.

Swift passes the receiver in its own register, separate from the arguments.
Initializers, class methods and metatype calls each differ.

**Gate:** two instances with different state must produce different answers
from the same method. A single-instance test cannot detect a receiver that is
ignored.
**Mutation:** pass the wrong register; pass a second instance; the gate must
fail.
**Does not buy:** non-final class dispatch, which stays refused — it depends on
vtable offsets that are not a stable contract.

## Rung 6 — `throws` and `inout`

**Entry:** rung 5.
**Property:** errors surface as Go errors and are released exactly once;
`inout` writes back exactly once.

Throwing functions designate a register: zero on success, the error otherwise.

**Gate:** both branches. A throwing test that only ever succeeds proves the
happy path and nothing about the error register. For `inout`, assert the
written-back value *and* the destroy count of what was replaced.
**Mutation:** clear the error register unconditionally; write back twice.
**Does not buy:** typed throws or error existentials beyond what you measured.

## Rung 7 — Opaque and resilient values

**Entry:** rungs 3 and 6.
**Property:** a type whose size is *not part of its ABI* can still be
constructed, passed, and observed.

A resilient struct has no public field layout. You cannot lay it out; you can
recognize it from its declaration and travel by address into storage Swift
initialized. The route is: construct through its **bound initializer**, observe
through its **accessors**, never from a field layout.

**Gate:** a destroy count through a full construct → mutate → observe → close
cycle.
**Mutation:** loosen the layout rule alone and confirm it is *inert* — it should
change no accepted identity. That is the signal that you need the initializer
route rather than a layout relaxation.
**Does not buy:** frozen structs' strict rule, which must stay strict.

## Rung 8 — Generics, existentials, key paths

**Entry:** rungs 4 and 5.
**Property:** hidden arguments are computed and passed in the right order.

A generic call carries extra arguments the source does not show: pointers to
**type metadata**, and to **witness tables** describing how a type performs a
protocol's requirements. Get the count or order wrong and you will often still
get an answer — the wrong one.

**Gate:** the same generic function at two different type arguments, producing
answers only correct metadata could produce. Assert the metadata pointer's
identity against a runtime lookup, not merely that it is non-null.
**Mutation:** swap two hidden arguments; drop the last one.
**Does not buy:** parameter packs and variadic generics, which stay refused
until their ABI is measured.

## Rung 9 — Closures out, callbacks back

**Entry:** rungs 5 and 8.
**Property:** Go functions can be called by Swift, including later and from
threads Go did not create.

Non-escaping is the easy half. Escaping needs a registry so the Go side stays
alive and reachable, and callbacks may arrive on a foreign thread.

**Gate:** reentry (Swift calls Go which calls Swift), a callback on a thread
Swift created, and a **panic in Go contained** rather than unwinding into Swift
frames.
**Mutation:** remove the registry entry early; return from the Go side without
the containment; each must redden its own gate.
**Does not buy:** Objective-C blocks — a block is one word, not two, and the
runtime does its own counting. The *shape* generalizes; the mechanism does not.

## Rung 10 — Objective-C surface

**Entry:** rung 9.
**Property:** selector sends, capturing blocks, and Go-backed classes.

Much of the system is Objective-C underneath. Selector sends are the easy rung;
capturing blocks need the layout measured; realizing a Go-backed class that
Objective-C will message is the hard end.

**Gate:** derive the selector **from the declaration**, never echo a literal
spelling into the test. A labeled requirement must produce colons.
**Mutation:** admit a labeled requirement while the arity refusal is still
narrow — you should get a selector with no colons in it, and something must
catch that.
**Does not buy:** delegate class *generation*; realizing one at runtime is a
different claim from emitting one.

## Rung 11 — Async

**Entry:** rung 9.
**Property:** a Swift `async` function's completion is delivered to Go without
taking over the global executor and without a custom adapter.

**Gate:** ordering, and valid reentry. Assert the value *and* which thread it
arrived on.
**Does not buy:** actors and main-actor isolation, which are their own rung and
need main-thread pump integration.

## Rung 12 — Creating Swift types

**Entry:** rungs 7 and 8, and an explicit owner authorization. Read the
contract's "cannot" table before starting.

**Property:** a protocol conformance that no Swift compiler produced is
accepted by the Swift runtime and dispatches into Go.

Two distinct stages, and conflating them is the main hazard:

- **Runtime construction** — build the record in memory, register it, watch
  Swift use it. This is *diagnosis*. It proves the layout is right.
- **Static emission** — lay the record down in the binary at build time, with
  relative pointers resolved by the linker and absolute ones rebased by the
  loader. This is the *product*, because a generator ships object files.

**Gate:** three separate properties, each with its own mutation — **placement**
(which section it lands in), **relocation** (the words resolve to the right
targets after slide), and **scope** (the symbol is object-local, so two copies
in one image cannot collide).
**Mutation:** move the descriptor delta by four bytes; drop the read-only
attribute; give the symbol process-wide scope.
**Does not buy:** automatic discovery. Go's linker folds a custom section from a
host object into ordinary read-only data, so registration is explicit. Say
"statically emitted, explicitly registered, dispatched" — not "indistinguishable
from compiler output".

## Rung 13 — Framework closure

**Entry:** whichever of 1–12 the framework's histogram actually required.

**Property:** the framework is *finished* in the only sense that means anything —
every declaration accounted for, the accepted set stable across regeneration,
and the refusals each carrying a reason you would defend.

Build: a checked-in selection manifest for the public surface (unselected
declarations stay counted and refused as `not selected`; selection never removes
them from the denominator); minimum-OS enforcement at `Open` as well as at
generation; the generated API contract — import performs no image load, `Open`
returns errors, owned values have idempotent `Close`.

**Gate:** the same generation reproduced from recorded inputs alone. If you
cannot regenerate byte-identically from what is checked in, you do not have a
binding; you have an artifact.
**Does not buy:** a release. That needs a second runtime row on different
hardware, and every gate passing on both.

---

## The refusal chain

Expect this, because it will otherwise read as failure:

> **A refusal removed does not reveal a binding. It reveals the next refusal.**

One slice widening a single admission hit four refusals in order, and two of
them were unreachable dead code until the first was lifted. Budget a widening
for more than the widening.

Related, and equally load-bearing:

> **A type can have a handle and no shape.**

The admission gates use different criteria — one admits a nominal type on having
a bound initializer, another on having layable fields. A type can therefore have
a working constructor and accessors while having no shape at all. Two refusals
for the same type can sit in one generated file with neither pointing at the
other.

## Evidence discipline

Tag every technical claim: `[PROVED]`, `[READ]`, `[INFERRED]`, `[LIMIT]`. An
untagged claim is treated as unsupported.

- A **skip is not a pass.** A build error is **not** a caught mutation.
- A verdict must be a **conjunction, never a disjunction.** A gate that accepts
  either of two markers can fire a different one on each run and prove nothing.
- An **abort-only control is passed by a runtime that rejects everything.** Give
  it an in-bounds negative twin.
- A **deleted expectation is a refutation.** When a prediction turns out wrong,
  keep the wrong prediction in the record beside what refuted it. Never edit the
  expected value to match the observation.
- **Age plus determinism is not a mechanism.** Before dating a regression from
  history, find the co-factor and settle it by running the old commit in a
  scratch worktree.
- **Re-derive every cited line number.** Finding the text nearby proves nothing.
- **"Landed" requires a commit hash that is an ancestor of HEAD.**

## Anti-patterns

| Pattern | Why it is wrong |
| --- | --- |
| Hand-writing a wrapper for one symbol | It is not a binding, it drifts, and it hides the rung that would have generated it |
| A special case naming the framework in `swiftcall` or `swiftgen` | Violates the no-module-exceptions invariant; the next framework re-pays the cost |
| Growing the accepted count without diffing identities | A gain and a silent loss look identical in a count |
| Editing an expected number to match output | That is what a reviewed input change is for |
| Deleting a test that started failing | It is evidence; keep it and record the refutation |
| Claiming a framework "works" from one call | State the ratio against the census, always |
| Treating a probe result as a generator capability | The probe constructs; the generator emits. Different claims |
| Widening an admission without re-running the null control | Teeth prove the gate fails when it should; controls prove it passes when it should |

## When to stop and ask

- The work needs something the four invariants forbid.
- A fixture change would move the frozen denominator.
- Closing a row would require rewording the row.
- Two documents state a denominator differently — that is an owner statement,
  not a reconciliation you perform from the numbers.

Otherwise keep going, close the rung fully, and when you report, say plainly
what you did **not** claim. That section is where the next slice comes from.
