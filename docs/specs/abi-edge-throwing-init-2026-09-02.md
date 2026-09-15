# ABI edge 2: throwing initializers — measurement record

Date: 2026-09-02 (runs completed 2026-09-03). Branch abiedge-dev (worktree
~/tmp/agent-collab/swiftgo/abiedge-wt, parent 8cd0d7b, the first record of
this slice, on 7655588 of valuechain-dev). Host m4max.local, macOS 26.6.2,
arm64. Swift 6.3.3 (swiftlang-6.3.3.1.3), SDK MacOSX 26.5 (25F70), target
arm64-apple-macosx26.0.

This is the second of four records for the slice "ABI edge measurements".
The refusal was "throws-unmeasured: throwing init; only a throwing
function's error register is measured". The record says what the refusal
claimed, what fixture made the missing measurement, what the generator
does now, the ownership defect that admitting the SDK population exposed
and how it was measured in both directions, and what moved in the SDK
census. Three numbers describe the movement: how many declarations left
the refusal, how many reached `accepted`, and where the rest went.
`accepted` is the only coverage number.

## The claim, and the falsifier named before building

B4 measured the untyped throw convention on a top-level function: x21 is
zeroed before the call, a non-zero x21 after it is an owned error box, the
box is read through `swiftruntime.ExtractError` and released exactly once,
and the result registers are not read when x21 is set. The first record of
this slice added self in x20 on the same call. An initializer has more
live than either: the type metadata in x20 (an allocating class initializer
and a struct initializer both take the metatype as self), a resilient
struct's result buffer in x8, and the error in x21. Nothing had shown that
a callee handed all three writes its result through x8 on the success
rows and leaves x21 set, with nothing in the buffer, on the throw rows.

The falsifier, written before the binding: a constructor that delivers x20
and x8 but never reads x21 reports a constructed value on the rows where
Swift threw, reading a buffer nothing wrote; a constructor that reads x21
but hands the callee the wrong buffer address in x8 makes the callee
write its result somewhere the wrapper does not read, on the success
rows. A fixture initializer that stores its argument when it is
non-negative and throws otherwise makes the two failures distinguishable
on one call.

## What was measured

[READ internal/fixture/fixture.swift:3614-3651] The aex fixture is two
receivers with the same initializer shape, one per self convention:

- `AexThrowingInit` is a resilient struct with one stored `Int`. Its
  `init(base: Int) throws` throws `AexError.refused(base)` when
  `base < 0` and otherwise stores it; `value()` returns
  `base &* 5 &+ 1`. The initializer writes through x8 into the wrapper's
  buffer, and self in x20 is the metatype.
- `AexThrowingInitBox` is a final class with the same stored `Int` and
  `value()` returning `base &* 9 &+ 2`. The allocating initializer
  returns the object in x0, and after a throw it has already released
  the instance it allocated.

The mangler writes `K` before `cfC` for a throwing initializer, measured
against the compiler in TestMangleInitializer (swiftmangle) on a probe
module: `$s1m1SV4baseACSi_tKcfC` for a struct and `$s1m1CC4baseACSi_tKcfC`
for a class. The fixture symbols are
`$s12swiftfixture15AexThrowingInitV4baseACSi_tKcfC` and
`$s12swiftfixture18AexThrowingInitBoxC4baseACSi_tKcfC`.

[READ swiftgen/verify_samples.go:144-150] A throwing initializer's integer
arguments are drawn from the throwing sample schedule
`{0, -1, 3, -7, 11, -13}`, so both branches of the predicate are rows.
[READ swiftgen/swiftgen.go:5231-5240, 5385-5420] Every property and method
row of a receiver whose primary initializer throws is rendered on the
Swift side through `do/catch` and on the Go side as `"threw"` when the
constructor returned a `*swiftruntime.SwiftError` and `"ok:<value>"`
otherwise.

[PROVED] GREEN: the unmutated generated fixture package passes the
differential and the balance gate below. Log
~/tmp/claude-tmp/wf-abiedge/step2/teeth3.log.

[PROVED] RED, seven arms, each a rewrite of the generated file on disk
(`TestAexThrowingInitTeeth`, swiftgen/abiedge_throwing_init_darwin_test.go):

