# What can a Go binding do with a thrown Swift error?

Measurement report. macOS 26.6 (25G72), arm64, Apple Swift 6.3.2
(swiftlang-6.3.2.1.108). Swift checkout `swiftlang/swift @ 0b01a01b`. Repo
`swiftgo` @ b5aa531.

Every claim is tagged **[PROVED]** (I ran it and observed the result),
**[READ]** (read in the Swift sources, cited file:line), or **[INFERRED]**
(reasoning from a stated premise).

Files changed by this report: this document, `internal/fixture/fixture.swift`
(two new throwing fixtures), `swiftruntime/error_value_darwin_test.go` (new).
Nothing under `swiftinterface/`, `docs/specs/spec.md` or `docs/specs/dispatch.md`
was touched.

---

## VERDICT (short)

**The error existential is fully openable from Go with no compiled-Swift shim.
`swift_getErrorValue` resolves by dlsym, is plain C convention, and yields the
value pointer, the type metadata and the `Error` witness table for a thrown box.
[PROVED]** The type metadata alone gives a qualified type name via
`swift_getTypeName` **[PROVED]**, and `_swift_stdlib_bridgeErrorToNSError` plus
two `objc_msgSend` calls give a real human-readable message — reaching a
`LocalizedError` conformance when the thrown type has one **[PROVED]** — with **no
witness table requirement index anywhere in the path.**

So the reason `swiftinterface` refuses `throws` is *not* that a thrown error is
opaque. It is not. The remaining cost is the release contract (§6), which is real
but ordinary.

---

## 1. Does `swift_getErrorValue` resolve, and what is its signature?

Declared at `swift/include/swift/Runtime/Error.h:62-65` **[READ]**:

```c
SWIFT_RUNTIME_STDLIB_API
void swift_getErrorValue(const SwiftError *errorObject,
                         void **scratch,
                         ErrorValueResult *out);
```

It carries `SWIFT_RUNTIME_STDLIB_API` but **not** `SWIFT_CC(swift)` — unlike its
neighbours `swift_allocError` (`Error.h:36-39`) and `swift_willThrow`
(`Error.h:75-78`), which do. So it is plain C convention: three pointers in
`x0`/`x1`/`x2`, no `self` in `x20`, no error in `x21`. **[READ + INFERRED from the
absent annotation]**

It resolves. `dlopen("/usr/lib/swift/libswiftCore.dylib")` + `dlsym` returns a
non-zero address for `swift_getErrorValue`, `swift_errorRetain`,
`swift_errorRelease`, `swift_allocError`, `swift_getTypeName` and
`_swift_stdlib_bridgeErrorToNSError`. `swift_getErrorType` does **not** exist —
there is no such entry point. **[PROVED]**

## 2. What does it yield?

`ErrorValueResult` is three words, `swift/include/swift/Runtime/Error.h:56-60`
**[READ]**:

```c
struct ErrorValueResult {
  const OpaqueValue *value;
  const Metadata *type;
  const WitnessTable *errorConformance;
};
```

All three, not a subset. The implementation used on macOS is the ObjC-interop one,
`stdlib/public/runtime/ErrorObject.mm:409-427` **[READ]**, and it has two branches:

- **Native Swift error.** `out->value = errorObject->getValue()` — the payload is
  tail-allocated after the box header and rounded up to the value's alignment
  (`stdlib/public/runtime/ErrorObject.h:112-123`) **[READ]**;
  `out->type` and `out->errorConformance` come from the box's own fields
  (`ErrorObject.h:69-80`).
- **Bridged `NSError`.** `errorObject->isPureNSError()` is true, the box *is* the
  value, so the runtime writes the box pointer into the caller's scratch word and
  returns `out->value = scratch` — a pointer to the caller's own word.
  `out->errorConformance` is the stdlib's `NSError: Error` conformance.

Both branches measured. `swifterrorxNative(7)` throws a native struct: `value`,
`type` and `errorConformance` all non-nil, `value > box`, and `*(*int)(value) == 7`
— the thrown payload read back through the returned pointer.
`swift_getTypeName(type, qualified: true)` on it returns
`"swiftfixture.SwifterrorxNativeError"`, and with `qualified: false`,
`"SwifterrorxNativeError"`. **[PROVED —
`TestErrorValueNativeStruct`]**

`Counter.bump(fail: true)` throws an `NSError`: after the call, `scratch == box`
and `out.value == &scratch` exactly as the pure-NSError branch says, with both
`type` and `errorConformance` non-nil and the type name mentioning `NSError`.
**[PROVED — `TestErrorValuePureNSError`]**

**Consequence for a caller:** the scratch word must outlive every read of
`out.value`. In the bridged case `out.value` points *into the caller's own frame*,
so a helper that takes the scratch word as a local and returns the struct hands
back a dangling pointer. The probe keeps scratch in the test frame for that case
deliberately. **[PROVED by construction — the pointer identity assertion above]**

