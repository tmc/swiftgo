# T3 — key paths and subscripts

Slice T3. Two things a Swift API reaches storage through that are neither a
function call nor a property access: a **key path**, which is a reference-counted
class instance the runtime builds from a compiler-emitted pattern, and a
**subscript**, whose accessors are their own entry points with their own
argument order.

Both fail the same way when they are got wrong. A key path applied to the wrong
root returns a plausible integer. A subscript's setter entry called with the
getter's argument list returns a plausible integer *and writes one*. Neither
faults, which is this project's specification section 3.2.

Baseline: cfef6e7. Toolchain: `swiftc --version` reports
`Apple Swift version 6.3.3 (swiftlang-6.3.3.1.3 clang-2100.1.1.101)`,
`Target: arm64-apple-macosx26.0`. Host: darwin/arm64.

## What landed

* **`swiftkeypath`**, a new package. It builds a key path pattern in Go, hands
  it to `swift_getKeyPath`, reads through `swift_getAtKeyPath`, writes through
  `swift_setAtWritableKeyPath`, and owns the resulting object by retain and
  release rather than by a value witness destroy. Identity paths and one stored
  property of a struct root are measured; everything else is refused by name.
* **`swiftruntime.Type.FieldOffsets`**, which reads a struct's field-offset
  vector out of its metadata at run time. A key path's component carries a byte
  offset, and a resilient struct's layout is not knowable from its declaration.
* **`swiftmangle.MangleSubscript`** and `MangleSubscriptThunk`, gated against
  the compiler's own export table on twenty-three shapes.
* **`swiftinterface`** now *parses* `subscript`. Before this it named no keyword
  the declaration scan read, so a public subscript and every accessor line
  inside its braces were swallowed: neither accepted nor refused but invisible,
  and an invisible declaration cannot be counted, refused by name or disclosed.
* **`swiftinterface`** splits the one key-path refusal into three kinds — the
  general one, the erased one and the reference-writable one — and narrows the
  reason on all of them.
