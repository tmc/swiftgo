# swiftgo — generics

Status: draft. Companion to the main specification.
Target: macOS arm64 measured; amd64 unmeasured.

## 1. The verdict is too coarse

SUPERSEDED 2026-08-18 by T1a/T1b/T1c, T2a/T2b and T3: the gate no longer skips
every generic declaration. What follows is the first measurement that showed
the blanket skip was wrong — an exported specialization is directly callable.

Measured, without any adapter:

    @_specialize(exported: true, where T == Int64)
    @inline(never)
    public func specialized<T>(_ value: T) -> T { value }

    specialized<Int64>(42) == 42     // direct call to the concrete specialization

The unspecialized sibling had no callable concrete symbol and was reached only
through a compiled adapter:

    @inline(never)
    public func generic<T>(_ value: T) -> T { value }

So generic is not one verdict. It is at least three.

## 2. Three cases

    case                          symbol in the library    verdict
    exported specialization       yes, a concrete symbol   direct or stub, by
                                                           its shape
    unspecialized, satisfiable    no concrete symbol; the  generic-runtime;
    at run time                   generic entry takes      deferred, not
                                  metadata and witness     impossible
                                  tables as trailing
                                  arguments
    unspecialized, unsatisfiable  none                     no-symbol

The distinction is decided by the symbol probe, which the specification already
calls the gate of record. No new gate is needed to pick up the first case:
mangle the specialization, probe it, and if it resolves, bind it like any other
declaration.

The exported qualifier on the specialize attribute is load-bearing. Without it
no symbol is published. The interface parser must record the attribute and its
arguments, not merely its presence.

## 3. Mangling specializations

A specialization has its own mangled name encoding the concrete substitution,
distinct from the generic entry point's. The mangler must be able to produce
it, and the round-trip self-check applies: mangle the specialization, demangle
it, compare against the declaration plus its substitution.

Build the golden corpus the same way as everything else: compile a probe that
references the specialization, read the undefined symbols out of the caller,
keep them. That method already produced the framework symbols cited elsewhere
and generalizes here.

Where a module publishes several specializations of one function, each is a
separate binding candidate with a separate verdict.

## 4. The runtime path, and why it is deferred

An unspecialized generic entry point is callable in principle: the ABI passes
type metadata and protocol witness tables as trailing arguments, and the
runtime package can already produce both.

What makes it a subsystem rather than a feature:

The number and order of trailing metadata and witness arguments derives from
the generic signature, including inherited and associated-type requirements.
Getting the count wrong shifts every argument.

Generic parameters are frequently passed indirectly regardless of size, so most
such calls also need an indirect result and witness-driven buffers. See ABI
shapes.

The failure mode is the specification's central hazard: a wrong
trailing-argument count returns a plausible value.

Defer this until after breadth work, but record it as generic-runtime so the
coverage report distinguishes "we have not built this" from "this cannot work."

## 5. Verdicts

Replacing the single generic row in the bridgeability gate:

    direct or stub    exported specialization, treated as an ordinary
                      declaration of its concrete shape
    generic-runtime   generic entry point requiring metadata and witness tables
                      as trailing arguments; deferred
    no-symbol         neither a specialization nor a resolvable generic entry

## 6. Gates

G1, exported specialization. Parse a declaration carrying an exported
specialize attribute, mangle the specialization, resolve it, call it, and
differentially verify. The measured fixture is the model.

G2, negative control. The unspecialized sibling must produce no-symbol or
generic-runtime, and must not be bound. A generator that emits a binding for it
has failed, even if some call appears to work.

G3, mangling round-trip. Every specialization in the probe corpus round-trips
through the demangler and matches its golden symbol.

G1 and G2 belong in the mangling and end-to-end phases.

G4, hidden-argument order. Added by T1b, and the gate of record for the runtime
path: exchanging the two type-metadata words of a call with two type parameters
must make the differential disagree by the exact wrong integer, for both
substitutions. A wrong order does not fault — it returns the other
substitution's plausible value — so the swap is the evidence and a successful
call is not. Covers only the requirement-free case the runtime path now
executes; a constrained signature is still refused and still has no gate. See
docs/specs/t1b-generic-execution-2026-08-16.md.

## 7. Open questions

1. Does the exported specialize attribute appear in shipped SDK interface files
   often enough to matter, or is it mostly a fixture convenience? Answer this
   during the interface-parsing phase; it decides whether the first case is
   worth building early or is a curiosity.
   **Status**: *Observation from Apple SDK Interfaces*. `@_specialize` appears selectively on performance-critical paths (e.g., SIMD, Collection standard algorithms). Unspecialized signatures remain deferred (`needs-swift-shim`).
2. Is a specialization's mangled name derivable purely from the declaration
   plus its substitution, or does it depend on compiler internals that vary by
   toolchain?
   **Status**: *Swift Mangling Spec / Unimplemented*. Specialization mangling follows `$s...Tg5...` ABI rules, but automatic generation requires end-to-end substitution mangling in `swiftmangle` (pending implementation).
3. For the runtime path, is the trailing metadata and witness order fully
   determined by the generic signature as written in the interface, or does it
   require the compiler's canonicalized requirement order?
   **Status**: *Measured with two witness tables, T1c, 2026-08-16*. Order
   follows the canonical generic signature requirement order: all type metadata
   in generic-parameter order, then all witness tables in the order the
   interface prints the requirements. Measured on arm64 for a signature stating
   no requirement — `twoParams<A, B>(_:_:)` is
   `x0 = &a, x1 = &b, x2 = metadata(A), x3 = metadata(B)` — and for one stating
   two: `t1cxHeldUnit<H>(_ h: H.Type) where H : T1cxHolder, H.Element : T1cxUnit`
   is `x0 = the metatype, x1 = metadata(H), x2 = witness(H : T1cxHolder),
   x3 = witness(H.Element : T1cxUnit)`, read off the compiled callee's
   disassembly and then executed from Go through `swiftcall.Plan.Hidden`.
   Exchanging the two witness tables does not return a wrong number on this
   host; it dies inside the call, because the callee loads a function pointer
   out of a table of the wrong shape. See
   docs/specs/t1b-generic-execution-2026-08-16.md and
   docs/specs/t1c-generic-metadata-2026-08-16.md.

## 8. Provenance

The specialization and its unspecialized sibling were executed by a fixture
built with library evolution enabled on macOS arm64, 2026-08-05. The
specialization was a direct call; the unspecialized entry was reached only
through a compiled concrete adapter. That distinction is the contract: an
adapter result is not evidence that swiftgo can construct generic metadata.
