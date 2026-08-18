# swiftgo — reachability without a Swift shim

Status: draft. Companion to the main specification.
Target: macOS arm64 measured; amd64 unmeasured.

## 1. Why this comes first

The specification forbids compiling Swift into the user's build: no shim, no C
wrapper, no bridge library. That constraint is the project's reason to exist,
and it is also its sharpest limit.

DATED 2026-08-13. The suite this describes executed fourteen ABI patterns, some
only through a Swift-compiled adapter. The standing fixture is now 680
declarations with 265 accepted, so the counts below are a snapshot; the
classification rule they illustrate is what remains in force.

This document classifies every known pattern by whether it is reachable under
that constraint. It is the honest ceiling on the generator's coverage numbers,
and every other companion defers to it. (P4 is a retired milestone ID.)

An adapter-backed fixture is not proof that an adapter is required. A
class-creation adapter and a direct allocating-initializer call can both be
valid for the same type. Convenience and necessity must be distinguished per
pattern, by measurement.

## 2. Classification

    pattern                   adapter   reachable   basis
                              fixture   without one
    class create and release  yes       yes         allocating initializer
                                                    called directly with
                                                    metadata in x20; lifetime
                                                    through retain and release
    C-convention callback     adapter   yes         the adapter only converted
                                        only        a Swift API to C; a
                                                    natively C-convention
                                                    parameter needs none
    String construction       yes       unmeasured  a String is not a pointer;
                                                    stdlib initializers exist
                                                    but were never called
                                                    directly
    Array                     yes       yes         header and elements read,
                                                    and built through the
                                                    stdlib's array-literal
                                                    intrinsic; see question 2
    variadics                 yes       yes         B3e: the callee takes the
                                                    Array Swift builds at the
                                                    call site, so the Array
                                                    path calls it
    async                     yes       no, in v1   direct entry needs the task
                              blocking              context in x22 and an
                                                    executor
    actor isolation           yes       no, in v1   requires entering the
                              blocking              actor's executor
    unspecialized generic     yes       no          no symbol exists; see
                                                    Generics

Everything not listed here was executed without an adapter: throws, exported
generic specializations, inout, frozen enums, Optional, tuples, resilient
aggregates through the indirect-result register, protocol existentials, and
opaque results. See ABI shapes.

## 3. Verdict consequences

The bridgeability gate gains one distinction. A declaration that is unreachable
in principle under this constraint is different from one that is merely
unimplemented, and the generated source must say which.

The needs-swift-shim verdict means reachable only by compiling Swift. It is out
of scope by construction, not a backlog item.

The unmeasured verdict means plausibly reachable, with nobody having proven it.
It carries a pointer to the open question that would settle it.

Never emit needs-swift-shim where unmeasured is honest. The String and Array
rows above are unmeasured. For String the stdlib symbols are known to exist and
nobody has called them. For Array no entry point has been looked for.

## 4. Why this changes the coverage report

P4 produces verdict counts per framework, and that number is the project's
honest scope report. Without this document, needs-swift-shim declarations would
be counted as future work, inflating the apparent ceiling.

The report must break down as:

    bindable now     direct, stub
    bindable later   generic-specializable, unmeasured
    out of reach     needs-swift-shim, inlinable, async, actor-isolated

Inlinable and needs-swift-shim belong in the same bucket for different reasons:
the first has no symbol to call, the second has a symbol that cannot be called
without violating the project's premise.

## 5. Gates

R1, class lifetime without an adapter. Allocate a Swift class instance by
calling its allocating initializer directly with metadata in x20, invoke a
method on it, and release it. No compiled Swift. This has been demonstrated
elsewhere; port it to a fixture in this tree.

R2, String round-trip without an adapter. Construct a Swift String from Go
bytes by calling stdlib initializer symbols directly, pass it to a Swift
function, and read back a value that depends on its contents. Failure converts
the String row from unmeasured to needs-swift-shim, which is a legitimate
outcome and must be recorded as such.

R3, Array construction without an adapter. As R2, for a variadic or
Array-taking declaration. The Array-taking half has run and passed: see
question 2 below. `swiftarray.Allocator` builds an Array from Go and Swift
functions read their own count and elements out of it, so no shim is needed.
The variadic half has run and passed as well, in B3e: generated bindings hand
the Array they build to `variadicSum`, `b3exFoldVariadic`, `b3exFoldLabelled`,
`b3exMixVariadic` and `b3exEchoVariadic`, and the generated differential agrees
with Swift calling the same declarations with loose elements.

R3 is closed in both halves. A variadic of an element an Array buffer can hold
is bound; every other variadic is refused by naming its element, which is the
same refusal the Array of that element gets. See b3e-variadic-2026-08-15.md.

## 6. Open questions

