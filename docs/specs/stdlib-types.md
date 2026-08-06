# swiftgo: Standard Library Types

Status: Draft. Companion to [`spec.md`](spec.md); expands §5.
Target: macOS arm64 (primary), amd64 (unmeasured).

---

## 1. Why `String` is not a pointer

`spec.md` §5 says `String` and `Array` "should be special-cased with explicit conversions rather than exposed as opaque values." That understates the problem.

A Swift `String` is a two-word value with a discriminated representation — small strings are stored inline, large ones point at a refcounted buffer, and some are bridged Objective-C objects. There is no address you can hand Swift that means "this UTF-8." Constructing one requires the standard library.

The measured evidence: a sibling project's probe reached `String` only through a Swift-compiled shim that took a NUL-terminated C string and built the `String` on the Swift side. Under swiftgo's §1 constraint that shim is unavailable, so the question is whether the stdlib's own initializer symbols can be called directly. **Nobody has tried.** This is `unmeasured`, not `needs-swift-shim` ([`reachability.md`](reachability.md) §3).

The same reasoning applies to `Array`, and variadics are a special case of `Array`.

---

## 2. The family

| Type | Representation | Status |
|---|---|---|
| `String` | Two words, discriminated (small / native buffer / bridged) | `unmeasured` |
| `Array<T>` | One word to a refcounted buffer with a header | `unmeasured` |
| Variadic parameter | Swift builds an `Array` at the call site | `unmeasured` |
| `Optional<T>` | Extra inhabitants where available ([`abi-shapes.md`](abi-shapes.md) §5) | executed for scalar payload |
| `Int`, `Double`, fixed-width integers | Trivial, direct | executed |
| `Bool` | One byte | executed |

> [!CAUTION]
> A variadic Swift parameter is **not** a C varargs call. Swift constructs an `Array` and passes one word. Emitting a C-style variadic call for it produces a plausible-looking call that reads garbage — `spec.md` §2.2 again.

---

## 3. What v1 does

Refuse, by name, with a pointer to this document.

```
unmeasured: String parameter (stdlib-types.md §1)
unmeasured: Array<Int64> parameter (stdlib-types.md §2)
unmeasured: variadic parameter (stdlib-types.md §2)
```

A framework whose surface is mostly `String`-taking will report low coverage in P4, and that number is correct. Do not inflate it by binding `String` as `unsafe.Pointer` and hoping — that is the exact failure this project exists to avoid.

---

## 4. What would move them to bindable

Two routes, in preference order.

**Route A — call the stdlib initializers directly.** If `String.init(cString:)` or an equivalent UTF-8 initializer is exported with a stable mangled symbol, swiftgo can construct a `String` the same way it constructs anything else: resolve the symbol, supply arguments, take the result. This is the route that preserves §1.

**Route B — accept the boundary.** If those symbols turn out to be `@inlinable` or otherwise absent from the dylib, then `String` construction is unreachable without compiling Swift, and the row becomes `needs-swift-shim`. That is a legitimate outcome, and recording it honestly is more valuable than a partial hack.

Route B has precedent: `@inlinable` bodies are emitted into the client and have no symbol *ever* (`spec.md` §12). Much of the Swift stdlib is `@inlinable` for performance, so this is a real possibility rather than a hypothetical.

---

## 5. Bridging, and why it does not save us

Swift `String` bridges to `NSString`, and `tmc/apple` already binds Objective-C. It is tempting to route strings through Foundation.

Two problems:

1. Bridging is not free and not always eager; a `String` may or may not be backed by an `NSString` at any moment.
2. It reintroduces a dependency on the Objective-C runtime for a Swift-only path, which is the coupling swiftgo exists to avoid.

Worth measuring as a fallback, but not as the primary route. If used, it must be an explicit, documented conversion at the API boundary — never an implicit representation choice.

---

## 6. Gates

**T1 — `String` construction (Route A).**
Gate: build a Swift `String` from a Go byte slice by calling stdlib symbols directly, pass it to a Swift function whose result depends on its contents, and differentially verify against the same call from Swift. Use a multi-byte UTF-8 fixture — the `h\xc3\xa9` case has character count 2 and byte count 3, which distinguishes a correct `String` from a byte count.

**T2 — Small-string boundary.**
Gate: T1 with a string short enough to be stored inline **and** one long enough to require a buffer. These are different representations; a binding that works for one may corrupt the other.

**T3 — `String` ownership.**
Gate: a large `String` constructed by Go and released, in a loop, with a flat memory footprint ([`ownership.md`](ownership.md) §6, O2).

**T4 — `Array` construction.**
Gate: same as T1, for an `Array<Int64>` parameter and for a variadic declaration.

**T5 — Negative control.**
Gate: assert the generator **refuses** a `String` parameter until T1 passes, naming `unmeasured`. A generator that silently binds `String` as a pointer has failed.

---

## 7. Open questions

1. Which stdlib symbols construct a `String` from a UTF-8 buffer, and are they exported or `@inlinable`?
2. Same for `Array<T>` — is there a callable entry point, or does construction require `swift_allocObject` plus array metadata?
3. Does the small-string representation differ across OS versions in a way that would break a binding generated on one and run on another?
4. Is there a stable way to read a `String`'s UTF-8 bytes back out, or does that also require stdlib entry points?
5. For variadics, is the `Array` construction observable at the ABI, or does the compiler inline it into the caller — which would make variadic declarations unreachable in principle?

Question 5 is the highest-value one: if variadic array construction is inlined into the caller, no symbol exists to call and variadics become `needs-swift-shim` by the same argument as `@inlinable`.

---

## 8. Provenance

The `String` and variadic shims are from `tmc/ffi`, `examples/swiftadvanced` — `advanced_characterCount` took `UnsafePointer<CChar>` and built the `String` in Swift; `advanced_variadicSum` was a fixed-arity C adapter that constructed the variadic array. `-enable-library-evolution`, darwin/arm64, 2026-08-05. See `spec.md` §13.
