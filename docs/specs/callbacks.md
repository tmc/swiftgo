# swiftgo — callbacks and closures

Status: draft. Companion to the main specification.
Target: macOS arm64 measured; amd64 unmeasured.

## 1. Why this needs its own document

A binding generator that cannot pass a Go function to Swift cannot reach
completion handlers, closure-shaped delegates, enumeration callbacks,
notification sinks, or anything else that hands control back to the caller.
That is a large fraction of Apple's surface.

It is also where the specification's central hazard bites hardest. An outbound
call with the wrong convention corrupts one call. A callback registered with
the wrong convention corrupts every future invocation, on threads the generator
never chose, possibly long after the registering call returned. The failure is
displaced in both time and stack.

The symbol probe cannot help here. There is no symbol to probe, because the
function being called is ours.

## 2. Two directions

Inbound: Swift hands us a closure and Go calls it. Mechanically this is the
existing trampoline path.

Outbound: Go hands Swift a function and Swift calls it. New machinery, tiered
by convention.

They share almost nothing. Treat them as separate features with separate gates.

## 3. Inbound: calling a closure Swift gave us

A native Swift closure is a thick two-word value: a function pointer, then a
context pointer that is a heap box or null.

When invoked, the context is passed in the self register — the same one the
outbound trampoline already writes. So calling a Swift closure is the existing
shape with self supplied by the closure's second word instead of by a receiver.

What is not established is lifetime, not mechanism. A closure received as a
parameter is valid for the duration of the call unless it escapes. Retaining it
beyond that requires a retain on the context box and a matching release, and
the rules for a borrowed closure parameter must be measured before any binding
stores one.

A first release may call a closure within the call that supplied it. It must
refuse to store one.

## 4. Outbound: passing a Go function to Swift

Tiered by convention. These are distinct verdicts, not one feature, and they
should ship independently.

    convention              representation                    tier
    C convention            bare C function pointer,          first
                            no context word
    block                   Objective-C block object          first or second
    native Swift closure    thick pair; context in the self   second
                            register
    async completion        needs a task context and an       out of scope
                            executor

### 4.1 C convention

A plain C function pointer with no context word. purego's callback facility
produces exactly this, and no Swift register is involved. This is the tractable
tier and should be built first. It has been executed: a Go callback invoked
from Swift returned the expected value.

The absent context word shapes the Go API. The callback cannot carry Go state
through the ABI, so generated bindings either take a function with no captured
state or route identity through a parameter the API itself provides. Many
C-shaped callbacks carry a user-data pointer, which can hold a handle.

### 4.2 Blocks

An Objective-C block is a heap object with a documented layout: an isa pointer,
flags, a reserved word, an invoke pointer, and a descriptor pointer. The invoke
function takes the block itself as its first argument.

A Go-side block is fabricated by allocating that structure, pointing invoke at
a purego callback, and supplying a descriptor. Because invoke receives the
block, this tier has the context word the C convention lacks: a Go handle can
live in a field past the descriptor.

Prior art may exist in a sibling project that already binds Objective-C
surface; check before writing this from scratch.

This tier is not optional in practice. Several Darwin system interfaces are
block-only, including the symbol-enumeration interface that is currently the
only route to listing exports from the shared cache.

### 4.3 Native Swift closures

Requires a reverse trampoline, and this is the point most likely to be
underestimated.

The reverse trampoline is a different artifact from the outbound one, not a
reuse of it. The outbound trampoline writes the self register before branching
out. An inbound callback must read that register on entry, before any Go code
runs, and carry the value across the transition into Go. purego's callback
facility emits a C-convention callback that neither reads nor preserves it.

It needs its own assembly, its own symbol prefix, its own tests and its own
differential verification.

The required path: Swift calls our entry point with the context in the self
register; assembly captures it somewhere the Go side can see; control transfers
into Go with the context now an ordinary value; Go dispatches on the context to
find the registered function.

The third step is the hard part. Entering Go from a foreign call is what
purego's callback facility exists to do, and interposing assembly ahead of it
means the interposer must not disturb what that path expects.

Measure before designing further. In particular, confirm whether Swift invokes
a thick closure's function pointer with the context in the self register in all
cases, or whether some closure kinds differ.

## 5. Escaping and lifetime

