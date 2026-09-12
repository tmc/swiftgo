# T2a existential values: inline versus boxed ownership — 2026-08-16

T1 bound a *generic parameter*: a type the caller names, whose metadata the
call carries in a hidden register. T2a binds the other half of the same
problem — a value of *protocol type*, where the caller names nothing and the
value carries its own metadata and its own witness table inside a container.

Three things are new.

- The **opaque existential container**: forty bytes on this host, a twenty-four
  byte inline value buffer, the payload's metadata, and one protocol witness
  table.
- **Residency**, decided at run time by the payload's value witness table and
  by nothing else. A small value lives in the inline buffer; a value too wide
  or not bitwise-takable lives in a box the container points at. Two payloads
  of exactly the same size land on opposite sides.
- **Ownership**, which differs per residency and is silent in both directions.
  A leak returns every correct answer; an over-release faults only sometimes.

Base: `227e5142018724ed7e3fa19d335963f0257e9054`, branch `main-pi-session`.
T2b — opaque results, argument-order lowering and `AnyView` erasure — is not
started; `makeOpaqueValue` keeps the refusal it had.

Host, for every measurement below:

    $ sw_vers
    ProductName:		macOS
    ProductVersion:		26.6.1
    BuildVersion:		25G76
    $ uname -m
    arm64
    $ swiftc --version
    swift-driver version: 1.148.6 Apple Swift version 6.3.3 (swiftlang-6.3.3.1.3 clang-2100.1.1.101)
    Target: arm64-apple-macosx26.0
    $ go version
    go version go1.26.3 darwin/arm64

## The container, measured

[PROVED] The existential type has metadata of its own, resolved by its runtime
mangled name, and that metadata says how wide the container is.

    $ go test -count=1 -v -run TestT2aContainerShape ./swiftexistential/

    12swiftfixture9T2axValue_p               kind=existential name="swiftfixture.T2axValue" size=40 stride=40 align=8
    12swiftfixture19CustomValueProtocol_p    kind=existential name="swiftfixture.CustomValueProtocol" size=40 stride=40 align=8
    12swiftfixture18SwiftwitnessxThree_p     kind=existential name="swiftfixture.SwiftwitnessxThree" size=40 stride=40 align=8
    12swiftfixture13T2axClassOnly_p          kind=existential name="swiftfixture.T2axClassOnly" size=16 stride=16 align=8
    12swiftfixture9T2axAssoc_p               kind=existential name="swiftfixture.T2axAssoc" size=40 stride=40 align=8

The layout, from reading a container Swift wrote through the indirect-result
register:

    +0  .. +24  inline value buffer, three words
    +24         const Metadata *      the payload's dynamic type
    +32         const WitnessTable *  payload : P

[PROVED] The class-constrained line is the one that matters for admission.
`any swiftfixture.T2axClassOnly` is **sixteen** bytes, not forty: it is a
reference and its witness tables with no value buffer at all. Writing the
opaque layout into one would put the metadata word twenty-four bytes past its
end. `swiftexistential.NewBuilder` refuses it by reading that size, and
`TestT2aContainerShape` asserts both the number and the refusal.

[PROVED] The convention. An `any P` parameter is the address of the container
in one integer register and is +0 guaranteed: the callee does not consume it,
and `TestT2aArgumentIsGuaranteed` calls twice through one container and then
destroys once, with the deinit count arriving on the destroy. An `any P` result
is written through the indirect-result register into storage the caller owns,
at +1.

## Residency is a flag, not a size

[PROVED] Residency is bit `0x00020000` of the **payload's** value witness
flags — `IsNonInline`. It is the runtime's own decision and it is the only
authority. Printed by the gate itself, over the shipped fixture (the `pod`
column is `Layout.Trivial`, so `false` means non-trivial):

    $ go test -count=1 -v -run TestT2aBothResidencies ./swiftexistential/

    swiftfixture.T2axInline  size=16 stride=16 flags=0x02010007 pod=false bwTake=true inline=true
    swiftfixture.T2axBoxed   size=40 stride=40 flags=0x02030007 pod=false bwTake=true inline=false
    swiftfixture.T2axWeak    size=16 stride=16 flags=0x02130007 pod=false bwTake=false inline=false

**`T2axInline` and `T2axWeak` are both sixteen bytes and land on opposite
sides.** `T2axWeak`'s only difference is a `weak var`, which is not bitwise
takable, and a value that cannot be taken bitwise cannot live in the
container's inline buffer. Any rule that sorted these by size gets `T2axWeak`
wrong, and the mistake is not a fault: it reads the box pointer as the payload
and returns a plausible integer.

[PROVED] The silent direction, from `TestT2aPayloadIndirection`. One run's log
lines:

    $ go test -count=1 -v -run TestT2aPayloadIndirection ./swiftexistential/

    under-indirected: the first word reads 105553178001408 where the value is 12648430
    under-indirected: the first word reads 105553166581952 where the value is 12648430

