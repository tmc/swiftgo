# T1c generic nominal metadata and conformance acquisition — 2026-08-16

T1a parsed generic signatures and admitted nothing. T1b executed a generic
function at a substitution the caller named, passing metadata the caller
already had for concrete types the generator picked. T1c is the part T1b
deliberately did not do: metadata that does not exist until it is asked for,
and witness tables that exist for some substitutions and not for others.

Three things are new.

- A **bound generic nominal's metadata**, obtained by calling the unbound
  nominal's accessor with one generic-argument register per type parameter.
  There is no static metadata symbol for a generic type at all, so this cannot
  be faked with a `dlsym`.
- A **conditional conformance's witness table**, obtained by asking the Swift
  runtime. The compiler emits the conformance descriptor and lets the runtime
  instantiate the table on demand, so there is no symbol to resolve and an
  absent conformance is a nil answer rather than a wrong table.
- A **dependent member's witness table**, the third trailing word of a call
  whose requirement is written on `H.Element` rather than on `H`.

Base: `bf4f9e71be5c52f0d171a22c9c732fbbfafab6a3`, branch `main-pi-session`.

Host, for every measurement below: macOS 26.6.1 build 25G76, arm64, Apple Swift
version 6.3.3 (swiftlang-6.3.3.1.3 clang-2100.1.1.101), target
`arm64-apple-macosx26.0`.

    $ sw_vers
    ProductName:		macOS
    ProductVersion:		26.6.1
    BuildVersion:		25G76
    $ uname -m
    arm64
    $ swiftc --version
    swift-driver version: 1.148.6 Apple Swift version 6.3.3 (swiftlang-6.3.3.1.3 clang-2100.1.1.101)
    Target: arm64-apple-macosx26.0

## The ABI, measured here

[PROVED] The trailing words of a generic call are, in one order: every formal
argument, then all type metadata in generic-parameter order, then all witness
tables in the order the interface prints the requirements.

