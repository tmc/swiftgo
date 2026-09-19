# swiftgo — direct Go bindings for Swift frameworks

This document defines the enduring ABI and evidence rules. Sections that
describe implementation status are snapshots, not the current roadmap. See
[`generic-interop-roadmap-2026-08-14.md`](generic-interop-roadmap-2026-08-14.md)
for milestones and ordered work; `completion.md` is the superseded predecessor.

Status: draft.
Target: macOS arm64 measured; amd64 unmeasured.

## 1. Goal

Generate Go bindings that call Swift framework code directly. No Swift source
is compiled into the user's build: no shim, no C wrapper, no bridge library, no
cgo, and no toolchain at run time. The user writes Go, runs `go build`, and
links nothing but the system libraries already on the machine.

Non-goals, each for a stated reason rather than by omission:

Compiling Swift. A declaration that needs a Swift compiler to be callable is
out of scope by construction. Which declarations those are is the subject of
Reachability.

WITHDRAWN 2026-08-18. SwiftUI and other result-builder APIs were a non-goal
here; the generic-interop roadmap removed it. See S1-S6 and M0.

WITHDRAWN 2026-08-18. Swift concurrency was a non-goal; A1 landed. See A1, A2.

Linux Swift. Nothing here precludes it; nothing here targets it.

## 2. Companion documents

This document is the trunk. Each companion owns one subsystem and carries its
own verification gates and open questions. Where a companion and this document
disagree, the companion is closer to the measurements and wins.

    Reachability   which patterns are reachable without compiling Swift
    Dispatch       direct symbols, thunks, witnesses, accessors
    ABI shapes     tuples, inout, enums, Optional, existentials, indirect
                   results, stack arguments
    Lowering       register allocation, return cutovers, ownership conventions
    Generics       exported specializations versus runtime metadata
    Ownership      class lifetime, non-trivial values, thrown errors
    Stdlib types   String, Array, variadics
    Callbacks      inbound closures and outbound Go functions
    Concurrency    async and actors
    Compatibility  version matrix, availability, regeneration

Reachability, Dispatch and ABI shapes answer whether a declaration can be
called at all. Lowering, Ownership and Stdlib types answer how. Compatibility
answers for how long.

## 3. Why this is possible

Swift's calling convention on arm64 is the ordinary C convention plus three
dedicated register assignments and an ownership protocol. All of it is
observable at run time.

    x20   self         instance pointer or type metadata
    x21   error        zeroed before the call, read after
    x8    result       buffer address for an indirect return
    x22   task         async only; see Concurrency

An ordinary C call sets none of them.

### 3.1 Measured behaviour

Each row was executed against a resilient fixture library and, where noted, the
system CryptoKit framework.

    declaration shape              as a C call      through a trampoline
    top-level func, trivial args   correct          correct
    small loadable struct return   correct          correct
    method on a loadable struct    correct          correct
    method on a class              fault            correct
    static method or getter        fault at zero    correct
    method on a resilient struct   silent garbage   correct
    throws                         value only       value and error

Against the real CryptoKit framework:

    bits256 raw bytes           [0 1 0 0 0 0 0 0]   metadata in x20, buffer in x8
    bitCount, self by pointer   256                 correct
    bitCount, self in x0        4377042492          wrong, and it does not crash

### 3.2 The hazard that shapes the design

The last line above is the most important fact in this document set.

A wrong ABI decision does not reliably fault. It returns a plausible integer.
Any process that treats "the symbol resolved and the call returned" as evidence
of correctness will emit bindings that are silently wrong.

As a rule: symbol resolution plus a non-crashing call is not a bridgeability
gate. ABI shape is.

Every correctness gate in this document set is therefore differential (§10). A
binding is believed only when its result matches the same call made from real
Swift.

## 4. Architecture

Each package has one concern. The current dependency direction is:

    cmd/swiftgo -> swiftgen
    swiftgen -> swiftinterface, swiftmangle, swiftcall
    swiftmangle -> swiftruntime
    swiftruntime -> swiftcall

`swiftcall` is the ABI carrier. `swiftruntime` builds metadata and ownership on
that carrier. `swiftinterface`, `swiftmangle`, and `swiftgen` remain in this
repository because a generator eligibility change is not complete until its
runtime convention and differential mutation land with it.

### 4.1 swiftruntime

Binds the Swift core library through the loader and exposes the runtime's own
introspection and value ownership. The implementation lives in this package.

