# D1 — dispatch closure

Date: 2026-08-17.
Host: macOS 26.6.1 (25G76), arm64. Apple Swift 6.3.3 (swiftlang-6.3.3.1.3),
swift-driver 1.148.6, target arm64-apple-macosx26.0. Every number below is from
this host and this toolchain; a pass count or a timing is not a property of the
code.

D1 closes the gap between "a Swift declaration exists" and "a Swift declaration
can be called", for the four routes a member is reached by: the direct symbol, a
dispatch thunk, a static entry whose self register carries type metadata, and a
protocol witness read out of a witness table.

## What landed

### 1. `swiftdispatch`, a new package

`swiftdispatch` performs the four routes. It is a runtime library, not a code
generator: nothing in a generated package calls it yet (see "What this does not
do").

- `Resolve(rt, mangled, self)` decides the route **from the image's symbol
  table**, not from the declaration's spelling. If `<mangled>Tj` is exported the
  thunk is used; otherwise the direct symbol is. `final`, `open` and `public` are
  never consulted, because under `-enable-library-evolution` none of the three
  decides it: the fixture's `D1xThunkBase` is `public` and not `open`, is
  subclassed only inside its own module, and is still thunked, with its direct
  body emitted as a local symbol.
- `Call` / `CallStatic` place the self register. A metatype call with a zero self
  register is refused by name rather than made.
- `OpenProtocol(rt, mangled, parsedProtocol)` resolves `<mangled>TL` and
  `<mangled>Mp`, and **refuses** a protocol whose printed requirement order
  `swiftinterface` could not recover.
- `Protocol.Slot(requirement)` computes the witness table index at run time as
  `(<requirement>Tq − <protocol>TL) / 8`. No index is written down anywhere in
  the package or its tests.
- `Conformance` is obtained by a runtime conformance query, never by dlsym of a
  `WP` symbol, and carries the conforming type's metadata beside the table.
- `Conformance.Call` / `CallStatic` append the Self metadata and the Self witness
  table **after every formal argument**, in that order, and let `swiftcall`
  place them. No register is reserved for either.

Measured on the fixture at this HEAD, and the reason the last point is stated
that way:

```
$ objdump -d --disassemble-symbols='_$s12swiftfixture9D1xInputsP6originSiyFZTj' libswiftfixture.dylib
    ldr x8, [x1, #0x20]   ; 0 integer formals -> table in x1
$ objdump -d --disassemble-symbols='_$s12swiftfixture9D1xInputsP8exchangeyS2izFTj' libswiftfixture.dylib
    ldr x8, [x2, #0x10]   ; 1 integer formal  -> table in x2
```

[PROVED] The requirement descriptors of `D1xInputs` sit at stride 8 after
`...D1xInputsTL`, giving `Element` = 1, `exchange` = 2, `fromElement` = 3,
`origin` = 4, `fallible` = 5, `chained` = 6 — and the thunk slot offsets
0x10/0x18/0x20/0x28/0x30 agree with the same arithmetic, computed two
independent ways (`nm` subtraction and the compiler's own constant).

[PROVED] The associated-type parameter travels by address even when the
associated type is `Swift.Int`: the witness's first instruction is `ldr x0,[x0]`.

[PROVED] A class conformer of a protocol that is not `AnyObject`-constrained
receives the **address of the reference** in the self register: its witness
begins `ldr x20,[x20]` where the struct conformer's does not.

[PROVED] `D1xThunkBase.make`, an overridable `class func`, has the thunk
`ldr x8,[x20,#0x80]; blr x8`. The self register is confirmed by variation, not by
assumption: the same thunk called with the base's metadata and with the
subclass's metadata returns the base's and the subclass's answers.

### 2. Fixture — the `D1x` family

`internal/fixture/fixture.swift` gains:

- `protocol D1xInputs` with `associatedtype Element` and five requirements:
  `exchange(_ a: inout Int)` (mutating + inout), `fromElement(_ e: Element)`
  (associated-type input), `static func origin()` (metatype self),
  `fallible(_:) throws`, and `chained(_:)`, satisfied by a protocol-extension
  default whose body calls `Self.origin()` and therefore reads **both** trailing
  words.
- `D1xStructImpl` (resilient struct conformer) and `D1xClassImpl` (final class
  conformer of the same, unconstrained protocol).
- `D1xFinalBox`, a final class: direct symbol exported, no thunk.
- `D1xThunkBase` / `D1xThunkSub`, a non-final pair: direct bodies local, only the
  thunks exported, and the two answer differently so the pair can tell a thunk
  from the superclass body.
- Swift oracles as `static` methods in extensions, so `swiftgen` does not bind
  them and every comparison is against Swift rather than a Go-side constant.

The five shapes the Swiftwitnessy family already covered — nullary, arguments,
mutation, throwing, stack spill — were **not** duplicated. The gates dispatch
through `SwiftwitnessyShapes` for those and through `D1xInputs` for the rest.

### 3. `swiftinterface` — requirement order is retained

- `Protocol.Requirements []ProtocolRequirement`, in printed order, including
  associated types, each carrying its index into `File.Decls` (or −1).
- `DeclKind` gains `KindProtocol` and `KindAssociatedType`. A protocol
  requirement's `ParentKind` is now `KindProtocol`, so there is at last a
  **positive** predicate for "this Decl is a protocol requirement"; before D1 the
  only test was `Scope == ScopeType && ParentKind == ""`, which is also what an
  unread enclosing scope looks like.
- `Protocol.RequirementOrderWhy` names the shape whose printed body is not the
  requirement list: a `@_marker` protocol (no descriptor, no table), an `@objc`
  protocol (reached by selector), and a **refining** protocol (its table leads
  with a slot holding the inherited protocol's table, and the inherited
  requirements are printed in the other protocol's body).

The order is retained as a source fact and as the input to that refusal. It is
**not** used as an index anywhere. `TestD1RequirementOrderIsRetainedAndIsNotAnIndex`
asserts both halves, including that `chained`'s slot is neither its printed
position (5) nor its position among the value requirements (4).

### 4. `swiftgen` — the blanket refusal split, and one route generated

`swiftgen/swiftgen.go` `receiverRefusal` no longer answers four unrelated
mechanisms with one string. Two mechanisms are now named, and the classifier's
own verdict — which the blanket string used to overwrite for every protocol
requirement — now reaches the ledger:

```go
if d.ParentKind == swiftinterface.KindProtocol {
        if d.Verdict != swiftinterface.VerdictDirect {
                return verdictReason(d)
        }
        return "protocol requirement; witness dispatch is unmeasured — the entry point is a witness table slot, not a symbol"
}
if d.ParentKind == swiftinterface.KindClass && d.Kind == swiftinterface.KindFunc && !d.IsFinal && !d.ParentFinal {
        return "non-final class method; dispatch thunk dispatch is unmeasured — the direct symbol is local and only the thunk is exported"
}
```

Non-final dispatch stays refused, by a reason that says it is unmeasured, which
is what the roadmap asked for.

One route is genuinely generated: `D1xFinalBox` is a final class with no
inheritance and no conformance, so the existing receiver rule admits it and
`swiftgen` emits `D1xFinalBox.code(_:)`, `D1xFinalBox.seed.getter` and
`D1xFinalBox.init(seed:)`.

Be precise about what is new here. A final class receiver was already accepted
before D1 — `T3xBox` is one, with its property and its initializer — so the
class receiver rule is not D1's. What was not there is a **method** on one:
every accepted receiver method in the ledger before D1 belonged to a struct
(`AccS1.weighted`, `AccS5.weighted`, the `E1xHost` and `E1xMovedStruct`
members). `D1xFinalBox.code(_:)` is the first generated direct call to a final
class method, and it is generated by a rule that already existed, applied to a
fixture declaration that did not.

### 5. Gates

`swiftdispatch/dispatch_darwin_arm64_test.go`, all green on this host:

| gate | what it compares |
| --- | --- |
| `TestD1NullaryWitnessAgreesWithSwift` | one requirement, one comparison, no second call |
| `TestD1WitnessCallsAgreeWithSwift` | the six shapes: nullary, arguments, mutation, throwing, stack spill, associated metadata/witness inputs |
| `TestD1InOutAndAssociatedTypeInputs` | inout, associated-type input, throwing, static requirement through the table, metadata/witness inputs |
| `TestD1ClassConformerSelfIsTheAddressOfTheReference` | the same requirements against a class conformer |
| `TestD1RouteComesFromTheSymbolTable` | direct vs thunk, and the thunk on a subclass instance |
| `TestD1StaticMetatypeCallSelectsTheOverride` | the metatype in the self register selects the override; a zero is refused |
| `TestD1RequirementOrderIsRetainedAndIsNotAnIndex` | order retained; slot is not the position |
| `TestD1UnrecoverableRequirementOrderIsRefusedByName` | a refining protocol is refused, naming "refines" |

Every comparison is against Swift's own compiled entry point for the same
receiver. Each mutation gate has a second assertion that the control actually
moved (`bump` changed the storage; the inout argument was written back; the two
metatypes disagree), so a case cannot pass by both sides doing nothing.

### 6. Teeth

`swiftgen/dispatch_teeth_darwin_test.go`, run by `runTreeMutationTeeth` over a tar copy
of the tree (never a checkout), null control first, artifact re-read off disk
after the rewrite, and a run that never reached the gate rejected as a build
error rather than credited:

| tooth | gate | caught by |
| --- | --- | --- |
| the adjacent witness word selected | `TestD1NullaryWitnessAgreesWithSwift` | **an assertion with a number** |
| the Self witness table omitted from the witness call | `TestD1WitnessCallsAgreeWithSwift` | a fault during the gate |
| the Self metadata and the Self witness table exchanged | `TestD1WitnessCallsAgreeWithSwift` | a fault during the gate |
| a static member called with a zero self register | `TestD1StaticMetatypeCallSelectsTheOverride` | a fault during the gate |

Tooth 1, reproduced by hand in a scratch copy:

```
=== RUN   TestD1NullaryWitnessAgreesWithSwift
    dispatch_darwin_arm64_test.go:232: witness nullary = 5612731360281, Swift's own entry = 42
--- FAIL: TestD1NullaryWitnessAgreesWithSwift (0.23s)
```

Tooth 4, reproduced by hand in a scratch copy:

```
=== RUN   TestD1StaticMetatypeCallSelectsTheOverride
SIGSEGV: segmentation violation
PC=0x10b9303e0 m=0 sigcode=2 addr=0x80
```

`addr=0x80` is the vtable slot the thunk reads, `ldr x8,[x20,#0x80]`, so the
fault is the measured mechanism and not an unrelated crash.

Three of the four are caught by a fault and this is a property of the mechanism,
not a gap in the gates: a wrong slot lands on another requirement and returns an
integer, whereas an omitted, exchanged, or zeroed pointer is dereferenced and
branched through. Tooth 1 was moved onto its own single-comparison gate for
exactly this reason — in the twelve-requirement gate the run reaches a slot past
the end of the table and the process dies before any assertion is printed.

A hazard worth recording, because it would make a plausible tooth a false pass:
whether a zero metatype faults **depends on the conformer, not on the
requirement**. `D1xInputs.origin` witnessed by `D1xStructImpl`'s own static
method never reads the self register at all, so a zero there returns the right
answer. The tooth is therefore aimed at `D1xThunkBase.make`'s thunk, which does.

## Changed expectations

Nothing was deleted. Every value that moved is named here.

### `swiftgen/testdata/swiftfixture.ledger.json`

| fact | was | is |
| --- | --- | --- |
| total | 570 | 620 |
| accepted | 228 | 231 |
| refused | 342 | 389 |
| distinct reasons | 80 | 86 |

The denominator moved because the fixture gained the `D1x` family. The three new
acceptances are all `D1xFinalBox`: `seed.getter`, `init(seed:)`, `code(_:)`.

Reason histogram, every row that moved:

| was | is | reason |
| --- | --- | --- |
| 44 | 21 | `receiver parent is not a resilient struct` |
| 0 | 27 | `protocol requirement; witness dispatch is unmeasured — the entry point is a witness table slot, not a symbol` |
| 0 | 6 | `non-final class method; dispatch thunk dispatch is unmeasured — the direct symbol is local and only the thunk is exported` |
| 1 | 12 | `metatype-self: static method; self is type metadata, which is not obtained` |
| 0 | 2 | `mutating-self: mutating method; self is inout and its storage is unmeasured` |
| 0 | 1 | `objc-entry: @objc declaration; the ObjC entry is a local symbol reached by selector, with self in x0` |
| 37 | 42 | `receiver parent has inheritance or conformance` |
| 40 | 42 | `property accessor is unresolved or unsupported` |
| 13 | 17 | `deinitializer is not callable from Go` |
| 2 | 3 | `non-final class property dispatch is unmeasured` |
| 67 | 73 | `not a function; only functions are bound` |
| 0 | 4 | `unsupported-shape: member of extension swiftfixture.D1xThunkBase; extension target is not a final class` |
| 0 | 1 | `unsupported-shape: member of extension swiftfixture.D1xInputs; extension target is missing or ambiguous` |

**Read this histogram honestly.** `receiver parent is not a resilient struct`
falling from 44 to 21 is a *re-spelling plus new fixture rows*, not progress in
what can be called. Of the 44, 29 were protocol requirements and none of those
became bindable. Acceptance moved by three declarations and all three are one
final class.

Three reasons appeared because the classifier's verdict now survives instead of
being overwritten. Those are the ones the survey predicted:

- `mutating-self` reaches `SwiftwitnessyShapes.bump` and `D1xInputs.exchange`.
- `objc-entry` reaches `T2axObjC.t2axObjCCode`.
- `metatype-self` reaches `T1cxUnit.unit`, `T1cxTag.tag`, `T1cxHolder.seed`,
  `D1xInputs.origin` and seven new oracle declarations, in addition to
  `ext:SwiftwitnessyImpl.chainedOnImpl`, which was its only holder before.

`objcPing` is now spelled `non-final class method; dispatch thunk dispatch is
unmeasured`. That is accurate — measured, `objcPing` has three code
symbols, the Swift direct body, the Objective-C entry (`To`) and the dispatch
thunk (`Tj`), and only the thunk is external — but the `@objc` reason at
`swiftinterface/swiftinterface.go:1775-1776` still never reaches it. That is D2's
to fix, and it is not fixed here.

### `swiftgen/swiftgen_darwin_test.go`

- `wantAccepted` (the semicolon-joined receiver-member string): one entry added,
  `D1xFinalBox:method=code(_:),property=seed`.
- `wantIdentities`: three lines added, inserted after
  `swiftfixture.E1xMovedStruct.e1xMovedTwice->Swift.Int` —
  `swiftfixture.D1xFinalBox.seed.getter`,
  `swiftfixture.D1xFinalBox.init(seed: Swift.Int)`,
  `swiftfixture.D1xFinalBox.code:=Swift.Int#false->Swift.Int`.
- `wantReceiverReasons`: the counts above, plus two new keys.
- `{"bump", "receiver parent is not a resilient struct"}` → `{"bump", "non-final
  class method"}`. This pin was **ambiguous by construction** and is disclosed as
  such in place: the map is keyed on the base name and keeps the first
  declaration of that name, which is `Counter.bump`, so it could never witness a
  change to `SwiftwitnessyShapes.bump`. A new identity-keyed table,
  `identityRefusals`, pins both by identity. The old pin is kept, not deleted.
- `{"objcPing", "receiver parent is not a resilient struct"}` → `{"objcPing",
  "non-final class method"}`.

### `swiftgen/mutationmanifest_test.go`

Four rows added under `TestD1DispatchMutationTeeth`. No row removed.

### `docs/specs/b0-fixture-ledger-2026-08-14.md`

Two rows of the declaration-class catalogue changed value, both disclosed in
place:

- `| witness | D1 | SwiftwitnessxThree | refused: generic receiver parent |` →
  `refused: protocol requirement; witness dispatch is unmeasured`. This row was
  **already wrong at HEAD 1bcb2eb**: the ledger said `receiver parent is not a
  resilient struct`, never `generic receiver parent`. It is corrected as a
  disclosed value change and not as a cleanup.
- `| @objc selector | D2 | ObjCBox.objcPing | ... |` → the new spelling.

The frozen-denominator table at lines 14–18 (252/58/194) is untouched; it records
the original B0 freeze and the live ledger is the current number.

### Expectations that did NOT move, and were checked

- `swiftgen/swiftgen_darwin_test.go` `"non-final class property dispatch is
  unmeasured"` moved 2 → 3, but only because the fixture gained
  `D1xThunkBase.seed`. No property became bindable, and no non-final dispatch was
  admitted.
- `swiftgen/throwingreceiver_test.go:35` (`TestB4ThrowingReceiverMethodIsRefusedByName`)
  still passes, and it is not vacuous: the checks D1 inserted are all before the
  `ParentKind != KindStruct` line and none of them matches a struct receiver, so
  the throwing-receiver line is reached exactly as before.
- `swiftgen/genericrefusal_ledger_test.go:38` — the `generic-runtime` reason string is
  unchanged; D1 touched no witness-acquisition wording.
- `swiftruntime/witness_call_darwin_test.go` and
  `witness_index_darwin_test.go` — unchanged and still green. They pin no number
  D1 could move.
- `docs/specs/dispatch.md:214-216` and `docs/specs/spec.md:427-433` remain true.
  D1 assigned **none** of `VerdictDispatchUnmeasured`, `VerdictWitnessDispatch`
  or `VerdictClassDispatch`; the refusals it added are plain strings composed in
  `swiftgen`, and `Classify` still never resolves a symbol. The three verdicts are
  still declared and unassigned.

## What this does not do

- **`swiftgen` does not generate witness, thunk or static-metatype calls.** The
  only route a generated binding takes is the direct one, and the only new
  declarations it takes it for are `D1xFinalBox`'s three. The other three routes
  are implemented and gated in `swiftdispatch` and nothing generated calls them.
  A generated witness call would need a witness-index field on the handle, a
  binding shape for a receiver that is a conforming type rather than a nominal
  swiftgen wraps, and an admission rule; none of that exists.
- **A conforming type still has no receiver wrapper.** `SwiftwitnessyImpl`,
  `D1xStructImpl` and `D1xClassImpl` are all refused as receivers by `receiver
  parent has inheritance or conformance`, so even the direct entry points of a
  conforming type's own methods are unbound.
- **Requirement order is retained for a protocol's own printed body and for
  nothing else.** An inherited requirement is not in `Requirements` and is not
  reachable: a refining protocol is refused outright by `OpenProtocol`, naming
  the shape. So the honest statement is: order is retained for non-refining,
  non-`@objc`, non-marker protocols; for a refining protocol it is refused, not
  approximated.
- **No inherited-protocol slot is ever read.** `Conformance.Entry` will hand back
  the word at any slot ≥ 1, and a base-protocol slot holds a witness table rather
  than a function. Nothing in the package tells the two apart; a caller that asked
  for the wrong slot would branch to a conformance descriptor. Only slot 0 is
  refused.
- **No conditional conformance, no generic conformer, no cross-module resilient
  conformance is dispatched.** `SwiftwitnessyCarrier.carried` and
  `SwiftwitnessyBox` remain uncalled. The runtime instantiates such a table with
  private words below the address point, and none of that is exercised here.
- **No non-`Int` operand through a witness.** Every requirement dispatched is
  `Int`-shaped or an `Int`-typed associated type. No `Double`, no aggregate, no
  `String`/`Array`, no `Optional`, no existential, no indirect result.
- **No class initializer is called through its thunk.** `__allocating_init` is the
  one form that exports both a direct symbol and a thunk, and the gates here call
  the direct one with the metatype in the self register, which is correct only
  because these subclasses inherit the initializer. The `required`/overridden case
  is not built and not measured.
- **arm64 only, no pointer authentication.** On arm64e the witness entries are
  signed and both the slot read and the branch would need the right discriminator.
  Nothing here was built or run on arm64e.
- **Relative protocol witness tables are not exercised.** Every table read here is
  absolute 8-byte words.
- **`swiftdispatch` needs the image loaded `RTLD_GLOBAL`.** `Runtime.Load` maps
  `RTLD_LOCAL`, which registers conformances but leaves the `TL`, `Tq` and `Tj`
  symbols unreachable by name. The gates dlopen the fixture globally first. This
  is a real constraint on the package and it is not papered over.

## Release commands

Both were run on the tree this record ships with. Wall times are this host's and
are not a property of the code.

```
$ go test -count=1 ./...
ok  	github.com/tmc/swiftgo/swiftdispatch	18.561s
ok  	github.com/tmc/swiftgo/swiftgen	47.012s
ok  	github.com/tmc/swiftgo/swiftinterface	7.878s
... every package ok, no FAIL and no SKIP of a gate above

$ go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/
ok  	github.com/tmc/swiftgo/swiftgen	1344.535s
```

The only edit to the tree after the tagged run began was to this Markdown file;
no Go source, no fixture and no checked-in expectation changed, and the three
files the teeth rewrite were verified byte-identical afterwards with `shasum -c`.
