# swiftgo — standard library types

Status: draft. Companion to the main specification.
Target: macOS arm64 measured; amd64 unmeasured.

## 1. Why String is not a pointer

The specification says String and Array should be special-cased with explicit
conversions rather than exposed as opaque values. That understates the problem.

A Swift String is a two-word value with a discriminated representation. Small
strings are stored inline, large ones point at a reference-counted buffer, and
some are bridged Objective-C objects. There is no address you can hand Swift
that means "this UTF-8". Constructing one requires the standard library.

The measured evidence is adapter-backed only: a compiled C entry point accepted
a NUL-terminated byte string and constructed the String internally. That
establishes a safe target-specific boundary, not direct construction. The open
question is whether the stdlib's own initializer symbols can be called
directly. Nobody has tried, so this is unmeasured rather than
needs-swift-shim. See Reachability.

The same reasoning applies to Array, and variadics are a special case of Array.

## 2. The family

    type                    representation                       status
    String                  two words, discriminated between     small inline executed;
                            small, buffered and bridged forms    large heap extraction gap
    Array                   one word to a reference-counted      header and elements read;
                            buffer with a header                 construction executed
    variadic parameter      Swift builds an Array at the call    executed in B3e; the
                            site and hands the callee that one   callee's ABI is the
                            Array                                Array's, and the symbol
                                                                 marks the element with d
    Optional                extra inhabitants where available;   executed for scalar &
                            see ABI shapes                       class payload pointer
    integers and floats     trivial, direct                      executed
    Bool                    one byte                             executed

A variadic Swift parameter is not a C variadic call. Swift constructs an Array
and passes one word. Emitting a C-style variadic call for it produces a
plausible-looking call that reads garbage.

[PROVED, B3e] Because the callee takes that one Array, a variadic is called by
building the Array and passing it. Compiled with -O, `f(_ xs: Int...)` and
`f(_ xs: [Int])` share a single function body, each symbol branching to the
other. What differs is the mangling: the element type carries the tuple
element's variadic marker, so `Int...` is `Sid` where `[Int]` is `SaySiG`, and
the two symbols name different declarations. A variadic is therefore admitted
exactly when an Array of the same element is, and refused by naming the
element. See b3e-variadic-2026-08-15.md.

## 3. What a first release does

Refuse, by name, with a pointer to this document:

    unmeasured: String parameter
    unmeasured: Array parameter
    unmeasured: variadic of <element>, which Swift passes as an Array: <why>

An Array parameter now has a measured path — see question 2 in section 8 — so
its refusal is a policy choice rather than a gap: nothing generates the
allocate-fill-release sequence yet, and a binding that passed a half-built
Array would be worse than one that refuses.

A framework whose surface is mostly String-taking will report low coverage, and
that number is correct. Do not inflate it by binding String as an opaque
pointer and hoping; that is the exact failure this project exists to avoid.

## 4. What would move them to bindable

Two routes, in preference order.

Call the stdlib initializers directly. If a UTF-8 initializer is exported with
a stable mangled symbol, swiftgo can construct a String the way it constructs
anything else: resolve the symbol, supply arguments, take the result. This
route preserves the project's premise.

Accept the boundary. If those symbols turn out to be inlinable or otherwise
absent from the library, String construction is unreachable without compiling
Swift and the row becomes needs-swift-shim. That is a legitimate outcome, and
recording it honestly is worth more than a partial hack.

The second route has precedent, but the premise it was written on is wrong and
is corrected here. `@_alwaysEmitIntoClient` bodies are emitted into the client
and have no symbol ever; `@inlinable` bodies do not behave that way. A public
`@inlinable` declaration keeps its ordinary ABI entry point, and 720 of 951
such declarations in `Swift.swiftinterface` have an exported symbol, 716 of
which were confirmed to resolve by `dlsym` against the shipping
`libswiftCore.dylib`. See `inlinable-linkage-2026-08-07.md`. So "inlinable" is
not by itself a reason a stdlib initializer is unreachable — the reachable
question is whether *this* declaration's symbol resolves, which is a different
and smaller question.

## 5. Values coming back

Everything above is about constructing a value to pass in. Extracting one that
comes back is a separate problem with a separate failure mode, and it is the
half a first release is most likely to overlook, because a returned String looks
like something already in hand.

It is not. A returned String is two words the callee owned and transferred, and
four questions must be answered before any of it is copied into Go.

Who owns it. A returned value is owned by the caller under the owned convention;
a value read through a getter may be borrowed. See Lowering. Getting this wrong
leaks or double-frees, and neither shows up in the extracted text.

Where the bytes are. The two words are a discriminated representation, so there
is no address to read until the representation is decoded, and the small form
has no buffer at all. Reading word one as a pointer works for exactly one of the
three cases and produces garbage for the others.

Who allocated the buffer. Bytes reached through a Swift-owned buffer must be
copied into Go storage before the Swift value is released, and must not be
retained past it. A Go slice aliasing a Swift buffer is a use-after-free waiting
for the release.

