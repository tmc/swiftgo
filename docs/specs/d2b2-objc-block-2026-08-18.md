# D2b-2 — a capturing Objective-C block, fabricated in Go, called by Swift

Date: 2026-08-18. Host: DEV (macOS 26.6.1, arm64, Swift 6.3.3, SDK 26.5,
go1.26.3). A second row, H27, was stood up during the slice; see below for what
it agrees and disagrees about. Anything labelled H27 is proved there and nowhere
else.

## Baseline, established before any code changed

```
git log --oneline -1                   63f36a5 swiftgen: correct the recorded mutation-suite duration
go build ./...                                                     exit 0,    0s
CGO_ENABLED=0 go build ./...                                       exit 0,    1s
go test -count=1 ./...                                             exit 0,   37s
go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/   exit 0, 1248.171s
```

The parent is `63f36a5`, not `a50b692`: one commit sits on top of D2b-1's.

**The baseline was run twice and only the second run counts.** The first was
started against the live working tree and then edited underneath. The tagged
teeth tar-copy the working tree — `copyRepoTree`, `existential_teeth_darwin_test.go` —
so the children compiled files that were half written and reported
`undefined: pthreadSelfAddr` and `undefined: blockShape`. Those are build
errors in code that did not exist at `63f36a5`, not a baseline failure, and
that run is void. The number above is from a separate `git worktree` detached
at `63f36a5`, which nothing in this slice could reach.

Recorded so the next slice inherits it rather than rediscovering it: **do not
run the tagged suite against a tree you are editing.**

## What this slice claims

A capturing Objective-C block can be fabricated in Go, handed to compiled
Swift, invoked by it, retained and released by it, and disposed exactly once —
with no cgo, no compiled bridge, and no `//export`.

The accepted set moves: `swiftfixture.callObjCBlock` was refused with
"a block must be fabricated with its descriptor" and is now bound.

## The contradiction that had to be settled first

`docs/specs/block-lifetime-2026-08-07.md:30` said the transition into Go goes
through cgo's `//export`, "never a hand-written `crosscall2` call", and called
that "not a stylistic choice" because the copy and dispose helpers run on
threads the Go runtime has never seen and the cgo wrapper performs the
`needm`/`dropm` attachment. `internal/objcblock` imports purego and contains no
cgo. Both could not be true.

**The doc was stale, and the code was weaker than the doc's reasoning
required.** Both halves are the answer; neither alone is.

- **Stale.** [PROVED] `0df1112` "objcblock: port block callbacks to purego",
  2026-08-11, four days after the doc. It deletes `import "C"`, the C preamble
  holding `sgBlock`, `sgCopyHelper`, `sgDisposeHelper`, `sgInvoke` and
  `sgThreadMain`, and all three `//export`ed entries, and replaces them with
  `purego.NewCallback` and `purego.RegisterLibFunc`. Both files' build tags go
  `darwin && cgo` → `darwin`. `grep -rn 'import "C"' --include=*.go .` finds
  nothing anywhere in the repo.

- **Weaker.** [PROVED] `internal/objcblock/synth_darwin.go@379bdf074e5b`'s
  `synthCopyReleaseOnForeignThread` spawns its worker with
  `purego.NewCallback(...)` AS the pthread start routine and issues the
  copy/release from inside that callback. The thread is therefore already
  executing Go — already attached — before either helper runs. The pthread
  identities `TestBlockHelpersOnForeignThread` compares are real and distinct,
  so it is not a fake test; but "a block helper entered Go from a thread the
  runtime had never seen" is not what it measures, and under the cgo code it
  was, because the start routine was then the C function `sgThreadMain`. Its
  own comment still says "this is the reason these helpers go through cgo's
  `//export`", which is now wrong twice.

Both corrections are made in place in `block-lifetime-2026-08-07.md`, with the
withdrawal date and the file's 147-line count preserved.

### The measurement that settles it

