# B3e — Swift variadics through Array

Date: 2026-08-15. Branch: `main-pi-session`. Base: `eebc88e`.

A Swift variadic parameter is not a C variadic. The question this slice had to
answer is whether the Array that Swift builds at the call site can be built
from Go instead and handed to the same symbol. It can. The answer is GREEN,
and the interesting part of it is the mangling rather than the ABI.

## 1. What was measured

Everything here is darwin/arm64.

### The callee's ABI is the Array's, proved by the compiler merging the bodies

[PROVED] A probe module built with `swiftc -emit-library -O -module-name
swiftfixture -target arm64-apple-macos26.0` declares both
`b3exSumVariadic(_ xs: Int...)` and `b3exSumArray(_ xs: [Int])` with identical
bodies. `otool -tv` shows one function body and two branches into it:

```
_$s12swiftfixture12b3exSumArrayySiSaySiGF:
    b _$s12swiftfixture15b3exSumVariadicyS2id_tFTm
_$s12swiftfixture15b3exSumVariadicyS2id_tF:
    b _$s12swiftfixture12b3exSumArrayySiSaySiGF
```

The optimizer merges two functions only when their lowered signatures agree.
An Array parameter and a variadic of the same element are the same one
integer-register argument, so a variadic is called by building the Array.

[PROVED] The merged body is the Array body B3c measured: the count is read at
`[x0, #0x10]` and the elements are based at `x0 + 0x20`. Nothing about a
variadic changes the buffer.

[PROVED] `b3exMixVariadic(_ a: Int, _ xs: Int..., tail b: Int)` disassembles
with `a` in x0, the Array word in x1 and `b` in x2. A variadic occupies exactly
one integer register, and the argument after it is the next one.

### The mangling is where a variadic differs, and it is checked against nm

[PROVED] `swiftmangle`'s compiler oracle — compile a fixture, read `nm -gU`,
require string equality — now covers three variadic shapes:

| declaration | symbol |
| --- | --- |
| `variadicInts(_ xs: Int...) -> Int` | `$s2mp12variadicIntsyS2id_tF` |
| `variadicLabelled(values xs: Int...) -> Int` | `$s2mp16variadicLabelled6valuesS2id_tF` |
| `variadicMixed(_ a: Int, _ xs: Int..., tail b: Int) -> Int` | `$s2mp13variadicMixed__4tailS2i_SidSitF` |

Two rules fall out and are implemented in `appendSignature`:

1. The element type is written and then marked with `d`, the tuple element's
   variadic marker. `Int...` is `Sid`; `[Int]` is `SaySiG`. **They are
   different symbols naming different declarations.**
2. A variadic parameter is a one-element tuple whatever its label is. A lone
   wildcard-labelled `Int` parameter is bare (`yS2i`), a lone wildcard-labelled
   `Int...` is not (`yS2id_t`).

[PROVED] `swiftgen.TestB3eVariadicSymbolIsNotTheArraySymbol` puts both spellings
to the fixture image's own resolver:
`$s12swiftfixture16b3exFoldVariadicyS2id_tF` resolves and
`$s12swiftfixture16b3exFoldVariadicySiSaySiGF` does not. Lowering a variadic as
an Array is a resolve failure, not a silent call to the wrong declaration —
which is why the symbol probe stays the gate of record.

### Ownership is the Array's, unchanged

[PROVED] The merged body contains no retain and no release of x0. A variadic
parameter is +0 guaranteed, exactly as an Array parameter is, so the frame that
built the buffer owes the release. The generated bindings release it, and
dropping that release is one of the teeth.

## 2. What landed

- `swiftmangle.VariadicElement` and variadic support in `appendSignature`. The
  ellipsis is a parameter's property, not a type's — there is no type
  `Int...` — so the helper is called on parameter spellings only.
- `swiftinterface`: a variadic is admitted exactly when an Array of the same
  element is. `variadicElement` reads the spelling and `variadicElementReason`
  defers to `arrayElementReason`, so the refusal names the element:
  `unmeasured: variadic of Swift.UInt8, which Swift passes as an Array: Array
  of Swift.UInt8 parameter; the measured elements are Int, Int64, Double and
  Float`. An ellipsis anywhere but at the end of a spelling keeps the old blunt
  refusal.