Read off the compiled fixture with `otool -tvV`, for the declaration that
carries two witness tables. The dylib is `internal/fixture/fixture.swift` built
the way the test harness builds it — `swiftc -language-mode 5 -emit-library
-enable-library-evolution -module-name swiftfixture`:

    $ otool -tvV -p '_$s12swiftfixture12t1cxHeldUnitySixmAA10T1cxHolderRzAA0eD07ElementRpzlF' libswiftfixture.dylib
    ...
    	mov	x8, x0            ; the metatype argument, set aside
    	mov	x0, x1            ; metadata(H) becomes the callee's Self metadata
    	str	x0, [sp, #0x8]
    	mov	x1, x2            ; witness(H : T1cxHolder)
    	str	x1, [sp]
    	str	x3, [sp, #0x10]   ; witness(H.Element : T1cxUnit)
    ...
    	ldr	x8, [x1, #0x10]   ; H.seed(), through the Holder table
    	blr	x8
    ...
    	bl	0x16c68 ; symbol stub for: _swift_getAssociatedTypeWitness
    	ldr	x1, [sp, #0x10]   ; the Element witness, reloaded
    	ldr	x8, [x1, #0x8]    ; H.Element.unit(), through it
    	blr	x8

So `x0` is the metatype, `x1` is `metadata(H)`, `x2` is the witness for the
first requirement and `x3` the witness for the second. This is the measurement
the T1c survey listed as AMBIGUITY 1 — the canonical order with **two** witness
tables was a guess before now. It is a guess no longer, and it is gated: see
`the two witness tables exchanged` below.

[PROVED] A **metatype argument's runtime value is the type's metadata pointer**.
The disassembly above moves `x0` into a slot and never dereferences it
differently from `x1`; executed from Go, handing the same pointer to both
registers produces the value Swift itself computes for every row of the
differential.

[PROVED] A **metadata accessor takes the metadata request in `x0` and one
generic argument per register from `x1`**. `x0` is left to the carrier, which
zeroes it, and zero is the complete-metadata request. One argument and two are
measured here: `T1cxBox<Swift.Int>` places one word in `x1`, and
`T1cxPair<Swift.Int, T1cxElem>` places two in `x1` and `x2`. Three is refused by
name, because at three the Swift ABI passes a pointer to an array and nothing
here has measured that.

[PROVED] A **generic nominal has no metadata symbol**.
`swiftmangle.MangleMetadataSymbol("swiftfixture", "T1cxBox", Struct)` produces
`$s12swiftfixture7T1cxBoxVN`, which is well formed and absent from the image.
The generated package's own gate requires that absence before it reads any
accessor answer as evidence of instantiation
(`TestT1cInstantiatedMetadataIsNotASymbol`).

[PROVED] A **conditional conformance's witness table has no symbol either**, so
it is a runtime query. `swift_conformsToProtocol`, reached through
`swiftruntime.Type.Conformance`, answers a table for
`T1cxBox<T1cxElem> : T1cxUnit` and nil for `T1cxBox<Swift.Int> : T1cxUnit`.

[READ, docs/specs/conformance-lookup-2026-08-07.md §A4, §A6] Metadata and
witness tables obtained this way are runtime-owned and process-lifetime. The
generated package acquires per call and memoises nothing: the runtime already
caches, and a second cache would be a pointer that outlives this handle's
`Close`. The honest statement is "runtime-owned and never released by the
caller", not "proved leak-free" — no release API exists to get wrong.

## The fixture

Appended at the end of `internal/fixture/fixture.swift`, so no existing
declaration's ledger index moves. Abridged below — the file itself carries the
initializers, the doc comments and one property per line:

    public protocol T1cxUnit   { static func unit() -> Int }
    public protocol T1cxTag    { static func tag()  -> Int }
    public protocol T1cxHolder { associatedtype Element; static func seed() -> Int }

    public struct T1cxElem  { public var base, extra, more: Int }   // three words
    public struct T1cxPlain { public var base: Int }                // conforms to nothing
    public struct T1cxBox<T>       { public var slot: Int; public var value: T }
    public struct T1cxPair<A, B>   { public var a: A; public var b: B; public var c: A }

    extension T1cxElem: T1cxUnit               { public static func unit() -> Int { 41 } }
    extension T1cxBox:  T1cxTag                { public static func tag()  -> Int { 555 } }
    extension T1cxBox:  T1cxUnit where T: T1cxUnit
                                               { public static func unit() -> Int { T.unit() &* 1000 &+ 7 } }
    extension T1cxBox:  T1cxHolder             { public typealias Element = T
                                                 public static func seed() -> Int { 9 } }

    @inline(never) public func t1cxLayoutSize<T>(_ t: T.Type) -> Int { MemoryLayout<T>.size }
    @inline(never) public func t1cxUnit<T>(_ t: T.Type) -> Int where T: T1cxUnit { T.unit() }
    @inline(never) public func t1cxHeldUnit<H>(_ h: H.Type) -> Int
        where H: T1cxHolder, H.Element: T1cxUnit { H.seed() &* 100000 &+ H.Element.unit() }

Two choices in there are load-bearing and are not decoration.

**Every conformance is written as an extension.** An inheritance clause names
its protocols on the type's own line, which `swiftinterface` records as the bare
bool `ParentHasInheritance`; an extension's header is printed with its protocol
and its where clause and is parsed into `ExtensionRawTarget` and
`ExtensionRequirements`. Deciding whether `T1cxBox<Swift.Int>` conforms is what
separates the presence side from the absence side, so the interface has to say
it. A conformance written in an inheritance clause is refused, not guessed at.

**The three integers differ.** The T1c survey measured that the previous fixture
family cannot discriminate a wrong witness table: `SwiftwitnessyBox.zeta()` and
`SwiftwitnessxImpl.zeta()` both compute `base + 44` and both read `base` at
offset 0, so supplying the unconditional box table where the conditional element
table is required returned **153 — the exactly correct answer**. A wrong-witness
gate built on it would have been green for the wrong reason. Here the
conditional table computes 41007, the element's own table computes 41, and the
other protocol's table computes 555.

## What the generated package does

For `t1cxUnit` at `swiftfixture.T1cxBox<swiftfixture.T1cxElem>`, verbatim from
the generated file:

    m0, err := planMetadataSwiftfixtureT1cxElem.Execute(lib.symMetadataSwiftfixtureT1cxElem, 0, 0, nil)
    ...
    m1, err := planMetadataSwiftfixtureT1cxBoxOfSwiftfixtureT1cxElem.Execute(lib.symMetadataSwiftfixtureT1cxBoxOfSwiftfixtureT1cxElem, 0, 0, nil, m0.R1)
    ...
    w0, err := lib.witness(m1.R1, lib.protoSwiftfixtureT1cxUnit, "swiftfixture.T1cxBox<swiftfixture.T1cxElem>", "swiftfixture.T1cxUnit")
    if err != nil {
        var zero int
        return zero, fmt.Errorf("swiftfixture: T1cxUnitOfT1cxBoxOfT1cxElem: %w", err)
    }
    hidden := []uintptr{m1.R1, m1.R1, w0}
    args := make([]swiftcall.Arg, 0, 0)
    result, err := planT1cxUnitOfT1cxBoxOfT1cxElem.Execute(lib.symT1cxUnitOfT1cxBoxOfT1cxElem, 0, 0, args, hidden...)

Three things to read out of that.

The acquisitions are a **dependency order**, not a set: `md(T1cxBox<T1cxElem>)`
is the answer the accessor gives when it is handed `md(T1cxElem)`, so the
element comes first and the box names it. `swiftgen.MetadataBinding.Args` holds
the indices, always lower than the entry's own.

The witness is a **call, not a symbol**, and an absent answer is this call's
error rather than a nil word handed to Swift.

The metatype argument and the metadata word are the **same pointer in two
registers**, because that is what the callee reads.

## Changed expectations

Two checked-in expectations changed value. Neither was deleted; both are named
here and both still run.

1. **`TestT1bRefusals/a requirement keeps T1a's answer`**
   (`swiftgen/substitution_admission_test.go`).
   Was: `generic-runtime: conformance requirement A : Swift.Equatable; no
   witness table is acquired`.
   Now: `requirement A : Swift.Equatable: protocol Swift.Equatable is declared
   by another module`.
   T1c acquires witness tables, so a conformance requirement is no longer
   refused with the verdict's own words — it reaches the conformance machinery,
   which refuses it because the interface being read cannot enumerate the
   conformances of a protocol another module declares. The property the row used
   to carry, that a requirement keeps T1a's answer, is still gated: by the new
   row `TestT1cRefusals/a same-type requirement keeps T1a's answer`, whose
   declaration states `where A == B` and which keeps
   `generic-runtime: same-type requirement A == B`.

2. **`TestT1bRefusals/more values than the argument registers hold`**
   (same file).
   Was: `5 arguments and 5 metadata words need more than the 8 integer argument
   registers`.
   Now: `5 arguments, 5 metadata words and 0 witness tables need more than the 8
   integer argument registers`.
   The budget is arguments, metadata and witness tables together, so the
   sentence counts three things.

One product string changed shape rather than value: `receiverRefusal` in
`swiftgen/swiftgen.go` composed `verdict: reason` itself, which was the fourth
site to do so (open nit #62). It now calls the shared `verdictReason`. The
strings it emits are unchanged; `TestGenerateFixtureRefusals` counts them.

## Ledger

Read from the file, with the command that reads it:

    $ python3 -c "
    import json,collections
    d=json.load(open('swiftgen/testdata/swiftfixture.ledger.json'))
    ds=d['declarations']
    v=collections.Counter(x['verdict'] for x in ds)
    h=d['reason_histogram']
    print('module',d['module'],'total',d['total'],'declarations',len(ds))
    print('accepted',v['accepted'],'refused',v['refused'])
    print('reason buckets',len(h),'sum',sum(h.values()))
    print('generic buckets',{k:val for k,val in h.items() if 'generic' in k})"
    module swiftfixture total 377 declarations 377
    accepted 171 refused 206
    reason buckets 56 sum 206
    generic buckets {'generic receiver parent': 5, 'generic: generic signature': 3}

At `bf4f9e7` the same command printed `total 350`, `accepted 162 refused 188`,
`reason buckets 54 sum 188`, `{'generic receiver parent': 3, 'generic: generic
signature': 3}`.

**Zero removals, both sets.** The accepted-identity set diff and the
all-identity set diff against `bf4f9e7` are:

    accepted REMOVED: []
    identity REMOVED: []
    identity ADDED: 27
    accepted ADDED: 9
      + swiftfixture..t1cxHeldUnit:=H.Type#false->Swift.Int
      + swiftfixture..t1cxLayoutSize:=T.Type#false->Swift.Int
      + swiftfixture..t1cxUnit:=T.Type#false->Swift.Int
      + swiftfixture.T1cxElem.base.getter
      + swiftfixture.T1cxElem.extra.getter
      + swiftfixture.T1cxElem.init(base: Swift.Int, extra: Swift.Int, more: Swift.Int)
      + swiftfixture.T1cxElem.more.getter
      + swiftfixture.T1cxPlain.base.getter
      + swiftfixture.T1cxPlain.init(base: Swift.Int)

### The honest numerator

**T1c binds three fixture declarations, at ten substitutions.** The three are
`t1cxLayoutSize`, `t1cxUnit` and `t1cxHeldUnit`; the substitutions and the
values Swift itself computes for them are:

| Substitution | Swift's answer | What it exercises |
| --- | --- | --- |
| `t1cxLayoutSize<Swift.Int>` | 8 | the accessor path with no generic argument |
| `t1cxLayoutSize<swiftfixture.T1cxElem>` | 24 | the same, for a resilient nominal |
| `t1cxLayoutSize<T1cxBox<Swift.Int>>` | 16 | one generic argument, instantiated |
| `t1cxLayoutSize<T1cxBox<T1cxElem>>` | 32 | the same accessor, a different instantiation |
| `t1cxLayoutSize<T1cxBox<T1cxBox<Swift.Int>>>` | 24 | the acquisition order is a dependency order |
| `t1cxLayoutSize<T1cxPair<Swift.Int, T1cxElem>>` | 40 | two generic arguments, in x1 and x2 |
| `t1cxLayoutSize<T1cxPair<T1cxElem, Swift.Int>>` | 56 | the same two, exchanged |
| `t1cxUnit<swiftfixture.T1cxElem>` | 41 | an unconditional conformance |
| `t1cxUnit<T1cxBox<T1cxElem>>` | 41007 | a conditional conformance, holding |
| `t1cxHeldUnit<T1cxBox<T1cxElem>>` | 900041 | two witness tables, one for a dependent member |

Measured, not asserted. The fixture is built the way the test harness builds
it, and a ten-line Swift program calls each declaration and prints the answer:

    $ swiftc -language-mode 5 -emit-library -enable-library-evolution \
        -module-name swiftfixture -emit-module -emit-module-path swiftfixture.swiftmodule \
        -o libswiftfixture.dylib internal/fixture/fixture.swift
    $ swiftc -language-mode 5 -I . -L . -lswiftfixture \
        -Xlinker -rpath -Xlinker . main.swift -o t1cmain
    $ DYLD_LIBRARY_PATH=. ./t1cmain
    Swift.Int 8
    T1cxElem 24
    Box<Int> 16
    Box<Elem> 32
    Box<Box<Int>> 24
    Pair<Int,Elem> 40
    Pair<Elem,Int> 56
    unit Elem 41
    unit Box<Elem> 41007
    held Box<Elem> 900041

The three fixture declarations that moved from refused to accepted are new
declarations, appended, exactly as T1b's were. **No previously refused
declaration became accepted.** In particular indices 225-227
(`SwiftwitnessyBox.init/zeta/alpha`) are untouched: clearing the
`generic receiver parent` gate alone would move them into
`receiver parent has inheritance or conformance`, which is a bucket move and not
an admission, and T1c does not claim it.

### The SDK ceiling

[PROVED by a scratch program, host- and SDK-dependent, not a release gate.] The
program walks every `.swiftinterface` under an SDK, classifies each declaration
with the shipped `swiftinterface`, and counts the ones whose shape T1c admits.
It lives outside the repository because it is a census and not a gate.

    $ go run . /Library/Developer/CommandLineTools/SDKs/MacOSX26.5.sdk
    interfaces 888 declarations 262098 generic 41148 generic-runtime 12452
    shape, conformance requirements in the declaring module, value parameters   occurrences 12 distinct 3
    shape, conformance requirements, value parameters                           occurrences 46 distinct 12
    shape, no requirement, metatype parameters                                  occurrences 32 distinct 8
    shape, no requirement, value parameters                                     occurrences 20 distinct 5

The `12452` reproduces T1b's figure exactly, which is a cross-check on the
sweep, and `46 occurrences / 12 distinct` reproduces the T1c survey's count of
the requirement-carrying shape.

The number that matters is the first line: **3 distinct SDK declarations** have
the T1c conformance shape *and* state their requirement on a protocol their own
module declares, which is the condition under which the conformance is decidable
from the interface being read. They are
`Distributed.buildDefaultDistributedRemoteActorExecutor`,
`Swift._getDefaultErrorCode` and `Swift._getErrorEmbeddedNSError`. This is a
**shape** ceiling: none of the three has been checked for whether its
substituted types are admissible, so it is an upper bound on a number that is
not yet 3. `SwiftUI._makeUIHostingView [Content : SwiftUICore.View]`, the one on
the T2/AnyView path, is in the 12 and not in the 3, because `SwiftUICore.View`
is another module's protocol.

## Gates

| Gate | Where | What it proves | Tag |
| --- | --- | --- | --- |
| `TestMangleFuncRequirements` | `swiftmangle/requirement_test.go` | six constrained or metatype-carrying symbols, byte for byte against symbols read out of compiled dylibs with `nm`, including the associated-type `Rp` form and requirements at parameter indices 0, 1 and 2 | untagged |
| `TestMangleFuncRequirementRefusals` | same | six shapes the mangler must refuse rather than spell plausibly | untagged |
| `TestMangleFuncSwiftEquatableRequirement` | same | a standard protocol in requirement position is `SQ`, not `s9Equatable` | untagged |
| `TestT1cInstantiatesAndAcquires` | `swiftgen/conformance_admission_test.go` | the dependency order of two metadata acquisitions, the accessor's generic argument in x1, the protocol descriptor symbol, the conformance recorded as conditional, and the three trailing words in x0, x1, x2 | untagged |
| `TestT1cAnUnconditionalConformanceIsNotConditional` | same | the control on the conditional flag | untagged |
| `TestT1cADependentMemberIsAcquiredForTheMemberNotTheParent` | same | with two conformances that both answer, the second witness is queried for the member's metadata and not the parent's, and the four trailing words are in order | untagged |
| `TestT1cADependentMemberBoundToANonConformerIsRefused` | same | the generation-time absence side of a dependent-member requirement | untagged |
| `TestT1cRefusals` | same | seventeen refusals, each produced by the machinery that produces it | untagged |
| `TestT1cDuplicateSubstitutionIsRefused` | same | two substitutions that would share one method name | untagged |
| `TestT1cGenericEntryPointDoesNotResolve` | same | the constrained entry point is probed, requirement text and all | untagged |
| `TestT1bRefusals` | `swiftgen/substitution_admission_test.go` | twenty-one refusals, two of them at their new values (see Changed expectations) | untagged |
| `TestT1cInstantiatedMetadataIsNotASymbol` | `swiftgen/testdata/t1cconformance/`, copied into the generated package | the image exports no `$s12swiftfixture7T1cxBoxVN`; two instantiations differ; the same one repeats | untagged, via `TestGenerateFixture` |
| **`TestT1cConditionalConformanceBothSides`** | same | **the gate of record**: the holds side acquires a table and the call returns 41007; the absent side runs the same query for `T1cxBox<Swift.Int>` and is refused by name. Both subtests execute; neither skips | untagged, via `TestGenerateFixture` |
| `TestT1cWrongWitnessIsObservable` | same | one entry point, one metadata pointer, three witness tables, three different integers — 41007, 41, 555 — and no fault | untagged, via `TestGenerateFixture` |
| `TestDifferential` (generated) | `swiftgen/testdata/gen*/swiftfixture_verify_test.go` | ten T1c rows against the values Swift itself computes, through instantiated nominal metadata | untagged, via `TestGenerateFixture` |
| `TestB0LedgerGate` | `swiftgen/ledger_gate_test.go` | the regenerated conformance matches the frozen ledger exactly | untagged |
| **`TestT1cMetadataAndWitnessTeeth`** | `swiftgen/conformance_teeth_darwin_test.go` | five mutations, each rewriting the generated package on disk and read back: the conformance queried for the wrong type, the two generic arguments exchanged, a nested instantiation's dependency rewired, the dependent member's witness taken from the parent, and the two witness tables exchanged | `swiftgenmutation` |
| **`TestT1cAbsenceGateTeeth`** | same | deleting the refusal the absence side asserts makes the absence subtest red while the presence subtest stays green | `swiftgenmutation` |
| `TestMutationManifestIsTheTaggedSuite` | `swiftgen/mutationmanifest_test.go` | the six new tagged cases are recorded with their gate, null control and a unique anchor | untagged |
| `TestChildTestingTeethAreTagged` | same | no untagged test reaches the child `go test` runner | untagged |

### Presence and absence, both executing

The mandatory gate. Both sides run in the ordinary command, in the generated
package, against the same runtime query. Neither is a `t.Skip`. Below is the
generated package's own `go test -v` output, captured from a package generated
by the shipped generator:

    === RUN   TestT1cInstantiatedMetadataIsNotASymbol
    --- PASS: TestT1cInstantiatedMetadataIsNotASymbol (0.00s)
    === RUN   TestT1cConditionalConformanceBothSides
    === RUN   TestT1cConditionalConformanceBothSides/the_condition_holds
    === RUN   TestT1cConditionalConformanceBothSides/the_condition_does_not_hold
    --- PASS: TestT1cConditionalConformanceBothSides (0.00s)
        --- PASS: TestT1cConditionalConformanceBothSides/the_condition_holds (0.00s)
        --- PASS: TestT1cConditionalConformanceBothSides/the_condition_does_not_hold (0.00s)
    === RUN   TestT1cWrongWitnessIsObservable
    === RUN   TestT1cWrongWitnessIsObservable/the_conditional_table_for_T1cxBox<T1cxElem>_:_T1cxUnit
    === RUN   TestT1cWrongWitnessIsObservable/the_element's_own_table,_T1cxElem_:_T1cxUnit
    === RUN   TestT1cWrongWitnessIsObservable/the_unconditional_table_for_the_other_protocol,_T1cxBox_:_T1cxTag
    --- PASS: TestT1cWrongWitnessIsObservable (0.00s)
        --- PASS: TestT1cWrongWitnessIsObservable/the_conditional_table_for_T1cxBox<T1cxElem>_:_T1cxUnit (0.00s)
        --- PASS: TestT1cWrongWitnessIsObservable/the_element's_own_table,_T1cxElem_:_T1cxUnit (0.00s)
        --- PASS: TestT1cWrongWitnessIsObservable/the_unconditional_table_for_the_other_protocol,_T1cxBox_:_T1cxTag (0.00s)

Why the absence side is not a differential row: `t1cxUnit(T1cxBox<Int>.self)`
does not compile in Swift, which is exactly what "the conformance does not hold"
means. So there is no Swift value to compare against, and the absence side
instead executes the lookup and requires the named refusal
`swiftfixture.T1cxBox<Swift.Int> does not conform to swiftfixture.T1cxUnit`.

Why the presence side means anything: `TestT1cWrongWitnessIsObservable` calls
one entry point with one metadata pointer and three different tables, and
requires 41007, 41 and 555. None of the three faults. A wrong witness table is
not a crash — it is another function of the same shape — and that is the
specification's section 3.2.

### The absence gate, proved by mutation

RULE 3. Null control first, on a scratch tree: `generate(t)` writes a fresh
generated package under `swiftgen/testdata/genNNNN`, the mutation rewrites the
file on disk, the file is read back before any survivor is believed, and the
child `go test` must fail with the named subtest red.

The mutation deletes exactly the refusal the absence side asserts:

    -	wt, ok := ty.Conformance(p)
    -	if !ok {
    +	wt, ok := ty.Conformance(p)
    +	_ = ok
    +	if false {

Observed:

    === RUN   TestT1cAbsenceGateTeeth
    === RUN   TestT1cAbsenceGateTeeth/an_absent_conformance_answered_with_a_nil_table
    --- PASS: TestT1cAbsenceGateTeeth (26.11s)
        --- PASS: TestT1cAbsenceGateTeeth/an_absent_conformance_answered_with_a_nil_table (12.68s)

The case fails unless the null control passed first, the mutation is present in
the file on disk, the child run did not pass, the child run got past the build,
`--- FAIL: TestT1cConditionalConformanceBothSides/the_condition_does_not_hold`
appears, and `--- PASS:
TestT1cConditionalConformanceBothSides/the_condition_holds` also appears. The
last of those is what says the mutation is anchored on the absence side rather
than breaking the package.

### The wrong-witness discriminator, proved by mutation

The mutation supplies the element's metadata to the conformance query instead of
the box's. The query still answers — `T1cxElem` does conform to `T1cxUnit` — and
the table it answers with dispatches `T1cxElem.unit()`:

    -	w0, err := lib.witness(m1.R1, lib.protoSwiftfixtureT1cxUnit, "swiftfixture.T1cxBox<swiftfixture.T1cxElem>", "swiftfixture.T1cxUnit")
    +	w0, err := lib.witness(m0.R1, lib.protoSwiftfixtureT1cxUnit, "swiftfixture.T1cxBox<swiftfixture.T1cxElem>", "swiftfixture.T1cxUnit")

The case requires the exact disagreement
`t1cxUnit<swiftfixture.T1cxBox<swiftfixture.T1cxElem>>/0: Go = 41, Swift =
41007`, not merely a failure. Requiring only "the differential failed" would
credit a build error or a fault; requiring only "it differs" would be satisfied
by a wrong implementation, because 41 and 41007 are each other's wrong answers.

    === RUN   TestT1cMetadataAndWitnessTeeth
    === RUN   TestT1cMetadataAndWitnessTeeth/the_conformance_queried_for_the_element_rather_than_for_the_box
    === RUN   TestT1cMetadataAndWitnessTeeth/the_two_generic_arguments_of_a_metadata_accessor_exchanged
    === RUN   TestT1cMetadataAndWitnessTeeth/a_nested_instantiation_handed_its_grandchild's_metadata
    === RUN   TestT1cMetadataAndWitnessTeeth/the_dependent_member's_witness_taken_from_the_box_rather_than_the_element
    === RUN   TestT1cMetadataAndWitnessTeeth/the_two_witness_tables_exchanged
    --- PASS: TestT1cMetadataAndWitnessTeeth (63.23s)
        --- PASS: TestT1cMetadataAndWitnessTeeth/the_conformance_queried_for_the_element_rather_than_for_the_box (12.27s)
        --- PASS: TestT1cMetadataAndWitnessTeeth/the_two_generic_arguments_of_a_metadata_accessor_exchanged (11.26s)
        --- PASS: TestT1cMetadataAndWitnessTeeth/a_nested_instantiation_handed_its_grandchild's_metadata (11.54s)
        --- PASS: TestT1cMetadataAndWitnessTeeth/the_dependent_member's_witness_taken_from_the_box_rather_than_the_element (12.20s)
        --- PASS: TestT1cMetadataAndWitnessTeeth/the_two_witness_tables_exchanged (2.53s)

The exact integers each case requires:

| Case | Required disagreement |
| --- | --- |
| the conformance queried for the element rather than for the box | `Go = 41, Swift = 41007` |
| the two generic arguments of a metadata accessor exchanged | `Go = 56, Swift = 40` |
| a nested instantiation handed its grandchild's metadata | `Go = 16, Swift = 24` |
| the dependent member's witness taken from the box rather than the element | `Go = 941007, Swift = 900041` |
| the two witness tables exchanged | *no integer* — see below |

### The one case that is not an exact integer

Exchanging the two witness tables does **not** return a plausible number on this
host. The callee loads a function pointer out of a table of the wrong shape and
dies inside the call:

    === RUN   TestDifferential
    SIGILL: illegal instruction
    ...
    github.com/tmc/swiftgo/swiftgen/testdata/genNNNN.(*Handle).T1cxHeldUnitOfT1cxBoxOfT1cxElem(...)

[RULE 4] The case is recorded as caught by the frame the crash names, not by a
signal number: which fault a wrong function pointer produces is a property of
what happened to be at that address, and is not a property of the ABI. It is
therefore **not** the gate of record; the exact-integer cases above are.

## Disclosed limits

Every shape T1c still refuses, each with the string the machinery produces.
`TestT1cRefusals` and `TestT1bRefusals` are these rows.

**Signature shapes**

- a declaration that is not a top-level function — a generic member's signature
  carries its enclosing type's parameters as well, which is not encodable;
- a parameter pack, an unread generic parameter list;
- a dependent member written in a parameter's type or in the result — *"dependent
  member A.Element; no associated type is resolved, so no metadata for it can be
  passed"*. A dependent member in a **requirement** is now honoured; one in a
  signature is not, because the call would have to produce or receive a value
  whose type nothing names;
- a concrete parameter beside a substituted one;
- a parameter carrying a value beside one carrying a metatype — *"some parameters
  carry a value and some carry a metatype; a call carrying both is unmeasured"*;
- a type parameter no parameter's type names;
- a Void or tuple result, a result naming a type parameter, an indirect result,
  a result shape `shapeOf` cannot lower;
- a name that is not spellable as a Go identifier;
- a declaration out of reach at the minimum target.

**Requirement shapes**

- a same-type, layout or superclass requirement — keeps the string T1a gave it;
- an inverse constraint — *"is an inverse constraint; it withdraws a default
  conformance rather than stating one, so there is no witness table to acquire"*;
- a marker protocol (`Sendable`, `Copyable`, `Escapable`) — *"names a marker
  protocol; the compiler checks it and emits no descriptor and no witness table,
  so there is nothing to acquire"*;
- a conformance requirement on a protocol another module declares — *"is declared
  by another module; whether a substitution conforms to it cannot be decided
  from this interface"*. This is the limit that keeps the SDK numerator at 3;
- a requirement on a member of a member (`H.Element.Index`);
- a requirement on a dependent member the substitution does not bind;
- a substituted type, or a bound dependent member, that does not conform.

**Substitution shapes**

- a substituted type that is not module-qualified, is nested, is of a third
  module, or has no top-level declaration in this one;
- a nominal of three or more type parameters — one and two generic arguments are
  measured, three is refused;
- unbalanced angle brackets;
- a **value** of a bound generic nominal. Its metadata instantiates; a value of
  it can only come from its own initializer, and no generic nominal has one
  bound, so `T1cxBox<T1cxElem>` is a metatype argument and never a value
  argument;
- a substituted `Bool`, `Double`, `Float`, `String`, `Array` or hashed
  collection as a value, unchanged from T1b;
- a resilient struct whose initializer is not bound;
- two substitutions of one declaration that produce the same Go method name. A
  substitution's `Members` are **not** part of the generated name, so two
  substitutions differing only in `Members` collide and are refused by that row.

**Not built**

- **The associated-type walk.** `H.Element` is resolved from
  `Substitution.Members`, which the caller writes, and not by calling
  `swift_getAssociatedTypeWitness` or by reading the conformance's typealias out
  of the interface. `swiftinterface` does not parse a typealias at all, so the
  interface cannot say what `H.Element` is. What checks the caller's answer is
  the differential: the Swift side resolves `H.Element` itself, so an entry
  naming the wrong type is a witness table for the wrong type and a wrong
  integer — proved by the tooth *the dependent member's witness taken from the
  box rather than the element*, which is that exact mistake and reddens with
  `Go = 941007, Swift = 900041`. It is checked, not walked; the walk is not
  built.
- **Generation-time execution of Swift.** `Generator.Probe` is symbol resolution
  only. The conformance decision is made by reading the interface, not by
  calling into the library.
- **A witness that re-enters Go.** T1c is outbound only: metadata and witness
  pointers are ordinary integer argument words, no Go-assembly entry point and
  no inbound callback is added, so the x27 hazard of
  `docs/specs/c1a-outbound-closure-2026-08-15.md` does not apply. If a later
  slice reaches a protocol requirement satisfied by a Go-provided closure —
  which is the shape T2/AnyView will want — the C1a gate applies in full, and
  any probe must be gated on `objdump` showing a pc-relative materialisation
  through R27 in the probe body.
- **Pinning.** Nothing here pins: metadata and witness pointers are
  Swift-owned, and no Go memory is handed to Swift by these calls. A slice that
  constructs a generic nominal's storage will need a `runtime.Pinner`, as B3c
  and G2h do.

**Unreached guards, kept and disclosed**

Three error-propagation guards in `swiftgen/generic.go` and
`swiftgen/conformance.go` for which no reaching input was found, kept rather
than deleted:

- `swiftmangle.MangleFunc`'s error in `bindSubstitution` (*"cannot be
  mangled"*). Every shape the mangler refuses is refused earlier by
  `genericSignature`.
- `swiftmangle.MangleMetadataAccessor`'s error in `resolveMetadata` (*"metadata
  accessor cannot be mangled"*). The module and name are already vetted.
- `swiftcall.Plan.Validate`'s error in `bindSubstitution` (*"no executable call
  plan"*). [INFERRED] The explicit budget check above it refuses more than eight
  placements, and every placement is one whole integer register, so no plan this
  file builds can fail validation. That is an argument, not a measurement, and
  the T1c survey's warning stands: a guard deleted on an argument rather than a
  measurement is how the dead-branch rule gets misapplied in the other
  direction. It is kept, it is disclosed here, and it is the executor's contract
  check for whoever widens the budget next.

The per-binding witness error return is **not** in that list: it is the path the
absence-side gate executes, through `lib.witness`, and the tooth above proves it
discriminates.

## Timings

[RULE 4] Observed samples on this host, not bounds and not properties of the
code. The tagged run's wall time depends on what else the machine is doing;
every case regenerates the fixture package and runs a child `go test` over it.

- `TestT1cMetadataAndWitnessTeeth`: 63.23 s for five cases and their null
  control, one observed run on the shipped tree.
- `TestT1cAbsenceGateTeeth`: 26.11 s for one case and its null control, one
  observed run on the shipped tree.
- `go test -count=1 ./...`: the slowest package is `swiftarray` at 103.5 s;
  `swiftgen` itself is 20.6 s. One observed run.
- `go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/`:
  1203.3 s. T1b's record doc reports 778 s, 819 s and 893 s for the same
  command across observed runs before T1c, so the six cases T1c adds — each
  regenerating the fixture package and running a child `go test` over it — cost
  roughly the difference. That is one sample against three, on a host doing
  other work, and it is not a bound.

## Release commands

Both were run on the tree this document ships with.

### `go test -count=1 ./...`

    $ go test -count=1 ./...
    ?   	github.com/tmc/swiftgo/cmd/swiftcensus	[no test files]
    ok  	github.com/tmc/swiftgo/cmd/swiftgo	1.492s
    ?   	github.com/tmc/swiftgo/example/swiftuicounter	[no test files]
    ok  	github.com/tmc/swiftgo/internal/census	1.418s
    ok  	github.com/tmc/swiftgo/internal/cgofreeprobe	3.941s
    ok  	github.com/tmc/swiftgo/internal/dl	0.374s
    ok  	github.com/tmc/swiftgo/internal/objcblock	4.119s
    ok  	github.com/tmc/swiftgo/internal/swiftuiprobe	1.181s
    ok  	github.com/tmc/swiftgo/internal/swiftuiprobe/v2gen	1.040s
    ok  	github.com/tmc/swiftgo/swiftarray	103.536s
    ok  	github.com/tmc/swiftgo/swiftcall	23.680s
    ok  	github.com/tmc/swiftgo/swiftclosure	10.418s
    ok  	github.com/tmc/swiftgo/swiftgen	20.632s
    ok  	github.com/tmc/swiftgo/swifthashed	7.542s
    ok  	github.com/tmc/swiftgo/swiftinterface	2.623s
    ok  	github.com/tmc/swiftgo/swiftmangle	29.549s
    ok  	github.com/tmc/swiftgo/swiftruntime	18.278s
    ok  	github.com/tmc/swiftgo/swiftstring	8.992s
    ok  	github.com/tmc/swiftgo/swiftui	4.697s
    EXIT=0

### `go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/`

    $ go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/
    ok  	github.com/tmc/swiftgo/swiftgen	1203.314s
    EXIT=0

A Go build tag adds files, so the tagged run is a strict superset of the
`swiftgen` package's ordinary run.

## Files

Product:

- `internal/fixture/fixture.swift` — the T1c block, appended.
- `swiftmangle/function.go` — `Func.Requirements`, `Requirement`,
  `appendRequirement`, `appendProtocol`, `genericParamIndex`.
- `swiftmangle/symbol.go` — the metatype spelling in `appendTypeSpelling`.
- `swiftgen/conformance.go` — new. `MetadataBinding` with its generic
  arguments, `WitnessBinding`, `resolveMetadata`, `splitBoundGeneric`,
  `conformanceFacts`, `conforms`, `protocolDescriptor`, `markerProtocols`.
- `swiftgen/generic.go` — `Substitution.Members`, `genericShape`,
  `conformanceRequirement`, `HiddenWord`, the rewritten `genericSignature` and
  `bindSubstitution`, `substitutedValue`, the bound-generic naming,
  `witnessBindings`.
- `swiftgen/swiftgen.go` — `Binding.Metatypes`/`Witnesses`/`Hidden`,
  `Result.Witnesses`, the protocol fields and the `witness` helper on the
  generated handle, `packageUsesRuntime`, `protocolVar`, `nominalKind` for a
  generic nominal, `receiverRefusal` through `verdictReason`.
- `swiftgen/emit_shape.go` — the metadata acquisitions with their arguments, the
  witness acquisitions, the trailing-word list.

Tests and data:

- `swiftmangle/requirement_test.go` — new.
- `swiftgen/conformance_admission_test.go` — new.
- `swiftgen/conformance_teeth_darwin_test.go` — new, `swiftgenmutation`.
- `swiftgen/testdata/t1cconformance/zz_t1cconformance_test.go` — new, copied
  into the generated package.
- `swiftgen/swiftgen_darwin_test.go` — the T1c substitutions, the gate file, the
  golden lists.
- `swiftgen/substitution_admission_test.go` — the two changed expectations.
- `swiftgen/mutationmanifest_test.go` — the six new tagged cases.
- `swiftgen/testdata/swiftfixture.ledger.json` — regenerated.
- `docs/specs/generics.md` — §7 Q3 restated with the two-witness measurement.

## Found and not fixed here

- **A multi-parameter generic nominal's ledger identity is truncated.** Index
  369 of the fixture ledger reads `swiftfixture..T1cxPair<A,`: the parser's
  `headerName` cuts a declaration's name at whitespace, so `T1cxPair<A, B>`
  loses its tail. `T1cxBox<T>` survives because it has no space. T1c is the
  slice that put the first multi-parameter generic nominal in the fixture and so
  the slice that exposed it. It is cosmetic for T1c — `nominalBaseName` cuts at
  `<` and the accessor is mangled on the unbound nominal — but it is a wrong
  string in a checked-in ledger, and fixing `headerName` would move identities
  across the SDK census, which is not a change to make inside this slice.
- **Nit #61 is half fixed.** `swiftinterface.Classify` still names an inverse
  constraint and a marker protocol as conformance requirements, so the T1a
  verdict text for the 768 generic-runtime SDK declarations that carry one is
  unchanged. What T1c adds is the refusal that matters once real tables are
  being acquired: `swiftgen` names both by their own reason before it tries to
  find a table. A `RequirementInverse` kind in `swiftinterface` remains open, and
  it moves checked-in expectation values across the SDK census when it lands.
- **`swiftinterface` does not parse a typealias.** That is what forces
  `Substitution.Members` to be a caller input. A parser that read the typealias
  inside a conformance extension would let the generator derive `H.Element`, and
  would also close the ordering question the extension frame would raise (a
  typealias printed after a member is not seen by that member).
- **Nit #64's first two items were already answered at `bf4f9e7`.** [READ] The
  T1b record doc's Gates table says "eight hidden placements" at line 433, not
  seven, and its timing paragraph at line 636 already reads "778 s, 819 s and
  893 s across observed" runs. Nothing was changed for them.

## What T1c does not close

T1 is closed for the shape T1c admits and no wider. The three things a caller
most wants next, in the order they block:

1. **A value of a generic nominal.** `T1cxBox<T1cxElem>` can be described to
   Swift and cannot be built by Go. That is what indices 225-227 of the ledger
   are waiting for, and it is what a generic SwiftUI composition will need
   first.
2. **A conformance to another module's protocol.** The decidability rule is what
   keeps the SDK numerator at 3, and `SwiftUICore.View` is on the wrong side of
   it. Widening it means enumerating a protocol's conformances across images,
   not across one interface.
3. **The associated-type walk.** Until it exists, a dependent member is a
   caller's claim that the differential checks, not a fact the generator derived.
