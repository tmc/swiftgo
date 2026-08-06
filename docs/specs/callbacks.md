# swiftgo: Callbacks and Closures

Status: Draft. Companion to [`spec.md`](spec.md); §-references point there unless noted.
Target: macOS arm64 (primary), amd64 (unmeasured).

---

## 1. Why this needs its own document

A binding generator that cannot pass a Go function to Swift cannot reach completion handlers, closure-shaped delegates, enumeration callbacks, notification sinks, or anything else that hands control back to the caller. That is a large fraction of Apple's surface.

It is also the part of the ABI where the §2.2 hazard bites hardest. An outbound call with the wrong convention corrupts one call. A *callback* registered with the wrong convention corrupts every future invocation, on threads the generator never chose, possibly long after the registering call returned. The failure is displaced in both time and stack.

> [!CAUTION]
> Every rule in `spec.md` §2.2 applies here and is harder to satisfy: a wrongly-shaped callback frequently runs, returns, and corrupts silently. `dlsym` cannot help — there is no symbol to probe, because the function being called is ours.

---

## 2. Two directions

| Direction | What it means | Difficulty |
|---|---|---|
| **Inbound** | Swift hands us a closure; Go calls it | Mechanically the existing `stub` path |
| **Outbound** | Go hands Swift a function; Swift calls it | New machinery, tiered by convention |

They share almost nothing. Treat them as separate features with separate gates.

---

## 3. Inbound: calling a closure Swift gave us

A native Swift closure is a **thick** two-word value:

```
+0   function pointer
+8   context pointer   (a heap box, or null for a context-free closure)
```

When invoked, the context is passed in the `swiftself` register — the same `x20` the `spec.md` §3.2 trampoline already writes. So calling a Swift closure is the existing `stub` shape with `Self` supplied by the closure's second word instead of by a receiver.

```go
// Shape for an inbound closure invocation.
Shape{Self: SelfContext, Context: true}
```

**What is not yet established is lifetime, not mechanism.** A closure value received as a parameter is valid for the duration of the call unless it is `@escaping`. Retaining it beyond that requires `swift_retain` on the context box and a matching release, and the ownership rules for a borrowed closure parameter must be measured before any binding stores one.

v1 may call a closure within the call that supplied it. v1 must refuse to store one.

---

## 4. Outbound: passing a Go function to Swift

Tiered by convention. These are **distinct verdicts**, not one feature, and they should ship independently.

| Convention | Representation | Verdict tier |
|---|---|---|
| `@convention(c)` | Bare C function pointer, no context | **v1** |
| `@convention(block)` | Objective-C block object | **v1 or v2** |
| Native Swift closure | Thick `(fn, context)`, context in `x20` | **v2** |
| `async` completion | Requires task context and executor | Out of scope |

### 4.1 `@convention(c)` — v1

A plain C function pointer with no context word. `purego.NewCallback` produces exactly this, and no Swift register is involved. This is the tractable tier and should be built first.

The absence of a context word is the constraint that shapes the Go API: the callback cannot carry a closure over Go state through the ABI. Generated bindings must therefore either take a `func` with no captured state, or route identity through a parameter the API itself provides (many C-shaped callbacks take a `void *userInfo`, which can carry a handle).

### 4.2 `@convention(block)` — v1 or v2

An Objective-C block is a heap object with a documented layout:

```
+0   isa          (_NSConcreteStackBlock / _NSConcreteGlobalBlock)
+8   flags        (int32)
+12  reserved     (int32)
+16  invoke       (function pointer; first parameter is the block itself)
+24  descriptor   (pointer to size / copy / dispose)
```

A Go-side block is fabricated by allocating this structure, pointing `invoke` at a `purego.NewCallback`, and supplying a descriptor. The `invoke` signature takes the block pointer as its first argument, which gives the context word `@convention(c)` lacks — a Go handle can live in a field past the descriptor.

`tmc/apple` already binds Objective-C surface and may have prior art; check before writing this from scratch.

