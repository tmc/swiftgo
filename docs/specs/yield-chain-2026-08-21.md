# Yield chain: measured refusal-chain depth for three LWCR declarations

> **CORRECTION 2026-08-21 (same day, peer review, before any staging).**
> This record's first draft claimed chain A terminated because "`swiftmangle`
> implements punycode and contains no word-substitution code at all". **That
> claim is REFUTED.** Word substitution is implemented
> (`swiftmangle/symbol.go:337` `wordIndex`, `:350` `recordWord`, `:364`
> `splitWords`, plus `swiftmangle/wordsubstitution_test.go`), and nested
> nominal contexts are modelled (`stype.nest`) and parsed
> (`swiftmangle/symbol.go:502` `nominalType`). The refuted claim rested on a
> negative grep that was truncated by `head -10`; the matches it needed were
> below the cut. **A negative grep is not evidence that a capability is
> absent.** The refuted claim and its refutation are both left standing below,
> marked, rather than swapped out.
>
> The observable failure was real — swiftgo emitted a punycoded flat
> identifier where the SDK has a nested, word-substituted symbol — but the
> cause is a **plumbing gap, not a mangling-capability gap**, and it is an
> **S, not an L**. Re-derived mechanism in "A4 corrected" below; chain A then
> **reaches a chain end at depth 5 and index 61 is ACCEPTED** — the first
> accepted LWCR declaration this project has measured. The verdict section
> has been re-stated accordingly.

Executes `plans/005-lwcr-yield-spike.md`. Deliverable is this record and one
verdict. No generator behaviour was changed; every gate lift below happened in a
throwaway `git worktree` and was discarded.

## Verdict (up front)

**(b) the deepest link on a chain that ends — finish the nested-nominal
plumbing.** This is a change from this record's first draft, which chose (c) on
the strength of the A4 claim the correction banner refutes.

1. **Plumb the enclosing-type nominal kinds through the four call sites that
   drop them.** An S. It is `[PROVED]` to take LWCR from 0 accepted to 4
   accepted — the framework's first accepted declarations — and it stands in
   front of the 25 `ValueSet` flag getters and the 41 `ValueSet`/`Value`
   refusals. It is neither a rung nor a manifest: it is a capability
   `swiftmangle` already has and its callers do not pass.
2. Option (a), the rung ladder ordered by histogram bucket size, is **refuted**
   for this framework: the largest buckets are not on any measured chain's
   critical path.
3. Option (c), manifests, remains the right **policy** — it is what made the
   one success (CryptoKit) work, and `ReceiverInitializers` already exists with
   no CLI surface — but it is not the next unit of work, because no manifest
   selects around a call site that discards an argument.

See "Verdict" at the end for the argument and the §1 genericity consequence.

## Host and toolchain

- macOS 26.6.1 [PROVED: `sw_vers -productVersion`]
- Apple Swift version 6.3.3 (swiftlang-6.3.3.1.3 clang-2100.1.1.101),
  swift-driver 1.148.6 [PROVED: `swift --version`]
- Repo commit `70bc4df` ("swiftgen: bind measured non-final class members").
- **Drift check** (`git diff --stat 70bc4df..HEAD -- swiftgen/ swiftinterface/
  cmd/swiftgo/`): empty — HEAD *is* `70bc4df`. [PROVED]
  The working tree carried one uncommitted, unrelated change to
  `cmd/swiftgo/main.go` (+18/-3) belonging to another concurrent session.
  [PROVED: `git diff --stat -- cmd/swiftgo/`] All measurement ran in a
  worktree checked out at `70bc4df`, so that change is not in the instrument.
- SDK: `/Applications/Xcode.app/.../MacOSX.sdk`; LWCR interface
  `System/Library/Frameworks/LightweightCodeRequirements.framework/Versions/A/Modules/LightweightCodeRequirements.swiftmodule/arm64e-apple-macos.swiftinterface`.
  `-arch arm64e` is required; the SDK ships no arm64 slice. As in the rung0
  record, arm64e here is an accounting flag, not a claim that any of this
  executes under pointer authentication. [LIMIT]