`swiftobjc.TestBlockDisposeArrivesFromAnUnattachedThread`. The pthread start
routine is the address `dlsym` gives for `_Block_release` itself, with the
block as its argument: a pthread start routine and `_Block_release` have
compatible arm64 signatures — one pointer in, a result register the caller
ignores — so the worker runs no Go code at all until the runtime drops the last
reference and calls this package's dispose helper. **There is no Go frame
beneath that entry.** The gate also asserts the start routine is none of the
package's own purego callbacks, so "unattached" is structural rather than
asserted.

    lent on pthread 0x170a83000, disposed on pthread 0x17232b000

`TestBlockInvokeArrivesFromAnUnattachedThread` is the same for the invocation
half, with the block's own `invoke` slot as the start routine — it takes the
block in the first argument register exactly as a start routine takes its
argument. The lent Go func read `0x17232b000` from inside its own frame, home
being `0x170a83000`.

**No cgo is required.** This is not a §12 falsifier.

## Where the tier lives, and why not in internal/objcblock

`internal/objcblock` is left internal and untouched, and the tier is built
beside it in `swiftobjc`. The decision is deliberate and the reason is that the
two packages measure different blocks.

`internal/objcblock` fabricates the **promotion** shape: a literal without
`BLOCK_NEEDS_FREE`, which the runtime copies into a fresh allocation and whose
copy helper it enters. That is a record of what the runtime does to a block Go
does not own, and it is the shape this tier must never produce. Exporting it
would export measurement scaffolding as an API.

The tier needs the other shape — heap-resident from birth, with an owner and a
revocable registry — and it belongs in `swiftobjc` because that is the
Objective-C adjunct the roadmap's §4 names, already home to the selector plan.
`swiftobjc` re-derives the layout from a compiler-emitted block rather than
importing `internal/objcblock`'s constants, so a divergence between them is
caught in both places instead of shared between them.

## The block

`swiftobjc.LendIntBlock(func(int) int)` allocates, outside the Go heap:

    offset  field       value
    0       isa         dlsym(RTLD_DEFAULT, "_NSConcreteMallocBlock")
    8       flags       BLOCK_NEEDS_FREE|BLOCK_HAS_COPY_DISPOSE|BLOCK_HAS_SIGNATURE|2
    12      reserved    0
    16      invoke      a purego callback reading the capture at offset 32
    24      descriptor  the five-word descriptor below, also outside the Go heap
    32      capture     a registry token: slot index << 32 | generation

    descriptor (40 bytes)
    0  reserved 0   8  size 40   16  copy   24  dispose   32  signature "q16@?0q8"

The `| 2` is not decoration. A freshly promoted heap block is what the runtime
itself produces, and it spells one reference as 2 because the bottom bit of the
low half-word is a deallocating flag. The literal is written to be
indistinguishable from one `_Block_copy` would have made.

The capture word is a token, never a pointer, so nothing the Go collector owns
is ever stored in memory the Objective-C runtime copies or frees. The
descriptor and the signature string are `malloc`ed for the same reason.

`BLOCK_NEEDS_FREE` is what makes the contract work: `_Block_copy` is a retain in
place, the runtime never duplicates the block behind Go's back, and the copy
helper is unreachable. It is still filled, because the flag promises the
runtime a five-word descriptor and a null slot there is a lie the runtime calls
through; reaching it is recorded as a fault (`BlockPromoted`, and
`IntBlock.Err`).

## The generator route

`callObjCBlock`'s shape carried the measurement and no fixture declaration was
appended. The fixture is unchanged at 683 declarations.

- `swiftmangle` gained the block function type. Measured against the compiler,
  one declaration per row:

      @escaping @convention(block) (Int) -> Int    S3iXB_SitF
      @convention(block) (Int) -> Int              S3iXB_SitF
      @escaping @convention(block) () -> Int       S2iyXBF
      @convention(block) () -> Int                 S2iyXBF
      @escaping (Int) -> Int                       S3ic_SitF

  So the form letter is `XB`, and escaping does not change it. The case is in
  `TestG1mSignaturesAgainstCompiler`, which requires the symbol to be in the
  fixture's export table, so the literal cannot drift from the compiler.

