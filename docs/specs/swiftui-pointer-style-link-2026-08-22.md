# SwiftUI PointerStyle.link leaf, 2026-08-22

## Result

The generated-leaves path now exposes `View.PointerStyleLink()`. It acquires
`PointerStyle.link`, constructs `Optional<PointerStyle>` through the existing
`swiftruntime` capability, and passes that value to
`AnyView.pointerStyle(_:)`.

This was a clean cost-recovery increment after the first two Optional families
were implemented in an interleaved interval. Work began at
18:11:14-0700 from commit `681c507`, logged in
`docs/specs/swiftui-pointer-style-link-evidence-2026-08-22.txt`; the regenerated conservation gate was
restored green at 18:12:54-0700. No other work occurred in the interval.

## Conservation

| Artifact | Before | After | Gained | Lost | Changed |
| --- | ---: | ---: | ---: | ---: | ---: |
| S1 calls | 30 | 32 | 2 | 0 | 0 |
| S1 lookups | 17 | 18 | 1 | 0 | 0 |
| Supported operations | 31 | 32 | 1 | 0 | 0 |

The three gained identities are exactly:

- `SwiftUI.PointerStyle`;
- `static SwiftUI.PointerStyle.link.getter`; and
- `SwiftUI.View.pointerStyle(SwiftUI.PointerStyle?)`.

Removing the Supported operation and regenerating made
`TestGeneratedSupported` fail on exactly those three identities. Restoring the
operation and regenerating made it green. No common call plan changed.

## ABI and oracle

Fresh `-Onone -target arm64-apple-macos26.0` caller IR shows the getter writing
through the indirect-result register. The consumer receives a pointer to
`Optional<PointerStyle>` in `x0`, `AnyView` metadata in `x1`, the
`AnyView: View` witness in `x2`, `self` in `x20`, and writes its opaque result
through `x8`.

The Swift oracle compiles and runs during the test. It first requires three
34-byte values to differ, then compares Go's witness-built link and nil values
with Swift:

```text
link     060000000000000000000000000000000000000000000000000000000000000000a0
default  000000000000000000000000000000000000000000000000000000000000000000a0
none     0000000000000000000000000000000000000000000000000000000000000000f8fe
```

These bytes are same-host observations, not layout promises. The Go path does
not encode them. It derives Optional metadata and invokes the payload's
single-payload witnesses through the capability committed at `fdecb33`.

Getter and consumer mutation teeth are separate. Each first completes the
unmodified public operation, then replaces only its target symbol with a
fabricated symbol and requires the failure to name that mutation.

## Cost recovery

The clean measured interval was **100 seconds**. Attribution is exact at the
code boundary:

- reused unchanged: `swiftruntime` Optional copy/take/none, Optional metadata
  derivation, `staticIndirectValue`, `View.modify`, the call-plan generator,
  and the two-way Supported conservation gate;
- new because the call shape differed: **nothing**. PointerStyle deliberately
  uses the same indirect Optional shape as SymbolRenderingMode;
- family-specific work inside the interval: two call-plan rows, one lookup,
  one Supported operation, the public method, Swift value/nil oracle, two
  symbol teeth, regeneration, and the conservation mutation.

This is strong evidence that the Optional capability amortizes across another
family with the same call shape. It does not manufacture a ratio against the
first-family interval: that 591-second interval included shared capability and
interleaved Font.Weight work, so the earlier record correctly labels its A/B
`UNMEASURED`. The 100-second result answers the recovery experiment without
rewriting that history.

## Vocabulary boundary

The frozen product name `PointerStyleCrosshair` is not a current SwiftUI member
spelling. It is also not a row with no referent: the frozen sibling bridge maps
its raw value 2 explicitly to `PointerStyle.rectSelection`; raw value 0 maps to
nil, and raw value 1 maps to `.link`. Therefore this increment does not delete
or reclassify the row as phantom. Whether the wrapper name should be corrected
is a product API decision separate from this leaf.

## Gates

```sh
go test -count=1 -timeout 90m -tags swiftuioracle ./swiftui \
  -run '^TestPointerStyle' -v
go test -count=1 -timeout 90m ./swiftui \
  -run '^TestGenerated(Supported|S1CallPlans)$'
```

Both passed. The full tagged SwiftUI suite was **NOT RUN** while AE0DCC58 held
`internal/swiftuiprobe`.

## Dated clarification, 2026-08-22

The 100-second PointerStyle interval and the 476-second ToolbarRole interval
differ by about 4.8x, but they are an across-capability comparison:
ToolbarRole needed no reusable value capability, while PointerStyle reused the
Optional capability. PointerStyle deliberately has the same indirect Optional
call shape as SymbolRenderingMode. The supported conclusion is therefore that
a same-shape family was about 5x cheaper after its capability existed. The
clean within-capability SymbolRenderingMode comparison was lost to interleaved
work, and cross-shape reuse through Font.Weight's `i64` payload plus `i8` tag
remains **UNMEASURED**. This record does not claim that families in general are
5x cheaper.

SDK member-spelling absence is not a valid phantom-row test for this wrapper
census. Wrapper names are the product vocabulary; the sibling bridge is the
mapping to the SDK. The bridge compiling during the green untagged gates is
the existence proof. In particular,
`PointerStyleCrosshair` maps raw value 2 to `.rectSelection`, and
`ToolbarRoleNavigationStack` maps raw value 2 to `.automatic` on macOS where
the SDK member is unavailable. A grep for either wrapper spelling in the SDK
cannot establish that its census row lacks a referent.