Existing surface: open the core library; look up type metadata by mangled name
or by symbol; look up a protocol descriptor; test conformance; demangle a
symbol without a toolchain; load an additional image.

Surface to add, in priority order:

    type Layout struct {
        Size, Stride, Alignment uintptr
        Trivial                 bool
        BitwiseTakable          bool
        ExtraInhabitants        uint32
    }

    func (t Type) Layout() Layout
    func (t Type) Copy(dst, src unsafe.Pointer)   // initializeWithCopy
    func (t Type) Destroy(p unsafe.Pointer)       // destroy
    func (t Type) Take(dst, src unsafe.Pointer)   // initializeWithTake

Keep raw symbol bindings in their own file, separate from the Go API wrapping
them.

### 4.2 Value witness tables

The value witness table pointer sits one word before the metadata pointer.
Offsets below are from the table's base: eight function pointers, then the
layout numbers.

     0   initializeBufferWithCopyOfBuffer
     8   destroy
    16   initializeWithCopy
    24   assignWithCopy
    32   initializeWithTake
    40   assignWithTake
    48   getEnumTagSinglePayload
    56   storeEnumTagSinglePayload
    64   size                  uintptr
    72   stride                uintptr
    80   flags                 uint32; bit 0x10000 set means non-trivial (IsNonPOD); clear means trivial
    84   extraInhabitantCount  uint32

An earlier revision of this document listed these shifted one word earlier,
placing size at 56. The table above matches what was verified against a
resilient CryptoKit type. Reading size eight bytes early returns a plausible
number rather than faulting, which is §3.2 exactly, so P1 must re-confirm these
offsets by measurement rather than trust either table.

The flags word is the authority on triviality. Never infer it from size. A
resilient framework may report an eight-byte size and still pass the value
indirectly; small and scalar does not imply direct passing.

### 4.3 swiftcall

Owns the calling convention. It classifies a declaration into a shape and
supplies the trampoline for that shape. The shape catalogue and the
classification struct are in ABI shapes.

The shape set is small and closed, so trampolines are written once, by hand, in
assembly assembled at build time. Nothing is generated at run time.

A trampoline takes a pointer to a control block on the C ABI, moves the
declared arguments down one register position, places self in x20, zeroes x21
immediately before the branch, calls the target, and records the results and
x21 back into the block. It runs on the system stack by way of the runtime's
foreign-call entry point, which supplies the stack switch that calling an
arbitrary C function pointer from Go assembly requires. That entry point is why
assembly alone is not sufficient.

Requirements:

Control-block offsets come from the assembler's generated header, never
hardcoded, so adding or reordering a field cannot silently corrupt a call.

Every callee-saved register the trampoline touches is saved and restored,
including the link register. The branch clobbers it, and losing it corrupts the
return path in a way that presents far from the cause.

Every global assembly symbol carries a unique prefix. Colliding with another
package's globals is a link-time failure that reads as nonsense.

Arguments and the control block are pinned for the duration of the call. Pin
them; a keep-alive is not sufficient, because it prevents collection without
preventing movement.

### 4.4 Why not build trampolines at run time

The first working version generated them as data: map a page writable, write
instructions, remap it executable, invalidate the instruction cache, hand the
page over as a C function pointer. It proved the register contract and was then
replaced, for three reasons in order of severity.

It does not survive codesigning. An ordinary anonymous mapping cannot
legitimately become executable under the hardened runtime; that path needs a
just-in-time mapping, the matching write-protect calls, and an entitlement that
store distribution will not grant. Unsigned probes pass, which is precisely the
environment that hides the problem.

Hand-emitted encodings are unreviewable. A literal-pool offset is measured in
words from the loading instruction, not bytes and not from the start of the
stub; encoding it against the wrong base produces a jump to a shifted address
that faults far from the mistake. That bug was made once. An assembler computes
these offsets and cannot get them wrong, and a disassembler then shows a
reviewer the exact sequence.

Two implementations drift. Do not keep the runtime builder as an alternative.

### 4.5 An alternative worth recording

An independently measured implementation reaches the same registers through a
vendored-assembly integration rather than an owned trampoline. Both agree on
the arm64 register contract: self in x20, x21 zeroed on entry and captured
after, x8 for an indirect result, and the error object neither interpreted nor
released. Independent agreement on the part most likely to be silently wrong
strengthens the evidence, but does not replace swiftgo's own differential
gates.

