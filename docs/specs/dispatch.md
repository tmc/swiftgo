# swiftgo — dispatch and entry points

Status: draft. Companion to the main specification.
SUPERSEDED 2026-08-18: the dispatch subsystem below WAS built; see §2.
Target: macOS arm64 measured; amd64 unmeasured.

## 1. Why a symbol is not a function

Every other document assumes that once a symbol resolves, the remaining question
is what to put in the registers. That assumption is wrong often enough to be
dangerous.

A Swift declaration may be reachable through several distinct entry points, each
with a different calling convention, emitted under different names derived from
the same declaration. Resolving one and calling it with another's convention is
the specification's central hazard in a form the shape catalogue cannot see: the
argument types are right, the register assignment is right for the function the
generator thought it had, and the answer is wrong.

The symbol probe reports that a name resolved. It does not report which kind of
entry point resolved. Nothing in the pipeline currently asks.

## 2. The kinds of entry point

    kind                  extra convention burden              status
    direct symbol         none beyond the declaration's own    executed
                          shape
    dispatch thunk        stable indirection for a resilient   unmeasured
                          declaration; may take metadata
    protocol witness      called through a witness table with  unmeasured
    thunk                 the conforming type's metadata
    class method entry    reached through the class metadata   unmeasured
                          rather than by name
    get and set accessor  none beyond the declaration's own    executed
                          shape; a direct symbol like any
                          other
    coroutine accessor    _read and _modify yield through a    unmeasured
                          coroutine frame; a second entry
                          point continues it
    addressor             unsafeAddress and                    unmeasured
                          unsafeMutableAddress return a
                          pointer to the storage; lu and au

Only the first is established. Every executed measurement to date resolved a
declaration that had a direct symbol and called it directly. SUPERSEDED
2026-08-18: the subsystem below WAS built. D1 landed witness, thunk and
static-metatype dispatch; D2a landed the Objective-C selector route.

## 3. Direct symbols

A non-resilient, non-overridable, non-protocol declaration has a direct symbol
whose convention is exactly the shape catalogue's. This is the case the project
already handles; it was once the only case emitted, until D1 and D2a widened it.

The set is smaller than it looks. A method on a resilient class, a protocol
requirement, and a computed property are all outside it, and together those are
most of a modern framework's surface.

## 4. Dispatch thunks

A resilient module exports a thunk so callers survive the callee's layout
changing. Two consequences.

The thunk's convention may differ from the underlying function's. A thunk may
take arguments indirectly where the direct entry takes them in registers,
because indirection is what makes it resilience-proof. A generator that reads
the declaration's shape and calls the thunk with it is assuming the two agree.
That assumption must be measured, not reasoned about.

Both symbols may be present. When a library exports the direct entry and the
thunk, a probe that takes the first match takes whichever the enumeration
happens to yield. That is a coin flip between two conventions.

Until measured, a declaration whose only resolving symbol is a thunk is
dispatch-unmeasured and is not bound.

## 5. Protocol witness thunks

A protocol requirement is not called by name. The caller obtains the conforming
type's witness table, indexes it, and calls the entry there, with the conforming
type's metadata supplied alongside the receiver.

This is why the shape catalogue's existential result does not generalize. The
executed existential probe supplied a metadata pointer and a witness table for
one known conformance. Doing that in general means locating a conformance
record, which is a runtime-metadata problem of the same class as generic
instantiation. See Generics.

A protocol requirement is generic-runtime, not merely an unmeasured shape.

## 6. Class methods and overriding

An overridable method is dispatched through the class metadata, and its position
in that table is not stable across library versions unless the class is
non-resilient and final in the relevant sense. Reading a fixed offset out of a
metadata record and calling it is a binding that works until an OS update.

The safe subset is methods that are final or otherwise statically dispatched,
which do have direct symbols. A generator should determine this from the
declaration rather than from whether a symbol happened to resolve.

## 7. Accessors

A stored property in a resilient module is reached through a getter and setter,
not through an offset. A field offset baked into generated code is exactly the
kind of value that stays correct through testing and changes with the SDK.

Accessors also carry conventions the shape catalogue has not catalogued: a
setter's ownership of its argument, a modify accessor's coroutine shape, and the
read accessor's yield. The coroutine-shaped accessors are a different calling
convention entirely and should be refused by name, not approximated with a
getter.

