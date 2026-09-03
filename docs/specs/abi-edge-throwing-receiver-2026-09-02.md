# ABI edge 1: throwing receiver methods — measurement record

Date: 2026-09-02. Branch abiedge-dev (worktree
~/tmp/agent-collab/swiftgo/abiedge-wt, parent 7655588 on valuechain-dev).
Host m4max.local, macOS 26.6.2, arm64. Swift 6.3.3 (swiftlang-6.3.3.1.3),
SDK MacOSX 26.5 (25F70), target arm64-apple-macosx26.0.

This is the first of four records for the slice "ABI edge measurements":
each of its refusals named one ABI fact nobody had measured. This one is
the refusal "throwing receiver method; x20 self and x21 are separate
measurements and B4 made only the second". The record says what the
refusal claimed, what fixture made the missing measurement, what the
generator does now, and what moved in the SDK census. Three numbers
describe the movement: how many declarations left the refusal, how many
reached `accepted`, and where the rest went. `accepted` is the only
coverage number.

## The claim, and the falsifier named before building

B4 admitted top-level throwing functions after measuring the untyped
throw convention: x21 is zeroed before the call, a non-zero x21 after it
is an owned error box, the box is read through `swiftruntime.ExtractError`
and released exactly once, and the result registers are not read when x21
is set. A throwing method of a receiver was refused because a second
register is live on the same call: x20 carries self, and nothing had
shown that a callee which reads x20 and writes x21 on one call gets both.

The falsifier, written before the binding: a binding that delivers the
receiver in x20 but never reads x21 reports a value on every row where
Swift threw; a binding that reads x21 but delivers the wrong address in
x20 reports a number the receiver does not hold on every row where Swift
returned. A fixture method that reads self AND throws conditionally
makes the two failures distinguishable on one call, and a differential
that renders Swift's own `do/catch` as a string sees either.

## What was measured

[READ internal/fixture/fixture.swift:3576-3612] The aex fixture is two
receivers with the same method shape, one per self convention:

- `AexThrower` is a resilient struct with one stored `Int`. Its
  `fallible(_ a: Int) throws -> Int` throws `AexError.refused(a)` when
  `a < 0` and otherwise returns `base &* 10 &+ a &* 3`. Self is the
  ADDRESS of the wrapper's storage in x20.
- `AexThrowerBox` is a final class with the same stored `Int` and the
  same method returning `base &* 100 &+ a &* 7`. Self is the object
  reference in x20, and the class is final so the direct symbol is
  exported and no dispatch thunk is between the caller and the body.

Both symbols carry the `K` marker the mangler already wrote for
top-level throwing functions:
`$s12swiftfixture10AexThrowerV8fallibleyS2iKF` and
`$s12swiftfixture13AexThrowerBoxC8fallibleyS2iKF`.

[READ swiftgen/swiftgen.go:5276-5300] The generated differential renders
each throwing-method row on the Swift side as
`{ () -> String in do { let r = try <call>; return "ok:\(r)" } catch { return "threw" } }()`
and on the Go side as the same string from the bound method: `"threw"`
when the returned error is a `*swiftruntime.SwiftError`, `"ok:<value>"`
otherwise, and a panic if the error is anything else. Integer arguments
of a throwing method are drawn from the throwing sample schedule
`{0, -1, 3, -7, 11, -13}`, so both branches of the predicate are rows.

[PROVED] GREEN: the unmutated generated fixture package passes the
differential. Log
~/tmp/claude-tmp/wf-abiedge/step1/teeth2.log.

[PROVED] RED, four arms, each a rewrite of the generated file on disk
(`TestAexThrowingReceiverTeeth`, swiftgen/abiedge_throwing_receiver_darwin_test.go):

| arm | mutation | how it was caught |
|---|---|---|
| A | struct method: `if result.Err != 0` becomes `if false`, so x21 is never read | disagreement: throw rows render a value |
| B | struct method: self is `Pointer()+8`, one word past the storage | disagreement: success rows read a word the receiver does not hold |
| C | class method: the plan drops `Throws: true`, so the executor never reports x21 | disagreement: throw rows render a value |
| D | class method: self is `uintptr(v.object)+8`, one word past the reference | disagreement on every row |

