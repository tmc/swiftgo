# State and invalidation

Research verdict, updated 2026-08-08. The experiment was specified before the
direct host attempt.

## Verdict

**`@State` remains refused; immediate-mode replacement is proved.** State
construction is reachable but graph attachment is not. A Go binding must not
claim Swift property-wrapper state. It may, however, retain one direct
`NSHostingView<AnyView>` and replace its root from Go to render a new tree.

`SwiftUICore.State<Value>` is `@frozen`, with the stored `_value: Value` and
`_location: AnyLocation<Value>?` fields. Its public direct-call candidates are
the generic `init(wrappedValue:)`, `wrappedValue` getter/setter and
`projectedValue` getter. SwiftUICore's current `.tbd` exports each of those
symbols, plus the `DynamicProperty` conformance and `_makeProperty` entry.
**[READ: SwiftUICore arm64e interface lines 15638-15660 and SwiftUICore.tbd
lines 59960-59973]**

The compiled `Counter` fixture at
`~/tmp/claude-tmp/swiftui-t4-state.swift` lowers `@State var value` to an
embedded `State<Int>` initialized by `State.init(wrappedValue:)`; reads and
writes call `State.wrappedValue` accessors. **[PROVED: `swiftc -emit-silgen`]
**

That does not create app state. `_makeProperty` requires
`_DynamicPropertyBuffer`, `_GraphValue`, `_GraphInputs`, and a field offset.
Those are SwiftUICore internal graph-engine values, and their construction,
ownership and host attachment are not public ABI contracts. `_location` is
internal and initially absent; it is the visible link between the wrapper and
the graph-managed storage. No measured direct call creates it.

## Three bounded approaches

1. **Public host path.** A compiler fixture resolves the exported
   `NSHostingView<AnyView>.init(rootView:)` and `rootView` setter. A direct
   Go call reaches host construction and root replacement. Persistent host
   ownership remains unmeasured, so the probe deliberately keeps its test
   roots process-live.
2. **Host render observation.** Public
   `NSBitmapImageRep`/`cacheDisplayInRect:toBitmapImageRep:` produces
   deterministic PNGs from that same host: `Text("state-before")` and a root
   replacement with `Text("state-after")` render differently (2183/2100
   bytes). The same-root mutation goes RED at its own marker. This is the
   immediate-mode update oracle. `CALayer.render(in:)` also produces images,
   but is not byte stable across unchanged roots and is not used as the
   differential oracle.
3. **Dynamic-property graph.** `State<Int>` has exported accessors, but
   `_makeProperty` requires `_DynamicPropertyBuffer`, `_GraphValue`, and
   `_GraphInputs`; no public construction, ownership, or host-attachment path
   exists for those graph values.

The third approach still fails the property-wrapper half of the criterion:
there is no public stock path from a Go-created `State` to graph-managed
storage. The first two now prove the deliberately narrower immediate-mode
alternative: mutate Go state, rebuild the root, and replace `rootView`.

## Consequence

A direct setter can at most mutate an unattached `State` value. There is no
measured way to preserve property-wrapper identity or attach it to a
`GraphHost`. Root replacement does preserve the host while deliberately
reconstructing the view tree; it is not an `@State` invalidation test.

## Still unmeasured

- The exact `AnyLocation` allocation and ownership protocol after
  `_makeProperty`.
- Construction of `_DynamicPropertyBuffer`, `_GraphValue`, `_GraphInputs` and
  `GraphHost` from exported SwiftUI ABI.
- A public render lifecycle that retains a view identity, mutates state, then
  returns an observable second render.
- Whether those internal graph types can be safely used across SDK releases.
