# SwiftUI Transition symbol reconciliation, 2026-08-22

This note supersedes only the Transition export-presence claim in
`swiftui-value-vocabulary-decomposition-2026-08-22.md` and its retained graph
and evidence artifacts. The six-row ABI-shape reclassification remains valid.

The original probe searched for this generic helper:

```text
$s7SwiftUI4ViewPAAE10transitionyQrqd__AA10TransitionRd__lF
```

It is absent from the SwiftUI and SwiftUICore runtime export lists. Caller IR
shows why: the helper is emitted into the client. It accepts a concrete
`T: Transition`, constructs an `AnyTransition`, and calls this non-generic
export:

```text
$s7SwiftUI4ViewPAAE10transitionyQrAA13AnyTransitionVF
```

The non-generic symbol and its opaque-result descriptor are present in the
SwiftUICore SDK stub and in the loaded SwiftUICore runtime image. The prior
statement that `View.transition(_:)` was absent from both runtime images was
therefore false: only the generic client helper is absent.

This does not reverse the six-row movement. At the measured product consumer,
`.opacity` is an `OpacityTransition` value plus its `Transition` witness. The
client helper must acquire that metadata and witness before it can erase the
value to `AnyTransition` and call the exported overload. The required product
capability is therefore protocol-conforming value plus witness, not acquisition
of one of the source-classified `AnyTransition` static values.

The corrected graph is retained in
`swiftui-static-nominal-family-graph-corrected-2026-08-22.tsv`. It preserves the
original graph rather than rewriting it.

Commands and controls:

```sh
OUT=~/tmp/swiftui-transition-exports-20260822.txt
{
  xcrun dyld_info -exports /System/Library/Frameworks/SwiftUICore.framework/SwiftUICore
  xcrun dyld_info -exports /System/Library/Frameworks/SwiftUI.framework/SwiftUI
} > "$OUT"

test "$(wc -l < "$OUT")" -gt 1
rg -F '_$s7SwiftUI4ViewPAAE11toolbarRoleyQrAA07ToolbarE0VF' "$OUT"
rg -F '_$s7SwiftUI4ViewPAAE10transitionyQrAA13AnyTransitionVF' "$OUT"
! rg -F '_$s7SwiftUI4ViewPAAE10transitionyQrqd__AA10TransitionRd__lF' "$OUT"
! rg -F '_$s7SwiftUI999FabricatedStaticNominal' "$OUT"
```

Observed runtime facts:

```text
export-list lines: 65596
positive ToolbarRole consumer: PRESENT
AnyTransition overload: PRESENT
AnyTransition opaque-result descriptor: PRESENT
generic Transition helper: ABSENT
fabricated symbol: ABSENT
```

Fresh `-Onone` caller IR contains the generic helper body and proves the route:

```text
OpacityTransition.opacity getter
OpacityTransition witness acquisition
AnyTransition.init<T: Transition>
View.transition(_: AnyTransition)
```

The shape table remains 79 static-nominal rows, 54 protocol/witness rows, and
263 total typed-value rows. Only the export-presence evidence changes.
