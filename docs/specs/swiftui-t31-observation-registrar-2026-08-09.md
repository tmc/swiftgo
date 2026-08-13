# T31 — Observation registrar mutation

## Verdict

**PROVED as a probe, not a public API.** A Go-allocated instance of a
compiler-generated `@Observable` class can participate in SwiftUI's
observation graph. A Go mutation changes a persistent hosted render without
replacing its root view.

The test obtains the compiled model's metadata, `Observable` conformance
witness, and `KeyPath<Model, Int>` from the test-only sibling bridge. Go then
allocates the instance with `swift_allocObject`, initializes its in-place
`ObservationRegistrar`, constructs the compiled leaf around that instance,
and calls the exported registrar methods directly:

```text
ObservationRegistrar.willSet<Model, Int>(_:keyPath:)
ObservationRegistrar.didSet<Model, Int>(_:keyPath:)
```

Between those calls it writes the model's stored `Int` field directly. The
before and after host PNGs differ. No root replacement or compiled Swift
setter is used for that mutation.

The ABI call has three explicit arguments: an address containing the class
reference, the retained key path, and the `Observable` witness. The
registrar value is the Swift `self` argument. The test limits the observed
registrar stride to 16 bytes and allocates the measured model shape in a
32-byte Swift heap object.

## Controls and mutation

`TestT31CompiledObservationOracle` first proves that the image harness sees a
normal compiler-synthesized observation attachment. Its attachment-break
mutation keeps the model alive but stops the leaf from reading its observed
property; the host image must then stay unchanged.

`TestT31DirectRegistrarOracle` is the direct path. Its mutation omits both
registrar notifications while preserving the same raw field write. It fails
at the direct notification assertion with:

```text
swiftgo T31 direct notification mutation active
```

Thus the direct path's image change is attributable to the registrar calls,
not merely to writing the field.

## Scope

This is deliberately narrower than a Go-defined observable type. The class
descriptor, `Observable` conformance, and property key path are compiled
fixture artifacts; Go constructs the object and performs its mutation but
does not synthesize those type-level artifacts. The result removes the
previous claim that compiler-created registrar *storage* is necessary. It
does not yet remove the separate class-descriptor/conformance/key-path
synthesis boundary, so nothing graduates to `swiftui.Supported` from T31.

## Reproduction

```sh
go test -count=1 -tags=swiftuioracle -run '^TestT31(CompiledObservation|DirectRegistrar)(Oracle|Mutation)?$' ./internal/swiftuiprobe
```
