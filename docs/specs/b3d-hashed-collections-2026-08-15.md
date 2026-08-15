# B3d — Dictionary and Set, including duplicate semantics

Date: 2026-08-15. Branch: `main-pi-session`. Parent commit: `6ffae6c`.

This slice measures Swift's two hashed collections at the ABI boundary, admits
them as parameters of a generated binding, and refuses by name everything it
did not measure.

Evidence tags: **[PROVED]** ran it, **[READ]** read it, **[INFERRED]** reasoned
to it.

## 1. What the ABI turned out to be

### 1.1 One integer word, and it is a bridge object

[PROVED] Disassembled a resilient probe built the way the fixture is
(`swiftc -emit-library -enable-library-evolution`), on macOS arm64:

```
_$s5probe9pMixPairsyS2i_SDyS2iGSitF:   // (Int, [Int: Int], Int) -> Int
    mov  x8, x0        // a
    mov  x0, x1        // the Dictionary
    str  x2, [sp,#0x10] // b
```

`a` is x0, the Dictionary is x1, `b` is x2. The collection spent exactly one
integer register. The same holds for `Set<Int>`.

This was checked rather than inferred from Array, as the slice brief required.
It happens to agree with Array, but the check is what makes it a measurement.

[PROVED] The word is **not** a plain heap object. A function that returns its
Dictionary parameter retains it with `swift_bridgeObjectRetain`, not
`swift_retain`:

```
_$s5probe10pEchoPairsySDySSSiGACF:
    bl   _swift_bridgeObjectRetain
```

The word is therefore tagged, and releasing it as an object reference would be
wrong. `swifthashed.Value.Close` runs the collection type's own destroy witness
instead, the same discipline `swiftstring.largeRelease` uses for a String.

[PROVED] The parameter convention is **+0 guaranteed**: `pCountPairs` neither
retains nor releases its Dictionary, and no Swift caller emits a retain/release
pair around the call.

### 1.2 Construction, and the trap nobody expects

Passing a Dictionary means being able to make one. [PROVED] Disassembling a
`-Onone` Swift caller of a dictionary literal gives the recipe:

| entry point | mangled symbol | arguments |
| --- | --- | --- |
| `Dictionary.init(dictionaryLiteral:)` | `$sSD17dictionaryLiteralSDyxq_Gx_q_td_tcfC` | x0 `Array<(Key, Value)>`, x1 Key metadata, x2 Value metadata, x3 `Key: Hashable` witness |
| `Set.init(arrayLiteral:)` | `$sSh12arrayLiteralShyxGxd_tcfC` | x0 `Array<Element>`, x1 Element metadata, x2 `Element: Hashable` witness |

[PROVED] Both **consume** the array: the Swift caller hands over the +1 array
`_finalizeUninitializedArray` returned and emits no release afterwards.

[PROVED] The surprise: `Dictionary.init(dictionaryLiteral:)` **traps** on a
repeated key. It does not replace the value.

```
Swift/Dictionary.swift:840: Fatal error: Dictionary literal contains duplicate keys
exit=133
```

That is a process kill, not an error a binding can return, so
`swifthashed.NewDictionary` screens for a repeated key in Go before the call
(`TestDuplicateKeyRefused`). In the generated bindings the screen is structural:
the Go parameter type is a `map`, which cannot hold a repeated key at all.

[PROVED] `Set.init(arrayLiteral:)` does the opposite — it silently drops an
element equal to one already present. `[1, 2, 2, 3]` has count 3.

### 1.3 Layout of the pair array

[PROVED] `(String, Int)` has stride 24: the String's two words at offsets 0 and
8, the Int at 16, with elements starting one 32-byte `swiftarray.Header` into
the buffer. `swifthashed` computes the offsets and then asserts the stride
against the runtime's own value-witness table rather than trusting the
arithmetic.

## 2. Hashing is seeded, and how the differential avoids it

Swift's `Hasher` is randomly seeded per process unless
`SWIFT_DETERMINISTIC_HASHING` is set. **That variable is not set anywhere in
this slice.** Setting it would stabilise the numbers by changing the thing
being measured.

The differential is order-free by construction, and the construction is
asserted rather than intended:

1. Every B3d fixture declaration returns a scalar or a String — a count, a
   single-key lookup, or a sum. None of those depends on iteration order.
2. A Dictionary or Set **result** is refused by name, so no generated case ever
   renders a collection. `TestB3dDifferentialIsOrderFree` walks every bound
   declaration and fails if any result shape is hashed; it also fails if no
   binding takes a hashed parameter, so it cannot pass vacuously.

## 3. Duplicate semantics