- `swiftgen` gained `shapeBlock`: **one** integer word, where a thick Swift
  closure is two. The route is a SHAPE rule — `objcBlockOwned` — not a name
  list, following D2b-1's precedent. A `callback-block` declaration whose block
  is not the measured shape keeps the classifier's answer word for word.

- The generated Go type is `*BlockIntInt`, a value with a lifetime rather than
  a func argument, issued on the handle and revoked by it. It shares the
  handle's callback list with the escaping-closure tier, because the rule is
  the same for either: a value a callee may hold past the call it was given in
  ends when the handle that issued it ends.

## The discriminating control, and what a wrong answer looks like

**No returned value can make this measurement.** `callObjCBlock` returns `b(x)`
by entering the invoke slot directly, so a block the runtime treats as global,
a block that was promoted behind Go's back, and a block whose helpers were
never installed all return the right number.

The observable is the Objective-C runtime's own reference count on the block,
read from inside the lent func's own frame — the only moment at which the
callee's copies are in force.

Its oracle is outside Go. Disassembling the compiled
`$s12swiftfixture13callObjCBlockyS3iXB_SitF` and attributing each `bl` to the
symbol its `__TEXT,__stubs` entry is bound to shows **two** calls to
`__Block_copy` and **two** to `__Block_release` around the `blr` through the
invoke slot. So three references are live inside the block — this package's one
and Swift's two — and the count reads 6. That is
`TestD2b2SwiftRetainsTheBlockTwice`; without it the 6 would be a number fitted
to an observation.

Measured trajectory: 2 as lent, 6 inside the call, 2 after it, dispose once at
`Close`.

A wrong answer looks like one of these, each of which returns the right number:

| what happened | what the control sees |
|---|---|
| the literal declares itself global | the count never moves: 2 inside the call |
| `BLOCK_NEEDS_FREE` omitted | the runtime promoted; `BlockPromoted` rises, the count on this object stays 2, and the duplicate's dispose will delete a token still in use |
| the copy/dispose helpers not declared | `BlockDisposed` stays 0; the object and its registry slot outlive the program's interest |
| one release short of what is owed | the count never reaches zero and dispose never runs |
| the block lowered as a two-word closure | the Int argument is displaced to the third register and Swift calls the block with a zero |

## The teeth

`swiftgen/objcblock_teeth_darwin_test.go`, eight cases, all caught by an
assertion rather than by a fault.

`TestD2b2BlockLifetimeTeeth`, against `./swiftobjc/`, 6/6, 8.3s:

| mutation | gate |
|---|---|
| the global block class used as the isa | `TestLentBlockIsTheHeapShape` |
| the literal declared global instead of heap-resident | `TestBlockCopyIsARetainInPlace` |
| `BLOCK_NEEDS_FREE` omitted from the literal | `TestBlockCopyIsARetainInPlace` |
| the copy and dispose helpers not declared | `TestLendAndCloseBalance` |
| the block's own release omitted from `Close` | `TestLendAndCloseBalance` |
| the capture word not written into the literal | `TestLentBlockInvokeCarriesItsCapture` |

`TestD2b2BlockLoweringTeeth`, against `./swiftgen/`, 2/2, 46.9s:

| mutation | gate |
|---|---|
| the block planned as a two-word closure value | `TestGenerateFixture` |
| the objc block route not taken for a callback-block declaration | `TestGenerateFixture` |

The first two rows are the roadmap's "use a global-block ISA for a capturing
block", split deliberately. The isa-only form is caught by a LAYOUT assertion
and not by behaviour, and that is the measurement rather than a weakness:
`BLOCK_NEEDS_FREE`, not the isa, is what `_Block_copy` tests, so a block wearing
the global class while declaring `NEEDS_FREE` still behaves correctly. The
second row is the form the runtime does notice.

The last row is requirement 2 made into a tooth: what catches it is the
**element-wise** comparison of the accepted-identity list, not a count. A count
of 268 passes when this identity is lost and an unrelated one is gained.

