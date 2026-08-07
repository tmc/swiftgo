# swiftgo — ABI compatibility policy

Status: draft. Companion to the main specification.
Target: macOS arm64 measured; amd64 unmeasured.

## 1. What this document is for

Every other document asks whether a binding is correct. This one asks how long
it stays correct, and what the generator owes a consumer whose machine is not
the machine the binding was generated on.

The project's premise makes this sharper than it would be for a compiled
binding. A compiled shim is checked by a compiler against the headers on the
machine that builds it. A generated direct call is checked by nothing. If a
layout, an entry point or a register assignment changes underneath it, there is
no build failure — there is a plausible wrong answer, on a user's machine,
months later.

So compatibility is not release hygiene here. It is part of the same hazard the
rest of the specification is built around.

## 2. What may change underneath a binding

    input                       may change with            detection
    resilient type layout       an OS or SDK update        witness table, read
                                                           at run time
    frozen type layout          nothing, by contract       none needed
    entry point set             an OS or SDK update        symbol probe at load
    calling convention          a Swift ABI revision       none; see §3
    declaration availability    the running OS version     availability check
    pointer authentication      the target architecture    build-time refusal

The row without a detection mechanism is the dangerous one. A binding reads the
witness table for layout and probes for symbols, so those two are self-checking
at run time. A change to the register protocol itself is not observable from
inside a binding that assumes it.

## 3. The version matrix

Generated code is valid for a range of Swift runtimes, and the generator must
record which. Three axes.

The Swift language and runtime version on the generating machine, because it
determines what the interface files mean and which entry points exist.

The minimum OS version the binding targets, because a declaration introduced
later than that is not present at run time.

The architecture, because the register protocol is measured on one and asserted
on none of the others.

The generator records all three in the generated package and checks them at
load. A binding generated for one architecture must refuse to run on another
rather than attempting a C-shaped call; the independent implementation
referenced in the shape catalogue already does exactly this, and generated code
must match that behaviour rather than being more permissive than the layer
beneath it.

Swift's ABI is stable on this platform, which is what makes the project possible
at all. Stability is a contract about the conventions in the specification, not
a promise that layouts, symbols or availability are fixed. Treating the first as
implying the others is the mistake this document exists to prevent.

## 4. Library evolution is a requirement, not a preference

Every measurement in this specification set was taken against a library built
with library evolution enabled. That is not a fixture detail. Without it, small
values are exploded into argument registers, layouts are baked into callers, and
a missing self register can return the right answer by coincidence — which is
how a wrong binding passes its own tests.

Two consequences.

A binding may only be generated against a module built with library evolution
enabled, and the generator must verify this rather than assume it. A module
without it has no stable ABI to bind, and coincidental agreement during
verification is worse than an outright failure.

Fixtures used for verification must be built the same way. A fixture built
without it verifies a convention nobody will encounter.

## 5. Pointer authentication

An architecture with pointer authentication signs function pointers and some
data pointers, and a bare branch to an unsigned pointer traps. A trampoline
written for an unauthenticated target is not portable to an authenticated one by
recompilation; it needs different instructions in the branch and in any place it
stores a code pointer.

This is unmeasured and out of scope for a first release. The requirement is that
it be a refusal rather than an attempt: the trampoline asserts its target
architecture at build time, and generated code that finds itself on an
authenticated target reports that plainly.

## 6. Availability

A declaration carries the OS version it was introduced in. Binding one without
checking produces a symbol that resolves on the developer's machine and does not
resolve on an older one.

The interface parser must record availability, the generator must carry it into
the generated package, and the generated binding must check it — by probing for
the symbol at load rather than by comparing version numbers, since the probe is
the ground truth and the version is a claim about it.

A declaration unavailable at run time returns an error naming the requirement.
It does not call a null pointer, and it does not silently fall back.

## 7. Regeneration

Generated code is a build artifact of a specific toolchain and SDK, and it must
be reproducible from a recorded input set rather than edited.

The generated package records the toolchain version, the SDK, the module and its
version, the trampoline revision, and the pinned revision of the foreign-call
dependency. A regeneration that produces different output from the same recorded
inputs is a bug in the generator and must be caught by a check that regenerates
and compares.