The slice is named for this and a test using only distinct keys would miss it.

| behaviour | measured by | control in the same test |
| --- | --- | --- |
| Set literal dedupes | `TestSetDeduplicates`: four equal elements give count 1, sum 7 | inserting a *new* element gives count 2 |
| Set insert of a present element is a no-op | `TestSetDeduplicates`: `b3dxInsertCount(s, 7) == 1` | `b3dxInsertCount(s, 8) == 2` |
| Dictionary assignment replaces | `TestDictionaryReplacesOnDuplicateKey`: re-inserting `"a"` leaves count 2 and value 99 | inserting a *new* key gives count 3 |
| Dictionary literal traps on a repeat | `TestDuplicateKeyRefused` (Go screens it) | — |

The generated differential carries the Set half too:
`sampleSet` repeats each row's first element, so every non-empty Set row asks
Swift what an equal element does to the count.
`TestB3dSetSamplesRepeatAnElement` fails if any row stops repeating, and fails
if no row reached it.

## 4. Reachability proof, per new branch

Three emitter branches are new: `shapeDictionary`, `shapeSet`, and
`emitHashedBuild`. The five steps, for each:

### shapeDictionary

1. **Accepted identity that enters it.**
   `swiftfixture..b3dxMixPairs:=Swift.Int#false:=[Swift.String : Swift.Int]#false:=Swift.Int#false->Swift.Int`
   (and eight others).
2. **Plan readback.** `TestB3dHashedPlan/Dictionary_between_two_Ints` reads the
   generated plan back and pins
   `{Reg:0,Count:1}, {Reg:1,Count:1}, {Reg:2,Count:1}`.
3. **Executed against Swift, value round trip.** The generated differential runs
   `b3dxMixPairs` on six argument rows and compares against Swift's own output;
   `swifthashed`'s `TestDictionaryRoundTrip` additionally builds a Dictionary in
   Go and reads each key's value back through Swift's hashing.
4. **Mutated, observed RED.**
   `TestB3dHashedMutationTeeth/Dictionary_takes_two_words_like_a_String`.
5. **Disabled, named gate fails.** Removing the branch makes `shapeOf` refuse
   `[Swift.String : Swift.Int]`, which drops nine accepted identities and makes
   `TestGenerateFixture`, `TestB0LedgerGate` and `TestB3dHashedPlan` fail by
   name.

### shapeSet

1. `swiftfixture..b3dxMixSet:=Swift.Int#false:=Swift.Set<Swift.Int>#false:=Swift.Int#false->Swift.Int` (and four others).
2. `TestB3dHashedPlan/Set_between_two_Ints`.
3. Differential rows for `b3dxCountSet`, `b3dxSumSet`, `b3dxInsertCount`,
   `b3dxCountTexts`, `b3dxMixSet`; plus `swifthashed`'s `TestSetRoundTrip`.
4. `TestB3dHashedMutationTeeth/Set_argument_reads_the_wrong_register`.
5. Same shape as above: `TestB3dHashedPlan` and `TestGenerateFixture` fail by
   name.

### emitHashedBuild (construction and the release it owes)

1. Every one of the fourteen accepted hashed identities.
2. The generated source reads back as
   `h0, err := swifthashed.NewSet(swifthashed.Int, e0)` followed by
   `defer func() { _ = h0.Close() }()`.
3. The differential executes it on every row; the collection Swift counts is
   the one Go built.
4. Two teeth: `owned_Dictionary_parameter_is_never_closed` and
   `owned_Set_parameter_is_never_closed`, and one for the element pass-through,
   `Set_builder_drops_elements_before_Swift_sees_them`.
5. Deleting the build makes the generated package fail to compile, which fails
   `TestGenerateFixture`.

**The trap B2v warned about, and how it was handled here.** The differential is
blind to ownership: every hashed binding returns the right count whether or not
it closes what it built. So a dropped release is *not* caught by the value
comparison. The generated package now emits its own
`TestHashedOwnershipBalance`, a block-count gate with a deliberately leaking
control, and `runMutationTeeth` runs the whole generated package rather than one
test in it — which is why the two release teeth go red.

**One tooth the brief asked for that is not expressible, stated plainly.**
"Treat a duplicate-key insert as an append so the count is wrong" cannot be a
mutation of generated Go, because neither the dedupe nor the replace happens in
Go: the standard library does both. The nearest expressible mutation is
`Set_builder_drops_elements_before_Swift_sees_them`, which pins that Go hands
every element over rather than filtering first. The duplicate behaviour itself
is pinned directly in `swifthashed` (section 3), each case with a control that
moves.

