# Value chain admitted by shape — measurement record

Date: 2026-09-02. Branch valuechain-dev (worktree
~/tmp/agent-collab/swiftgo/valuechain-wt, parent 4fbc0c9 on typecoverage-dev).
Host m4max.local, macOS 26.6.2, arm64. Swift 6.3.3 (swiftlang-6.3.3.1.3),
SDK MacOSX 26.5 (25F70), target arm64-apple-macosx26.0.

This record says what the value chain is now, why its admission stopped
being a list of names, what was measured to make that change, and what
moved in the SDK census because of it. Three numbers describe every
movement below: how many declarations left a refusal, how many reached
`accepted`, and where the rest went. `accepted` is the only coverage number.

## The rule

[READ swiftgen/swiftgen.go:256-278] A type is a value chain iff it is a
struct of this module that is neither `@frozen` nor generic and has a member
written in its own body. `Generator.valueChain(name)` computes that once from
`Decls` (`Scope == ScopeType`, `ScopeName == ParentType == name`,
`ParentKind == KindStruct && !ParentFrozen && !ParentGeneric`) and
`Generate()` resets the cache. What the chain admits for such a receiver is
unchanged from K2 and is still decided by shape in
`swiftgen/valuechain.go` (`valueChainMethodBinding`): a conformance lift for
a resilient struct parent, mutating Void methods, whole-word Int/Bool/Double
parameters, `UnsafeRawBufferPointer` as `[]byte`, and a non-mutating result
naming a same-module non-frozen non-generic struct, which comes back through
the indirect-result register. Async, throws, static, inout, String
parameters and mutating-with-result are refused as before.

[READ swiftgen/swiftgen.go:190-194] The only knob left is the private
`valueChainsOff`, the sole-cause counterfactual: with it set the generator
admits no chain, which is what it did before this slice. The public
`Generator.ValueChains` field, the `-valuechains` flag of `cmd/swiftgo` and
the `valuechains` manifest key are gone (`swiftgen/doc.go`,
`swiftgen/manifest.go`, `cmd/swiftgo/main.go`, `README.md`,
`docs/binding-a-framework.md`). The three opt-in tests that named
CryptoKit types (`k5_insecure`, `k6_hpke`, `k7_nested_valuechain`) were
moved to `~/tmp/agent-collab/swiftgo/archive-20260902/`; their populations
are now pinned by symbol in `swiftgen/valuechain_movement_darwin_test.go`.

[READ swiftgen/static.go:64] A nested nominal that is not a value chain is
refused as `nested receiver X is not a resilient struct`. The string
`is not part of an admitted value chain` no longer exists in the census.

## Why a list was wrong

K2 measured three facts on CryptoKit's hashers: the self register carries
the address of the caller's storage; a same-module resilient struct result
comes back through x8 into storage sized from its own value witness table;
a member written in a conforming struct's body keeps its direct symbol. None
of the three is a fact about SHA256. A list of names recorded where the
author had looked, not what the convention is, so every other framework's
resilient structs were refused for being unlisted. The change needed one
more measurement: the same three facts on a type that shares nothing with a
hasher but the shape.

## What was measured

[PROVED] Foundation.URL round-trips against Swift.
`swiftgen/urlchain_oracle_darwin_test.go`
(`TestFoundationURLValueChainSDKRoundTrip`, tagged `swiftgenmutation`)
generates Foundation from the SDK interface
(`Foundation.swiftmodule/arm64e-apple-macos.swiftinterface`), asserts
`g.valueChain("URL")`, links the generated package against
`/System/Library/Frameworks/Foundation.framework/Foundation`, and compares
six values with a Swift oracle compiled by `swiftc -O` from the same paths
(`base = <tmp>/fs`, `link = <tmp>/fs/link -> real`):

| # | Go call on the generated package | value |
|---|---|---|
| 1 | `NewURLWithFileURLWithPath(base+"/a/b/c.txt").DeletingLastPathComponent().Path()` | `<base>/a/b` |
| 2 | `.DeletingPathExtension().Path()` on the same URL | `<base>/a/b/c` |
| 3 | `.DeleteLastPathComponent()` twice, then `.Path()` | `<base>/a` |
| 4 | `.Standardize()` on `base+"/a/../a/./b"`, then `.Path()` | `<base>/a/b` |
| 5 | `NewURLWithFileURLWithPath(link).ResolvingSymlinksInPath().Path()` | `<base>/real` |
| 6 | `NewLocaleLanguageCodeWithArg0("en").DebugDescription()` | `en` |

