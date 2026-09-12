# hasher-inout: bind hash(into: inout Swift.Hasher) on bound receivers

Lane hasher-inout, branch hasher-inout-dev off 171cccb. Commits:
ce685e1 (fixture), 12cab03 (mechanism), de9acfa (SDK baseline repins),
43d2d2a (ledger refreeze), 919edae (cryptokit regeneration and the
repins the full gate found); this spec follows as its own commit. Worktree ~/tmp/agent-collab/swiftgo/hasher-inout-wt.
Every file:line below was re-derived with grep -n against the tree at
43d2d2a immediately before this file was written.

## What was refused

swiftinterface refused every inout parameter whose pointee is not a
measured whole-word integer (swiftinterface/swiftinterface.go:3126, the
measuredInOutPointee test). At 171cccb that reason,
"unsupported-shape: inout parameter of type Swift.Hasher; only a
whole-word integer pointee's storage is measured", held 379 census rows
(scratch/hasher-numbers.sh, "target rows before 379"); 70 of them were
on receivers the generator already binds (receiver_bound), 309 were not.

## Measurement

Swift.Hasher is a @frozen struct: one _Core, which is a _TailBuffer
(one UInt64) and a _State (eight UInt64). The fixture measures it
through the stdlib's own MemoryLayout (internal/fixture/fixture.swift:3870-3872):

    MemoryLayout<Hasher>: size=72 alignment=8 stride=72
    (scratch/logs/hasher-second.log, hasher_darwin_test.go:50)

TestHasherStorageMeasured (swiftgen/hasher_darwin_test.go:43) reads the
three numbers through the fixture image and requires the generator's
constant hasherStorageWords = 9 (swiftgen/hasher.go:45) to satisfy
9 * 8 == size, stride == size, and alignment <= 8 (Go's word alignment
for a [9]uintptr).

The stdlib symbols, from the macOS SDK's libswiftCore.tbd
(scratch/hasher-syms.txt): Hasher.init() is $ss6HasherVABycfC and
Hasher.finalize() is $ss6HasherV8finalizeSiyF (swiftgen/hasher.go:50-51).

## Mechanism

A receiver's hash(into:) is recognized by isHashInto
(swiftgen/hasher.go:83): a non-static, non-async, non-throwing,
non-mutating func named hash with exactly one inout parameter labelled
into of type Swift.Hasher and no result. swiftinterface stops refusing
that one pointee by name (swiftinterface/swiftinterface.go:2393,
HasherInOutPointee; the classifier test at :3126), and swiftmangle
learns the stdlib nominal Hasher (swiftmangle/function.go:665) so the
method's symbol mangles, e.g.
$s12swiftfixture11HasherxPairV4hash4intoys6HasherVz_tF.

The generator's methodBinding takes the arm first
(swiftgen/swiftgen.go:3264 -> hashIntoMethodBinding,
swiftgen/hasher.go:94), which mangles, probes the image, and produces a
MethodBinding with HashInto set (swiftgen/swiftgen.go:614), Result int,
no Go parameters, and a SelfPointer plan whose one argument is the
Hasher address in x0 (swiftgen/hasher.go:123). Accounting credits the
declaration once with three symbols, its own plus the two stdlib ones
(swiftgen/swiftgen.go:1949-1951).

The emitted Go method (swiftgen/hasher.go:145, emitHashIntoMethod) is

    func (v *T) Hash() (int, error)

which allocates new([9]uintptr), pins it, and makes three calls:
Hasher.init() with the storage as the indirect result in x8
(hasherInitPlan, swiftgen/hasher.go:60, IndirectResult at :64);
T.hash(into:) with self in x20 and the storage address in x0; and
Hasher.finalize() with the storage address as self in x20
(hasherFinalizePlan, swiftgen/hasher.go:71, SelfPointer at :74),
answering the Int in x0. The two stdlib symbols are resolved through
the runtime, not the image: swiftgen/swiftgen.go:4284 emits them into
the handle's symbol list, and the generated Open resolves any "$ss"
name through lib.runtime.Symbol (emitted at swiftgen/swiftgen.go:4514,
beside the "Tj" thunk branch). Plans
are emitted once per package when any receiver has the method
(swiftgen/swiftgen.go:4193, packageUsesHashInto at swiftgen/hasher.go:133),
and the package imports unsafe for the address
(swiftgen/emit_shape.go:1547).

## Differential witness and its negative control

