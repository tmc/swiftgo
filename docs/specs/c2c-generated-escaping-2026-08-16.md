# C2c — generated escaping callbacks, and the foreign-thread path

Status: implemented-dirty (2026-08-16, branch `main-pi-session`). Not
committed.

Slice: C2a and C2b built the escaping closure as a runtime facility in the
hand-written `swiftclosure` package — a reference-counted heap context, a
measured destroy hook, a revocation that is refused rather than undefined.
Nothing of it reached a consumer, because the generator refused every
`@escaping` function-type parameter. This slice puts the facility through the
generator, admits the declarations the ledger refused by name, and answers the
question C2b explicitly deferred: what happens when a Swift callback is
invoked from a thread Go did not create.

Built on C2a (`b36f2005c4c4f9278cf566582289c47b9ca8f203`), C2b
(`3749318`) and the G2h close contract (`8e1d547`).

## What is refused, by name

- **Generated `Binding` controls.** No SwiftUI control is touched here. A
  `Binding` is an S-row problem and is refused by name in this slice.
- **Escaping shapes other than `() -> Int` and `(Int) -> Int`.** An escaping
  parameter whose type is any other Swift function type is refused with
  `escaping closure of an unmeasured shape; C2c measures () -> Int and
  (Int) -> Int` (`swiftgen/shape.go`, `paramShapeOf`). The rule keys off the
  arrow in the canonical spelling, not off the measured-shape table, so
  `@escaping (Double) -> Double`, `(String) -> Int`, `() -> Double`,
  `(Int, Int) -> Int` and `() -> ()` all reach it rather than falling through
  to the generic lowering message. [PROVED]
  `TestEscapingClosureRefusalNamesItself` in `swiftgen/swiftgen_test.go`
  asserts the full refusal sentence for each of those five spellings, and
  `TestMeasuredEscapingClosureIsNotRefused` is its control: the two measured
  spellings bind. Command:
  `go test -count=1 -run 'TestEscapingClosureRefusalNamesItself|TestMeasuredEscapingClosureIsNotRefused' ./swiftgen/ -v`
- **A nonescaping `() -> Int`.** Still refused (`callback-swift`). Only the
  escaping form of it was measured, because only the escaping form needs the
  reference-counted context that was the whole of C2a and C2b.
  `nonescapingNullaryClosureParam` in `swiftinterface/corpus_test.go` pins it.
- **A function *result*.** `swiftclosurexEscapingNative` returns `() -> Int`
  and is refused for that, now that its parameter no longer refuses it.
- **`@convention(c)` and `@convention(block)` parameters.** Unchanged;
  `swiftclosurexEscapingContext` and `callObjCBlock` keep their reasons.
- **A callee that over-releases the context.** Unchanged from C2b.
- **Concurrent use of one handle.** A callback delivered on a foreign thread
  runs the caller's Go func on that thread. Nothing here makes a `Handle`
  safe for concurrent use, and the generated doc comment still says it is
  not. What is measured is delivery and revocation, not a locking discipline
  for the caller's own state.

## The generated shape

An escaping closure parameter is not a Go `func` in the generated signature.
It is a value with a lifetime:

```go
func (lib *Handle) NewCallbackIntInt(fn func(int) int) (*CallbackIntInt, error)
func (lib *Handle) C2cxInstall(a *CallbackIntInt) (int, error)
func (c *CallbackIntInt) Close() error
func (c *CallbackIntInt) Err() error
var ErrCallbackRevoked = fmt.Errorf("swiftfixture: callback invoked after it was revoked: %w", swiftclosure.ErrRevoked)
```

That shape is forced by the thing being modelled. A nonescaping closure is
lent for the duration of one call and the binding returns the loan itself; an
escaping one is retained by the callee past that call, so somebody has to say
when it ends. The caller says so with `Close`, or the handle says so: closing
a `Handle` revokes every callback it issued, because nothing else would.