Rows 1, 2 and 5 are non-mutating methods answering URL through the
indirect-result register; rows 3 and 4 are mutating methods that must act on
the receiver's own storage and accumulate; row 6 is an initializer of a
nested resilient struct, the shape `static.go` refused as a nested receiver
before this slice. The child test fails at the first mismatch, before any
Close.

Four RED arms rewrite the generated `foundation.gen.go` on disk and require
the same child test to fail (test lines 165-188):

- A. `DeleteLastPathComponent` no longer executes its plan: the receiver
  keeps its old path (row 3 reads `<base>/a/b/c.txt`).
- B. `DeletingLastPathComponent` returns the receiver's own storage as the
  result: row 1 reads the receiver's path.
- C. the indirect-result register is passed 0 instead of the result's
  storage: the callee's answer never reaches the wrapper.
- D. `NewLocaleLanguageCodeWithArg0` passes `a0 + "x"`: row 6 reads back
  changed.

Run: `SWIFTGO_MUTATION_SUITE_CHILD=1 GOWORK=off go test -count=1 -timeout
90m -tags swiftgenmutation -v -run '^TestFoundationURLValueChainSDKRoundTrip$'
./swiftgen`. Result: PASS in 9.91s; GREEN arm agrees on all six values; each
of A-D "detected: exit status 1". Log: scratchpad `urlchain2.log`.

[PROVED] The chain is the sole cause of the CryptoKit gains.
`swiftgen/valuechain_movement_darwin_test.go` generates CryptoKit with
`valueChainsOff` set and clear: 24 -> 71 accepted, 0 lost, and the 47 gains
are pinned by mangled symbol: 18 SHA-2/SHA-3 members (`init()`,
`update(bufferPointer:)`, `finalize()` on SHA256/384/512 and SHA3_256/384/512,
e.g. `$s9CryptoKit6SHA256V8finalizeAA0C6DigestVyF`), 12 Insecure members,
5 HPKE members and 12 NIST key members. Under the rule the count is 71 with
or without the removed opt-in list (71 -> 71, 0 gained, 0 lost).

