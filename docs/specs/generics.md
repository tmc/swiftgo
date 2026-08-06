# swiftgo: Generics

Status: Draft. Companion to [`spec.md`](spec.md); refines the `generic` verdict in §4.
Target: macOS arm64 (primary), amd64 (unmeasured).

---

## 1. The verdict is too coarse

`spec.md` §4 skips every generic declaration in v1. That is wrong in one measurable case: **an exported specialization has a real symbol and is directly callable.**

Measured, without any shim:

```swift
@_specialize(exported: true, where T == Int64)
@inline(never)
public func specialized<T>(_ value: T) -> T { value }
```

```
specialized<Int64>(42) == 42     // direct raw call to the concrete specialization
```

The unspecialized sibling required a `@_cdecl` wrapper:

```swift
@inline(never)
public func generic<T>(_ value: T) -> T { value }   // no callable concrete symbol
```

So "generic" is not one verdict. It is at least three.

---

## 2. Three cases

| Case | Symbol in the dylib | Verdict |
|---|---|---|
| `@_specialize(exported: true, where T == …)` | Yes — a concrete specialization | `direct` or `stub`, per its shape |
| Unspecialized generic, satisfied at run time | No concrete symbol; the generic entry point takes metadata + witness tables as trailing arguments | `generic-runtime` — deferred, not impossible |
| Unspecialized generic, unsatisfiable | No symbol | `no-symbol` |

The distinction is decided by `dlsym`, which `spec.md` §4 already calls the gate of record. **No new gate is needed to pick up the first case** — mangle the specialization, probe it, and if it resolves, bind it like any other declaration.

> [!IMPORTANT]
> `@_specialize(exported: true, …)` is the load-bearing attribute. `@_specialize` without `exported: true` does not publish a symbol. The `.swiftinterface` parser must record the attribute **and its arguments**, not just its presence.

---

## 3. Mangling specializations

A specialization has its own mangled name encoding the concrete substitution, distinct from the generic entry point's. `swiftmangle` (`spec.md` §3.4) must be able to produce it, and the round-trip self-check applies: mangle the specialization, demangle it, compare against the declaration plus its substitution.

Build the golden corpus the same way as everything else — compile a probe that references the specialization, `nm -u` the caller, keep the symbol. That method already produced the CryptoKit symbols and it generalizes here.

Where a module publishes many specializations of the same function, each is a separate binding candidate with a separate verdict.

---

## 4. The runtime path, and why it is deferred

An unspecialized generic entry point is callable in principle: the ABI passes type metadata and protocol witness tables as trailing arguments, and `swiftruntime` (`spec.md` §3.1) can already produce both — `TypeByMangledName` for metadata, `Conformance` for witness tables.

What makes it a subsystem rather than a feature:

- The number and order of trailing metadata and witness arguments is derived from the generic signature, including inherited and associated-type requirements. Getting the count wrong shifts every argument.
- Generic parameters are frequently passed **indirectly** regardless of size, so most such calls also need `x8` and VWT-driven buffers (see [`abi-shapes.md`](abi-shapes.md)).
- The failure mode is `spec.md` §2.2's: a wrong trailing-argument count returns a plausible value.

Defer to after P6, as `spec.md` §12 says — but record it as `generic-runtime` so the coverage report distinguishes "we have not built this" from "this cannot work."

---

## 5. Verdict additions

Replacing the single `generic` row in `spec.md` §4:

| Verdict | Condition |
|---|---|
| `direct` / `stub` | Exported specialization; treated as an ordinary declaration of its concrete shape |
| `generic-runtime` | Generic entry point requiring metadata and witness tables as trailing arguments; deferred |
| `no-symbol` | Neither a specialization nor a resolvable generic entry point |

---

## 6. Gates

**G1 — Exported specialization.**
Gate: parse a declaration carrying `@_specialize(exported: true, where T == Int64)`, mangle the specialization, resolve it with `dlsym`, call it, and differentially verify (`spec.md` §10). The `specialized<Int64>(42) == 42` fixture is the model.

**G2 — Negative control.**
Gate: the unspecialized sibling `generic<T>` must produce `no-symbol` or `generic-runtime`, and must **not** be bound. A generator that emits a binding for it has failed, even if some call appears to work.

**G3 — Mangling round-trip.**
Gate: every specialization in the probe corpus round-trips through `Demangle` and matches `nm -u` golden symbols.

G1 and G2 belong in P3/P5. `generic-runtime` has no gate until it is scheduled.

---

## 7. Open questions

1. Does `@_specialize(exported: true)` appear in shipped SDK `.swiftinterface` files often enough to matter, or is it mostly a fixture convenience? **Answer this during P4** — it decides whether §2's first case is worth building early or is a curiosity.
2. Is the specialization's mangled name derivable purely from the declaration plus substitution, or does it depend on compiler internals that vary by toolchain?
3. For the runtime path: is the trailing metadata/witness order fully determined by the generic signature as written in the interface, or does it require the compiler's canonicalized requirement order?

---

## 8. Provenance

The specialization and its unspecialized sibling were executed by a local
Darwin/arm64 fixture with `-enable-library-evolution` on 2026-08-05. The
specialization was a direct raw call; the unspecialized entry was reached only
through a Swift-owned concrete adapter. That distinction is the contract: an
adapter result is not evidence that swiftgo can construct generic metadata.
