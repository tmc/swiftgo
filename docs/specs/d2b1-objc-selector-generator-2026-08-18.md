# D2b-1 — the generator emits an Objective-C selector plan

Date: 2026-08-18. Host: DEV (macOS 26.6.1, arm64, Swift 6.3.3/6.4, go1.26.3,
SDK 26.5). H27 not used and not needed.

## Baseline, established before any code changed

The D2a record's line 103 said the full tagged suite had not been re-run end to
end. It has now, and this slice was written on top of a green one rather than a
believed one:

```
go test -count=1 ./...                                          # exit 0, 44.9s
go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/ # exit 0, ok 1294.170s (21m34s)
```

The baseline is `e048b42`, NOT `4fe5255`. Three commits had landed on top of
`4fe5255` before this slice began — `99cafbc`, `7c03275` and `e048b42`, which
cache the fixture build and the compiled Swift oracle. The suite carries 44
tagged test functions and 191 manifest entries. Zero failures.

## What this slice claims

The Objective-C names a message send is made of — the class the runtime answers
to and the selector the method list is keyed by — are DERIVABLE from what a
`.swiftinterface` line already carries, and a plan the generator derived
selects the compiler-emitted Objective-C entry thunk of the declaration it was
derived from.

D2a measured the send. It did not measure the derivation: its plan was a
literal, `Plan{Class: SwiftClassName("swiftfixture", "ObjCBox"), Selector:
"objcPing:"}`, with the module and class spelled as two typed strings and the
selector as a third.

## Why objcPing could not carry this measurement

Swift folds the FIRST argument label into the base name of an inferred
selector. `objcPing`'s only parameter is unlabeled, so the fold is the identity
and the derived selector equals the source base name with a colon. A generator
that DERIVED the selector and one that ECHOED the source name are
observationally identical on it.

So the fixture gained one declaration, appended at the end of
`internal/fixture/fixture.swift` (a reviewed input change; see below):

```swift
public class D2bxObjCBox: NSObject {
    @objc public func d2bxAdd(to x: Int, by y: Int) -> Int { return x &+ y }
    override public init() { super.init() }
}
```

Measured on the compiled dylib, not asserted: `strings` reports the selector
`d2bxAddTo:by:` — a string that appears in no source position — and `nm` reports
`$s12swiftfixture11D2bxObjCBoxC7d2bxAdd2to2byS2i_SitFTo` as a LOCAL symbol
(lowercase `t`) beside a global `…FTj` dispatch thunk. The class is deliberately
not `final`: a final class would side-step the non-final refusal instead of
arbitrating it.

## The measurement

The generator emits, into `swiftfixture.go`:

```go
var planD2bxObjCBoxD2bxAdd = swiftobjc.Plan{Class: "_TtC12swiftfixture11D2bxObjCBox", Selector: "d2bxAddTo:by:", Args: 2, Result: true}
```

Both strings are derived: the class through `swiftobjc.SwiftClassName` from the
declaration's mangling module and its parent's name, the selector through
`swiftobjc.SelectorName` from the base name and the argument labels.

Six inputs sent through that plan agree with a Swift program compiled against
the fixture module, `Int.max` included because `d2bxAdd` uses `&+`.

## The discriminating control, and what a wrong answer looks like

No returned value can make this measurement. D2a's central fact is that the
Swift dispatch thunk and the Objective-C method answer the SAME number for the
same receiver, so a binding that reached the wrong entry point would agree with
Swift and be wrong. The observable that separates them is an ADDRESS, and its
oracle is outside Go:

```
class_getMethodImplementation(objc_getClass(derived), sel_registerName(derived))
  == nm(…FTo) + slide
```

The slide is not guessed. It is computed from a symbol both the linker and the
loader can name: the `…FTj` dispatch thunk is global, so `slide = dlsym(Tj) −
nm(Tj)`. The `…FTo` thunk is local, and the gate asserts that too — `dlsym` must
NOT find it — because that is what makes the method list the only route to it.