The table in section 2 used to carry one `accessor` row covering get, set,
subscripts and metatype accessors together, marked unmeasured, and section 9
listed no verdict answering to it. The row was the error, not the omission. A
fixture built with library evolution exports `$s1F2PtV1xSivg` and `...vs` as
ordinary global symbols with the shape catalogue's own convention, while
`...vM` is the modify accessor and drags a separate `...vM.resume.0` behind it:
one row, one status and one verdict cannot describe both halves. The row is now
split to match, and `accessor-coroutine` in section 9 answers to the second half
only.

The parser now reads accessor lines, and this is where the argument for leaving
`accessor-coroutine` unassigned collapsed. It rested on a `.swiftinterface`
never printing one: a `_read` or a `_modify`, on the belief behind it, was a
shape the parser could not produce, so a constant for it would have been a
refusal that never fires. That belief is false. Compiling a fixture with
`-emit-module-interface -enable-library-evolution` prints the accessors one per
line inside the property's braces, `_read` and `_modify` verbatim among them,
and `unsafeAddress` and `unsafeMutableAddress` too. The parser reads those
lines, and a property whose accessors are coroutines now receives the verdict
that names them.

An addressor gets its own verdict rather than joining the coroutine refusal,
because the unblock paths differ, which is the rule section 9 already states.
`unsafeAddress` and `unsafeMutableAddress` compile to ordinary exported globals
— measured as `$s5AddrP1AV4addrSivlu` and `...vau`, demangling to
`A.addr.unsafeAddressor` and `A.addr.unsafeMutableAddressor` — that return a
pointer to the storage and are called like any other function. What they need is
a mangler for the `lu` and `au` suffixes. A coroutine needs a frame lifecycle
that open question 4 records as not even callable as described.

A property with only `get` and `set` gets no verdict of its own. It is refused
as `unmeasured`, and the reason is not that the interface hides whether it is
stored: a bare `public var x: Swift.Int` is stored and `{ get }` is not, and
under library evolution both export the same getter, setter and `modify` set
anyway, so there is no offset a caller may use either way. The reason is that
nothing here mangles an accessor symbol or calls one. When that changes, the
fork to make is the one section 2 measures — `final`-or-struct against
non-`final` class — not the stored-against-computed one.

A static or metatype accessor takes the type metadata in the self register,
which is the same displacement the specification already describes; that part
is likely the easy half.

## 8. Telling them apart

The declaration's mangled name encodes which entry point it is. The demangler
already in the pipeline can report this, and the discovery phase must record it
rather than discarding it.

The specific suffix spellings are deliberately not written down here. They are
recoverable by demangling a probe's undefined symbols, they vary with the
toolchain, and a table of them copied into a specification is exactly the sort
of thing that stays in a document after it stops being true. The requirement is
that the classifier reads the demangler's output, not that it matches strings a
specification asserted.

That rule has now paid for itself twice. Question 1 below asserted `Td` for a
dispatch thunk; the measured suffix is `Tj`, with `Tq` for the method
descriptor. An outside source asserted `fr` and `fM` for the read and modify
accessors; the measured symbols are `$s3Acc1SV4compSivr` and `...SivM`, where
the accessor character trails the `v` entity code, so the suffixes are `vr` and
`vM`. A classifier filtering on `fr` would have matched nothing and reported an
absence rather than an error. Neither wrong spelling reached the code, because
no code matches suffix strings; both reached a specification.

Three further entry kinds have since been demangled off a compiled fixture,
recorded here under the same rule — as evidence for a refusal, not as a table
for anything to match:

    fd, fD    the destroying and deallocating deinitializers, as
              $s1F3BoxCfd and $s1F3BoxCfD. Both were global. A class
              inheriting from NSObject exported only fD, so a probe taking
              whichever name it finds first picks between destroying the
              stored properties and also freeing the object.
    To        the Objective-C entry point of an @objc member, as
              $s1F3BoxC8objcPingyS2iFTo. Emitted local — lowercase t in nm —
              with and without library evolution, so dlsym cannot find it. Its
              convention is C's, with self in x0 and the selector in x1, not
              Swift's self in x20.
    TK, Tk    the key path getter and setter, as $s1F4OBoxC1vSivpACTK. Spelled
              after the property descriptor rather than after the accessor,
              which is the same trap `vr` and `vM` set. Local in every fixture
              built.

All three are refused in `swiftinterface`, by reading the declaration rather
than by matching any of these strings.

What must be recorded per resolved symbol:

    the entry kind, from demangling
    whether a direct entry also exists for the same declaration
    whether the declaration is overridable
    whether the enclosing module is resilient

A declaration with more than one resolving symbol is ambiguous-entry and is
refused until the classifier can say which one it means. Picking the first is
not acceptable.