## 3. Is the yielded value owned by the caller?

No. `swift_getErrorValue` performs no retain and no copy — read the body at
`ErrorObject.mm:409-427`; it is three field loads **[READ]**. The value is
borrowed from the box and is valid only while the box is alive. The ownership that
matters is on the *box*, which arrives in `x21` at +1: `swift_errorRetain` /
`swift_errorRelease` (`Error.h:96-103`) **[READ]**.

That the +1 is real, and that over-releasing is fatal rather than benign, was
measured as a mutation (§7, M3): dropping one balancing retain crashes the process
in `objc`/CF teardown. **[PROVED]**

## 4. Calling it from Go

Done. `swiftcall.Call(swift_getErrorValue, self=0, {box, &scratch, &out}, 3)`,
with `scratch` and `out` pinned (swiftcall pins only the argument block; Go memory
an *argument addresses* is the caller's job). The Swift side is only the callee —
the throwing fixture — never a shim. **[PROVED —
`swiftruntime/error_value_darwin_test.go`]**

New fixtures in `internal/fixture/fixture.swift`:

| Symbol | Thrown type |
| --- | --- |
| `$s12swiftfixture17swifterrorxNativeyS2iKF` | `SwifterrorxNativeError: Error, CustomStringConvertible` |
| `$s12swiftfixture20swifterrorxLocalizedyS2iKF` | `SwifterrorxLocalizedError: Error, LocalizedError` |

## 5. A human-readable description, without a witness index

Yes, and by two independent routes, neither of which needs a witness table
requirement index.

**Route A — type name only.** `swift_getTypeName(out.type, qualified)` is
`SWIFT_CC(swift)` returning a `TypeNamePair{const char *data; uintptr_t length}`
in `x0`/`x1` (`include/swift/Runtime/HeapObject.h:1147-1158`) **[READ]**. The
string is owned by a process-lifetime cache in the runtime
(`stdlib/public/runtime/Casting.cpp:131-154`, `TypeNameCache` guarded by
`TypeNameCacheLock`) **[READ]**, so the caller must copy it and must not free it.
Measured above. **[PROVED]**

**Route B — the NSError bridge, which reaches the conformance.**
`_swift_stdlib_bridgeErrorToNSError(SwiftError *)` (`ErrorObject.h:168-172`,
implementation `ErrorObject.mm:482-544`) **[READ]** returns
`id ns = reinterpret_cast<id>(errorObject)` — *the same pointer*. The box already
has an `NSError`-layout-compatible header (`ErrorObject.h:47-58`), and the bridge
lazily fills in `domain`, `code` and `userInfo` by calling
`getErrorDomainNSString` / `getErrorCode` / `getErrorUserInfoNSDictionary`, which
dispatch through `errorObject->getErrorConformance()` (`ErrorObject.mm:506-512`).
That dispatch is inside libswiftCore — **the binding never computes an index.**

After bridging, `objc_msgSend(ns, "localizedDescription")` and
`objc_msgSend(str, "UTF8String")` give a C string. Measured:

| Thrown type | `-localizedDescription` |
| --- | --- |
| `SwifterrorxLocalizedError(code: 9)` | `swifterrorx failed with code 9` |
| `SwifterrorxNativeError(code: 4)` | default rendering, contains `SwifterrorxNativeError` |

**[PROVED — `TestErrorDescriptionViaNSErrorBridge`]** The first row is the
important one: the `LocalizedError.errorDescription` the Swift author wrote came
back verbatim through a path made entirely of dlsym'd OS entry points.

**Scope note, stated plainly.** "Without calling into compiled Swift" is true of
*this repo's build* — no `swiftc` output of ours is on the call path, and no Swift
shim is linked. It is not true in the absolute: the bridge runs stdlib Swift inside
libswiftCore, and the witness dispatch lands in the *callee's* own Swift code. That
is the same posture as every other binding here (the callee is Swift; that is the
point). It does mean the description path costs a Foundation/ObjC dependency —
`_swift_stdlib_bridgeErrorToNSError` is meaningless without ObjC interop
(`ErrorObject.h:166` gates the whole declaration on `SWIFT_OBJC_INTEROP`) **[READ]**,
so this route is Darwin-only.

`CustomStringConvertible` specifically was **not** reached. The bridge goes through
`Error`'s domain/code/userInfo, not through `description`; the plain-error row
above shows the type name, not the fixture's `description` string. Reaching
`description` would need the `CustomStringConvertible` witness table (obtainable
from `swift_conformsToProtocol`) *and* a requirement index into it — the thing the
brief correctly says must be measured, not computed. I did not go there, because
Route B already produces a usable message. **[not proved — deliberately not
attempted]**

## 6. The release contract

Established:

- The box arrives in `x21` at **+1, owned by the Go caller**. Exactly one
  `swift_errorRelease` must run for it, on **every** path — including the path
  where Go's caller drops the error without ever inspecting it. A Go binding that
  returns `error` therefore cannot rely on the user to release; the release has to
  be attached to the wrapper (finalizer, or better, an explicit `Close`/scoped
  form, since `swiftruntime` already learned that a dropped `ManagedValue` panics
  at the next GC).
- `swift_getErrorValue` adds no ownership (§3). `out.value`, `out.type`,
  `out.errorConformance` are all borrowed from the box and are dead the instant the
  box's last reference goes. **[READ]**
- `_swift_stdlib_bridgeErrorToNSError` **consumes a +1** and returns the same
  pointer at +1 (`ErrorObject.mm:482-484` comment, and the `return ns` of the same
  pointer) **[READ]**. A caller that wants to keep its own reference must
  `swift_errorRetain` first, then release the bridged result. Measured balanced:
  after bridge + release, the box is still alive and `swift_getErrorValue` still
  decomposes it with the original payload intact. **[PROVED —
  `TestErrorBoxSurvivesBalancedBridge`]** Unbalanced, the process crashes
  (§7, M3). **[PROVED]**
- The `swift_getTypeName` string is runtime-owned and cached for the process
  lifetime; copy it, never free it. **[READ]**
- The `NSString` from `-localizedDescription` is autoreleased by ObjC convention;
  the `UTF8String` buffer is valid only while that string is. Copy into Go memory
  before returning. **[INFERRED from ObjC convention; not separately measured]**

So the minimum contract for a Go `throws` binding is: **one release per thrown box,
on all paths, and every derived pointer copied into Go memory before that release.**

## 7. Mutations

Scratch copy in `~/tmp/claude-tmp/errspec/orig.go`; restored from that copy, never
`git checkout --`.

| # | Mutation | Result |
| --- | --- | --- |
| M1 | `swiftcall.Call(..., 3)` → `..., 2)` in `getErrorValue` | **GREEN — no-op mutation.** See below. |
| M1b | `getErrorValue` returns `errorValueResult{}` instead of the filled struct | **RED** (panic on the nil value pointer) |
| M2 | `swiftTypeName` ignores its `qualified` argument | **RED** — `qualified type name = "SwifterrorxNativeError"` |
| M3 | `objcDescription` drops the balancing `swift_errorRetain` | **RED** — process crash (`fault 0x1aa0`) |
| M4 | `throwFixture` always passes `0`, so nothing is thrown | **RED** on all four tests — `x21 is zero` |

**M1 is a finding about `swiftcall`, not about the test.** `CallIndirect` validates
`arguments` (`swiftcall/swiftcall_darwin_arm64.go:106-111`) and then never uses it:
it `copy`s the whole 7-word block and the assembly loads `x0`–`x6` unconditionally.
So the count argument does not gate register loading, and a caller that leaves
stale non-zero words in the block passes them to the callee. Every caller in the
repo zeroes its block, so nothing is broken today — but the parameter reads as a
guarantee it does not provide. Worth a follow-up; I changed nothing.
**[PROVED — the mutation ran and passed]**

## 8. What I did not prove

- `CustomStringConvertible` / any witness-index-based route (§5).
- Anything on Linux or under `SWIFT_OBJC_INTEROP=0`, where the box is a plain
  `HeapObject` (`ErrorObject.h:60-66`) and the NSError bridge does not exist.
- Typed throws (`throws(E)`), which uses `swift_willThrowTypedImpl`
  (`Error.h:80-85`) and a different calling convention. Untouched.
- Errors thrown out of `async` functions.
- Errors thrown across a resilient boundary where the payload's layout is not
  statically known — the probe reads the payload as an `Int` at offset 0, which is
  true of this fixture and is not a general technique.
- Leak accounting: I proved over-release crashes, I did not prove under-release
  leaks (no refcount readout was taken).

## 9. Implication for the `throws` refusal

`swiftinterface`'s `VerdictThrowsUnmeasured` (commit b5aa531) is now measured on
its central unknown: a thrown error is not opaque, and a Go binding can produce a
typed name and a human-readable message from it. **Recommendation: the refusal
should be re-stated as a policy choice about ownership, not as an unknown about
capability.**

What an unblock would require, precisely:

1. An owning wrapper for the box in `swiftruntime` with a release on every path,
   including drop — i.e. the `ManagedValue` treatment, not the current
   `SwiftError{Ptr}` that only prints an address (`swiftruntime/managed.go:193-199`).
2. A decision on the Darwin/ObjC dependency the description route carries (§5), or
   acceptance of the type-name-only route, which is portable.
3. A codegen decision in `swiftinterface`: a Swift `throws` function must lower to a
   Go signature returning `error`, and the generated body must release the box
   before returning even when it discards it.

None of these is a measurement. The measurement gate is closed.