Blocks are also the reason this tier is not optional in practice: several Darwin SPIs are block-only. The `dyld_image_local_nlist_content_4Symbolication` symbol-enumeration SPI is one, and it is the specific thing currently blocking shared-cache symbol discovery in a sibling project.

### 4.3 Native Swift closures — v2

Requires a **reverse trampoline**, and this is the point most likely to be underestimated.

> [!IMPORTANT]
> The reverse trampoline is a different artifact from `spec.md` §3.2's, not a reuse of it.
>
> §3.2 **writes** `x20` before branching out. An inbound callback must **read** `x20` on entry, before any Go code runs, and carry the value across the transition into Go. `purego.NewCallback` emits a C-convention callback that neither reads nor preserves `x20`.
>
> It needs its own `.s` file, its own symbol prefix, its own tests, and its own differential verification.

Sketch of the required path:

1. Swift calls our entry point with the context in `x20`.
2. Assembly captures `x20` into a stack slot or an argument register the Go side can see.
3. Control transfers into Go with the context now an ordinary value.
4. Go dispatches on the context to find the registered `func`.

Step 3 is the hard part: entering Go from a foreign call is what `purego.NewCallback` exists to do, and interposing assembly ahead of it means the interposer must not disturb what that path expects.

Measure before designing further. Specifically, confirm whether Swift invokes a thick closure's function pointer with the context in `x20` in all cases, or whether some closure kinds pass it differently.

---

## 5. Escaping and lifetime

`@escaping` is load-bearing and is present in `.swiftinterface`. **The parser must record it** (`spec.md` §3.3).

| Annotation | Guarantee | Go-side requirement |
|---|---|---|
| non-escaping | Cannot outlive the call | Register for the call, release after |
| `@escaping` | May be retained and invoked later, from any thread | Keep alive indefinitely; survives the installing call |

A Go function value that becomes unreachable while Swift still holds it is a use-after-free with no diagnostic.

### 5.1 The `purego.NewCallback` pool

`purego.NewCallback` allocates from a **fixed, non-reclaimable pool**. Callbacks cannot be freed, and the pool is bounded.

Consequences for generated code:

- A binding that calls `NewCallback` per invocation will exhaust the pool. This is a leak with a hard ceiling, not a slow one.
- Generated code must register once and reuse — one callback per generated function, dispatching on a handle — or refuse to generate for the pattern.
- Silently consuming pool slots until exhaustion is not acceptable. If a shape cannot be served without per-call allocation, it gets `unsupported-shape` (`spec.md` §4).

Record the pool bound of the pinned purego version in the generated package's documentation, so a consumer can reason about ceilings.

### 5.2 Registry

The handle→`func` registry is shared mutable state reached from foreign threads. It needs its own mutex or a lock-free map, and entries for `@escaping` callbacks are never removed unless the API provides an explicit deregistration call — in which case the generated binding must expose it, because it is the only way the caller can release the slot.

---

## 6. Reentrancy and threading

Swift calling back into Go re-enters the Go runtime from a foreign call. Three consequences generated code must respect:

- **No thread affinity.** The callback may arrive on a thread the Go runtime has not seen, and may arrive concurrently with itself. Generated callbacks must not assume the registering goroutine, and must not assume serialization.
- **Pins outlive the outbound call.** Anything pinned for a call that may invoke a callback must stay pinned across the callback, since the callee may still be using it when the callback returns. Use `runtime.Pinner`; `runtime.KeepAlive` is unsound for this pattern.
- **No panics across the boundary.** A Go panic unwinding into Swift frames is undefined behavior, exactly as a C++ exception unwinding into Go is. Every generated callback body must recover at its own boundary and convert the panic into whatever the callback's contract allows — a zero return, an error slot, or a logged drop. This must be in the generated code, not left to the user's function.

---

## 7. Verdicts

Extends `spec.md` §4. A declaration taking or returning a function type gets one of:

