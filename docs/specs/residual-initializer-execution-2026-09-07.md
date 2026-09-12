# Residual initializer execution partition, 2026-09-07

Of 1,084 declarations refused as `initializer is ambiguous or unsupported`,
247 passed parameter admission: six subsequently failed initializer symbol
probing, and 241 were discarded by 226 parent-level no-members decisions.
Parameter admission, initializer planning, and symbol discovery do not establish
safe callability, an accepted binding, or an acceptance gain.

This append-only record preserves the finalized execution investigation and its
independent review. It supplements the earlier identity-field enumeration rather
than replacing or retroactively relabeling it. The committed [initializer enumeration](initializer-residual-census-2026-09-06.md)
reports 833 outside and 251 admitted parameter spellings, correcting the
handoff's 834/250 split for Foundation.TimeInterval. Those 251 spelling-admitted
rows are not the executed 247 admission population. An identity
spelling is not a trace of type lowering or its prerequisite branches.

## Provenance

Production source pin: `2dde02b1f696074a9bd94f44160770e89a679652`.
Earlier enumeration record: `e1b18f026175c399d8018eeb445a0970944fcc39`.
The retained census came from the modified `accd4ef` checkout; it is not a
clean-commit measurement. Two later walks of the pinned archive, unmodified
and instrumented, reproduced its 50,694 rows byte for byte. All three detail
files have SHA-256
`70e6cc4112e4553afe81735b22b9674b49f6d0fa0a903b0eb57e78242dcbc15c`.
The extracted archive lacked Git metadata, so source provenance comes from the
receipts, not absent summary commit fields.

Recorded host: m4max.local, arm64, macOS 26.6.2 (25G83), Swift 6.3.3,
Xcode SDK 26.5, deployment target 26.0, Go 1.25.0; `CGO_ENABLED=0`,
`GOWORK=off`, `GOMAXPROCS=4`. Both walks covered 147 frameworks, 2,870 accepted
and 47,824 refused declarations. Their durations were 134.065 and 131.271
seconds, exits zero, stderr empty. Process matching found no competing walker
in 121/119 samples; that is scheduling evidence, not absolute host exclusivity.

Investigator archive: `~/tmp/agent-collab/swiftgo/initializer_trace_20260907_0229`.
Independent review: `~/tmp/agent-collab/swiftgo/initializer-review-20260907-024754`.
Record and candidate inventory:
`~/tmp/agent-collab/swiftgo/initializer-candidate-20260907`.
These persistent local paths are retention locations, not public artifact URLs.
The hashes below make replacement detectable but cannot recover a lost file.

## Complete executed partition

| First terminal branch | Executed decisions | Emitted terminal records | Selected rows |
| --- | ---: | ---: | ---: |
| Body-group prerequisite | 9 declaration decisions | 9 | 9 |
| Parent metadata symbol probe | 8 parent decisions | 8 | 18 |
| Parameter type lowering | 781 initializer decisions | 781 | 781 |
| Lowered parameter whitelist | 29 initializer decisions | 29 | 29 |
| Initializer symbol probe | 6 initializer decisions | 6 | 6 |
| Parent has no bound method, property, or subscript | 226 parent decisions | 241 | 241 |
| Total selected rows | | | 1,084 |

All 1,084 selected identities on 802 parent keys were explained. Their complete
initializer sibling join touched 1,351 identities, each with one terminal record.
Missing, duplicate, and unexplained selected identities were each 0/1,084;
missing and duplicate joined terminal identities were each 0/1,351. Exactly
1,057 selected initializers entered the loop; 27 stopped at prerequisites.
Of those visited, 810 failed parameters and 247 passed. The raw trace has
15,086 events, including 4,245 events touching selected identities.

The 241 fanout records do not mean 241 independent no-members checks. The
primary receiver pass visits each parent group once. The branch emits each
selected valid initializer's identity after parameters, mangling, symbol probe,
result planning, and constructor naming; the recorded terminal selection is
still a refusal. Original source locations at the pin are
`swiftgen/swiftgen.go@b6bc5fb79112:3142` (initializer probe) and `:3244` (no-members return).
Instrumented branch sites are retained in `final-instrumentation.patch` and
`selected-paths.jsonl`.

## Qualification and limits

Four synthetic Go-only branch witnesses qualified metadata failure, parameter
failure, initializer-probe failure, and no-members refusal. Constant-stage
mutations failed; `cp` restoration and `diff -q` preceded green reruns. The final
Go JSON stream has five named passing executions (parent plus four subtests),
zero skips. An unmatched selector exited Go with zero but was rejected because
0/3 expected named events ran. These are targeted tests, not the full package.

Retained-trace controls left census output intact: disabled sink failed at
0/1,084 explained; removing one identity failed at 1,083/1,084. These qualify
the offline verifier, not a separately mutated live sink. The reviewer rebuilt
both executables without new walks and obtained byte-identical hashes; all
1,125 pinned archive files matched the baseline tree. Source/binary equality
and process records are not a tamper-proof event log.

The author of this record did not author or certify the earlier initializer
claims. This lane independently replayed branch identities/order from retained
files and enumerated the candidate inventory. It ran no Go test, Swift build,
SDK walk, runtime probe, generator relaxation, or consumer dylib. The fixture
was untouched. Classifier conclusions were not used. Foreign-extension scope
remains unresolved. Runtime work remains behind the independent committed
qualified classifier-audit barrier.