**A tooth that was wrong twice, and how.** Both lowering teeth failed on their
first run and neither failure was the mutation's fault:

- "the block passed as a two-word closure value" first rewrote the argument the
  generated code builds. `TestGenerateFixture` still passed, because the
  carrier reads as many words as the plan's `ArgSpec` declares and the plan
  still said one. The width lives in `shape.go`, and that is where the tooth
  now points. A tooth that passes because it changed nothing is worse than no
  tooth.
- "the route not taken" was reported as a build error rather than a caught
  mutation. The block gate copied into every generated package names
  `BlockIntInt` and `CallObjCBlock`, so removing the route stopped the package
  compiling before the identity comparison could run — and the harness refuses
  to credit a build error, correctly. `writeD2b2BlockGate` now copies the gate
  only into a package that has the block API.

## A defect this slice found in its own code

`IntBlock.Close` released unconditionally. That is right whenever a callee
merely borrows the block, and wrong in the one case the foreign-thread gate
constructs: there the worker is handed this package's own reference and drops
it, so by the time `Close` runs the object has already been freed and the
release is a second free of memory the allocator may have reissued.

It passed anyway, which is the interesting part: the freed bytes still read as
a latched-zero reference count, and `_Block_release` does nothing on one. That
is luck, not a contract. `Close` now returns without releasing when the dispose
helper has already fired, and the gate asserts the second and third `Close` add
nothing to `BlockDisposed`.

The generated `use` gained the matching check. A block object a callee
over-released is gone while the generated value still looks open, and passing
it on would hand Swift a null block pointer — whose first use is a load of the
invoke slot through it.

## Changed expectations

- **Accepted identities 267 → 268. One gained, none lost**, compared
  element-wise rather than by count: `swiftfixture..callObjCBlock:=@convention(block)
  (Swift.Int) -> Swift.Int#false:=Swift.Int#false->Swift.Int`.
- **The fixture denominator is unchanged at 683.** No declaration was added,
  removed or moved. This is an ELIGIBILITY change, not an input change: the
  frozen ledger's index 252 flips `refused` → `accepted` and nothing else in it
  moves. Verified entry by entry against the previous ledger — exactly one of
  683 entries differs.
- **Reason histogram:** `callback-block: function-type parameter; a block must
  be fabricated with its descriptor` 1 → 0. It had exactly one member, so the
  reason leaves the histogram entirely.
- **`{"callObjCBlock", "a block must be fabricated"}`** stood in
  `swiftgen/swiftgen_darwin_test.go`'s refusal census. The refusal is satisfied
  rather than dropped: the entry is replaced by a comment recording what stood
  there and why, and `callObjCBlock` appears in the accepted-identity list. Same
  form the C2c, T2b and D2b-1 entries beside it use.
- **`callbacks.md`'s block row** said "first or second; refused". Corrected in
  place; the file's 373-line count is preserved.
- **The roadmap's §7 note** said the generalization of C2's registry to
  `_Block_copy`/`_Block_release` "is unmeasured, and that is what D2's block
  half must settle". Corrected in place with the answer, line count preserved
  at 322. The answer is that the SHAPE generalizes and the MECHANISM does not: a
  generation-safe token registry, a revoke-on-close rule and a destruction
  callback are all the same; the context is not a Swift heap object this project
  allocates and whose destroy hook it installs, it is an object the Objective-C
  runtime counts and frees, and it travels in one register rather than two.
- **The compatibility manifest gained an `objc` route.** D2b-1 added the
  selector route without recording that the generated package links `swiftobjc`;
  a manifest that says what a regeneration needs has to say so. One route covers
  both halves, because it is one import.

## Commands

The final run was made against the tree exactly as committed, with nothing
edited while it ran. An earlier final run was killed and restarted for that
reason, after the `Close` defect below was fixed mid-flight.

