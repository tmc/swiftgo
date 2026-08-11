# T39 — dynamic text and public lifecycle

## Dynamic text

**PROVED for the public container topologies.**

`TestTextDynamicOracle` replaces a visible host root with a new Text label in
each public topology: `VStack`, `HStack`, and keyed `ForEach`. It observes the
replacement label in AppKit accessibility after each `Host.Replace`.
`TestTextDynamicMutation` deliberately rebuilds with the old label and fails
at the missing-replacement-label assertion with
`swiftgo v2 Text dynamicity stale-text mutation active`.

This is immediate-mode replacement behavior. It does not claim automatic view
invalidation after a Go value changes.

## Lifecycle matrix

**PROVED for the tested public misuse cases.**

`TestLifecycleOracle` verifies that double `View.Close` and `Host.Close` are
safe; `Host` rejects a closed View and a root retained after `Run`; a retained
`App` rejects new Text construction after `Run`; `Show` and `Replace` reject a
closed Host; zero-count `ForEach` succeeds while negative count fails; an empty
Button label is valid; and `BoolBinding.Value` and `Set` fail cleanly after
`Run` tears the binding down. The test runs in a child process so an unexpected
native ownership abort cannot strand the AppKit pump.

`TestLifecycleMutation` leaves a host open while retaining the assertion that
`Show` must reject it. It fails at that exact assertion with
`swiftgo v2 lifecycle closed-host mutation active`; the mutation is
reportable rather than crash-based.

An empty label is deliberately permitted: it is a valid SwiftUI Button label,
not an API error. No public misuse case measured here is documented as an
acceptable crash.