swiftgo still prefers the owned trampoline: no fork, no patch, and no
dependency on a pinned third-party assembly layout.

### 4.6 Measured boundaries

More than seven ordinary integer arguments is refused. Stack-argument shifting
was attempted and did not reproduce the Swift ABI; the ninth argument was lost.
Until measured correctly these shapes get the unsupported-shape verdict rather
than a trampoline.

The amd64 assignments — r13 for self, r12 for error, rdi for the indirect
return — are not yet measured. Verify them against a fixture before generating
any amd64 binding; do not assume them from the arm64 result. Refuse to emit
until then.

### 4.7 swiftinterface

Parses the textual interface files the SDK ships. These are the declaration
source; do not scrape documentation JSON for them.

The files are Swift source with bodies elided, so the parser needs declaration
syntax only: types, functions, availability, attributes, generic clauses, and
conformance lists. It needs no statements or expressions.

Emit a neutral declaration IR recording, per declaration: module, parent type,
name, argument labels, parameter and result types, static, throws, mutating,
availability, and every attribute verbatim with its arguments. Attributes are
load-bearing. Inlinable and always-emit-into-client decide bridgeability (§5);
frozen decides whether a layout may be baked in; escaping decides callback
lifetime; specialize decides whether a generic has a symbol at all.

### 4.8 swiftmangle

Turns a declaration into the mangled symbol to look up, and back.

The reverse direction comes free from the runtime's demangler: mangle,
demangle the result, compare against the declaration. This is a syntax check,
not a correctness check. The demangler discards the nominal kind, so
$s6CoreML7MLModelVMa and $s6CoreML7MLModelCMa both demangle to "type metadata
accessor for CoreML.MLModel". A symbol can round-trip and still fail dlsym.

Nominal kind is a parameter, taken from the declaration: struct V, class C,
enum O. Getting it wrong is invisible to the round trip and fatal at lookup.

Mangling is the highest-risk mechanical component. The compiled probe corpus is
the half with teeth. Build it against a corpus:
compile probe sources that reference declarations, read the undefined symbols
out of the resulting object, and use those as golden tests. This method also
sidesteps the shared cache, because the caller is an ordinary local file even
when the framework it references has none.

### 4.9 swiftgen and the command

Generation is the last thing to build, not the first. It consumes the
declaration IR plus a per-declaration verdict and emits Go.

    swiftgo inspect <interface> <Module>       declarations and their verdicts
    swiftgo gen <interface> <Module> <library> -o <dir>
                                               generate the binding package
    swiftgo verify <dir>                       differential run against Swift

The interface file and the library are named rather than derived from the
module. Gen resolves every candidate symbol against that library before
emitting anything for it, so the command cannot be run without the image the
bindings will call.

Generation remains narrower than the verdict list below, but it is no longer
limited to top-level `Int` and `Bool` functions. Measured slices include scalar
`Double`, word-exact spilled `Double`, owning resilient-struct methods, and
selected property accessors. The exact current surface and census belong in
[`generic-interop-roadmap-2026-08-14.md`](generic-interop-roadmap-2026-08-14.md), because they change when a
milestone lands; `completion.md` is the superseded predecessor named above.
Everything outside the measured slices is refused and recorded with a reason.

A function returning Void is refused too, although it is callable. Nothing it
returns can be compared against Swift, and the generator emits no binding it
cannot verify: the evidence for a call that only has to not crash is the
evidence section 3.2 says is worthless.

## 5. The bridgeability gate

Every declaration gets exactly one verdict, and the reason is recorded in the
generated source so a reader can see why something is missing.

    direct              shape needs no trampoline
    stub                needs x20, x8, or x21
    no-symbol           lookup fails; there is nothing to call
    dispatch-unmeasured only a dispatch thunk resolves; see Dispatch
    witness-dispatch    protocol requirement; needs a conformance lookup
    class-dispatch      overridable method; needs class metadata
    accessor-coroutine  a _read or _modify accessor; a yield-once
                        convention over a runtime-allocated frame
    accessor-addressor  an unsafeAddress or unsafeMutableAddress accessor;
                        an ordinary symbol nothing mangles
    ambiguous-entry     several entry points resolve; see Dispatch
    inlinable           @inlinable; the symbol usually exists and nothing
                        here can name it to find out
    emit-into-client    @_alwaysEmitIntoClient or @backDeployed; the body is
                        emitted into the client and no ABI symbol exists
    generic-runtime     needs metadata and witness tables; see Generics
    async               async declaration; see Concurrency
    actor-isolated      actor or global-actor isolated; see Concurrency
    throws-unmeasured   throwing declaration; the error register is read but
                        no error is extracted from it or released
    mutating-self       mutating method; self is inout and its storage is
                        unmeasured
    metatype-self       static method; self is type metadata, which nothing
                        obtains
    deinitializer       the runtime calls it when the last reference drops;
                        there is no correct call site for it here
    objc-entry          @objc declaration; the Objective-C entry is a local
                        symbol reached by selector, with self in x0
    key-path            a key path parameter or result; the value is
                        runtime-built and its accessors are local symbols
    unsupported-type    a parameter or result we cannot represent
    unsupported-shape   stack arguments or another unmeasured shape
    needs-swift-shim    reachable only by compiling Swift; see Reachability
    unmeasured          plausibly reachable; nobody has proven it