## 9. Verdicts

    direct                 direct symbol; bind by the shape catalogue
    dispatch-unmeasured    only a thunk resolves; convention unmeasured
    witness-dispatch       protocol requirement; needs a conformance lookup
    class-dispatch         overridable method; needs class metadata
    accessor-coroutine     _read or _modify accessor; a yield-once
                           convention over a runtime-allocated frame
    accessor-addressor     unsafeAddress or unsafeMutableAddress accessor;
                           an ordinary symbol nothing mangles
    ambiguous-entry        several entry points resolve; classifier cannot
                           choose

These are separate verdicts because they have separate unblock paths, and a
coverage report that folds them into one number hides which subsystem a given
framework actually needs.

## 10. Gates

D1, classification. For a fixture library with a resilient class, a protocol
conformance and a computed property, assert the classifier assigns the correct
entry kind to every exported symbol, and that the counts match what demangling
reports independently.

D2, thunk convention. Call a declaration through its direct entry and through
its dispatch thunk with the same inputs and compare. If the results differ, the
conventions differ and the thunk shape must be catalogued before either is
bound.

D3, ambiguity. Assert the generator refuses a declaration exporting both a
direct entry and a thunk, rather than binding one of them.

D4, accessor. A stored property in a resilient module read through its getter,
differentially verified, with a negative control asserting that a binding
generated against one SDK and run against a changed layout fails loudly rather
than reading the wrong field.

D5, negative control for offsets. Assert no generated code contains a literal
field offset for a resilient type.

## 11. Open questions

1. Does a dispatch thunk's convention ever differ from the direct entry's, and
   if so in which shapes?
   **Status**: *Symbols measured, convention unmeasured*. A library-evolution
   fixture emits `Tj` for the dispatch thunk and `Tq` for the method
   descriptor, for both a class method and a protocol requirement, confirmed by
   `swift-demangle`. That a thunk resolves says nothing about its convention,
   which remains unmeasured in `swiftcall`; the suffix is a discovery hint, not
   a licence to call.
2. When both entries are exported, is there a rule for which a Swift caller
   uses, and does it depend on whether the caller is in the same module?
   **Status**: *Swift Compiler & Linker Policy*. Intra-module calls use direct symbols; cross-module calls to resilient methods route via vtables or dispatch thunks.
3. Can a conformance record be located at run time without compiling Swift, or
   is protocol dispatch needs-swift-shim by the same argument as generics?
   **Status**: *Answered by measurement, 2026-08-07.* A conformance is located
   at run time with `swift_conformsToProtocol2` and its witnesses are called
   from Go, with arguments, mutating and throwing; see
   `conformance-lookup-2026-08-07.md`. The requirement index is computed from
   two dlsym-able symbols — `(reqTq - protoTL) / 8`, with no
   `WitnessTableFirstRequirementOffset` bias when working from `TL` — and
   `witness-index-2026-08-07.md` carries the arithmetic and the trap.

   The old text's instruction to establish a slot by measuring a compiled
   fixture rather than deriving it is now **wrong in both directions**, and is
   corrected here. The index must not be a literal in generated code, because
   requirement order is a source-order property of the protocol that moves when
   its owner edits it with no symbol change to notice — a measured constant is
   as brittle as a derived one. It must be computed at run time, every time.

   `swift_getWitnessTable` and `swift_getWitnessTableRelative` resolve but have
   still never been called. Relative witness tables remain unmeasured against a
   real conformance.
4. What is the calling convention of a read or modify accessor, and is a
   coroutine-shaped call reachable from Go at all?
   **Status**: *Refused; the frame API is not even whole*. The accessors are
   discoverable by the `vr` and `vM` suffixes above and are refused on sight.
   The convention stays unmeasured, and one reason not to measure it is
   concrete: `swift_coroFrameAlloc` resolves but `swift_coroFrameDealloc` and
   `__swift_coroFrameAllocStub` do not, so the frame lifecycle an outside
   description ascribed to this path is not callable as described. Standard
   `get` and `set` accessors are a separate shape and unaffected.
5. Is a final method on a resilient class always directly callable, or does
   resilience of the enclosing module change its entry point regardless?
   **Status**: *Measured & Proven*. Final methods on resilient classes emit direct entry symbols in the dylib export table and are directly callable.

Question 3 decides how much of a protocol-heavy framework is reachable at all,
and it should be answered before any effort is spent on witness dispatch.

## 12. Provenance

Every executed measurement referenced elsewhere in this specification set
resolved a direct symbol on a fixture built with library evolution enabled, on
macOS arm64, 2026-08-05. No thunk, witness, class-metadata or accessor entry has
been called. This document records a gap that the measurements did not touch.
See the main specification's provenance section.
