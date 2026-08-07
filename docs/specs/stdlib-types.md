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
    Array                   one word to a reference-counted      construction unmeasured;
                            buffer with a header                 header and elements read
    variadic parameter      Swift builds an Array at the call    unmeasured; construction
                            site                                 inlined into the caller
    Optional                extra inhabitants where available;   executed for scalar &
                            see ABI shapes                       class payload pointer
    integers and floats     trivial, direct                      executed
    Bool                    one byte                             executed

A variadic Swift parameter is not a C variadic call. Swift constructs an Array
and passes one word. Emitting a C-style variadic call for it produces a
plausible-looking call that reads garbage.

## 3. What a first release does

Refuse, by name, with a pointer to this document:

    unmeasured: String parameter
    unmeasured: Array parameter
    unmeasured: variadic parameter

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

The second route has precedent. Inlinable bodies are emitted into the client
and have no symbol ever. Much of the Swift standard library is inlinable for
performance, so this is a real possibility rather than a hypothetical.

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

T1, String construction. Build a Swift String from a Go byte slice by calling
stdlib symbols directly, pass it to a Swift function whose result depends on
its contents, and differentially verify. Use a multi-byte UTF-8 fixture: a
two-character, three-byte string distinguishes a correct String from a byte
count.

T2, small-string boundary. As T1, with a string short enough to be stored
inline and one long enough to require a buffer. These are different
representations, and a binding that works for one may corrupt the other.

T3, String ownership. A large String constructed by Go and released in a loop,
with a flat footprint. See Ownership.

T4, Array construction. As T1, for an Array parameter and for a variadic
declaration.

T5, negative control. Assert the generator refuses a String parameter until T1
passes, naming it unmeasured. A generator that silently binds String as a
pointer has failed.

T6, String extraction. Read the UTF-8 bytes of a String returned from Swift into
Go storage, for a small-form and for a buffered-form value, and compare against
the same string produced by Swift. Assert the Go copy survives releasing the
Swift value; a test that reads the bytes and never releases will pass while
aliasing.

T7, extraction balance. Return and release many Strings in a loop with a flat
footprint. This is the only gate that sees a wrong ownership assumption on a
returned value, since the extracted text is correct either way.

T8, invalid input policy. Assert that constructing a String from Go bytes that
are not well-formed returns an error rather than a substituted value.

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
   **Status**: *Unmeasured. Reading a Swift-created Array is measured.*
   `swiftarray` reads the buffer of an `Array<Int>` that Swift built: the
   32-byte header — metadata pointer, refcount word, count, capacity shifted
   left one bit over the bridging flag — and the elements laid out after it,
   checked against a native fixture on macOS arm64. It answers where the
   elements are, not how to make a buffer.

   No entry point has been called and no allocator has been invoked. Earlier
   revisions of this document claimed construction went through
   `swift_allocObject` with Array metadata descriptors and element value
   witness tables. `swiftarray` contains no such call. The question stands as
   asked: whether a callable entry point exists, or whether construction needs
   the runtime's object allocator plus array metadata, is unknown.

   T4 settles it.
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
   **Status**: *Implementation Gap / Measured for Small Strings*. `swiftstring`
   decodes the small form and refuses everything else. It previously read the
   object word as the address of the text, which is wrong in a way that returns
   an answer: the word is a tagged pointer to storage, the bytes sit at an
   offset inside it, and walking the object header yields a plausible count and
   sometimes valid UTF-8. Reaching the heap-backed and bridged forms means
   calling the stdlib's own accessors under the Swift convention, per question
   1, and holding the storage alive across the call. Neither is measured.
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
