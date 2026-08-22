# swiftgo: next steps

> **Historical handoff.** This file records the state at `810452a`; its “next”
> sections are not the current roadmap. Use
> [`docs/specs/generic-interop-roadmap-2026-08-14.md`](specs/generic-interop-roadmap-2026-08-14.md) for current status and
> ordering. Retain this file for the measurements and reasoning it records.

Handoff document. Written 2026-08-07 at `810452a`. If HEAD has moved a long way
past that, treat the state section as a claim to re-verify rather than a fact.

This is written for an agent picking the project up cold. Read
`docs/specs/spec.md` first — this document assumes it.

---

## 0. The one constraint that decides everything

**No compiled Swift shim is permitted on the call path.** Go calls the Swift
dylib's own exported symbols directly, or the shape is refused. This is not a
performance preference; it is the project's reason to exist. Every "just write a
tiny Swift wrapper" idea is already ruled out, including the clever ones —
`@_cdecl` was investigated and rejected (`spec.md`, and see §5 below).

The second constraint follows from the first. **A symbol you mangled is a
candidate, never a fact.** It must resolve against the real image before
anything is generated for it. A mangler can produce a well-formed symbol that
names a *different declaration*; that is not a hypothetical, it is why the first
function mangler was deleted in `c4a175f`.

## 1. Where the project actually is

Working, measured, and gated by tests:

- **`swiftinterface`** parses a `.swiftinterface` and assigns one of ~30
  verdicts. Only `direct` is bindable; everything else is a refusal that names
  its reason.
- **`swiftmangle`** mangles function symbols (`function.go`) and property
  accessor symbols (`accessor.go`), each gated on **string equality against the
  compiler's own `nm` output** — not a demangler round trip.
- **`swiftcall`** makes the call: `self` in `x20`, `x21` zeroed and read back,
  integer arguments in `x0`–`x7`, floats and vectors in `v0`–`v7`, spilling to
  the stack beyond either, with `v0`–`v3` read back as a result.
- **`swiftruntime`** locates a conformance at run time and calls witnesses.
- **`swiftgen`** generates real Go and verifies it differentially against
  Swift.

**What a user can actually do today, stated without varnish:** generate
bindings for top-level functions whose parameters and result are all
`Swift.Int` or `Swift.Bool`, with at most seven parameters, returning a value.
Against the fixture that is **10 bound, 210 refused**. Against the system
CryptoKit and CoreML frameworks it is **nothing bound at all** — 479 and 383
declarations, every one refused.

That zero is the honest baseline. Do not let it drift out of the README or the
spec: it is the number that says what is left to do.

### SwiftUI direct-call probe verdict

The dated E0–E6 reports in `docs/specs/swiftui-e*-2026-08-07.md` establish a
real direct-call path through `SwiftUICore`: framework load, runtime
conformance lookup, `AnyView.init`, `Text`, opaque-result metadata, and direct
`padding`, `opacity`, and `offset` all have controlled probes. The E4 census
finds 96 exact selected operation symbols in `SwiftUICore.tbd` among 181 flat
bridge wrappers; that is an export denominator, not a claim that all 96 have
their full ABI and dependency closure measured. `disabled` is ABI smoke only.

E4 now has ten semantic direct-wrapper render controls. E5 proves a no-capture
callback, a fixture-owned escaping closure with a nonnil captured context, a
Go-supplied generic Int-result closure, and direct one-child `VStack`
construction. T1 extends that to direct `TupleView` builder construction at
arities 2, 3 and 10, and T7 adds 56 conditional nested wrappers by selecting
an erased `AnyView` payload (the same-type conditional discriminator is inert
in rendering), making 191/299 wrappers (63.9%) structurally reachable. T8
refuses the remaining 23 dynamic wrappers because
`ForEach` needs a compiler-generated generic reabstraction closure; the
individual operation ABI lowerings are still incomplete. T3 refuses
escaping SwiftUI event callbacks under the no-shim rule, and T4 refuses state
invalidation pending a graph-host path. E6 proves the direct-root to
bridge-retention handoff with a real no-retain mutation. The bridge is not
replaceable yet.

## 2. How this project works, and why

These are not style preferences. Each was bought with a failure.

**Measure, do not reason.** Every claim in `docs/specs/` is tagged `[PROVED]`
(executed and observed), `[READ]` (cite file:line) or `[INFERRED]` (from a
stated premise). Follow the convention exactly. An untagged claim is treated as
unsupported. Reasoning from the Swift sources is worth much less than running
the thing: the four grammar errors in the first function mangler were all found
by the compiler disagreeing, not by reading the mangling grammar.

