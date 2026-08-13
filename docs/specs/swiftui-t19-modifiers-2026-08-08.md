# SwiftUI T19: bounded modifier graduation

## Verdict

**PROVED on macOS 26.6.1 with the macOS 26.5 SDK.** This gate graduates ten
semantic `View` transforms: `Opacity`, `Offset`, `Bold`, `Italic`, `Scale`,
`Rotate`, `Frame`, `Padding`, `Shadow`, and `Foreground`.

Each operation is a consuming `*View` method. The direct path constructs the
opaque result, erases it to `AnyView`, and byte-matches the bridge reference.
Before that comparison, the bridge result is required to differ from plain
`Text`; each checked-in wrong-argument mutation then fails at its own
`direct and bridge <operation> differ` assertion.

| operation | pristine census export | source availability | oracle | mutation |
|---|---|---|---|---|
| `Opacity` | `$s7SwiftUI4ViewPAAE7opacityyQrSdF` | SwiftUI public API, macOS 10.15 | `TestOpacityOracle` | `TestOpacityMutation` |
| `Offset` | `$s7SwiftUI4ViewPAAE6offset1x1yQr12CoreGraphics7CGFloatV_AItF` | SwiftUI public API, macOS 10.15 | `TestOffsetOracle` | `TestOffsetMutation` |
| `Bold` | `$s7SwiftUI4ViewPAAE4boldyQrSbF` | `View.bold()`, macOS 13 | `TestBoldOracle` | `TestBoldMutation` |
| `Italic` | `$s7SwiftUI4ViewPAAE6italicyQrSbF` | `View.italic()`, macOS 13 | `TestItalicOracle` | `TestItalicMutation` |
| `Scale` | `$s7SwiftUI4ViewPAAE11scaleEffect_6anchorQr12CoreGraphics7CGFloatV_AA9UnitPointVtF` | SwiftUI public API, macOS 10.15 | `TestScaleOracle` | `TestScaleMutation` |
| `Rotate` | `$s7SwiftUI4ViewPAAE14rotationEffect_6anchorQrAA5AngleV_AA9UnitPointVtF` | SwiftUI public API, macOS 10.15 | `TestRotateOracle` | `TestRotateMutation` |
| `Frame` | `$s7SwiftUI4ViewPAAE5frame5width6height9alignmentQr12CoreGraphics7CGFloatVSg_AkA9AlignmentVtF` | SwiftUI public API, macOS 10.15 | `TestFrameOracle` | `TestFrameMutation` |
| `Padding` | `$s7SwiftUI4ViewPAAE7paddingyQrAA4EdgeO3SetV_12CoreGraphics7CGFloatVSgtF` | SwiftUI public API, macOS 10.15 | `TestPaddingOracle` | `TestPaddingMutation` |
| `Shadow` | `$s7SwiftUI4ViewPAAE6shadow5color6radius1x1yQrAA5ColorV_12CoreGraphics7CGFloatVA2MtF` | SwiftUI public API, macOS 10.15 | `TestShadowOracle` | `TestShadowMutation` |
| `Foreground` | `$s7SwiftUI4ViewPAAE15foregroundStyleyQrqd__AA05ShapeE0Rd__lF` | `View.foregroundStyle(Color)`, macOS 12 | `TestForegroundOracle` | `TestForegroundMutation` |

The export column is copied from the pristine 181-row census recorded in E4.
The SDK interfaces expose seven rows at macOS 10.15, the `View`-extension
forms of `bold` and `italic` at macOS 13, and `foregroundStyle(Color)` at
macOS 12.
A Swift typecheck at `-target arm64-apple-macosx10.15` uses an `AnyView`
receiver for every call, preventing `Text`-specific overloads from masking the
`View` symbols this package invokes. It accepts the seven 10.15 forms, accepts
bold and italic when their enclosing declaration is macOS 13, and accepts the
same sRGB `Color` construction used by Go's foreground call when its enclosing
declaration is macOS 12. That establishes source
availability only. It does **not** establish that these exact `SwiftUICore`
symbol spellings, their layouts, or this Go ABI work on macOS 10.15 through 25.
Gate 7 owns that runtime range audit.

Each reported version is a conservative source-availability upper bound: the
fixture is accepted at or below that annotation, not a measured minimum at
which the preceding OS release was shown to fail.

This is deliberately a batch of ten. `disabled`, `blur`, `monospacedDigit`,
and `aspectRatio` remain absent: E4 proved their ABI calls, but its fixed
renderer could not distinguish their semantics. They do not satisfy this
gate's semantic-control requirement.

## Reproduction

```text
go test -count=1 -tags=swiftuioracle \
  -run '^(TestOpacity|TestOffset|TestBold|TestItalic|TestScale|TestRotate|TestFrame|TestPadding|TestShadow|TestForeground)' \
  ./swiftui

swiftc -target arm64-apple-macosx10.15 -typecheck \
  internal/swiftuiprobe/testdata/v2/availability.swift
```

For source availability, typecheck the same modifiers on an `AnyView` receiver
against the macOS 10.15 deployment target. Runtime compatibility remains
unproved until Gate 7.