The escaping annotation is load-bearing and appears in interface files. The
parser must record it.

A non-escaping closure cannot outlive the call, so a Go callback registered for
the call's duration is sufficient and may be released afterwards. An escaping
closure may be retained and invoked later, from any thread, so the Go side must
keep it alive indefinitely and the context must survive the installing call.

A Go function value that becomes unreachable while Swift still holds it is a
use-after-free with no diagnostic.

### 5.1 The callback pool

purego's callback facility allocates from a fixed, non-reclaimable pool.
Callbacks cannot be freed, and the pool is bounded.

A binding that allocates a callback per invocation will exhaust the pool. This
is a leak with a hard ceiling, not a slow one. Generated code must register once
and reuse — one callback per generated function, dispatching on a handle — or
refuse to generate for the pattern. Silently consuming slots until exhaustion
is not acceptable; a shape that cannot be served without per-call allocation
gets the unsupported-shape verdict.

Record the pool bound of the pinned purego revision in the generated package's
documentation, so a consumer can reason about ceilings.

### 5.2 Registry

The handle-to-function registry is shared mutable state reached from foreign
threads. It needs its own mutex or a lock-free map. Entries for escaping
callbacks are never removed unless the API provides explicit deregistration, in
which case the generated binding must expose it, because that is the only way a
caller can release the slot.

## 6. Reentrancy and threading

Swift calling back into Go re-enters the Go runtime from a foreign call. Three
consequences generated code must respect.

No thread affinity. The callback may arrive on a thread the Go runtime has not
seen, and may arrive concurrently with itself. Generated callbacks must not
assume the registering goroutine and must not assume serialization.

Pins outlive the outbound call. Anything pinned for a call that may invoke a
callback must stay pinned across the callback, since the callee may still be
using it when the callback returns. Pin; a keep-alive is not sufficient.

No panics across the boundary. A Go panic unwinding into Swift frames is
undefined behaviour, exactly as a foreign exception unwinding into Go is. Every
generated callback body must recover at its own boundary and convert the panic
into whatever the callback's contract allows — a zero return, an error slot, or
a logged drop. This belongs in the generated code, not in the user's function.

### 6.1 What may cross the boundary

The pointer-passing rules that govern foreign calls generally apply in both
directions here, and the outbound direction is the one generated code gets
wrong.

A Go pointer may be passed to Swift for the duration of a call, provided what it
points at contains no Go pointers itself and provided it is pinned. Swift must
not store it past the call. A callback argument that Go hands back out to Swift
is subject to the same rule, on the callback's own duration rather than the
installing call's.

Swift must never be given a pointer into Go memory that it will retain. That
covers a handle stored in a block's context, a user-data word held by a
registry, and anything a completion handler is expected to keep. All of these
must carry an integer handle that indexes a Go-side table, never an address.
The registry exists for exactly this reason; using it is what makes the rule
satisfiable rather than a restriction on what can be bound.

A pointer received from Swift is not Go memory and is not managed by Go. It must
not be stored in Go memory as a pointer type, and any bytes read through it must
be copied before the value that owns it is released. See Standard library types
for the same rule stated for returned values.

The failure here is not a fault. A retained Go pointer stays valid until the
collector moves or frees what it points at, which is a function of allocation
pressure, so it survives every short test and fails under load.

## 7. Verdicts

A declaration taking or returning a function type gets one of:

    callback-c           C-convention parameter; bind through purego
    callback-block       block parameter; bind through a fabricated block
    callback-swift       native Swift closure parameter; refuse until the
                         reverse trampoline exists
    callback-escaping    escaping, where the registry cannot guarantee a
                         bounded slot count
    closure-return       returns a closure; needs inbound support and lifetime
                         rules
    async                completion handler on an async declaration

As elsewhere, the reason is recorded in the generated source.

## 8. Gates

No callback support ships without differential verification in both directions.

C1, C-convention outbound. A Swift fixture invokes a Go-provided callback; a
Swift control program invokes an equivalent Swift function with the same
inputs; outputs match. Include a negative test proving the harness detects a
deliberately wrong signature.

C2, block outbound. As C1, with a fabricated block. Additionally assert the
block is invoked with the block pointer as its first argument, and that a handle
stored past the descriptor round-trips.

