# SwiftUI v2 API contract

Measured-design contract for the zero-own-artifact package. This is the T11
surface boundary, not a release claim: a constructor appears in the package
only after its operation-specific direct/bridge oracle and RED mutation land.

## Application model

v2 is immediate mode. Go owns application state, rebuilds a tree after a state
change, and replaces the root of a persistent `NSHostingView`. It does not
model SwiftUI's `@State` graph.

```go
err := swiftui.Run(func(app *swiftui.App) error {
	root, err := app.VStack(
		app.Text("hello"),
		app.Text(name),
	)
	if err != nil {
		return err
	}
	host, err := app.Host(root)
	if err != nil {
		return err
	}
	defer host.Close()

	name = "next"
	return host.Replace(app.Text(name))
})
```

`Run` is the only entry point that may create an `App`. It must run on the
process main thread and keeps it locked for the callback's duration. `App`,
`View`, and `Host` reject use from another thread. This is an API invariant,
not a caller convention.

`Run` is synchronous. Without a public event API, a program performs its own
input or scheduling inside the callback, then rebuilds and calls `Replace`.
This is sufficient for the proved persistent-host update model and does not
pretend that Go owns a SwiftUI state graph.

## Ownership

`View` is an opaque pointer type. A constructor returns one owned view.
Container constructors consume their child views; `Host` and `Host.Replace`
consume their root. A consumed view cannot be reused. `Close` deterministically
destroys a still-owned view or host and is idempotent.

This pointer-and-consume form is intentional. A value-shaped `View` would be
silently copyable in Go, contradicting the one Swift allocation / one owner
rule. The expression syntax is slightly less compact, but the ownership error
is represented rather than deferred to finalization.

## Initial public subset

The first generated package exposes only these shapes after each has passed a
direct/bridge differential:

| Go operation | direct primitive | evidence required |
|---|---|---|
| `App.Text(string)` | `Text.init(verbatim:)`, erase to `AnyView` | E2 string matrix and a wrong-string RED mutation |
| `App.VStack(...*View)` | arity-two `TupleView<(AnyView, AnyView)>` fold | T1/T9 arity oracle and drop-child RED mutation |
| Go `if` | select an already-erased `View` in Go | T7 payload control; no `_ConditionalContent` construction |
| Go slice to `VStack` | the same balanced fold | T9 odd and 11-child oracle |
| `App.Host`, `Host.Replace` | persistent `NSHostingView<AnyView>` | state-host render oracle and same-root RED mutation |

There is no `Button`, `OnAppear`, `ForEach`, `State`, `Binding`, or callback
registration API in this initial surface. T10 proves one direct action closure
and its ARC transfer, but it does not yet prove an API-level callback identity
and routing mechanism. Adding events later must be additive: a callback token
may be introduced without changing `App`, `View`, `Host`, or `Replace`.

## Artifact boundary

Consumer builds may link cgo-generated object code and Apple frameworks, load
stock Swift and SwiftUI images, and use exported system symbols. They may not
build or load `libSwiftUIBridge.dylib`, compile Swift source, or include an
`@_cdecl` wrapper. The existing bridge remains a `swiftuioracle` test fixture
only.

## Graduation rule

For each generated operation, the test must use the tagged bridge only as a
reference, run the production direct path without it, assert a semantic render
or host observation that its control can distinguish, and contain a checked-in
mutation that fails at its own assertion. Unsupported census rows are absent,
not error-returning stubs.
