# swiftgo: Ownership and Lifetime

Status: Draft. Companion to [`spec.md`](spec.md); extends §5 and §6.
Target: macOS arm64 (primary), amd64 (unmeasured).

---

## 1. Why this is separate

Every other document asks "does the call return the right value." This one asks "does the process survive the call, and the one after it." The failure modes differ: an ABI mistake yields a plausible number, while an ownership mistake yields a use-after-free that reproduces intermittently, often far from its cause.

Both are silent. Neither is caught by a test that asserts no panic.

---

## 2. Four kinds of owned thing

| Kind | Owner | Release |
|---|---|---|
| Swift class instance | Refcount, ARC | `swift_release` |
| Non-trivial value (VWT non-POD) | The buffer holding it | VWT `destroy` |
| Thrown error object | The caller who received it | `swift_errorRelease` |
| Existential container | Depends on the witnessed type | VWT `destroy` on the payload |

Generated code must know which of these it is holding. Guessing from a name is forbidden (`spec.md` §2.2 applies to ownership as much as to shape).

---

## 3. Class instances

A Swift class instance is refcounted. Two facts, both measured:

- The allocating initializer is directly callable with metadata in `x20` — `tmc/apple` executed `$s…CACycfC` this way, with no `@_cdecl` shim ([`reachability.md`](reachability.md) §2).
- A sibling project reached the same instance through a Swift-side create/release shim and explicitly declined to attach a Go finalizer.

The v1 contract:

- Generated bindings return an opaque handle type, never a Go struct mirroring the instance.
- `Close` or `Release` is **explicit**. Do not attach `runtime.AddCleanup` to a class handle in v1.
- Calling any method on a released handle returns an error rather than reaching `swift_release`'d memory. This is cheap to implement and converts a use-after-free into an error return.

> [!WARNING]
> Do not attach a finalizer until the retain contract is measured. If the allocating initializer returns an already-retained instance and the generator also retains, the instance leaks; if neither does, a cleanup double-releases. **Both are silent.** See §7 question 1.

---

## 4. Non-trivial values

`spec.md` §5 covers the buffer and the witness functions. Three rules it does not state strongly enough:

1. **`stride`, not `size`, sizes the buffer.** `size` is the payload; `stride` includes the tail padding a subsequent element would need. Allocating `size` bytes and letting Swift write a `stride`-sized value corrupts whatever follows.
2. **Never copy with Go assignment.** `initializeWithCopy` exists because a copy may need to retain. A Go `=` of the backing array produces two owners of one refcount.
3. **The flags word decides.** VWT flags bit `0x800000` marks non-POD. A type may be small, scalar-looking, and still non-trivial.

### 3.1 Cleanup versus in-flight calls

`runtime.AddCleanup` running `destroy` while a Swift callee still holds the buffer is a use-after-free.

- Pin with `runtime.Pinner` for the duration of any call the buffer participates in.
- **Never `runtime.KeepAlive`** — it has been proven unsound for this pattern in a sibling project, and the reasoning transfers: it does not prevent the object from moving, only from being collected.
- A buffer that may be reached by a callback must stay pinned across the callback, not merely across the outbound call ([`callbacks.md`](callbacks.md) §6).

---

## 5. Thrown errors

`spec.md` §6 establishes the register protocol: zero `x21` on entry, read it after, non-zero means a throw occurred.

Ownership of what comes back is a separate question, and the honest v1 position is to **not answer it**:

- Return the raw pointer without interpreting or releasing it.
- Document that the caller owns the reference and that this layer does not release it.
- A wrong `swift_errorRelease` is a use-after-free; leaking is the safer error, and it must be **stated** rather than silent.

Two independent implementations reached this same position (`tmc/ffi` and `tmc/apple`), which is corroboration rather than coincidence.

Mapping to Go's `error` — extracting the message and releasing — is a P5 concern, gated on §7 question 2.

---

## 6. Gates

**O1 — Class lifecycle.**
Gate: allocate directly with metadata in `x20`, invoke a method, release with `swift_release`. Then assert a second method call on the released handle returns an error rather than crashing.

**O2 — Refcount balance.**
Gate: allocate and release N instances in a loop; assert the process's retain count for the class, or its memory footprint, is flat. This is the test that catches a missing or doubled retain, which O1 cannot see.

**O3 — Non-trivial value round-trip.**
Gate: construct a non-trivial value into a `stride`-sized buffer, copy it with `initializeWithCopy`, destroy both, under `-race` with GC forced between steps. Assert no corruption of adjacent memory.

**O4 — Pin across callback.**
Gate: an outbound call that invokes a Go callback, with a pinned buffer live across the callback, GC forced inside the callback body.

**O5 — Error slot ownership.**
Gate: assert only that a thrown error yields a non-zero pointer and a subsequent non-throwing call yields zero. Do **not** assert anything about the object until §7 question 2 is answered.

---

## 7. Open questions

Each of these must be answered by measurement before the feature that depends on it ships.

1. Does a Swift allocating initializer return an instance at +1 (already retained), and does the caller therefore own exactly one reference?
2. What is the correct release for a thrown error — `swift_errorRelease` alone, or does extracting the message first require a retain?
3. For an existential container, is `destroy` on the payload sufficient, or must the container itself be torn down separately?
4. Does `swift_retain`/`swift_release` on an instance obtained from a resilient framework require the framework's own metadata, or is the object header sufficient?
5. Are the VWT `destroy` semantics safe to call on a partially-initialized buffer, or must generated code track initialization state?

---

## 8. Provenance

Class-lifecycle facts derive from `tmc/apple`, `internal/swiftcall` (direct allocating initializer, metadata in `x20`) and `tmc/ffi`, `examples/swiftadvanced` (Swift-owned create/release shims, no Go finalizer). Error-ownership posture is shared by both. `runtime.Pinner` over `runtime.KeepAlive` is a `tmc/ffi` finding. All measured 2026-08-05; see `spec.md` §13.
