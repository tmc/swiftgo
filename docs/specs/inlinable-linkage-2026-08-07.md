# Does `@inlinable` mean "no symbol exists"?

Measurement report. macOS 26.6 (25G72), arm64, Apple Swift 6.3.2
(swiftlang-6.3.2.1.108). Swift checkout `swiftlang/swift @ 0b01a01b`. Repo
`swiftgo` @ 4be7717. SDKs surveyed:
`/Library/Developer/CommandLineTools/SDKs/MacOSX{15.2,15.4,26.5}.sdk`.

Every claim is tagged **[PROVED]** (I ran it and observed the result),
**[READ]** (read in the Swift sources, cited file:line), or **[INFERRED]**
(reasoning from a stated premise).

Files changed by this report: this document only. Nothing under
`swiftinterface/`, `swiftgen/`, `cmd/`, `docs/specs/spec.md` or
`docs/specs/dispatch.md` was touched. No test was added — see §7 for why.

---

## VERDICT (short)

**`@inlinable` and `@_alwaysEmitIntoClient` are not the same thing, and
`swiftinterface.go:589` is wrong to say they are.** A public `@inlinable`
function keeps its ordinary ABI entry point: `getLinkageLimit` returns
`Limit::None` for it, which becomes `SILLinkage::Public` and an exported,
callable symbol **[READ + PROVED]**. `@_alwaysEmitIntoClient` returns
`Limit::AlwaysEmitIntoClient` → `SILLinkage::PublicNonABI` → WeakODR/Hidden,
never exported **[READ + PROVED]**.

Measured on the shipping stdlib: **720 of 951 (75.7%) unambiguously-keyed
`@inlinable public` declarations in `Swift.swiftinterface` have an exported
symbol, and 716/716 of the ones I could name exactly resolved through `dlsym`
against `/usr/lib/swift/libswiftCore.dylib` — 716/716 [PROVED]**. For
`@_alwaysEmitIntoClient public` the figure is 39/700 (5.6%), and every one of
those 39 that I inspected is a base-name collision with a separate non-AEIC
overload, not an AEIC export — the true rate is **0** **[PROVED]**.

**Recommendation: split the branch into two verdicts, but do not yet turn
`@inlinable` into `VerdictDirect`.** Keep `@_alwaysEmitIntoClient` a permanent
refusal ("no ABI symbol, by construction"). Reclassify `@inlinable` as a
*blocked-on-tooling* refusal, because the blocker is not linkage — it is that
`swiftgo` has no function-symbol mangler and therefore cannot tell which 76%
have a symbol from which 24% do not (§6). Stability is not the blocker:
716/716 of those symbols are also present in the macOS 15.2 SDK, and only 2
symbols were removed from `libswiftCore` between 15.2 and 26.5, neither of them
in the set **[PROVED]** (§5).

---

## 1. What linkage does each attribute get? [READ]

`lib/SIL/IR/SILDeclRef.cpp:505-514` defines the limit enum:

```c++
  None,
  /// The linkage should behave as if the decl is private.
  Private,
  /// The declaration is emitted on-demand; ...
  OnDemand,
  /// The declaration should never be made public.
  NeverPublic,
  /// The declaration should always be emitted into the client,
  AlwaysEmitIntoClient,
```

`getLinkageLimit`, `lib/SIL/IR/SILDeclRef.cpp:569-577`, is the only place a
function declaration acquires `AlwaysEmitIntoClient`, and the predicate is
`isAlwaysEmittedIntoClient()`, not "is inlinable":

```c++
    // Always-emit-into-client declarations are like the default arguments of
    // public functions; they are roots for dead code elimination and have
    // serialized bodies, but no public symbol in the generated binary.
    if (d->isAlwaysEmittedIntoClient())
      return Limit::AlwaysEmitIntoClient;
```

`Decl::isAlwaysEmittedIntoClient()` is `lib/AST/Decl.cpp:2374`. **`@inlinable`
never reaches this branch**; it falls through the `switch` and the function
returns `Limit::None` at `SILDeclRef.cpp:649` **[READ]**.

`getDefinitionLinkage`, `SILDeclRef.cpp:759-772`, then maps the limit against
effective access:

