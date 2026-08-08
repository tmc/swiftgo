# State and invalidation

Research verdict, updated 2026-08-08. The experiment was specified before the
direct host attempt.

## Verdict

**REFUSED for v2.** State construction is reachable; SwiftUI invalidation is
not reachable under the no-shim direct-call surface. A Go binding must ship
static/immediate-mode views only.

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
   Go call reached host construction, root replacement, and the public
   underscore test hook `_renderForTest`. It failed on ownership teardown
   before a persistent two-image comparison. Replacing `rootView` would in
   any event be immediate-mode reconstruction, not a mutation of a value the
   existing view reads.
2. **Host render observation.** `_renderForTest(interval:)` has no image or
   bytes result. The bridge's PNG function creates a fresh host, so it cannot
   observe a persistent host after mutation. No stock public renderer supplied
   the required before/after pixel oracle.
3. **Dynamic-property graph.** `State<Int>` has exported accessors, but
   `_makeProperty` requires `_DynamicPropertyBuffer`, `_GraphValue`, and
   `_GraphInputs`; no public construction, ownership, or host-attachment path
   exists for those graph values.

All three fail the predeclared kill criterion: no public stock path both hosts
a direct view and produces an observable second render after a Go-side state
mutation without compiler-generated property-wrapper storage.

## Consequence

A direct setter can at most mutate an unattached `State` value. There is no
measured way to request a render pass, preserve identity across passes, or
attach the wrapper to a `GraphHost`. Rendering a newly built value once is not
an invalidation test.

## Still unmeasured

- The exact `AnyLocation` allocation and ownership protocol after
  `_makeProperty`.
- Construction of `_DynamicPropertyBuffer`, `_GraphValue`, `_GraphInputs` and
  `GraphHost` from exported SwiftUI ABI.
- A public render lifecycle that retains a view identity, mutates state, then
  returns an observable second render.
- Whether those internal graph types can be safely used across SDK releases.