The correct value is `0xC0FFEE` = 12648430; the container's first word for a
boxed payload is the `HeapObject *`. Nothing faults — it is a plausible
integer, which is section 3.2 exactly. [RULE 4] The two addresses are
allocation-dependent and differ from run to run; what is stable, and what the
gate asserts, is that the first word is *not* the value for a boxed payload and
*is* the value for an inline one. The numbers are quoted as an example of the
shape, never as a constant.

`swiftruntime.Layout` grew one field for this, `Inline`, computed from the flag
next to `Trivial` and `BitwiseTakable`. Its doc comment names the pair that
forbids a size threshold, because the file's existing comment already warned
that `isNonInline` "sits between the two that matter here and is easy to reach
for by mistake" and the constant it named was not defined.

## Ownership, counted

[PROVED] Copy, take and destroy go through the **existential type's own** value
witnesses, which are correct for both residencies with no branch in Go: an
inline payload is copied with its own copy witness and a boxed one by retaining
the box. The residency branch is load-bearing in exactly one place,
`swiftexistential.Value.Payload`, which projects the box when the flag says the
payload is boxed and returns the container itself when it does not.

The ledger the gate asserts, five checkpoints per residency:

| checkpoint | `T2axTracker.gone` |
| --- | --- |
| after make | 0 |
| after copy | 0 |
| after take | 0 |
| after destroying the taken-from container | 0 |
| after destroying one of the two owners | 0 |
| after destroying both | 1 |

Every call in that sequence returns the right number whether the ownership is
right or wrong. That is the whole reason the counter exists: `T2axTracker` is a
third deinit counter in the fixture, beside `DestroyTracker` and
`SwiftarrayxTracker`, because those two are read by the B3a, B3c and G2h gates
and a shared global would make this arithmetic depend on test order.

The gate runs it twice, once for the inline payload and once for the boxed one,
in two places: `swiftexistential`'s own `TestT2aOwnershipLedger` against the
package API, and the generated package's copy of the same name against the
generated bindings.

## What the generated package does

A protocol-typed value becomes one Go type per protocol —
`T2axValueExistential`, `CustomValueProtocolExistential`,
`SwiftwitnessxThreeExistential` — so a container built for one protocol cannot
be handed to a call expecting another. The two are the same forty bytes and the
mistake would be a wrong witness table dispatched through, which is a plausible
integer.

    func (lib *Handle) T2axMakeInline(a int) (*T2axValueExistential, error)
    func (lib *Handle) T2axCall(a *T2axValueExistential) (int, error)

    func (v *T2axValueExistential) PayloadType() (string, error)
    func (v *T2axValueExistential) Boxed() (bool, error)
    func (v *T2axValueExistential) Copy() (*T2axValueExistential, error)
    func (v *T2axValueExistential) Take() (*T2axValueExistential, error)
    func (v *T2axValueExistential) Close() error

The container's storage is a `swiftruntime.ManagedValue`, allocated and pinned
for as long as Swift may hold the address, and the handle rule applies to it as
it does to a resilient-struct wrapper: a container from another handle is
refused, and `Close` after the handle closed still ends the Swift value.

**A container is a value only Swift can build.** It carries the payload's
metadata and its witness table and nothing on the Go side has a payload to put
in one. So an `any P` *parameter* is admitted only when this module also
declares a **producer**: a top-level function taking one `Swift.Int` and
returning `any P`. Without one there is no way to obtain the argument, and no
way to compare the call against Swift either. `callExistential` moves from
refused to bound because `t2axMakeCustom` was added, not because anything about
its own lowering changed.

The differential rotates through the producers by row, which is what puts both
residencies through the same generated binding:

    Name:  "t2axCall/0"   Swift: "t2axCall(t2axMakeInline(3))"
    Name:  "t2axCall/1"   Swift: "t2axCall(t2axMakeBoxed(-3))"
    Name:  "t2axCall/2"   Swift: "t2axCall(t2axMakeWeak(3))"

A binding whose *result* is a container has no printed form to compare, so its
differential row compares the dynamic type the container carries, which is the
metadata word Go reads out of it against the type Swift's own reflection
reports:

    Name:  "t2axMakeInline/0"   Swift: "String(reflecting: type(of: t2axMakeInline(3)))"

## The fixture

Added at the end of `internal/fixture/fixture.swift`, so the index shift is
monotone.

The residency pair is controlled: `T2axInline` and `T2axBoxed` each hold
exactly one `T2axTracker`, so one destroyed container is exactly one deinit,
and they differ only in three padding words. `T2axWeak` holds no tracker — it
holds a `weak var` to `T2axAnchor`, a class with no deinit — because its job is
to be sixteen bytes and boxed, not to be counted.

    public protocol T2axValue { func t2axCode() -> Int }
    public final class T2axTracker { public static var gone: Int; deinit { gone += 1 } }
    public struct T2axInline: T2axValue { public var code: Int; public var t: T2axTracker }
    public struct T2axBoxed:  T2axValue { public var code: Int; public var t: T2axTracker; public var p0, p1, p2: Int }
    public struct T2axWeak:   T2axValue { public var code: Int; public weak var r: T2axAnchor? }

