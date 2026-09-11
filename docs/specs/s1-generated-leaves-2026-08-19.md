# S1 generated leaves and erasure

## Verdict

**PROVED 2026-08-19 on DEV for the admitted S1 surface.** Text, SF Symbol
images, one shape, Spacer, Button, Toggle, ten simple modifiers, and `AnyView`
erasure execute generated `swiftcall.Plan` values. Production source outside
the generated file contains none of their call or opaque-descriptor symbols.
[PROVED: `TestS1GeneratedPlansResolve`, `TestS1PlannedSymbolsAreGenerated`]

The admitted set is 23 Swift call identities and 11 runtime type/protocol
lookups. Both lists are generated from
`internal/swiftuiprobe/testdata/s1/callplans.json`; regeneration is byte-stable,
every plan validates, every call symbol and opaque descriptor resolves in the
loaded framework, and every named type and protocol lookup succeeds. [PROVED:
`TestGeneratedS1CallPlans`, `TestS1GeneratedPlansResolve`]

This closes the roadmap S1 call-plan replacement for its exact admitted set. It
does not claim M0 root parity, an implementation of every drawing/style/glass
declaration, or any percentage of the frozen 452-declaration root census.
[LIMIT: `internal/census/testdata/swiftui-census-manifest.json`; READ:
`swiftui/supported.gen.go`]

## Boundary

The S1 generator emits data: target symbol, minimum macOS version, argument and
hidden-argument placements, result convention, opaque descriptor, and hidden
metadata/witness order. `swiftcall.Plan.Validate` and `Plan.Execute` remain
framework-neutral; neither names SwiftUI nor contains a SwiftUI branch.
[READ: `internal/swiftuiprobe/s1gen/main.go`; `swiftui/s1_callplans.gen.go`;
`swiftcall/plan.go`; `swiftcall/plan_execute_darwin_arm64.go`]

Every generated call checks `RequireMacOS` before resolving or invoking its
symbol. Runtime metadata and witnesses are supplied by name in the generated
order; their pointer values are acquired from the loaded runtime rather than
baked into the plan. [READ: `swiftui/s1_call_darwin_arm64.go`]

No cgo, generated Swift binding source, project-owned dynamic library, or
`_cdecl` bridge is in the production path. The frozen sibling bridge is built
only by `swiftuioracle` tests as an independent rendering and accessibility
oracle. The consumer artifact gate rejects bridge names, Swift build commands,
and `_cdecl` in the production closure. [PROVED: `TestConsumerArtifact`;
READ: `swiftui/artifact_darwin_arm64_test.go`, `swiftui/oraclePath`]

S1 does not use T36's static conformance record. It therefore claims neither
automatic Swift registration-section discovery nor generated conformance
emission. [LIMIT: `docs/specs/static-conformance-emission-2026-08-19.md`]

## Admitted surface

| Area | Generated calls | Product entry points and oracle |
| --- | --- | --- |
| text | `Text.init(verbatim:)` | `App.Text`; Unicode/string snapshot differential [PROVED: `TestTextOracle`, `TestTextMutation`] |
| image | `Image.init(systemName:)` | `App.Image`; `star.fill` matches the bridge snapshot and `circle.fill` is RED [PROVED: `TestImageOracle`, `TestImageMutation`] |
| shape | `Rectangle.init()` | `App.Rectangle`; a framed rectangle matches the bridge and a wrong frame is RED [PROVED: `TestRectangleOracle`, `TestRectangleMutation`] |
| basic leaf | `Spacer.init(minLength:)` | `App.Spacer`; sibling separation differential [PROVED: `TestSpacerOracle`, `TestSpacerMutation`] |
| controls | `LocalizedStringKey.init`, specialized `Button<Text>.init`, specialized `Toggle<Text>.init` | public Button and Toggle physical-input/state controls [PROVED: `TestButtonOracle`, `TestButtonMutation`, `TestToggleOracle`, `TestToggleMutation`] |
| modifiers | opacity, offset, bold, italic, scale, rotation, frame, padding, shadow, foreground style plus helper value calls | ten direct-vs-bridge snapshot differentials [PROVED: the twenty `Test*Oracle`/`Test*Mutation` modifier cases] |
| erasure | generic `AnyView.init<A: View>` | Text and the shared `erase` path pass value storage plus generated metadata/witness order [READ: `App.Text`, `App.erase`] |

The generated supported-operation inventory grows from 23 to 25 only because
Image and Rectangle add public product entry points. Existing Text, Spacer,
controls, and modifiers change their implementation source without changing
their operation identities. [READ: `internal/swiftuiprobe/testdata/v2/operations.json`;
`swiftui/supported.gen.go`]

## Named root equivalence

`TestS1NamedRootAccessibilityTree` builds the named `S1 root` tree from Text,
Image, and framed Rectangle on both paths, hosts both as `NSHostingView`, and
requires the recursively read in-process accessibility role/label trees to be
non-empty and byte-identical. Image and Rectangle separately require identical
PNG bytes at fixed frames. [PROVED: `TestS1NamedRootAccessibilityTree`,
`TestImageOracle`, `TestRectangleOracle`]

Button and Toggle retain the stronger semantic controls: a real AppKit input
event must route to the selected Go action or mutate the selected binding, and
their wrong-routing/state twins must fail. [PROVED: `TestButtonOracle`,
`TestButtonMutation`, `TestToggleOracle`, `TestToggleMutation`]

## Mutation teeth

`TestS1GeneratedCallPlanTeeth` first runs each named gate in an unmodified tree,
then applies each mutation to a fresh on-disk copy. A PASS means all three null
controls stayed green and each mutated gate ran and went RED. [READ:
`swiftgen/generatedcallplan_teeth_darwin_test.go`; PROVED: command below]

| Tooth | Changed fact | Gate |
| --- | --- | --- |
| modifier symbols | exchange the generated bold and italic targets while leaving their opaque descriptors in place | `TestS1ModifierSymbolsGate` RED [PROVED] |
| generic order | put the receiver witness before the style metadata in `foregroundStyle` | `TestS1GenericOrderGate` RED [PROVED] |
| value destruction | omit destruction of Shadow's owned Color temporary | `TestS1DestroyGate` RED after forced collections expose the still-pinned managed value [PROVED: mutation result; READ: `swiftruntime.ManagedValue` pin contract] |

## Reproduction

```sh
go test -count=1 -run '^(TestGeneratedS1CallPlans|TestS1GeneratedPlansResolve|TestS1PlannedSymbolsAreGenerated)$' ./swiftui
go test -count=1 -tags=swiftuioracle -run '^(TestS1NamedRootAccessibilityTree|TestImageOracle|TestImageMutation|TestRectangleOracle|TestRectangleMutation)$' ./swiftui
go test -count=1 -tags=swiftgenmutation -run '^TestS1GeneratedCallPlanTeeth$' -v ./swiftgen
```

The focused generation and lookup gates, the named-root/leaf oracles, and all
three mutation teeth pass on DEV. [PROVED: observed command output]

## Errata — 2026-08-22, generated-file names

[CORRECTED] Generated-file citations above use names changed by `9da3690`.
See `generated-file-rename-errata-2026-08-22.md` for the complete mapping and
the status of each cited line range. The original record is preserved above.