`throws-unmeasured`, `mutating-self` and `metatype-self` were added after the
flags behind them were found parsed and never read, which left every throwing,
mutating and static declaration classified direct. The stub line above claims x21, and that claim is narrower
than it reads: `swiftcall.Call` returns the register, and a fixture confirms it
is set on a throwing call and zero on the calls either side, but nothing turns
the pointer into a Go error or releases it, and it arrives at +1. Reading a
thrown error's message means reading an existential through its conformance,
which is the witness-dispatch problem under another name. So a throwing
declaration is refused ahead of the stub tier rather than by it.

`deinitializer`, `objc-entry` and `key-path` were added after the same kind of
search, this time for shapes the parser was silent about. Two of the three were
reaching direct: an `@objc` member spells nothing else the classifier reads, and
a key path is neither a String nor a float nor an Array, so a declaration taking
one passed every check and came out bindable. A deinitializer was worse than
wrong, it was absent — a `.swiftinterface` spells it `@objc deinit`, which names
no keyword the parser had, so every class's deinitializer parsed into nothing at
all.

Their suffixes were demangled off a compiled fixture rather than taken from any
description; Dispatch, section 8 records what was measured, and its standing
rule applies here too — the classifier reads the declaration, not the suffix.
The three are separate verdicts because the unblock paths are separate: a
deinitializer needs a refcount story it may never have, an `@objc` member needs
`objc_msgSend` and a class object, and a key path needs the runtime to build the
value before anything can be passed one.

`accessor-coroutine`, `accessor-addressor` and `emit-into-client` were added
after a third search, this time through the constants rather than through the
parser: for each declared verdict, is it ever assigned, and is its reason still
true. Three answers were wrong.

`accessor-coroutine` was declared and assigned nowhere, on the belief that
`_read` and `_modify` are never printed into a `.swiftinterface`. They are —
one accessor per line inside the property's braces, measured by compiling a
fixture with `-emit-module-interface -enable-library-evolution` — and so are
`unsafeAddress` and `unsafeMutableAddress`, which had no verdict at all. The
parser now reads those lines, and every property was reaching `direct` before
it did: a `var` parses with no name, no parameters and no result, which passes
every check the classifier makes.

A property is refused, and the reason is not that the interface cannot tell a
stored property from a computed one. It can. It also would not matter if it
could not: under library evolution a stored property exports the same getter,
setter and `modify` set as a computed one, so there is no offset a caller may
use and both answers lead to the same code. The honest reason is about this
tooling — nothing mangles an accessor symbol and nothing calls one — which is a
statement with an expiry date rather than a property of the format.

`inlinable` said "body lives in the client; no symbol exists, ever". That is
true of `@_alwaysEmitIntoClient`, whose measured export rate in the shipping
SDK is 0 of 700, and false of `@inlinable`, of which 720 of 951 have an
exported symbol and 716 of 716 resolved through `dlsym` and returned the
declared answer. The two attributes take different linkage limits and now take
different verdicts. `@inlinable` stays refused for a reason that expires: no
function-symbol mangler exists here, so the classifier cannot find out which
quarter of them has no symbol, and refusing all of them to avoid accepting that
quarter is right only while that is true.

`async-completion` was deleted. It named a completion-handler entry point that
the compiler does not emit for a Swift `async` declaration and that the printed
interface does not mention either, so nothing could ever assign it. See
Concurrency, section 5. A verdict that cannot fire is not a gap in coverage, it
is a claim of coverage that does not exist.