The callback is inside the G2h rule from birth. It belongs to the handle that
created it, another handle's callback is `swiftcall.ErrForeignHandle`, and a
closed one is `ErrCallbackRevoked` — which wraps `swiftclosure.ErrRevoked`,
which wraps `swiftcall.ErrClosed`, so a caller testing for a closed thing
finds one.

## The foreign-thread path — what was measured

C2b refused this and named it C2c's: *"A callee that releases a context from
its own thread would reach `destroyContext` on that thread, and that is not
measured here."*

It is measured here, and the answer is that **cgocallback handles it with no
registration of any kind**. Three separate measurements, all in
`swiftclosure/foreignthread_darwin_arm64_test.go` against
`swiftclosure/testdata/foreignthread.swift` (module `c2cforeign`, built
`-enable-library-evolution` like the other probes):

1. **Delivery.** `TestEscapingDeliversOnAForeignThread` installs a closure
   from the test's own thread and has the Swift probe invoke it on a
   `Thread` it spawns and joins. The evidence is not that the call returned:
   it is the pthread identity the lent Go func read *from inside its own
   frame*, by calling the probe's `c2cSelfThread` while running. [PROVED]
   on this host, this run:

   ```
   --- PASS: TestEscapingDeliversOnAForeignThread
       foreignthread_darwin_arm64_test.go:154: installed on pthread 0x1f5e3e180, delivered on pthread 0x1706c7000
   ```

   The two identities differ, so the callback was entered on a thread the Go
   runtime did not create. (The addresses themselves are per-run; what the
   gate asserts is inequality, not either value.)

2. **The destroy hook on a foreign thread.**
   `TestEscapingDestroyHookFiresOnAForeignThread` closes the `Escaping` —
   giving up this package's reference while Swift still holds one — and then
   has the probe drop Swift's reference *from a spawned thread*. The last
   release therefore reaches `destroyContext`, which is Go code, on that
   thread. `EscapingDestroyed()` rises by exactly one and `Destroyed()`
   becomes true. [PROVED]

3. **The wrong-thread failure mode, named.** There is none that is specific
   to the thread. `TestEscapingForeignThreadAfterCloseIsRevoked` and the
   generated `TestC2cForeignThreadAfterCloseIsRevoked` show that an
   invocation arriving on a foreign thread after `Close` behaves exactly as
   one on the installing thread does: no Go func runs, Swift is answered the
   shape's zero value, `EscapingRevoked()` counts it, and `Err` reports
   `ErrRevoked` / `ErrCallbackRevoked`. **A foreign thread is not a way
   around the handle rule.**

No registration was built, because none was needed: the measurement came
first and it said the trampoline plus `purego.NewCallback` already reaches Go
from an unknown thread. What is *not* measured is listed under *Not measured*
below.

## The fourth trampoline

Admitting an escaping `(Int) -> Int` needed a fourth Go assembly trampoline,
`escapingArgTrampoline` (`swiftclosure/trampoline_escapingarg_darwin_arm64.s`):
the closure's own argument arrives in x0 and the context in x20, so both
move, whereas the C2a escaping trampoline only had to move x20.

A fourth trampoline is a fourth AAPCS64 obligation, and it has its own
witness. `TestEscapingArgTrampolineKeepsCalleeSavedRegisters` reads the
disassembly first and only then calls: measured on this toolchain,
`_$s11c2apressure20pEscapingArgPressureySiSS_SSS7itF` (built `-O`) executes
`stp x28, x27, [sp, #0x70]` and then `mov x27, x1`, keeping the first
argument String's object pointer in x27 across both invocations of the stored
closure, and reads the bytes it points at afterwards.

Proved to discriminate: with the `MOVD R27, 16(RSP)` and `MOVD 16(RSP), R27`
pair deleted from `escapingArgTrampoline` and nothing else changed, the run is

```
--- PASS: TestEscapingTrampolineKeepsCalleeSavedRegisters
--- FAIL: TestEscapingArgTrampolineKeepsCalleeSavedRegisters
--- PASS: TestValueTrampolineKeepsCalleeSavedRegisters
```

