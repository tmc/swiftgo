# Bool? receiver property getters — measurement record

Date: 2026-09-03. Branch optbool-prop-dev (worktree
~/tmp/agent-collab/swiftgo/optbool-prop-wt, parent 6ba5836 on
main-pi-session). Host m4max.local, arm64. Swift 6.3.3
(swiftlang-6.3.3.1.3), SDK MacOSX 26.5 (25F70), target
arm64-apple-macosx26.0.

Commits: 92890f7 (mechanism, fixture, gate, teeth, pin) and e86f3ee
(fixture ledger refreeze, verified_at_commit 92890f7).

Every file:line below was re-derived with `grep -n` at e86f3ee
immediately before this record was written.

## The family

`census-6ba5836.jsonl` (the integration census the round started from)
has 5,279 rows refused as `unsupported property type`. Of those, 88 have
the type spelling `Swift.Bool?`. 58 of the 88 sit on a receiver the
census already wraps, and all 58 are vars of `Foundation.URLResourceValues`
(52 `{ get }`, 6 `{ get set }`). The other 30 are unbound
(RealityFoundation 18, MusicKit 9, Foundation 2, Vision 1): a lowering
moves them to the parent's refusal, not to accepted.

The type-lowering record (docs/specs/type-lowering-long-tail-2026-09-03.md)
skipped `Swift.Bool?` at 7655588 under its "bound 0" rule; the merged
slices since then (owned-value getters, URLResourceValues init) bound the
parent, which is why the family is now admissible.

## The ABI fact

A `Bool?` is a spare-bit optional in one word. A Bool occupies a byte and
takes only 0 and 1, so `.none` is the byte 2, the first value the payload
cannot take. The getter answers it in the low byte of x0 and nothing
travels in x1. This is the placement the shape path already records for a
top-level `Bool?` [READ swiftgen/shape.go:826-828] and measured on
`b3axOptionalBool` [READ internal/fixture/fixture.swift:1263-1266]; this
slice adds no new ABI claim, it routes a getter result through it.

Witness from the compiler (scratch/optbool-asm.s, `swiftc -O
-emit-assembly` of the fixture struct):

```
_$s12swiftfixture10TlxOptBoolV5neverSbSgvg:   mov w0, #2 ; ret
_$s12swiftfixture10TlxOptBoolV5falsySbSgvg:   mov w0, #0 ; ret
_$s12swiftfixture10TlxOptBoolV6signedSbSgvg:  cmp x0, #0 ; mov w8, #1 ; cinc w0, w8, le ; ret
_$s12swiftfixture10TlxOptBoolV6alwaysSbSgvg:  cmp x0, #0 ; cset w0, gt ; ret
```

`never` writes 2 into w0 and `falsy` writes 0; neither touches x1.

## Mechanism

- `propertyGoType` [READ swiftgen/swiftgen.go:3632-3646] maps
  `Swift.Bool?` / `Bool?` to the generated type `OptionalBool`; the ABI
  note sits above it [READ swiftgen/swiftgen.go:3627-3631].
- The three allow-sets admit `OptionalBool`: the refusal name in
  `receiverRefusalKind` [READ swiftgen/swiftgen.go:1753], the admission in
  `propertyBinding` [READ swiftgen/swiftgen.go:3652], and the setter drop
  [READ swiftgen/swiftgen.go:3746]. A `Bool?` with a setter is refused
  earlier by the setter guard [READ swiftgen/swiftgen.go:3696] because the
  setter's argument placement is unmeasured; the 6 `{ get set }` rows stay
  refused.
- The getter's `ResultSpec` keeps `Count: 1`; `OptionalBool` is not in the
  two-word branch [READ swiftgen/swiftgen.go:3735].
- `receiverResultExpr` [READ swiftgen/swiftgen.go:4855-4861] decodes with
  `OptionalBoolFromSpare(result.R1)`; `zeroValue`
  [READ swiftgen/swiftgen.go:4906-4910] names `OptionalBool{}`.
- `propertyValueShape` [READ swiftgen/emit_shape.go:1310-1317] hands
  `emitValueType` the `Swift.Bool?` shape, so the generated package
  declares `type OptionalBool struct{Value bool; Some bool}`, its
  `String()` (`nil` / `Optional(true)`), and `OptionalBoolFromSpare`
  (`w&0xff == 2` is `.none`, else `w&1`) [READ swiftgen/emit_shape.go:1410-1426].

## What was measured

- Fixture `TlxOptBool` [READ internal/fixture/fixture.swift:3605-3616]:
  `always: Bool? { a > 0 }`, `never: Bool? { nil }`, `falsy: Bool? { false }`,
  `signed: Bool? { a > 0 ? true : nil }`. `falsy` is the row that separates
  `.some(false)` (byte 0) from `.none` (byte 2).
- Fixture gate: `TestTypeLowerProperties/"Bool? spare bit"`
  [READ swiftgen/testdata/typelower/zz_typelower_test.go:13-49] reads all
  four getters on a = 3 and a = -3 against the values the fixture fixes
  (eight rows).