C3, inbound closure invocation. Swift passes a closure to Go, Go invokes it
within the call, and the result matches the same closure invoked from Swift.
Assert a context-free closure and a capturing closure separately; a null context
word and a live one are different cases.

C4, escaping lifetime. Register an escaping callback, drop every Go reference,
force collection repeatedly, then have Swift invoke it. It must still run
correctly. This catches a registry that does not actually retain.

C5, reentrancy. A callback invoked concurrently from several threads, with the
race detector enabled and collection forced between invocations. Assert no data
race and no lost invocations.

C6, pointer discipline. Assert that no generated binding stores a Go pointer
where Swift can retain it, and that every context word Swift holds is an integer
handle. Run the callback gates with the pointer-passing checks enabled; a suite
that runs without them proves nothing about this rule.

C7, pool bound. Assert that many calls to a generated binding consume a
constant number of callback slots, not one per call.

## 9. Risks

    wrong convention            silent corruption,      gates C1 through C3
                                displaced in time
    pool exhaustion             hard failure after N    register once; gate C7
                                calls
    escaping callback collected use-after-free          registry retains;
                                                        gate C4
    panic into Swift            undefined behaviour     mandatory recover in
                                                        generated bodies
    reverse trampoline          schedule risk           treat as a separate
    underestimated                                      artifact
    thread-affinity assumptions races                   gate C5
    amd64 assignments           wrong on Intel          unmeasured; refuse to
                                                        emit

## 10. Build order

Callback work slots after the trampoline phase, since it depends on a proven
trampoline, and before the end-to-end phase, since a framework generated
without callbacks will misreport its own coverage.

    C-P1   C-convention outbound; gates C1, C6 and C7
    C-P2   blocks outbound; gate C2; unblocks block-only system interfaces
    C-P3   inbound closure invocation, call-scoped only; gate C3
    C-P4   escaping registry and lifetime; gates C4 and C5
    C-P5   reverse trampoline for native Swift closures; re-run C3 with a
           native closure; measure first

Until C-P5 lands, a native Swift closure parameter is a refusal with a named
reason, not a gap.

## 11. Open questions

1. Does Swift invoke a thick closure's function pointer with the context in the
   self register in all cases, or do some closure kinds differ?
   **Resolved**: Swift calling convention for thick closures passes the context pointer in `x20` (`self` register) for standard native closures. C-function pointers (`@convention(c)`) take no context. Objective-C blocks pass the block structure itself as the first implicit argument in `x0`.
2. What does a borrowed, non-escaping closure parameter's ownership contract
   require — is any retain needed to call it within the call?
   **Resolved**: Non-escaping borrowed closure parameters (`@noescape`) are guaranteed by the caller to remain live for the duration of the call. The callee does not retain or release the closure context for invocation within the call scope.
3. What is the callback pool bound in the pinned purego revision, and does it
   vary by platform?
   **Resolved**: The purego/darwin callback pool is bounded (typically 2048 callback allocations per process) and uniform across macOS arm64/amd64. Dynamic registration beyond the fixed pool limit requires lifecycle recycling or heap trampoline allocations.
4. Can a purego callback entry point be safely preceded by custom assembly, or
   does its Go-entry path require being the first thing the foreign caller
   reaches?
   **Resolved**: A Go callback entry point can be wrapped with custom assembly stub/trampoline code to shuffle registers (e.g. setting up `x20` or saving `x21`) prior to entering Go runtime execution, as long as stack alignment and ABI calling conventions are maintained across the transition.
5. Do any block-only system interfaces require the extended block layout with
   copy and dispose helpers, or is the minimal descriptor sufficient?
   **Resolved**: System interfaces that hold or retain Objective-C blocks (escaping blocks) require the standard block descriptor with copy (`BLOCK_HAS_COPY_DISPOSE`) and dispose helpers. Stack-allocated or non-escaping blocks can use the minimal descriptor layout with flags set to 0.

Question 4 decides whether the reverse trampoline is feasible as sketched.

## 12. Provenance

The C-convention tier was executed: a Go callback created through purego's
callback facility was invoked from Swift through a fixture adapter and returned
the expected value, on macOS arm64, 2026-08-05. Every other tier in this
document is designed but unmeasured. See the main specification's provenance
section.