```
go build ./...                                                     exit 0,    0s
CGO_ENABLED=0 go build ./...                                       exit 0,    1s
go vet -unsafeptr=false ./...                                      exit 0,    0s
go test -count=1 ./...                                             exit 0,   43s
go test -count=1 -run 'TestD2b2|TestBlock|TestLent' ./swiftgen/ ./swiftobjc/
go test -count=1 -run TestG1mSignaturesAgainstCompiler/callObjCBlock ./swiftmangle/
go test -count=1 -tags swiftgenmutation -timeout 40m \
  -run 'TestD2b2Block.*Teeth' ./swiftgen/                          exit 0, 8/8 caught
go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/   exit 0, 1196.628s
```

The tagged suite is 51.5s FASTER than the baseline's 1248.171s while carrying
eight more mutations. That is machine noise and cache warmth, not a claim about
the teeth; the two numbers are single runs on a shared host and the difference
is not resolvable by them.

Repeated after the commit, at `ec100cf`, to confirm what landed is what was
measured: build exit 0, `CGO_ENABLED=0` build exit 0, vet exit 0, untagged
suite exit 0 in 87s. The untagged suite's 43s and 87s are the same suite under
different load.

## What landed

Three commits, in dependency order. Each was built and tested standing alone in
a detached worktree, so the history bisects:

```
d62e2e6  swiftmangle: mangle @convention(block) function types
c853ef8  swiftobjc: fabricate a heap-resident Objective-C block
ec100cf  swiftgen: lower an Objective-C block parameter
```

`d62e2e6` builds and passes `./swiftmangle/` alone; `c853ef8` builds and passes
`./swiftmangle/` and `./swiftobjc/` alone.

**This record and the four spec files corrected in place are deliberately NOT
committed**, at the owner's instruction, and remain modified in the working
tree: `README.md`, `block-lifetime-2026-08-07.md`, `callbacks.md` and
`generic-interop-roadmap-2026-08-14.md`. That dirt is expected and is not to be
stashed, reverted or tidied. Their line counts are unchanged — 57, 147, 373 and
322 — because each is cited by line range from elsewhere.

### The suite's composition, reconciled by name

D2b-1's record says the baseline suite carried "44 tagged test functions and
191 manifest entries". Measured with one command across all three commits:

```
e048b42   44 tagged funcs   190 manifest entries    (D2b-1's stated baseline)
a50b692   45                194                     (D2b-1 landed)
63f36a5   45                194                     (this slice's parent)
ec100cf   47                202                     (this slice)
```

So this slice adds **+2 tagged test functions and +8 manifest entries, and
loses none**. That was checked by diffing the sorted NAMES, not the counts:
`TestD2b2BlockLifetimeTeeth` and `TestD2b2BlockLoweringTeeth` gained, nothing
lost or renamed; the eight manifest names gained, nothing lost.

One correction falls out of it, in another slice's record and left for its
owner: **`e048b42` has 190 manifest entries, not the 191 D2b-1 recorded.** Its
44 tagged functions is right. The error is in prose, not in a gate, and nothing
depends on it — but it is exactly the kind of number that survives because it
is never recomputed, which is why it is written down here instead of silently
matched.

## H27, the second runtime row — partial, and what it disagrees about

Stood up during this slice as the parallel track the goal named, and reported
rather than smoothed. **Everything in this section is [PROVED] on H27 and
nowhere else.**

```
tmc2@10.0.76.103   macOS 27.0 (26A5406e), arm64, Apple M4 Pro, Mac16,8
                   Swift 6.4 (swiftlang-6.4.0.30.4), SDK 27.0
                   go1.25.0 via GOTOOLCHAIN=auto from ~/sdk; DEV is go1.26.3
                   43 GiB free of 1.7 TiB before the run, unchanged after
go build ./...                 exit 0, 1s
CGO_ENABLED=0 go build ./...   exit 0, 0s
go test -count=1 ./...         exit 1, 21s
```

The toolchain skew is deliberate and recorded: `go.mod` requires `go 1.25.0`,
H27's `go` is 1.23.4, and `GOTOOLCHAIN=auto` resolved to the 1.25.0 in
`~/sdk` rather than fetching 1.26.3. DEV is 1.26.3. That is a difference
between the rows, not a defect in either.