so the new gate is what the new trampoline's save is checked by, and the other
trampolines' gates say nothing about it. The file was restored from a byte
copy taken before the edit, not by `git checkout`.

## Mangling: the escape kind is part of the symbol

The escaping thick function type is spelled `c` where the nonescaping one is
`XE`, and an empty parameter list is `y`. Measured against a fixture built
the way the module is:

```
$ swiftc -language-mode 5 -emit-library -enable-library-evolution -emit-module \
    -module-name swiftfixture -o libswiftfixture.dylib internal/fixture/fixture.swift
$ nm -gU libswiftfixture.dylib | grep -E "c2cx|StoreEscaping" | sort -k3
000000000000d8b4 T _$s12swiftfixture11c2cxInstallyS3icF
000000000000dfb4 T _$s12swiftfixture15c2cxCallNullarySiyF
000000000000e0c8 T _$s12swiftfixture16c2cxClearNullarySiyF
000000000000d748 T _$s12swiftfixture17c1axStoreEscapingyS3icF
000000000000def8 T _$s12swiftfixture18c2cxInstallNullaryyS2iycF
000000000000dac8 T _$s12swiftfixture23c2cxCallOnForeignThreadyS2iF
000000000000d940 T _$s12swiftfixture8c2cxCallyS2iF
000000000000da64 T _$s12swiftfixture9c2cxClearSiyF
```