* **`swiftgen`** counts subscripts, gives each a stable identity, and names each
  refusal. It also drops the second spelling of the coroutine-accessor refusal
  (#62).
* **`internal/fixture/fixture.swift`** gained nine subscripts across seven
  nominals, a third key-path root whose field offsets are not the field index
  times eight, five compiler-emitted key paths used as calibration oracles, and
  one declaration per named refusal.

## The key path pattern, measured

[PROVED] `swift_getKeyPath(x0 = pattern, x1 = arguments)` returns the object.
The pattern is a four-byte-granular record whose pointer fields are signed
32-bit displacements from the address of the field itself:

```
+0   int32   displacement to an eight-byte writable instantiation cache
+4   int32   displacement to the generic environment, zero when there is none
+8   int32   displacement to the Root type's mangled name, low bit set
+12  int32   displacement to the Value type's mangled name, low bit set
+16  int32   displacement to the ObjC key-path string, zero when there is none
+20  uint32  buffer header: the trivial flag, then the component bytes
+24  uint32  the one component, absent for the identity path
```

The record is written down in `swiftkeypath/swiftkeypath.go` and it is
**calibrated, not trusted**. Every object this package builds is compared word
for word against the compiler's own key path for the same property:

```
$ go test -count=1 -run TestT3PairsExecuteAgainstTheCompiler -v ./swiftkeypath/
=== RUN   TestT3PairsExecuteAgainstTheCompiler
=== RUN   TestT3PairsExecuteAgainstTheCompiler/AccS1.a
=== RUN   TestT3PairsExecuteAgainstTheCompiler/AccS5.e
=== RUN   TestT3PairsExecuteAgainstTheCompiler/T3xPacked.hi
--- PASS: TestT3PairsExecuteAgainstTheCompiler (0.23s)
    --- PASS: TestT3PairsExecuteAgainstTheCompiler/AccS1.a (0.02s)
    --- PASS: TestT3PairsExecuteAgainstTheCompiler/AccS5.e (0.00s)
    --- PASS: TestT3PairsExecuteAgainstTheCompiler/T3xPacked.hi (0.00s)
```

[PROVED] The words compared are the class (word 0), the instantiated buffer
header (word 3) and the component (word 4). Word 2 is deliberately excluded: it
is the lazily computed Objective-C key-path string, which the compiler fills in
for the identity path and leaves as a sentinel otherwise, and it is not a fact
about the path.

[PROVED] The component header is `(tag << 24) | mutableFlag | byteOffset`, with
tag 1 for a struct stored property and the mutable flag at `0x00800000`. The
mutable flag is the `var`/`let` axis and not the key path class: a read-only
component and a writable one over the same property instantiate different
classes, which `TestT3WriteThroughAReadOnlyPathIsPrevented` asserts.

[PROVED, and it is why the record is not merely trusted] The cache word must be
eight-byte aligned. An earlier layout with the two mangled names in separate
small allocations produced
`Swift/UnsafeRawPointer.swift:1288: Fatal error: load from misaligned raw
pointer` from inside the runtime. The shipped `newPattern` lays the cache word,
the record and both names out in one eight-byte-aligned backing array.

## Three root/value pairs, and why three

The mandatory gate is two pairs whose layouts genuinely differ. There are three,
because two of them do not separate every way a component can be built wrongly.

| pair | root | root size | fields | property | offset | component | value |
|---|---|---|---|---|---|---|---|
| A | `swiftfixture.AccS1` | 8 | 1 | `a` | 0 | `0x01800000` | `Swift.Int` |
| B | `swiftfixture.AccS5` | 40 | 5 | `e` | 32 | `0x01800020` | `Swift.Int` |
| C | `swiftfixture.T3xPacked` | 16 | 3 | `hi` | 1 | `0x01800001` | `Swift.Bool` |

[PROVED] `TestT3PairsHaveDifferentLayouts` asserts the root size, the
stored-property count, the property's byte offset and the whole
component-header word are pairwise distinct, and reads the offset out of the
runtime's own field-offset vector rather than from the table.

Pair C exists for one reason. `AccS1` and `AccS5` have nothing but word-sized
fields, so for both of them the field index times eight *equals* the offset the
metadata reports: neither pair separates an offset read from the metadata from
an offset computed from the index. `T3xPacked` is two Bools and an Int, laid out
at 0, 1 and 8, and `hi` is at 1 where index times eight is 8. The mutation that
computes the offset is a RED only because of pair C — see the gates table.

### The fourth pair, and the hole three pairs left

[PROVED] Found by the blind re-derivation control, not by this slice. The three
pairs above run along a **diagonal**: two share a Value, none share a Root. A
pattern cache keyed on the Root alone therefore answers all three correctly, and
is wrong — the Root *and* the Value mangled names are both written into the
pattern, so a cache that forgets the Value hands back a pattern carrying
somebody else's Value.

Measured, in a `git archive HEAD` copy, never in the repo:

    null control                                 ok  5.971s
    swiftkeypath.go:244  key := rootName+"\x00"+valueName -> key := rootName
      go test ./swiftkeypath/                    ok  5.857s   GREEN
      go test ./...                              exit 0       GREEN

The shipped code was correct and no gate discriminated it. Three pairs on a
diagonal exercise nothing along the Value axis; separating it needs an **L** —
two entries sharing a Root.

| pair | root | property | offset | component | value |
|---|---|---|---|---|---|
| D | `swiftfixture.AccS1` | field 0 | 0 | `0x01800000` | `Swift.Bool` |

[PROVED] Pair D is pair A with one name changed, so the component word is
byte-identical and only the Value differs — which is what makes it the gate for
that axis and not for the component. It is a transposition (`AccS1.a` is an
`Int`), built and never applied; the runtime does not check, as
`TestT3TranspositionIsSilent` records. `TestT3PatternCacheSeparatesTheValueType`
asserts the two objects are distinct, their classes distinct, and their
components equal. Teeth: the mutation above, re-run with the gate present, is
RED — `=== RUN TestT3PatternCacheSeparatesTheValueType` /
`--- FAIL … (0.29s)`, built, not a `[build failed]`.

[PROVED] Each pair executes three ways: the object is calibrated against the
compiler's, the read is compared against Swift's own reader for the same
property *and* against Swift applying the same key path, and the write is
compared against Swift's own reader afterwards.

## Ownership is retain and release, not a destroy

A key path is a class instance. `Swift.KeyPath` and its subclasses are
stdlib-owned, so nothing in a fixture can attach a `deinit` to one and there is
no deinit witness to count. The instrument is `swift_retainCount`, and the
ledger is a delta.

[PROVED] For a pattern with **no captured arguments** — every pattern this
package builds — `swift_getKeyPath` instantiates **in place**: it writes the
object into the pattern's cache word and keeps a reference there. A fresh `Path` therefore
reads two, not one, and `Close` takes it back to two-minus-one. The floor is a
named, deterministic condition — how many times the pattern has been used, not
anything about the host — so RULE 4 does not apply, and the assertions are exact
deltas around a scope rather than absolute counts. The pattern cache is
package-level and permanent for exactly this reason: a per-Builder cache would
let the collector reach the `runtime.Pinner` while the Swift runtime still held
a reference into the pinned record.

[PROVED] The scope limit, which the first version of this document did not
state: the floor of two is a property of the patterns built here, not of
`swift_getKeyPath`. A pattern that captures arguments — a subscript index — is
**not** cached and is allocated fresh per call, so the caller holds the only
reference and the floor is zero. Two calls to `\Box[i]` with the same index
return distinct objects at count one, while `\Box.items` returns one cached
object; `AnyKeyPath.==` is the identity, never the pointer. This package builds
no argument-carrying pattern, so the ledger stands — but it stands on that
condition and not on a general property of the runtime.

[PROVED] The second half of the ledger is the value a read produced.
`swift_getAtKeyPath` returns it at +1, so a class-valued key path read that is
not destroyed leaks. The fixture's existing `DestroyTracker` counts it:

```
$ go test -count=1 -run TestT3OwnershipIsRetainRelease -v ./swiftkeypath/
=== RUN   TestT3OwnershipIsRetainRelease
=== RUN   TestT3OwnershipIsRetainRelease/balanced
=== RUN   TestT3OwnershipIsRetainRelease/leaked
--- PASS: TestT3OwnershipIsRetainRelease (0.00s)
    --- PASS: TestT3OwnershipIsRetainRelease/balanced (0.00s)
    --- PASS: TestT3OwnershipIsRetainRelease/leaked (0.00s)
```

The `leaked` subtest is the control that makes the balanced one evidence:
dropping the buffer without its destroy witness gives zero deinits over the
scope where a balanced run gives exactly one, and every answer the reads return
is the same either way.

## Subscripts: two entry points, two argument lists

[PROVED] A subscript accessor ends in `ci` and the accessor letter where a
property's ends in `v` and the letter, and what precedes it is a function type
rather than a property type. `TestMangleSubscriptAgainstCompiler` compares
twenty-three shapes against `nm -gU` on a freshly compiled module, keyed by what
`swift demangle` says each symbol names.

[PROVED] The argument label is load-bearing and it is the opposite of a
function's. A subscript index carries **no** argument label unless one is
written: `subscript(i: Int)` mangles `yS2icig` and `subscript(at i: Int)`
mangles `2atS2i_tcig`. Applying the function rule produces a well-formed symbol
that no image exports, which nothing but `dlsym` can catch —
`swiftinterface.parseIndices` exists for this and
`TestT3SubscriptSymbolsComeFromTheInterface` is its gate.

[PROVED] The getter takes the indices. The setter takes the **new value first**
and then the indices. The two lists are not a prefix of one another, they are
shifted, and reaching one entry through the other's plan is a wrong answer:

```
$ go test -count=1 -run TestT3SubscriptSetterCalledAsAGetter -v ./swiftgen/
=== RUN   TestT3SubscriptSetterCalledAsAGetter
    subscript_darwin_test.go:314: the setter entry called as a getter returned 7 where 170 was correct, and wrote 7 into a receiver holding 100
    subscript_darwin_test.go:329: the getter entry called as a setter returned 5100 and left the receiver at 100, where a correct set leaves 430
--- PASS: TestT3SubscriptSetterCalledAsAGetter (0.00s)
```

A getter that writes is the corrupting half; the number it returns is the silent
half. Every subscript answer in `TestT3SubscriptGetAndSetMatchSwift` is compared
against Swift's own answer for the same operands, never against a Go constant.

### What "indexed and keyed" means here

[PROVED] The axis is the **argument label**, because that is the axis the ABI
exposes. Array-backed and dictionary-backed storage produce letter-for-letter
the same accessor symbols and the same register shape, so gating those two as
"indexed" and "keyed" would be one case tested twice — the same defect class the
brief names as a refutation for the root/value pairs. The three subscripts gated
are the unlabelled one, the labelled one and the two-index one, and their
symbols differ.

## The coroutine refusal is driven by the interface, and it has to be

[PROVED] The export table cannot refuse a coroutine-only subscript, because
swiftc emits working ordinary getter and setter thunks around it. On the shipped
fixture:

```
$ nm -gU libswiftfixture.dylib | awk '{print $3}' | grep -E 'ci[gsMr]$' | sed 's/^_//' | sort
$s12swiftfixture10T3xCoroSubVyS2icig
$s12swiftfixture10T3xCoroSubVyS2iciM
$s12swiftfixture10T3xCoroSubVyS2icir
$s12swiftfixture10T3xCoroSubVyS2icis
…
```

`T3xCoroSub` declares only `_read` and `_modify`, and it still exports `cig` and
`cis`. So the sentence "a coroutine accessor cannot be called as an ordinary
function" is **false** about those two symbols and is not written anywhere in
this slice. `TestT3CoroutineSubscriptIsNotRefusedByItsSymbols` asserts that all
three resolve, which is the fact that removes the symbol table as a ground for
the refusal.

[PROVED] The only symbol-level discriminator is the read accessor, and it is not
what drives the refusal either:

```
$ nm -gU libswiftfixture.dylib | awk '{print $3}' | grep -E '(ci|v)r$' | sed 's/^_//'
$s12swiftfixture10T3xCoroSubVyS2icir
$s12swiftfixture7AccCoroV1rSivr
```

[PROVED] What drives it is the interface. A `.swiftinterface` prints `_read` and
`_modify` inside a coroutine subscript's braces and `get` and `set` inside an
ordinary one's, and `Parse` reads those lines into `Decl.Accessors` — the same
lines the property refusal has used since it was written. `Classify` answers
from that list and from nothing else: no name is matched and no symbol is
consulted. `TestT3SubscriptsAreParsed` asserts the accessor lists and
`TestT3SubscriptsAreClassified` asserts the verdicts.

The reason is worded to what was measured — that the interface declares no
ordinary accessor to bind — and the shipped string is
`coroutine accessor _read; the yield-once convention is unmeasured`, which is
the classifier's own and is now the only spelling of that fact anywhere (see
#62 below).

## Gates

Every tree mutation runs against a tar copy of the working tree (never
`git checkout --`), with the null control first, and the runner rejects
`[build failed]`, `[setup failed]`, `build constraints exclude`, typecheck
errors and `--- SKIP`, and requires `=== RUN <gate>`.

| # | mutation | file | gate | result | caught by |
|---|---|---|---|---|---|
| null | none | — | `go test ./swiftkeypath/` | GREEN (required before M1–M7) | — |
| M1 | root and value mangled names transposed in the pattern | `swiftkeypath/swiftkeypath.go` | `TestT3PairsExecuteAgainstTheCompiler` | RED | assertion |
| M2 | component's mutable flag dropped | same | `TestT3PairsExecuteAgainstTheCompiler` | RED | assertion |
| M3 | component's byte offset halved | same | `TestT3PairsExecuteAgainstTheCompiler` | RED | assertion |
| M4 | field offset computed from the index instead of read from the metadata | same | `TestT3PairsExecuteAgainstTheCompiler` | RED | assertion |
| M5 | key path's release dropped from `Close` | same | `TestT3OwnershipIsRetainRelease` | RED | assertion |
| M6 | value a read produced never marked initialized | same | `TestT3OwnershipIsRetainRelease` | RED | assertion |
| M7 | struct-root check dropped, admitting a class root | same | `TestT3Refusals` | RED | assertion |
| null | none | — | `go test ./swiftgen/` | GREEN (required before M8–M9) | — |
| M8 | getter and setter accessor letters exchanged | `swiftmangle/accessor.go` | `TestT3SubscriptGetAndSetMatchSwift` | RED | assertion |
| M9 | subscript's index labels read with the function rule | `swiftinterface/swiftinterface.go` | `TestT3SubscriptSymbolsComeFromTheInterface` | RED | assertion |
| null | none | — | `go test ./swiftinterface/` | GREEN (required before M10–M12) | — |
| M10 | coroutine accessors no longer refused | `swiftinterface/swiftinterface.go` | `TestT3SubscriptsAreClassified` | RED | assertion |
| M11 | subscript declaration no longer parsed | same | `TestT3SubscriptsAreParsed` | RED | assertion |
| M12 | the three key path refusals collapsed into one | same | `TestT3KeyPathReasonsAreSeparate` | RED | assertion |

M1 is the roadmap's root/value metadata swap, and it is the T2b discipline
applied twice over. Its two operands are one path's Root and Value, and they are
distinguishable in more than one field in every pair: `AccS5` against `Swift.Int`
differs in mangled name, in size (40 against 8) and in stored-property count (5
against 1), and `T3xPacked` against `Swift.Bool` differs in all three again. The
three pairs are in turn distinguishable from one another in four disjoint
respects — root size 8, 40, 16; stored-property count 1, 5, 3; byte offset 0,
32, 1; and the whole component-header word — so no transposition, within a path
or between two, can coincidentally agree. `TestT3TranspositionIsSilent` covers
the between-two case and asserts that it is silent: pair B's path applied to
pair A's value returns 444444 where 6001 was correct, with no fault.

M1 is caught by the class word, before any value is read, which is what keeps
the runtime from copying forty bytes into an eight-byte buffer during the
mutated run. Both pairs redden: the observed run reported `AccS1.a word 0
(class) = 0x1f4f28d38, the compiler's own key path has 0x1f4f290c0` and
`AccS5.e word 0 (class) = 0x1f4f29598, the compiler's own key path has
0x1f4f298f0`.

M2 and M3 are the roadmap's changed key-path component, in its two halves: the
flag and the offset.

M4 is the pair-C mutation. It is a RED only because `T3xPacked.hi` sits at
offset 1: against pairs A and B alone, index times eight and the metadata's
answer agree and the mutation would be invisible.

M8 is the roadmap's setter-as-getter, planted in shipped source rather than in a
test: exchanging the two accessor letters makes `MangleSubscript` hand back the
setter's symbol where the getter was asked for.

Every row is registered in `swiftgen/mutationmanifest_test.go`, which the
untagged suite checks: the tagged suite's case set must be exactly the recorded
set, each with its gate, its null control and an anchor found in the case.

## What the gates do NOT cover — RULE 5

* **Writing through a read-only key path is prevented, not caught.** The runtime
  does not check the component's mutable flag against the entry point: it jumps
  to the instantiated component's null setter, which is a crash and not a
  plausible answer. `Path.Set` refuses a read-only path before the runtime is
  reached, so the defect cannot be constructed from outside the package at all.
  `TestT3WriteThroughAReadOnlyPathIsPrevented` asserts the refusal, the read
  that still works, and that the two classes and the two component words differ.
  That is prevention, and it is not banked as a RED.
* **`Close` is idempotent; over-release is not prevented.** `Close` nils its
  handle, so a second call is a no-op, and `TestT3OwnershipIsRetainRelease`
  asserts that. The stronger claim this document made first — that the cache
  reference is a floor, so the object *cannot* be released to zero — is
  **false**. The cache reference is one more count, not a floor: driving the
  count 2 → 1 → 0 deallocates the object while the pattern's cache word still
  points at it, and the word is never cleared, so the next use of that literal
  faults. An off-by-one is a process-wide use-after-free, not a lost refcount.
  `Path.Object`, `Path.Retain` and `swiftruntime.Release` are all exported, so
  an external caller can construct it in one line. Prevention is not claimed.
* **A key path whose Value is a dependent member cannot be expressed here.**
  `Builder.Field` takes `swiftruntime.Type` metadata for the value, which is
  always concrete, so `KeyPath<H, H.Element>` has no representation to refuse.
  In the classifier it *is* refused, but by the generic rule and not by a
  key-path one — see "Disclosed limits".
* **Routing a coroutine accessor as an ordinary call was not executed.** The
  `…cir` entry point returns a continuation function pointer rather than a
  value, and driving it wrongly means handing the runtime an index where it
  expects a frame or an allocator. That is a fault this slice declined to
  provoke inside the test process. What is asserted instead is the pair of facts
  the refusal rests on: the ordinary thunks exist (so the symbol table cannot
  refuse it) and the interface declares no ordinary accessor (so the classifier
  can). M10 is the RED.
* **No declaration moved from refused to admitted.** See "Disclosed limits".

## Changed expectations

Nothing was deleted. Every item below is a checked-in expectation whose VALUE
changed, named here.

**Four statements of this document changed value after a blind re-derivation
control.** Named rather than silently rewritten:

1. *"the direct symbol does not exist"* for a non-final class subscript → the
   symbol exists as a local `t` symbol and is unexported. Witness:
   `nm -a libsp.dylib` on an `open class` with a subscript gives
   `t _$s2sp2ClCyS2icig` / `cis` / `ciM`, while `nm -gU` gives only `…Tj`. The
   tests were already right — they use `dlsym` and `nm -gU` — and are unchanged;
   the prose and one test comment overclaimed.
2. *"`swift_getKeyPath` instantiates in place"*, stated unconditionally → true
   only for patterns with no captured arguments.
3. *"double-releasing cannot be constructed"* → false in its reason and its
   scope; the cache reference is not a floor, and `Object`/`Retain`/`Release`
   are exported.
4. `swiftkeypath.go`'s `componentMutable` comment claimed a read-only path over
   a `var` instantiates to the same object as the writable one. This
   document's own `TestT3WriteThroughAReadOnlyPathIsPrevented` refutes it and
   passes; the shipped comment was stale.

The control itself: three agents re-derived key paths, subscripts and layout
from the compiler with this document, the `t3_*` tests, and the T3 git range
withheld; a fourth scored. All three self-reported uncontaminated and their
workspaces were checked. **Its limitation, which weakens it:** the agreed
control was the *other* arm re-deriving. This is a same-arm control — the agents
share this repo and its priors — so it is structurally poor at catching an
assumption held consistently across the arm, which is the correlated-error case
two arms exist to catch. The long list of agreements is therefore **not**
vindication; the subscript setter's shifted argument list, the most consequential
subscript claim here, was not independently derived and remains resting on this
document's own tests.

**`swiftgen/testdata/swiftfixture.ledger.json`.** Read from the file, with the
command the B0 record uses:

```
$ jq -r '"total=\(.total) accepted=\([.declarations[]|select(.verdict=="accepted")]|length) refused=\([.declarations[]|select(.verdict=="refused")]|length) reasons=\(.reason_histogram|length)"' swiftgen/testdata/swiftfixture.ledger.json
total=542 accepted=207 refused=335 reasons=78
```

At cfef6e7 the same command printed `total=481 accepted=185 refused=296
reasons=70`. The **accepted-identity set diff against cfef6e7 has zero
removals**, and so does the refused-identity set: 22 accepted identities and 39
refused identities were added, none disappeared, and no identity changed
verdict in either direction.

Two refusal reasons had their VALUE changed:

| old reason (count) | new reason (count) | declarations |
|---|---|---|
| `unsupported accessor _read` (1) | `accessor-coroutine: coroutine accessor _read; the yield-once convention is unmeasured` (2) | `swiftfixture.AccCoro.r._read,_modify`, and now `swiftfixture.T3xCoroSub.subscript(_: Swift.Int)->Swift.Int._read,_modify` |
| `key-path: key path parameter; its accessors are local symbols and the value is runtime-built` (1) | `key-path: key path parameter; the value is a runtime-built class instance no binding constructs` (5) | `swiftfixture..readKeyPath…`, and the four T3 key-path parameters |

Eight refusal reasons are new, each produced by a declaration of the fixture:

| count | reason |
|---|---|
| 5 | `key-path: key path result; the value is a runtime-built class instance no binding constructs` |
| 2 | `key-path: erased key path parameter; the root and value types are not in the type` |
| 1 | `key-path: reference-writable key path parameter; the class-root setter is unmeasured` |
| 5 | `subscript: subscript; its accessors are mangled and called, but no receiver is obtained` |
| 1 | `subscript: non-final class subscript; only the dispatch thunk is exported` |
| 1 | `subscript: subscript of a generic type; the nominal's metadata is a hidden argument that is not supplied` |
| 1 | `subscript: variadic subscript index; the callee takes one Array, not a word per index` |
| 1 | `generic-runtime: conformance requirement H : swiftfixture.T3xRooted; no witness table is acquired` |

Six existing reason counts rose, all from the members of the nine nominals T3
added: `deinitializer is not callable from Go` 10 → 12, `generic receiver
parent` 5 → 6, `non-final class property dispatch is unmeasured` 1 → 2, `not a
function; only functions are bound` 54 → 63, `receiver parent is not a resilient
struct` 42 → 43, `unsupported property type` 15 → 18.

**`swiftgen/swiftgen_darwin_test.go`.**

* `TestGenerateFixture`'s bound-name list gained the eight top-level T3 oracles
  (`T3xCoroGet`, `T3xIndexedGet`, `T3xIndexedSet`, `T3xKeyedGet`, `T3xKeyedSet`,
  `T3xPairGet`, `T3xPairSet`, `T3xReadOnlyGet`). Nothing was removed.
* `wantAccepted`, the receiver-member string, gained
  `T3xBox:property=v`, `T3xCoroSub:property=storage`, `T3xIndexed:property=base`,
  `T3xPacked:property=n`, `T3xReadOnlySub:property=base`,
  `T3xStringSub:property=base` and `T3xVariadicSub:property=base`.
* `wantIdentities` gained twenty-two entries: the stored property and the
  initializer of each of the seven T3 nominals that have both, and the eight
  oracle functions. Nothing was removed.
* `wantReceiverReasons` is the map whose two string values changed, as above,
  plus the four subscript reasons and the six raised counts.
* `{"readKeyPath", "key path parameter"}` in the refusal table still holds: the
  narrowed reason still begins with that phrase, so the assertion is satisfied
  rather than adjusted.

**`swiftgen/testdata/f0/f0-selection.json`.** The `ML-F0-1` scenario's frozen
CoreML facts moved because CoreML's own `.swiftinterface` declares subscripts
that the parser could not see before:

* `module_total` 383 → 406.
* the closure entry for
  `CoreML.ext:MLMultiArray.init(shape:dataType:strides:)`, index 247 → 266.
* the closure entry for `CoreML.ext:MLModel.prediction(fromFeatures:options:)`,
  index 378 → 401.

[PROVED] The delta is exactly the subscripts and nothing else. `grep -c
subscript` on the pinned SDK's CoreML interface prints 23, and 383 + 23 = 406.
`CK-F0-1` (CryptoKit) is unchanged at `module_total` 527 with every closure
index the same, and `grep -c subscript` on its interface prints 0: that is the
control.

**`swiftmangle/symbol.go`.** The doc comment cited
`TestMangleSignaturesAgainstCompiler`, which greps to nothing anywhere in the
repository. It now cites `TestG1mSignaturesAgainstCompiler`, which exists at
`swiftmangle/compiler_signatures_darwin_test.go:160`.

## Disclosed limits

Every Swift shape below is refused, and every refusal string naming one is
produced by an input a shipped test supplies. The one bullet that is not about a
Swift shape — three encoding invariants with no reachable input — says so.

**Key paths.**

* *A key path argument or result in a generated binding.* `swiftkeypath` builds
  and owns one; `swiftgen` neither produces nor accepts one. The generated
  surface for a key-path parameter — a Go type wrapping `swiftkeypath.Path`, and
  a producer the differential can call — is a separate slice, and it is the
  reason **no declaration moved from refused to admitted in this slice**. The
  refusal is `key path parameter; the value is a runtime-built class instance no
  binding constructs`, produced by `readKeyPath`, `t3xApplyS1`, `t3xApplyS5`,
  `t3xWriteS5` and `t3xApplyPacked`; the result form is produced by the five
  `t3xKeyPath*` oracles.
* *Erased key paths.* `AnyKeyPath` and `PartialKeyPath` carry neither root nor
  value in their own type. Refusal: `erased key path parameter; the root and
  value types are not in the type`, produced by `t3xPartialKeyPath` and
  `t3xAnyKeyPath`.
* *`ReferenceWritableKeyPath` over a class root.* The reference setter takes the
  reference rather than the storage; the two setters have the same register
  shape and differ only in indirection level, so choosing wrongly writes through
  the wrong one with no diagnostic. Refused in the classifier as
  `reference-writable key path parameter; the class-root setter is unmeasured`,
  produced by `t3xRefWritableKeyPath`, and in the Go package as
  `swiftkeypath: swiftfixture.T3xBox is a class root; only a struct root's
  stored property is measured`, produced by `TestT3Refusals`.
* *A key path whose Value is a dependent member (task #65).* Real, and refused —
  but by the generic rule, which runs first: `t3xDependentKeyPath` carries
  `generic-runtime: conformance requirement H : swiftfixture.T3xRooted; no
  witness table is acquired`. There is deliberately no separate dependent-member
  key-path string, because no input in the fixture would produce one: a
  dependent member needs a type parameter in scope, and a declaration with one
  is answered earlier. In the Go package the shape cannot be expressed at all.
* *Computed and subscript key-path components.* Not built. A computed
  component's payload is a getter function pointer the runtime calls back into,
  which is the inbound-trampoline shape the x27 hazard belongs to; staying on
  stored-property components is what keeps this slice outbound-only. There is no
  refusal string for it because `swiftkeypath` has no API that names one — the
  only constructors are `Identity` and `Field`.
* *A non-struct root.* Refused as `swiftkeypath: swiftfixture.SimpleEnum is a
  enum root; only a struct root's stored property is measured`.
* *`swiftkeypath` also carries guards that no input reaches, and none of them is
  claimed as a refusal.* They are of two kinds. Four are encoding invariants: an
  offset past the component payload's `0x7fffff` bound, a pattern field further
  than a 32-bit displacement can reach, an odd displacement the tag bit would
  corrupt, and a type libswiftCore will not spell a mangled name for. The rest
  wrap a `swiftcall.Invoke` or a `swift_getKeyPath` that cannot fail for the
  arguments this package passes. None names a Swift shape; each stays because
  removing it would let a wrong pattern reach the runtime — an offset that
  overflowed into the component's tag byte is a wrong component and not a fault.
  Every error string that *does* name a shape, and every one an external caller
  can provoke, is produced by `TestT3Refusals`: it holds fourteen of them to
  their exact text.
* *"A resilient root whose offsets are not readable" is not shipped as a
  refusal.* `AccS1`, `AccS5` and `T3xPacked` are all resilient and all three
  field-offset vectors read back at run time. A refusal no input can produce is
  worse than none, so the string does not exist. What is refused instead is the
  case that does exist: a root that is not a struct.

**Subscripts.**

* *Every subscript is refused, and by the receiver.* `swiftmangle` names the
  accessor symbols and `swiftcall` calls them against Swift's own oracles, but a
  subscript is a member and nothing here obtains a receiver for one: a generated
  package binds top-level functions and a curated set of receiver types, and a
  subscript is in neither. That gap is pre-existing and is not a fact about
  subscripts. Refusal: `subscript; its accessors are mangled and called, but no
  receiver is obtained`, produced by five fixture subscripts.
* *Coroutine-only subscripts.* `coroutine accessor _read; the yield-once
  convention is unmeasured`, produced by `T3xCoroSub`'s subscript.
* *Non-final class subscripts.* Only the dispatch thunk is exported. The direct
  symbol is **not absent** — `nm -a` finds it as a local `t` symbol — it is
  unexported, so it is unreachable, which is what
  `TestT3NonFinalClassSubscriptHasOnlyAThunk` asserts by resolving both. Refusal: `non-final class subscript; only the
  dispatch thunk is exported`, produced by `T3xOpenSub`.
* *Subscripts of a generic nominal.* Refusal: `subscript of a generic type; the
  nominal's metadata is a hidden argument that is not supplied`, produced by
  `T3xGenSub`.
* *Variadic indices.* Refused twice, and deliberately: in the classifier as
  `variadic subscript index; the callee takes one Array, not a word per index`
  (produced by `T3xVariadicSub`), and in the mangler as `mangle subscript
  swiftfixture.T3xVariadicSub: variadic index "Swift.Int..."; the callee takes
  one Array, not a word per index`, which
  `TestT3SubscriptSymbolsComeFromTheInterface` logs when it reaches that
  declaration. The mangler could name the symbol — `yS2id_tcig` exists — and
  refuses anyway, because naming an entry point nothing can fill is the worse
  answer.
* *A String index is **not** refused.* `T3xStringSub`'s index is a bare
  `Swift.String`, which `swiftstring` measures, so the stdlib rule does not fire
  and the subscript is refused for its receiver like any other. Stated here
  because "keyed means a String key" is the natural guess and it is wrong twice
  over.

**Not disclosed as a limit, because it is not one.** Array-backed versus
dictionary-backed storage is invisible at this boundary: both produce
letter-for-letter the same accessor symbols and the same register shape. It was
not gated as an axis and must not be described as one.

## Fixed in passing

* **#62.** `swiftgen/swiftgen.go`'s `receiverRefusal` composed a second spelling
  of the coroutine-accessor fact — `unsupported accessor _read` — beside the
  classifier's. It now defers to `verdictReason`, so one fact has one string.
  The subscript branch of the same function does the same.
* **`swiftmangle/symbol.go:28`** cited a test that does not exist. Fixed above.

Not fixed, and left alone deliberately: **#61** (inverse and marker constraints
named as conformance requirements) and **#66** (`headerName` truncating
multi-parameter generic nominals) are outside this slice's change and neither
was papered over.

