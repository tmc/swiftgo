# Static surface without a self register — measurement record

Date: 2026-09-02. Branch static-dev (worktree
~/tmp/agent-collab/swiftgo/static-wt, parent 7655588 on valuechain-dev).
Host m4max.local, macOS 26.6.2, arm64. Swift 6.3.3 (swiftlang-6.3.3.1.3),
SDK MacOSX 26.5 (25F70), target arm64-apple-macosx26.0.

This record says what the static surface is now, what was measured before
it was bound, why the falsifier the slice was given cannot fire for the
class it admits, and what moved in the SDK census. Three numbers describe
every movement: how many declarations left a refusal, how many reached
`accepted`, and where the rest went. `accepted` is the only coverage number.

## The rule

[READ swiftgen/static.go:40-115] A static method is bound by
`bindStaticMethod` iff it is a non-async static func whose classifier
verdict is `metatype-self`, whose parent (or resolved extension target) is a
non-frozen, non-generic struct or enum of this module, and — for a nested
parent — one that is an admitted value chain. It is bound as a top-level
function of the module (`bindFunction(d, &staticContext{...})`): the mangler
gets the nominal, its kind and `Static: true`, so the symbol ends in `FZ`;
the plan's self is `swiftcall.SelfMetatype`; the emitted wrapper acquires
the type's metadata from its `Ma` accessor and passes it in the self
register. Everything else about the call — parameter lowering, scalar and
String results, an owned indirect result of a same-module resilient struct
— is what a top-level function already had, unchanged. A class's static
method is refused (`static method of class X; only a struct's and an enum's
take no self register`).

[READ swiftgen/swiftgen.go:1676-1690] A static property the classifier
refused is no longer reported as `static receiver property is
unsupported`. `receiverRefusalKind` now returns the classifier's own
reason, so the census says *why* (inlinable, generic, Array result, a
setter this does not call, a protocol or class parent) instead of *that*.
No static property changed verdict.

[READ swiftgen/swiftgen.go:868-900] A static method's Go name is checked
against the receiver wrappers' member helper names and against every static
getter the classifier admitted, before any static method is bound.
Foundation.Locale has an `identifier` property and a static
`identifier(fromComponents:)`; Charts.ScaleType has a `symmetricLog`
property and a `symmetricLog(...)` method. Without the reservation the
first draft of this slice lost two accepted getters to a name clash
(`ScaleTypeSymmetricLog`, `AccessibilitySystemRotorLinks`); the landed run
loses none.

## What was measured

[PROVED] A struct's or an enum's static method takes no self register.
Scratch `~/tmp/claude-tmp/wf-static/abi/` (lib.swift, caller.swift, built
`swiftc -O -enable-library-evolution`, `-emit-assembly`): for a static
factory returning the struct, the compiler's own caller does

    bl   _$s3lib2SSVMa          ; metadata, only to size the result buffer
    ...
    mov  x8, x20                ; indirect result buffer
    bl   _$s3lib2SSV4makeyACSiFZ

and for `SS.code(_:_:) -> Int` and `EE.pick(_:) -> Int` it loads the
arguments into x0/x1 and branches, with no metadata call at all. A final
class is different: `bl _$s3lib2FCCMa; mov x20, x0; bl ..FZ` — the metatype
travels in x20. The static bodies read `Self.tag`, so a compiler that needed
the metatype had a reason to pass it and did not. This is why the rule
admits struct and enum and refuses class.

