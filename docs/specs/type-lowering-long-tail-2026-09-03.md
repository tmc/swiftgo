# Type-lowering long tail — measurement record

Date: 2026-09-03 (work began 2026-09-02; the spec is dated 2026-09-03 at the lead's direction). Branch typelower-dev (worktree
~/tmp/agent-collab/swiftgo/typelower-wt, parent 7655588 on valuechain-dev).
Host m4max.local, macOS 26.6.2, arm64. Swift 6.3.3 (swiftlang-6.3.3.1.3),
SDK MacOSX 26.5 (25F70), target arm64-apple-macosx26.0.

This record is a measurement before it is a mechanism. It clusters the
`unsupported property type` refusals of the 147-framework SDK census by the
exact Swift type the property has, admits the head of that histogram one
type per commit, and reports for each type the three numbers: how many
refusals left the bucket, how many reached `accepted`, and how many entered
another bucket. `accepted` is the only coverage number.

## The histogram

[READ cmd/sdkcensus/main.go] The census gained a `-detail` flag (commit
db9f79b) that writes one JSON line per declaration with its refusal
reason, its property type, and whether its parent has a receiver wrapper in
the same census. The histogram below is that file at 7655588 filtered to
`reason == "unsupported property type"` and grouped by the type spelling.
The full table (2,390 distinct spellings) is
~/tmp/claude-tmp/wf-typelower/histogram.txt; this is its head.

`bound` counts the refusals whose parent already has a receiver wrapper.
Only those can reach `accepted` from a property lowering alone: the reason
`unsupported property type` is named by `receiverRefusalKind`
[READ swiftgen/swiftgen.go:1619-1647] before the parent's own receiver
checks, so 5,955 of the 6,355 sit on parents the census has no wrapper for
and a lowering moves them to the parent's refusal, not to `accepted`.

| total | bound | type |
|---:|---:|---|
| 290 | 53 | `Swift.String?` |
| 224 | 43 | `Swift.Float` |
| 135 | 0 | `some SwiftUICore.View` |
| 122 | 10 | `Swift.Int?` |
| 108 | 20 | `Foundation.Data` |
| 105 | 0 | `Swift.Bool?` |
| 80 | 0 | `Foundation.Date?` |
| 79 | 0 | `Foundation.UUID` |
| 54 | 8 | `Swift.SIMD3<Swift.Float>` |
| 51 | 2 | `[Swift.String]` |
| 48 | 4 | `Foundation.URL?` |
| 46 | 1 | `CoreFoundation.CGSize` |
| 46 | 3 | `Foundation.Date` |
| 40 | 0 | `RealityFoundation.Entity` |
| 40 | 0 | `Vision.NormalizedRect` |
| 39 | 0 | `Foundation.TimeInterval?` |
| 38 | 0 | `CoreFoundation.CGRect` |
| 37 | 2 | `Swift.Float?` |
| 35 | 0 | `Value` |
| 34 | 0 | `MusicKit.MusicItemID` |
| 34 | 0 | `Vision.RequestDescriptor` |
| 33 | 0 | `Self.Body` |
| 31 | 5 | `Foundation.URL` |
| 31 | 0 | `Vision.RequestDescriptor?` |
| 29 | 0 | `Content` |

Admission order followed the total column with one rule from the task:
a type that never appears on a bound receiver is skipped. `some
SwiftUICore.View` (135, bound 0) and `Swift.Bool?` (105, bound 0) are
skipped under that rule. `Foundation.Data` (108, bound 20) is skipped
because it is a resilient struct of another module: reading it needs
Foundation's metadata accessor from another image, which is a new
mechanism and not a lowering in the type table. `Foundation.Date?` (80)
is below the 100 floor, and admission stops there.

## What was measured

Each admitted type has a fixture struct in `internal/fixture/fixture.swift`
(section `TL: type-lowering long tail`), a subtest of
`TestTypeLowerProperties` in `swiftgen/testdata/typelower/zz_typelower_test.go`
that reads the getter in both directions against values the fixture fixes,
the differential (`TestDifferential`, `String(describing:)` against the Go
`String()` method), and RED arms in `TestTypeLowerMutationTeeth`
(`swiftgen/typelower_teeth_darwin_test.go`, tagged `swiftgenmutation`,
registered in `mutationManifest`).

### Swift.Int? — commit 12625f9

[READ swiftgen/swiftgen.go:3412] `propertyGoType` maps `Swift.Int?` to
the generated `OptionalInt`. ABI: a tag-word optional. An Int has no
spare bits, so `.none` cannot be spelled inside the payload word; the
getter answers the payload in x0 and a tag in x1 that is 1 for `.none`
and 0 for `.some`, the placement `optionalShape` already reads for a
top-level `Int?` result [READ swiftgen/shape.go:829-830]. The plan
declares two result registers and the binding decodes with
`OptionalIntFromTag(result.R1, result.R2)`.