## Reproduction

Offline candidate inventory and selected-path checks (no runtime work):

```sh
# Run from the repository root. All inputs are explicit; output stays in scratch.
TRACE="$HOME/tmp/agent-collab/swiftgo/initializer_trace_20260907_0229"
OUT="$HOME/tmp/agent-collab/swiftgo/initializer-replay-new"
python3 docs/specs/residual-initializer-execution-2026-09-07.py   --detail "$TRACE/baseline-detail.jsonl"   --paths "$TRACE/selected-paths.jsonl" --trace "$TRACE/trace.jsonl" --out "$OUT"
# Repeat the same command with --mutation drop-path: must exit 1.
# Repeat with --mutation disable-matcher: must exit 1.
# Repeat without --mutation: must exit 0.
```

The disabled matcher is used by both the calibration and actual consumer scan.
Both mutations of the final committed-script candidate were personally observed
exiting one; baseline and restored executions exited zero. Exact commands and
exits are retained in final-script-controls.json. This script uses only Python
stdlib and does not depend on a checkout-relative or hardcoded input path.
`population.jsonl` enumerates all 241 initializers, their exact event IDs, every
same-parent non-init row, accepted formal matches and accepted receiver matches.
`summary.json` preserves nonzero denominators. The matcher follows pinned `swiftgen/swiftgen.go@b6bc5fb79112:3458-3510`: functions encode
parameters as `:label=type#inout`; initializers and subscripts use balanced
parentheses, with subscript results after the closing parenthesis. Nine
calibrations cover these encodings, closure parameters, result-only mentions,
callee-only mentions and nested nominal prefixes. The matcher requires a complete
qualified nominal token in those formal regions. This corrects the superseded
scratch scan that looked only for parentheses and therefore skipped ordinary
function parameters. The corrected scan still finds zero matches.
It does not infer a parameter from a callee name or a return type.

Original investigator offline reproduction writes verification reports: first
copy its archive to a new `~/tmp` directory if preserving original receipts.
Run `python3 verify.py baseline`, `python3 verify.py trace`, then
`python3 replay_trace.py disabled_sink` and
`python3 verify.py trace disabled_sink.jsonl disabled_sink-verification`;
likewise `dropped_identity`. Both mutated verifiers must exit one.

Historical live commands below are provenance, not authorization to rerun them:

```sh
# In the pinned archive before instrumentation:
GOWORK=off CGO_ENABLED=0 GOMAXPROCS=4 go build -o "$OUT/sdkcensus-baseline" ./cmd/sdkcensus
# In the pinned archive after applying final-instrumentation.patch:
GOWORK=off CGO_ENABLED=0 GOMAXPROCS=4 go build -o "$OUT/sdkcensus-instrumented" ./cmd/sdkcensus
# OUT is an absolute fresh directory below ~/tmp.
"$OUT/sdkcensus-baseline" -target 26.0 -o "$OUT/baseline-summary.json" -detail "$OUT/baseline-detail.jsonl"
```

For the instrumented trace, use the retained `run_walk.py` and its receipt;
the trace environment and external timeout must be reproduced, not guessed.
`environment.json` records build paths; `run_tests.py` and each test receipt
record exact source-file arguments, named-event guards, and environment.
Every historical Go test used separate `-count=1 -timeout 90m` arguments.

## Bounded candidate search: ABORT

All 241 initializer rows / 226 parents were searched against each of the 2,870
accepted census rows. Zero initializers had an accepted operation naming their
qualified nominal in formal arguments; zero had an accepted receiver-bound
non-init member. Ten initializers matched 79 same-parent accepted rows, all
without a constructed receiver dependency. Factories and static constants do
not observe a newly initialized value. Nested nominal types are distinct.

The closest concrete lead was
`CreateMLComponents.JointKey.init(rawValue: Swift.String)` (index 670). Its
`rawValue` getter, index 669, is refused with the String/Optional setter-pair
measurement reason; 40 accepted JointKey rows are constants returning values.
A getter round trip could provide a semantic oracle, but this census does not
establish the getter as an already accepted operation. No planned oracle build
or direct-call experiment was run. Constructor symbol success alone cannot
close that gap.

This is NOT-FOUND on the finite retained accepted-operation surface, not an
IMPOSSIBLE classification or proof that no Swift consumer exists. It leaves
protocol-witness consumers, unqualified/alias type spellings, generic or erased
consumers, and new direct-getter qualification unresolved. Existing generic
witness-call tests do not supply a particular candidate's protocol requirement
ABI and independent semantic oracle. `swifthashed` only admits Int/Double/String
elements, so it supplies no ready nominal-value consumer here. VWT metadata or
allocation observations do not by themselves distinguish initializer semantics.
No candidate met all requested feasibility conditions within this bounded lane.

## Artifact hashes

Baseline binary:
`5e7906647dc811b6968962bb4be1e89a19fbdf651daa472405c938bfe31c2cf8`.
Instrumented binary:
`fb862efa52c1a62779149c4443965075addba188b6caab106207c485fee6847d`.

