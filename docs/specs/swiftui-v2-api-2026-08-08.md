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

`Host` owns an `NSHostingView` and its window. Construction, replacement, and
PNG snapshotting are proved. `Host.Show` presents the window during the owning
`Run` callback without making it key, so it does not take focus. The caller
must call `Close` when it no longer needs the window; `Run` closes any remaining
hosts when its callback returns. This is not an `NSApplication.run` ownership
model and it does not promise hardware input delivery.

## Ownership

`View` is an opaque pointer type. A constructor returns one owned view.
Container constructors consume their child views; `Host` and `Host.Replace`
consume their root. A consumed view cannot be reused. `Close` deterministically
destroys a still-owned view or host and is idempotent.

`Run` owns every value it creates. At callback exit, it closes every still
owned view and host in reverse construction order. `Close` is therefore for
early release, not a trap waiting for an eventual Go GC. Views and hosts may
not escape `Run`; using one after its callback returns is a programming error
reported by the package before a Swift call.

This pointer-and-consume form is intentional. A value-shaped `View` would be
silently copyable in Go, contradicting the one Swift allocation / one owner
rule. The expression syntax is slightly less compact, but the ownership error
is represented rather than deferred to finalization.

## Initial public subset

The package is generated from
[`operations.json`](../../internal/swiftuiprobe/testdata/v2/operations.json).
The manifest records the direct/bridge oracle and RED mutation for every
advertised operation. `go generate ./swiftui` regenerates its inventory, and
`TestGeneratedSupported` rejects a stale inventory or a manifest that names a
missing oracle or mutation test.

The initial generated inventory exposes only these shapes after each has passed
a direct/bridge differential:

| Go operation | direct primitive | evidence required |
|---|---|---|
| `App.Text(string)` | `Text.init(verbatim:)`, erase to `AnyView` | E2 string matrix and a wrong-string RED mutation |
| `App.VStack(...*View)` | arity-two `TupleView<(AnyView, AnyView)>` fold | T1/T9 arity oracle and drop-child RED mutation |
| Go `if` | select an already-erased `View` in Go | T7 payload control; no `_ConditionalContent` construction |
| Go slice to `VStack` | the same balanced fold | T9 odd and 11-child oracle |
| `App.Host`, `Host.Replace` | persistent `NSHostingView<AnyView>` | state-host render oracle and same-root RED mutation |
| `Host.Snapshot(io.Writer)` | `NSBitmapImageRep` and `cacheDisplayInRect:` | state-host PNG oracle |
| `Host.Show()` | `NSWindow.orderFront:` without key-window activation | T34 visible-host lifetime oracle and close mutation |
| `View.Opacity(float64)` | `View.opacity(_:)` | E4/T19 differential and mutation |
| `View.Offset(x, y float64)` | `View.offset(x:y:)` | E4/T19 differential and mutation |
| `View.Bold()`, `View.Italic()` | `View.bold()`, `View.italic()` | E4/T19 differential and mutation; macOS 13 source availability |
| `View.Scale(float64)`, `View.Rotate(float64)` | center-anchored scale and rotation | E4/T19 differential and mutation |
| `View.Frame(width, height float64)`, `View.Padding(float64)` | centered frame and all-edge padding | E4/T19 differential and mutation |
| `View.Shadow(radius, x, y float64)` | red shadow | E4/T19 differential and mutation |
| `View.Foreground(red, green, blue, opacity float64)` | sRGB foreground color | E4/T19 differential and mutation; macOS 12 source availability |

There is no `Button`, `OnAppear`, `ForEach`, `State`, `Binding`, or callback
registration API in this initial surface. T10 proves direct action invocation
and ARC transfer. The omitted work is API-level callback identity, routing,
and root-replacement lifetime design, not an unknown SwiftUI capability.
Adding events later must be additive: a callback token may be introduced
without changing `App`, `View`, `Host`, or `Replace`.

Before an event API can graduate, a two-Button test must invoke two distinct
Go closures and a swapped-registration mutation must report its own wrong
target. A second mutation must replace the root and prove that a retired
registration cannot fire. These are routing and lifetime witnesses; T10's
one-Button sentinel already settled construction, invocation, and ARC.

`Host.Snapshot` is the supported consumer observation seam. It writes the
host's offscreen PNG to its writer after a layout/display pass. Tests may
compare snapshots from the same runtime and host setup; the API does not claim
cross-SDK byte stability.

## Artifact boundary

Consumer builds may link cgo-generated object code and Apple frameworks, load
stock Swift and SwiftUI images, and use exported system symbols. They may not
build or load `libSwiftUIBridge.dylib`, compile Swift source, or include an
`@_cdecl` wrapper. The existing bridge remains a `swiftuioracle` test fixture
only.

`TestConsumerArtifact` verifies this boundary with a separate Go module built
with `GOWORK=off`. It inspects the `go build -x` trace, the consumer's link
graph, its runtime loader trace, and ordinary package sources. Its mutation
suite makes each audit stage fail independently: consumer source, build trace,
link graph, and loader trace.

## Execution scope

The executed configuration is Darwin arm64 with `CGO_ENABLED=1`, macOS 26.6.1,
and the macOS 26.2 and 26.5 SDK toolchains. The two SDK builds exercise the
same runtime; they do not promise a lower macOS runtime range. Source
availability in the generated operation inventory is not an ABI compatibility
claim.

cgo is required by the present call path. Every Swift call enters
`runtime.cgocall`, which the Go runtime disables in a cgo-disabled binary.
This is a toolchain requirement only: consumers still ship no Swift source,
bridge dylib, or other artifact owned by this project.
A cgo-free call path has not been attempted; the current guard is not evidence
that no such path can exist.

## Graduation rule

For each generated operation, the test must use the tagged bridge only as a
reference, run the production direct path without it, assert a semantic render
or host observation that its control can distinguish, and contain a checked-in
mutation that fails at its own assertion. Unsupported census rows are absent,
not error-returning stubs.