and, so that every refusal string below is produced by a real declaration
rather than written for a case no input reaches: `T2axClassOnly: AnyObject`,
`T2axOther` (for a composition), `T2axAssoc` with an `associatedtype`,
`T2axRefined: T2axValue`, `@_marker T2axMarker`, `@objc T2axObjC`, and
`t2axCallForeign(_ v: any Swift.Error)`.

## What was added outside swiftgen

- **`swiftexistential`**, a new package: `Builder` resolves and checks one
  existential type, `Value` owns one container and provides `PayloadType`,
  `WitnessTable`, `Boxed`, `Payload`, `Copy`, `Take` and `Destroy`. It is
  shaped after `swiftarray`, which has the same job for a different value.
- **`swiftinterface.Protocol`**, collected beside `Decls` rather than as one of
  them. A protocol declares no entry point, so it is not a binding candidate
  and does not belong in the declaration census; what a caller needs from one
  is its header, and no member line says whether the protocol is
  class-constrained or has an associated type. [PROVED] the declaration census
  is unchanged by this: `Decls` is built by exactly the code that built it
  before, and `go test -count=1 ./swiftinterface/` is green.
- **`swiftmangle`** now encodes `any Module.P` in a function signature, as the
  protocol declaration followed by `_p`, and `MangleExistentialType` writes the
  runtime mangled name. [PROVED] against six symbols read out of the compiled
  fixture with `nm`, byte for byte:

      $s12swiftfixture8t2axCallySiAA9T2axValue_pF
      $s12swiftfixture14t2axMakeInlineyAA9T2axValue_pSiF
      $s12swiftfixture14t2axMakeCustomyAA0D13ValueProtocol_pSiF
      $s12swiftfixture15callExistentialySiAA19CustomValueProtocol_pF
      $s12swiftfixture22swiftwitnessxCallThreeySi_S2itAA013SwiftwitnessxD0_pF
      $s12swiftfixture20t2axMakeWitnessThreeyAA013SwiftwitnessxE0_pSiF

  The third and the last two exercise the word-substitution form, which the
  compiler uses because the protocol's name shares words with the function's.
  A composition and a standard-library protocol are still refused with the
  existing `unsupported type` message, which `swiftmangle/compiler_signatures_darwin_test.go`
  already pins for `any Swift.Error`.

## Changed expectations

Every one of these is a value that changed, disclosed by name. Nothing was
deleted.

**`swiftgen/testdata/swiftfixture.ledger.json`** — regenerated. Read from the
file:

    $ python3 -c "
    import json,collections
    d=json.load(open('swiftgen/testdata/swiftfixture.ledger.json'))
    c=collections.Counter(e['verdict'] for e in d['declarations'])
    print('total=%d accepted=%d refused=%d histogram_buckets=%d histogram_sum=%d' %
          (d['total'], c['accepted'], c['refused'], len(d['reason_histogram']),
           sum(d['reason_histogram'].values())))
    "
    total=423 accepted=181 refused=242 histogram_buckets=61 histogram_sum=242

At `227e514` it was `total=377 accepted=171 refused=206 histogram_buckets=56
histogram_sum=206`. The numerator, stated honestly: **181 of 423** fixture
declarations are accepted; 242 are refused across 61 distinct reasons.

The accepted-identity **set** diff against `227e514` has **zero removals**, and
so does the whole-identity set:

    ACCEPTED REMOVALS: NONE
    IDENTITY REMOVALS (any verdict): NONE
    ACCEPTED ADDITIONS:
      + swiftfixture..callExistential:=any swiftfixture.CustomValueProtocol#false->Swift.Int
      + swiftfixture..swiftwitnessxCallThree:=any swiftfixture.SwiftwitnessxThree#false->Swift.Int->Swift.Int->Swift.Int
      + swiftfixture..t2axCall:=any swiftfixture.T2axValue#false->Swift.Int
      + swiftfixture..t2axGoneCount->Swift.Int
      + swiftfixture..t2axMakeBoxed:=Swift.Int#false->any swiftfixture.T2axValue
      + swiftfixture..t2axMakeCustom:=Swift.Int#false->any swiftfixture.CustomValueProtocol
      + swiftfixture..t2axMakeInline:=Swift.Int#false->any swiftfixture.T2axValue
      + swiftfixture..t2axMakeWeak:=Swift.Int#false->any swiftfixture.T2axValue
      + swiftfixture..t2axMakeWitnessThree:=Swift.Int#false->any swiftfixture.SwiftwitnessxThree
      + swiftfixture..t2axResetCount->Swift.Int

Two histogram buckets left, because the declarations that carried them are now
bound. Both are named here rather than dropped:

    - parameter 0 has type "any swiftfixture.CustomValueProtocol": type "any swiftfixture.CustomValueProtocol" has no measured Go lowering        (was 1)
    - parameter 0 has type "any swiftfixture.SwiftwitnessxThree": type "any swiftfixture.SwiftwitnessxThree" has no measured Go lowering          (was 1)