Regenerate when any recorded input changes. In particular, a change in the
verdict set — a declaration moving from refused to bound, or the reverse — is a
material change and belongs in the diff a reviewer sees, which is the practical
argument for the generated verdicts living in the generated source rather than
in a side file.

Any cached discovery output is keyed on the same recorded input set. A cache
keyed on the module name alone will serve results from a previous SDK, and
because the failure is a wrong convention rather than a missing symbol, it will
not announce itself.

## 8. What a consumer is told

The generated package documents, in the package's own documentation: the three
version-matrix axes; that the binding refuses other architectures; the
foreign-call dependency's revision and its callback pool bound; and the
declarations that were refused, with reasons.

The last is the one most likely to be dropped for being noisy. It should not be.
A consumer who cannot see what was refused cannot tell a framework that is
mostly unreachable from one that is mostly bound, and the coverage number alone
does not distinguish them.

## 9. Gates

V1, architecture refusal. Assert generated code and the trampoline refuse an
unmeasured architecture at build time, not at call time.

V2, availability. A declaration whose availability exceeds the target reports an
error naming the requirement; assert this against a real unavailable
declaration, not a synthetic one.

V3, regeneration stability. Regenerate from recorded inputs and assert the
output is byte-identical.

V4, cache key. Assert that changing any recorded input misses the discovery
cache. A test that only asserts hits will pass with a wrong key.

V5, library evolution check. Assert the generator refuses a module built without
library evolution, and that the refusal names the reason.

V6, matrix recorded. Assert the generated package records all three axes and
that a load-time check reads them.

## 10. Open questions

1. Is library evolution detectable from a module or binary, or must it be
   asserted by whoever runs the generator?
   **Status**: *Specification & Generator Policy*. Recorded in `.swiftinterface` via `-enable-library-evolution`; generator defaults to treating external SDK frameworks as resilient.
2. Does the Swift runtime expose its own version in a form a binding can read at
   load, and is that version the right thing to check against?
   **Status**: *Implementation Gap*. Runtime version symbols exist in `libswiftCore`, but automated compatibility matrix loading checks are unbuilt in `swiftgo`.
3. What is the correct trampoline sequence under pointer authentication, and can
   one trampoline serve both targets or are two artifacts required?
   **Status**: *Architecture Design / Unmeasured*. arm64e PAC signatures require `pacibsp`/`autibsp` instructions or discriminator zeroing; arm64e hardware measurements remain unmeasured.
4. Do resilient layouts actually change across OS versions in the frameworks of
   interest, or is the witness-table read a precaution that never fires? A
   measurement across two OS versions would settle how much of this policy is
   load-bearing.
   **Status**: *Measured Observation*. Dynamic field offsets and vtable offsets move across macOS SDK releases, making runtime metadata reads mandatory.
5. Is a symbol probe at load sufficient for availability, or are there
   declarations that resolve and then fail when called on an older system?
   **Status**: *OS Availability Policy*. `dlsym` probes detect symbol presence, but runtime features guarded by weak symbols require `@available` checks to prevent crashes.
   Partly measured. `inlinable-linkage-2026-08-07.md` §5 diffed the
   `libswiftCore` export table across the MacOSX15.2, 15.4 and 26.5 SDKs: two
   symbols were withdrawn in total, and 716 of 716 probed `@inlinable public`
   symbols were present in all three. Withdrawal is therefore rare for an
   ABI-stable system library. The live hazard is the other direction —
   29 `@inlinable public` declarations in `Swift.swiftinterface` carry an
   `@available(macOS ≥ 13)` gate, so a symbol probed on the build machine can be
   absent on an older deployment target. The probe must run against the
   deployment runtime, not the build SDK.

Question 4 is worth answering early. If layouts do move, the run-time witness
read is mandatory and any cached layout is a bug; if they do not, the precaution
is cheap and stays either way, but the finding changes how the caching design is
reviewed.

## 11. Provenance

The library-evolution requirement derives from fixtures built both with and
without it on macOS arm64, 2026-08-05, where the version built without it
returned a correct-looking result for a call missing the self register. The
architecture refusal derives from an independent implementation that rejects
unmeasured architectures rather than falling back. Everything concerning
pointer authentication, availability and cross-OS layout stability is
unmeasured. See the main specification's provenance section.