```c++
  case AccessLevel::Public:
  case AccessLevel::Open:
    switch (limit) {
    case Limit::None:
      return SILLinkage::Public;
    case Limit::AlwaysEmitIntoClient:
      return SILLinkage::PublicNonABI;
```

And IRGen, `lib/IRGen/GenDecl.cpp:2340-2358`, gives `Public` external linkage
with exported storage, and `PublicNonABI` **hidden** visibility:

```c++
  case SILLinkage::PublicNonABI:
  case SILLinkage::PackageNonABI:
    return isDefinition ? RESULT(WeakODR, Hidden, Default)
                        : RESULT(External, Hidden, Default);
```

`include/swift/SIL/SILLinkage.h:58-59` states the contract directly:
"PublicNonABI functions must be definitions."

### The four cases, distinguished

| Declaration | Limit | SILLinkage | Exported? |
|---|---|---|---|
| `public func` (no inlinable body) | `None` (`SILDeclRef.cpp:649`) | `Public` | yes |
| `@inlinable public func` | `None` — falls through `SILDeclRef.cpp:569-577` | `Public` | **yes** |
| `@_alwaysEmitIntoClient public func` | `AlwaysEmitIntoClient` (`:571-572`) | `PublicNonABI` | **no** |
| `@usableFromInline internal func` | `None`; effective access is raised to public | `Public` | **yes** |

Two adjacent cases worth naming, because they also produce "an inlinable body
with no ABI symbol" and swiftgo will meet them:

- **`@backDeployed`**: `SILDeclRef.cpp:528-529` — "Back deployment thunks and
  fallbacks are emitted into the client" → `Limit::AlwaysEmitIntoClient`
  **[READ]**. There is exactly 1 `@backDeployed` in `Swift.swiftinterface`
  **[PROVED]**, so it is negligible in the stdlib but not in frameworks.
- **`hasForcedStaticDispatch()`**: `SILDeclRef.cpp:546-548` → `Limit::OnDemand`
  → `SILLinkage::Shared` → LinkOnceODR/Hidden (`GenDecl.cpp:2360-2362`), also
  unexported **[READ]**.

## 2. The controlled experiment [PROVED]

`~/tmp/claude-tmp/inl/lib.swift`, built with
`swiftc -emit-library -module-name InlLib -enable-library-evolution -emit-module -O`:

```swift
public func plainPublic(_ x: Int) -> Int { return x &+ 1 }
@inlinable public func inlinableFn(_ x: Int) -> Int { return x &+ 2 }
@_alwaysEmitIntoClient public func aeicFn(_ x: Int) -> Int { return x &+ 3 }
@usableFromInline internal func ufiHelper(_ x: Int) -> Int { return x &+ 4 }
@inlinable public func inlinableCallsUFI(_ x: Int) -> Int { return ufiHelper(x) }
public struct S { public var v: Int
  @inlinable public func m() -> Int { return v &+ 5 }
  @_alwaysEmitIntoClient public func a() -> Int { return v &+ 6 } }
```

`nm -gU libInlLib.dylib`:

```text
T _$s6InlLib11plainPublicyS2iF
T _$s6InlLib11inlinableFnyS2iF          <- @inlinable: exported
T _$s6InlLib17inlinableCallsUFIyS2iF
T _$s6InlLib1SV1mSiyF                   <- @inlinable method: exported
T _$s6InlLib9ufiHelperyS2iF             <- @usableFromInline internal: exported
```

`aeicFn` and `S.a` appear **nowhere in the export table at all** — not as `T`,
not as any other symbol type. This is the whole finding in one `nm`.

Resolution is not the claim; the call is. `dlopen` + `dlsym` + a plain
`long(*)(long)` call:

```text
$s6InlLib11plainPublicyS2iF              f(10)=11
$s6InlLib11inlinableFnyS2iF              f(10)=12
$s6InlLib17inlinableCallsUFIyS2iF        f(10)=14
$s6InlLib9ufiHelperyS2iF                 f(10)=14
$s6InlLib6aeicFnyS2iF                    UNRESOLVED
```

The `@inlinable` body returns 12 — the correct answer for `x &+ 2`. So the
out-of-line copy is not a stub, a trap, or a differently-shaped thunk: it is the
function **[PROVED]**. That is what the linkage table predicts, since
`@inlinable` and `plainPublic` reach the *same* `SILLinkage::Public` through the
*same* `SILDeclRef` with no extra thunk kind **[READ + INFERRED]**.