| Retained file | SHA-256 |
| --- | --- |
| `initializer_trace_20260907_0229/RECEIPT.md` | `c5603188da6c03e8abe51268a37620a044b1c9e17ba539bc303c65effc12383b` |
| `initializer_trace_20260907_0229/baseline-detail.jsonl` | `70e6cc4112e4553afe81735b22b9674b49f6d0fa0a903b0eb57e78242dcbc15c` |
| `initializer_trace_20260907_0229/instrumented-detail.jsonl` | `70e6cc4112e4553afe81735b22b9674b49f6d0fa0a903b0eb57e78242dcbc15c` |
| `initializer_trace_20260907_0229/selected-paths.jsonl` | `54e8540a965e9257f0bd9339e6fc10e6ea1411034513a5d4eba6b3e4c7c4fb27` |
| `initializer_trace_20260907_0229/trace.jsonl` | `8ae828ea7d9cf398227dbafd242622936942da0ee5ad11d08fa5917b859f77d1` |
| `initializer_trace_20260907_0229/cause-partition.json` | `69bb68f58ae705ad7aa7aef607e8158834a8b06d8e84b56d4d43dd2b3af261c9` |
| `initializer_trace_20260907_0229/environment.json` | `1df2b6c4886acd486a7573b9764ab8beefa94b7b387fa29817b17e9a6a5ae238` |
| `initializer_trace_20260907_0229/qualification.json` | `7426e92b62e6ad58acd38a99d7bdc66954f2b7331a841bbae26853e4a9326a30` |
| `initializer_trace_20260907_0229/final-instrumentation.patch` | `98478c058d02242ff8666da7c15af0d50fe53c26f566199f2145658613acf407` |
| `initializer_trace_20260907_0229/artifact-hashes.json` | `b1b0c173496f8e0ea963523603452013efaf87945b9f03b2d65ef22ddcf9b3c2` |
| `initializer_trace_20260907_0229/verify.py` | `bd38ccb9c41b7b7b30e50bb5d09161d7a09b23f313fb083840727694c84949c9` |
| `initializer_trace_20260907_0229/replay_trace.py` | `ec5a76fa411bff1116a657243a2c417c7f020daf55d4f448896e55bc18c87c3f` |
| `initializer_trace_20260907_0229/run_tests.py` | `cdc12ea8d4ae61227187dab7dce53c01c49414de45d1bd2de5703f811f333c51` |
| `initializer_trace_20260907_0229/run_walk.py` | `724a32a8a78099fc78523b0ee6859d85e21729d455b306b9294da9b23be129d2` |
| `initializer-review-20260907-024754/receipt.md` | `c4b28f8b7fe8b55974df4f3b8197dc8416fb690688777ca4aa2ba6e7a69da8aa` |
| `initializer-candidate-20260907/population.jsonl` | `ba2fe0c031486ec530754e7700627634b1755f94162e2226444f5aa680d14458` |
| `initializer-candidate-20260907/summary.json` | `ab8d478c08dd81691945eb6451acb91cde46f52031c8e68b5bdfb21ff39eeb68` |
| `specs/residual-initializer-execution-2026-09-07.py` | `358d0cd78a493568d32f3f4da7cdcb99f03f5e84897748312a0425794d6a08c1` |
| `initializer-candidate-20260907/final-script-controls.json` | `c1dcbbef34b97d8665666cbf6e0f56be6427dd24e5262ac05d1dee0f431a78ac` |

## Enumerated no-members population

Each listed row has zero accepted formal consumers and zero accepted
receiver-bound non-init members under the rule above. Full sibling refusals
are retained in population.jsonl; the table enumerates every inspected input.