[PROVED] Fixture `TlxOptInt` [READ internal/fixture/fixture.swift:3587]:
`always` (`a &* 7`), `never` (`nil`), `signed` (`a > 0 ? a &* 7 : nil`).
Read at a = 3 and a = -3: `always` = Optional(21) and Optional(-21),
`never` = nil, `signed` = Optional(21) then nil. Both directions of the
tag are observed on one getter (`signed`) against a value the payload
cannot fake.

[PROVED] RED arms: TL-1 "the Int? tag word is not read" (tag forced to
0, `never`/`signed` answer Optional(0)); TL-2 "the Int? payload is taken
from the tag register" (`always` answers Optional(0)). Both caught by an
assertion in `TestTypeLowerProperties`; null control GREEN first.

Setters of `Int?` stay refused: the setter takes the same two words in
x0 and x1 and that direction was not measured.

### Swift.String? — commit 98d3195

`propertyGoType` maps `Swift.String?` to the generated `OptionalString`
[READ swiftgen/emit_shape.go:1282], `{Value string; Some bool}` with a
`String()` of `Optional("…")` or `nil`. ABI: a spare-bit optional inside
the String's own two words. `.some` answers count-and-flags in x0 and
the object word in x1; `.none` answers x0 = 0, x1 = 0.

[PROVED] `xcrun swiftc -O -emit-assembly` of a function testing
`s == nil` on a `String?` compiles to `cmp x1, #0`
(~/tmp/claude-tmp/wf-typelower/abi/optstr.s), and returning `nil`
materialises `mov x0, #0; mov x1, #0`. The object word of a live
String is never zero: an empty or small String carries its
discriminator there, which the fixture's `empty` witness pins.

[PROVED] Fixture `TlxOptString` [READ internal/fixture/fixture.swift:3598]:
`always` = Optional("n3") / Optional("n-3"), `never` = nil, `signed` =
Optional("p3") then nil, `empty` = Optional("") (count word zero, object
word not), `long` = a 21-byte heap String, released after decoding.
The binding tests x1 and decodes the String as the plain `String`
getter does [READ swiftgen/swiftgen.go:4577].

[PROVED] RED arms: TL-3 "the String? nil test reads the count word"
(`empty` answers nil); TL-4 "the String? none is answered as some"
(`never` answers Optional("")). Both caught by `TestTypeLowerProperties`.

### Swift.Float — commit 2a6652f

`Swift.Float` getters were already lowered to `float32` (reading s0, the
low 32 bits of v0); the 43 bound refusals were refused solely by the
setter branch of `propertyBinding` [READ swiftgen/swiftgen.go:3469],
because 42 of 43 are stored `var`s. The setter is now admitted: it takes
the Float in s0, emitted as `SetName(x float32)` passing
`swiftcall.Float(uint64(math.Float32bits(x)))` [READ
swiftgen/swiftgen.go:4549-4563], with an `ArgSpec` of kind float, width
4. Other setter types are unchanged.

[PROVED] Fixture `TlxFloat` [READ internal/fixture/fixture.swift:3612]:
stored `ratio` initialised to `Float(a) / 4`, and a Swift-side witness
`ratioTimes4() -> Int`. `Ratio()` after `init(3)` = 0.75; after
`SetRatio(2.5)` and `SetRatio(-1.25)` the getter reads the value back
and `ratioTimes4` answers 10 and -5, so the write is seen from the Swift
side and not only through the same register the setter wrote.

[PROVED] RED arms: TL-5 "the Float setter passes the bits in x0" (the
callee reads a stale s0); TL-6 "the Float setter widens to a Double"
(the low 32 bits of the Double 2.5 are zero, Swift stores 0); TL-7 "the
Float getter reads d0 as a Double" (a Float return zeroes the upper
bits of v0, the word read as a Double narrows to 0). All three caught by
`TestTypeLowerProperties`.

## What moved

Census before (7655588 plus the `-detail` flag): 147 frameworks, 50,694
declarations, 2,424 accepted, 48,270 refused, 6,355 `unsupported
property type`. Census after (2a6652f): 2,548 accepted, 48,146 refused,
5,719 `unsupported property type`. Files:
~/tmp/claude-tmp/wf-typelower/census-{before,after}.json and
detail-{before,after}.jsonl; the join is
~/tmp/claude-tmp/wf-typelower/three-numbers.txt, keyed on
(framework, identity) over the 46,941 distinct keys.