1. Which stdlib symbols construct a String from a UTF-8 buffer, and are they
   stable public ABI or implementation detail?
   **Status**: *Verified Exported Symbols, Swift Convention*. They are exported,
   but as stdlib static methods under Swift's calling convention, not as C-ABI
   entry points: `String._uncheckedFromUTF8(_:)`, `String._fromUTF8Repairing(_:)`
   and `String._tryFromUTF8(_:)`. See Stdlib types, question 1, for the mangled
   names. The `swift_stringFromUTF8` symbol named by earlier revisions of this
   document does not exist in `libswiftCore.dylib`. All three carry a leading
   underscore in the source.

   Implementation detail, and not equally so. In `stdlib/public/core/
   StringCreate.swift`, `_tryFromUTF8` is declared `public // SPI(Foundation)`
   — exported for Foundation's use, not promised to callers outside the
   stdlib. The other two are weaker still: `_uncheckedFromUTF8` and
   `_fromUTF8Repairing` are `@usableFromInline internal`. They are not public
   at any level. A symbol exists only because `@usableFromInline` requires one
   for inlining across module boundaries, and `internal` carries no ABI promise
   at all — the declaration can be renamed or removed in any release without
   it counting as a break.

   All three resolve at run time, measured by `dlsym` against the live process
   on macOS arm64. That is the only sense in which they are "exported": the
   symbol is findable, not that anything guarantees it stays. Do not read the
   successful lookup as stability. The `swift_stringFromUTF8` name resolves to
   nothing, and the one C-ABI symbol nearby,
   `swift_stdlib_NSStringFromUTF8`, allocates an NSString rather than a native
   String.

   `swiftstring` calls `_tryFromUTF8` and reads Strings back through the getter
   for `String.utf8CString`. Both are measured by disassembling Swift callers
   and then by calling them: see Stdlib types, questions 1 and 4, and gates T1,
   T2, T3, T6, T7 and T8. Because the entry point is SPI rather than public
   ABI, a future OS that drops the symbol turns the large-string path back into
   a reported error at load time, not into a silent wrong answer.
2. Can a Swift Array be constructed through the runtime's object allocator plus
   array metadata, or does it require a stdlib entry point?
   **Status**: *Measured. Construction goes through a stdlib entry point, and
   that entry point is reachable.*

   Reading was measured first: `swiftarray` reads an `Array<Int>` that Swift
   built — the 32-byte buffer header (metadata pointer, refcount word, count,
   capacity shifted left one bit over the bridging flag) and the elements that
   follow it — against a native `makeIntArray` fixture on macOS arm64.

   Construction is now measured too. `swiftarray.Allocator` calls

       $ss27_allocateUninitializedArrayySayxG_BptBwlF

   which is `_allocateUninitializedArray<Element>(_: Builtin.Word) ->
   (Array<Element>, Builtin.RawPointer)` in
   `stdlib/public/core/ArrayShared.swift`. The count goes in x0 and the
   `Element` metadata in x1, and the two-word tuple comes back in x0 and x1:
   the Array value at +1 and a pointer to uninitialized element storage, which
   is the buffer pointer plus the 32-byte header.

   The evidence that it is reachable, not merely declared:

   - `dlsym` on `/usr/lib/swift/libswiftCore.dylib` resolves it. The
     declaration is `@inlinable @inline(__always)`, so a Swift caller inlines
     it and emits no call, but libswiftCore still exports the out-of-line body
     for ABI stability. A `-Onone` Swift file containing an array literal
     links against exactly this undefined symbol, confirmed with `nm -u`.
   - Arrays built this way are handed back to Swift, which reads its own
     `count` and elements from them: `swiftarrayxSumInts`,
     `swiftarrayxCountAndFirst` and `swiftarrayxSumTrackerIDs` in the fixture.
     A wrong header or a wrong element stride shows up as a wrong sum, not as
     Go agreeing with itself.
   - Ownership is measured, not assumed. Elements of an
     `Array<SwiftarrayxTracker>` are stored at +1 and the Array is released
     through `Array<Element>`'s own destroy witness; the class's live count
     returns to its starting value, so the destroy releases each element and
     not only the buffer.

   The alternative the question asks about — `swift_allocObject` plus array
   metadata by hand — was not taken and is not needed. It would require
   deriving the `_ContiguousArrayStorage<Element>` metadata for the element
   type, which is what `getContiguousArrayStorageType(for:)` does inside the
   intrinsic and which is *not* separately exported: `dlsym` finds neither it
   nor `Array._adoptStorage`, `_finalizeUninitializedArray`, or
   `_deallocateUninitializedArray`. `swift_allocObject` itself does resolve,
   but reaching it without the storage metadata buys nothing.

   The reachability caveat of question 1 applies unchanged: a resolvable
   symbol is a fact about one OS build, not a stability guarantee.
3. Does calling an allocating initializer directly require any retain the
   adapter was performing implicitly?
   **Status**: *Measured & Proven*. Swift allocating initializers (`__allocating_init`) return a fresh instance with a reference count of +1 initialized. No extra retain is needed.
4. Is there an executor entry point callable from a non-Swift thread that would
   move async from "no" to "unmeasured"?
   **Status**: *Deferred / Unmeasured*. `swift_task_enqueue` and `swift_job_run` allow submitting jobs to Swift executors from foreign threads, but driving native Swift async/await continuation resumption without a compiled Swift shim is deferred.

## 7. Provenance

Pattern classification derives from a fourteen-probe suite run against a
resilient fixture built with library evolution enabled, and from an independent
implementation that called an allocating initializer directly. Both measured
2026-08-05 on macOS arm64. See the main specification's provenance section.
