# SwiftUI v2 final audit

Updated 2026-08-09 after T21 through T33. This is a bounded delivery audit,
not a claim of general SwiftUI compatibility. The public surface is the
20-entry `swiftui.Supported` inventory; the 214/299 reachability figure remains
an ABI roadmap only.

## Gate results

| gate | result | checked-in evidence |
|---|---|---|
| 1: root identity | PROVED, root-only | T14 same-root/fresh-host/break mutation |
| 2: Binding | PROVED and public for `Binding<Int>` and `Binding<Bool>` | T22/T30 indirect closure and accessor witnesses |
| 3: visible hosting | PROVED for a `Run`-scoped public visible host and in-process `NSEvent`; genuine input UNVERIFIED | T13 compositor/event witnesses; T16 same-window positive control; T34 public lifetime witness |
| 4: callback routing | PROVED and public for Button actions | T17/T21 routing, T26 public Go callback and swap mutation |
| 5: composition | PROVED for nested static identity, range count changes, and measured keyed reordering | T18 static-fold witness; T23 range `1 -> 2 -> 1`; T29 `[0,1] -> [1,0]` keyed-state witness |
| 6: bounded modifiers | PROVED for ten semantic transforms | T19 inventory, semantic bridge controls, and per-row mutations |
| 7: artifacts and portability | artifact closure PROVED on the executed runtime; SDK surface sharpened; direct no-cgo trampoline REFUSED | T20 consumer witnesses; T24 SDK matrix; T25 return-PC refusal |
| 8: graph assault | Go-driven reactive render PROVED at probe scope; direct graph and synthetic-View routes refused | T30 Toggle invalidation control; T31 registrar oracle; T32 arm64 symbol wall; T33 heap-record registration refusal |

`swiftui.Supported` contains `Text`, `VStack`, `Button`, `ForEach`, `Binding`,
`BoolBinding`, four Host operations, and ten semantic `View` transforms.
Unsupported operations are absent rather than stubs. The planning file's earlier
five-operation count is historical, not a shipped API inventory.

T30 proves user input reaches the Go-owned `Binding<Bool>` cell through a
directly constructed Toggle, but its host image does not invalidate from that
write alone; Toggle remains absent. T31 is the breakthrough: a Go-allocated
instance of a compiled `@Observable` model, mutated with direct
`ObservationRegistrar.willSet`/`didSet` calls, rerenders a persistent host
without `Host.Replace`. Its attachment-break and notification-skip mutations
both go RED. The compiled model metadata, `Observable` conformance, and key
path are fixture artifacts, so T31 is a probe result rather than a public API.

## Instrument audit

The acceptance tests were audited for a failure path, not merely their green
result.

| former blind spot | checked-in correction | witness |
|---|---|---|
| main-thread `Fatal` killed the event pump and looked like a timeout | both test packages transport failures back to the test goroutine | `TestOnMainFailureReportingMutation` fails fast |
| T16 could treat an inactive Button as a WindowServer delivery negative | the same child/window receives a working `NSEvent` control | T16 mutation reports its own sentinel mismatch |
| T17 checked cross-talk in only one direction | second press also asserts the first destination is unchanged | cross-write mutation reports `second cross-route` |
| availability checked `Text.bold()` instead of the shipped `View` extension | fixture uses `AnyView`, compiler mutation lowers the macOS 13 annotation | both bold and italic diagnostics are required |
| source spelling did not prove defaulted scale/frame declarations | SIL witness lists every production modifier and `Color.init` symbol | removing scale emits the missing-`scaleEffect` witness |
| consumer mutation could have passed at another audit stage | child requires both the selected stage and its own error text | four isolated consumer stage mutations |

This audit does not treat the cgo-disabled guard as a portability result.
`TestCgoRequiredRefusal` proves that the current guard fires; it does not prove
that a cgo-free foreign-call design is impossible.

## Required checks

The final run used:

```
go generate ./swiftui
go test -count=1 ./...
go test -count=1 -tags=swiftuioracle ./swiftui ./internal/swiftuiprobe
go vet ./swiftui
```

The consumer artifact suite covers source, build trace, links, and loader trace
with a separate mutation for every stage. The availability fixture and SIL
symbol checks run under `swiftuioracle`.

## Open boundaries

These are intentionally not credited as supported behavior.

1. `ForEach` range-count identity is proved and public. T29 proves direct
   `ForEach<[Int], Int, AnyView>` construction and state-preserving `[0,1] ->
   [1,0]` reordering through `\.self` keys, but no public keyed API is
   exposed yet. Arbitrary key types, insertions/removals, and duplicate-key
   behavior remain unmeasured. An earlier T23 absent-symbol witness checked an
   unrelated, non-existent mangled name and passed vacuously; T23 now asserts
   the actual initializer resolves. See
   [T23](swiftui-t23-foreach-2026-08-09.md) and
   [T29](swiftui-t29-keyed-foreach-2026-08-09.md).
2. Public Buttons have direct Go callback routing, but the event route remains
   test-only: the API does not promise synthetic or physical input delivery.
   See [T26](swiftui-t26-button-api-2026-08-09.md).
3. WindowServer-routed synthetic delivery and genuine physical input remain
   UNVERIFIED. T16 shows why `CGEventPostToPid` cannot settle this: it injects
   into a process event-tap stream and gives no AppKit delivery acknowledgement;
   its returned posts did not dispatch while a same-window `NSEvent` did.
   `Host.Show` is proved only for the lifetime of its owning `Run` callback;
   it does not imply `NSApplication.run` ownership.
4. Lower macOS and Swift-runtime ABI compatibility remains UNVERIFIED. T24
   finds the four direct symbols in installed macOS 26.2 and 26.5 SDKs, while
   the ABI ran only on macOS 26.6.1. Source availability is not a measured
   runtime minimum.
5. The direct cgo-free Go-stack trampoline is REFUSED. T25 reaches the stock
   loader under `CGO_ENABLED=0`, then fails Go return-PC accounting before the
   Swift ABI. The current path requires cgo; a different runtime-transition
   design has not been ruled out.
6. `Binding<Int>`, `Binding<Bool>`, range `ForEach`, `Button`, and the four
   Host operations are public. `@State` graph attachment is refused for the
   current direct-view surface: exported State storage does not supply the
   compiler-owned DynamicProperty graph attachment. T31 proves that the
   remaining reactivity boundary is **type-level artifacts**: a compiled
   observable class descriptor, conformance, and key path. Shipping a compiled
   observable box would be a v2-doctrine exception, not an unresolved Swift
   ABI question. T32 cannot reach AttributeGraph's C handles on arm64, and T33
   cannot make a heap conformance record discoverable through dynamic
   registration. Arbitrary heap-backed Binding element types remain absent. See
   [T22](swiftui-t22-binding-2026-08-09.md),
   [T23](swiftui-t23-foreach-2026-08-09.md), and
   [T27](swiftui-t27-state-graph-2026-08-09.md).

## Conclusion

The bounded v2 delivery is complete: every gate has a measured verdict, public
operations have operation-specific evidence, and unproved behavior is named
and absent. Full reactivity is no longer an ABI mystery: its sole remaining
boundary is the deliberate v2 rule against shipping our own compiled Swift
type-level artifacts. Future work begins from that doctrine decision rather
than from the 214/299 reachability estimate.