What the encoding guarantees. A Swift String is well-formed Unicode; a Go string
is arbitrary bytes. Converting inward is total. Converting outward from
arbitrary Go bytes is not, and the generator must state its policy — reject
invalid input with an error rather than substituting replacement characters
silently, since a silent substitution changes the value the callee sees.

The same four questions apply to a returned Array, a returned Dictionary and any
Foundation type reached the same way. They are not answered here because none of
them is measured. Until they are, a declaration returning one of these types is
unmeasured and refused, on the same terms as a parameter taking one.

## 6. Bridging, and why it does not save us

Swift String bridges to the Objective-C string type, and a sibling project
already binds Objective-C. It is tempting to route strings through that.

Two problems. Bridging is neither free nor always eager, so a String may or may
not be backed by an Objective-C object at any moment. And it reintroduces a
dependency on the Objective-C runtime for a Swift-only path, which is the
coupling swiftgo exists to avoid.

Worth measuring as a fallback, not as the primary route. If used, it must be an
explicit documented conversion at the API boundary, never an implicit
representation choice.

## 7. Gates

T1, String construction. **Passes**, `swiftstring.TestFromUTF8Native`. It
builds Strings with `swiftstring.FromUTF8` and hands them to Swift's
`swiftstringxUTF8Count` and `swiftstringxChecksum`. The checksum is what makes
the gate worth passing: a count alone accepts a String whose bytes are wrong,
and the multi-byte inputs catch a binding that truncates at a rune boundary.

T2, small-string boundary. **Passes**, as part of T1: the input table runs the
fifteen-byte inline maximum, the sixteen-byte first heap-backed size, and a
hundred-thousand-byte string, so both representations are exercised.

T3, String ownership. **Passes**, `swiftstring.TestLargeStringBalance`. It
builds and releases half a million large Strings and asserts the resident set
grows by at most four megabytes. Making `String.Release` a no-op grows it by
about forty-seven, so the gate has teeth.

T4, Array construction. As T1, for an Array parameter and for a variadic
declaration.

T5, negative control. Assert the generator refuses a String parameter until T1
passes, naming it unmeasured. A generator that silently binds String as a
pointer has failed. T1 now passes, so the refusal is no longer forced by this
gate; whether the generator should start binding String is a separate decision,
and until it is taken the refusal stands and is not a lie.

T6, String extraction. **Passes**, `swiftstring.TestGoStringNative`. It reads a
heap-backed String and an NSString-backed one that Swift returned, releasing
each before comparing, so an extraction that aliased the storage rather than
copying out of it fails. The bridged case is the one that separates asking the
standard library from dereferencing the object word.

T7, extraction balance. **Passes**, `swiftstring.TestExtractionBalance`. It
returns and reads two hundred thousand Strings under the same footprint
assertion as T3. Dropping the release of the intermediate `utf8CString` buffer
grows the resident set by about thirty-nine megabytes.

T8, invalid input policy. **Passes**, `swiftstring.TestInvalidUTF8`.
`FromUTF8` validates in Go before it allocates anything, so ill-formed input
never reaches Swift. The standard library is asked through
`String._tryFromUTF8`, which returns nil rather than repairing, so the second
line of defence agrees with the first; `String._fromUTF8Repairing`, which does
substitute replacement characters, is deliberately not used.

## 8. Open questions

1. Which stdlib symbols construct a String from a UTF-8 buffer, and are they
   exported or inlinable?
   **Status**: *Verified Exported Symbols, Swift Convention*. `libswiftCore.dylib`
   exports no `swift_stringFromUTF8` C-ABI entry point; earlier revisions of this
   document named one that does not exist. What it exports is the stdlib's own
   static methods, under Swift's calling convention rather than C's:

       $sSS18_uncheckedFromUTF8ySSSRys5UInt8VGFZ      String._uncheckedFromUTF8(_:)
       $sSS18_fromUTF8RepairingySS6result_Sb11repairsMadetSRys5UInt8VGFZ
                                                     String._fromUTF8Repairing(_:)
       $sSS12_tryFromUTF8ySSSgSRys5UInt8VGFZ         String._tryFromUTF8(_:)

   Each takes an `UnsafeBufferPointer<UInt8>` — a pointer and a length in two
   registers — and returns the two-word String. The one C-ABI symbol in this
   area, `swift_stdlib_NSStringFromUTF8`, allocates an `NSString` for bridging
   and does not produce a native String.

   Their declared access differs, which decides how much weight a binding may
   put on them. In `stdlib/public/core/StringCreate.swift`, `_tryFromUTF8` is
   `public // SPI(Foundation)`; `_uncheckedFromUTF8` and `_fromUTF8Repairing`
   are `@usableFromInline internal`, so their symbols exist to serve inlining
   rather than to be called, and nothing promises they persist. All three
   resolve through `dlsym` on macOS arm64 today. Reaching them is a measured
   fact about one OS build, not an ABI guarantee; see Reachability, question 1.
