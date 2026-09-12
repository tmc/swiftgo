# C1a — outbound nonescaping thick closure, scalar capture and result

Slice: a native Swift thick closure passed OUT from Go to a Swift function that
calls it and returns. Nonescaping only, scalar argument and scalar result,
inside the G2h handle contract.

## The layout, measured

[PROVED] Built the probe the way a resilient framework is built and
disassembled the callee:

```
$ swiftc -language-mode 5 -emit-library -enable-library-evolution \
    -module-name p -o libp.dylib p.swift      # p.swift:
                                              # public func c1aApplyInt(_ f: (Int) -> Int, _ v: Int) -> Int { f(v) &+ 1 }
$ nm -gU libp.dylib | grep c1a
00000000000003b8 T _$s1p11c1aApplyIntyS3iXE_SitF
$ objdump -d --disassemble-symbols='_$s1p11c1aApplyIntyS3iXE_SitF' libp.dylib
     3b8: sub  sp, sp, #0x40
     3bc: stp  x20, x19, [sp, #0x20]
     3c0: stp  x29, x30, [sp, #0x30]
     3c4: add  x29, sp, #0x30
     3c8: mov  x8, x0        <- x0 is the invocation function pointer
     3cc: mov  x20, x1       <- x1 is the context, and the context register is x20
     3d0: mov  x0, x2        <- x2 is v, the closure's own first argument
     3d4: str  xzr, [sp, #0x10]
     ...
     3f0: blr  x8
     3f4: adds x0, x0, #0x1
```

So a thick closure is **two consecutive integer words, function pointer first
and context second**, and the invocation function is entered with the context
in **x20** and the closure's own arguments from **x0**. The mangling records
the convention: `XE` is the nonescaping thick form; the same declaration with
`@escaping` mangles `c` (`$s1q6qStoreyS3icF` against `$s1q6qApplyyS3iXEF`),
which is why escaping cannot be admitted by accident — the symbol differs and
the probe would not resolve.

[PROVED] The same facts re-measured from Go, without reading any
disassembly, in `swiftclosure/closure_darwin_arm64_test.go`:

- `TestThickClosureLayout` — the loan's two words in that order call the Go
  func and return the right answer, and no invocation missed its loan, so the
  second word is what arrived in x20.
- `TestThickClosureWordsAreOrdered` — swapped, the callee branches to the
  token; run in a subprocess because that is a fault, not a wrong value.
- `TestContextIsCarriedNotGuessed` — a context that names no loan runs
  nothing and answers zero.
- `TestReturnedLoanIsNotInvoked`, `TestTwoInvocationsPerCall`.

## Why nonescaping only, and what is refused

A nonescaping callee neither retains nor releases the context, so the context
word need not be a Swift heap box: `swiftclosure` passes an integer token that
is never a Go pointer. An escaping callee retains it, which a token cannot
survive.

Refused by name, each with the reason:

- **`c1axStoreEscaping`** — `@escaping (Int) -> Int`. `escaping function-type
  parameter; the callee retains the context, which must be a reference-counted
  heap box`. This is C1b, not this slice.
- **`c1axApplyString`** — `(String) -> String`. Value (non-scalar) captures and
  results inside a closure are unmeasured ownership; C2.
- **Callbacks from foreign threads** — nothing here registers a loan that
  outlives its call, and the Go func runs on whatever thread Swift calls on.
  Out of scope for the same reason escaping is.
- **Closure results and closures inside tuples, Arrays or Optionals** —
  `Generator.paramShapeOf` admits the shape for a parameter only;
  `shapeOf` never returns it, so a result or an element keeps its old refusal.

## The handle contract

A closure value belongs to the handle whose binding lends it. The generated
binding refuses a nil func, records `lib.gen` when it lends, and the Go func it
hands `swiftclosure` re-checks that generation on every invocation: Swift calls
back into Go, and Go may close the handle from inside the closure. A later
invocation then answers zero to Swift — which cannot be told about a Go error —
and the binding returns `swiftcall.ErrClosed`. The loan is returned with
`defer`, on every path out.

## Known gap, named rather than fixed

[PROVED] `declIdentity` does not record `@escaping`: the frozen ledger entry
for the refused escaping declaration is
`swiftfixture..c1axStoreEscaping:=(Swift.Int) -> Swift.Int#false->Swift.Int`,
where `#false` is the inout flag only. Two declarations differing only in
escaping would therefore share an identity. Nothing in this slice depends on
telling them apart by identity — classification reads `Param.Escaping`, and the
mangled symbol differs (`XE` against `c`), so the probe is the backstop — but
the identity is lossy and C1b must widen it before it binds both forms.