- `swiftgen`: `shapeOf` routes a variadic through `arrayShape` and marks the
  shape `variadic`. The lowering, the plan, the argument construction and the
  release are the Array's, byte for byte. What the flag changes is the Swift
  side of the differential: a variadic takes its elements loose, `f(1, 2, 3)`,
  and an empty one is written by leaving the argument out — including between
  two other arguments, where `f(3, tail: 17)` is the only spelling that
  compiles.
- `internal/fixture/fixture.swift`: six declarations. `b3exFoldVariadic`,
  `b3exFoldLabelled`, `b3exMixVariadic` and `b3exEchoVariadic` are bound;
  `b3exCountBytes` (`UInt8...`) and `b3exJoinVariadic` (`String...`) are
  refused by element. The folds are order-sensitive (`t = t*1000003 + x`)
  because a sum agrees with itself reversed and would make a tooth that cannot
  bite.

Element types admitted: Int, Int64, Double, Float — B3c's set, unchanged.
B3e adds no element and removes none.

## 3. Reachability, five steps

| step | variadic argument | variadic with an Array result |
| --- | --- | --- |
| 1. accepted identity | `swiftfixture..b3exFoldVariadic:=Swift.Int...#false->Swift.Int` | `swiftfixture..b3exEchoVariadic:=Swift.Int...#false->[Swift.Int]` |
| 2. symbol readback | `TestB3eVariadicPlan` pins the symbol and one integer register per case; `TestB3eVariadicSymbolIsNotTheArraySymbol` puts both manglings to dlsym | same |
| 3. value round trip | the generated `TestDifferential`, rows of 0–3 elements through all five variadic bindings, Swift calling the same declarations with loose elements | same, `b3exEchoVariadic` returning the Array at +1 |
| 4. mutate, observe RED | `TestB3eVariadicMutationTeeth`, four cases, §4 | shares the reversed-order and dropped-release cases |
| 5. delete the branch | run this session on two scratch copies, §5a | same deletion |

The compiler oracle in `swiftmangle` is the step-2 evidence for the mangling,
and it is string equality against `nm -gU`, never a demangler.

### 5a. Step 5, verbatim

Two deletions, each on a scratch copy of the working tree, each with a null
control run first in an unmutated copy of the same tree.

```
--- NULL CONTROL (unmutated copy, same gates the two deletions are read on) ---
$ go test -count=1 -run 'TestB3eVariadicPlan|TestB3eVariadicSymbolIsNotTheArraySymbol|TestB0LedgerGate|TestGenerateFixture$' ./swiftgen/
ok  	github.com/tmc/swiftgo/swiftgen	20.763s
```

Deleting the `swiftmangle.VariadicElement` hook from `shapeOf`:

```
--- FAIL: TestB3eVariadicPlan (0.03s)
    --- FAIL: .../a_lone_variadic_takes_one_integer_register
        B3exFoldVariadic was not bound
    --- FAIL: .../a_labelled_variadic_is_the_same_shape
        B3exFoldLabelled was not bound
    --- FAIL: .../a_variadic_between_two_scalars_does_not_move_them
        B3exMixVariadic was not bound
    --- FAIL: .../a_variadic_argument_with_an_Array_result
        B3exEchoVariadic was not bound
    --- FAIL: .../the_B0_variadic_is_bound
        VariadicSum was not bound
--- FAIL: TestB0LedgerGate (0.03s)
    B0 ledger gate RED: index 245
      "swiftfixture..variadicSum:=Swift.Int...#false->Swift.Int":
      verdict "refused" != ledger "accepted"
```

Deleting the `s.raw("d")` from `appendSignature`, which is the whole of the
variadic mangling:

```
--- FAIL: TestMangleFuncAgainstCompiler/variadicInts
    MangleFunc = "$s2mp12variadicIntsyS2i_tF"
           want "$s2mp12variadicIntsyS2id_tF" (from the export table)
--- FAIL: TestMangleFuncAgainstCompiler/variadicLabelled
    MangleFunc = "$s2mp16variadicLabelled6valuesS2i_tF"
           want "$s2mp16variadicLabelled6valuesS2id_tF" (from the export table)
--- FAIL: TestMangleFuncAgainstCompiler/variadicMixed
    MangleFunc = "$s2mp13variadicMixed__4tailS2i_S2itF"
           want "$s2mp13variadicMixed__4tailS2i_SidSitF" (from the export table)
--- FAIL: TestMangleVariadicIsNotArray
    variadic = "$s2mp1fyS2i_tF", want "$s2mp1fyS2id_tF"
```

