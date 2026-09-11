# Static conformance emission

## Verdict

**PROVED 2026-08-19 on DEV.** A Go assembly object emits one complete Swift
protocol-conformance scene into the executable's `__DATA_CONST,__rodata`
section under `CGO_ENABLED=0`. The scene contains the registration record,
conformance descriptor, witness table, context descriptors, protocol
descriptor, value witness table, and metadata. [PROVED:
`TestT36StaticRelocations`]

After explicit `swift_registerProtocolConformances` registration, the Swift
runtime returns the emitted witness table for the emitted metadata and protocol.
Requirement zero travels through the conformance descriptor's
`WitnessTablePattern` field, then witness-table slot zero, and computes from the
runtime receiver. The adjacent slot is an in-bounds control. [PROVED:
`TestT36StaticConformanceDispatch`]

This does not prove automatic discovery from a compiler-named Swift registration
section such as `__swift5_proto`. The Go internal linker folds a custom section
from a host object into Go read-only data, so this slice uses explicit runtime
registration. [LIMIT: local object-link probe; no automatic-section gate]

## Placement

The emitted image is one 280-byte `NOPTR|RODATA` symbol. The loaded address maps
back, after subtracting the main image's nonzero ASLR slide, to one final Mach-O
section: `__DATA_CONST,__rodata`. A mutation that drops `RODATA` moves the image
and reddens the placement gate. [PROVED: `TestT36StaticRelocations`;
`TestT36StaticEmissionTeeth/the_static_record_emitted_into_writable_data`]

No generated Swift binding source, project-owned dynamic library, `_cdecl`
bridge, or cgo participates in the path. The focused gate is run with
`CGO_ENABLED=0`. [PROVED: command below; READ:
`internal/swiftuiprobe/static_image_darwin_arm64.s`]

## Relocation

The conformance record and Swift descriptors use signed 32-bit relative words.
Their on-disk words are unchanged in the loaded image and resolve to targets
inside the same object. Absolute witness, metadata, and value-witness words use
ordinary Go relocations; each loaded value equals its on-disk virtual address
plus the measured dyld slide. [PROVED: `TestT36StaticRelocations`]

Moving the record's descriptor delta from 8 to 12 reddens the relocation gate.
[PROVED:
`TestT36StaticEmissionTeeth/the_conformance_record_points_four_bytes_past_its_descriptor`]

## Scope

The image symbol uses Go assembly's object-local `<>` suffix. A gate links two
packages carrying the same source spelling, observes distinct image addresses,
and reads two non-external Mach-O symbols. Removing `<>` reddens that gate after
the test starts. [PROVED: `TestT36StaticSymbolsAreObjectLocal`;
`TestT36StaticEmissionTeeth/the_static_image_symbol_given_process-wide_scope`]

Object-local scope prevents two package copies in one image from colliding. It
does not by itself prove a policy for records duplicated across separately
loaded images. [LIMIT]

## Runtime use

The child process first requires conformance lookup to return nil, registers
exactly the four-byte record range from the read-only image, then requires the
lookup result to equal the emitted witness table. Calling slot zero for two
receiver values produces receiver plus 36; calling the adjacent slot produces
its distinct sentinel. Changing the addend to 37 reddens the dispatch gate.
[PROVED: `TestT36StaticConformanceDispatch`;
`TestT36StaticEmissionTeeth/the_static_witness_computes_the_adjacent_answer`]

Registration changes global Swift runtime state, so the gate uses a child
process and verifies one success marker after all assertions. [READ:
`TestT36StaticConformanceDispatch`]

## Reproduction

```sh
CGO_ENABLED=0 go test -count=1 -run '^TestT36Static' ./internal/swiftuiprobe
go test -count=1 -tags=swiftgenmutation -run '^TestT36StaticEmissionTeeth$' ./swiftgen
```

The first command is the positive proof. The second copies the repository for
each on-disk mutation and requires its null controls to stay green. [READ:
`runTreeMutationTeeth`]

## Boundary for S1

S1 may rely on statically emitted object-local Go data plus explicit Swift
runtime registration. It may not claim compiler-style automatic section
discovery, generated conformance emission, or a generated `View` from this
probe. [PROVED: static probe; LIMIT: unimplemented generator path]