- Differential: the generated `TestDifferential` compares Swift
  `String(describing:)` of `TlxOptBool(a: 3).x` and `TlxOptBool(a: -3).x`
  with the Go `String()` for every property (rows emitted by the
  generator; e.g. `TlxOptBool.never` at scratch/generated/swiftfixture.gen_test.go:10067-10068).
  Expected strings: `Optional(true)`, `Optional(false)`, `nil`.
- Mutation teeth (`TestTypeLowerMutationTeeth`, tagged `swiftgenmutation`,
  registered in the manifest [READ swiftgen/mutationmanifest_test.go:568-571]):
  - TL-8 "the Bool? none is read from a tag word"
    [READ swiftgen/typelower_teeth_darwin_test.go:53-68]: `Never()` rewritten
    to `OptionalBool{Value: result.R1&1 != 0, Some: result.R2&0xff != 1}`,
    the read a tag-word optional gets. RED (caught by an assertion in
    TestTypeLowerProperties).
  - TL-9 "the Bool? none is answered as some(false)"
    [READ swiftgen/typelower_teeth_darwin_test.go:70-83]:
    `OptionalBoolFromSpare` compares the byte against 0 instead of 2. RED
    on the falsy row.
  Log: scratch/optbool-diff-teeth-1.log (10 RUN, all nine arms RED,
  `ok`), and again inside the full gate
  (scratch/optbool-gate-swiftgen-e86f3ee.log:3263-3271).

## Falsifier

If `Bool?` were a tag-word optional (payload in x0, tag in x1), `never`
and `signed` on -3 would read `Some: true, Value: false` through the
spare-bit decoder, the fixture gate would be RED on the unmutated
package, and arm TL-8 would stay GREEN. Observed: the unmutated package
is green, the assembly writes `#2` into w0 for `never`, and TL-8 is RED.
The spare-bit claim stands.

## Pins that moved

- `TestInitializerCensus` Foundation row
  [READ swiftgen/initializer_kind_sole_darwin_test.go:94-99]:
  accepted 531 -> 583, refused 6114 -> 6062, population unchanged at 186.
  The 52 `{ get }` `Bool?` vars of `URLResourceValues` are now bound; no
  initializer moved.
- `TestReceiverPropertyTypeSoleCounterfactual`,
  `TestSwiftUIFirstBlockerCensus`: unchanged (SwiftUI has no bound
  `Bool?` property; scratch/optbool-pins-1.log).
- Fixture ledger [READ swiftgen/testdata/swiftfixture.ledger.json:5-19]:
  815 -> 822 declarations (TlxOptBool init, a, always, never, falsy,
  signed, and the a setter), 387 -> 388 refused (the stored `a` setter,
  refused like TlxOptInt's). verified_at_commit 92890f7; source_sha256
  eb0fea83… equals `git show 92890f7:internal/fixture/fixture.swift | shasum -a 256`.

## The three numbers

Re-derived with scratch/census-diff.py over
~/tmp/agent-collab/swiftgo/integration-logs/census-6ba5836.jsonl (before)
and scratch/census-e86f3ee.jsonl (after), keyed by (framework, identity),
reason `unsupported property type`:

| number | value |
|---|---:|
| left `unsupported property type` | 88 (all `Swift.Bool?`) |
| reached accepted | 52 (URLResourceValues `{ get }`) |
| entered another bucket | 36, all `property accessor is unresolved or unsupported` (6 URLResourceValues `{ get set }`, 30 on unbound parents) |
| lost (accepted before, not after) | 0 |

Family size 5,256 -> 5,168 distinct (framework, identity) keys. The jsonl
has 50,694 rows over 47,176 distinct keys (1,029 keys repeat, which is
why the analyst's row count of 5,279 is larger than the keyed 5,256; the
88 `Bool?` keys are not among the repeats). Summary files:
census-6ba5836.json accepted 2791, census-e86f3ee.json accepted 2843
(+52), reachable_denominator 42841 both, reachable_pct 6.51 -> 6.64.
Output of the script: scratch/census-diff-6ba5836-e86f3ee.txt.

The analyst expected ~50 accepted with "up to a handful" landing on
accessor resolution; all 52 resolved (Foundation.tbd exports every
`$s10Foundation17URLResourceValuesV…SbSgvg`), so the prediction held at
its upper bound.

## Gate

`GOWORK=off SWIFTUI_SIBLING_REPO=… go test ./swiftgen -count=1 -timeout 90m -v`
at e86f3ee: scratch/optbool-gate-swiftgen-e86f3ee.log, 562 RUN. The one
top-level FAIL is `TestSwiftgenMutationSuite`, whose only non-planted red
is `TestS1GeneratedCallPlanTeeth` / `TestS1ModifierSymbolsGate` (the
dirty sibling swiftui, the known environmental red); the failing set is
identical to the integration gate at 6ba5836
(~/tmp/agent-collab/swiftgo/integration-logs/gate8-swiftgen.log).

## Not done here

- The 6 `{ get set }` `Bool?` rows of URLResourceValues: the setter takes
  the same one word in x0, but that half is unmeasured and the setter
  guard refuses it.
- `Optional<floating>` (TimeInterval? 40, Float? 37, CGFloat? 24, Double?
  12): the tag placement beside a d-register payload is unmeasured
  (shape.go refuses it by name).