| type | left the bucket | reached accepted | entered another bucket | lost |
|---|---:|---:|---:|---:|
| Swift.Int? | 122 | 15 | 107 | 0 |
| Swift.String? | 290 | 40 | 250 | 0 |
| Swift.Float | 224 | 59 | 165 | 0 |
| cumulative | 636 | 114 | 522 | 0 |

Every "entered another bucket" row went to `property accessor is
unresolved or unsupported`, the reason `receiverRefusalKind` names next
for a property whose parent has no receiver wrapper. Accepted by
framework: Int? Foundation 14, CoreML 1; String? Foundation 34, Network
2, SwiftData 2, CoreML 1, _PhotosUI_SwiftUI 1; Float RealityFoundation
46, CreateMLComponents 9, CoreGraphics 4.

Ten further declarations reached `accepted` outside the bucket: Foundation
initializers refused as `initializer is ambiguous or unsupported` whose
parent now has a bound member and so gets a wrapper. Two RealityFoundation
extension members changed reason for the same cause. Nothing that was
accepted before is refused after (lost = 0, zero missing identities).

[INFERRED] The 124 = 114 + 10 accepted gain is what `sdkcensus` measures
under the census configuration; per-package `accepted` under a manifest's
binding configuration can differ (the F1 record shows CoreML 8 → 10 under
both).

## Gate

| gate | what it holds | log |
|---|---|---|
| `TestTypeLowerProperties` (child, in the generated fixture package) | both directions per type | final-swiftgen.log |
| `TestDifferential` | Swift `String(describing:)` agrees with Go for every admitted getter | final-swiftgen.log |
| `TestTypeLowerMutationTeeth` (tagged) | 7 RED arms, null control first, tree digest unchanged | float-teeth.log |
| `TestMutationManifestIsTheTaggedSuite`, `TestMutationNullControlsExist` | the arms are registered | float-gates.log |
| `TestB0LedgerGate`, `TestC6ReplayFromRecordedInputs` | ledger 747 declarations, 371 refused, re-frozen at each commit | float-gates.log |
| `TestReceiverPropertyTypeSoleCounterfactual` | SwiftUI population 501 → 496 (five properties now fail on accessor resolution), baseline 407 unchanged | float-gates.log |
| `TestInitializerCensus`, `TestF1ClosureAdmission` | Foundation 405 → 454, CoreML 8 → 10 re-frozen (commit e71b264) | f1-init-rerun.log |
| `TestGenerateFixtureRefusals`, `TestStep3ConformanceSoleRetrodictionTooth`, `TestSwiftUIFirstBlockerCensus` | fixture bucket 16 → 15, conformance-sole 57 → 58, SwiftUI first blocker 501 → 496 / 133 → 138 re-frozen (commit 959aa75) | pins2.log, pins3.log |
| drift gate | internal/cryptokit and internal/coreaidelegates regenerate byte-identical | final-swiftgen.log |

Logs live under ~/tmp/claude-tmp/wf-typelower/. The full `./swiftgen` run is
final-swiftgen-2.log; `./internal/cryptokit` is final-cryptokit.log
(67 RUN, 43 PASS, 0 FAIL, 24 subtests). In the tagged child suite
`TestS1GeneratedCallPlanTeeth` abstains RED because the swiftui sibling
oracle at /Volumes/tmc/go/src/github.com/tmc/swiftui is dirty on this
host; that is the host's state, not this slice's, and is reported as such.

## What this does not claim

- Setters for `Int?` and `String?` are not admitted; their argument
  placement (two words in x0/x1) was not measured.
- `Float?`, `Bool?`, `Date?`, `URL?` and every optional of a
  multi-word or floating payload are still refused by `optionalShape`.
- `Foundation.Data`, `Foundation.UUID`, `Foundation.Date`, `Foundation.URL`
  as property types need a foreign-module owned value and are not lowered.
- The 522 that entered `property accessor is unresolved or unsupported`
  are not closer to `accepted`; they wait on receiver admission for their
  parents, which this slice did not touch.
- The `float64` setter still takes a Go `int` and passes it in x0 with a
  float-kind `ArgSpec`; it was not in the histogram head and is not fixed
  here.

## Next work, in the order the census ranks it

1. `Foundation.Data` (108, bound 20; CryptoKit 18): a foreign-module
   resilient struct result on an indirect x8 path.
2. `Swift.SIMD3<Swift.Float>` (54, bound 8) and `Foundation.URL` (31,
   bound 5), `Foundation.Date` (46, bound 3).
3. Setters for the two optionals, once x0/x1 argument placement is
   measured on the fixture.
