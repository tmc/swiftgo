# 20-row bare-name hand adjudication (seed 20260825)

| citation | citing spec | verdict | basis |
|---|---|---|---|
| entry2.s | async-probe:10 | FALSE POSITIVE (scratch probe, path recorded in prose beside it: ~/tmp/claude-tmp/asyncprobe/, exists) | prose names its own location |
| conformance.json | b0-fixture-ledger:197 | RESOLVABLE-BY-CONTEXT (internal/coreaidelegates + internal/cryptokit both have one; spec context disambiguates) | linter gap: ambiguous basename |
| conformance.json | b2-aggregate-lowering:106 | REAL-AMBIGUOUS (same; needs context resolution) | same |
| shape.go | b2-aggregate-lowering:73 | FALSE POSITIVE-ish: prose says "shape.go and emit_shape.go" as code references, files EXIST (swiftcall/shape.go, swiftgen/shape.go); basename ambiguity, not rot | linter gap: ambiguity |
| zz_b4_test.go | b4-inout-and-throws:140 | RESOLVABLE (swiftgen/testdata/b4inoutthrows/zz_b4_test.go exists) | resolver gap |
| openpanel.go | beeline:674 | RESOLVABLE (sibling ../swiftui/openpanel.go exists; prose says implementations land in swiftui/) | resolver gap (sibling) |
| main.go:1339,... | beeline:812 | RESOLVABLE (sibling ../swiftui/main.go) | resolver gap (sibling) |
| synth_darwin_test.go | block-lifetime:5 | DELETED-PACKAGE (internal/objcblock removed; errata-2 class C) | real rot, adjudicated class |
| CoreAICompiler.tbd | coreai-feasibility:76 | SDK-MISSING (no CoreAI framework in SDK; the spec's POINT is that .tbd has 353 symbols vs 3-decl interface — historical measurement) | real, upstream-unresolvable now |
| frontier.json | effort-model:495 | NEVER-LANDED (errata-2 class D) | adjudicated |
| Error.h:36-39 | error-existential:47 | SWIFT-SOURCE (upstream swiftlang/swift; recoverable at tag) | upstream-recoverable |
| ErrorObject.h:69-80 | error-existential:78 | SWIFT-SOURCE (same) | upstream-recoverable |
| subject4.swift | executor-donation:13 | SCRATCH (~/tmp-era probe; likely gone) | check local |
| MLModel.h | f0-apple-selection:277 | SDK-RESOLVABLE (CoreML.framework/Headers/MLModel.h verified present + hashed in manifest) | resolver gap (SDK) |
| SDKSettings.json | f0-sdk-identity:5 | SDK-RESOLVABLE (SDKROOT/SDKSettings.json verified present) | resolver gap (SDK) |
| mlx.go | g5-mlx-u1a:124 | GENERATED-COPIED (the record says the consumer copied generated mlx.go to a temp module — artifact was transient by design) | by-design transient |
| conformance.json | k2-cryptokit:314 | RESOLVABLE-BY-CONTEXT (internal/cryptokit/conformance.json) | resolver gap |
| SwiftUI.tbd | swiftui-leaves-handoff:386 | SDK-RESOLVABLE (SwiftUI.framework tbd) | resolver gap (SDK) |
| SwiftUICore.tbd | swiftui-t15:25 | SDK-RESOLVABLE (verified present earlier) | resolver gap (SDK) |
| generic_test.go | t1a-generic-signature:111 | RESOLVABLE (swiftinterface/generic_test.go; context names corpus_test.go sibling) | resolver gap |

TALLY: FALSE POSITIVE / prose-reference: 1 (entry2.s — path recorded in adjacent prose)
RESOLVER-GAP (file exists, resolvable with better search): 11
UPSTREAM/SDK-RECOVERABLE: 5 (Error.h ×2, MLModel.h, SDKSettings.json, tbd ×2 counted within)
ADJUDICATED-PRIOR (errata-2 classes): 3 (synth_darwin_test.go, frontier.json, +)