## Release commands

Both were run on the tree being shipped, in that order, back to back. The host
was **not** idle: an unrelated code generator belonging to another project was
running throughout, and `uptime` reported a one-minute load average of 16.91 at
the start of the first command and 15.43 between the two.

```
$ go test -count=1 ./...
?   	github.com/tmc/swiftgo/cmd/swiftcensus	[no test files]
ok  	github.com/tmc/swiftgo/cmd/swiftgo	2.003s
?   	github.com/tmc/swiftgo/example/swiftuicounter	[no test files]
ok  	github.com/tmc/swiftgo/internal/census	2.855s
ok  	github.com/tmc/swiftgo/internal/cgofreeprobe	6.618s
ok  	github.com/tmc/swiftgo/internal/dl	1.878s
ok  	github.com/tmc/swiftgo/internal/objcblock	6.083s
ok  	github.com/tmc/swiftgo/internal/swiftuiprobe	1.912s
ok  	github.com/tmc/swiftgo/internal/swiftuiprobe/v2gen	2.112s
ok  	github.com/tmc/swiftgo/swiftarray	145.905s
ok  	github.com/tmc/swiftgo/swiftcall	35.245s
ok  	github.com/tmc/swiftgo/swiftclosure	17.264s
ok  	github.com/tmc/swiftgo/swiftexistential	12.131s
ok  	github.com/tmc/swiftgo/swiftgen	32.665s
ok  	github.com/tmc/swiftgo/swifthashed	12.300s
ok  	github.com/tmc/swiftgo/swiftinterface	4.090s
ok  	github.com/tmc/swiftgo/swiftkeypath	12.921s
ok  	github.com/tmc/swiftgo/swiftmangle	43.544s
ok  	github.com/tmc/swiftgo/swiftopaque	11.561s
ok  	github.com/tmc/swiftgo/swiftruntime	27.893s
ok  	github.com/tmc/swiftgo/swiftstring	13.365s
ok  	github.com/tmc/swiftgo/swiftui	6.432s
```

The run reported exit status 0.

```
$ go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/
ok  	github.com/tmc/swiftgo/swiftgen	1140.707s
```

A Go build tag adds files, so the tagged run is a strict superset of the
ordinary one: it rebuilds every untagged test in `./swiftgen/` as well.
`swiftgen/mutationmanifest_test.go` records one hundred and thirty-one mutation
cases across the whole suite, twelve of them T3's, and the untagged run proves
the recorded set is exactly the set on disk.

[RANGE, not PROVED — RULE 4] `TestHashedOwnershipBalance` in `./swifthashed/`
asserts that a balanced loop grows the heap by fewer than 500 blocks. It is
known to be host-load sensitive, pre-existing, and has been observed failing
under concurrent load on this host and passing in isolation. It **passed** in
the run above, at a one-minute load average of 16.91 with `./swifthashed/`
completing in 12.300s. That is a result under that condition, not an
unconditional property, and a future run that reddens it should be repeated in
isolation before it is read as a regression.