A wrong answer looks like one of three things. The IMP equals the dispatch
thunk's runtime address: the plan reached the Swift entry point. The IMP equals
neither symbol: the class does not implement the derived selector and the
runtime handed back its message-forwarding trampoline, which is what an ECHOED
selector produces — `sel_registerName` interns any string, so nothing before
dispatch objects. Or the send reaches `doesNotRecognizeSelector` and the process
dies.

Stated the other way as a fourth gate: the selector an echoing generator would
produce, `d2bxAdd:by:`, registers fine and selects a DIFFERENT implementation
from the derived one.

## The mutations

`swiftgen/objcselector_teeth_darwin_test.go`, four cases against `./swiftgen/`,
all four caught, 29.2s:

| mutation | file | gate | caught by |
|---|---|---|---|
| the first argument label not folded into the selector | `swiftobjc/plan.go` | `TestD2bDerivedSelectorSelectsTheCompilerThunk` | address assertion |
| the folded argument label not capitalized | `swiftobjc/plan.go` | `TestD2bDerivedPlanAgreesWithSwift` | fault |
| the generated plan given the source class name | `swiftgen/objcselector.go` | `TestD2bSelectorIsDerivedNotEchoed` | assertion |
| the objc selector route not taken before the receiver route | `swiftgen/swiftgen.go` | `TestGenerateFixture` | element-wise identity list |

The third is deliberately distinct from D2a's `_TtC`→`_TtCC` tooth: that one
proved `SwiftClassName` is measured, this one proves the generator CALLS it
rather than writing a name down. The fourth is the accepted-set comparison, and
it is element-wise rather than a count on purpose — a count of 265→267 passes if
two identities are gained and two unrelated ones are silently lost.

## Which refusal path was changed

Two paths could refuse these declarations, and establishing which one ANSWERED
came before changing either. Measured by generating and reading the refusal:
`d2bxAdd` came back as

```
non-final class method; dispatch thunk dispatch is unmeasured — the direct
symbol is local and only the thunk is exported
```

which is `swiftgen/swiftgen.go`'s string, not the classifier's. So the
classifier's `@objc` verdict at `swiftinterface/swiftinterface.go:2455` was
reached all along and OVERRIDDEN downstream: `receiverRefusal`'s non-final class
branch answers before any verdict passthrough.

**`swiftgen` is the path that changed.** `swiftinterface.go` is untouched. The
Objective-C selector route now takes a declaration before the receiver route,
which is a precedence decision rather than a cleanup: the non-final refusal is
about the SWIFT entry point, it is still true of it, and it was never about a
message send — the method list does not consult final-ness.

The classifier's `objc-entry` reason now narrows to exactly the case it is still
right about: index 419, `T2axObjC.t2axObjCCode`, an `@objc` PROTOCOL
requirement, whose parent is not a class and which stays refused.

## Changed expectations

- **The fixture denominator: 680 → 683.** A reviewed input change, approved
  before it was committed. Appended at the end of the file on purpose: the
  ledger's index order follows the file, so the diff is three appended entries
  (680, 681, 682) and ZERO existing indices moved. Verified entry-by-entry
  against `HEAD`: one further entry changed, index 250, from refused to
  accepted.
- **Two identities gained, none lost.** The goal this slice was written from
  said "exactly one identity gained", and that was wrong. The route is a SHAPE
  rule, so `ObjCBox.objcPing` is admitted by it too — its selector needs no
  fold, but D2a measured that exact selector working. Refusing it to keep the
  count at one would be a name exception, which is the thing the genericity
  contract forbids. Accepted set 265 → 267:
  `swiftfixture.ObjCBox.objcPing:=Swift.Int#false->Swift.Int` and
  `swiftfixture.D2bxObjCBox.d2bxAdd:to=Swift.Int#false:by=Swift.Int#false->Swift.Int`.
  The comparison is element-wise, so "none lost" is checked rather than implied.