[PROVED] The wrapper's x20 is dead for this class.
`swiftgen/static_oracle_darwin_test.go` (`TestFoundationStaticSDKRoundTrip`,
tagged `swiftgenmutation`) generates Foundation from the SDK interface and
compares four values with a `swiftc -O` oracle: `Locale.canonicalIdentifier(from: "en_us")`
= `en_US`, `Locale.canonicalLanguageIdentifier(from: "en_us")` = `en-US`,
`InflectionRule.canInflect(language: "en")` = `true` (an enum's static),
`URL.currentDirectory().path` (a static factory, indirect result). Four RED
arms via `mutateGenFunc`:

- A: the indirect-result register is not given the factory's storage — RED
- B: the static method receives a string the caller did not pass — RED
- C: the Bool result is read inverted — RED
- D: the wrapper calls the sibling symbol — RED

and one CONTROL arm: the metadata word in x20 is replaced by 0 in all four
wrappers, and the child test must keep passing. It passes. Log:
`~/tmp/claude-tmp/wf-static/logs/static-oracle.log`.

The prompt named the falsifier "a static call that returns the wrong value
when x20 carries a value pointer instead of metadata must go RED". [PROVED]
that falsifier cannot fire for a struct's or an enum's static method: the
callee never reads x20 (the assembly above; the control arm). It is kept as
a control so that a generator that starts depending on x20 for this class
turns it RED. It *would* be the right falsifier for a final class's static,
which is exactly the kind this slice refuses; that measurement is not made
here.

[PROVED] The fixture covers the shape both ways.
`internal/fixture/fixture.swift` gains `StaticxPoint` (a struct: `make`
factory with an indirect result, `dot` Int, `above` Bool, `scale` Double
through the float register file, `bias` computed static var, and
`origin(_:)` written in an extension) and `StaticxKind` (an enum: `rank`
Int, `isHigh` Bool, `pivot`). Every body reads `Self` and weights its
arguments so a swapped or dropped register is a different number. All
twelve members are accepted and the generated differential agrees with
Swift (`TestB0LedgerGate` green, conformance
`~/tmp/claude-tmp/wf-static/swiftfixture-conformance.json`).

## Profile, then admission

[PROVED] The 2,081 refusals in the two buckets before this slice, by
kind x parent kind x frozen x generic x scope
(`~/tmp/claude-tmp/wf-static/static-histogram.txt`, from the before
profile of the 147-framework census, 50,694 declarations):

| rows | kind | parent | notes |
|---|---|---|---|
| 1277 | func | struct | in the type body |
| 171 | func | struct | in an extension |
| 20 | func | enum | in an extension |
| 61+7 | func | protocol | 7 generic |
| 1 | func | class | |
| 159 | var | struct | |
| 56+11 | var | struct, frozen | 11 generic |
| 30 | var | struct, generic | |
| 82+17 | var | enum | 17 frozen |
| 75+5 | var | class | 5 generic |
| 108+1 | var | protocol | |

Of the 1,468 static funcs on a struct or enum parent, 117 throw. Of the
1,351 that do not, 735 return `Bool` — and 722 of those are `==`, which no
Go identifier spells; the rest of the head is `[MLTensor, MLUntypedColumn,
_ViewOutputs, Filter, PurchaseOption, ...]`, each a parameter or result
type with no Go lowering. The homogeneous class that a no-self-register
binding admits is "whatever a top-level function of this module already
admits": scalar and String parameters, scalar/String/Optional-Int results,
and a same-module resilient struct result. That is what was admitted; the
type-lowering long tail is Prompt 2's, not this slice's.

The 544 static vars split by classifier reason: 99 inlinable, 81 generic,
64 Array result, 23 function-typed, 23 actor-isolated, 17+4 stored with a
setter, 8 emit-into-client, and 156 whose parent is a protocol or a class.
None is admissible without a new measurement; a stored `{ get set }` static
is a mutable process counter (the fixture's eight are destroy counters),
so a differential against a fresh Swift oracle would compare process
state, and it was left out.

## What moved

SDK census over the 147-framework set, declaration-level before/after
(`~/tmp/claude-tmp/wf-static/decls-before.json` at 7655588,
`decls-after.json` at this slice, joined on module+identity, 50,694 rows
each; `three-numbers.txt`).

| | left the bucket | reached accepted | entered another bucket |
|---|---|---|---|
| `metatype-self: static method` (1,537) | 1,468 | 23 | 1,445 |
| `static receiver property is unsupported` (544) | 544 | 0 | 544 |
| total | 2,012 | 23 | 1,989 |

Lost: 0. Accepted overall 2,424 -> 2,447.

Where the 1,445 static methods went (head):

| rows | destination |
|---|---|
| 802 | `name is not spellable as a Go identifier` (operators; `==` is most of it) |
| 52 | `cannot be mangled: ... needs a nominal kind` (nested struct in an enum extension; see below) |
| 21 | parameter 0 type MLDataTable: bound initializer has no values for a differential |
| 18 | parameter 0 type __ComponentRef cannot be constructed |
| 16 | parameter 0 type MLTrainingSessionParameters cannot be constructed |
| 16 | parameter 0 has type TabularData.DataFrame: no measured Go lowering |
| 13 | parameter 0 has type Foundation.URL: no measured Go lowering |
| 12 | parameter 0 has type Any |
| 11+9+6 | metadata accessor `$s11SwiftUICore{9Animation,4Font,13AnyTransition}VMa` does not resolve (frozen types reached through an extension) |
| 7 | unavailable on macOS |
| 4 | returns Void; there is no result to compare against Swift |
| ~460 | further parameter/result lowering refusals, each under 10 |

Where the 544 static properties went, by family: 156 `metatype-self`
(protocol or class parent, now named), 144 `unmeasured:` (Array result,
stored with a setter, Locale arrays), 99 `inlinable`, 81 `generic`, 23
`closure-return`, 23 `actor-isolated`, 8 `emit-into-client`, 5
`objc-entry`, 3 `throws-unmeasured`, 2 `async`.

One further bucket moved as a side effect: 388 `receiver parent is not a
resilient struct` (an enum's `==` and kin) now read `name is not spellable
as a Go identifier`, and 12 more reached a named parameter, result or
mangling refusal. None reached accepted.

Per framework, the 23 acceptances:

| framework | +accepted |
|---|---|
| Foundation | 5 (Locale.canonicalIdentifier, canonicalLanguageIdentifier, windowsLocaleCode, InflectionRule.canInflect, URL.currentDirectory) |
| RealityFoundation | 4 |
| GameController | 3 |
| AppKit | 2 |
| ImagePlayground | 2 |
| AppIntents, Charts, CreateML, GroupActivities, SwiftUI, Symbols, TipKit | 1 each |

[PROVED] The pinned populations moved with it:

- `internal/fixture` ledger: 746 declarations (729 + the 17 Staticx
  members), refused 369 -> 368 by count but six earlier static methods
  changed verdict to accepted (`chainedOnImpl`, `D1xStructImpl.origin`,
  `oracleExchange`, `oracleFromElement`, `oracleChained`,
  `oracleFallible`); `metatype-self: static method` 14 -> 8; `static
  receiver property is unsupported` 9 -> 0, now 5 `unmeasured: ... no
  accessor block`, 3 non-final-class and 1 protocol `metatype-self`
  (`swiftgen_darwin_test.go`). Provenance `verified_at_commit` 4fbc0c9 ->
  7655588 (the parent). B0 and C6 gates green
  (`~/tmp/claude-tmp/wf-static/logs/b0c6.log`).
- `internal/cryptokit` regenerated; accepted stays 71; `metatype-self:
  static method` 6 -> 1 and `receiver parent is not a resilient struct`
  71 -> 69 in `family_gate_darwin_test.go`. Zero drift: a second generation
  into a scratch directory is byte-identical for `conformance.json`,
  `cryptokit.gen.go` and `swiftgen.json` (`cmp`), which is stated here
  because `TestCommittedOutputIsCurrent` SKIPs on this host over the
  foreign `coreaidelegates` package and does not itself report cryptokit.
- The swiftui sibling checkout (`github.com/tmc/swiftui`) carries no
  swiftgen-generated package; its generator is applegen. Nothing there is
  regenerated by this slice, and the sibling's dirty tree at a21543a is as
  the value-chain record found it.
- SwiftUI accepted baseline 407 -> 408 (`requireAcceptedBaseline` in the
  B3, let-decision, receiver-property-sole, top-level-callable-kind and
  first-blocker tests; `SurroundingsEffect.dim(intensity:)`), and the
  initializer census records Foundation 405 -> 410 accepted.
- `TestSwiftUIFirstBlockerCensus`: 5744 -> 5743 refused. `static receiver
  property` (64) is gone into the classifier's families; `static member
  metatype` 188 -> 17, with 112 now `Go identifier spelling` (operators),
  71 `parameter type lowering`, 5 `function mangling`; `receiver parent
  kind` 60 -> 38 (enum operators). Eight new families are named in
  `swiftui_first_blocker_darwin_test.go`.
- `TestTopLevelCallableKindSoleCounterfactual`: population 346 unchanged;
  its one `static member metatype` blocker now reads `static method
  receiver kind` (a class's static), gained/lost/changed still 0/0/0.
- `TestGenerateFixture` pins the fifteen new bound names (thirteen static
  methods and two static getters).

## Gate

GATE_TABLE

## What this does not claim

- Nothing about a class's static method or property. The compiler passes
  a final class's metatype in x20 (measured above); binding it is a
  different slice with the falsifier the prompt named.
- The five `generate()` methods of nested key structs in CryptoKit
  (`MLKEM768.PrivateKey` and kin) now reach the mangler and are refused as
  `needs a nominal kind`: the nested parent sits in an extension of an
  enum, and the static context carries the outer name without its kind.
  They throw, and they return a nested struct, so admission would need two
  further measurements; the refusal is honest but its text names the
  mangler's view, not the shape.
- The `Ma` accessors of `SwiftUICore.Animation`, `Font` and
  `AnyTransition` do not resolve from the SwiftUI image; those 26 static
  methods are refused at metadata acquisition. Whether the accessor lives
  under another name in SwiftUICore is Prompt 3's question.
- Stored `{ get set }` static properties export a getter (`vgZ`, verified
  with `nm` on the fixture image) and could be called; they are not, for
  the process-state reason above.
- Static methods reached through a protocol's or a generic type's body
  (69 rows) keep the `metatype-self` refusal unchanged.

## Next work, in the order the census ranks it

1. Operators (802 + 388): `==`, `<`, `+` and kin need a naming scheme
   before anything else can be said about them.
2. Final-class statics: the x20 metatype measurement, with the prompt's
   falsifier, on a fixture final class.
3. Nested struct statics inside enum extensions (52): give the static
   context the outer kind.
