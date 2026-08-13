# T24 — runtime-range evidence

## Question

Which installed macOS SDKs publish the four direct symbols used by the public
`Binding<Int>` and range `ForEach` operations, and which runtime actually ran
their ABI?

## SDK evidence

The installed base SDKs are macOS 26.2 in Xcode 26.3 and Xcode 26.3 RC, and
macOS 26.5 in Xcode 26.5 RC. Their `MacOSX26.sdk` and versioned SDK names are
symlinks to those base SDKs, so they do not add independent observations.

| Xcode | base SDK | Binding init | Binding get | Binding set | range ForEach init |
|---|---:|---:|---:|---:|---:|
| 26.3 | 26.2 | yes | yes | yes | yes |
| 26.3 RC | 26.2 | yes | yes | yes | yes |
| 26.5 RC | 26.5 | yes | yes | yes | yes |

Each `yes` is an exact string match in
`System/Library/Frameworks/SwiftUICore.framework/SwiftUICore.tbd` for:

```text
$s7SwiftUI7BindingV3get3setACyxGxyc_yxctcfC
$s7SwiftUI7BindingV12wrappedValuexvg
$s7SwiftUI7BindingV12wrappedValuexvs
$s7SwiftUI7ForEachVAASnySiGRszSiRs_AA4ViewR0_rlE_7contentACyADSiq0_GAD_q0_SictcfC
```

The macOS SwiftUICore interface in each observed SDK marks `Binding` and the
range `ForEach` extension `@available(macOS 10.15, *)`. That is source
availability only. It is not a measurement that either symbol or its ABI works
on a 10.15 runtime.

## Runtime evidence

The direct Binding and range-ForEach oracle suite ran on macOS 26.6.1
(Darwin 25.6.0). That is the only runtime ABI result: construction, access,
and rendering are proved there. iOS and watchOS simulator runtimes installed
alongside these SDKs do not execute macOS SwiftUI ABI and are excluded.

## Verdict

**Sharpened, not closed.** These symbols have independently published SDK
surface in the installed macOS 26.2 and 26.5 SDKs, and their actual ABI is
proved on macOS 26.6.1. No lower macOS runtime is available in this environment,
so the lower runtime bound remains **UNVERIFIED**. The table is neither a
runtime compatibility promise nor evidence of a minimum OS version.