"Read a Set's count from a Dictionary's offset" is likewise not expressible:
there are no offsets. A hashed collection is one word, and the analogous
mistake — reading it from the wrong register — is
`Set_argument_reads_the_wrong_register`.

## 5. Refusals, by name

| declaration | reason |
| --- | --- |
| `b3dxTakeDoubleKeys` | `dictionary key Swift.Double is not a measured key; Int and String are` |
| `b3dxTakeNestedPairs` | `unmeasured: unmeasured: String parameter` |
| `b3dxTakeOptionalPairs` | `unmeasured: unmeasured: String parameter` |
| `b3dxEchoPairs` | `result type [Swift.String : Swift.Int] is a hashed collection; reading one back means decoding native storage whose bucket order comes from the per-process hash seed` |
| `b3dxEchoSet` | same, for `Swift.Set<Swift.Int>` |

All five are pinned in `TestB3dHashedRefusals`.

**Scope narrowed, and said so.** The brief asked for "passing and returning".
Returning is **refused**, not implemented. Reading a Dictionary back means
decoding `__RawDictionaryStorage`: an occupancy bitmap plus keys laid out in
bucket order, where the bucket comes from the per-process seed. A reader built
against one run's layout is not built against the next one's. Shipping one on
the strength of a green local run is exactly the failure mode this project
exists to avoid, so the result is refused by name and the refusal is gated.

## 6. Ledger movement

Adding seventeen fixture declarations moved the denominator. Disclosed in full:

| | before (`6ffae6c`) | after |
| --- | --- | --- |
| total declarations | 300 | 317 |
| accepted | 114 | 130 |
| refused | 186 | 187 |
| reason buckets | 48 | 49 |

**Removed from acceptance: 0.** Acceptance remains a strict superset.

Sixteen identities were added. Twelve are the new `b3dx` declarations:
`b3dxCountPairs`, `b3dxCountIntPairs`, `b3dxValueForKey`, `b3dxTextForKey`,
`b3dxUpsertCount`, `b3dxUpsertValue`, `b3dxMixPairs`, `b3dxCountSet`,
`b3dxSumSet`, `b3dxCountTexts`, `b3dxInsertCount`, `b3dxMixSet`.

Four were already in the fixture and are admitted for the first time by this
slice's measurement:
`dictionaryLookup`, `setContains`, `g1mxCountPairs`, `g1mxCountSet`.

Two named refusal gates lost an entry each as a consequence, and both losses are
by measurement rather than by weakening:
`TestGenerateFixtureRefusals` no longer names `dictionaryLookup` and
`setContains`, and `TestB3bStringRefusals` no longer names `g1mxCountPairs`.
A comment stands where each was, naming the gate that now covers the ground.
B3b's own point — that a String inside a container it has not measured is
refused — is still carried by `b3dxTakeNestedPairs` and
`b3dxTakeOptionalPairs`.

The frozen ledger `swiftgen/testdata/swiftfixture.ledger.json` was regenerated
with `swiftgo ledger write`.

## 7. What landed

New package `swifthashed`:

- `swifthashed/swifthashed.go` — `ElemType`, the owned `Value`, `Close`.
  `Value.String` deliberately does not print the contents.
- `swifthashed/build_darwin_arm64.go` — the two literal initializers, the
  Hashable conformance lookup, the pair-array layout and its stride assertion.
- `swifthashed/build_unsupported.go` — a named refusal off darwin/arm64.
- `swifthashed/swifthashed_darwin_test.go` — thirteen cases, every one of which
  hands the collection to Swift.

Engine:

- `swiftgen/shape.go` — `shapeDictionary`, `shapeSet`, `hashedShape` and its
  element admission.
- `swiftgen/emit_shape.go` — `emitHashedBuild`, the argument, fallibility, and
  `emitHashedBalance`.
- `swiftgen/swiftgen.go` — the hashed-result refusal, order-free sample
  rendering, imports.
- `swiftinterface/swiftinterface.go` — `isMeasuredHashed` and
  `isHashedSpelling`, so a measured collection is no longer swept up by the
  coarse "mentions String" and "mentions Double" screens, and an unmeasured one
  is refused by the shape classifier's specific name rather than as a
  floating-point argument.
- `internal/fixture/fixture.swift` — seventeen declarations.

Gates added: `TestB3dHashedPlan`, `TestB3dHashedRefusals`,
`TestB3dDifferentialIsOrderFree`, `TestB3dSetSamplesRepeatAnElement`,
`TestB3dHashedMutationTeeth`, `TestB3dOrderFreeGateHasTeeth`, and the generated
`TestHashedOwnershipBalance`.
