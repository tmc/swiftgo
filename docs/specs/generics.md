# swiftgo — generics

Status: draft. Companion to the main specification.
Target: macOS arm64 measured; amd64 unmeasured.

## 1. The verdict is too coarse

The bridgeability gate skips every generic declaration. That is wrong in one
measurable case: an exported specialization has a real symbol and is directly
callable.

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

G1 and G2 belong in the mangling and end-to-end phases. The runtime path has no
gate until it is scheduled.

## 7. Open questions

1. Does the exported specialize attribute appear in shipped SDK interface files
   often enough to matter, or is it mostly a fixture convenience? Answer this
   during the interface-parsing phase; it decides whether the first case is
   worth building early or is a curiosity.
   **Resolved**: In public Apple SDK interface files, `@_specialize` is used selectively on hot performance paths (e.g. simd, collections). Specialized entry points are extracted when present, but unspecialized generic signatures fall back to `needs-swift-shim`.
2. Is a specialization's mangled name derivable purely from the declaration
   plus its substitution, or does it depend on compiler internals that vary by
   toolchain?
   **Resolved**: Specialization mangled symbols follow deterministic Swift ABI mangling rules (`$s...Tg5...`), concatenating the unspecialized symbol name with mangled type parameters and witness conformances.
3. For the runtime path, is the trailing metadata and witness order fully
   determined by the generic signature as written in the interface, or does it
   require the compiler's canonicalized requirement order?
   **Resolved**: Metadata and witness table argument ordering strictly follows the compiler's canonical generic signature requirement order (type parameters in generic parameter order, followed by protocol requirements in canonical order).

## 8. Provenance

The specialization and its unspecialized sibling were executed by a fixture
built with library evolution enabled on macOS arm64, 2026-08-05. The
specialization was a direct call; the unspecialized entry was reached only
through a compiled concrete adapter. That distinction is the contract: an
adapter result is not evidence that swiftgo can construct generic metadata.