| Verdict | Condition |
|---|---|
| `callback-c` | `@convention(c)` parameter; bind via `purego.NewCallback` |
| `callback-block` | `@convention(block)` parameter; bind via a fabricated block |
| `callback-swift` | Native Swift closure parameter; v2, refuse in v1 |
| `callback-escaping` | `@escaping` where the registry cannot guarantee a bounded slot count |
| `closure-return` | Returns a closure; requires inbound support and lifetime rules (§3) |
| `async` | Completion handler on an `async` declaration; out of scope |

As in `spec.md` §4, the reason is recorded in the generated source.

---

## 8. Gates

No callback support ships without differential verification (`spec.md` §10) in **both** directions.

**C1 — `@convention(c)` outbound.**
Gate: a Swift fixture invokes a Go-provided C callback; a Swift control program invokes an equivalent Swift function with the same inputs; outputs match. Include a negative test proving the harness detects a deliberately wrong signature.

**C2 — Block outbound.**
Gate: same, with a fabricated block. Additionally assert the block is invoked with the block pointer as its first argument, and that a handle stored past the descriptor round-trips.

**C3 — Inbound closure invocation.**
Gate: Swift passes a closure to Go, Go invokes it within the call, the observed result matches the same closure invoked from Swift. Assert a context-free closure and a capturing closure separately — a null context word and a live one are different cases.

**C4 — Escaping lifetime.**
Gate: register an `@escaping` callback, drop every Go reference, force GC repeatedly, then have Swift invoke it. It must still run correctly. This is the test that catches a registry that does not actually retain.

**C5 — Reentrancy.**
Gate: a callback invoked concurrently from multiple threads, under `-race`, with GC forced between invocations. Assert no data race and no lost invocations.

**C6 — Pool bound.**
Gate: assert that N calls to a generated binding consume O(1) callback slots, not O(N). This is a regression test for the §5.1 leak.

---

## 9. Risks

| Risk | Impact | Mitigation |
|---|---|---|
| Wrong callback convention | Silent corruption, displaced in time and stack | Differential gates C1–C3 |
| Callback pool exhaustion | Hard failure after N calls | Register-once design; gate C6 |
| Escaping callback collected | Use-after-free, no diagnostic | Registry retains; gate C4 |
| Panic unwinding into Swift | Undefined behavior | Mandatory recover in generated bodies (§6) |
| Reverse trampoline underestimated | Schedule risk; §4.3 mistaken for a reuse of §3.2 | Treat as a separate artifact with its own `.s` and tests |
| Thread-affinity assumptions | Races under concurrent invocation | Gate C5 under `-race` |
| amd64 register assignments | Wrong on Intel | Unmeasured; refuse to emit (`spec.md` §11) |

---

## 10. Build order

Callback work slots into `spec.md` §9 after P2, since it depends on a proven trampoline, and before P5, since a framework generated without callbacks will misreport its own coverage.

- **C-P1** — `@convention(c)` outbound. Gate C1, C6.
- **C-P2** — Blocks outbound. Gate C2. Unblocks block-only Darwin SPIs (§4.2).
- **C-P3** — Inbound closure invocation, call-scoped only. Gate C3.
- **C-P4** — Escaping registry and lifetime. Gates C4, C5.
- **C-P5** — Reverse trampoline for native Swift closures. Re-run C3 with a native closure; measure first (§4.3).

Until C-P5 lands, `callback-swift` is a refusal with a named reason, not a gap.

---

## 11. Open questions

These must be answered by measurement before the phases that depend on them.

1. Does Swift invoke a thick closure's function pointer with the context in `x20` in **all** cases, or do some closure kinds differ?
2. What exactly does a borrowed (non-`@escaping`) closure parameter's ownership contract require — is any retain needed to call it within the call?
3. What is the `purego.NewCallback` pool bound in the pinned version, and does it vary by platform?
4. Can a `purego.NewCallback` entry point be safely preceded by custom assembly, or does its Go-entry path require being the first thing the foreign caller reaches?
5. Do any block-only Darwin SPIs require the extended block layout (`copy`/`dispose` helpers), or is the minimal descriptor sufficient?