Seven buckets are new, one per refused existential shape. Seven existing
buckets changed count because the T2ax fixture types added members the receiver
machinery already refuses for stated reasons:

    ~ deinitializer is not callable from Go               5 -> 7
    ~ not a function; only functions are bound           39 -> 44
    ~ property accessor is unresolved or unsupported     24 -> 30
    ~ receiver parent has inheritance or conformance     20 -> 26
    ~ receiver parent is not a resilient struct          29 -> 37
    ~ static receiver property is unsupported             3 -> 4
    ~ unsupported property type                          11 -> 14

**`swiftgen/swiftgen_darwin_test.go`**

- `TestGenerateFixtureRefusals`: the row `{"callExistential", "no measured Go
  lowering"}` is satisfied rather than dropped. `callExistential` and
  `swiftwitnessxCallThree` now appear in the accepted-identity list and in the
  ledger, and seven new rows pin the existential shapes T2a declines by name:
  `t2axCallClassOnly`, `t2axCallComposition`, `t2axCallAssoc`,
  `t2axCallRefined`, `t2axCallMarker`, `t2axCallObjC`, `t2axCallForeign`. The
  narration is written in place, which is the convention `swiftaccxReadComputedV`
  and `variadicSum` already established in that file.
- `wantReceiverReasons`: the seven counts above, at their new values.
- `wantIdentities` and the bound-name list: the ten additions above.

**`swiftmangle`** — no golden changed. `any Swift.Error` still errors with
`unsupported type`, which `compiler_signatures_darwin_test.go:261` pins.

## Ledger

Read from the file, not from memory. `swiftgen/testdata/swiftfixture.ledger.json`
at `total=423 accepted=181 refused=242`, 61 reason buckets summing to 242, and
`TestB0LedgerGate` compares the regenerated conformance against it in both
directions.

Two declarations moved from refused to accepted, and eight were added and
accepted. Both movers take a **trivial, inline** payload, so neither witnesses
any ownership at all: there is no deinit to count and no box to leak. [PROVED]
by a gate rather than asserted in prose, so that the claim fails if it ever
stops being true:

    $ go test -count=1 -v -run TestT2aTheLedgerMoversCarryTrivialInlinePayloads ./swiftexistential/

    swiftfixture.ConcreteCustomValue   size=8 stride=8 trivial=true inline=true
    swiftfixture.SwiftwitnessxImpl     size=8 stride=8 trivial=true inline=true

Their green is the ledger movement and the differential evidence; the ownership
evidence is `t2axCall` over `T2axInline` and `T2axBoxed`, and nobody should read
the first as the second. `TestT2aTheLedgerMoversCarryTrivialInlinePayloads`
fails if either payload ever becomes non-trivial — which is the moment that
misreading would silently become true.

## Disclosed limits

Every shape below is refused by name, and every refusal string is produced by a
declaration in the fixture. The reason each carries is quoted verbatim from
`conformance.json`.

| Shape | Fixture input | Refusal |
| --- | --- | --- |
| class-constrained protocol | `t2axCallClassOnly` | `protocol swiftfixture.T2axClassOnly is class-constrained; its existential is a sixteen-byte class container rather than the forty-byte opaque one` |
| composition of two protocols | `t2axCallComposition` | `existential any swiftfixture.T2axOther & swiftfixture.T2axValue is a composition; it carries one witness table per protocol and the order they take in the container is unmeasured` |
| protocol with an associated type | `t2axCallAssoc` | `protocol swiftfixture.T2axAssoc has associated type Element; the container is the same size and nothing here derives the associated type, which needs the associated-type walk` |
| protocol that refines another | `t2axCallRefined` | `protocol swiftfixture.T2axRefined refines swiftfixture.T2axValue; a refined protocol's own constraints are not read here, so neither the container's shape nor how many witness tables it carries is known` |
| marker protocol | `t2axCallMarker` | `protocol swiftfixture.T2axMarker emits no descriptor $s12swiftfixture10T2axMarkerMp, so it names no witness table its existential could carry` |
| `@objc` protocol | `t2axCallObjC` | `protocol swiftfixture.T2axObjC is @objc; its existential is an Objective-C object reference rather than an opaque container` |
| protocol of another module | `t2axCallForeign` | `protocol Swift.Error is declared in module Swift, whose protocol declarations this interface does not print` |
| `some P` — an opaque result | `makeOpaqueValue` | unchanged: `type "some swiftfixture.CustomValueProtocol" has no measured Go lowering`. This is T2b's and was not touched. |

Three more refusals exist that **no fixture declaration reaches**, because the
fixture's interface qualifies every type, always declares a producer, and is
never the standard library. They are gated at the unit level instead, in
`swiftgen/existential_admission_test.go`, so that no shipped refusal string is one
nothing can produce — the defect that shipped once in this project already:

| Shape | Gate | Refusal |
| --- | --- | --- |
| `any P` with no producer in the module | `TestT2aRefusals/a_protocol_this_module_declares_nothing_returning` | `parameter 0 has type "any mp.N" and this module declares nothing that returns one; a container is a value only Swift can build` |
| a spelling that names no module | `TestT2aRefusals/a_spelling_that_names_no_module` | `existential any P does not name a module-qualified protocol` |
| the protocols were never read | `TestT2aWithoutProtocolHeadersNothingIsAdmitted` | `no protocol declaration of this module names mp.P` |
| a protocol of the standard library, when the standard library is the module being generated | `TestT2aAProtocolOfTheStandardLibraryHasNoMeasuredExistential` | `existential any Swift.P cannot be mangled: existential of Swift.P: only a protocol of a named module is encodable` |

That last row is also why the two mangling guards in `existentialShape` share
**one** refusal string rather than having one each. The existential's runtime
name and the protocol's descriptor symbol are written from the same two
identifiers, so they succeed and fail together; giving each its own message
would have shipped a second string that no input can produce. The stricter call
runs first, and both report `existential %s cannot be mangled`.

And these are limits of the slice rather than refusals a string names:

- **The associated-type refusal is not a layout claim.** `any T2axAssoc` is
  forty bytes; that was measured. What is missing is the walk that resolves the
  associated type, which is gap #65 and is not built. The refusal says that.
- **A trivial boxed payload's box lifetime is unwitnessed.** The deinit counter
  witnesses the *payload's* lifetime. Release a box holding a trivial payload
  and nothing observable happens; leak it and nothing observable happens
  either. Both payloads T2a counts are non-trivial, so this gate does not cover
  a trivial boxed payload and its name should not be read as though it did.
- **Nothing Go-authored ever lands in a container.** The witness table always
  comes from the Swift image, and Go never implements a protocol witness. If a
  later slice does, every witness entry becomes an inbound trampoline and the
  x27 hazard applies in full; see below.
- **Go does not construct a container from a payload it made.** Every container
  here is produced by Swift and destroyed by Go. Construction is the one
  operation with no value witness to do it — the Swift 5 ABI has exactly one
  buffer-aware witness, `initializeBufferWithCopyOfBuffer` — and it is the one
  place an `IsNonInline` branch would be unavoidable. It is not built, and no
  code here pretends it is.
- **`Take` is exposed but the generated bindings never call it.** It is on the
  container type because the ownership ledger needs a move to distinguish from
  a copy, and because a binding that hands a container to something that will
  own it needs one. No emitted call uses it today.

### x27

Not applicable to T2a as scoped, and not claimed as a passing gate. T2a is
outbound only: Go builds or receives a container and calls Swift with it, and
no Go code is ever the callee. `swiftcall/swiftcall_darwin_arm64.s` contains
zero R27 references and calls with `BL`, not a tail jump, so Swift is obliged
by AAPCS64 to preserve x19–x28 across it.

    $ grep -c R27 swiftcall/swiftcall_darwin_arm64.s
    0

This is a scoping conclusion from reading the assembly, not a probe. If any
later slice puts a Go callee on the existential path, this paragraph is void
and a real gate is required — gated on `objdump` showing an x27 live across the
call, per the rule C1a and C1b both used.

### Open nits this slice did not close

- **#61** is settled as a *measurement* and not as a fix. A marker protocol
  emits no protocol descriptor at all — `nm` finds no
  `$s12swiftfixture10T2axMarkerMp`, and the generator's own probe refuses on
  that basis — so naming one as a conformance requirement tells the caller to
  find a table that does not exist. T2a acts on that in the existential path.
  The generic-*requirement* path, which is where #61 actually reports the
  wrong thing, is untouched and #61 stays open.
- **#62** — `receiverRefusal` is not reachable from the existential path: an
  existential refusal is composed at `swiftgen.go` parameter and result sites
  for a top-level declaration, and a protocol-typed member of a receiver never
  reaches `shapeOf`. No branch was added pretending otherwise.
- **#64** and **#66** are untouched. #66 in particular moves identities across
  the SDK census; the T2ax types are non-generic, so this slice does not move
  them and must not fix it here.

## Gates