The same search found `callback-c`, `callback-block`, `callback-swift` and
`closure-return` declared and assigned nowhere while a declaration taking a
closure came out `direct`: a closure is neither a String nor an Array nor a
float nor a key path, so it passed every check. Classify now reads a function
type in a parameter or a result and answers with the tier Callbacks, section 7
names. `callback-escaping` is still unassigned, and that is deliberate:
escaping is orthogonal to the convention, and which of the two answers a
declaration carrying both is a rule Callbacks does not state. Parse does not
record the modifier either. Both are the work that earns it.

Five verdicts remain declared and unassignable, all for the same reason —
Classify never resolves a symbol. `dispatch-unmeasured`, `ambiguous-entry`,
`class-dispatch` and `witness-dispatch` all ask which entry points exist for a
declaration, and `no-symbol` is assigned today only for a declaration whose
name Parse failed to read, not for one whose symbol failed to resolve.
`generic-runtime` and `needs-swift-shim` are subsumed by `generic` until the
classifier separates a signature it could specialise from one it could not.
They are recorded here rather than deleted because the measurement that would
assign them is named, which is what separates pending work from a claim of
coverage; if the symbol probe of §5 is not built, they should go the way
`async-completion` went.

The symbol probe is the gate of record, with an asymmetry that follows from
§3.2: failure to resolve is conclusive evidence a declaration is unbindable,
while successful resolution is not evidence that it is bindable.

Run the probe at generation time and record the result. Do not defer it to the
user's run time.

## 6. Value representation

Two tiers, decided by the value witness flags word.

Trivial types — integers, floats, C-like structs — are copied bitwise and map
to plain Go types. No runtime involvement. This covers the large majority of
calls and must not pay for the machinery the other tier needs.

Non-trivial types own a buffer sized by stride and are handled through the
witness functions. Construct by passing the buffer address as the indirect
return slot; copy with initializeWithCopy, never with Go assignment; release
with destroy. Never let a Go copy of the wrapper escape sharing one buffer: the
Go type must be a pointer type or carry a non-copyable marker.

Lifetime rules, including the interaction between cleanup and in-flight calls,
are in Ownership. String, Array and variadics are in Stdlib types.

## 7. Errors

A throwing function needs x21 cleared before the call and read after it. The
trampoline stores the register into a caller-supplied slot. A non-zero slot
means an error object is live and owned by the caller.

The eventual mapping to Go's error extracts the message through the runtime and
releases the object, giving an ordinary signature:

    func (d Digest) Verify(sig []byte) (bool, error)

Until the ownership contract is measured, a lower layer may return the raw
pointer without interpreting or releasing it, and must say so. A wrong release
is a use-after-free; leaking is the safer error, and it must be stated rather
than silent. Ownership carries this further.

Zeroing on entry is not optional. Without it a stale value from a previous call
is indistinguishable from a fresh throw, so the test must include a
non-throwing call after a throwing one, asserting the slot returns to zero.

## 8. Package layout

    cmd/swiftgo        command
    swiftruntime       metadata, value witness tables, demangling
    swiftcall          shapes and hand-written trampolines per architecture
    swiftinterface     interface parser
    swiftmangle        symbol mangling
    swiftgen           code generation
    internal/fixture   Swift sources built into test libraries

Package names are explicit, lowercase, unabbreviated, and scale to siblings.

## 9. Build order

Each phase has an exit gate that must pass before the next begins. The gates
are what make the phases meaningful; do not carry a failing one forward.

P1, swiftruntime with value witness tables. Gate: for ten standard library and
framework types, report size, stride and triviality matching what a Swift
program observes. This gate also re-confirms the §4.2 offsets by measurement.

P2, swiftcall on a fixture. Gate: class methods, static getters,
resilient-struct getters and throwing functions all return correct values
through the trampoline, against a fixture whose Swift source is in the tree.
The fixture must be built with library evolution enabled; without it small
structs are exploded into argument registers and a missing self register
returns the right answer by coincidence. Include a negative test asserting the
naive call returns something wrong, so the harness proves it can tell.

P3, swiftmangle. Gate: golden symbols from a probe corpus, and every mangling
resolved against a real image with dlsym. Round-tripping through the demangler
is a syntax check only; it discards the nominal kind, so it passes on a symbol
that does not exist. Run it for every declaration in three frameworks, but do
not count it as the gate. This phase also
classifies each resolved symbol by entry kind; a declaration whose entry kind is
unknown is refused rather than assumed direct. See Dispatch.

