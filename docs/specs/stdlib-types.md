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
    String                  two words, discriminated between     unmeasured
                            small, buffered and bridged forms
    Array                   one word to a reference-counted      unmeasured
                            buffer with a header
    variadic parameter      Swift builds an Array at the call    unmeasured
                            site
    Optional                extra inhabitants where available;   executed for a
                            see ABI shapes                       scalar payload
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

## 5. Bridging, and why it does not save us

Swift String bridges to the Objective-C string type, and a sibling project
already binds Objective-C. It is tempting to route strings through that.

Two problems. Bridging is neither free nor always eager, so a String may or may
not be backed by an Objective-C object at any moment. And it reintroduces a
dependency on the Objective-C runtime for a Swift-only path, which is the
coupling swiftgo exists to avoid.

Worth measuring as a fallback, not as the primary route. If used, it must be an
explicit documented conversion at the API boundary, never an implicit
representation choice.

## 6. Gates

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

## 7. Open questions

1. Which stdlib symbols construct a String from a UTF-8 buffer, and are they
   exported or inlinable?
2. The same for Array: is there a callable entry point, or does construction
   require the runtime's object allocator plus array metadata?
3. Does the small-string representation differ across OS versions in a way that
   would break a binding generated on one and run on another?
4. Is there a stable way to read a String's UTF-8 bytes back out, or does that
   also require stdlib entry points?
5. For variadics, is the Array construction observable at the ABI, or does the
   compiler inline it into the caller?

Question 5 is the highest-value one. If variadic array construction is inlined
into the caller, no symbol exists to call and variadics become
needs-swift-shim by the same argument as inlinable declarations.

## 8. Provenance

A fixture built with library evolution enabled on macOS arm64, 2026-08-05,
exercised a NUL-terminated C-string adapter and a fixed-arity adapter that
constructed a Swift variadic array. These prove adapter contracts only; they do
not settle direct stdlib construction. See the main specification's provenance
section.