| arm | mutation | how it was caught |
|---|---|---|
| A | struct constructor: `if result.Err != 0` becomes `if result.Err == 1`, so x21 is never acted on | disagreement: throw rows render a value read out of an unwritten buffer |
| B | struct constructor: passes 0 in x8 | fault: the callee writes its result through a null buffer |
| C | class constructor: `if object.Err != 0` becomes `== 1` | disagreement: throw rows wrap a word that is not an object |
| D | class plan drops `Throws: true` | disagreement: the executor never reports x21 |
| E | struct plan drops `Throws: true` | disagreement, the same at the plan level |
| F | plain-String constructor releases the argument the callee consumed | fault in `Close` (Type.Destroy on freed storage) |
| G | `__shared`-String constructor drops its release | disagreement: the balance gate sees one leaked block per cycle |

A, C, D and E are the "x21 not read" failure; B is the "x8 wrong" failure.
F and G are the ownership half, below.

### The ownership half

Admitting throwing initializers admitted CryptoKit's
`init(pemRepresentation: Swift.String) throws` on twelve key types, and
the regenerated internal/cryptokit differential faulted on its first such
row (~/tmp/claude-tmp/wf-abiedge/step2/cryptokit3.log:
`swiftstring.String.Release` → `swiftruntime.Type.Destroy`, SIGSEGV at
addr 0xff...f5, inside the constructor's deferred release). The
receiver path on this branch released every String argument
unconditionally, which is the method convention (+0 guaranteed) applied
to an initializer whose plain parameter the callee consumes. The rule is
per parameter and is spelled in the interface: a plain initializer
parameter is consumed by the callee, a `__shared` or `borrowing` one is
borrowed and stays the caller's to release; methods and subscripts are
always caller-owned. (The same rule was established on main-pi-session at
6c4292b/cc01001 for Speech and Foundation.URL; those commits are not
ancestors of 7655588, so this branch carried the defect latent: nothing
on the value chain bound a plain-String initializer until now.)

[READ internal/fixture/fixture.swift:3653-3682] The fixture pair
`AexThrowingInitText` (`init(text: String) throws`, plain) and
`AexSharedInitText` (`init(text: __shared String) throws`) throw on the
same rows (a path ending in `.dat`), so the success and the throw path
of each convention are rows. The teeth write a balance gate next to the
generated package, `TestAexInitStringBalance`, which constructs and
closes both receivers on a success text and a throw text for 20,000
cycles and is judged with `swiftgen.Balance` against a loop that leaks
one String per cycle. The static half of the same check is in the teeth
too: the generated plain constructor must contain no release and the
`__shared` one must.

## What the generator does now

[READ swiftinterface/swiftinterface.go:2974] The classifier's
`VerdictThrowsUnmeasured` no longer covers `KindInit`; it is left for the
kinds still unmeasured (accessors, subscripts, deinitializers).

[READ swiftmangle/function.go:601] `Init.Throws` writes `K` before `cfC`.

[READ swiftgen/swiftgen.go:3000-3016, 3067] The initializer loop passes
`Throws: in.IsThrows` to the mangler and to the plan, records it on the
`InitializerBinding`, and the receiver records the primary initializer's
`InitThrows` and `InitCallerDestroys`.

[READ swiftgen/swiftgen.go:4463-4500] The class constructor reads
`object.Err`: a non-zero box is extracted, released once and returned as
the error, and the word in x0 is not wrapped. The struct constructor
reads `result.Err`: on a throw the storage is discarded without running
a witness on it (`ManagedValue.Discard`) and nothing is read from the
buffer; only on success is it marked initialized.

[READ swiftgen/swiftgen.go:3402-3431, 4621-4640] `initializerCallerDestroys`
reads each initializer parameter's ownership modifier; `emitReceiverArgs`
emits the deferred `Release` for a String argument only where the caller
still owns it. Methods and subscripts pass `callerDestroysAll`.

[READ swiftgen/swiftgen.go:1253] `packageUsesThrows` scans initializers
too, so the generated package imports what the throw tail needs.

## What moved

Census: per-declaration, 147 frameworks, 46,941 declarations with an
identity (50,694 rows), before at 8cd0d7b (the first record's after) and
after this change, joined on module and identity.
~/tmp/claude-tmp/wf-abiedge/step1/decl-after.jsonl,
~/tmp/claude-tmp/wf-abiedge/step2/decl-after.jsonl.

| number | value |
|---|---|
| in the bucket before | 387 |
| left the bucket | 387 |
| reached `accepted` | 17 |
| entered another bucket | 370 |
| lost | 0 |
| accepted, whole census | 2413 → 2443 |
| moved outside this bucket | 13, all to `accepted` |

The 13 outside the bucket are property getters that were refused only
because their receiver had no wrapper (`property accessor is unresolved
or unsupported`): the six `pemRepresentation` getters on CryptoKit's
public keys, three on `FoundationModels.GeneratedContent`, two on
`RealityFoundation.LowLevelInstanceData`, two on
`StoreKit.Product.SubscriptionPeriod`. They are counted in the 30 gained
and not in the bucket's 17.

The 17 that reached accepted: the twelve CryptoKit
`init(pemRepresentation:)` on P256/P384/P521 × KeyAgreement/Signing ×
PublicKey/PrivateKey, `Foundation.ext:PersonNameComponents.init(_:)`,
`FoundationModels.GeneratedContent.init(json:)`,
`RealityFoundation.LowLevelInstanceData.init(instanceCount:)` and
`init(instanceCount:instanceCapacity:)`, and
`StoreKit.Product.SubscriptionPeriod.init(from8601String:)`.

Where the 370 went:

| bucket after | count |
|---|---|
| initializer is ambiguous or unsupported | 315 |
| unmeasured: String parameter | 31 |
| protocol requirement; witness dispatch is unmeasured | 6 |
| callback-swift: function-type parameter | 4 |
| unmeasured: Array of String parameter | 3 |
| initializer of extension …; the initializer mangler carries one module | 9 |
| unsupported-shape: inout Bool | 1 |
| unmeasured: array of a nominal | 1 |

The nine-row bucket label above is what the census printed on 2026-09-02 and
is retained as the record of that run. The reason it names has since been
falsified and deleted: seven same-module extension initializers are accepted,
so the mangler is not what refuses one. The 116 rows that carried the clause
re-home onto a parameter's Go lowering (93), the extended type having no
receiver wrapper (14), the narrower argument set a receiver constructor spends
in registers (7) and an absent initializer symbol (2). Read the bucket as an
extension-initializer bucket, not as a mangler finding.

The 315 are refused by the ordinary initializer gate for a parameter
type without a Go lowering; by shape, `init(from: any Swift.Decoder)` is
240 of them and `init(checkpoint: MLCheckpoint)` 14, the rest aggregate
and Security types. None is a throw problem.

Per framework, declarations that were in the bucket:

| framework | in bucket | accepted | other bucket |
|---|---|---|---|
| CreateML | 63 | 0 | 63 |
| Foundation | 60 | 1 | 59 |
| RealityFoundation | 59 | 2 | 57 |
| CryptoKit | 25 | 12 | 13 |
| TelephonyMessagingKit | 23 | 0 | 23 |
| LightweightCodeRequirements, WiFiAware | 21 each | 0 | 21 each |
| Vision | 16 | 0 | 16 |
| ImmersiveMediaSupport | 11 | 0 | 11 |
| WeatherKit | 10 | 0 | 10 |
| CreateMLComponents | 9 | 0 | 9 |
| FoundationModels | 8 | 1 | 7 |
| FinanceKit | 7 | 0 | 7 |
| LiveCommunicationKit | 5 | 0 | 5 |
| 24 others | 49 | 1 | 48 |

Fixture ledger: 739 → 756 declarations; refused 371 → 378. The seventeen
new rows are the four aex types (`not a function`), the class's
deinitializer, and the two stored `text` properties (String property
type, refused as every String stored property is) — seven refused — and
the four initializers, two `base` getters, two `value` methods and two
`length` getters — ten accepted. No existing row changed.

Regenerated packages: internal/cryptokit regenerated with the committed
command (accepted 71 → 89, refused 546 → 528): eighteen new bindings, the
twelve throwing initializers and six `pemRepresentation` getters, plus
six new receiver wrappers for the public keys. The private keys' second
accepted initializer renamed their constructor from `New…PrivateKey` to
`New…PrivateKeyWithCompactRepresentable`; K7 follows the rename. No
binding was lost. internal/coreaidelegates is on the foreign host
partition and was not regenerated here (TestCommittedOutputIsCurrent
abstains with that reason after comparing cryptokit, as at 8cd0d7b).

## Gate

Pinned counts that moved, each kept with the reason it moved:

- `TestMangleInitializer`: two rows for the throwing spelling.
- `TestInitializerCensus`: CryptoKit accepted 71 → 89, refused 546 → 528,
  population 9 → 22; Foundation accepted 407 → 408, population 108 → 179;
  SwiftUI population 256 → 262, none accepted. The blocker maps follow.
- `TestGenerateFixtureRefusals`: deinitializer 21 → 22 (AexThrowingInitBox);
  "property accessor is unresolved or unsupported" 26 → 28 (the two
  `text` properties).
- `TestSwiftUIFirstBlockerCensus`: family "throwing non-function" 5 → absent
  (3 to "receiver initializer selection" 190 → 193, 2 to "protocol
  witness dispatch" 23 → 25).
- `TestF1ClosureAdmission`: the frozen record's CryptoKit module_accepted
  63 → 81 (census config) and 71 → 89 (binding config), refrozen with
  SWIFTGO_F1_ADMISSION_WRITE=1; every closure row is unchanged.
- internal/cryptokit K1: accepted 71 → 89 and the identity list, top
  refusals (throwing-init line 25 → absent, initializer ambiguous 6 → 18,
  property accessor 28 → 22, protocol requirement 7 → 8); K5/K6/K7 accepted
  71 → 89; K7 constructor names.

Per-package runs (GOWORK=off, -count=1 -timeout 90m, one package per
invocation), logs under ~/tmp/claude-tmp/wf-abiedge/step2/:

| package | log | RUN | PASS | FAIL | SKIP | result |
|---|---|---|---|---|---|---|
| ./swiftgen (full, before the re-pin below) | swiftgen-full.log | 551 | 210 | 4 | 1 | FAIL: F1 (refrozen after this run), callable-kind and value-chain pins (below), mutation suite |
| ./swiftgen (re-pinned) | repin-check.log, repin-check3.log | 3 | 3 | 0 | 0 | ok: F1, callable-kind, value-chain movement |
| ./swiftgen (tagged: TestK7NestedPrivateKeyMutationTeeth) | k7-teeth2.log | 3 | 3 | 0 | 0 | ok after the needle followed the constructor rename |
| ./swiftgen (tagged: TestAexThrowingInitTeeth) | teeth3.log | 1 | 1 | 0 | 0 | ok, 7 RED arms |
| ./swiftgen (gates: drift, init census, fixture refusals, SwiftUI census, B0, C6, B4, V1, step3, selection) | gates4.log | 72 | 71 | 0 | 1 | ok (drift abstains: foreign partition) |
| ./internal/cryptokit | cryptokit4.log | 67 | 43 | 0 | 0 | ok |
| ./internal/cryptokit (before the ownership fix) | cryptokit3.log | 1 | 0 | fault | | SIGSEGV in the first pemRepresentation row |
| ./internal/fixture | fixture-full.log | 25 | 9 | 0 | 0 | ok |
| ./swiftmangle | swiftmangle-full.log | 357 | 59 | 0 | 0 | ok |
| ./swiftinterface | swiftinterface-full.log | 465 | 87 | 0 | 0 | ok |

RUN counts subtests; PASS and FAIL count top-level tests. The full swiftgen
run predates three pin repairs that this change owed and had not made:
`TestTopLevelCallableKindSoleCounterfactual` (init population 256 -> 262,
the six SwiftUI throwing initializers now refused for their kind alone),
`TestCryptoKitValueChainMovesExactlyTheMeasuredDeclarations` (chain
accepted 71 -> 89, the eighteen identities frozen in
`throwingInitValueChainGains`), and the K7 mutation needle, which named
the constructor before its rename. The mutation suite's other red,
`TestS1GeneratedCallPlanTeeth` / `TestS1ModifierSymbolsGate` (dirty
sibling swiftui tree), is the first record's environmental red and is
not this change. The integration gate on the merged branch is the
full-run evidence for this commit.

## What this does not claim

- Nothing about a throwing initializer of a non-final class reached
  through its allocating entry point when the class is subclassable; the
  fixture class is final. The SDK population that reached accepted is
  all structs.
- Nothing about a failable (`init?`) or async initializer.
- Nothing about the WHY of plain-versus-`__shared`: the convention is
  established behaviorally (fault in one direction, leak in the other),
  as it was on main-pi-session; no disassembly is cited.
- Nothing about the 315 or the 31: their parameter types have no Go
  lowering, and this record changed no lowering.
- The census numbers are for this host's SDK (26.5, 25F70) and the
  147-framework set the census tool walks; another SDK gives another
  table.
