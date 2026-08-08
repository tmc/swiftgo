# State and invalidation

Research verdict, 2026-08-07. No probe code was written before this document.

## Verdict

**State construction is reachable; SwiftUI invalidation is not yet reachable
under the no-shim direct-call surface.** A Go binding must not claim mutable
SwiftUI views from the current results.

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
- A public or direct-callable render lifecycle that retains a view identity,
  mutates state, then observes a second render.
- Whether those internal graph types can be safely used across SDK releases.