## Gates

- Differential against real Swift execution: `c1axApplyInt`, `c1axMixClosure`
  and `c1axApplyTwice` over six argument rows each, the closure body differing
  by row and by position.
- `TestClosureAfterHandleClosed` (generated) — a closure whose handle closed
  mid-call never runs the caller's func again.
- `TestClosureLoansAreReturned` (generated) — live loans are unchanged across
  every closure binding.
- `TestC1aClosureMutationTeeth` — four mutations over `runGateTeeth`, with its
  null control: words swapped (caught by a fault inside `TestDifferential`),
  context dropped, generation not checked, loan never returned.
- `TestCalleeSavedRegistersSurviveCallback` (`swiftclosure`) — the trampoline's
  AAPCS64 obligation. See the section below.

`runGateTeeth` grew two fields for this: `rewrite.all`, because a rule emitted
once per binding must be mutated in every binding or the gate stays green, and
`gateMutation.fault`, because a call that branches to a value that is not code
kills the process and leaves no Go frame to print `--- FAIL`. A fault counts
only when the gate started, did not pass, and no build marker appears.

## The callee-saved register witness, and the claim it replaces

[PROVED] An earlier draft of this slice said, in two checked-in comments, that
`c1axApplyTwice` / `TestTwoInvocationsPerCall` is "where a trampoline that
corrupts a callee-saved register shows up". That is false and both comments are
now corrected. Deleting only the two R27 lines from
`swiftclosure/trampoline_darwin_arm64.s` leaves every other gate in this slice
green — measured: all six other `swiftclosure` tests pass, and so does
`TestTwoInvocationsPerCall` specifically. `objdump` of the resilient default
build shows why: the callee spills and reloads around each call (`blr x8`, then
`ldr x20/x2/x8`), so nothing of the callee's lives in x19-x28 across a callback.
The number of invocations is not what exposes a clobber. Register pressure
under `-O` is.

[PROVED] `swiftclosure/testdata/pressure.swift` is the witness. Built with
`-O -language-mode 5 -emit-library -enable-library-evolution`, `pPressure`
holds seven scalars live past two callbacks and needs the first callback's
result after the second; `objdump -d --disassemble-symbols` of
`_$s11c1apressure9pPressureyS3iXE_S7itF` shows `mov x27, x0` between the two
`blr`s, so the first result is carried in x27 across the second call.
`TestCalleeSavedRegistersSurviveCallback` asserts that disassembly before it
trusts the call, and skips loudly rather than going vacuous on a toolchain that
allocates registers differently.

[PROVED] Its discrimination, re-derived here:

- Null control, shipped trampoline: all seven `swiftclosure` tests PASS, no
  SKIP (`go test -count=1 -v ./swiftclosure/`).
- R27-only mutation (delete `MOVD R27, 16(RSP)` and `MOVD 16(RSP), R27`, change
  nothing else): `=== RUN TestCalleeSavedRegistersSurviveCallback` then
  `--- FAIL`, reporting `pPressure = 4308636273, want 638` — a Go address
  leaking out of the callee as the arithmetic result. Not a build error. Every
  other test in the package still PASSes under that same mutation, which is the
  refutation of the old claim stated as a measurement.

## Changed expectations

[PROVED] Re-derived from `git diff 570aed4..<this slice>`, whose removed lines
over `*.go`, `*.json` and `*.swift` were read one by one. Nothing was deleted:
every row below changes a value and keeps the expectation. Three are semantic;
the fourth is the ledger's derived count.

| Expectation | Before | After | Disclosed at |
| --- | --- | --- | --- |
| `TestCallbackTiers` / `swiftClosureParam` — the verdict for a nonescaping `(Swift.Int) -> Swift.Int` parameter | `VerdictCallbackSwift` | `VerdictDirect` | `swiftinterface/corpus_test.go:820`, comment "Was callback-swift before C1a, which measured this one function type" |
| `TestG1mRefusesUnmeasuredGrammar` / `function type` — a refusal becomes an encoding | refusal mentioning `"function type"` | mangles to `$s1m1fyyS2iXEF` | `swiftmangle/compiler_signatures_darwin_test.go:252`, comment "Was a refusal before C1a. Measured: swiftc emits `$s1m1fyyS2iXEF` …" |
| Ledger index 251, `swiftfixture..swiftclosurexEscapingNative` — a pre-existing refused declaration this slice did not introduce; verdict stays `refused`, only the reason is narrowed | `callback-swift: function-type parameter; a Swift closure is a function pointer and a context, and no reverse trampoline exists` | `callback-swift: escaping function-type parameter; the callee retains the context, which must be a reference-counted heap box` | this row, and `swiftinterface/swiftinterface.go` where the escaping reason is written; `TestCallbackTiers`/`escapingSwiftClosureParam` (`swiftinterface/corpus_test.go`) pins the surviving refusal |
| Ledger `total` | `332` | `337` | the five C1a declarations at indices 332–336 in `swiftgen/testdata/swiftfixture.ledger.json` |

