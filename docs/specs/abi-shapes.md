# swiftgo: ABI Shape Catalogue

Status: Draft. Companion to [`spec.md`](spec.md); extends §3.2 `Shape`.
Target: macOS arm64 (primary), amd64 (unmeasured).

---

## 1. Scope

`spec.md` §2 covers the three registers. This document catalogues the **declaration shapes** that decide how arguments and results are laid out across them, each with its measured convention and its verdict.

Every row marked *executed* was run against a real `-enable-library-evolution` dylib on darwin/arm64 (§8).

> [!CAUTION]
> Per `spec.md` §2.2, a wrong shape decision returns a plausible value rather than faulting. No shape in this document is believed on reasoning alone; unmeasured rows are marked and refused.

---

## 2. Catalogue

| Shape | Convention | Status |
|---|---|---|
| Scalar args ≤ 7 | `x0..x6` after self displacement | executed |
| Scalar args > 7 | Stack; **argument silently lost** in the one attempt | **refused** (§6) |
| Tuple argument | Flattened into scalar registers | executed (`tupleSum((19,23)) == 42`) |
| Tuple result | **Two registers** | executed (`(17/5, 17%5) == (3,2)`) |
| `inout` scalar | Address in an ordinary argument register | executed (`increment(&41)` → `42`) |
| `@frozen` enum | Controlled one-byte representation | executed (`choose(.positive) == 10`) |
| `Optional<Int64>` | Payload plus tag | executed (`.some(9) == 9`, `.none == -1`) |
| Trivial aggregate result | Buffer address in `x8` | executed (`makeWide(10) == [10,11,12]`) |
| Trivial aggregate argument | Pinned by-value pointer | executed (`wideSum == 33`) |
| Protocol existential | One-word container + metadata + witness table | executed **for that fixture only** (§4.1) |
| Opaque result (`some P`) | Written through `x8` | executed (`opaque(17)` writes `17`) |
| Non-trivial aggregate | Requires VWT copy/destroy | **unmeasured** (`spec.md` §5) |
| Float / SIMD arguments | `v0..v7`; mask-driven | partially exercised via `floatMask` |

---

## 3. Indirect results (`x8`)

The indirect-result register is the single most reusable shape here: aggregates, opaque results, and resilient values all route through it.

A working reference exists — `tmc/ffi`, `cmd/ffi-eject/eject.go`:

```go
func CallSwiftIndirect(fn uintptr, self SwiftSelf, result uintptr,
    n int, args *[MaxArgs]uintptr, floatMask uint32) (r1, r2, r3 uintptr)
```

It is darwin/arm64 only and panics elsewhere rather than silently producing a C-shaped call. swiftgo should adopt the same refusal posture: `IndirectRet` on an unmeasured architecture is an error, not a fallback.

The caller supplies the buffer. Its size comes from the VWT `stride`, never from `size` and never from a Go `unsafe.Sizeof` of a mirrored struct.

---

## 3.1 Existentials do not generalize

The executed existential probe used a **known one-word container** with a struct payload conforming to a single protocol. That result does not extend to existentials generally.

Layout varies with the payload and the protocol requirements — boxed payloads, class payloads, protocol compositions, and associated-type requirements each differ. A generator that treats the measured one-word case as the existential convention will emit plausible, wrong calls for the rest.

v1 binds an existential parameter only when the payload is a known trivial type conforming to a single protocol whose metadata and witness table the generator can produce. Everything else is `unsupported-shape`.

---

## 4. `@frozen` and resilience

`@frozen` is the annotation that makes a layout stable enough to rely on. It is the counterpart to the resilience warning in `spec.md` §3.1, and the `.swiftinterface` parser must record it alongside `@inlinable` and `@escaping`.

| Annotation | Layout guarantee | Consequence |
|---|---|---|
| `@frozen` | Fixed across library versions | Layout may be baked into generated code |
| absent, resilient module | May change across OS versions | Must be read from the VWT at run time, every time |