`S3ic` — not `S3iXE` — and the nullary one is `S2iyc`: result `Si`, an
empty parameter list `y`, and the escaping thick form `c`. (The addresses are
this build's and are not part of the claim; the symbol names are.) Before this slice, `swiftgen` assembled
`$s12swiftfixture17c1axStoreEscapingyS3iXEF`, which resolves to nothing; the
declaration was refused for its shape long before the symbol was tried, so
the wrong symbol never showed. `swiftmangle` now carries the escape kind in
the spelling (`"@escaping " + type`) and writes `c`, and the probe — the gate
of record — is what proves the assembled symbol names a real declaration.

## Changed expectations

Nothing was deleted. Every row below is a value change on a checked-in
expectation, named here.

| Expectation | Was | Is | Where |
| --- | --- | --- | --- |
| Ledger index 335, `swiftfixture..c1axStoreEscaping` | `refused`, `callback-swift: escaping function-type parameter; the callee retains the context, which must be a reference-counted heap box` | `accepted` | `swiftgen/testdata/swiftfixture.ledger.json` |
| Ledger index 251, `swiftfixture..swiftclosurexEscapingNative` — a refused declaration this slice did not introduce; verdict stays `refused`, the reason moves from its parameter to its result | `callback-swift: escaping function-type parameter; …reference-counted heap box` | `closure-return: returns a function; Go cannot invoke it and its lifetime is unstated` | same file |
| Ledger reason histogram | `callback-swift: escaping function-type parameter; …`: 2 | that bucket is gone; `closure-return: returns a function; …`: 1 | same file |
| Ledger total | 337 | 344 | same file |
| Ledger indices 337–343 | absent | `accepted`: `c2cxInstall`, `c2cxCall`, `c2cxClear`, `c2cxCallOnForeignThread`, `c2cxInstallNullary`, `c2cxCallNullary`, `c2cxClearNullary` | same file. Appended at the end of `internal/fixture/fixture.swift`, so every index 0–336 keeps its identity |
| `TestGenerateFixtureRefusals` row for `swiftclosurexEscapingNative` | `"function-type parameter"` | `"returns a function"` | `swiftgen/swiftgen_darwin_test.go` (the comment there records the old value) |
| `TestGenerateFixture` bound-name list | no `C1axStoreEscaping`, no `C2cx*` | `C1axStoreEscaping` and the seven `C2cx*` names added | `swiftgen/swiftgen_darwin_test.go` |
| `TestGenerateFixture` accepted-identity list | as above | the eight identities added | `swiftgen/swiftgen_darwin_test.go` |
| `TestCallbackTiers` case `escapingSwiftClosureParam` | `VerdictCallbackSwift` | `VerdictDirect` | `swiftinterface/corpus_test.go` (comment records the old value; two new cases pin the line that remains) |
| `mutationManifest` anchor for `closure runs after its owning handle is closed` | `"\t\t\treturn 0\n\t\t}\n"` | `"\t\t\tc0closed = true\n\t\t\treturn 0\n\t\t}\n"` | `swiftgen/mutationmanifest_test.go`. Not a behaviour change: a C2c case's rewrite contains the old bytes, so the anchor no longer identified one case. The comment there records the old value |
| `swiftclosure` package doc, final paragraph | "Generated bindings still refuse an escaping closure parameter" | the generated callback shape, and the foreign-thread measurement | `swiftclosure/doc.go` |
| `internal/fixture/fixture.swift` comment on `c1axStoreEscaping` | "is refused" | records that C2a/C2b/C2c bound it | same file |
| `swiftclosure.Escaping.Function()` | always `escapingTrampolineAddr` | the trampoline of the closure's own Swift type | `swiftclosure/escaping_darwin_arm64.go`. `LendEscapingIntFunc`'s behaviour is unchanged; the field exists because there are now two trampolines |
| Refusal reason for an `@escaping` parameter of an unmeasured function type | `type "T" has no measured Go lowering`, and for `() -> ()` the tuple reason | `escaping closure of an unmeasured shape; C2c measures () -> Int and (Int) -> Int` | `swiftgen/shape.go`, `paramShapeOf`. The first version of this rule keyed off `closureShape`, whose key set is a strict subset of `escapingClosureShape`'s, so both of its branches were unreachable and no input produced the sentence. The rule now keys off the arrow in the canonical spelling; the two dead branches are deleted, and `TestEscapingClosureRefusalNamesItself` asserts the sentence exactly. No fixture declaration is affected: no ledger identity carries `#true` for an escaping function-type parameter, so the ledger is unchanged |
| Generated `Err` doc comment on each `Callback*` type | "[ErrCallbackRevoked] from an invocation that arrived after it was revoked", unqualified | the same, plus the paragraph saying the report is one generation deep while the refusal is unconditional | `swiftgen/emit_shape.go`. See *Not measured*; no checked-in generated file contained the old paragraph |

## Gates, and what each discriminates

Generated-package gates live in
`swiftgen/testdata/c2ccallback/zz_c2ccallback_test.go`, copied beside the
generated files for the reason the G2h close-order gate is: they drive the
fixture's own install-and-call-later pair, which `swiftgen` cannot know about
for an arbitrary module. The differential cannot see any of them —
`c2cxInstall` answers 0 whether the callback dispatches or not.

| Gate | Property | Mutation that reddens it (`TestC2cCallbackMutationTeeth`) |
| --- | --- | --- |
| `TestC2cCallbackSurvivesTheInstallingCall` | installed by one call, dispatched by later ones | `escaping callback revoked when the installing call returns` — the nonescaping treatment (`defer a.Close()`) applied to an escaping parameter |
| `TestC2cCallbackAfterCloseIsANamedError` | passing a closed callback is `ErrCallbackRevoked`; an invocation after Close runs no func, answers zero, and — **while the callback is one of the two most recent on its slot** — is reported by `Err` | `closed callback admitted by a binding` — the `c.closed` term dropped from `use` |
| `TestC2cReissuedSlotDoesNotDispatchToTheRevoked` | after an **intervening registration of the same class**, a revoked registration dispatches to nothing | `Close marks the callback without revoking it` |
| `TestC2cCallbackContextBalance` | one context per callback; live across the Close-to-last-release window; freed exactly once | `Close does not release the context reference` |
| `TestC2cHandleCloseRevokesItsCallbacks` | the handle revokes what it issued | `handle does not record the callbacks it issued` |
| `TestC2cCrossHandleCallbackRefused` | another handle's callback is `ErrForeignHandle` | `callback handle identity not checked` |
| `TestC2cForeignThreadAfterCloseIsRevoked` | a foreign thread is not a way around the rule | `lent func does not check the handle generation` (two steps: the generation check in the lent func, and the revocation in `Close`) |
| `TestC2cNullaryCallbackSurvivesTheInstallingCall` | the same for `CallbackInt`, the other generated type, which names the other trampoline | reddened by the same rewrites; each case names one gate |
| `TestC2cNullaryCallbackAfterCloseIsANamedError` | revocation for `CallbackInt` | reddened by the same rewrites; each case names one gate |

`TestEscapingClosureRefusalNamesItself` is not in that table because it needs
no fixture: it is a pure `swiftgen` test and its discriminating mutation is a
source edit. Applied to a scratch copy of `swiftgen/shape.go`, replacing
`if isFunctionType(p.Type) {` with `if _, ok := closureShape(p.Type); ok {` —
the unreachable form the refutation found — reddens all five subtests, each
reporting the message the shipped tree used to produce
(`type "(Swift.Double) -> Swift.Double" has no measured Go lowering`, and for
`() -> ()` the tuple reason). The null control is the same command on the
unmutated file, which passes. `TestMeasuredEscapingClosureIsNotRefused` is the
other half: a rule that refused every escaping parameter would redden it.

Every rewrite above except the first is applied to **all** occurrences. The
package emits one callback type per Swift function type, so each rule is
emitted twice; a first-occurrence rewrite reddens whichever type sorts first
and leaves the named gate green. That is not a hypothetical — it is what the
first full tagged run reported, six cases failing with "passed under this
mutation; something else failed instead", and it is why the cases are `all`.

`runGateTeeth` runs the null control first — it requires each named gate to
**pass** in the unmutated generated package before any red is read as
evidence — refuses a mutation whose anchor is absent, reads the mutated file
back from disk, and rejects `[build failed]`, `[setup failed]`, `build
constraints exclude`, `typecheck` and a gate that never emitted `=== RUN`.

### The recycling half, which the generated package cannot express

The other half of the reissue property — that a *slot* reused by a later
registration is told from its revoked predecessor by the generation stored
beside it — is defended in `swiftclosure`, not in generated code. Its gate is
`TestReissuedSlotAfterAnInterveningLendIsNotConfused`
(`swiftclosure/escaping_darwin_arm64_test.go`), written specifically against
what the clean two-call sequence hides: an intervening lend of the same class
happens before the close and stays live, so the reissue reaches the closed
slot through the free list rather than through the pair of calls that made
it. The reuse is **required, not skipped** — the intervening lend takes its
slot before the close, so the closed slot is the last one pushed and the next
lend must pop it, and the gate fails rather than skips if it does not.

Its tooth is `TestC2cGenerationMutationTeeth`, case `registry generation not
checked`: it copies the whole `swiftclosure` package into a scratch directory
under `swiftgen/testdata` (inside the module, so imports resolve identically),
removes `if s.gen == gen` from `dispatchEscaping`, and requires that exact
gate to go red. Null control first, in an unmutated copy in the same place.
Nothing under `swiftclosure/` is written.

The pre-existing C2a gate `TestRevokedContextIsNotConfusedWithItsSuccessor` is
left as it is. It is the clean sequence and it `t.Skip`s when the slot is not
reused; the new gate is what this slice relies on.

## The one gate with no tooth, disclosed

`TestC2cCallbackDeliversOnAForeignThread` — the *positive* foreign-thread
delivery through the generated API — has **no mutation tooth**, and this is a
disclosure rather than an omission that was missed. No edit to Go source
makes delivery work on the installing thread and fail on a foreign one: the
property belongs to `cgocallback`, not to code this repository writes.
Mutations that break dispatch redden it along with every other dispatch gate,
which is not evidence about the thread.

What stands in its place is direct measurement rather than a tooth: the
pthread identities compared inside the lent func's own frame in
`TestEscapingDeliversOnAForeignThread`, and the negative gate
`TestC2cForeignThreadAfterCloseIsRevoked`, which does have one.

## Commands, run on the tree being shipped

```
$ gofmt -l . | wc -l
       0
$ go test -count=1 -run 'TestEscapingClosureRefusalNamesItself|TestMeasuredEscapingClosureIsNotRefused' ./swiftgen/ -v
=== RUN   TestEscapingClosureRefusalNamesItself           # 5 subtests, all PASS
=== RUN   TestMeasuredEscapingClosureIsNotRefused         # 2 subtests, all PASS
ok  	github.com/tmc/swiftgo/swiftgen
$ go test -count=1 -timeout 40m ./...          # EXIT=0, every package ok
$ go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/
ok  	github.com/tmc/swiftgo/swiftgen	669.055s
```

Timings are host-dependent and are not properties of the commit. On this host
the untagged suite's slowest package was `swiftarray` at about 100 s and the
whole run finished in a few minutes; the whole tagged suite took 669.1 s, of which the C2c
cases were about 75 s. Those are figures observed on one machine, not a
specification.

One flake was observed and is disclosed rather than hidden. Of three untagged
runs of `./...` on this tree, two were `EXIT=0` with every package `ok`; one
reddened `TestB3cMutationTeeth/empty_array_allocated_instead_of_shared` in
`swiftarray`, whose child run died with `SIGTRAP` inside
`swiftcall.CallIndirect` under `TestB3cEmptySingleton` — the tooth's own
diagnostic said the failure was *not* the gate disagreeing. It reproduced on
neither `go test -count=1 -run TestB3cMutationTeeth ./swiftarray/` (`ok`,
100.3 s) nor the following full run. Nothing in this slice touches
`swiftarray`, `swiftcall` or the B3c teeth; the run that flaked was the one
started while other test processes were still exiting. It is recorded here as
an open flake in a pre-existing gate, not as a C2c result and not as a
property of the host.

## Not measured

- **A callback invoked concurrently from two foreign threads.** Every
  measurement here spawns one thread and joins it. The registry is mutex-
  protected and the Go func is the caller's, but no gate exercises two
  simultaneous invocations.
- **A callback invoked from a foreign thread while the handle is being
  closed.** The race between `Close` and an in-flight invocation is not
  gated; what is gated is an invocation that arrives strictly after Close
  returned.
- **Foreign threads that outlive the process's Go runtime shutdown.**
- **An escaping closure in a tuple, an Array, or a result.** Each keeps its
  refusal.
- **`@autoclosure` escaping parameters.** None is in the fixture.
- **A generated callback with a Swift function type other than the two.**
  Each keeps its refusal, by the name given at the top of this record.
- **`Err` on a callback whose slot has since retired another.** Retirement in
  `swiftclosure` is one generation deep. [READ] `Escaping.Close` writes
  `s.retired = e` for the slot it closes
  (`swiftclosure/escaping_darwin_arm64.go`, `Close`), overwriting whatever
  was there, and `dispatchEscaping` reports `ErrRevoked` only to
  `s.retired` when its token matches. So a late invocation through a
  callback that a later revocation on the same slot displaced is still
  refused — `fn == nil`, the call answers 0, `escapingRevoked` is
  incremented — while `Err` stays nil. The SAFETY half of the property is
  unconditional; the REPORTING half is not, and the generated `Err` doc
  comment now says so (`swiftgen/emit_shape.go`). Deepening retirement is a
  change to C2a's registry and is not made in this slice. The C2c gates
  measure the reporting half only for a callback that is its slot's current
  retiree (`TestC2cCallbackAfterCloseIsANamedError`,
  `TestC2cForeignThreadAfterCloseIsRevoked`), which is the case the
  qualification admits.