## Commands

Baseline (identical in the DEV tree and in the worktree):

```sh
SDK=/Applications/Xcode.app/Contents/Developer/Platforms/MacOSX.platform/Developer/SDKs/MacOSX.sdk
go run ./cmd/swiftgo gen -macos 26.0 -arch arm64e \
  "$SDK/System/Library/Frameworks/LightweightCodeRequirements.framework/Versions/A/Modules/LightweightCodeRequirements.swiftmodule/arm64e-apple-macos.swiftinterface" \
  LightweightCodeRequirements \
  /System/Library/Frameworks/LightweightCodeRequirements.framework/LightweightCodeRequirements \
  -o ~/tmp/yield-chain/lwcr
# 0 accepted, 199 refused
```

Ground truth for symbols came from the SDK stub, since the framework binary
lives in the dyld shared cache and `nm` on the on-disk path returns nothing:

```sh
grep -o '\$s27LightweightCodeRequirements[A-Za-z0-9_]*' \
  "$SDK/System/Library/Frameworks/LightweightCodeRequirements.framework/Versions/A/LightweightCodeRequirements.tbd"
```

Each lift was applied to `~/tmp/yield-chain/wt` (`git worktree add … 70bc4df`),
the generator re-run, and the worktree restored with `git restore` before the
next lift. The worktree was never merged and the DEV tree was never edited by
this spike: at the moment measurement finished,
`git -C <worktree> status --short` was empty and
`git diff --stat -- swiftgen/ swiftinterface/ swiftcall/` in the DEV tree was
empty. [PROVED] Shortly afterwards a concurrent session's edits appeared under
`swiftgen/`/`swiftinterface/` in the DEV tree (21 files, +60/-38, mostly
`*_test.go`); none of them are this spike's and none were in the instrument,
which ran at `70bc4df` in the worktree throughout. [PROVED: `git status`]

## Census drift since rung0