2. The same for Array: is there a callable entry point, or does construction
   require the runtime's object allocator plus array metadata?
   **Status**: *Measured. There is a callable entry point.*

   Reading was measured first: `swiftarray` reads the buffer of an
   `Array<Int>` that Swift built — the 32-byte header (metadata pointer,
   refcount word, count, capacity shifted left one bit over the bridging flag)
   and the elements laid out after it — against a native fixture on macOS
   arm64.

   Construction goes through the standard library's array-literal intrinsic,
   `_allocateUninitializedArray<Element>` in `ArrayShared.swift`, mangled
   `$ss27_allocateUninitializedArrayySayxG_BptBwlF`. It takes the count in x0
   and the `Element` metadata in x1 and returns the Array at +1 in x0 with a
   pointer to uninitialized element storage in x1. `swiftarray.Allocator`
   calls it. Arrays it builds are handed back to Swift, which reads its own
   count and elements from them, including an Array of class references whose
   deinits are observed after the Array's destroy witness runs.

   The allocator-plus-metadata route was not needed and is not available as
   asked: the storage class metadata for an element type comes from
   `getContiguousArrayStorageType(for:)`, which `dlsym` does not resolve, as
   it does not resolve `Array._adoptStorage`, `_finalizeUninitializedArray`,
   or `_deallocateUninitializedArray`. Only the intrinsic itself is exported.

   Two things this does not settle. The element type must have metadata the
   caller can name — measured for `Int` and for a class — and the intrinsic is
   `@inlinable`, so its symbol exists for ABI stability rather than as a
   promise; see Reachability, question 1, and `inlinable-linkage-2026-08-07.md`,
   which measures the symbol present and unchanged in the MacOSX15.2, 15.4 and
   26.5 SDKs. T4's remaining half is passing such an Array to a variadic
   declaration.
3. Does the small-string representation differ across OS versions in a way that
   would break a binding generated on one and run on another?
   **Status**: *Measured & Proven in swiftstring*. The small-string representation
   — 16 bytes, count and discriminator in byte 15 — is stable ABI since Swift 5.0.
   The discriminator is not one value: `_StringObject.Nibbles.small(isASCII:)`
   returns `0xE0` for an all-ASCII payload and `0xA0` for one with any non-ASCII
   byte, with the count in the low nibble. A reader that tests for `0xE0` alone
   misses every non-ASCII small string; a writer that emits `0xE0` alone mislabels
   one. The bit that means small is the one the two forms share: bit 5 of byte 15,
   which is bit 61 of the object word. `_StringObject.isSmall` tests exactly that,
   as `discriminatedObjectRawBits & 0x2000_0000_0000_0000`. Bit 6 is `isASCII`,
   set in `0xE0` and clear in `0xA0`. Read the two bits separately rather than
   comparing the byte to either constant.
4. Is there a stable way to read a String's UTF-8 bytes back out, or does that
   also require stdlib entry points?
   **Status**: *Measured. Extraction goes through String.utf8CString.*
   `swiftstring` decodes the small form inline and asks the standard library
   for everything else. It previously read the object word as the address of
   the text, which is wrong in a way that returns an answer: the word is a
   tagged pointer to storage, the bytes sit at an offset inside it, and walking
   the object header yields a plausible count and sometimes valid UTF-8.

   The accessor is the getter for `String.utf8CString`,
   `$sSS11utf8CStrings15ContiguousArrayVys4Int8VGvg`. Disassembling a Swift
   caller of it on macOS arm64 shows the String travelling in x0 and x1 -- self
   is in the argument registers here, not in x20 -- and a
   `ContiguousArray<Int8>` coming back in x0 at +1, released by the caller with
   `swift_release`. The array holds the UTF-8 bytes followed by a NUL, and
   `swiftarray.ReadHeader` reads it, which is the same buffer layout that
   package already measured.

   The stdlib produces that array for a bridged String as readily as for a
   native one, so extraction is one path for both forms and no Objective-C
   dependency is introduced; see section 6. T6 and T7 pass. Unlike question 1's
   symbols, `utf8CString` is ordinary public API, though the symbol is still
   only the one the stdlib happens to emit for the getter.
5. For variadics, is the Array construction observable at the ABI, or does the
   compiler inline it into the caller?
   **Status**: *Swift ABI Spec / Unmeasured*. Swift variadic parameters inline
   Array construction into the caller, so there is no call-site symbol to
   reuse. A binding must therefore build the Array itself and pass the one
   word. Nothing in the tree does that yet; see question 2. Until T4 runs,
   variadics are refused as unmeasured.

Question 5 is the highest-value one. If variadic array construction is inlined
into the caller, no symbol exists to call and variadics become
needs-swift-shim by the same argument as inlinable declarations.

## 9. Provenance

A fixture built with library evolution enabled on macOS arm64, 2026-08-05,
exercised a NUL-terminated C-string adapter and a fixed-arity adapter that
constructed a Swift variadic array. These prove adapter contracts only; they do
not settle direct stdlib construction. See the main specification's provenance
section.