**What passes on H27.** `swiftobjc` is green, all twelve D2b-2 block gates
included, with both unattached-thread measurements:

    lent on pthread 0x1fab5f5c0, disposed on pthread 0x16f803000

So the fabricated block, its lifetime contract, and the foreign-thread entry
hold on a different OS major, a different Swift, and a different Go.
`swiftmangle` is green too, which includes the `XB` case checked against Swift
6.4's own export table.

**What fails on H27, and none of it is this slice.** The failures are named
rather than counted:

1. **The Swift fixture does not build under Swift 6.4.**

       error: emitting module interface files requires '-language-mode'

   `internal/fixture/build_darwin.go` passes `-emit-module-interface` without
   `-language-mode`, which 6.4 now requires. This takes out `swiftarray`,
   `swiftcall`, `swifthashed`, `swiftruntime`, `swiftstring` and most of
   `swiftgen`, and it is why the generated package's block gates did NOT run on
   H27. The one-line fix is the flag `swiftclosure`'s foreign-thread probe
   already passes, `-language-mode 5`. **It is deliberately not landed here:**
   it changes a build input every package shares, and its key change would
   invalidate the fixture cache mid-verification for a slice it is not part of.
   It belongs to whoever takes the second row on, and it is the first thing
   they will hit.
2. **SDK-pinned gates disagree, as they should.** `TestF0SelectionGate` reads a
   CryptoKit interface whose sha256 is the SDK's, and SDK 27.0's is not SDK
   26.5's; `TestCommittedOutputIsCurrent` says the committed CoreAIDelegates
   output is stale against the 27.0 SDK's interface. Both are the gates working.
3. **`TestStringOwnershipBalance` in `internal/coreaidelegates`** grew the heap
   by 2049 blocks against a 2000 allowance, with the deliberate leak at 19999.
   A threshold tuned on one allocator, 2% over on another. Not investigated.

The repo on H27 is a tarball of this working tree, not a clone: there is no
remote to clone from.

## What this does not claim

- **Nothing about who owns the block on the Swift side.** Swift's two copies
  and two releases were measured on this one declaration's compiled body. A
  Swift API that STORES a block — the escaping case in the ownership sense
  rather than the spelling sense — is untested here: no fixture declaration
  keeps one past its call, so the window in which a callee holds a block across
  calls is exercised only by `swiftobjc`'s own gates, not by Swift.
- **Nothing about blocks passed OUT of Swift into Go.** Every block here was
  fabricated by Go. Receiving one Swift or a framework made, invoking it, and
  obeying its lifetime is a different mechanism and is unbuilt.
- **`BLOCK_HAS_STRET` remains recorded and not measured.** No block this suite
  can write sets it, which is what `callbacks.md` already said.
- **Only `(Int) -> Int`.** A block taking a float, a struct, an object or more
  than one argument, and one returning `Void` or a struct, are each refused with
  a reason naming the shape. The manglings of the two-argument and `Void`-result
  forms were measured in passing (`Si_SitXB` and `ySiXB`) and are recorded here
  only so a later slice does not have to re-derive them; nothing lowers them.
- **Nothing about a throwing or async block.** A block cannot be spelled
  `throws` in Swift, and `swiftmangle` refuses the combination rather than
  guessing where the marker sits relative to `XB`.
- **Nothing about concurrent copies.** Every `_Block_copy` and `_Block_release`
  here was issued by one thread at a time, except the two foreign-thread gates,
  which are join-synchronised. Whether `_Block_copy` on an already-promoted
  block can re-enter the copy helper under concurrent pressure is still open —
  the same thing `block-lifetime-2026-08-07.md` left open.
- **Nothing about `@convention(c)`.** Its form letter is `XC`, measured in
  passing and not implemented; that tier stays refused.
- **The differential is one runtime row.** Everything measured through the
  generated package is DEV. See the H27 section: the block tier's own gates run
  there, the generated package's do not, because the fixture will not build.
- **arm64 only.** Every number here is arm64.