- **`{"objcPing", "non-final class method"}`** stood in
  `swiftgen/swiftgen_darwin_test.go`'s refusal census. The refusal is satisfied
  rather than dropped: the entry is replaced by a comment recording what stood
  there and why, and `objcPing` appears in the accepted-identity list. Same form
  the C2c and T2b entries beside it use.
- **Reason histogram:** `non-final class method …` 6 → 5 (it would have been 7;
  `objcPing` was one of the six and `d2bxAdd` would have been a seventh), and
  `deinitializer is not callable from Go` 19 → 20 (a class contributes a deinit
  whether or not one is written).
- **A stale citation is corrected.** `swiftgen/swiftgen_darwin_test.go:1139`
  said "the @objc reason at swiftinterface.go:1775". That line is `header :=
  headerFrame(line)`. The correct target is `swiftinterface.go:2455`. The
  comment was wrong in a second way too, which the line number hid: it said the
  `@objc` reason "still never reaches it", when in fact the classifier reached it
  and this file's own code path discarded it.
- **`SwiftClassName` and `Plan` moved** from `swiftobjc/swiftobjc_darwin.go` to
  a new `swiftobjc/plan.go` with no build tag, because a generator that writes a
  plan down runs on any host while sending one needs arm64 and the Objective-C
  runtime. D2a's `_TtC` tooth is re-anchored to the new file; its mutation is
  unchanged, and the harness fails a mutation whose target is absent, so the
  move could not have silently disarmed it.

## Why the generator half came first, on two legs

Recorded here so the next reader inherits the reason rather than re-deriving it.

1. `generic-interop-roadmap-2026-08-14.md:173-175`: "Horizontal runtime work
   that has no selected declaration and no differential is evidence work, not a
   completed milestone." D2a had a differential and no selected declaration.
   This slice is what moves the accepted set, so it is what makes D2 a
   milestone.
2. Blocks remain worse to do first for a MEASURED reason rather than a graph
   reason. Whether C2's Swift-closure-context lifetime registry generalizes to
   `_Block_copy`/`_Block_release` on a fabricated `_NSConcreteMallocBlock` is
   UNMEASURED. The roadmap's `§7` edge "B1 and D2 → C1 → C2" is stale against
   D2's own gate text at `:185` — C1, C2 and A1 have all landed — but that is a
   documentation bug, not a dependency cycle, and it is not what ranks the
   slices.

## Commands

```
go test -count=1 ./...                                          # green
go test -count=1 -v -run TestD2b ./swiftgen/                    # 4 gates
go test -count=1 -tags swiftgenmutation -timeout 40m \
  -run TestD2bObjCSelectorDerivationTeeth ./swiftgen/           # 29.2s, 4/4
go test -count=1 -run 'TestMutationManifestIsTheTaggedSuite|TestMutationNullControlsExist|TestChildTestingTeethAreTagged' ./swiftgen/
```

## What this does not claim

- **Nothing about ownership.** The generated call BORROWS its receiver: the
  caller supplies one and the call neither retains nor releases it. Retain,
  release and autorelease of an Objective-C receiver are unmeasured, and the
  gate's receiver is allocated and leaked for the length of a test — the same
  disclaimer D2a had to write. A binding that owned a receiver would owe the
  idempotent `Close` the roadmap's `§8` requires.
- **Nothing about blocks or delegates.** `callObjCBlock` is still refused, and
  Go-owned Objective-C class and protocol realization is untouched. D2b-2 and
  D2b-3.
- **Only integer-class arguments and results, at most six.** A float, a struct,
  an object argument, a stack argument and an `objc_msgSend_stret`-class return
  are each refused with a reason naming the mechanism that is missing.
- **Nothing about `@objc` protocol requirements.** Index 419 stays refused.
- **Nothing about a throwing or async message.** An `NSError` out-parameter and
  a completion block are both unbuilt.
- **An unlabeled parameter after the first is refused,** not guessed: Swift
  spells its selector piece as an empty component and nothing here has measured
  one.
- **`Plan.Send` still resolves on every message.** Two runtime calls per send.
  Fine for a gate; a hot path will want a cache, and a cache is a place a plan
  goes stale. Not added here.
