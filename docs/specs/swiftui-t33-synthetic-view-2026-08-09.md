# T33 — synthetic `View` registration

## Verdict

**WITHDRAWN 2026-08-19.** The former REFUSED verdict was false. It said:

> the Swift runtime refuses a protocol conformance record that lives outside a
> Mach-O image, so a Go-built record is neither reliably representable with its
> required relative pointers nor discoverable after registration.

A well-formed record in anonymous memory is representable, Swift discovers it,
returns its witness table, and dispatches from Swift through that table into Go.
[PROVED: `TestT33ControlWellFormedHeapRecord`, `TestT33ScratchWitnessTable`]

The failed probe did not observe rejection. It cloned a compiler descriptor,
left the Protocol field relative to the old address, and treated the Flags word
as a relative pointer. The malformed Flags value traps in the runtime. There is
no rejection branch in that measured path. [PROVED: `TestT33DiagnoseClonedRecord`; `TestT33RecordMutations/relativized-flags`]

## What was refuted

`TestT33DynamicConformanceRegistration` and
`TestT33DynamicConformanceRegistrationRefusal` were deleted. They encoded the
withdrawn claim rather than a stable mechanism. [READ: `internal/swiftuiprobe/t33_synthetic_view_darwin_test.go`]

Their verdict accepted either `swiftgo T33 heap-relative range wall` or
`swiftgo T33 heap record not discoverable`. The first marker was printed before
registration was attempted; the second could follow the malformed descriptor.
An either/or result therefore proved no conjunction: different runs could take
different paths and still pass. [PROVED: deleted-test history; replacement
mutation controls]

The range condition is real but separate: a Swift relative pointer stores an
`int32`, so anonymous memory must be placed within that range of its targets.
`TestT33GoHeapRelativeRange` measures that placement and uses a nearby mapping.
[PROVED: named test]

## Current boundary

Runtime construction is proved only at probe scope. T33 constructs a conformance
record and witness table in anonymous memory. T34 constructs type metadata, and
T35 constructs a protocol descriptor. Swift discovers the conformance and calls
Go through it. [PROVED: `cb9dc9c`, `b7915ee`, `77377d1`; LIMIT: DEV host]

Static emission into a Mach-O Swift registration section is not proved here.
Placement, relative-pointer relocation, image-local symbol scope, and discovery
from a statically emitted record remain separate requirements. [LIMIT]

This result does not yet provide a generated `View`, `_makeView` implementation,
DynamicProperty attachment, or a production binding path. [LIMIT]

## Reproduction

```sh
go test -count=1 -tags=swiftuioracle -run '^TestT33(ControlWellFormedHeapRecord|ScratchWitnessTable|WitnessDispatch|RecordMutations|GoHeapRelativeRange)$' ./internal/swiftuiprobe
```

The dispatch gate includes an adjacent-slot positive control and a nil-witness
negative twin; discovery alone is not credited as usable dispatch. [PROVED: `TestT33WitnessDispatch`, `TestT33NilWitnessEntry`]