Both deletions are compile-clean: `go build ./...` succeeds in each scratch
copy, so the failures above are assertions, not build errors [PROVED].

## 4. Teeth

`swiftgen/variadic_teeth_darwin_test.go`, through the hardened `runMutationTeeth`:
null control first, mutation applied to a scratch copy, read back off disk, and
a failure before the differential starts rejected as a build error.

| mutation | outcome |
| --- | --- |
| the variadic's elements built in reverse order | caught by disagreement |
| the variadic's elements passed instead of its buffer (`Word()+32`) | caught by a fault during the run |
| the variadic counted as two registers (`b3exMixVariadic`'s tail moves to x4) | caught by disagreement |
| release of the variadic's buffer dropped | caught by disagreement, in `TestArrayOwnershipBalance` |

`swiftmangle` carries two more: `TestMangleVariadicIsNotArray` requires the two
manglings to differ and pins both, and `TestMangleVariadicElementIsChecked`
requires an element the encoder cannot write to be an error rather than a
symbol.

### A correction to the shared classifier, disclosed

`differentialDisagreed` matched `--- FAIL: TestDifferential` only. The dropped
release is invisible to the differential by construction and is caught by
`TestArrayOwnershipBalance`, so the tooth was being logged as "caught by a
fault" when a named assertion had in fact failed. Reproduced by hand on a
mutated copy — `--- FAIL: TestArrayOwnershipBalance`, everything else PASS —
and the predicate is now `--- FAIL: Test`. This affects the logging of B2, B3a,
B3b, B3c and B3d teeth alike, all of which get stronger labels, never weaker:
nothing that was credited is now rejected.

## 5. Ledger movement, disclosed

Regenerated with `swiftgo ledger write` from a fresh `conformance.json`.

|  | before (eebc88e) | after |
| --- | --- | --- |
| total declarations | 326 | 332 |
| accepted | 141 | 146 |
| refused | 185 | 186 |

Five identities that were refused are accepted now:

```
swiftfixture..variadicSum:=Swift.Int...#false->Swift.Int
swiftfixture..b3exFoldVariadic:=Swift.Int...#false->Swift.Int
swiftfixture..b3exFoldLabelled:values=Swift.Double...#false->Swift.Double
swiftfixture..b3exMixVariadic:=Swift.Int#false:=Swift.Int...#false:tail=Swift.Int#false->Swift.Int
swiftfixture..b3exEchoVariadic:=Swift.Int...#false->[Swift.Int]
```

[PROVED, set difference over the two ledgers, run this session] **0 declarations
removed, 0 accepted identities removed.** Acceptance is a strict superset.

## 6. Changed expectations, every one named

No checked-in case was deleted. Four changed value, and this is the list.

1. `swiftgen/swiftgen_darwin_test.go`, `TestGenerateFixtureRefusals`:
   `{"variadicSum", "variadic parameter"}` — variadicSum is bound now, so it
   cannot stay in a table of refusals. It appears instead in the same test's
   bound-name list as `VariadicSum` and in its accepted-identity list, and in
   the ledger. Two refusals took its place in the table,
   `{"b3exCountBytes", "variadic of Swift.UInt8"}` and
   `{"b3exJoinVariadic", "variadic of Swift.String"}`, so nothing about a
   refused variadic went unasserted.
2. `swiftgen/swiftgen_darwin_test.go`: the bound-name list gained
   `B3exEchoVariadic`, `B3exFoldLabelled`, `B3exFoldVariadic`,
   `B3exMixVariadic` and `VariadicSum`; the accepted-identity list gained the
   five identities above. Both lists were checked before and after: every
   entry present at the base is still present.
3. `swiftinterface/fuzz_test.go`, `TestNamesUnmeasured`: the case
   `{"[Swift.Int]", "Array sugar"}` becomes `{"[Swift.Int]", ""}`. This is a
   B3c debt rather than a B3e change — B3c made `[Swift.Int]` bindable and left
   the independent fuzz oracle claiming it was not, so `FuzzClassify`'s
   invariant was false for any input reaching that spelling and no seed
   happened to reach it. The oracle now answers "" for the four measured
   elements, in Array position and in variadic position alike, and the
   discriminating cases `{"[Swift.UInt8]", "Array sugar"}`,
   `{"Swift.Int...", ""}` and `{"Swift.Double...", ""}` were added beside it.
   `{"Swift.UInt8...", "a variadic parameter"}` is unchanged and still true.
4. `swiftgen/swiftgen_darwin_test.go`, `differentialDisagreed` — §4.

`swiftinterface/corpus_test.go` lost nothing:

```
diff <(git show eebc88e:swiftinterface/corpus_test.go | grep -o 'name: *"[^"]*"' | sort) \
     <(grep -o 'name: *"[^"]*"' swiftinterface/corpus_test.go | sort)
```

emits only `>` lines — `variadicCVarArg`, `variadicFloatArrayLiteral`,
`variadicIntArrayLiteral` and `variadicIntThenDefaulted`, added here — and no
`<` line. Both `variadicUInt8` and `variadicUInt32` keep `VerdictUnmeasured`,
for a reason that now names UInt8 and UInt32 rather than the ellipsis.

### `arrayResult`, answered rather than avoided

The case is unchanged at `VerdictUnmeasured`, and B3e is not what decides it.

```
public func appendTaggedBuffers(_ taggedBuffers: [CoreMedia.CMTaggedBuffer],
                                withPresentationTime: CoreMedia.CMTime) -> Swift.Bool
```

Two separate facts, kept apart:

- **An Array result is measured, and has been since B3c.** One integer word
  returned at +1, retained by the callee, released by the caller through the
  Array's destroy witness. `swiftfixture..g1mxEchoInts:=[Swift.Int]#false->[Swift.Int]`
  is bound and in the ledger, and B3e adds
  `swiftfixture..b3exEchoVariadic:=Swift.Int...#false->[Swift.Int]` beside it.
  So the answer to "is an Array RESULT measured after this work" is **yes, for
  a measured element** — and the Array-result emitter is exercised by a
  variadic argument too.
- **This declaration's result is not an Array.** It returns `Swift.Bool`. What
  is refused is its Array *parameter*, whose element is `CoreMedia.CMTaggedBuffer`:
  an element inside a buffer needs its stride to be part of its ABI, a
  `.swiftinterface` line does not say whether a nominal is frozen, and guessing
  lays the elements out at a spacing Swift does not read them at. That is
  B3c's refusal, restated by B3c's own §7, and B3e neither widens nor narrows
  the element set.

The comment on the case now says both of these, so the next reader does not
have to re-derive which half of the declaration the verdict is about.

## 7. What this slice did not do

- No new element type. `UInt8...`, the CoreMIDI shape that motivated the
  slice, is **still refused**, and it is worth being precise about why: not
  because it is a variadic — that is fixed — but because no `[UInt8]` buffer
  has been built and compared, and `swiftmangle.EncodeType` cannot write the
  element either. Unblocking it means measuring UInt8, and the other
  fixed-layout integer scalars, as Array elements: a stride from the value
  witness table, a buffer built and read back, and `EncodeType` extended. That
  is a small, well-shaped follow-on slice.
- Widen the SDK's variadic population much beyond the Int and Float cases
  counted in §7a. The remaining 150 declarations keep the verdict they had.
- `ArraySlice`, `ContiguousArray`, and a variadic of any nominal, frozen or
  not, remain refused for the reasons B3c gave.

## 7a. SDK impact, measured

An earlier draft of this document asserted that the slice changed no verdict in
the frozen SDK — that every variadic in MacOSX26.5.sdk was `CVarArg...`,
`UInt8...` or `UInt32...`. That was false and it was never measured. The
correction, with the commands.

The population. Every distinct `public` or `open` declaration in the frozen
SDK's Swift interfaces that carries an ellipsis parameter [PROVED]:

	cd /Library/Developer/CommandLineTools/SDKs/MacOSX26.5.sdk
	grep -rh '\.\.\.' . --include='*.swiftinterface' |
	  sed 's/^[[:space:]]*//' |
	  grep -E '^(@[^ ]+ )*(public|open)' |
	  grep -E '\.\.\.[,)]' | sort -u | wc -l
	     164

Of those, the ones whose element is a type B3c measured inside an Array
[PROVED]:

	grep -rhoE 'public [^)]*(Swift\.Int|Swift\.Float|Swift\.Double)\.\.\.' \
	  /Library/Developer/CommandLineTools/SDKs/MacOSX26.5.sdk \
	  --include='*.swiftinterface' | sort -u | wc -l
	      16

The blast radius. All 164 lines were run through `Parse` and `Classify` twice —
once in a worktree at eebc88e, once with this slice applied — and the two
verdict vectors diffed [PROVED]. **14 declarations flip, every one of them from
`unmeasured` to `direct`. The other 150 keep their verdict.** No declaration
moves in the other direction, and nothing that was bindable becomes refused.

	git worktree add $BASE eebc88e
	# cmd_measure reads one declaration per line, Parses each with
	# module "M", Classifies it, and prints "<verdict>\t<line>".
	(cd $BASE && go run ./cmd_measure variadic164.txt) > verdicts-base.txt
	go run ./cmd_measure variadic164.txt > verdicts-new.txt
	paste <(cut -f1 verdicts-base.txt) <(cut -f1 verdicts-new.txt) |
	  awk -F'\t' '$1!=$2' | sort | uniq -c
	      14 unmeasured	direct

The base column holds 77 `unmeasured` and no `direct`; the new column holds 63
`unmeasured` and 14 `direct`. Every other bucket — 38 `nodecl`, 29
`metatype-self`, 13 `generic`, 2 `inlinable`, and one each of `async`,
`emit-into-client`, `key-path`, `mutating-self`, `throws-unmeasured` — is
identical in both [PROVED].

The 14, verbatim, with the module each was copied from:

| Module | Line |
| --- | --- |
| Accelerate (`usr/lib/swift`) | `public init(arrayLiteral elements: Swift.Int...)` |
| RealityFoundation | `public init(arrayLiteral elements: Swift.Float...)` |
| TabularData | `public func summary(ofColumns columnIndices: Swift.Int...) -> TabularData.DataFrame` |
| CoreML | `public func all(alongAxes axes: Swift.Int..., keepRank: Swift.Bool = false) -> CoreML.MLTensor` |
| CoreML | `public func any(alongAxes axes: Swift.Int..., keepRank: Swift.Bool = false) -> CoreML.MLTensor` |
| CoreML | `public func sum(alongAxes axes: Swift.Int..., keepRank: Swift.Bool = false) -> CoreML.MLTensor` |
| CoreML | `public func mean(alongAxes axes: Swift.Int..., keepRank: Swift.Bool = false) -> CoreML.MLTensor` |
| CoreML | `public func min(alongAxes axes: Swift.Int..., keepRank: Swift.Bool = false) -> CoreML.MLTensor` |
| CoreML | `public func max(alongAxes axes: Swift.Int..., keepRank: Swift.Bool = false) -> CoreML.MLTensor` |
| CoreML | `public func product(alongAxes axes: Swift.Int..., keepRank: Swift.Bool = false) -> CoreML.MLTensor` |
| CoreML | `public func reversed(alongAxes axes: Swift.Int...) -> CoreML.MLTensor` |
| CoreML | `public func squeezingShape(at axes: Swift.Int...) -> CoreML.MLTensor` |
| CoreML | `public func expandingShape(at axes: Swift.Int...) -> CoreML.MLTensor` |
| CoreML | `public func transposed(permutation: Swift.Int...) -> CoreML.MLTensor` |

The gap between 16 grep hits and 14 flips is the two `subscript` forms —
`subscript(indices: Swift.Int...)` and `subscript(scalarAt indices:
Swift.Int...)`. `Parse` records no declaration for either, before or after, so
they cannot flip; subscripts are T3's, not B3e's [PROVED].

Three of the 14 are now checked in as corpus cases:
`variadicIntArrayLiteral`, `variadicFloatArrayLiteral` and
`variadicIntThenDefaulted`. A fourth case, `variadicCVarArg`, is added for the
refusal. All four are verbatim SDK lines and none carries `synthesized`, which
was measured the way the corpus header specifies [PROVED]:

	grep -lF -- "<input>" $(find $SDK -name '*.swiftinterface')

Each of the four matched at least one file: `Accelerate.swiftmodule`,
`RealityFoundation.swiftmodule`, `CoreML.swiftmodule` and
`_DarwinFoundation2.swiftmodule` respectively. This slice adds no synthesized
case and removes none: the count check in `TestCorpus` still reads
`wantSynthesized = 14`, unchanged from eebc88e. Nothing else about the table's
composition is asserted here; the header is the statement of record. That no
case was deleted is measured in §6.

A caveat this slice does not clear: a verdict of `direct` is a statement about
lowering, not a statement that these fourteen entry points have been called.
None of them has. Fourteen declarations became eligible for binding; the
measurement that makes any one of them callable is the fixture's, and the
fixture exercises the shape, not CoreML.