P4, swiftinterface. Gate: parse every SDK interface without error and produce
verdict counts per framework. This number is the honest scope report for the
project, and Reachability governs how it must be broken down.

P5, swiftgen, one framework end to end. Gate: differential verification passes
for every generated binding in CryptoKit.

P6, breadth. Additional frameworks, chosen by their P4 verdict counts.

Callback work slots between P2 and P5; its phases are in Callbacks.

Two cross-cutting requirements do not get their own phase because they are
preconditions on several. The lowering gates belong to P2, since a trampoline
verified only for the widths already executed is a trampoline with an unmeasured
boundary. The compatibility gates belong to P5, since a generated package that
does not record its version matrix cannot be shipped to anyone.

## 10. Verification

Generated bindings are checked against Swift itself, because the failure mode
is a wrong answer rather than a crash.

For each bound declaration, emit two programs: a Go program calling the
binding, and a Swift program calling the same declaration with the same inputs.
Run both and compare. A binding is believed only on a match. This is the only
gate that would have caught the 4377042492 result; a test asserting no panic
passes it.

Supporting checks:

Run everything under a stress test that forces collection between calls, to
catch buffers that are not kept alive.

Assert the assembled trampoline sequence with a disassembler, and keep an
ordinary C call in the same test binary as a control.

Assert the error slot round-trip in three steps: non-throwing, throwing,
non-throwing again. Pre-fill the slot with a sentinel first, so a trampoline
that fails to zero the register fails immediately rather than passing by luck.

For stateful receivers, assert that state survives across calls — two
increments producing a cumulative result. This distinguishes a working self
from a coincidence.

Record the SDK version in generated files. A resilient framework may change
layout across OS versions, so bindings must be regenerable rather than assumed
stable.

## 11. Risks

    silent wrong answers        ships broken bindings   differential
                                                        verification (§10)
    just-in-time entitlement    blocks distribution     eliminated; build-time
                                                        assembly (§4.4)
    witness offset error        plausible garbage       P1 re-measures (§4.2)
    mangling divergence         bindings stop resolving golden corpus;
                                                        regenerate per SDK
    resilient layout drift      runtime corruption      never cache layout
    amd64 assumptions           wrong on Intel          refuse to emit until
                                                        measured (§4.6)
    stack arguments             argument silently lost  refuse; see ABI shapes
    cleanup racing a live call  use-after-free          pin; see Ownership
    pointer authentication      trampoline rejected     macOS user code is
                                                        plain arm64

## 12. Out of scope, and why

Inlinable and always-emit-into-client declarations: the body is emitted into
the client by the compiler, so no symbol exists in the library. Uncallable in
principle, not merely unimplemented.

Generics in the general case: callable in principle, since the ABI passes type
metadata and witness tables as trailing arguments and swiftruntime can produce
both, but a subsystem of its own. Exported specializations are a separate case
and are in scope; see Generics.

General generated SwiftUI bindings remain out of scope: result builders, opaque
result types, and generic view modifiers require mechanisms the generator does
not claim. The hand-written `swiftui` package in this repository is a separately
gated direct-call product and uses no compiled Swift shim on the call path.

Concurrency: requires a task context and an executor. See Concurrency.

Stack arguments: the word-exact spilled `Double` slice is measured and bound.
Other stack shapes remain refused. See ABI shapes and the current roadmap.

## 13. Provenance

Measurements were made on 2026-08-05 on macOS arm64, against a fixture library
built with library evolution enabled and against the system CryptoKit
framework.

The original scratch probes are not preserved. Equivalent probes were
subsequently committed to a sibling project as a fourteen-pattern suite, which
is the citable source for the measurements here and in the companions.

Two independent implementations of the register contract exist, one owning a
trampoline and one integrating with vendored assembly. They agree. A third
sibling provides the swiftruntime starting point.

Several projects now contain overlapping Swift ABI code. Decide which is the
source of truth before P1, rather than after.

The project has no third-party foreign-call dependency. It owns its loader and
its outbound trampoline, which removes a pinned-revision risk and adds two of
its own: the trampoline is now the only thing standing between generated code
and the register protocol, and there is no second implementation in the build to
disagree with it. The differential gates carry weight they previously shared.

Nothing supplies an inbound entry point. Everything in Callbacks depends on
building one, and no part of it is started. Treat that document's build order as
an estimate against unbuilt ground rather than against a working facility.

The SDK interface count and the toolchain version cited during drafting were
not recorded precisely enough to reproduce. P4 must record both.