[PROVED] The committed CryptoKit output is current. Regenerating
`internal/cryptokit` from the SDK into scratchpad `ck-final/` gives
byte-identical `cryptokit.gen.go`, `cryptokit.gen_test.go`,
`conformance.json` and `swiftgen.json`. `conformance.json` records
`conformance_sole_refusal` 2 -> 0 and no `valuechains` key.
`TestCommittedOutputIsCurrent` itself abstains on this host ("FOREIGN host
partition: ../internal/coreaidelegates not regenerated"), so the byte
comparison above is the evidence, not the gate.

[PROVED] A generated Foundation test package did not compile before this
slice. The first GREEN arm failed at build with
`foundation.gen_test.go:6494:16: lib.NewURL undefined` inside
`verifyURLStartAccessingSecurityScopedResource`. The generated-test emitters
spelled `lib.New<Type>(` for every receiver, but a type with several
initializers names each after its labels (`NewURLWithFileURLWithPath`,
`NewURLWithFileURLWithPathIsDirectory`) and has no bare `New<Type>`. The
same reference is in the pre-slice output (scratchpad `foundation-base/`):
no generated Foundation package had ever been compiled. Fix:
`ReceiverBinding.primaryConstructor()` (`swiftgen/swiftgen.go:535`) names
the first initializer, and the property helper, method helper,
`TestReceiverLifetime`, `TestReceiverPropertySetters`,
`TestClassReceiverLifetime`, `TestCrossHandleValue` and
`generic.go`'s `constructorFor` use it. CryptoKit output is unchanged by
the fix (single-initializer types keep `New<Type>`).

## What moved

[PROVED] SDK census, every `arm64e-apple-macos.swiftinterface` under the
SDK, `go run ./cmd/sdkcensus -o` before (scratchpad `census-phase2b.json`,
generator at 4fbc0c9) and after (`census-vc.json`): 147 frameworks, 50694
declarations.

| | before | after |
|---|---|---|
| accepted | 1597 | 2424 |
| refused | 49097 | 48270 |

Three numbers: **1035 declarations left a refusal bucket, 827 reached
accepted, 208 entered another bucket. 0 accepted declarations were lost.**

Where the 1035 came from (253 buckets): 814 from the 248 `nested receiver X
is not part of an admitted value chain` buckets, which are now empty; 72
from `initializer is ambiguous or unsupported`; 64 from `property accessor
is unresolved or unsupported`; 48 from `mutating-self`; 34 from `receiver
method is ambiguous or unsupported`; 3 elsewhere.

Where the 208 went (76 buckets):

| entered | buckets | refusal |
|---|---|---|
| 70 | 1 | `unavailable: unavailable on macOS` (members of nested types the chain now reaches; the availability check is right to refuse them) |
| 39 | 13 | `nested receiver X is not a resilient struct`: frozen option sets (`Edge.Set` 7, `SquareAzimuth.Set` 5, `VerticalEdge.Set`, `HorizontalEdge.Set`, `VerticalDirection.Set`, `HorizontalDirection.Set`, `NSVerticalDirection.Set`, `NSHorizontalDirection.Set` 3 each, ...) |
| 32 | 13 | result type has no measured Go lowering (`RealityFoundation.TextureResource.Semantic` 14, `Foundation.Notification.Name` 5, `DataFrame` extension methods 3, ...) |
| 29 | 29 | `symbol ... does not resolve`: static getters of nested structs (`CollisionComponent.Options.static`, `Edge.Corner.Set`, `Text.AlignmentStrategy`, `RelevantContext.DateKind`, `AnchoringComponent.TrackingMode`, ...) |
| 18 | 7 | Go-name collisions (`CharacterSet.remove`/`insert` 3 each, `LocalizedStringResource.appendInterpolation` 3, `IndexPath`, `IndexSet`, `DataFrame`) |
| 11 | 11 | `cannot be mangled` (Translation and CoreVideo accessors whose types print as `Module___X`) |
| 9 | 2 | introduced in macOS 26.4 (8) or 26.2 (1); the target is 26.0 |

Per framework (accepted before -> after; only the 39 that moved):

| framework | before | after | gained |
|---|---|---|---|
| Foundation | 268 | 405 | +137 |
| RealityFoundation | 187 | 308 | +121 |
| CreateML | 25 | 96 | +71 |
| StoreKit | 22 | 77 | +55 |
| SwiftUICore | 115 | 169 | +54 |
| CryptoKit | 24 | 71 | +47 |
| SwiftUI | 361 | 407 | +46 |
| LightweightCodeRequirements | 4 | 45 | +41 |
| Network | 19 | 50 | +31 |
| RealityKit | 2 | 23 | +21 |
| _StoreKit_SwiftUI | 22 | 37 | +15 |
| VisionKit | 0 | 15 | +15 |
| Speech | 11 | 26 | +15 |
| GroupActivities | 7 | 21 | +14 |
| _MapKit_SwiftUI | 19 | 32 | +13 |
| _MusicKit_SwiftUI | 0 | 11 | +11 |
| DataDetection | 0 | 11 | +11 |
| Charts | 48 | 58 | +10 |
| _SpriteKit_SwiftUI | 4 | 13 | +9 |
| RelevanceKit | 0 | 9 | +9 |
| ExtensionFoundation | 0 | 8 | +8 |
| AppIntents | 54 | 62 | +8 |
| FoundationModels | 6 | 13 | +7 |
| BackgroundAssets | 2 | 9 | +7 |
| _SceneKit_SwiftUI | 2 | 7 | +5 |
| TabularData | 12 | 17 | +5 |
| CreateMLComponents | 109 | 114 | +5 |
| TipKit | 3 | 7 | +4 |
| SwiftData | 28 | 32 | +4 |
| PaperKit | 8 | 12 | +4 |
| MatterSupport | 1 | 5 | +4 |
| DeveloperToolsSupport | 0 | 4 | +4 |
| _PhotosUI_SwiftUI | 9 | 12 | +3 |
| WidgetKit | 9 | 12 | +3 |
| Symbols | 32 | 35 | +3 |
| ImmersiveMediaSupport | 1 | 3 | +2 |
| IdentityDocumentServices | 0 | 2 | +2 |
| HealthKit | 2 | 4 | +2 |
| DeclaredAgeRange | 4 | 5 | +1 |

[PROVED] The pinned populations in `swiftgen` moved with it, and each pin
records what moved rather than the new number alone:

- SwiftUI accepted baseline 361 -> 407 (`requireAcceptedBaseline` in the
  B3, F1, initializer-census, let-decision, plan-013, step-3, K2,
  top-level-callable-kind, receiver-property-sole and first-blocker tests).
- `TestSwiftUIFirstBlockerCensus`: 5790 -> 5744 refused. 72 left (68
  `nested receiver value chain`, 3 `mutating self storage`, 1 `receiver
  initializer selection`), 46 accepted, 26 reclassified (18 `macOS
  unavailable`, 8 `nested receiver kind`, the new family for the
  `is not a resilient struct` string).
- `TestTopLevelCallableKindSoleCounterfactual`: population 389 -> 346 (1
  init, 42 vars left); next blocker `receiver method selection` 314 -> 271;
  gained/lost/changed still 0/0/0.
- `internal/fixture` ledger (`swiftgen/testdata/swiftfixture.ledger.json`):
  729 declarations, one verdict changed, index 216
  `swiftfixture.SwiftwitnessyImpl.bump:=Swift.Int#false` from refused
  (`mutating-self`) to accepted; refused 370 -> 369. Provenance unchanged
  except `verified_at_commit` 5df245b -> 4fbc0c9 (the parent, as bf93229
  recorded its parent). `TestB0LedgerGate`, `TestB0LedgerProvenanceTeeth`,
  `TestC6ReplayFromRecordedInputs`, `TestC6ReplayMutationTeeth` green.

## Gate

`GOWORK=off SWIFTUI_SIBLING_REPO=/Volumes/tmc/go/src/github.com/tmc/swiftui go test -count=1 -timeout 90m -v ./swiftgen ./internal/cryptokit`
run in the valuechain worktree at 4fbc0c9 plus this slice, finished 17:49 PDT 2026-09-02
(log: scratchpad `vc-gate.log`, 4182 lines).

| package | result | wall |
|---|---|---|
| swiftgen | RUN 1550, PASS 616, FAIL 1, SKIP 1 | 1063s |
| internal/cryptokit | ok | 8.7s |

The one FAIL is `TestSwiftgenMutationSuite`, whose tagged child run has exactly one
red of its own: `TestS1GeneratedCallPlanTeeth`, the S1 null control, which refuses to
score because the swiftui oracle tree at a21543a is dirty (`example_test.go`,
`examples/accessibility/main.go`, `lib_test.go` modified). That is environmental and
predates this slice. The four nested `--- FAIL: TestDifferential` lines in the child
output are the RED arms of the multi-init and UnitPoint oracles reporting that their
planted mutations were caught; each enclosing test PASSes.

## What this does not claim

- Nothing about frozen structs, generic structs, classes or enums as
  receivers changed. `nested receiver X is not a resilient struct` is the
  refusal for all of them, 39 in the census, all frozen option sets.
- The 29 unresolved static getters of nested structs are refused at symbol
  resolution, not admitted; [INFERRED] they are emit-into-client or
  inlinable getters of frozen nested types whose symbol the image does not
  export, which is where the next measurement starts.
- The chain still refuses String parameters, async, throws, static, inout
  and mutating-with-result on a value-chain receiver; none of those was
  measured here.
- `TestS1GeneratedCallPlanTeeth`'s null control depends on the sibling
  swiftui oracle tree being clean; it is not a witness for or against this
  slice.

## Next work, in the order the census ranks it

1. Frozen option sets as nested receivers (39): `Edge.Set` and its kin are
   `@frozen` structs of one `Int8`/`UInt8`/`Int` rawValue; a static getter
   answering one is a register result, not an indirect one.
2. Unresolved nested static getters (29): decide from the image whether the
   symbol exists under another mangling or is emit-into-client.
3. Go-name collisions (18): overloads on a value-chain receiver need the
   label-suffixed names the initializers already get.
4. Result types with no measured lowering (32), led by
   `TextureResource.Semantic` (an enum) and `Notification.Name` (a frozen
   String wrapper).