**Mutation-test everything, and verify the mutation landed.** A test that has
not been mutation-checked is not known to have teeth. Break the code the test
covers, confirm RED, restore. **Before believing a survivor, `grep` the file to
confirm the mutation is actually on disk.** A botched edit that never applied
makes an untested guard look tested — this has burned the project more than
once. Record surviving mutations in place with the reason, so nobody retries
them as though new.

Recent evidence that this is not ceremony: of the witness tests written on
2026-08-07, **three were toothless when first written and mutation found all
three**. One passed because every witness forwarded to a concrete method and
read neither trailing word. One timed a pre-warmed cache and reported the hit as
a cold lookup. One passed because nothing had loaded the library under test.
All three read as evidence until mutated.

**Never `git checkout --` to revert a mutation.** It destroys uncommitted work
next to it. Copy to `~/tmp/claude-tmp/` first and restore from there.

**Refuse rather than guess.** Every unsupported shape must be an error at
generation time, never a plausible call. `spec.md` §3.2 is the governing rule: a
call that merely does not crash is worthless evidence. This is why a `Void`
function is refused even though it is callable — nothing it returns can be
compared against Swift.

**Scratch files go in `~/tmp/claude-tmp/`, not `/tmp`** (swept nightly by
macOS). Do not commit; leave work in the tree for review. Never `git add
internal/nlmaudit`.

## 3. The next piece of work: widen the generator

This is the highest-value thing available, and it is unblocked. The generator
binds `Int` and `Bool` top-level functions; three tiers of measured convention
are sitting unused. Do them **one at a time, each with its own differential
gate**. Resist wiring all three at once — each carries its own refusal surface,
and a bug in one is invisible if three land together.

Every tier below must extend `TestDifferentialCatchesAWrongBinding` with
mutations *specific to that tier*. A tier whose harness cannot detect a wrong
binding has not landed, whatever the tests say.

### Tier 1 — instance methods on structs (start here)

The smallest real widening. `self` goes in `x20`; `swiftmangle.MangleFunc`
already takes `Nominal` and `NominalKind`.

The trap is `self` passing, and `accessor-calls-2026-08-07.md` measured it:
**resilience decides, size does not.** A non-`@frozen` struct under library
evolution passes `self` as an *address* in `x20` at every width, down to one
word. Only for a `@frozen` struct does size matter, and there the small case
does not use the self register at all — `self` is *exploded into `x0` onwards*.
Refuse `@frozen` initially; bind the resilient case, which is the common one for
a system framework.

Mutation to add: pass `self` by value where the address is required.

### Tier 2 — property accessors

`swiftmangle/accessor.go` mangles `vg`/`vs`/`vM`/`vr`; the getter and setter
were called and the setter round-trips.

Bind **getters and setters only**. `modify` is not expressible by `swiftcall`
and `accessor-calls-2026-08-07.md` states what would be required — do not
attempt a partial version that appears to work.

Fork on **`final`-or-struct versus non-`final` class**, which is the axis that
changes the call. Do *not* fork on stored versus computed: under library
evolution both export the same getter, setter and `modify` set, so there is no
offset a caller may use either way. That reasoning was falsified on 2026-08-07;
if you find it anywhere still, delete it.

Mutation to add: call the getter symbol for a different property of the same
type.

### Tier 3 — protocol requirements through witness tables

Fully measured end to end by `conformance-lookup-2026-08-07.md`. Locate the
table with `swift_conformsToProtocol2`, compute the index from the `TL` and `Tq`
symbols, call the witness.

Two things that must be in the generated code, not just understood:

- **The index must be computed at run time, every time.** Requirement order is a
  source-order property of the protocol; it moves when the protocol's owner
  edits it, with **no symbol change to notice**. A literal index — even a
  correct one — throws away exactly the resilience that makes this route viable.
  The constant `1` as an expected value in a *test* is an assertion; the same
  constant in generated code is a defect.
- **`Self` metadata and the `Self` witness table are TRAILING.** They follow the
  formal arguments. In the nullary case they land in `x0`/`x1` by coincidence,
  which is why the wrong rule survives a nullary-only test. Any test for this
  tier must include a requirement *with arguments*.

Mutation to add: emit a literal index; put the trailing words first.

## 4. Open questions, ranked

Highest value first. Each is a real gap, not a nicety.

1. **`String` and `Array` construction and extraction.** The single biggest
   reason CryptoKit binds nothing — its API is full of them. `swiftstring` and
   `swiftarray` exist; `stdlib-types.md` has the measurements and the honest
   gaps. Task #25 (large and bridged strings) is still open.
2. **Float and vector arguments — a classifier gap, not a lowering one.**
   `swiftcall` already lowers `KindFloat` and `KindVector` through `v0`–`v7`
   with stack spill and reads back `v0`–`v3`, differentially tested against a
   compiled fixture. What is missing is the connection: `Classify` still
   refuses a float parameter as `unsupported-type` on the type name. Wiring
   those together is small and well defined. `abi-shapes.md` §8 asserted the
   opposite until 2026-08-07 and was stale, which is worth remembering — check
   the code before believing a spec that says something is unimplemented.