| Framework index | Initializer identity | Trace event |
| --- | --- | ---: |
| Accessibility 72 | `Accessibility.AccessibilityNotification.Announcement.init(_: Swift.String)` | 22 |
| Accessibility 80 | `Accessibility.AccessibilityNotification.PageScrolled.init(_: Swift.String)` | 38 |
| AppIntents 20 | `AppIntents.AssistantSchema.EnumSchema.init(_: Swift.String)` | 1994 |
| AppIntents 78 | `AppIntents.AssistantSchema.IntentSchema.init(_: Swift.String)` | 2058 |
| AppIntents 253 | `AppIntents.TypeDisplayRepresentation.init(stringLiteral: Swift.String)` | 2045 |
| AppIntents 292 | `AppIntents.IntentDescription.init(stringLiteral: Swift.String)` | 1946 |
| AppIntents 294 | `AppIntents.AssistantSchema.EntitySchema.init(_: Swift.String)` | 1882 |
| AppIntents 432 | `AppIntents.OpenURLIntent.init()` | 2053 |
| AppIntents 770 | `AppIntents.NegativeAppShortcutPhrase.init(_: Swift.String)` | 2014 |
| AppIntents 774 | `AppIntents.NegativeAppShortcutPhrase.StringInterpolation.init(literalCapacity: Swift.Int, interpolationCount: Swift.Int)` | 2029 |
| AppIntents 887 | `AppIntents.IntentDialog.init(stringLiteral: Swift.String)` | 1973 |
| AppIntents 2323 | `AppIntents.AppDependencyManager.init()` | 1921 |
| AppIntents 2493 | `AppIntents.DisplayRepresentation.init(stringLiteral: Swift.String)` | 1876 |
| AppIntents 2511 | `AppIntents.IntentCollectionSize.init(integerLiteral: Swift.Int)` | 1942 |
| AppIntents 2839 | `AppIntents.EmptySnippetIntent.init()` | 1959 |
| CoreML 316 | `CoreML.MLOptimizationHints.init()` | 2993 |
| CreateMLComponents 172 | `CreateMLComponents.RandomImageCropper.init(targetWidth: Swift.Double, targetHeight: Swift.Double)` | 3980 |
| CreateMLComponents 306 | `CreateMLComponents.HumanBodyActionPeriodPredictor.init()` | 4025 |
| CreateMLComponents 603 | `CreateMLComponents.HumanBodyPoseExtractor.init()` | 3919 |
| CreateMLComponents 607 | `CreateMLComponents.HumanHandPoseExtractor.init()` | 4011 |
| CreateMLComponents 651 | `CreateMLComponents.ImageReader.init()` | 3960 |
| CreateMLComponents 662 | `CreateMLComponents.ImageScaler.init(targetWidth: Swift.Double)` | 3931 |
| CreateMLComponents 663 | `CreateMLComponents.ImageScaler.init(targetHeight: Swift.Double)` | 3932 |
| CreateMLComponents 670 | `CreateMLComponents.JointKey.init(rawValue: Swift.String)` | 3974 |
| CreateMLComponents 776 | `CreateMLComponents.MetricsKey.init(rawValue: Swift.String)` | 3969 |
| CreateMLComponents 1186 | `CreateMLComponents.HumanBodyActionCounter.init()` | 4003 |
| CreateMLComponents 1424 | `CreateMLComponents.VideoReader.init()` | 4041 |
| CryptoKit 346 | `CryptoKit.AES.GCM.Nonce.init()` | 4294 |
| CryptoKit 351 | `CryptoKit.ChaChaPoly.Nonce.init()` | 4240 |
| DataDetection 16 | `DataDetection.DataDetector.Options.init()` | 4430 |
| DeveloperToolsSupport 44 | `DeveloperToolsSupport.PreviewUnavailable.init()` | 4453 |
| ExtensionFoundation 46 | `ExtensionFoundation.AppExtensionPoint.EnhancedSecurity.init(_: Swift.Bool)` | 4538 |
| Foundation 423 | `Foundation.Morphology.init()` | 5911 |
| Foundation 608 | `Foundation.AttributeContainer.init()` | 5639 |
| Foundation 666 | `Foundation.AttributedString.CharacterView.init()` | 6021 |
| Foundation 765 | `Foundation.AttributedString.UnicodeScalarView.init()` | 6126 |
| Foundation 882 | `Foundation.AttributedSubstring.init()` | 5714 |
| Foundation 2210 | `Foundation.JSONDecoder.init()` | 5827 |
| Foundation 2232 | `Foundation.JSONEncoder.init()` | 5619 |
| Foundation 4675 | `Foundation.PropertyListDecoder.init()` | 5915 |
| Foundation 4686 | `Foundation.PropertyListEncoder.init()` | 6098 |
| Foundation 5355 | `Foundation.Calendar.CalendarDayChangedMessage.init()` | 5632 |
| Foundation 5360 | `Foundation.Date.SystemClockDidChangeMessage.init()` | 5897 |
| Foundation 5432 | `Foundation.Locale.CurrentLocaleDidChangeMessage.init()` | 6084 |
| Foundation 5786 | `Foundation.ErrorUserInfoKey.init(rawValue: Swift.String)` | 5937 |
| FoundationModels 190 | `FoundationModels.Transcript.TextSegment.init(id: Swift.String, content: Swift.String)` | 6312 |
| FoundationModels 325 | `FoundationModels.DynamicGenerationSchema.init(referenceTo: Swift.String)` | 6366 |
| IdentityDocumentServices 1 | `IdentityDocumentServices.IdentityDocumentWebPresentmentRawRequestValidator.init()` | 6543 |
| LightweightCodeRequirements 122 | `LightweightCodeRequirements.IsInitProcess.init()` | 6825 |
| LightweightCodeRequirements 123 | `LightweightCodeRequirements.IsInitProcess.init(_: Swift.Bool)` | 6826 |
| LightweightCodeRequirements 127 | `LightweightCodeRequirements.IsMainBinary.init()` | 6768 |
| LightweightCodeRequirements 128 | `LightweightCodeRequirements.IsMainBinary.init(_: Swift.Bool)` | 6769 |
| LightweightCodeRequirements 132 | `LightweightCodeRequirements.IsSIPProtected.init()` | 6834 |
| LightweightCodeRequirements 133 | `LightweightCodeRequirements.IsSIPProtected.init(_: Swift.Bool)` | 6835 |
| LightweightCodeRequirements 156 | `LightweightCodeRequirements.SigningIdentifier.init(_: Swift.String)` | 6775 |
| LightweightCodeRequirements 162 | `LightweightCodeRequirements.TeamIdentifier.init(_: Swift.String)` | 6747 |
| LightweightCodeRequirements 168 | `LightweightCodeRequirements.TeamIdentifierMatchesCurrentProcess.init()` | 6783 |
| LightweightCodeRequirements 169 | `LightweightCodeRequirements.TeamIdentifierMatchesCurrentProcess.init(_: Swift.Bool)` | 6784 |
| MusicKit 1188 | `MusicKit.MusicUserTokenProvider.init()` | 7073 |
| Network 54 | `Network.TXTRecordDecoder.init()` | 7220 |
| Network 322 | `Network.NWPathMonitor.init()` | 7204 |
| Network 567 | `Network.QUIC.ProtocolStorage.init()` | 7290 |
| Network 670 | `Network.NetworkJSONCoder.init()` | 7234 |
| Network 674 | `Network.NetworkPropertyListCoder.init()` | 7254 |
| PencilKit 85 | `PencilKit.PKLassoTool.init()` | 7381 |
| PencilKit 110 | `PencilKit.PKDrawing.init()` | 7387 |
| RealityFoundation 47 | `RealityFoundation.__RKSimulationSceneCoordinator.init()` | 9195 |
| RealityFoundation 202 | `RealityFoundation.__RealityFileURLResolver.init()` | 8601 |
| RealityFoundation 547 | `RealityFoundation.EntityQuery.init()` | 8625 |
| RealityFoundation 808 | `RealityFoundation.__RKRuntimeSceneCoordinator.init()` | 8719 |
| RealityFoundation 970 | `RealityFoundation.SceneRealityCoordinateSpace.init()` | 8826 |
| RealityFoundation 974 | `RealityFoundation.CameraRealityCoordinateSpace.init()` | 9097 |
| RealityFoundation 1008 | `RealityFoundation.__REAssetIdentifier.init(stringLiteral: Swift.String)` | 9030 |
| RealityFoundation 1009 | `RealityFoundation.__REAssetIdentifier.init(_: Swift.String)` | 9031 |
| RealityFoundation 1447 | `RealityFoundation.PortalMaterial.init()` | 8978 |
| RealityFoundation 1543 | `RealityFoundation.SpotLightComponent.Shadow.init()` | 9505 |
| RealityFoundation 1903 | `RealityFoundation.HoverEffectComponent.init()` | 9321 |
| RealityFoundation 2179 | `RealityFoundation.WorldComponent.init()` | 8631 |
| RealityFoundation 2360 | `RealityFoundation.__Downsampling.Factor.init(mipmapOffset: Swift.Int)` | 9001 |
| RealityFoundation 2361 | `RealityFoundation.__Downsampling.Factor.init(value: Swift.Int)` | 9002 |
| RealityFoundation 2367 | `RealityFoundation.__Downsampling.Minimal.init()` | 9262 |
| RealityFoundation 2370 | `RealityFoundation.__Downsampling.SkipHighResolution.init(_: Swift.Int)` | 8853 |
| RealityFoundation 2493 | `RealityFoundation.__RKActiveSceneManager.init()` | 9352 |
| RealityFoundation 2502 | `RealityFoundation.__SkyboxComponent.init()` | 9585 |
| RealityFoundation 2622 | `RealityFoundation.MeshDescriptor.init(name: Swift.String)` | 9148 |
| RealityFoundation 3308 | `RealityFoundation.__SkyboxMaterial.init()` | 9238 |
| RealityFoundation 3508 | `RealityFoundation.PhysicsMotionComponent.init()` | 9498 |
| RealityFoundation 3517 | `RealityFoundation.AnimationLibraryComponent.init()` | 8639 |
| RealityFoundation 3876 | `RealityFoundation.JointTransforms.init()` | 9513 |
| RealityFoundation 3888 | `RealityFoundation.BlendShapeWeights.init()` | 9328 |
| RealityFoundation 3944 | `RealityFoundation.__RKEntityLookupTable.init()` | 8547 |
| RealityFoundation 4249 | `RealityFoundation.MeshInstancesComponent.init()` | 8793 |
| RealityFoundation 4431 | `RealityFoundation.MaterialParameters.Texture.Sampler.init()` | 8557 |
| RealityFoundation 4467 | `RealityFoundation.GeometricPinsComponent.init()` | 9010 |
| RealityFoundation 4964 | `RealityFoundation.PhotogrammetrySession.Configuration.CustomDetailSpecification.init()` | 9517 |
| RealityFoundation 5254 | `RealityFoundation.PhysicsSimulationComponent.init()` | 9346 |
| RealityFoundation 5768 | `RealityFoundation.PortalCrossingComponent.init()` | 9570 |
| RealityFoundation 5773 | `RealityFoundation.PhysicsJointsComponent.init()` | 9117 |
| SwiftUI 257 | `SwiftUI.ColumnNavigationViewStyle.init()` | 12105 |
| SwiftUI 282 | `SwiftUI.DefaultButtonStyle.init()` | 11980 |
| SwiftUI 309 | `SwiftUI.ButtonToggleStyle.init()` | 12298 |
| SwiftUI 353 | `SwiftUI.GlassButtonStyle.init()` | 12209 |
| SwiftUI 363 | `SwiftUI.DefaultLabelStyle.init()` | 11720 |
| SwiftUI 383 | `SwiftUI.ScrollTargetBehaviorProperties.init()` | 11992 |
| SwiftUI 404 | `SwiftUI.BorderlessButtonStyle.init()` | 11614 |
| SwiftUI 472 | `SwiftUI.ColumnsFormStyle.init()` | 12302 |
| SwiftUI 502 | `SwiftUI.DefaultTextFieldStyle.init()` | 11761 |
| SwiftUI 630 | `SwiftUI.DefaultListStyle.init()` | 11927 |
| SwiftUI 731 | `SwiftUI.SidebarListStyle.init()` | 11684 |
| SwiftUI 808 | `SwiftUI.TitleBarWindowStyle.init()` | 12085 |
| SwiftUI 827 | `SwiftUI.BorderedButtonMenuStyle.init()` | 11797 |
| SwiftUI 884 | `SwiftUI.GlassProminentButtonStyle.init()` | 12373 |
| SwiftUI 979 | `SwiftUI.DefaultWindowToolbarStyle.init()` | 11873 |
| SwiftUI 1100 | `SwiftUI.AutomaticLabeledContentStyle.init()` | 11975 |
| SwiftUI 1180 | `SwiftUI.WindowMenuBarExtraStyle.init()` | 12306 |
| SwiftUI 1185 | `SwiftUI.LinearProgressViewStyle.init()` | 11622 |
| SwiftUI 1190 | `SwiftUI.AutomaticImmersionStyle.init()` | 12278 |
| SwiftUI 1192 | `SwiftUI.PagingScrollTargetBehavior.init()` | 11662 |
| SwiftUI 1248 | `SwiftUI.CircularProgressViewStyle.init()` | 12459 |
| SwiftUI 1434 | `SwiftUI.RadioGroupPickerStyle.init()` | 12214 |
| SwiftUI 1442 | `SwiftUI.InsetListStyle.init()` | 11648 |
| SwiftUI 1443 | `SwiftUI.InsetListStyle.init(alternatesRowBackgrounds: Swift.Bool)` | 11649 |
| SwiftUI 1457 | `SwiftUI.LinkButtonStyle.init()` | 11688 |
| SwiftUI 1513 | `SwiftUI.DefaultWindowStyle.init()` | 12475 |
| SwiftUI 1587 | `SwiftUI.PullDownMenuBarExtraStyle.init()` | 11817 |
| SwiftUI 1787 | `SwiftUI.InlinePickerStyle.init()` | 12419 |
| SwiftUI 1858 | `SwiftUI.PaletteControlGroupStyle.init()` | 12310 |
| SwiftUI 1903 | `SwiftUI.SidebarAdaptableTabViewStyle.init()` | 12382 |
| SwiftUI 1934 | `SwiftUI.RoundedBorderTextFieldStyle.init()` | 12449 |
| SwiftUI 2032 | `SwiftUI.TableColumnCustomizationBehavior.init()` | 12323 |
| SwiftUI 2117 | `SwiftUI.AutomaticControlGroupStyle.init()` | 11969 |
| SwiftUI 2121 | `SwiftUI.DefaultGroupBoxStyle.init()` | 11773 |
| SwiftUI 2194 | `SwiftUI.PlainButtonStyle.init()` | 12343 |
| SwiftUI 2235 | `SwiftUI.Divider.init()` | 12219 |
| SwiftUI 2239 | `SwiftUI.ButtonMenuStyle.init()` | 11728 |
| SwiftUI 2344 | `SwiftUI.AccessoryBarButtonStyle.init()` | 12282 |
| SwiftUI 2348 | `SwiftUI.AccessoryBarActionButtonStyle.init()` | 11765 |
| SwiftUI 2467 | `SwiftUI.HiddenTitleBarWindowStyle.init()` | 11877 |
| SwiftUI 2470 | `SwiftUI.IconOnlyLabelStyle.init()` | 11860 |
| SwiftUI 2483 | `SwiftUI.AccessibilityTechnologies.init()` | 12110 |
| SwiftUI 2755 | `SwiftUI.DefaultPickerStyle.init()` | 12135 |
| SwiftUI 2914 | `SwiftUI.PlainListStyle.init()` | 11834 |
| SwiftUI 3120 | `SwiftUI.CheckboxToggleStyle.init()` | 11864 |
| SwiftUI 3152 | `SwiftUI.InsetTableStyle.init()` | 12349 |
| SwiftUI 3153 | `SwiftUI.InsetTableStyle.init(alternatesRowBackgrounds: Swift.Bool)` | 12350 |
| SwiftUI 3166 | `SwiftUI.SegmentedPickerStyle.init()` | 12251 |
| SwiftUI 3194 | `SwiftUI.TabBarOnlyTabViewStyle.init()` | 12264 |
| SwiftUI 3213 | `SwiftUI.__UniversalListStyle.init()` | 12199 |
| SwiftUI 3287 | `SwiftUI.EmptyCommands.init()` | 11654 |
| SwiftUI 3365 | `SwiftUI.PullDownMenuButtonStyle.init()` | 11997 |
| SwiftUI 3368 | `SwiftUI.BorderlessPullDownMenuButtonStyle.init()` | 12019 |
| SwiftUI 3371 | `SwiftUI.BorderlessButtonMenuButtonStyle.init()` | 12391 |
| SwiftUI 3374 | `SwiftUI._TexturedPullDownMenuButtonStyle.init()` | 12121 |
| SwiftUI 3377 | `SwiftUI.TextEditingCommands.init()` | 11842 |
| SwiftUI 3380 | `SwiftUI.TextFormattingCommands.init()` | 12146 |
| SwiftUI 3415 | `SwiftUI.PlainWindowStyle.init()` | 11604 |
| SwiftUI 3461 | `SwiftUI.PalettePickerStyle.init()` | 12327 |
| SwiftUI 3584 | `SwiftUI.SelectionShapeStyle.init()` | 12033 |
| SwiftUI 3589 | `SwiftUI.DefaultMenuButtonStyle.init()` | 12395 |
| SwiftUI 3593 | `SwiftUI.TitleAndIconLabelStyle.init()` | 12001 |
| SwiftUI 3648 | `SwiftUI.GroupedFormStyle.init()` | 12268 |
| SwiftUI 3680 | `SwiftUI.DefaultNavigationViewStyle.init()` | 11936 |
| SwiftUI 3717 | `SwiftUI.DragConfiguration.init(allowMove: Swift.Bool)` | 11746 |
| SwiftUI 3718 | `SwiftUI.DragConfiguration.init(allowMove: Swift.Bool, allowDelete: Swift.Bool)` | 11747 |
| SwiftUI 3823 | `SwiftUI.DefaultMenuStyle.init()` | 12225 |
| SwiftUI 3927 | `SwiftUI.NavigationControlGroupStyle.init()` | 12023 |
| SwiftUI 3941 | `SwiftUI.ToolbarCommands.init()` | 12037 |
| SwiftUI 3944 | `SwiftUI.SidebarCommands.init()` | 12051 |
| SwiftUI 3947 | `SwiftUI.InspectorCommands.init()` | 11895 |
| SwiftUI 3950 | `SwiftUI.ImportFromDevicesCommands.init()` | 11846 |
| SwiftUI 3966 | `SwiftUI.AutomaticMenuBarExtraStyle.init()` | 12074 |
| SwiftUI 3971 | `SwiftUI.DefaultProgressViewStyle.init()` | 12232 |
| SwiftUI 4061 | `SwiftUI.BorderlessButtonMenuStyle.init()` | 11669 |
| SwiftUI 4062 | `SwiftUI.BorderlessButtonMenuStyle.init(showsMenuIndicator: Swift.Bool)` | 11670 |
| SwiftUI 4083 | `SwiftUI.MenuControlGroupStyle.init()` | 11674 |
| SwiftUI 4087 | `SwiftUI.CompactMenuControlGroupStyle.init()` | 12490 |
| SwiftUI 4120 | `SwiftUI.PlainTextFieldStyle.init()` | 11850 |
| SwiftUI 4128 | `SwiftUI.BorderedButtonStyle.init()` | 11791 |
| SwiftUI 4149 | `SwiftUI.DefaultTabViewStyle.init()` | 11801 |
| SwiftUI 4157 | `SwiftUI.PlainTextEditorStyle.init()` | 12425 |
| SwiftUI 4255 | `SwiftUI.FullImmersionStyle.init()` | 11805 |
| SwiftUI 4384 | `SwiftUI.DoubleColumnNavigationViewStyle.init()` | 12339 |
| SwiftUI 4491 | `SwiftUI.StepperFieldDatePickerStyle.init()` | 11629 |
| SwiftUI 4494 | `SwiftUI.FieldDatePickerStyle.init()` | 12170 |
| SwiftUI 4497 | `SwiftUI.GraphicalDatePickerStyle.init()` | 11679 |
| SwiftUI 4501 | `SwiftUI.AutomaticTableStyle.init()` | 11907 |
| SwiftUI 4509 | `SwiftUI.DefaultToggleStyle.init()` | 12494 |
| SwiftUI 4520 | `SwiftUI._Previewable.init()` | 12331 |
| SwiftUI 4524 | `SwiftUI.BorderedListStyle.init()` | 12366 |
| SwiftUI 4525 | `SwiftUI.BorderedListStyle.init(alternatesRowBackgrounds: Swift.Bool)` | 12367 |
| SwiftUI 4640 | `SwiftUI.UnifiedWindowToolbarStyle.init()` | 12431 |
| SwiftUI 4641 | `SwiftUI.UnifiedWindowToolbarStyle.init(showsTitle: Swift.Bool)` | 12432 |
| SwiftUI 4709 | `SwiftUI.CompactDatePickerStyle.init()` | 12176 |
| SwiftUI 4712 | `SwiftUI._OverlayLayout.init(contentIndex: Swift.Int?)` | 12436 |
| SwiftUI 4787 | `SwiftUI.FocusedValues.init()` | 12236 |
| SwiftUI 4792 | `SwiftUI.GroupedTabViewStyle.init()` | 11777 |
| SwiftUI 5039 | `SwiftUI.SquareBorderTextFieldStyle.init()` | 11922 |
| SwiftUI 5104 | `SwiftUI.BorderedProminentButtonStyle.init()` | 12257 |
| SwiftUI 5205 | `SwiftUI.BorderedTableStyle.init()` | 12127 |
| SwiftUI 5206 | `SwiftUI.BorderedTableStyle.init(alternatesRowBackgrounds: Swift.Bool)` | 12128 |
| SwiftUI 5240 | `SwiftUI._MenuButtonStyleConfiguration.init()` | 12355 |
| SwiftUI 5305 | `SwiftUI.TitleOnlyLabelStyle.init()` | 11949 |
| SwiftUI 5384 | `SwiftUI.PopUpButtonPickerStyle.init()` | 12080 |
| SwiftUI 5470 | `SwiftUI.DefaultDocumentGroupLaunchActions.init()` | 11696 |
| SwiftUI 5555 | `SwiftUI.AutomaticFormStyle.init()` | 12191 |
| SwiftUI 5574 | `SwiftUI.ExpandedWindowToolbarStyle.init()` | 11610 |
| SwiftUI 5577 | `SwiftUI.WindowBackgroundShapeStyle.init()` | 12274 |
| SwiftUI 5582 | `SwiftUI.MenuPickerStyle.init()` | 12055 |
| SwiftUI 5613 | `SwiftUI.WindowDragGesture.init()` | 12059 |
| SwiftUI 5670 | `SwiftUI.SwitchToggleStyle.init()` | 12513 |
| SwiftUI 5813 | `SwiftUI._DisclosureIndicator.init()` | 12151 |
| SwiftUI 5870 | `SwiftUI.UnifiedCompactWindowToolbarStyle.init()` | 11955 |
| SwiftUI 5871 | `SwiftUI.UnifiedCompactWindowToolbarStyle.init(showsTitle: Swift.Bool)` | 11956 |
| SwiftUICore 469 | `SwiftUICore.EveryMinuteTimelineSchedule.init()` | 13372 |
| SwiftUICore 944 | `SwiftUICore.OpacityTransition.init()` | 13225 |
| SwiftUICore 1095 | `SwiftUICore.AccessibilityTraits.init()` | 13135 |
| SwiftUICore 1118 | `SwiftUICore.LocalizedStringKey.StringInterpolation.init(literalCapacity: Swift.Int, interpolationCount: Swift.Int)` | 13365 |
| SwiftUICore 1182 | `SwiftUICore.EnabledTextSelectability.init()` | 13058 |
| SwiftUICore 1185 | `SwiftUICore.DisabledTextSelectability.init()` | 13347 |
| SwiftUICore 1819 | `SwiftUICore.SeparatorShapeStyle.init()` | 13403 |
| SwiftUICore 1931 | `SwiftUICore.LayoutProperties.init()` | 13157 |
| SwiftUICore 1945 | `SwiftUICore.ViewSpacing.init()` | 13161 |
| SwiftUICore 1987 | `SwiftUICore.SlideTransition.init()` | 13383 |
| SwiftUICore 3653 | `SwiftUICore._TestApp.init()` | 13098 |
| SwiftUICore 3717 | `SwiftUICore.IdentityTransition.init()` | 13173 |
| SwiftUICore 3727 | `SwiftUICore.EmptyVisualEffect.init()` | 13230 |
| SwiftUICore 3743 | `SwiftUICore.LocalCoordinateSpace.init()` | 13072 |
| SwiftUICore 3747 | `SwiftUICore.GlobalCoordinateSpace.init()` | 13086 |
| SwiftUICore 4382 | `SwiftUICore.TintShapeStyle.init()` | 13114 |
| TabularData 121 | `TabularData.JSONReadingOptions.init()` | 13549 |
| TipKit 144 | `TipKit.Tips.IgnoresDisplayFrequency.init(_: Swift.Bool)` | 13730 |
| TipKit 146 | `TipKit.Tips.MaxDisplayCount.init(_: Swift.Int)` | 13757 |
| TipKit 148 | `TipKit.Tips.MaxDisplayDuration.init(_: Foundation.TimeInterval)` | 13734 |
| Translation 9 | `Translation.LanguageAvailability.init()` | 13783 |
| _StoreKit_SwiftUI 14 | `_StoreKit_SwiftUI.AutomaticProductViewStyle.init()` | 15004 |
| _StoreKit_SwiftUI 61 | `_StoreKit_SwiftUI.RegularProductViewStyle.init()` | 15009 |
| _StoreKit_SwiftUI 218 | `_StoreKit_SwiftUI.LargeProductViewStyle.init()` | 15062 |
| _StoreKit_SwiftUI 253 | `_StoreKit_SwiftUI.AutomaticSubscriptionOptionGroupStyle.init()` | 15044 |
| _StoreKit_SwiftUI 257 | `_StoreKit_SwiftUI.TabsSubscriptionOptionGroupStyle.init()` | 15014 |
| _StoreKit_SwiftUI 261 | `_StoreKit_SwiftUI.LinksSubscriptionOptionGroupStyle.init()` | 15030 |
| _StoreKit_SwiftUI 347 | `_StoreKit_SwiftUI.CompactProductViewStyle.init()` | 15067 |

## Errata — 2026-09-11, swiftgen.go split

[CORRECTED] Citations above name line positions in `swiftgen/swiftgen.go`
that the 2026-09-11 split of that file moved into other files of the same
package. See `docs/specs/swiftgen-split-errata-2026-09-11.md` for the complete mapping
and the status of each cited line range. The original record is preserved
above.