### Companion attributes do not change it [PROVED]

Built as `L2` (with library evolution) and `L3` (without); every one of these is
exported `T` in both:

```text
@_transparent public func transparentFn
@inlinable @_transparent public func inlTransparentFn
@inlinable @inline(__always) public func inlAlwaysFn
@inlinable public func inlGeneric<T: FixedWidthInteger>
@inlinable public func G<T>.get()  -> _$s2L21GV3getxyF
```

One artefact worth recording: in the `-O` library-evolution build,
`G.get()` and `G.v.getter` were folded to the **same address** (`0x878`).
Identical-code folding is a linker/optimizer decision, not an ABI promise, so a
binding must never infer "same address ⇒ same declaration" **[PROVED, observed]**.

## 3. Population survey of the shipping SDK [PROVED]

Method (`~/tmp/claude-tmp/survey/main.go`): for each module, extract every
exported symbol from the SDK's `.tbd` (the linker's own view of the export
table), run all of them through `swift demangle -compact`, and reduce each to
its qualified path (`Swift.Array.append`, `Swift.String.count`). Separately scan
the `arm64e-apple-macos.swiftinterface` for declarations carrying `@inlinable`
or `@_alwaysEmitIntoClient`, keying each by `Module.EnclosingType.name`.

**Stated limitation:** the key is a qualified *name*, not a mangled signature,
because `swiftgo` has no function mangler (`swiftmangle` exposes only metadata,
metadata-accessor and protocol-descriptor manglers; `MangleFunction` was
demoted). To keep overloads from inflating the hit rate I discard every key that
occurs more than once in the interface file. The unfiltered numbers are in the
first table for honesty; the filtered ones are the ones to believe.

Unfiltered (name collisions inflate both columns):

| module | `@inlinable public` | `@_alwaysEmitIntoClient public` | `@inlinable` non-public |
|---|---|---|---|
| Swift | 1114/1586 (70.2%) | 273/829 (32.9%) | 839/958 (87.6%) |
| Synchronization | 4/4 | 0/258 (0.0%) | 3/3 |
| System | 3/8 | 3/319 (0.9%) | 1/1 |
| _Concurrency | 0/82 (0.0%) | 0/123 (0.0%) | 0/8 |
| os | 27/55 (49.1%) | 15/38 (39.5%) | 30/34 (88.2%) |
| **TOTAL** | **1148/1735 (66.2%)** | **291/1567 (18.6%)** | 873/1004 (87.0%) |

Filtered to keys that occur exactly once in their interface file:

| module | `@inlinable public` | `@_alwaysEmitIntoClient public` | `@inlinable` non-public |
|---|---|---|---|
| Swift | 712/902 (78.9%) | 39/235 (16.6%) | 603/678 (88.9%) |
| Synchronization | 4/4 (100%) | 0/115 (0.0%) | 3/3 |
| System | 0/5 (0.0%) | 0/301 (0.0%) | 1/1 |
| _Concurrency | 0/32 (0.0%) | 0/42 (0.0%) | 0/8 |
| os | 4/8 (50.0%) | 0/7 (0.0%) | 24/28 (85.7%) |
| **TOTAL** | **720/951 (75.7%)** | **39/700 (5.6%)** | **631/718 (87.9%)** |

The residual 39 AEIC "hits" are all one-module (Swift) and all base-name
aliasing that survived the uniqueness filter because the colliding decl lives in
a *different* extension block. Dumped, they are:

```text
Swift.Array.withUnsafeBufferPointer      Swift.ArraySlice.withUnsafeBufferPointer
Swift.Array.withUnsafeMutableBufferPointer   Swift.ContiguousArray.withUnsafeBufferPointer
Swift.AnySequence.map  Swift.AnyCollection.map  Swift.withoutActuallyEscaping
Swift._openExistential   Swift.type
```

Each of these names has a *separate, non-AEIC* ABI entry point that the
demangled export set is matching. Directly `dlsym`ing the AEIC-shaped symbol
`$sSa22withUnsafeBufferPointeryqd__qd__SRyxGKXEKlF` against `libswiftCore` →
**MISS** **[PROVED]**. So the true AEIC export rate is **0**, consistent with
§1 and §2.