| Gate | Where | What it proves | Tag |
| --- | --- | --- | --- |
| `TestT2aContainerShape` | `swiftexistential/container_darwin_arm64_test.go` | the container is `existential`, forty bytes, named `swiftfixture.T2axValue`; `any T2axClassOnly` is sixteen; the builder refuses it with the measured number in the message | untagged |
| **`TestT2aBothResidencies`** | same | **both residencies execute**: three payloads, each classified by the value witness flag, all non-trivial, landing on two different sides, and the inline candidate exactly as wide as the boxed-at-the-same-size one | untagged |
| `TestT2aPayloadIndirection` | same | the payload address for each residency reads the sentinel; the container's first word is *not* the value for a boxed payload; `t2axCall` returns `code*7+3` for all three | untagged |
| **`TestT2aOwnershipLedger`** | same | **the lifetime count**: five checkpoints per residency, inline and boxed, through `Copy`, `Take` and `Destroy` | untagged |
| `TestT2aArgumentIsGuaranteed` | same | two calls through one container leave the count at zero; the caller's destroy moves it to one | untagged |
| `TestT2aWitnessTableIsTheProtocolsOwn` | same | three containers carry three different, non-nil witness tables | untagged |
| `TestT2aBuilderRefusesAMismatch` | same | a non-existential mangled name, an empty one and a nil runtime are refused; a second protocol is accepted | untagged |
| `TestT2aTheLedgerMoversCarryTrivialInlinePayloads` | same | the two moved rows' payloads are trivial and inline, so their green is not ownership coverage | untagged |
| `TestT2aAdmitsTheOpaqueContainer` | `swiftgen/existential_admission_test.go` | the positive control: the one admitted shape binds, with its mangled name, its one-word lowering and its producer | untagged |
| `TestT2aRefusals` | same | eight refused shapes at the unit level, including the two no fixture declaration can reach — an unqualified spelling, and an `any P` with no producer | untagged |
| `TestT2aWithoutProtocolHeadersNothingIsAdmitted` | same | a generator given no protocol headers admits no existential, with the same source binding when they are supplied | untagged |
| `TestT2aAProtocolOfTheStandardLibraryHasNoMeasuredExistential` | same | the mangling refusal, reachable only when the module generated is the standard library itself | untagged |
| **`TestT2aBothResidenciesExecute`** | `swiftgen/testdata/t2aexistential/`, copied into the generated package | the same two-residency assertion, through the **generated** bindings | untagged, via `TestGenerateFixture` |
| **`TestT2aOwnershipLedger`** (generated) | same | the same five checkpoints, through the generated `Copy`, `Take` and `Close`, reading the counter through the generated `T2axGoneCount` | untagged, via `TestGenerateFixture` |
| `TestT2aArgumentIsGuaranteed` (generated) | same | the +0 convention through the generated binding | untagged, via `TestGenerateFixture` |
| `TestT2aContainerBelongsToItsHandle` | same | a container from another handle is refused; a call on a closed handle is refused; `Close` after the handle still ends the value | untagged, via `TestGenerateFixture` |
| `TestDifferential` (generated) | `swiftgen/testdata/gen*/swiftfixture_verify_test.go` | `t2axCall` against Swift over all three producers, `callExistential` and `swiftwitnessxCallThree` against Swift, and each producer's container compared by the dynamic type it carries | untagged, via `TestGenerateFixture` |
| `TestGenerateFixtureRefusals` | `swiftgen/swiftgen_darwin_test.go` | the seven refused existential shapes, each by the exact string, and the seven changed receiver-reason counts | untagged |
| `TestB0LedgerGate` | `swiftgen/ledger_gate_test.go` | the regenerated conformance matches the frozen ledger exactly, in both directions | untagged |
| **`TestT2aExistentialMutationTeeth`** | `swiftgen/existential_teeth_darwin_test.go` | three mutations of the generated package on disk, read back: the container's destroy dropped, a copy that is a take, and the container's argument address displaced by one word | `swiftgenmutation` |
| **`TestT2aResidencyMutationTeeth`** | same | three mutations of a **tar copy of the whole tree**, null control first: residency decided by size, the existential destroy skipped, and a take that leaves the source owning the value | `swiftgenmutation` |
| `TestMutationManifestIsTheTaggedSuite` | `swiftgen/mutationmanifest_test.go` | the six new tagged cases are recorded with their gate, null control and a unique anchor | untagged |
| `TestChildTestingTeethAreTagged` | same | no untagged test reaches the child `go test` runner | untagged |

**When the generated-package gates run, and why their output is not in the
release log.** They are ordinary untagged tests *inside* the generated package,
which is executed by a child `go test`. `TestGenerateFixture` runs it once, at
`swiftgen/swiftgen_darwin_test.go:693`, and is the single entry in
`untaggedTeethAllowlist` permitted to — so the five rows above execute in the
**ordinary** release command, and again in the tagged one as the null control of
`runMutationTeeth`.

`runDifferential` captures the child with `CombinedOutput` and prints it only on
failure, so a green ordinary run shows nothing about them. That is why the
`=== RUN` / `--- PASS` evidence below was obtained by running the generated
package directly; it is the same package `TestGenerateFixture` runs, in the
directory that test wrote.

[RULE 4 caution, recorded because it caught a wrong claim in this document]
An earlier draft asserted these gates were tagged-only, on the strength of
`grep -rn 'runDifferential(' swiftgen/*.go | head` — whose `head` hid the
untagged call site. The claim was false. Grepping without a truncating pipe is
what corrected it.

The residency evidence does not rest on the generated package either way:
`swiftexistential`'s own `TestT2aBothResidencies` and `TestT2aOwnershipLedger`
run in the ordinary release command as plain package tests, and both residencies
execute there.

## The mutation teeth