The Hasher seed is per process, read once when libswiftCore loads.
SWIFT_DETERMINISTIC_HASHING makes it a fixed seed. The oracle process
inherits the Go test's environment (swiftgen/verify.go:153), so the
generated differential is written to run in two regimes
(swiftgen/hasher.go:184, emitHashIntoDifferential; rows are named
"<Type>.hash(into:)/<n>", swiftgen/swiftgen.go:5702, and the Swift
side is hashIntoSwiftExpr, swiftgen/hasher.go:174, which runs the same
init/hash(into:)/finalize sequence in Swift):

- SWIFT_DETERMINISTIC_HASHING set: Go must equal Swift on every row.
- unset: Go must differ from Swift on every row. Config.Disagree
  (swiftgen/verify.go:61, applied at :180) is that negative control;
  an equal pair is reported as "equals Swift in two processes that were
  not given one Hasher seed".

TestHasherIntoDifferential (swiftgen/hasher_darwin_test.go:121) runs the
generated test as a child twice, once with the variable added
(:142, requires the "must agree" branch line at :147) and once with it
scrubbed from the environment (requires the "must disagree" line at
:159). Both pass: scratch/logs/hasher-third.log (RUN=5, EXIT=0;
deterministic_seed_agrees and per-process_seed_disagrees both PASS in
scratch/logs/hasher-second.log). The falsifier named in the plan,
"SWIFT_DETERMINISTIC_HASHING does not make Hasher deterministic", did
not fire: with it set, Go and Swift agree on six HasherxPair rows in
two processes.

An earlier fixture oracle, hasherxFinalize(a, b) -> Int, was refuted by
the plain differential (scratch/logs/hasher-second.log: Go =
34089495672381211, Swift = 1710628583805051580 on every row) for
exactly the reason the negative control states: a seed-dependent Int
cannot be compared across two processes without the variable. It was
replaced before the fixture commit by
hasherxFinalizeMatchesHashValue(a, b) -> Bool
(internal/fixture/fixture.swift:3901), which states the seed-independent
fact the binding relies on: init/hash(into:)/finalize is hashValue.

## Mutation teeth

TestHasherIntoMutationTeeth (swiftgen/hasher_teeth_darwin_test.go, tag
swiftgenmutation) rewrites swiftgen/hasher.go in a tree copy and
requires the gate to go red after a green null control. Three arms,
registered at swiftgen/mutationmanifest_test.go:258-262:

| arm | rewrite | gate | result |
|---|---|---|---|
| finalize skipped (:20) | the finalize Execute is replaced by reading word 0 of the storage | TestHasherIntoDifferential | caught by an assertion |
| Hasher.init skipped (:27) | the init Execute is removed | TestHasherIntoDifferential | caught by an assertion |
| storage too small (:34) | hasherStorageWords 9 -> 1 | TestHasherStorageMeasured | caught by an assertion |

Log: scratch/logs/hasher-teeth.log (RUN=4, all three subtests PASS,
EXIT=0). The manifest gates TestMutationManifestIsTheTaggedSuite and
TestMutationNullControlsExist pass in scratch/logs/hasher-second.log.

## Repins, each with its cause

- swiftgen/swiftgen_darwin_test.go:641 region: TestGenerateFixture's
  bound list gains HasherxAlignment, HasherxFinalizeMatchesHashValue,
  HasherxSize, HasherxStride (176 -> 180); the fixture grew by those
  four functions.
- swiftgen/initializer_kind_sole_darwin_test.go:110: Foundation
  accepted 587 -> 598, refused 6058 -> 6047: hash(into:) on
  AffineTransform, CharacterSet, Date, DateInterval, IndexPath,
  IndexSet, Locale, PersonNameComponents, URL, URLComponents, UUID.
  Population unchanged (186).
- swiftgen/initializer_kind_sole_darwin_test.go:135,
  swiftgen/receiver_property_sole_darwin_test.go:31,
  swiftgen/swiftui_first_blocker_darwin_test.go:32: SwiftUI accepted
  413 -> 414, SwiftUI.__DesignTimeSelectionIdentifier.hash(into:).
- swiftgen/swiftui_first_blocker_darwin_test.go:126,136: first-blocker
  families "inout parameter storage" 50 -> 10 and "receiver inout
  storage" 1 -> 40: 40 SwiftUI hash(into:) rows left the swiftinterface
  refusal; 1 accepted, 39 on receivers with no wrapper now show the
  receiver-inout reason.
