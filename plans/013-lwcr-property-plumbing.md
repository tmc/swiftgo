# Plan 013: Plumb enclosing-type nominal kinds; bind a stored `let`

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to the
> next step. If anything in the "STOP conditions" section occurs, stop and
> report — do not improvise. When done, update the status row for this plan in
> `plans/README.md`.
>
> **Drift check (run first)**:
> `git diff --stat 70bc4df..HEAD -- swiftmangle/ swiftgen/swiftgen.go`
> On any change, compare every "Current state" excerpt below against the live
> code before proceeding; on a mismatch, treat it as a STOP condition. Every
> excerpt here was read out of the tree at `70bc4df` and cited by `file:line`;
> a line that has moved is drift, and a line whose *content* differs is a
> STOP.

## Status

- **Priority**: P1
- **Status**: IN PROGRESS — owner authorized 2026-08-22 after live-tree drift
  reconciliation. The fixture and LWCR execution proofs pass. CryptoKit's two
  gained rows exposed a separate sample-domain STOP: its initializer requires
  a multiple of eight, while the generic differential supplies only values
  outside that domain. Frozen CryptoKit expectations remain unchanged pending
  the owner's sample-policy decision.
- **Effort**: S
- **Risk**: MEDIUM (Step 4 moves 6 fixture refusal reasons, 2 retrodiction
  constants and the committed CryptoKit package — all pre-registered there).
  Revised down slightly 2026-08-21: the slice *replaces* today's incidental
  protection against a bogus setter with a modelled one — see Current state
  item 5