A and C are the "x21 not read" failure; B and D are the "x20 wrong"
failure. Each is caught on its own, which is what "both measured on one
call" means: neither register's correctness is inferred from the other.

## What the generator does now

[READ swiftgen/swiftgen.go:2630-2650] `addReceiverMember` no longer drops
a throwing method. The KindFunc branch admits it unless
`nonFinalClassThrowingMethod(d)` holds.

[READ swiftgen/swiftgen.go:1618-1624, 1718-1719] The refusal that replaced
the old one is narrower: "throwing method of a non-final class; whether
the dispatch thunk relays x21 is unmeasured". A non-final class method is
reached through its `Tj` dispatch thunk, and the fixture measured the
direct symbol only. That refusal stands until a fixture measures the
thunk.

[READ swiftgen/swiftgen.go:3058-3126] `methodBinding` passes
`Throws: d.IsThrows` to the mangler (the symbol needs `K`), to the
`MethodBinding`, and to the `swiftcall.Plan`, so the executor zeroes x21
before the call and reports it after.

[READ swiftgen/swiftgen.go:4440-4456] `emitReceiver` writes, for a
throwing method, the same tail a throwing top-level function gets: when
`result.Err` is non-zero the error is extracted, the box is released
once, and the wrapped error is returned in place of the value. The
result registers are not read on that path.

## What moved

Census: per-declaration, 147 frameworks, 50,694 declarations, before at
7655588 and after this change, joined on module and identity.
~/tmp/claude-tmp/wf-abiedge/decl-before.jsonl,
~/tmp/claude-tmp/wf-abiedge/step1/decl-after.jsonl,
~/tmp/claude-tmp/wf-abiedge/step1/three-numbers.txt.

| number | value |
|---|---|
| in the bucket before | 345 |
| left the bucket | 345 |
| reached `accepted` | 2 |
| entered another bucket | 343 |
| lost | 0 |
| accepted, whole census | 2424 → 2426 |
| moved outside this bucket | 0 |

Where the 343 went:

| bucket after | count |
|---|---|
| receiver method is ambiguous or unsupported | 333 |
| throwing method of a non-final class; whether the dispatch thunk relays x21 is unmeasured | 10 |

The two that reached accepted are Foundation's
`URL.checkResourceIsReachable() throws -> Bool` and
`URL.checkPromisedItemIsReachable() throws -> Bool`.

The 333 are refused by `methodBinding` for a parameter or result type
without a Go lowering, which is the ordinary path's rule for any method
and not a rule about throwing. By exact shape:

| params → result | count |
|---|---|
| `to: any Swift.Encoder` → Void | 242 |
| `to: URL, metadata: MLModelMetadata?` → Void | 14 |
| `toFile: String, metadata: MLModelMetadata?` → Void | 14 |
| `from: DataFrame` → AnyColumn | 9 |
| `from: MLDataTable` → MLUntypedColumn | 9 |
| everything else, no shape above 3 | 45 |

`encode(to:)` alone is 242 of them, an existential parameter. The
remaining 91 are Foundation/CreateML/CryptoKit aggregate types. Three
are `() throws` with a Void result on a struct that is not a value chain
(`BrowserEngineKit.MediaEnvironment.activate` and friends): a Void
result is admitted only on the value-chain path, and that is unchanged
here. None of the 333 is a throw problem; they are the type-lowering long
tail, which is the second prompt's slice.

Per framework, declarations that were in the bucket:

| framework | in bucket | accepted | other bucket |
|---|---|---|---|
| Foundation | 60 | 2 | 58 |
| CreateML | 52 | 0 | 52 |
| RealityFoundation | 51 | 0 | 51 |
| TelephonyMessagingKit | 23 | 0 | 23 |
| WiFiAware | 22 | 0 | 22 |
| Vision | 20 | 0 | 20 |
| LightweightCodeRequirements | 15 | 0 | 15 |
| CarKey | 13 | 0 | 13 |
| CreateMLComponents, ImmersiveMediaSupport, WeatherKit | 10 each | 0 | 10 each |
| 24 others | 59 | 0 | 59 |