Null control first, in both runners. `runMutationTeeth` regenerates the fixture
package into a fresh directory under `swiftgen/testdata` and requires the
unmutated differential to pass before any mutation is read as evidence.
`runTreeMutationTeeth` tar-copies the working tree — never a checkout, and
`.git` is excluded — and requires `go test ./swiftexistential/` in an unmutated
copy to be green first.

Both runners read the artifact back off disk after rewriting it and fail if the
mutation is not there, and both reject `[build failed]`, `[setup failed]`,
`build constraints exclude`, `typecheck` and `--- SKIP`, requiring
`=== RUN   <gate>` before crediting a red.

[PROVED] All six, run on the tree being shipped. `TestT2aResidencyMutationTeeth`
is the one that matters: its three cases are the residency decision itself, a
skipped destroy and a doubled release, each against a tar copy of the whole
tree, and each caught by an **assertion** rather than by a crash.

    $ go test -count=1 -tags swiftgenmutation -timeout 60m -v \
        -run 'TestT2aExistentialMutationTeeth|TestT2aResidencyMutationTeeth' ./swiftgen/

    === RUN   TestT2aExistentialMutationTeeth
    === RUN   TestT2aExistentialMutationTeeth/the_container's_destroy_dropped
        mutationteeth_darwin_test.go:185: caught by a fault during the differential, not by a disagreement
    === RUN   TestT2aExistentialMutationTeeth/a_copy_that_is_a_take
        mutationteeth_darwin_test.go:183: caught by disagreement
    === RUN   TestT2aExistentialMutationTeeth/the_container's_argument_address_displaced_by_one_word
        mutationteeth_darwin_test.go:185: caught by a fault during the differential, not by a disagreement
    --- PASS: TestT2aExistentialMutationTeeth (32.93s)
        --- PASS: TestT2aExistentialMutationTeeth/the_container's_destroy_dropped (3.94s)
        --- PASS: TestT2aExistentialMutationTeeth/a_copy_that_is_a_take (10.11s)
        --- PASS: TestT2aExistentialMutationTeeth/the_container's_argument_address_displaced_by_one_word (5.13s)
    === RUN   TestT2aResidencyMutationTeeth
    === RUN   TestT2aResidencyMutationTeeth/residency_decided_by_size_instead_of_the_value_witness_flag
        existential_teeth_darwin_test.go:189: caught by an assertion
    === RUN   TestT2aResidencyMutationTeeth/the_existential_destroy_skipped
        existential_teeth_darwin_test.go:189: caught by an assertion
    === RUN   TestT2aResidencyMutationTeeth/a_take_that_leaves_the_source_owning_the_value
        existential_teeth_darwin_test.go:189: caught by an assertion
    --- PASS: TestT2aResidencyMutationTeeth (26.45s)
        --- PASS: TestT2aResidencyMutationTeeth/residency_decided_by_size_instead_of_the_value_witness_flag (7.49s)
        --- PASS: TestT2aResidencyMutationTeeth/the_existential_destroy_skipped (6.10s)
        --- PASS: TestT2aResidencyMutationTeeth/a_take_that_leaves_the_source_owning_the_value (5.91s)
    PASS
    ok  	github.com/tmc/swiftgo/swiftgen	65.550s

Reading the three tree mutations, since each is a claim about the count gate:

- **residency by size.** `swiftruntime.Layout.Inline` is rewritten from
  `vwt.Flags&isNonInline == 0` to `vwt.Size <= 24`. `TestT2aBothResidencies`
  goes red because `T2axWeak` is sixteen bytes and boxed: the size rule sorts it
  inline. This is the one line the whole slice exists to get right.
- **the destroy skipped.** `Value.Destroy` is rewritten to `Discard` the buffer
  without running the witness — a leak, not a crash. `TestT2aOwnershipLedger`
  goes red on the last checkpoint: `gone` stays 0 where it must be 1. Every
  value the package returns is still correct; only the counter sees it.
- **a doubled release.** `Take` is rewritten to leave the source still naming
  the value, so two containers carry one obligation.
  `TestT2aOwnershipLedger` goes red *early* — the deinit arrives at the
  "destroying one of the two owned containers: want 0" checkpoint instead of the
  last one. Note this is a **doubled release reached through `Take`**, not a
  literal double `Destroy`: `Value.Destroy` nils its handle and is a documented
  no-op the second time, so the API cannot be made to double-free directly, and
  the honest way to produce an over-release is to give one value two owners.

[RULE 4] Two of the three generated-package teeth were caught by a fault rather
than by a disagreement on this host and this run. That is a host- and
allocation-dependent outcome, not a property: a wrong ownership decision is only
*sometimes* loud. The runner treats a crash and a disagreement alike as red, and
rejects `[build failed]`, `[setup failed]`, `build constraints exclude`,
`typecheck` and `--- SKIP`, requiring `=== RUN   <gate>` before crediting
either.

## Release commands