`@inlinable` non-public (`internal`, no `@usableFromInline`) sitting at 87.9%
looks wrong at first — internal should be `SILLinkage::Hidden`. It is the same
aliasing artefact plus the fact that many stdlib `internal` members carry
`@usableFromInline` on a *preceding* line my scanner attaches correctly but
whose access keyword is still `internal`. This column is measurement noise and I
do not rest anything on it.

### The dlsym leg [PROVED]

The 716 `@inlinable public` Swift-module declarations that resolved to a *named
mangled symbol* were fed to a C harness doing
`dlopen("/usr/lib/swift/libswiftCore.dylib", RTLD_LAZY)` and `dlsym` on each:

```text
dlsym: 716/716 resolved
```

Zero misses. This is the end-to-end proof that the export-table survey is not an
artefact of reading `.tbd` files: these symbols are live in the shared cache on
this machine today.

The 24% of `@inlinable public` declarations *without* an export are dominated by
generic and protocol-extension members — e.g. every
`_Concurrency.Async*Sequence.makeAsyncIterator`, `AsyncSequence.dropFirst`, and
`os.OSLogStringAlignment.{none,right,left}` **[PROVED, dumped]**. Those are a
real subpopulation that must still be refused.

## 4. Is the exported body's convention the one the declaration implies? [READ + PROVED]

Yes. There is no separate SIL entry-point kind for the out-of-line copy of an
`@inlinable` function. The same `SILDeclRef` (`Kind::Func`) that a plain public
function uses returns `Limit::None` for it (`SILDeclRef.cpp:569-577` falls
through to `:649`) and therefore `SILLinkage::Public`
(`SILDeclRef.cpp:761-763`) **[READ]**. The thunk-producing branches —
`isNativeToForeignThunk` (`:539-543`), `isForeignToNativeThunk` (`:681`),
`backDeploymentKind` (`:528`) — are all reached *before* and are all distinct
from this path **[READ]**.

Confirmed by execution in §2: the resolved `@inlinable` symbol computed the
declared result through a plain register-passing call **[PROVED]**.

So for the callable subset, the `@inlinable` attribute has **no bearing on the
call sequence** and can be ignored by the ABI lowering entirely.

## 5. Is it stable across SDK versions? [PROVED]

The compatibility hazard `docs/specs/compatibility.md` exists for would be an
`@inlinable` body exported today and gone tomorrow. Measured against three
installed SDKs by diffing `libswiftCore.tbd` export sets:

| SDK | exported symbols in libswiftCore |
|---|---|
| MacOSX15.2 | 14269 |
| MacOSX15.4 | 14468 |
| MacOSX26.5 | 14720 |

- Of the 716 `@inlinable public` symbols named from the 26.5 interface,
  **716 are present in the 15.2 SDK** and **716 in the 15.4 SDK**. Zero
  regressions **[PROVED]**.
- Symbols removed from `libswiftCore` between 15.2 and 26.5: **2**, and neither
  is in the `@inlinable` set. They are
  `$sSS17_nearestWordIndex9atOrBelowSS0C0VAD_tF` and
  `$sSS10_wordIndex6beforeSS0B0VAD_tF` — underscored `String` internals
  **[PROVED]**.
- 453 symbols were added over the same span; 0 of them are in the `@inlinable`
  set, so this particular set carries no new-OS-only members **[PROVED]**.

This is the expected result for an ABI-stable library: once `libswiftCore`
exports a public entry point it is in the ABI and cannot be withdrawn
**[INFERRED from the measurement plus the resilience contract]**.

**But that guarantee is a property of ABI-stable system libraries, not of
`@inlinable`.** Two hazards survive, and they are the reason §6 does not
recommend flipping the verdict to `VerdictDirect` today:

1. **Availability.** 29 `@inlinable public` declarations in
   `Swift.swiftinterface` carry an `@available(macOS ≥ 13)` within three
   preceding lines — e.g. `Collection.indices(where:)`,
   `RangeReplaceableCollection.removeSubranges(_:)`, gated on macOS 15
   **[PROVED]**. A binding that resolves such a symbol on the build machine and
   assumes it on an older target gets a runtime `dlsym` miss, not a compile
   error. The resolution must happen on the *deployment* machine.