Fixture ledger: 729 → 739 declarations; refused 369 → 371. The fixture's
`SwiftwitnessyImpl.fallible` and `D1xStructImpl.fallible` moved to
accepted; `Counter.bump` moved from the old reason to the non-final class
one; the ten aex declarations are new (both `fallible` accepted, both
inits and `base` getters accepted, the enum and its case refused as
before for their kind).

Regenerated packages: internal/cryptokit regenerated with the committed
command; the diff is five refusal-comment lines in cryptokit.gen.go and
the matching conformance.json rows (the five CryptoKit throwing methods
moved from the old reason to "receiver method is ambiguous or
unsupported"), no binding added or removed. internal/coreaidelegates is
on the foreign host partition and was not regenerated here
(TestCommittedOutputIsCurrent abstains with that reason on this host, as
it did at 7655588).

## Gate

Pinned counts that moved, each kept with the reason it moved:

- `TestB4ThrowingReceiverMethodIsRefusedByName` pinned the refuted
  prediction; it now pins the boundary (struct: not refused for the
  throw; non-final class: refused naming the thunk; final class: not).
- `TestGenerateFixtureRefusals`: `bump` wants "dispatch thunk";
  deinitializer count 20 → 21 (AexThrowerBox prints a deinit).
- `TestFixtureSelectionIsTheExpectedOne`: unchanged, because the fixture
  types are named after `Acc*` so the alphabetical lifetime selection
  still lands on AccS1/AccClass. (The first draft named them `Abix*`,
  which retargeted the lifetime gate; recorded so the name is not
  read as arbitrary.)
- `TestInitializerCensus/Foundation`: accepted 405 → 407.
- `TestStep3ConformanceSoleRetrodictionTooth`: chain-off 57 → 59 and
  mutated 56 → 58, because the two fixture `fallible` members are no
  longer refused for throwing first.
- `TestSwiftUIFirstBlockerCensus`: family "throwing receiver" 3 → absent,
  "receiver method selection" 116 → 119.

Per-package runs (GOWORK=off, -count=1 -timeout 90m, one package per
invocation), logs under ~/tmp/claude-tmp/wf-abiedge/step1/:

| package | log | RUN | PASS | FAIL | SKIP | result |
|---|---|---|---|---|---|---|
| ./swiftgen (full) | swiftgen-full3.log | 551 | 213 | 1 | 1 | FAIL: only TestSwiftgenMutationSuite, whose one red is TestS1GeneratedCallPlanTeeth (below) |
| ./swiftgen (tagged: TestAexThrowingReceiverTeeth) | teeth2.log | 1 | 1 | 0 | 0 | ok |
| ./swiftgen (gates: B0, C6, B4, selection, init census, drift) | gates2.log | 9 | 8 | 0 | 1 | ok (drift abstains: foreign partition) |
| ./swiftgen (pins: step3 retro, fixture refusals) | gates4.log | 2 | 2 | 0 | 0 | ok |
| ./internal/cryptokit | cryptokit2.log | 67 | 43 | 0 | 0 | ok |
| ./internal/fixture | fixture.log | 25 | 9 | 0 | 0 | ok |

RUN counts subtests; PASS and FAIL count top-level tests.

`TestS1GeneratedCallPlanTeeth` inside the mutation suite is RED on this
host for a reason outside this change: its null control reads the
sibling swiftui oracle at /Volumes/tmc/go/src/github.com/tmc/swiftui,
whose tracked tree is dirty (another session's uncommitted edits to
example_test.go, lib_test.go and examples/accessibility/main.go), and
the gate refuses to attribute a dirty tree to a commit. The same test
run at 7655588 in valuechain-wt on this host is RED with the same message
(s1-baseline-7655588.log), so it is the environment and not this change.

## What this does not claim

- Nothing about a throwing method reached through a dispatch thunk. That
  is the refusal that remains, with ten SDK members.
- Nothing about typed throws, async throws, or a throwing mutating
  method; each keeps its own refusal.
- Nothing about the 333: their parameter and result types have no Go
  lowering, and this record changed no lowering.
- The census numbers are for this host's SDK (26.5, 25F70) and the
  147-framework set the census tool walks; another SDK gives another
  table.
