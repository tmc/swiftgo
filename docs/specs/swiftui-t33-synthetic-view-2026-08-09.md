# T33 — synthetic `View` registration

## Verdict

**REFUSED at the heap-record registration layer for this probe.** A compiled
Swift image carries type and conformance records in Mach-O sections, but
libswiftCore also exports `swift_registerProtocolConformances`. T33 calls that
dynamic registration entry point; section absence alone is therefore not the
wall.

The registration API takes a begin/end range of four-byte
`ProtocolConformanceRecord` values. Each record is a 32-bit relative pointer
to a `ProtocolConformanceDescriptor`; that descriptor in turn has 32-bit
relative references to its type, protocol, and witness-table pattern.

T33 compiles a fixture with an existing `SwiftwitnessyImpl: SwiftwitnessyShapes`
conformance and a same-layout `SwiftwitnessyNonConformer`. It clones the
first 16-byte descriptor shape into stable C memory, changes only the type
reference to the nonconforming type, registers the heap range, then asks
`swift_conformsToProtocol` for the new pair. The pre-registration lookup is
nil and the post-registration lookup remains nil.

On some address layouts, constructing that record stops earlier: the stable
heap allocation lies outside the signed 32-bit range of a compiled descriptor
or witness target. That failure is explicit:

```text
swiftgo T33 heap-relative range wall
```

When the relative layout fits and registration returns, the precise observed
failure is instead:

```text
swiftgo T33 heap record not discoverable
```

The test accepts only one of those two named refusal paths. The compiled
bridge's `__swift5_types` and `__swift5_proto` sections remain a positive
control for the scanner; their absence in the Go executable is recorded, but
is no longer treated as sufficient evidence by itself.

## Scope

This names the first wall in Route A. The dynamic API admits a range, but this
minimal heap clone is neither reliably representable with its required
relative pointers nor discoverable after registration. The remaining missing
piece is a complete, accepted descriptor/record representation; T33 does not
claim that a custom linker or a purpose-built Mach-O image could never emit
one. Such an image would be an artifact of this project and violates the v2
zero-own-artifact constraint. The later layers remain unentered: a View
witness table, `_makeView` thunk, and DynamicProperty attachment have not been
synthesized.

## Reproduction

```sh
go test -count=1 -tags=swiftuioracle -run '^TestT33(SwiftRegistrationSections|DynamicConformanceRegistrationRefusal)$' ./internal/swiftuiprobe
```