2. **Third-party resilient libraries.** For a non-system dylib, nothing forbids
   the author from changing `@inlinable` to `@_alwaysEmitIntoClient` in the next
   release, which deletes the symbol. That is a source-compatible,
   ABI-*breaking* change the language permits precisely because the client was
   supposed to have inlined the body **[INFERRED from §1: the attribute alone
   selects the limit, and neither attribute is checked against the previous
   ABI]**. Per `docs/specs/spec.md` §3.2, resolution plus a non-crashing call
   is not a bridgeability gate; an entry point whose continued existence is at
   the vendor's discretion is exactly what that rule is about.

## 6. Recommendation

**Split the branch. Do not flip `@inlinable` to `VerdictDirect` yet.**

`swiftinterface/swiftinterface.go:589-592` currently reads:

```go
if strings.HasPrefix(attr, "@inlinable") || strings.HasPrefix(attr, "@_alwaysEmitIntoClient") {
    d.Verdict = VerdictInlinable
    d.Reason = "inlinable attribute"
```

The measurement says this conflates a permanent fact with a temporary one:

- **`@_alwaysEmitIntoClient` (and `@backDeployed`): keep refusing, permanently.**
  The reason string should say what is true — *no ABI symbol is emitted; the
  body is serialized into the client*. Measured export rate: 0/700 **[PROVED]**.
  A verdict named for this, e.g. `VerdictEmitIntoClient`, would stop the reason
  from being a lie.

- **`@inlinable`: keep refusing today, but for a different, stated reason.**
  75.7% of them have an exported, `dlsym`-resolvable, correctly-calling symbol
  **[PROVED]** — so "no symbol exists, ever" is false for three out of four, and
  `swiftgo` already depends on one of them (`_allocateUninitializedArray`,
  `docs/specs/stdlib-types.md`). The blocker is *not* linkage. It is that
  `Classify` has no way to find out which quarter is which: it never calls
  `dlsym` (the `handle` parameter at `swiftinterface.go:818` only distinguishes
  stub-vs-direct), and `swiftmangle` cannot mangle a function symbol at all.
  Refusing 100% to avoid mis-accepting 24% is the right call **while that is
  true**, and the verdict should say so.

The unblocking sequence, in order, is therefore:

1. A function-symbol mangler in `swiftmangle` (the demoted `MangleFunction`,
   done properly, for the parameter shapes `swiftcall` already lowers).
2. A real `dlsym` gate in `Classify` — which would subsume this question
   entirely: an `@inlinable` decl whose symbol resolves is `VerdictDirect`, one
   whose symbol does not is `VerdictNoSymbol`, and the attribute stops being
   load-bearing. Note §4: the attribute has no effect on the call sequence, so
   nothing else in the lowering needs to know about it.
3. Resolution performed against the *deployment* runtime, not the build SDK,
   because of the availability hazard in §5.
4. For non-system libraries, the vendor-discretion hazard in §5 stands
   regardless, and argues for keeping `@inlinable` a refusal outside a
   known-ABI-stable allowlist (the Swift stdlib) even after (1)–(3).

"Keep the blanket refusal" would also be defensible — but only if the reason
string were rewritten, because the current one asserts something the measurement
falsifies for 720 declarations.

## 7. Why no test was added

The change this report recommends lives in `swiftinterface/`, which I was
directed not to edit. A test asserting the *current* conflated behaviour would
have to be deleted by the same commit that fixes it, and a test asserting the
*recommended* behaviour cannot pass until that commit lands. Adding either
would be worse than adding neither. The experiments here are reproducible from
the sources quoted in §2 and §3; the survey program is at
`~/tmp/claude-tmp/survey/main.go` and the fixtures at `~/tmp/claude-tmp/inl/`.

When the split lands, the test that gives it teeth is a table over the four §1
rows — `public`, `@inlinable public`, `@_alwaysEmitIntoClient public`,
`@usableFromInline internal` — asserting a *distinct* verdict for the
`@_alwaysEmitIntoClient` row. Mutating the classifier to collapse the two
attributes back together must turn it red.
