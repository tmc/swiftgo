# swiftgo: Reachability Without a Swift Shim

Status: Draft. Companion to [`spec.md`](spec.md).
Target: macOS arm64 (primary), amd64 (unmeasured).

---

## 1. Why this document exists first

`spec.md` §1 forbids compiling Swift into the user's build: no `@_cdecl`, no C wrapper, no bridge dylib. That constraint is the project's reason to exist, and it is also its sharpest limit.

A sibling project (`tmc/ffi`, `examples/swiftadvanced`) executed fourteen Swift ABI patterns against a real `-enable-library-evolution` dylib. **Seven of them required a Swift-compiled `@_cdecl` adapter.** Those seven are precisely the patterns swiftgo cannot reach the same way.

This document classifies every known pattern by whether it is reachable under swiftgo's constraint. It is the honest ceiling on P4's coverage numbers, and every other spec defers to it.

> [!IMPORTANT]
> "`tmc/ffi` used a shim" is **not** proof that a shim is required. In at least one case it is not: `ffi` wrapped class creation in `@_cdecl`, while `tmc/apple` called the allocating initializer symbol directly with metadata in `x20`. Convenience and necessity must be distinguished per pattern, by measurement.

---

## 2. Classification

| Pattern | `ffi` used a shim | Reachable without one | Basis |
|---|---|---|---|
| Class create / release | yes | **yes** | `tmc/apple` called `$s…CACycfC` directly, metadata in `x20`; ARC via `swift_retain`/`swift_release` |
| `@convention(c)` callback | adapter only | **yes** | The shim adapted a Swift API to C; a natively `@convention(c)` parameter needs none |
| `String` construction | yes | **unproven** | A Swift `String` is not a pointer; stdlib initializer symbols exist but were not called directly |
| `Array` / variadics | yes | **unproven** | Swift builds an `Array` for variadic parameters; requires runtime allocation |
| `async` | yes (blocking) | **no**, in v1 | Direct entry needs the task context in `x22` plus an executor |
| Actor isolation | yes (blocking) | **no**, in v1 | Requires entering the actor's executor |
| Unspecialized generic | yes | **no** | No symbol exists for an unsatisfied generic parameter (see [`generics.md`](generics.md)) |

Everything not listed here was executed **without** a shim: `throws`, exported generic specializations, `inout`, `@frozen` enums, `Optional`, tuples, resilient aggregates through `x8`, protocol existentials, and opaque results. See [`abi-shapes.md`](abi-shapes.md).

---

## 3. Verdict consequences

`spec.md` §4 gains one distinction. A declaration that is unreachable **in principle** under swiftgo's constraint is different from one that is merely unimplemented, and the generated source must say which.

| Verdict | Meaning |
|---|---|
| `needs-swift-shim` | Reachable only by compiling Swift into the client. Out of scope by construction (`spec.md` §1), not a backlog item. |
| `unmeasured` | Plausibly reachable; nobody has proven it. Carries a pointer to the open question that would settle it. |

Never emit `needs-swift-shim` where `unmeasured` is honest. The `String` and `Array` rows above are `unmeasured`, not `needs-swift-shim` — the stdlib symbols exist, and no one has tried.

---

## 4. Why this changes the coverage report

P4 (`spec.md` §9) produces verdict counts per framework, and that number is the project's honest scope report. Without this document, `needs-swift-shim` declarations would be counted as future work, inflating the apparent ceiling.

The P4 report must break down as:

```
bindable now          direct + stub
bindable later        generic-specializable, unmeasured
out of reach          needs-swift-shim, inlinable, async, actor-isolated
```

`inlinable` and `needs-swift-shim` belong in the same bucket for a different reason each: the first has no symbol to call, the second has a symbol that cannot be called without violating §1.

---

## 5. Gates

**R1 — Class lifecycle without a shim.**
Gate: allocate a Swift class instance by calling its allocating initializer directly with metadata in `x20`, invoke a method on it, and release it via `swift_release`. No `@_cdecl`. This is already demonstrated in `tmc/apple`; port it to a fixture in this tree.

**R2 — `String` round-trip without a shim.**
Gate: construct a Swift `String` from Go bytes by calling stdlib initializer symbols directly, pass it to a Swift function, and read back a value that depends on its contents. Failure here converts the `String` row from `unmeasured` to `needs-swift-shim`, which is a legitimate outcome and must be recorded as such.

**R3 — `Array` construction without a shim.**
Gate: same, for a variadic or `Array`-taking declaration.

Until R2 and R3 run, generated bindings refuse `String` and `Array` parameters with `unmeasured`, naming this document.

---

## 6. Open questions

1. Which stdlib symbols construct a `String` from a UTF-8 buffer, and are they stable public ABI or implementation detail?
2. Can a Swift `Array` be constructed through `swift_allocObject` plus the array metadata, or does it require a stdlib entry point?
3. Does calling an allocating initializer directly require any retain the shim was performing implicitly?
4. Is there an executor entry point callable from a non-Swift thread that would move `async` from "no" to "unmeasured"?

---

## 7. Provenance

Pattern classification derives from `tmc/ffi`, `examples/swiftadvanced` (14 executed probes, `-enable-library-evolution`, darwin/arm64) and `tmc/apple`, `internal/swiftcall` (direct allocating-initializer call). Both measured 2026-08-05. See `spec.md` §13.