- **Depends on**: none (but Step 4 regenerates the committed `internal/cryptokit`
  package, which is plan 007's drift-gate territory — coordinate)
- **Category**: bug / capability plumbing
- **Planned at**: commit `70bc4df`, 2026-08-21
- **Evidence**: `docs/specs/yield-chain-2026-08-21.md` (the measurement that
  produced this plan, including the correction that resized it from L to S)

## Why this matters

`docs/specs/yield-chain-2026-08-21.md` measured the refusal chain in front of
three real LightweightCodeRequirements declarations. Chain A —
`ProcessCodeSigningFlags.ValueSet.rawValue.getter` — was first written up as
terminating at the symbol mangler, an **L**, on the strength of a grep that
appeared to show `swiftmangle` had no word-substitution code. **That grep was
truncated and the conclusion was wrong.** Word substitution and nested nominal
contexts are both implemented and both correct. What is missing is that four
call sites do not pass the mangler the enclosing type's nominal kind, which the
mangler requires and which `swiftgen` already computes.

With that plumbing plus one adjacent fix, the record measured LWCR going from
**0 accepted to 4 accepted** — the framework's first non-zero. This plan lands
that work.

**Read the next paragraph before quoting any number from this plan.**

The measured result is an **acceptance** result and nothing more. "The
generator accepted 4 declarations" and "4 bindings work" are different facts,
and the second one is **unevidenced**. In the measurement worktree, package
emission after acceptance failed:

```
swiftgo: format generated package lightweightcoderequirements: 44:45: expected ';', found uintptr (and 10 more errors)
```

Nothing was executed against LightweightCodeRequirements. `go/format` failing
on the emitted file is the **first known obstacle and not necessarily the last**
— emission is the half this plan's evidence has not touched. Accordingly the
Done criteria below require a binding that **executes against the real
framework**, not a conformance count. If the executor reaches "4 accepted" and
stops, the plan is not done; it is at its halfway point, and the emission
failure is Step 6's problem to diagnose.

## Current state

All five defects, read out of `70bc4df`:

1. `swiftmangle/swiftmangle.go:110-124` — `encodeNominal`, the sole path behind
   `MangleMetadataAccessor` and `MangleMetadataSymbol`, builds the type
   directly instead of parsing it:

   ```go
   s := newSymbol(nil)
   if err := s.appendNominalDecl(stype{module: module, name: typeName}, kind, "ty:"+module+"."+typeName); err != nil {
   ```

   A nested spelling such as `"ProcessCodeSigningFlags.ValueSet"` stays one
   flat identifier; because it contains `.`, the identifier encoder falls
   through to punycode. The parser it should use is
   `swiftmangle/symbol.go:503` `nominalType`, which already splits
   `"Outer.Inner"` into `stype{nest, name}`.

2. `swiftmangle/swiftmangle.go:128` `MangleMetadataAccessor` and `:137`
   `MangleMetadataSymbol` take `(module, typeName string, kind Nominal)` — no
   parameter for the enclosing types' kinds, which
   `swiftmangle/symbol.go:1063` requires:

   ```go
   pkind, ok := s.kinds[parent.String()]
   if !ok {
       return fmt.Errorf("enclosing type %q needs a nominal kind", parent.String())
   }
   ```

   `newSymbol` (`swiftmangle/symbol.go:69-79`) keys that table
   **fully-qualified** (`"Module.Outer"`), not by bare name.

3. `swiftmangle/accessor.go:45-46` — `Property` has `Nominal`/`NominalKind`
   and **no `TypeKinds` field**, and `manglePropertyBase` calls
   `swiftmangle/accessor.go:137` `s := newSymbol(nil)`. Contrast
   `Func.TypeKinds` (`swiftmangle/function.go:120-125`) and `Init.TypeKinds`
   (`swiftmangle/function.go:556-558`), which exist and work.

4. `swiftgen` never supplies the kinds at any of its four mangling call sites
   — `swiftgen/swiftgen.go:2523` (metadata), `:2533` and `:2876`
   (initializers), `:2984` and `:2996` (property get/set) — although
   `Generator.nominalKind` (`swiftgen/swiftgen.go:2110-2130`) already resolves
   nested names spelled `"Outer.Inner"`.

5. `swiftgen/swiftgen.go:2972` — a stored `let` is read as settable:

   ```go
   hasGetter, hasSetter := len(d.Accessors) == 0, len(d.Accessors) == 0
   ```

   Both sides are the identical expression. A `public let` prints no accessor
   block, so the empty list is read as "get **and** set", the generator asks
   the mangler for a `…vs` symbol, and the probe fails because a `let` has no
   setter.

   **An empty accessor list does not mean get-only.** It means *stored*, and a
   stored `var` genuinely has a setter. The fact that separates them is
   `swiftinterface.Decl.IsLet`, which already exists
   (`swiftinterface/swiftinterface.go:277-284`) and which the classifier
   already uses for exactly this reason
   (`swiftinterface/swiftinterface.go:2323-2327`: *"the absence is read through
   IsLet rather than through the empty slice, which a stored var also
   produces"*). The correct predicate is therefore
   `len(d.Accessors) == 0 && !d.IsLet`, **not** a bare `false`. No
   `swiftinterface` change is needed; the field is there and unused here.

   This is better read as a class of defect than as a bug: **the project had
   already paid for this knowledge in one layer and not propagated it.** The
   classifier learned the trap, wrote the distinction down at the site, and
   `swiftgen` two packages away kept reading the empty slice as a fact.
   Nothing systematically carries a hard-won distinction across that boundary.

   This is the one change in this plan whose blast radius is every module, not
   just LWCR — see Step 4.

   **Today's protection against a bogus setter is INCIDENTAL IN DESIGN BUT
   ROBUST IN EFFECT, it sits DOWNSTREAM of this line, and Step 4 replaces it
   with a modelled one.** (The robustness and the STOP condition it implies are
   in "STOP conditions"; this item records the mechanism.) `settableIntProperty`
   (`swiftgen/emit_lifetime.go`) carries a "CAUTION, unresolved" note observing
   that `HasSetter` derives from an empty accessor block, that a `let` prints
   none either, and that the fixture's `public let` Int properties nevertheless
   emit zero `Set` methods — with the mechanism explicitly marked an
   *explanation rather than a measurement*. It is now measured, and the
   explanation was in the wrong place:

   A `public let` Int property does not emit zero `Set` methods because
   something filters the setter. **It emits nothing at all — the whole property
   is refused, getter included, before `settableIntProperty` is ever
   consulted.** The chain, observed by instrumenting `propertyBinding`:

   > empty accessor list → `hasSetter` true → a `…vs` setter symbol is mangled
   > → `g.Probe(setter) != nil`, because a `let` has no setter symbol →
   > `return PropertyBinding{}, false` → the declaration is refused with
   > `"property accessor is unresolved or unsupported"`.

   So the thing protecting the generator today is **the symbol probe at
   generation time — the linker's opinion, not the model's**. [PROVED]

   Witness, from the frozen ledger (`swiftgen/testdata/swiftfixture.ledger.json`):
   that refusal bucket has exactly **30** members and they are the `let`s —
   index 36 `SimpleEnum.rawValue.getter`, 57 `SwiftarrayxTracker.id.getter`
   (`public let id: Int`, `internal/fixture/fixture.swift:224`), 87
   `SwifterrorxNativeError.code.getter`, 146 `AccF1.a.getter`, 149/150
   `AccF2.a/b.getter`, and so on.

   **This lowers the slice's risk rather than raising it.** After
   `len(d.Accessors) == 0 && !d.IsLet`, a `let` is get-only *in the model*: the
   setter is never mangled, the probe is never consulted, and the property
   binds as a getter instead of being refused outright. Step 4's measured
   30 → 24 movement and index 57 flipping refused → accepted are **the same
   fact seen from two sides**. The CAUTION's "unresolved" is resolved *by* the
   change it cautions about.

   **If anyone pins the current behaviour, mind the wording.** "A `let` emits
   no `Set` method" is true today only because the property emits nothing, so
   that phrasing would **survive Step 4 while describing a different
   mechanism** — technically true, silently obsolete, no longer witnessing what
   it was written for. "A `let` property is refused with `property accessor is
   unresolved or unsupported`" goes red at Step 4 and forces the update. Prefer
   the second: name the mutation the pin must redden on.

**Ground truth for the whole plan** (`.tbd`, `[PROVED]`):

```
$s27LightweightCodeRequirements07ProcessB12SigningFlagsV8ValueSetVMa                        metadata accessor
$s27LightweightCodeRequirements07ProcessB12SigningFlagsV8ValueSetV03rawG0AEs5Int64V_tcfC    init(rawValue:)
$s27LightweightCodeRequirements07ProcessB12SigningFlagsV8ValueSetV03rawG0s5Int64Vvg         rawValue getter
```

Note the discriminator: the Process variant is `07ProcessB12…03rawG0…`. The
OnDisk variant is `06OnDiskB12…03rawH0…`. The first draft of the evidence
record confused the two; do not copy a symbol from prose, re-derive it from the
`.tbd`.

## Commands you will need

| Purpose | Command | Expected on success |
|---------|---------|---------------------|
| Ground-truth symbols | `grep -o '\$s27LightweightCodeRequirements[A-Za-z0-9_]*' "$SDK/System/Library/Frameworks/LightweightCodeRequirements.framework/Versions/A/LightweightCodeRequirements.tbd"` | the three symbols above |
| Replay/ledger gate | `go test -count=1 -timeout 90m ./swiftgen/ -run TestB0LedgerGate` | ok, or RED naming exactly one index (Step 4) |
| Full suite | `go test -count=1 -timeout 90m ./swiftgen/ ./swiftinterface/ ./swiftmangle/` | ok |
| Regenerate ledger | `go run ./cmd/swiftgo ledger write -conformance <path> -o swiftgen/testdata/swiftfixture.ledger.json` | one-line diff (Step 4) |
| LWCR generation | `go run ./cmd/swiftgo gen -macos 26.0 -arch arm64e "$LWCR_IFACE" LightweightCodeRequirements /System/Library/Frameworks/LightweightCodeRequirements.framework/LightweightCodeRequirements -o <dir>` | `4 accepted, 195 refused` |

`$SDK` is
`/Applications/Xcode.app/Contents/Developer/Platforms/MacOSX.platform/Developer/SDKs/MacOSX.sdk`;
`$LWCR_IFACE` is that SDK's
`…/LightweightCodeRequirements.swiftmodule/arm64e-apple-macos.swiftinterface`.
`-arch arm64e` is required — the SDK ships no arm64 slice — and is an
accounting flag, not a claim that the call path is measured under pointer
authentication.

## Scope

**In scope**:
- `swiftmangle`: a `TypeKinds` field on `Property`; a kinds argument on the two
  metadata manglers; `encodeNominal` routed through `nominalType`.
- `swiftgen`: pass `Generator.nominalKind`'s table at the four call sites; the
  `hasSetter` fix.
- A new test that mangles the three LWCR symbols and compares byte-for-byte
  against the `.tbd` (Step 1).
- Regenerating `swiftgen/testdata/swiftfixture.ledger.json` — **only** if the
  diff is exactly the pre-registered one (Step 4).
- Whatever emission fix Step 6 turns out to need, in `swiftgen` only.

**Out of scope**:
- Any change to `swiftinterface` classification.
- Widening the property result vocabulary beyond what Step 5 needs, chasing the
  `metatype-self` bucket, or anything on chains B and C from the evidence
  record. Those are terminal for other reasons and are not this slice.
- Per-framework selection manifests / `-receiverinit` (the evidence record
  ranks that second; it is a separate plan).
- Amending `docs/specs/generic-interop-roadmap-2026-08-14.md`. Nothing needs
  amending under this verdict.
- Editing any existing file under `docs/specs/`.

## Git workflow

- Current branch. Stage nothing and commit nothing unless separately
  instructed. Any exploratory mutation goes in a `git worktree`, never in the
  DEV tree; never `git checkout -- <file>` to revert one, and never
  `git clean` or `git stash`.

## Steps

### Step 0: PREREQUISITE — restore the setter-presence detector — ✅ SATISFIED 2026-08-21

**Done, and observed red — not merely written.** The detector landed as
`swiftgen/emit_lifetime_darwin_test.go`:
`TestLifetimeSuitesAreEmittedForTheFixture` (`:60`) and
`TestFixtureSelectionIsTheExpectedOne` (`:117`).

Mutation-proven with the **exact row-7 mutation** — `PropertyBinding{HasSetter:
false}` — run against the whole `swiftgen` package:

```
--- FAIL: TestLifetimeSuitesAreEmittedForTheFixture/property_setter_suite
--- FAIL: .../setter_suite_still_asserts_the_computed_expectation
--- FAIL: TestFixtureSelectionIsTheExpectedOne
(nothing else in the package fails)
```

The silence was **confirmed rather than inferred**: with that mutation applied
the generated package **compiles cleanly** and `TestReceiverPropertySetters`
appears **zero times** in the emitted output. The old loud compile error is
demonstrably gone, and the new detector is demonstrably the only thing that
fires. Before this landed, the property-setter tooth had *no* detector at all.

Two additions beyond bare presence, each closing a residual raised while this
plan was written:

- **`want 165` must still appear.** A predicate regressing to a *stored*
  property would still emit a suite with the same name; only the expectation
  distinguishes them.
- **`TestFixtureSelectionIsTheExpectedOne` pins which receivers are chosen** —
  `AccS1.Weighted`, `AccClass`+counter, `AccComputed.V`, `AccCoro.Storage` —
  and asserts `IsComputed` true on the computed half and false on the stored
  half (`:143`, `:154`). **This closes the `AccCoro` narrow-foothold risk** in
  the Maintenance notes: a silent retargeting now shows up as a diff instead of
  a green run.

Row 7 of the Step 4 table is **no longer UNBACKED**. The rest of this section is
kept for the audit trail.

---

**(Original prerequisite text.)** Step 4's safety rests on a
detector that can no longer catch the mutation it existed for.

Be precise about what is broken: the instrument still **exists** — the suite is
emitted today against `AccCoro` — but it can no longer **catch its target**.
Those are different questions and only the second decides whether Step 4 is
safe. See the Maintenance note for the full trace; the short form is that a
wrongly-deleted setter now *deselects* the suite instead of breaking its
compilation, and "emitted" and "setter missing" are mutually exclusive by
construction under capability gating.

`TestReceiverPropertySetters` is selected by `settersReceivers`
(`swiftgen/emit_lifetime.go:258`), which needs a receiver with a settable
**stored** `Int` property and returns `false` — emitting no suite at all — when
it finds none. Step 4 changes exactly which stored properties are settable. So
if Step 4 is done wrongly, the suite is **not emitted** and the suite passes by
absence.

What is required is an assertion that fails when the suite is **ABSENT**, which
is a different instrument from one that fails when the suite does not
**COMPILE**. `describeLifetimeSelection` (`swiftgen/emit_lifetime.go:292`)
already reports which receivers the predicates selected and exists "for tests
and for diagnosing a package that emits fewer lifetime suites than expected" —
that is the seam.

The 006 agent has been assigned this. Do not write a second one; check whether
it has landed.

**Verify**: a test exists that goes RED when `settersReceivers` fails to match,
and it has been **observed** going red — a presence assertion that has never
been seen failing is the same class of claim this plan spends Step 1 arguing
against. Until then, **treat Step 4 table row 7 as UNBACKED**: it says "green",
but green no longer distinguishes "the setters suite passed" from "the setters
suite was not emitted".

### Step 1: Land the positive test FIRST, and watch it fail

Before changing any behaviour, add a test — in `swiftmangle`, table-driven,
`[]struct{name, ...}` per house style — that mangles the metadata accessor, the
initializer and the property getter for
`LightweightCodeRequirements.ProcessCodeSigningFlags.ValueSet` and compares
each against the exact `.tbd` string in "Current state". Source the expected
strings from the `.tbd` at test time or pin them as constants with the `.tbd`
path in a comment; do not retype them from this plan.

This step exists because of a specific failure recorded in
`docs/specs/yield-chain-2026-08-21.md`: an **absence** — a grep that found no
matches — was taken as evidence that a capability was missing, and it sized
the whole slice wrong. A positive test that mangles a symbol and compares it to
the shipped one is cheap and cannot fail that way.

**Verify**: the initializer row **passes** on unmodified code (it already
works, given `TypeKinds`); the metadata and getter rows **fail**. A test where
all three rows fail means you have the expected strings wrong; a test where all
three pass means it is not exercising the nested path. Both are STOPs.

### Step 2: `swiftmangle` — accept the kinds

- Add `TypeKinds map[string]Nominal` to `Property` (`accessor.go:45-46`),
  documented the way `Init.TypeKinds` is (`function.go:556-558`), including
  that the key is fully qualified; pass it at `accessor.go:137` in place of
  `newSymbol(nil)`.
- Give `MangleMetadataAccessor` and `MangleMetadataSymbol`
  (`swiftmangle.go:128`, `:137`) a way to receive the same map, and thread it
  into `encodeNominal`'s `newSymbol`. Prefer changing the two signatures over
  adding package state; the measurement used a package-level hook and that is
  **not** an acceptable shape to land.
- Route `encodeNominal` (`swiftmangle.go:110-124`) through `nominalType`
  (`symbol.go:503`).

**Verify**: all three rows of the Step 1 test pass. `go test -count=1
-timeout 90m ./swiftmangle/` is green — in particular
`swiftmangle/wordsubstitution_test.go` and
`TestRetargetedNominalWordSubstitution`, which pin the mechanism this step
routes new traffic through.

### Step 3: `swiftgen` — supply the kinds

Build the map from `Generator.nominalKind` (`swiftgen/swiftgen.go:2110`),
keyed `"Module.Outer"` to match `newSymbol` (`symbol.go:69-79`), and pass it at
`swiftgen/swiftgen.go:2523`, `:2533`, `:2876`, `:2984` and `:2996`. Note
`:2996` — the **setter** call site — is easy to miss; it takes the same map.

**Verify**: `go test -count=1 -timeout 90m ./swiftgen/` green, and the LWCR run
still reports `0 accepted, 199 refused`. This step supplies an input nothing
was refusing on yet, so **a change in the LWCR count here is a STOP** — it
would mean this step is doing something the plan did not intend.

### Step 4: The `hasSetter` fix — pre-registered, gated, no rationalizing

Change `swiftgen/swiftgen.go:2972` to
`hasGetter, hasSetter := len(d.Accessors) == 0, len(d.Accessors) == 0 && !d.IsLet`.

> **Do not shortcut this to `false`.** The plan for this step originally said
> "an empty accessor list means get-only", and that phrasing was **measured
> wrong** while this plan was being written. A worktree run of the whole
> `swiftgen` suite with `hasSetter` hardwired to `false` produced seven
> failures, not one — including
> `swiftfixture_verify_test.go:10575: a.SetA undefined (type *AccS1 has no
> field or method SetA)`, a *correct* golden asserting a setter on a stored
> `var` that the change had silently deleted, and
> `TestGenerateFixtureRefusals: "property accessor is unresolved or
> unsupported" count = 24, want 30` — six declarations moving, not one.
>
> Two lessons, both already earned elsewhere in this work: the ledger gate is
> **not** the whole blast radius (it caught 1 of 6 movements, because it only
> compares verdicts and most of the damage was refusal-reason and emission
> shape), and a fix stated as "the absence means X" is the same unverified-
> negative move that mis-sized this slice in the first place.

This is the change with a blast radius beyond LWCR: **every stored property in
every module** takes this path. The full effect of the **correct** (`!d.IsLet`)
version was measured in a worktree at `70bc4df` — `go test -count=1 -timeout
90m ./swiftgen/`, plus a CryptoKit generation — and is pre-registered here in
full, **before the change lands**:

**Generator state each number was measured against.** Every row was measured
**three times**, in three worktrees all at `HEAD` = `70bc4df` with successively
more of plan 006's uncommitted work rsync'd in:

| # | generator state | when |
|---|---|---|
| M1 | `70bc4df` alone, **no 006** | before 006 landed |
| M2 | + 006's `emitVerify` rewrite and `swiftgen/emit_lifetime.go` | after 006's first half |
| M3 | + `PropertyBinding.IsComputed` / stored-vs-computed (`swiftgen.go:503-515`, `:3014`) | after 006's second half |

**Every row came back identical at M1, M2 and M3.** The earlier numbers are
kept in the table rather than overwritten, and rows that did not move are
marked so explicitly — an unchanged number that was *re-derived* is a different
fact from one that was never re-checked. M3 matters specifically because
`IsComputed` changes how a property is classified at emission, which is exactly
what this slice touches; it was the change most likely to move these numbers
and it did not.

| # | quantity | before | after @M1 (pre-006) | after @M2/@M3 (re-derived post-006, post-`IsComputed`) |
|---|---|---|---|---|
| 1 | `swiftfixture` accepted (of 687 declarations) | 332 | **333** | 333 — unchanged |
| 2 | index 57 `swiftfixture.SwiftarrayxTracker.id.getter` | `refused` / `"property accessor is unresolved or unsupported"` | **`accepted`** | accepted; still the **only** verdict change — unchanged |
| 3 | fixture histogram `"property accessor is unresolved or unsupported"` (`TestGenerateFixtureRefusals`, `swiftgen_darwin_test.go:1534`) | 30 | **24** | 24 — unchanged |
| 4 | `TestStep3ConformanceSoleRetrodiction` conformance sole (`step3_retro_darwin_test.go:20`) | 54 | **57** | 57 — unchanged |
| 5 | its mutation tooth (`step3_retro_darwin_test.go:107`) | 53 | **56** | 56 — unchanged |
| 6 | committed `internal/cryptokit` package, of 522 declarations | 28 accepted, `cryptokit.go` 94805 B | **30 accepted, 98565 B** | 30 / 98565 B — unchanged |
| 7 | every other test in `./swiftgen/`, incl. the setter-presence detector | green | **green** | green — unchanged. Backed since 2026-08-21 by `emit_lifetime_darwin_test.go`, observed red under this exact mutation (Step 0) |

The post-006 baseline was itself re-derived, not assumed: with 006 present and
`swiftgen.go:2972` untouched, `go test -count=1 -timeout 90m ./swiftgen/` was
`ok 87.460s` and CryptoKit generated 28 accepted / `cryptokit.go` 94805 B,
byte-identical to the pre-006 baseline.

At M3 the same fix produced, verbatim: `index 57` in all three ledger readers
and nothing else; `count = 24, want 30`; `sole refusal = 57, want 54`;
`mutated ... = 56, want 53`; and cryptokit `94805 -> 98565` B. `TestGenerateFixture`
was green at M3 as at M1 and M2 — the `a.SetA` detector still fires only when it
should.

**Row 6, made concrete.** The 28→30 is not a bare count. Exactly two
declarations are gained and **zero are lost**:

- `CryptoKit.SymmetricKeySize.bitCount.getter`
- `CryptoKit.SymmetricKeySize.init(bitCount: Swift.Int)`

Both are the `public let bitCount: Int` shape — the same shape as fixture index
57 and as LWCR's `ValueSet.rawValue`. That is the whole mechanism showing up in
a third module, which is the evidence that the fix is general rather than
LWCR-shaped. An executor who sees only "28 → 30" cannot check that; an executor
who sees these two identities can.

**When row 6 lands, it is a deliberate recorded regeneration, not drift.** The
repo's drift gate (`swiftgen/drift_darwin_test.go`,
`TestCommittedOutputIsCurrent`) will go red on `internal/cryptokit` for exactly
this reason, and the bytes cannot tell an intentional generator improvement
from a stale artifact. Say so in the commit and in the record; a gate that
reads as "drift" when someone improved the generator on purpose is a gate
people learn to ignore.

Rows 3–6 are the reason this step is gated. **Only one declaration changes
verdict (row 2), but six change refusal reason (row 3) and CryptoKit gains two
bindings (row 6).** The ledger gate sees row 2 only — it compares verdicts —
so *the ledger gate is not the blast radius*. Treating it as such is how five
of these movements would have shipped unnoticed.

Row 6 is a real yield outside LWCR and outside this plan's stated purpose. It
is also a change to a **committed generated package**, which is plan 007's
territory; regenerate it deliberately and say so in the record, do not let it
ride along as "drift".

### 2026-08-22 compound re-preregistration

The one-index Step 4 prediction above is retained as written and is
**REFUTED** on the live tree. It was measured before Steps 2 and 3 supplied
nested nominal kinds to receiver metadata, initializer, getter, and setter
mangling. With those steps present, the same one-line Step 4 change exposes a
compound path: nested receiver candidates whose getter was previously blocked
by the fabricated `let` setter can now build a complete receiver wrapper.

Before any golden or ledger regeneration, the compound delta was measured
element-wise over all 687 fixture declaration indices at `f297c88` plus the
Step 4 line:

- accepted: 334 -> 345
- gained: 11
- lost: 0
- previously accepted declarations whose emitted symbol list changed: 0 of
  334

The eleven re-preregistered gains are:

| index | identity |
|---:|---|
| 57 | `swiftfixture.SwiftarrayxTracker.id.getter` |
| 58 | `swiftfixture.SwiftarrayxTracker.init(id: Swift.Int)` |
| 87 | `swiftfixture.SwifterrorxNativeError.code.getter` |
| 92 | `swiftfixture.SwifterrorxLocalizedError.code.getter` |
| 93 | `swiftfixture.SwifterrorxLocalizedError.init(code: Swift.Int)` |
| 383 | `swiftfixture.T2axTracker.id.getter` |
| 384 | `swiftfixture.T2axTracker.init(id: Swift.Int)` |
| 436 | `swiftfixture.T2bxOwnedStorage.code.getter` |
| 437 | `swiftfixture.T2bxOwnedStorage.init(code: Swift.Int)` |
| 460 | `swiftfixture.T2bxAnyValueStorage.code.getter` |
| 461 | `swiftfixture.T2bxAnyValueStorage.init(code: Swift.Int)` |

Acceptance was not treated as execution evidence. A generated-package test
constructs all five newly admitted receiver wrappers and calls all six gained
getters. Each returned the exact integer stored by the equivalent Swift
initializer. A separate test asserts that each of the five initializer
declarations is the receiver's only public initializer candidate, with the
expected `id: Swift.Int` or `code: Swift.Int` signature. The initializer
selection is therefore unique, not an arbitrary member of an overload set.

The accepted-declaration evidence artifact now carries each declaration's
mangled symbol list. Comparing artifacts generated at the pre-plan commit
`8dd112f` and the live compound state found zero symbol changes among the 334
declarations accepted in both runs. The retained artifacts are
`docs/specs/plan-013-symbols-before-2026-08-22.json`,
`docs/specs/plan-013-symbols-after-2026-08-22.json`, and
`docs/specs/plan-013-symbol-diff-2026-08-22.json`.

This block supersedes the old Step 4 expected delta for regeneration only. It
does not erase or revise the prediction that the measurement refuted.

`SwiftarrayxTracker` (`internal/fixture/fixture.swift:222-232`) declares
`public let id: Int` on a non-final class — the exact shape, and a correct
movement: a `let` has no setter. `AccS1`'s stored `var` must keep its `SetA`;
that is what row 7 is checking.

Three tests read the frozen ledger and will each name the same one index —
**`TestB0LedgerGate`** (`swiftgen/ledger_gate_test.go:71`),
`TestC6ReplayFromRecordedInputs` and `TestC6ReplayMutationTeeth`
(`swiftgen/replay_darwin_test.go:79`, `:95`):

```
--- FAIL: TestB0LedgerGate
    ledger_gate_test.go:71: B0 ledger gate RED: index 57 "swiftfixture.SwiftarrayxTracker.id.getter": verdict "accepted" != ledger "refused"
```

That is one movement seen three times, not three movements.

**Verify, in this order** — the gate alone is not sufficient:

1. `go test -count=1 -timeout 90m ./swiftgen/` — **the whole package**. Red set
   must be exactly: the three ledger readers (index 57, nothing else),
   `TestGenerateFixtureRefusals` at 24, and the two Step 3 retrodiction tests
   at 57/56. `TestGenerateFixture` must be **green** — it builds and runs the
   generated differential package, so a wrongly-deleted setter shows up there
   as `a.SetA undefined`.
2. **Scope your mutation to `PropertyBinding` alone.** When Step 0's detector
   was proven, the first mutation run used a loose `perl` that hit **both**
   `PropertyBinding` and `SubscriptBinding`, which reddened
   `TestGeneratedNonFinalSubscriptCall` as well — and would have supported a
   claim that a second detector existed when it was really catching the
   subscript half. Re-running isolated to `PropertyBinding` gave the true
   picture. **A falsely reassuring result, caught by tightening the mutation.**
   Step 4 performs a mutation of the same shape and can inherit the same
   imprecision: an over-broad edit makes extra tests red and invites the reading
   "well covered" when the coverage belongs to something else. Name the symbol
   you are mutating and confirm nothing else matched.
3. **Enumerate the six** declarations behind row 3 before touching any golden:
   diff the fixture `conformance.json` before and after and list which
   declarations changed reason and to what. One of them is row 2; name the
   other five and satisfy yourself each new reason is correct.
4. Only then update the goldens: regenerate the ledger with
   `swiftgo ledger write` (diff = one declaration's `verdict`/`reason`,
   histogram 30→29 in the ledger's own count, accepted 332→333), update the
   Step 3 retrodiction expectations to 57/56 **with a comment saying which
   change moved them and why**, and regenerate `internal/cryptokit`.
5. Re-run the whole package: green.

**Any index other than 57, any count other than the ones tabled above, or any
red test not in that list, is a STOP** — report it, do not regenerate any
golden, and do not explain the extra movement after the fact. The point of
pre-registering is that an unexpected delta is information, and it stops being
information the moment it is rationalized. This repo has a recorded incident of
a golden expectation being deleted to make a change look clean; updating a
retrodiction constant to match an unexplained number is the same move.

### Step 5: Chain A's remaining links

The evidence record measured three more links in front of index 61, each an S:
the property result vocabulary at `swiftgen/swiftgen.go:1480` (`Swift.Int`
only), the stored-`let` accessor naming at `:1482`, and `receiverGoType`'s
lowering table. Land only what is needed to reach acceptance; note in the
commit message that widening result vocabulary is a capability claim, and
widen exactly one spelling (`Swift.Int64`) rather than a family.

**Verify**: the LWCR run reports **`4 accepted, 195 refused`**, and
`conformance.json` lists index 61
(`LightweightCodeRequirements.ProcessCodeSigningFlags.ValueSet.rawValue.getter`)
among `accepted`. A different count is not automatically wrong, but it is
**unpredicted** — record the actual number and the identities, and say so
plainly rather than adjusting the expectation. The fixture ledger gate must
still be green.

### Step 6: Emission — the unmeasured half

Acceptance is where the evidence stopped. With the lift stack applied, the run
proceeded past acceptance and then failed:

```
swiftgo: format generated package lightweightcoderequirements: 44:45: expected ';', found uintptr (and 10 more errors)
```

Diagnose it from the emitted source, fix it in `swiftgen`, and keep going until
the package **formats, compiles, and one binding executes against the real
framework** and returns the value Swift returns. `ProcessCodeSigningFlags.ValueSet`
wraps a single `Int64`, so a round-trip through `init(rawValue:)` and the
`rawValue` getter is a complete end-to-end check.

If the emission defects turn out to be a class of work rather than a fix —
several unrelated causes, or one that needs a new lowering — **stop and write a
follow-up plan** rather than growing this one. Sizing this slice S was
predicated on the plumbing; emission was explicitly unmeasured.

**Verify**: a test that calls the bound getter against the shipped framework
and asserts the value, plus the generated package building.

### Step 7: Record and close

Write `docs/specs/<slice>-2026-MM-DD.md` in the house evidence style
(`[PROVED]`/`[READ]`/`[INFERRED]`), stating: the pre-registered ledger movement
and what actually happened; the LWCR accepted count; and — separately and
explicitly — whether a binding **executed**. Do not let the acceptance number
stand in for the execution result. Update `plans/README.md`.

## Test plan

- New: the Step 1 byte-for-byte mangling test (three symbols, table-driven).
- New: the Step 6 execution test against the shipped framework, `_darwin`
  build-tagged, skipping cleanly where the framework is absent.
- Changed: `swiftgen/testdata/swiftfixture.ledger.json`, one declaration, only
  under the Step 4 gate.
- Transiently red at Step 4 and green again once the goldens are updated, each
  exactly as tabled in Step 4: `TestB0LedgerGate`,
  `TestC6ReplayFromRecordedInputs`, `TestC6ReplayMutationTeeth` (index 57),
  `TestGenerateFixtureRefusals` (30→24),
  `TestStep3ConformanceSoleRetrodiction` (54→57) and its tooth (53→56), and
  the `internal/cryptokit` drift gate (28→30 accepted).
- **Never red, at any step**: `TestGenerateFixture`. It builds and runs the
  generated differential package, so a wrongly-deleted setter shows up there as
  a compile error — it is the test that caught the wrong version of the Step 4
  fix and it is the strongest signal in the suite.
- Also never red: `swiftmangle/wordsubstitution_test.go` and
  `TestRetargetedNominalWordSubstitution`
  (`swiftmangle/manglingmodule_test.go:250`), which pin the mechanism Step 2
  routes new traffic through.

## Done criteria

- [x] **Step 0**: setter-presence detector exists and was OBSERVED red under
      `PropertyBinding{HasSetter: false}` — `swiftgen/emit_lifetime_darwin_test.go`
      (`TestLifetimeSuitesAreEmittedForTheFixture`,
      `TestFixtureSelectionIsTheExpectedOne`). Row 7 is backed again
- [ ] The Step 1 test mangles all three LWCR symbols byte-for-byte against the
      `.tbd`
- [ ] `swiftmangle.Property` carries `TypeKinds`; the two metadata manglers
      accept the same map; `encodeNominal` parses through `nominalType`; no
      package-level state was introduced
- [ ] `swiftgen` passes the kinds at all five call sites including the setter
- [ ] `swiftgen/swiftgen.go:2972` reads an empty accessor list as get-only, and
      the ledger diff is exactly the pre-registered one declaration
- [ ] LWCR reports `4 accepted`, index 61 among them
- [ ] **A generated LWCR binding executes against the real framework and
      returns the value Swift returns** — this criterion, not the accepted
      count, is what makes the plan done
- [ ] `go test -count=1 -timeout 90m ./swiftgen/ ./swiftinterface/
      ./swiftmangle/` exits 0
- [ ] A dated record exists that keeps "accepted" and "executed" as separate
      claims
- [ ] `plans/README.md` status row updated

## STOP conditions

- **Step 4 touches `swiftgen.go:3003`, or decouples `HasSetter` from setter
  resolution.** STOP and re-measure. Today's protection against a bogus setter
  is **incidental in design but robust in effect, and it sits DOWNSTREAM of the
  line Step 4 edits** — so the line can be changed safely while the gate below
  it is intact, and not otherwise. Measured on the fixture's 11 `let`
  properties: **0 bind at all** — not "bind without a setter", they never
  appear. The setter symbol fails to resolve, the gate at
  `swiftgen/swiftgen.go:3003` (`if g.Probe(setter) != nil && !(isClass &&
  !d.IsFinal && !d.ParentFinal)`) refuses the whole property, and the caller at
  `:2885` then refuses the whole receiver. Setter resolves **0/10** while
  getter resolves **9/10**, so it is specifically the setter probe doing the
  refusing.

  It is *incidental in design* because nothing in `propertyBinding` names
  `let`: the gate asks "does this symbol exist", and refusing immutable
  properties is a side effect nobody wrote. It is *robust in effect* because it
  rests on two compiler invariants rather than fixture accidents — a `let` has
  no setter symbol to resolve, and **a stored `let` cannot be overridden, so
  the interface prints it FINAL even inside a non-final class**. That second
  fact is load-bearing and easy to miss: `SwiftarrayxTracker` is a non-final
  class (`ParentFinal=false`) whose `let id` carries `IsFinal=true`, which is
  what keeps every `let` out of the `!(isClass && !d.IsFinal && !d.ParentFinal)`
  exception — measured, **0 of 11 lets are exempt**. Had `let`s not been
  implicitly final, a `let` on a non-final class would bind as settable
  carrying a setter symbol that was never compiled.

  - **SAFE** if Step 4 changes how `hasSetter` is *derived* and leaves the
    `g.Probe(setter)` gate at `:3003` intact. A wrongly-settable `let` is still
    refused downstream.
  - **UNSAFE** if Step 4 sets `HasSetter` from a source the setter probe does
    not validate, or relaxes, moves or widens the exception at `:3003`. A `let`
    then binds as settable, `settersReceivers` can select it, and the generated
    package emits a `SetX` for a symbol that does not exist.

  **This STOP is checkable, not advisory.** `swiftgen/letsettable_darwin_test.go`
  is the witness: `TestLetNeverBindsAsSettable` (`:85`) asserts the **outcome**,
  so it survives a refactor of the mechanism, and `TestLetRefusalIsSymbolResolution`
  (`:139`) asserts the **fact the protection rests on**. Both `t.Fatal` if they
  find zero `let` properties, so neither can pass vacuously. The first was
  **observed red** under removal of the resolution gate, naming five concrete
  `let`s and the exact non-existent setter symbols they would have carried. If
  Step 4 breaks the invariant, that file goes red.
- ~~**Step 0 is not satisfied**~~ → **LIFTED 2026-08-21**: the presence
  detector landed and was observed red under the exact `HasSetter: false`
  mutation. See Step 0. (Kept as a STOP for anyone who reverts or re-gates that
  detector: if `TestLifetimeSuitesAreEmittedForTheFixture` and
  `TestFixtureSelectionIsTheExpectedOne` are not present and mutation-proven,
  Step 4 must not be attempted — a wrongly-deleted setter deselects the suite
  instead of breaking its compilation, and passes by absence.)
- A "Current state" excerpt does not match the live code (drift in content,
  not just line number).
- Step 1's test fails on all three rows or passes on all three before Step 2.
- Step 3 changes the LWCR accepted count. It should change nothing.
- **Step 4's ledger gate names any index other than 57, or more than one
  index.** Report the indexes; do not regenerate the ledger; do not rationalize
  the extra movement.
- Any test outside the pre-registered movement goes red — especially the
  word-substitution tests, which pin the mechanism Step 2 routes traffic
  through.
- Step 6's emission failure turns out to be several unrelated defects or needs
  a new lowering: stop, write a follow-up plan, do not grow this one.
- You find yourself widening a lowering table "while you are in there" to clear
  a refusal this plan did not name. The evidence record exists because that
  impulse is how a histogram bucket gets cleared for zero yield.

## Maintenance notes

- **An absence is never evidence of a capability gap.** A negative grep is weak
  evidence and a truncated one is none. This plan exists at size **S** only
  because that rule was applied after the fact: the same slice was first
  written up as an **L** on the strength of
  `grep … | grep -v _test | head -10`, whose `head` cut off the matches that
  would have shown word substitution was already implemented. The size class of
  a terminal link decided a published verdict, and that size class was an
  unverified negative. When an S/M/L is load-bearing, produce a positive
  artifact — mangle the symbol and compare it to the shipped one — which is
  exactly what Step 1 makes permanent. The same error recurred twice more while
  this plan was being written (see Step 4's inset and "Current state" item 5),
  both times as "the absence of an accessor block means X". Assume it will
  recur.
- **Capability gating trades a name coupling for a shape coupling, and moves
  the failure mode from loud to silent AS A RULE.** Under a name gate, code
  that would fail is still emitted, so a wrong shape is a compile error. Under
  a capability gate the predicate decides whether that code is ever written, so
  a wrong shape is an *absence* — and absence is green. This is not an accident
  of one conversion; it is what capability gating does by construction.
  **Therefore: any capability-gated emission needs a mutation-proven presence
  assertion as a matter of course**, not as a follow-up. The pattern to copy is
  Step 0's — assert the suite is emitted, assert its expectation still
  distinguishes the shape it selected for, pin which receivers were chosen, and
  observe all of it go red under the mutation it exists to catch.
- **Every `file:line` in this plan is a decaying citation. Re-derive, do not
  trust.** On 2026-08-21 plan 006's edits shifted every `swiftgen.go` offset
  here — `2959→2972`, `2510→2523`, `2520→2533`, `2863→2876`, `2971→2984`,
  `2983→2996`, `2097-2115→2110-2130`, `1466→1480` — and `emit_lifetime.go`'s
  `221→258`, `252→292`. Plan 007 needed `3576→3589` too. Nothing failed; the
  citations simply began pointing at other code, in the plan whose entire
  purpose is precision about one of those lines. The same hazard has already
  hit the roadmap and a peer's `vstackCopies` comment. **Before acting on any
  offset here, re-derive it by grepping the anchor text**, and if you correct
  one, correct them all in the same pass — a half-corrected set is worse than a
  uniformly stale one, because it looks checked.
- **`swiftinterface` knows things `swiftgen` does not, and nothing carries the
  distinction across.** Item 5 in "Current state" is one instance: the
  classifier had already learned that an empty accessor list means *stored*,
  not get-only, and had written the reasoning down at the site — while the
  generator two packages away went on reading the absence as a fact. When the
  next trap of this shape appears, **look in the classifier first**; the odds
  are good it was found there already and the lesson stopped at the package
  boundary. A grep for the fact's name (`IsLet`, here) across the consuming
  package is a cheap first move.
- **Row 7's detector is GONE. This is no longer a caution — see STOP condition
  and Step 0.** Plan 006's capability conversion has landed:
  `hasReceiverNamed` no longer exists in `swiftgen/` (no definition, no
  callers), and `TestReceiverPropertySetters` is now selected by
  `settersReceivers` (`swiftgen/emit_lifetime.go:258`), which requires a
  receiver with a **settable stored** `Int` property and returns `false` —
  emitting **no suite at all**, both halves — when it finds none. Under the old
  name gate the suite was emitted whenever `AccS1` bound, setter or no setter,
  so deleting a setter produced `a.SetA undefined`, a compile error in the
  generated package. Under the capability gate, deleting a setter means the
  predicate stops matching and **nothing fails**. The detector did not weaken;
  it inverted from loud to silent, in the exact place Step 4's blast radius
  lands.

  **Two separate questions, and only the second decides whether Step 4 is
  safe:**

  1. *Does the instrument still exist?* **Yes.** The conversion re-selected the
     stored half from `AccS1` to `AccCoro`, and the suite is emitted today and
     does assert a setter.
  2. *Can the instrument still catch its target?* **No.** Row 7's target is a
     **wrongly-deleted setter** — the `hasSetter = false` class of change that
     broke seven tests earlier today. Trace it under the capability gate: the
     setter is suppressed → `AccCoro`'s stored property is no longer settable →
     `settableIntProperty` matches nothing → `settersReceivers` returns empty →
     the suite is **not emitted** → nothing goes red. The compile error that
     caught the bad fix (`a.SetA undefined`) requires the suite to be *emitted*
     while the setter is *missing*, and capability gating makes those two
     conditions **mutually exclusive by construction**.

  So "checked, still fine, glance before Step 4" is the **wrong** reading.
  The correct one is: **the detector cannot catch the specific mutation Step 4
  performs.** That is a blocker, not a caution — hence Step 0 and the STOP
  condition. Treat row 7 as UNBACKED for its stated purpose until the presence
  assertion lands.

- **A second, narrower risk — CLOSED 2026-08-21 by `TestFixtureSelectionIsTheExpectedOne`,
  kept for the reasoning.**
  Even once a presence assertion exists, the stored half now rests on a thin
  foothold: `AccCoro` qualifies only because it has a genuinely stored settable
  `Int` *while* its `r` property is refused for `_read`/`_modify`. That is a
  narrower condition than the old name coupling to `AccS1`, and a future
  fixture change could silently remove the last qualifying receiver. The
  presence assertion is what would make that loud; without it, the population
  can empty out unnoticed. **Closed**: `TestFixtureSelectionIsTheExpectedOne`
  (`swiftgen/emit_lifetime_darwin_test.go:117`) now pins the chosen receivers by
  name — `AccS1.Weighted`, `AccClass`+counter, `AccComputed.V`,
  `AccCoro.Storage` — and asserts `IsComputed` true on the computed half and
  false on the stored one (`:143`, `:154`). A silent retargeting is now a diff,
  not a green run.
- **The tree has moved since the Step 4 measurement.** After it was taken, a
  sweep put ~41 `*_test.go` files across `swiftgen/`, `swiftmangle/`,
  `swiftinterface/`, `swiftclosure/` and `swiftarray/` onto a strict-by-default
  skip helper, so a missing `swiftc` now **fails** rather than skips and SDK
  selection follows `xcode-select -p`. Those modifications are that sweep, not
  drift. It does not invalidate the Step 4 numbers — they were measured in
  worktrees at `70bc4df` — but it does mean a red suite on a host without
  `swiftc` is now a host problem, not a regression from this plan, and must not
  be read as an unexpected delta under Step 4.
- The `.tbd` symbols are pinned to this SDK. When the SDK moves, Step 1's test
  is the thing that will notice; re-derive from the new `.tbd`, never from
  prose. The Process/OnDisk discriminator pair (`07ProcessB12…03rawG0…` vs
  `06OnDiskB12…03rawH0…`) is easy to transpose and was transposed once already.
- The Step 4 table is valid against `70bc4df` **and against an unmodified
  `emitVerify`**. At the time of writing, plan 006 was in flight in the DEV
  tree rewriting `emitVerify`'s lifetime-suite selection from fixture *names*
  (`AccS1`, `AccComputed`, `AccClass`) to *capabilities* — the same
  `AccS1`/`SetA` shape row 7 depends on. If 006 lands first, re-measure the
  whole Step 4 table in a worktree before touching `swiftgen.go:2972`; do not
  carry these numbers across it.
- Likewise if the fixture gains another stored `let` or `var`: the expected
  deltas change and must be re-measured, not adjusted.
- This plan clears chain A only. Chains B (metatype-self static methods) and C
  (closure/result-builder construction) remain terminal for unrelated reasons;
  see `docs/specs/yield-chain-2026-08-21.md`. Clearing A is a bounded win, not
  a compounding one, and the plan should not be read as evidence that LWCR is
  about to fall out.