> [!IMPORTANT]
> Do not infer direct passing from a small size. `SymmetricKeySize` reports `size=8 stride=8` and is still passed **indirectly**, because CryptoKit is resilient. `@frozen` is the signal; size is not.

---

## 5. `Optional` and extra inhabitants

`spec.md` §3.1 lists `extraInhabitantCount` in the VWT without saying what it is for: it is how `Optional` encodes `.none` without extra storage. A type with spare bit patterns represents `.none` as one of them, so `Optional<T>` is often the same size as `T`.

Consequences for generated code:

- `Optional<T>` layout is **not** universally "payload plus a tag byte." That is what the measured `Optional<Int64>` fixture did; a pointer-like `T` will differ.
- Never assume `MemoryLayout<Optional<T>>` from `T`. Read the VWT for the `Optional` type itself.
- `getEnumTagSinglePayload` / `storeEnumTagSinglePayload` (VWT offsets 48 and 56) are the correct way to read and write the tag. Generated code must use them rather than reimplementing the encoding.

---

## 6. Stack arguments — refused

More than seven ordinary integer arguments must go on the stack. An attempt at stack-argument shifting **lost the ninth argument** and was not shipped.

Until measured correctly this is `unsupported-shape` (`spec.md` §4). The failure mode is an argument silently reading garbage, which is the §2.2 hazard in its purest form, so refusing is not conservatism — it is the only defensible position.

`Shape.StackArgs` marks it.

---

## 7. Shape additions

Extending `spec.md` §3.2:

```go
type Shape struct {
    Self        SelfKind // none, instance value, instance pointer, metatype
    IndirectIn  []int    // parameter indices passed by address
    IndirectRet bool     // result returned through the x8 buffer
    Throws      bool
    Context     bool     // closure context in x20 (callbacks.md §3)
    StackArgs   bool     // more ordinary integer arguments than registers allow
    InOut       []int    // parameter indices passed as addresses, written back
    TupleResult int      // result registers used, >1 for tuple results
    Existential []int    // parameter indices needing metadata + witness table
}
```

`TupleResult` is a count rather than a bool because a three-element tuple result is a different shape from a two-element one, and the generator must know how many registers to read.

---

## 8. Gates

**S1 — Scalar and tuple.** Executed calls for scalar args, tuple args, and a multi-register tuple result, each differentially verified (`spec.md` §10).

**S2 — `inout`.** Pinned Go storage observably mutated by the callee.

**S3 — Enums and `Optional`.** `@frozen` enum round-trip, plus `Optional` for a scalar payload **and** a pointer-like payload, the latter proving the extra-inhabitant path (§5).

**S4 — Indirect results.** Aggregate result through `x8` with the buffer sized by VWT `stride`; assert the buffer is untouched past `stride`.

**S5 — Existentials.** Existential argument with metadata and witness table supplied, verified against the same call from Swift.

**S6 — Negative stack-args test.** Assert the generator **refuses** an eight-argument declaration rather than emitting one.

---

## 9. Open questions

1. Does a tuple result ever exceed the available result registers, and where is the cutover to `x8`?
2. What is the exact existential container layout for a multi-word conformance, and does it vary with the protocol's requirements?
3. Are `inout` aggregates handled as plain addresses, or do they involve the VWT?
4. What is the float/SIMD argument classification for mixed scalar and floating-point parameter lists?
5. Where does the stack-argument shifting attempt actually go wrong — is it the eighth or the ninth slot, and does the answer differ with self present?

---

## 10. Provenance

Executed rows derive from `tmc/ffi`, `examples/swiftadvanced` — 14 probes against `testdata/advanced.swift`, built with `-enable-library-evolution`, run on darwin/arm64, 2026-08-05. The `x8` reference is `CallSwiftIndirect` in the same repository. See `spec.md` §13.