3. **The direct-return limit for non-`Int` results.** Bisected at four words for
   all-`Int`. A mixed integer/floating-point aggregate follows different rules
   and was never asked about.
4. **`throws`.** `error-existential-2026-08-07.md` proved a thrown error is
   fully openable from Go with no shim, and the verdict is currently a *policy*
   refusal about ownership, not a capability gap. Revisit deliberately.
5. **Class dispatch.** Non-`final` methods need class metadata and a vtable
   slot. `dispatch.md` §2 has the slot arithmetic; nothing has called one.
6. **arm64e.** Signed pointers everywhere; nothing measured. Whole-project gap.
7. **Cross-image conformances** — a conformance declared in image A for a type
   in image B. Everything measured so far is one type, one protocol, one dylib.
8. **Relative witness tables.** `witness-index-2026-08-07.md` §4: the index
   arithmetic survives but the *load* differs, and nothing at run time announces
   which mode a dylib was built in. There is a stdlib tripwire test; if it ever
   goes red, this becomes urgent.

## 5. Things already settled — do not re-litigate

Each of these cost real time. If you find yourself about to investigate one,
read the cited document instead.

- **`@_cdecl` is not an escape from the no-shim rule.** It still requires
  compiling Swift, and its type legality rules reject `String`, `Array`,
  classes and existentials anyway. It also emits *two* symbols, which is a live
  `ambiguous-entry` case.
- **`@inlinable` is not `@_alwaysEmitIntoClient`.** 720 of 951 `@inlinable`
  stdlib declarations have an exported symbol and 716 of 716 resolved; the AEIC
  rate is 0. See `inlinable-linkage-2026-08-07.md`. The `@inlinable` refusal is
  a *tooling* statement with an expiry date, not a linkage fact.
- **A `.swiftinterface` does distinguish stored from computed properties**, and
  it does not matter (§3, Tier 2). See `property-accessors-2026-08-07.md`.
- **A generic type's conformance is not instantiated per type argument.**
  `Box<Int>` and `Box<String>` share the emitted `WP` table. Only a
  *conditional* conformance is instantiated — and it has no `WP` symbol at all,
  which is the real reason `swift_conformsToProtocol2` is required rather than
  convenient.
- **`swiftcall` can express `swifterror` in `x21`.** An earlier spec said it
  could not; that was asserted from reading, and it is false.
- **The `WitnessTableFirstRequirementOffset` (= 1) bias must NOT be added** when
  working from the `TL` symbol. The runtime adds it because it counts from the
  requirements array; `TL` already names the table base. Adding it again lands
  on a word that is not a witness and crashes.
- **`swiftcall.Call`'s `arguments` count is validated, never used.** The
  trampoline loads `x0`–`x7` unconditionally. Zero the words a callee must not
  see; do not shorten the count. A mutation of that count survives, and that is
  recorded in the test rather than treated as a hole.

## 6. Using NotebookLM

There is a notebook (`d8b61635-8ffd-4da7-97d2-6d2359e4a308`) holding the Swift
and Go sources plus this repo, synced with `nlm sync`. It is genuinely useful
for finding *where* something lives in a large codebase.

Its failure mode is specific and worth knowing: **it gets facts right and
attaches them to wrong file:line citations**, which is expensive because a wrong
citation looks verifiable. It has also fabricated a quotation outright. Most
recently it gave a self-contradicting answer about the witness convention —
claiming `Self` metadata was both a leading parameter in `x0` *and* a trailing
one pushed to `x2`. The trailing half was right.

Treat every answer as a lead. **Re-sync before asking** (the repo changes
fast), scope questions with `--source-match`, and settle anything load-bearing
by executing it. Where a claim cannot be executed, mark it unverified in the
spec rather than promoting it to measured — there are two such marks in
`conformance-lookup-2026-08-07.md` and they should stay until someone closes
them.

## 7. Conventions

- Go style follows Russ Cox: minimal interfaces, `fmt.Errorf("action: %w", err)`,
  no panics in APIs, table-driven tests, doc comments per
  <https://go.dev/doc/comment>.
- Commits are golang-project style: a ≤50-character summary, a blank line, then
  a body explaining *why*. Atomic — stage related changes only. Never annotate a
  commit as machine-generated.
- New measurement work goes in `docs/specs/<topic>-<date>.md` with the
  `[PROVED]`/`[READ]`/`[INFERRED]` tagging, a short VERDICT at the top, and a
  **"still unmeasured"** section at the bottom. That last section is not
  optional. It is the part a future agent needs most, and the part most likely
  to be quietly dropped.