The `reason_histogram` gained one key and lost none; the escaping reason's
count is 2 (index 251 and the new index 335).

[PROVED] `go vet` baseline, cold cache. `go clean -cache -testcache; go vet
./...` prints 22 lines, all `possible misuse of unsafe.Pointer`, across three
files: 15 in `internal/swiftuiprobe/callback_darwin.go`, 6 in
`internal/objcblock/synth_darwin.go@379bdf074e5b`, 1 in
`internal/objcblock/helper_darwin.go@0df111205fe2`. All 22 are pre-existing: the diff over
`internal/objcblock` and `internal/swiftuiprobe` is empty, and none of the 22
is in a package this slice touched. An earlier report said "five … in
`internal/swiftuiprobe/callback_darwin.go`", which no run produces; the
numbers above are what the quoted command prints.

## Rule 3 ledger: every gate, its failure mode, and the mutation that reddens it

[PROVED] Each row was run: the named source was mutated on disk, the gate was
run with `go test -count=1 -v -run '^<gate>$'`, the output was required to show
`=== RUN <gate>` followed by `--- FAIL: <gate>` (a build marker is rejected),
and the source was restored from a byte copy. The null control is the whole
unmutated suite, which is green.

| Gate | Failure mode | Mutation | Result |
| --- | --- | --- | --- |
| `TestSymbolsAreTheMangledOnes` | the probe stops exporting the symbols the other tests call, so those calls measure some other declaration | rename `c1aApplyTwice` in `testdata/probe.swift` | RED |
| `TestThickClosureLayout` | the context does not arrive in x20 | trampoline reads `R21` instead of `R20` | RED |
| `TestThickClosureWordsAreOrdered` | the swapped word order is accepted | counterfactual: un-swap the child's call and drop its inverted assertion, so the child passes | RED |
| `TestContextIsCarriedNotGuessed` | an unrecognised context runs some other loan | `invokeIntFunc` falls back to any live loan when the token is unknown | RED |
| `TestReturnedLoanIsNotInvoked` | a returned loan still runs | `IntFunc.Return` is a no-op | RED |
| `TestTwoInvocationsPerCall` | the loan is good for one invocation only | `invokeIntFunc` deletes the loan after using it | RED |
| `TestCalleeSavedRegistersSurviveCallback` | the trampoline clobbers a callee-saved register | delete the two R27 lines from the trampoline | RED |
| `TestMangleFuncAgainstCompiler` | the encoder writes the wrong function-type convention | `appendFunctionType` writes `c` instead of `XE` | RED (`closureInt`, `closureMixed`) |
| `TestG1mRefusesUnmeasuredGrammar` | an unmeasured function type is encoded anyway | `parseFunctionType` accepts more than one parameter | RED (`two-parameter function type`) |
| `TestG1mRefusesUnmeasuredGrammar` | a nested function type is encoded anyway | `parseFunctionType` accepts more than one arrow | RED (`function type returning a function`) |
| `TestCallbackTiers` | `@escaping` is admitted as if nonescaping | `measuredClosureParam` drops its `p.Escaping` check | RED (`escapingSwiftClosureParam`) |
| `TestCallbackTiers` | the measured shape is not admitted | remove the `measuredClosureParam` continue from `Classify` | RED (`swiftClosureParam`) |
| `TestGenerateFixture` | the generator stops accepting the closure declarations, or accepts them under a different identity | same removal, run against `swiftgen` | RED |
| `TestDifferential` ×2, `TestClosureAfterHandleClosed`, `TestClosureLoansAreReturned` | words swapped, context dropped, generation not checked, loan never returned | `TestC1aClosureMutationTeeth` over `runGateTeeth` | RED (all four subtests PASS, meaning each mutation was caught) |