`docs/specs/rung0-census-lwcr-2026-08-20.md:44-58` records 199/0 with a bucket
"no top-level declaration of this module names `ValueSet`" (23) and the same for
`Value` (18). Today the total is unchanged (199 declarations, 0 accepted
[PROVED]) but those 41 refusals now read "result type ValueSet is a resilient
struct; its size is not part of its ABI" (23) and the same for `Value` (18).
[PROVED: `refused[].reason` histogram of today's `conformance.json`]

**The parser gap the rung0 record identified as the cheapest bucket has been
closed since that record was written, and the census total did not move.** That
is a third independent instance of the pattern this spike exists to measure: a
refusal removed revealed the next refusal, at zero yield. [PROVED]

## Instrument controls (run before believing any zero)

- **Positive control, live lever.** CryptoKit, same binary, with and without
  the selection flag: `19 accepted, 503 refused` → `28 accepted, 494 refused`
  with `-valuechains SHA256,SHA384,SHA512`. The lifted-gate instrument moves a
  real number. [PROVED]
- **Positive control, per-declaration reason.** Two single-gate lifts below
  (A1, C1) each changed the *reason string* of the declaration under study,
  proving the readout is not pinned. [PROVED]
- **Compound lift.** For chain B a compound lift (`-valuechains
  SigningIdentifier` *plus* a code lift of the initializer-ambiguity gate) still
  read zero. That zero survived the compound control, so it is a real
  independence result and was chased to its actual cause by instrumenting the
  generator with debug prints rather than recorded as "depth 1". [PROVED]
- **Built-in sole-refusal counters read zero for LWCR.** All eight
  (`conformance_sole_refusal`, `resilient_result_sole_refusal`, the three
  `class_*_sole_refusal` and the three `class_*_receiver_sole_refusal`) are 0
  in the LWCR run [PROVED], *including* `resilient_result_sole_refusal` while
  41 declarations name a resilient result as their refusal. That specific zero
  is a non-empty population reading zero: the resilient-result gate is not the
  gate that fires for those 41. Chain A explains why. [PROVED]

## The three declarations

Identities verbatim from `refused[].identity`:

| pick | idx | identity |
|---|---|---|
| (a) shortest apparent path | 61 | `LightweightCodeRequirements.ProcessCodeSigningFlags.ValueSet.rawValue.getter` |
| (b) median | 156 | `LightweightCodeRequirements.SigningIdentifier.init(_: Swift.String)` |
| (c) a real user wants it | 198 | `LightweightCodeRequirements..SecCodeCheckValidityWithProcessRequirement:code=Security.SecCode#false:flags=Security.SecCSFlags#false:requirement=LightweightCodeRequirements.ProcessCodeRequirement#false->LightweightCodeRequirements.ValidationResult` |

[PROVED: all three appear verbatim in `~/tmp/yield-chain/lwcr/conformance.json`]

Reasoning for the picks: (a) is one of 121 declarations carrying exactly one
refusal reason [PROVED: `receiver_reasons` length histogram is `{1: 121, 2: 78}`]
and is the simplest possible shape — an `Int64` stored `let` on a one-field
struct. (b) carries two reasons, the modal count for the harder half, and is a
constructor of the type a caller must build first. (c) is the *point of the
framework*: `SecCodeCheckValidityWithProcessRequirement(code:flags:requirement:)`
is the call that validates a running process against a code requirement. Nobody
imports LWCR for its flag getters.

---

## Chain A — `ProcessCodeSigningFlags.ValueSet.rawValue.getter` (idx 61)

| link | reason as generated | capability class that clears it | size |
|---|---|---|---|
| A1 | `unsupported property type` | receiver property result vocabulary beyond `Swift.Int` (here `Swift.Int64`) | S |
| A2 | `property accessor is unresolved or unsupported` | recognise a stored `let` (empty accessor list) as having an implicit getter | S |
| A3 | *(unnamed — generation aborted with `declaration accounting: refused index 61 has unnamed refusal`)* | `receiverGoType` lowering for `Swift.Int64`, a second site of the A1 fact | S |
| A4 | the receiver group is refused at its metadata symbol; `swiftmangle` spells the nested nominal `ProcessCodeSigningFlags.ValueSet` as a punycoded single identifier | ~~nested nominal contexts + Swift word-substitution in `swiftmangle`~~ **REFUTED — see "A4 corrected"**; actual: pass the enclosing-type kinds the mangler already accepts | ~~L~~ **S** |
| A5 | *(unnamed)* the stored `let` is refused for a **setter** symbol that cannot exist: `hasGetter, hasSetter := len(d.Accessors) == 0, len(d.Accessors) == 0` reads an empty accessor list as "get and set" | read a stored `let` as get-only | S |
| — | **CHAIN END: index 61 ACCEPTED** | — | — |

Depth: ~~**4, terminal (not a chain end)**~~ → **5, and it is a chain end.**
[PROVED — see "A4 corrected" and "A5"]

Evidence for each link:

- A1 `[PROVED]` — lift: `receiverRefusalKind` accepted `Swift.Int64` alongside
  `Swift.Int` (`swiftgen/swiftgen.go@28c95c6c11fa:1466`). New reason read back:
  `property accessor is unresolved or unsupported`.
- A2 `[PROVED]` — lift: return "" from `swiftgen/swiftgen.go@28c95c6c11fa:1482` when
  `len(d.Accessors) == 0`. The interface declares `public let rawValue:
  Swift.Int64` with no accessor block [PROVED: interface line 126], so the
  accessor list is empty. Result: generation *aborted* with "refused index 61
  has unnamed refusal" — i.e. the reason-naming site and the gate are separate,
  which is the caution in the plan, observed live.
- A3 `[PROVED]` — lift: `receiverGoType` maps `Swift.Int64` to `int`. Still an
  unnamed refusal, so the naming site had *never* been the gate.
- A4 `[PROVED]` — instrumented `buildReceiverBinding`. The group exists
  (`YCDBG group "ProcessCodeSigningFlags.ValueSet" inits=1 props=15
  module="LightweightCodeRequirements"`), and the metadata probe fails:

  ```
  meta="$s27LightweightCodeRequirements0037ProcessCodeSigningFlagsValueSet_bmGFlVMa"
  probe=… dlsym: symbol not found
  ```

  The real symbols in the SDK stub are
  `$s27LightweightCodeRequirements07ProcessB12SigningFlagsV8ValueSetV03rawG0s5Int64Vvg`
  (getter) and `$s27LightweightCodeRequirements07ProcessB12SigningFlagsV8ValueSetVMa`
  (metadata). [PROVED: `.tbd` grep]

  > **Two errors in the first draft of this bullet, both corrected below.**
  > (1) It quoted the getter as `06ProcessB12…03rawH0…`. That is the
  > *OnDisk* variant's discriminator (`06OnDiskB12SigningFlagsV8ValueSetV03rawH0…`);
  > the Process one is `07ProcessB12…03rawG0…`. Misattributed symbol, now
  > re-derived from the `.tbd`. (2) It concluded: *"`swiftmangle` implements
  > punycode and contains no word-substitution code at all [PROVED: grep]"*.
  > **REFUTED.** See "A4 corrected".

### A4 corrected — the measured mechanism

Everything the real symbol needs is already implemented. Both facts are
`[PROVED]` by a unit test written against the **unmodified** tree at `70bc4df`:

```go
// swiftmangle, unmodified 70bc4df
MangleInitializer(Init{
    Module: "LightweightCodeRequirements",
    Nominal: "ProcessCodeSigningFlags.ValueSet", NominalKind: Struct,
    TypeKinds: map[string]Nominal{"LightweightCodeRequirements.ProcessCodeSigningFlags": Struct},
    Labels: []string{"rawValue"}, Params: []string{"Swift.Int64"},
})
// -> "$s27LightweightCodeRequirements07ProcessB12SigningFlagsV8ValueSetV03rawG0AEs5Int64V_tcfC"
//    byte-for-byte the real SDK symbol, err == nil
MangleMetadataAccessor("LightweightCodeRequirements", "ProcessCodeSigningFlags.ValueSet", Struct)
// -> "$s27LightweightCodeRequirements0037ProcessCodeSigningFlagsValueSet_bmGFlVMa", err == nil
```

Same tree, same nested type, same run: one API produces the correct nested,
word-substituted symbol and the other produces the punycoded flat one.
Word substitution and nested contexts therefore **work**; the difference is
whether the call site can hand the mangler the **enclosing type's nominal
kind**, which `symbol.appendNominalDecl` requires
(`swiftmangle/symbol.go:1061-1064`, keyed fully-qualified as
`"Module.Outer"` by `newSymbol`, `symbol.go:69-79`).

The three defects, each `[PROVED]`:

1. `encodeNominal` (`swiftmangle/swiftmangle.go:110-124`) — the sole path
   behind `MangleMetadataAccessor`/`MangleMetadataSymbol` — builds
   `stype{module: module, name: typeName}` directly instead of calling the
   `nominalType` parser that exists two files away, so a dotted name stays one
   flat identifier; because that identifier contains `.`, the identifier
   encoder falls through to punycode. Lift: route it through `nominalType` →
   the punycoded symbol is replaced by the well-formed error *"enclosing type
   … needs a nominal kind"*, i.e. the nesting path is reached and only the
   kind is missing.
2. `MangleMetadataAccessor`/`MangleMetadataSymbol` have **no parameter** for
   those kinds, unlike `Func.TypeKinds` (`function.go:120-125`) and
   `Init.TypeKinds` (`function.go:556-558`).
3. `swiftmangle.Property` (`accessor.go:37-46`) has **no `TypeKinds` field**
   either, and `manglePropertyBase` calls `newSymbol(nil)`
   (`accessor.go:137`). [PROVED: `unknown field TypeKinds in struct literal of
   type Property`] Adding the field and passing it to `newSymbol` — **two
   lines** — makes the getter mangle byte-for-byte to the real SDK symbol.
4. `swiftgen` never supplies the kinds at any of the four call sites, though it
   already computes them (`Generator.nominalKind`, `swiftgen/swiftgen.go@28c95c6c11fa:2097`, which
   keys nested names as `"Outer.Inner"` already).

**Revised size class: S** (a field, a parameter, one parser call, and a map the
generator already has), against the first draft's **L**. That revision is the
whole point of the correction.

### A5 and the chain end [PROVED]

With A1–A3 plus the A4 plumbing lifted in a throwaway worktree, the metadata,
initializer and getter symbols all mangle to the real SDK spellings and all
three `dlsym` probes return nil. Index 61 was nevertheless still refused, with
no reason — the next link:

`propertyBinding` sets `hasGetter, hasSetter := len(d.Accessors) == 0,
len(d.Accessors) == 0`. A stored `public let` has an empty accessor list, so
it is read as **having a setter**, the mangler is asked for `…vs`, and the
probe fails because a `let` has no setter symbol. Lifting `hasSetter` to
`false` for an empty accessor list:

```
YCDBG ACCEPTED n=4 61=true 63=false 156=false 198=false
```

**LWCR moves from 0 accepted to 4 accepted, and declaration 61 is one of
them.** [PROVED] Chain A is a chain end at depth 5, not a terminal.

[LIMIT] This is an *acceptance* measurement, not a working binding: with the
lift stack applied, package emission then failed to `go/format` the generated
file. Nothing was executed and no binding is claimed. The worktree was
discarded; `swiftmangle/`, `swiftgen/` and `swiftcall/` in the DEV tree carry
none of it.

Consequence beyond this declaration: **all 15 `ValueSet` properties of
`ProcessCodeSigningFlags` and all 10 of `OnDiskCodeSigningFlags` sit behind
A4** — and the 41 "resilient result" refusals are the same types. This is why
`resilient_result_sole_refusal` reads 0 against a population of 41.

## Chain B — `SigningIdentifier.init(_: Swift.String)` (idx 156)

| link | reason as generated | capability class that clears it | size |
|---|---|---|---|
| B1 | `receiver parent has inheritance or conformance` (second reason) | admit a conforming struct's group — already implemented, opt-in by name (`-valuechains`, `ConformingReceivers`) | S (config) |
| B2 | `initializer is ambiguous or unsupported` | pick one initializer among several — already implemented as `ReceiverInitializers`, with no CLI surface | S |
| B3 | **terminal**: the receiver binds (metadata *and* initializer symbols both mangle correctly and resolve) but is dropped because it has **zero bindable members**; every member of `SigningIdentifier` is a `static func in(...)`, refused `metatype-self` | static/metatype-self method dispatch (obtain type metadata as `self`) | **L** |

Depth: **3, terminal.** [PROVED]

- B1 `[PROVED]` — lift by configuration, no code change: `-valuechains
  SigningIdentifier`. Verdict unchanged (0 accepted). The lever is live
  (CryptoKit control above), so this zero is real, not dead.
- B2 `[PROVED]` — compound lift: B1 plus a code lift of the ambiguity gate in
  `buildReceiverBinding`. Verdict still unchanged. Instrumentation then showed
  the ambiguity was already resolved upstream:
  `YCDBG group "SigningIdentifier" inits=1 props=0 methods=0`. So B2 was
  **not** in fact a live link for this declaration — the reason string
  `initializer is ambiguous or unsupported` is composed by
  `receiverRefusalKind` (`swiftgen/swiftgen.go@28c95c6c11fa:1526`) for *any* unbound `init`
  of an otherwise-eligible parent, and does not mean the initializers were
  ambiguous. **The generated reason string was misleading and the lift is what
  caught it.**
- B3 `[PROVED]` — instrumented probes:
  `init="$s27LightweightCodeRequirements17SigningIdentifierVyACSScfC" probe=<nil>`
  and `meta="…17SigningIdentifierVMa" probe=<nil>` — both resolve. The
  declaration is nevertheless refused by
  `swiftgen/swiftgen.go` `buildReceiverBinding`:
  `if len(methods) == 0 && len(properties) == 0 && len(subscripts) == 0 {
  return ReceiverBinding{}, naming, false }`. `SigningIdentifier`'s entire
  public surface is `static func in(_:)` (two overloads) plus
  `Codable` conformance [PROVED: interface lines 270-275], and static methods
  refuse `metatype-self`. So the *one* LWCR type whose symbols swiftgo can
  already mangle and resolve is refused for having nothing to hang off the
  wrapper.

Note the structural asymmetry this exposes: a receiver's initializer is never
credited as an accepted declaration on its own. A bindable constructor with no
bindable members yields zero. `[PROVED]`

## Chain C — `SecCodeCheckValidityWithProcessRequirement` (idx 198)

| link | reason as generated | capability class that clears it | size |
|---|---|---|---|
| C1 | `parameter 0 has type "Security.SecCode": type "Security.SecCode" has no measured Go lowering` | CoreFoundation-reference parameter lowering (`SecCode`, `SecStaticCode`, `SecTask`, `SecCSFlags`) | M |
| C2 | `parameter 2 type ProcessCodeRequirement cannot be constructed; its initializer is not bound` | construct a `ProcessCodeRequirement` value in Go | — |
| C3 | **terminal**: `ProcessCodeRequirement` has no non-circular constructor. Its inits take a `LaunchCodeRequirement`, an `OnDiskCodeRequirement`, or a `Decoder`; the only origin is `allOf`/`anyOf`, whose parameter is `@ProcessConstraintBuilder () -> [any ProcessConstraint]` — refused `callback-swift: function-type parameter` | reverse trampoline for a Swift closure **plus** result-builder/existential-array support | **L / terminal per roadmap §9** |
| C4 | (not reached) | the function's own symbol needs word substitution — same A4 gap | L |

Depth: **3 measured + 1 read-off, terminal.** [PROVED for C1–C2; see below]

- C1 `[PROVED]` — lift: `swiftgen/shape.go` returns a one-word scalar for the
  four `Security.*` reference types. New reason read back verbatim: `parameter
  2 type ProcessCodeRequirement cannot be constructed; its initializer is not
  bound`.
- C2 → C3 `[PROVED from the census, not from a lift]`: the three
  `ProcessCodeRequirement` initializers in the census are idx 9
  (`init(_: LaunchCodeRequirement)`), idx 10 (`init(_: OnDiskCodeRequirement)`)
  and idx 12 (`init(from: any Swift.Decoder)`), and idx 0/3 are
  `allOf`/`anyOf` refused `callback-swift: function-type parameter`. Every
  construction path is either circular between the three requirement types or a
  closure. This link is `[READ]` from the interface plus the census rather than
  lifted, because lifting it means implementing a reverse trampoline —
  precisely the plan's STOP condition.
- C4 `[INFERRED]` — **why it resisted measurement**: reaching the symbol
  requires first clearing C3, which is not liftable without building the
  callback machinery. The real symbol is
  `$s27LightweightCodeRequirements03SecB35CheckValidityWithProcessRequirement4code5flags11requirementAA16ValidationResultVSo0dB3Refa_So0D7CSFlagsVAA0hbI0VtF`
  [PROVED: `.tbd`]. **CORRECTED**: the first draft said its word substitution
  (`03SecB35…`, `AA0hbI0V`) is something "`swiftmangle` does not implement".
  That was the refuted claim propagating; word substitution *is* implemented
  (A4 corrected), this is a top-level function needing no enclosing-type kind,
  and there is therefore **no reason to expect a mangling failure here at all**.
  C4 is downgraded from "a further terminal link" to "unmeasured, and probably
  not a link".

## Chain-end summary

| chain | depth | end |
|---|---|---|
| A (idx 61) | **5** | **CHAIN END — accepted.** Every link an S; the expensive-looking one (A4) was a plumbing gap, not a capability gap |
| B (idx 156) | 3 | terminal: metatype-self static methods (receiver has no bindable member) |
| C (idx 198) | 3 (+1 unmeasured) | terminal: closure/result-builder construction (roadmap §9 class) |

**One of the three reaches a chain end; two terminate.** The first draft of this
record said none did, on the strength of the refuted A4 claim.

There is **no deepest common link**: A ends, B dies on metatype-self, C dies on
closures. What A and C were said to share — the mangler — is not a link at all
for C and is an S for A. Still true and unchanged: none of the three chains
turns on any rung named in the histogram's top buckets, and none turns on the
two capabilities the effort-model record predicted would clear 115/199
(`docs/specs/effort-model-2026-08-20.md:190-205`).

## Step 3 — calibration against the one success (CryptoKit)

`-valuechains SHA256,SHA384,SHA512` moved CryptoKit from 19 to 28 accepted
[PROVED, this session]. Read through the chain model, the valuechain mechanism
collapsed exactly the links that are *cheap* ones, and CryptoKit was already
past the expensive ones for free:

1. **B1 (parent conformance)** — collapsed by the mechanism: an admitted value
   chain lets a conforming struct form a receiver group.
2. **A-class result vocabulary** — collapsed: a chain member may answer another
   owned value, so a resilient-struct result stops being a refusal.
3. **B2 (initializer ambiguity)** — never fired: `SHA256()` is nullary and
   unique.
4. **B3 (no bindable member)** — never fired: `SHA256` has instance methods
   (`update`, `finalize`), not a static-factory DSL.
5. **A4/C4 (mangling)** — never fired: `$s9CryptoKit12SHA256DigestVMa`,
   `$s9CryptoKit12SHA256DigestV9byteCountSivgZ` — top-level nominals, no nesting,
   no word substitution needed. [PROVED: symbols in the generated
   `~/tmp/yield-chain/ck/cryptokit.go`]

CryptoKit did not work because a rung was raised. It worked because its shape
already sat below every terminal link measured here, and one selection flag
supplied the last two. That is the calibration: **`-valuechains` is a selection
manifest, and selection is what produced the project's only yield.**

The plan's maintenance note asks whether "today's +7 came from driving one
mechanism end to end" is verifiable in `git log`. The four most recent commits
(`d31b50d`, `5591442`, `ab1ebf4`, `dab3db7`, `70bc4df`) are a single mechanism —
non-final class dispatch — driven from classification through lowering to
generated-gate refresh. [PROVED: `git log --oneline -5`] That is consistent with
the chain model: yield comes from clearing *a whole chain*, not a histogram
bucket.

## Verdict

**(b) — the deepest link on the one chain that ends: the nested-nominal
plumbing (A4 corrected + A5).** Not (a), and not (c) as the *next unit of
work*, though (c) survives as policy.

> The first draft of this section chose **(c)** and argued that for LWCR the
> next unit was "the mangler", an **L**, which "buys a chance at the `ValueSet`
> flag getters and nothing else". Both halves were wrong, and both were
> downstream of the same refuted grep. The wrong verdict is kept here, in
> plain sight, because it is the evidence for the meta-finding: **the size
> class of a terminal link decided this record's verdict, and that size class
> was an unverified negative.**

The argument:

- **(a) is refuted for this framework.** [PROVED] The two largest buckets a
  rung would target (`metatype-self` 38, resilient result 41) are not the
  binding constraint: 41 of them sat behind a mangler *call site*, and the
  histogram cannot see that because a declaration reports only its first
  refusal. A third instance of "cleared bucket, zero yield" is recorded above
  (the nested-nominal parser fix landed since rung0; the census total did not
  move).
- **(b) is the answer, and it is cheap.** [PROVED] Give
  `MangleMetadataAccessor`/`MangleMetadataSymbol` and `swiftmangle.Property`
  the `TypeKinds` input `Func` and `Init` already take, route `encodeNominal`
  through `nominalType`, pass `Generator.nominalKind`'s table at the four
  swiftgen call sites, and read a stored `let` as get-only. Measured effect:
  **LWCR 0 accepted → 4 accepted**, chain A a chain end at depth 5. It does not
  rescue chains B or C — those stay terminal on metatype-self and on
  closure/result-builder construction — so this is a bounded win, not a
  compounding one. But it is an S that produces the project's first non-zero on
  this framework, and no rung and no manifest can substitute for it.
- **(c) remains the right policy, and is not the next step.** The only measured
  yield in the project's history came from a selection manifest
  (`internal/cryptokit/swiftgen.json`), and the chain model explains why: a
  manifest lets a human assert shape facts (this type's value chain is
  admissible; use *this* initializer) that no general rung supplies.
  `ReceiverInitializers` already exists with **no CLI or manifest surface**
  [PROVED: no `-receiverinit` flag in `cmd/swiftgo/main.go`] — a concrete,
  small manifest gap worth closing. It is second in line because a manifest
  cannot select around a call site that discards an argument.

**What this means for the roadmap's §1 genericity contract.** Weaker than the
first draft claimed, and it should be read that way. Under (b) the contract is
not amended at all: closing a plumbing gap is ordinary generic work, no
framework name enters `swiftgen/`, and "raise the floor and bindings fall out"
survives this measurement — for exactly 4 declarations of 199. The §1 pressure
comes only from (c), and only when (c) is actually adopted: it would move the
contract's unit from the *framework* to the *shape* ("given a
`.swiftinterface` **and a manifest** naming the value chains, receivers and
initializers a human vouched for"). Because this record now ranks (c) second,
`docs/specs/generic-interop-roadmap-2026-08-14.md` **does not need an amendment
on this record's evidence**; the earlier draft's flag is withdrawn. Nothing in
that roadmap was amended by this spike. [flagged, not done]

## Limits of this record

- Chain C's last two links are `[READ]`/`[INFERRED]`, not lifted, because
  lifting them means implementing the reverse trampoline — the plan's STOP
  condition. Named above with the reason.
- Three declarations is a sample of three. Two terminate on distinct links; the
  record does not claim those are the terminals for all 199.
- Every "size class" (S/M/L) in the tables is `[INFERRED]` judgment — **and one
  of them decided the verdict and was wrong.** A4's L came from an unverified
  negative grep; the measured work is an S. When a size class is load-bearing,
  it needs a positive test, not an absence.
- The chain-A result is an **acceptance** measurement (4 accepted under the
  lift stack). Package emission then failed to format, nothing was executed,
  and no working binding is claimed.
- arm64e is an accounting target here; nothing in this record was executed.
- All lifts were made in `git worktree` copies at `70bc4df`, both since
  removed. `swiftgen/`, `swiftinterface/`, `swiftcall/` and `swiftmangle/` in
  the DEV tree carry none of them.

## Errata — 2026-09-11, swiftgen.go split

[CORRECTED] Citations above name line positions in `swiftgen/swiftgen.go`
that the 2026-09-11 split of that file moved into other files of the same
package. See `docs/specs/swiftgen-split-errata-2026-09-11.md` for the complete mapping
and the status of each cited line range. The original record is preserved
above.