Both, run on the tree being shipped, after every change in it.

    $ gofmt -l .
    (no output)

    $ go test -count=1 ./...
    ?   	github.com/tmc/swiftgo/cmd/swiftcensus	[no test files]
    ok  	github.com/tmc/swiftgo/cmd/swiftgo	1.834s
    ?   	github.com/tmc/swiftgo/example/swiftuicounter	[no test files]
    ok  	github.com/tmc/swiftgo/internal/census	1.310s
    ok  	github.com/tmc/swiftgo/internal/cgofreeprobe	5.630s
    ok  	github.com/tmc/swiftgo/internal/dl	0.520s
    ok  	github.com/tmc/swiftgo/internal/objcblock	5.423s
    ok  	github.com/tmc/swiftgo/internal/swiftuiprobe	0.748s
    ok  	github.com/tmc/swiftgo/internal/swiftuiprobe/v2gen	2.151s
    ok  	github.com/tmc/swiftgo/swiftarray	114.025s
    ok  	github.com/tmc/swiftgo/swiftcall	29.029s
    ok  	github.com/tmc/swiftgo/swiftclosure	13.974s
    ok  	github.com/tmc/swiftgo/swiftexistential	8.917s
    ok  	github.com/tmc/swiftgo/swiftgen	25.859s
    ok  	github.com/tmc/swiftgo/swifthashed	10.845s
    ok  	github.com/tmc/swiftgo/swiftinterface	3.768s
    ok  	github.com/tmc/swiftgo/swiftmangle	35.974s
    ok  	github.com/tmc/swiftgo/swiftruntime	23.518s
    ok  	github.com/tmc/swiftgo/swiftstring	11.763s
    ok  	github.com/tmc/swiftgo/swiftui	7.042s
    exit status 0

    $ go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/
    ok  	github.com/tmc/swiftgo/swiftgen	1607.820s
    exit status 0

`ok` prints on a skip too, so the two deliverables are shown executing rather
than inferred from a green package. Both residencies, neither skipped:

    $ go test -count=1 -v -run TestT2a ./swiftexistential/

    === RUN   TestT2aBothResidencies
    === RUN   TestT2aBothResidencies/inline
    === RUN   TestT2aBothResidencies/boxed
    === RUN   TestT2aBothResidencies/boxed_at_the_inline_candidate's_own_size
    --- PASS: TestT2aBothResidencies (0.00s)
        --- PASS: TestT2aBothResidencies/inline (0.00s)
        --- PASS: TestT2aBothResidencies/boxed (0.00s)
        --- PASS: TestT2aBothResidencies/boxed_at_the_inline_candidate's_own_size (0.00s)
    === RUN   TestT2aOwnershipLedger
    === RUN   TestT2aOwnershipLedger/inline
    === RUN   TestT2aOwnershipLedger/boxed
    --- PASS: TestT2aOwnershipLedger (0.00s)
        --- PASS: TestT2aOwnershipLedger/inline (0.00s)
        --- PASS: TestT2aOwnershipLedger/boxed (0.00s)
    === RUN   TestT2aArgumentIsGuaranteed
    === RUN   TestT2aArgumentIsGuaranteed/inline
    === RUN   TestT2aArgumentIsGuaranteed/boxed
    --- PASS: TestT2aArgumentIsGuaranteed (0.00s)
        --- PASS: TestT2aArgumentIsGuaranteed/inline (0.00s)
        --- PASS: TestT2aArgumentIsGuaranteed/boxed (0.00s)

and the same two through the **generated** bindings, in the package
`TestGenerateFixture` writes and runs:

    $ cd swiftgen/testdata/gen860314434 && go test -count=1 -v -run TestT2a .

    === RUN   TestT2aBothResidenciesExecute
    === RUN   TestT2aBothResidenciesExecute/inline
    === RUN   TestT2aBothResidenciesExecute/boxed
    === RUN   TestT2aBothResidenciesExecute/boxed_at_the_inline_candidate's_own_size
    --- PASS: TestT2aBothResidenciesExecute (0.00s)
        --- PASS: TestT2aBothResidenciesExecute/inline (0.00s)
        --- PASS: TestT2aBothResidenciesExecute/boxed (0.00s)
        --- PASS: TestT2aBothResidenciesExecute/boxed_at_the_inline_candidate's_own_size (0.00s)
    === RUN   TestT2aOwnershipLedger
    === RUN   TestT2aOwnershipLedger/inline
    === RUN   TestT2aOwnershipLedger/boxed
    --- PASS: TestT2aOwnershipLedger (0.00s)
        --- PASS: TestT2aOwnershipLedger/inline (0.00s)
        --- PASS: TestT2aOwnershipLedger/boxed (0.00s)
    PASS
    ok  	github.com/tmc/swiftgo/swiftgen/testdata/gen860314434	0.251s

No `--- SKIP` appears in any of the above. The `gen860314434` directory name is
whatever `TestGenerateFixture` last wrote and is not stable across runs.

[RULE 4] Every duration above is one observation on the host named at the top of
this document, with a busy machine and a warm build cache. They are not
budgets: the tagged command's 1607s in particular is dominated by repeated
`swiftc` invocations and will move with load and cache state. What is asserted
is the exit status and the pass/fail of each named gate, not the seconds.