- swiftgen/framework_sole_darwin_test.go:42 and
  swiftgen/let_decision_sole_darwin_test.go:42: the same SwiftUI
  413 -> 414 (found by the full package gate,
  scratch/logs/hasher-gate-swiftgen.log, first run).
- swiftgen/mutationmanifest_test.go:901: TestHasherIntoDifferential
  regenerates the package and runs a child go test, so
  TestChildTestingTeethAreTagged requires it either tagged or
  allowlisted; it is the unmutated green path (no mutation, no case
  table) and is allowlisted with its measured cost, 2.7s.
- internal/cryptokit regenerated with the recipe TestCommittedOutputIsCurrent
  prints (scratch/logs/hasher-cryptokit-regen.log): the generated Open
  gains the "$ss" branch (internal/cryptokit/cryptokit.gen.go:458), and
  CryptoKit's eight hash(into:) rows, all on owned-value digests with no
  receiver wrapper, move from the swiftinterface refusal to the receiver
  path's inout reason. internal/cryptokit/family_gate_darwin_test.go:592
  refreezes that entry (8 -> 8 under the new reason). Package gate:
  scratch/logs/hasher-gate-cryptokit2.log, RUN=70, no FAIL, EXIT=0.
- swiftgen/testdata/swiftfixture.ledger.json refrozen at 12cab03
  (:5): 828 -> 839 declarations (:19), 389 -> 391 refused; the two new
  refusals are the HasherxPair struct itself ("not a function") and its
  synthesized == ("name is not spellable"). Recipe log:
  scratch/logs/hasher-ledger-recipe.log; B0 green after the repins in
  scratch/logs/hasher-repin.log.

## Census numbers

before = ~/tmp/agent-collab/swiftgo/integration-logs/census-171cccb.jsonl,
after = scratch/census-12cab03.jsonl (census run at 12cab03, summary
scratch/census-12cab03.json, log scratch/census-12cab03.txt, EXIT=0).
Derived by scratch/hasher-numbers.sh over the 379 rows that carried the
inout-Hasher refusal before:

- leftRefusal: 379 (every row; the reason no longer exists)
- reachedAccepted: 42 (all 42 were receiver_bound before; by framework:
  Symbols 13, Foundation 11, CreateMLComponents 5, AppIntents 2,
  WorkoutKit 2, and one each in Combine, CoreVideo, FoundationModels,
  MusicKit, PhotosUI, SwiftData, SwiftUI, SwiftUICore, _PhotosUI_SwiftUI)
- enteredOther: 337. 336 now read "receiver method with an inout
  parameter; the receiver wrapper takes values, not caller storage",
  the receiver path's name for a method it did not bind: 308 are on
  receivers that are not bound at all, and 28 are receiver_bound rows
  whose parent is a nested type (Foundation.Locale.LanguageCode and the
  like); nested receivers bind initializers and properties but no
  methods today (the after census has 4 accepted nested-receiver funcs
  SDK-wide, all CryptoKit), so the hash(into:) arm is never reached for
  them. 1 row (a protocol requirement) reads the witness-dispatch
  refusal that precedes the parameter check.
- lost: 0 (accepted before 2881, after 2923; no identity accepted
  before is refused or absent after).

## Gates

- scratch/logs/hasher-gate-swiftgen.log: go test ./swiftgen, full
  package at 43d2d2a; it found the four repins above (two SwiftUI
  pins, the allowlist entry, the CryptoKit regeneration).
- scratch/logs/hasher-gate-swiftgen2.log: the full package again at
  the final commit (RUN count and FAIL lines in the lane report).
- scratch/logs/hasher-gate-cryptokit2.log: internal/cryptokit, RUN=70,
  no FAIL, EXIT=0.
- scratch/logs/hasher-gate-swiftinterface.log: RUN=478, no FAIL, EXIT=0.
- scratch/logs/hasher-gate-swiftmangle.log: RUN=370, no FAIL, EXIT=0.
- scratch/logs/hasher-gate-fixture.log: internal/fixture, RUN=25, no FAIL, EXIT=0.
- scratch/logs/hasher-teeth.log: tagged teeth, RUN=4, EXIT=0.

## Unfinished

- The 28 receiver_bound nested-type rows: their receivers bind, but
  the receiver path binds no methods on nested types, so the arm is
  never consulted. Lifting that is a nested-receiver-method slice, not
  a Hasher one.
- The 308 rows on unbound receivers follow their receivers.
