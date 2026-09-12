# Owned-value property getters on a value-chain receiver — measurement record

Date: 2026-09-02. Branch propchain-dev (worktree
~/tmp/agent-collab/swiftgo/propchain-wt, parent 7655588 "swiftgen: admit the
value chain by shape"). Host m4max.local, macOS 26.6.2, arm64. Swift 6.3.3
(swiftlang-6.3.3.1.3), SDK MacOSX 26.5 (25F70), target arm64-apple-macosx26.0.

Before this slice `propertyBinding` refused every property whose type was not
a scalar or a `String`, whatever the receiver was. A value-chain METHOD whose
non-mutating result is a same-module resilient struct was already bound and
already answered through the indirect-result register. This slice says that a
getter-only PROPERTY of the same receiver is the same call with no arguments,
and measures that it is.

Three numbers describe every movement below: how many declarations left a
refusal, how many reached `accepted`, and where the rest went. `accepted` is
the only coverage number.

## The rule

[READ swiftgen/swiftgen.go:3403-3414] `propertyBinding` still binds a scalar
or `String` property itself. Where it used to `return PropertyBinding{}, false`
on any other result type it now delegates:

	return g.ownedValuePropertyBinding(d, kind, isClass)

[READ swiftgen/valuechain.go:569-610] `ownedValuePropertyBinding` binds the
property iff every one of these holds, and refuses by shape otherwise:

- the receiver is not a class (`isClass` false),
- `d.Scope == ScopeType` — a property of an extension is refused for the same
  reason the scalar path refuses one: `swiftmangle.Property` carries one
  module and cannot say the accessor mangles in a different one than the
  extended type is declared in,
- `g.valueChain(d.ParentType)` — the parent is a non-frozen, non-generic
  struct of this module (`swiftgen/swiftgen.go:256`),
- every accessor the interface prints is `get`; `set`, `_read`, `_modify`,
  `unsafeAddress` and `unsafeMutableAddress` all refuse. A setter's parameter
  convention and a coroutine accessor's yield-once convention are separate
  measurements and neither was made here,
- a stored property (no accessor block) is admitted only when `d.IsLet`; a
  stored `var` has a setter,
- `g.ownedValueFor(g.resolveAlias(d.Results[0]))` accepts the type — the same
  function the value-chain method result path uses, so a property and a
  method answering the same type are admitted or refused together,
- `g.manglingModuleOf(d)` is non-empty, `swiftmangle.MangleAccessor(...,
  swiftmangle.Get)` succeeds, and `g.Probe` resolves the resulting symbol in
  the image.

The binding it returns has Go type `*<owned Go name>`, `ValueResult` set to
the answered nominal, and

	GetterPlan: swiftcall.Plan{Symbol: getter, Self: swiftcall.SelfPointer, IndirectResult: true}

[READ swiftgen/valuechain.go:616-634] `emitOwnedValueProperty` writes the
getter body: it is `emitValueChainMethod`'s owned-result tail with no
arguments. The answer's storage is a `swiftruntime.NewManagedValue` sized
from the ANSWER's metadata (not the receiver's), the receiver's address goes
in the self register, the storage address in the indirect-result register,
and the storage is marked initialized only after the call returns without
error.

[READ swiftgen/valuechain.go:289-317] `ownedValues` now walks
`r.Properties` as well as `r.Methods`, so the answered type gets a Go wrapper
(or reuses the receiver wrapper for the same nominal, `ownedValueUsesReceiver`).

Every loop that assumed a property is a scalar or a String was extended, not
excluded, wherever the property has a witness to compare:
`swiftgen/swiftgen.go@efdfe8e60c47:4426` dispatches the emitter, `:5066` and `:5245` emit
the witness differential rows described below, `:5110`, `:5120`, `:5265` and
`:5268` keep an owned-value property out of the rows that render a value
directly, and `swiftgen/async.go` (`asyncResultOf`) skips owned-value
properties when it collects the witnesses of an indirect async result and
only then decides there is no bound property.

## What was measured

[PROVED] The fixture round-trips against compiled Swift, and each field is a
distinct weighting of the receiver. `internal/fixture/fixture.swift` gained
two getter-only properties on `AccS2`:

	public var point: ResilientPoint { ResilientPoint(x: a &* 10 &+ b, y: a &- b) }
	public var swapped: ResilientPoint { ResilientPoint(x: b &* 10 &+ a, y: b &- a) }

`ResilientPoint` is a public non-frozen struct with `x`, `y` and a computed
`sum`, so one property yields three differential rows. `point` and `swapped`
are siblings: a binding driven by the wrong sibling's accessor symbol reads a
different number rather than a plausible one. The generated
`TestDifferential` compares `AccS2.point.x`, `.point.y`, `.point.sum` (and
the same for `swapped`) against the Swift interpretation of the same
expression.

[PROVED] Two on-disk mutations of the generated fixture package make that
differential red. Planted in a scratch copy
(`~/tmp/claude-tmp/wf-propchain/genrun/swiftfixture.gen.go`), verified on
disk, then restored from `swiftfixture.gen.go.orig`:

- drop `IndirectResult: true` from `planAccS2PointGetter`: SIGSEGV inside
  `swiftfixturegenrun.(*AccS2).Point` at `swiftcall.Plan.Execute`
  (`swiftfixture.gen.go:11825`) — the callee wrote its answer through
  whatever x8 held. Log: scratchpad `logs/genrun-diff-mut1.log`.
- point the handle-table entry for the `point` getter at the `swapped`
  accessor symbol: 18 disagreements, `AccS2.point.x: Go = 103, Swift = 40`,
  `AccS2.point.y: Go = 7, Swift = -7`, `AccS2.point.sum: Go = 110,
  Swift = 33`. Log: scratchpad `logs/genrun-diff-mut2.log`.

[PROVED] A Foundation URL property whose type is `URL` reads through the
generated binding and agrees with a `swiftc -O` oracle.
`swiftgen/urlpropchain_oracle_darwin_test.go`
(`TestFoundationURLOwnedPropertySDKRoundTrip`, tagged `swiftgenmutation`)
generates Foundation from
`Foundation.swiftmodule/arm64e-apple-macos.swiftinterface`, asserts
`g.valueChain("URL")` and that `absoluteURL`, `standardized` and
`standardizedFileURL` are bound with `ValueResult == "URL"` and Go type
`*URL`, links the generated package against
`/System/Library/Frameworks/Foundation.framework/Foundation`, and compares
three values for `URL(fileURLWithPath: base + "/a/../a/./b/c.txt")`:

| # | Go call on the generated package | Swift oracle |
|---|---|---|
| 1 | `u.AbsoluteURL().AbsoluteString()` | `u.absoluteURL.absoluteString` |
| 2 | `u.Standardized().AbsoluteString()` | `u.standardized.absoluteString` |
| 3 | `u.StandardizedFileURL().AbsoluteString()` | `u.standardizedFileURL.absoluteString` |

The test asserts `oracle[0] != oracle[2]` before running any arm, so a
sibling-symbol swap cannot be absorbed by two rows that happen to be equal.

Observed GREEN arm (scratchpad `logs/urlprop-oracle-3.log`):

	file:///…/fs/a/../a/./b/c.txt
	file:///…/fs/a/b/c.txt
	file:///…/fs/a/b/c.txt

Three RED arms rewrite the generated `foundation.gen.go` on disk and require
the child `TestURLOwnedProperties` to fail:

- A. drop `IndirectResult: true` from `planURLAbsoluteURLGetter` —
  "detected: exit status 1 / SIGSEGV: segmentation violation / signal
  arrived during cgo execution … urlpropchain_test.go:41".
- B. point the handle-table entry for the `absoluteURL` getter at
  `$s10Foundation3URLV016standardizedFileB0ACvg` — "absoluteURL.absoluteString
  = "file:///…/fs/a/b/c.txt", swift oracle printed
  "file:///…/fs/a/../a/./b/c.txt"".
- C. alias the answer to the receiver's storage in
  `func (v *URL) StandardizedFileURL()` (`value: result` -> `value: v.value`)
  — "standardizedFileURL.absoluteString = "file:///…/fs/a/../a/./b/c.txt",
  swift oracle printed "file:///…/fs/a/b/c.txt"".

[PROVED, and it refutes a prediction this record keeps] Arm D applies exactly
the aliasing of arm C to `AbsoluteURL()` and the test asserts it must still
PASS. It was written as a fourth RED arm and it was green: an absolute file
URL's `absoluteURL` is its own value, so no comparison of strings can see the
alias. The arm stays in the test as a measurement rather than being deleted,
because it is the reason arm C names `StandardizedFileURL` and not the first
property in the list.

Run: `SWIFTGO_MUTATION_SUITE_CHILD=1 GOWORK=off go test -count=1 -timeout 90m
-tags swiftgenmutation -v -run '^TestFoundationURLOwnedPropertySDKRoundTrip$'
./swiftgen`. Result: PASS in 9.08s.

[PROVED] The name of the differential helper had to change, and only the SDK
oracle could show it. The first spelling was
`swiftVerify<Receiver><Property><Witness>`, which collides with the existing
scalar helper `swiftVerify<Receiver><Property>` for the receiver that IS the
owned value: in Foundation, `Locale.collation` and the `LocaleCollation`
receiver's own `debugDescription` both spell
`swiftVerifyLocaleCollationDebugDescription`, and so do `measurementSystem`
and `numberingSystem`. The generated package did not compile
("redeclared in this block"). The fix is one function,
`ownedPropertyVerifyName` (`swiftgen/valuechain.go:675`), read by both the
helper declaration (`valuechain.go:682`) and the row that calls it
(`swiftgen/swiftgen.go@efdfe8e60c47:5252`) so the two cannot drift; the prefix is
`swiftVerifyOwnedProperty`. The fixture could not have caught this.

## What moved

[PROVED] SDK census over every `arm64e-apple-macos.swiftinterface` under
`$(xcrun --show-sdk-path)/System/Library/Frameworks`, generator at 7655588
(`census-before.json`) and at 7655588 plus this slice
(`census-after.json`), joined on (framework, identity):
50694 rows, 46941 unique keys, identical key sets on both sides.

	$ python3 ~/tmp/claude-tmp/wf-propchain/join.py

**99 declarations left a refusal, 99 reached accepted, 1 entered another
bucket, 0 were lost and 0 regressed.** SDK-wide accepted 2411 -> 2510.

What the 99 left: 96 `unsupported property type`, 3 `initializer is ambiguous
or unsupported`.

| framework | reached accepted | another bucket | lost | accepted before -> after |
|---|---|---|---|---|
| Symbols | 68 | 0 | 0 | 33 -> 101 |
| Foundation | 13 | 1 | 0 | 405 -> 418 |
| CryptoKit | 10 | 0 | 0 | 71 -> 81 |
| RealityFoundation | 4 | 0 | 0 | 308 -> 312 |
| SwiftData | 2 | 0 | 0 | 32 -> 34 |
| SwiftUI | 2 | 0 | 0 | 407 -> 409 |
| Vision | 0 | 0 | 0 | 3 -> 3 |
| CreateML | 0 | 0 | 0 | 96 -> 96 |

The three initializers are `CryptoKit.Curve25519.KeyAgreement.PrivateKey.init()`,
`CryptoKit.Curve25519.Signing.PrivateKey.init()` and
`SwiftUI.ProgressiveImmersionStyle.init()`. None of them is a new
measurement: each receiver had no bound member before, so the generator built
no receiver wrapper for it and the initializer had nowhere to land. The
property built the wrapper.

The one reclassification is
`Foundation.IndexSet.rangeView(of:)`, which moved from `receiver method is
ambiguous or unsupported` to `Go name RangeView is already declared on
receiver IndexSet; the method cannot be named without shadowing it` — the new
`rangeView` getter took the Go name. It was refused before and is refused
now.

Vision and CreateML are in the table because the task named them: neither
moved. Vision's 3 accepted and CreateML's 96 are unchanged.

[PROVED] The pinned populations that moved, each re-pinned with prose naming
the declarations rather than the new number alone:

- `requireAcceptedBaseline` 407 -> 409 at five sites (`b3_framework_sole`,
  `let_decision_sole`, `receiver_property_sole`, `swiftui_first_blocker`,
  `top_level_callable_kind_sole`): `ProgressiveImmersionStyle.aspectRatio.getter`
  (type `SwiftUI.ProgressiveImmersionAspect`) and the initializer it admitted.
- `TestSwiftUIFirstBlockerCensus`: `receiver property type lowering`
  501 -> 500, `receiver initializer selection` 190 -> 189, refused
  5744 -> 5742. No other family moved, so nothing was reclassified in SwiftUI.
- `TestReceiverPropertyTypeSoleCounterfactual`: population 501 -> 500 and its
  next-blocker `property accessor is unresolved or unsupported` 498 -> 497,
  the same declaration in both. gained/lost/changed still 0/0/0.
- `TestTopLevelCallableKindSoleCounterfactual`: init population 256 -> 255,
  var unchanged at 90, next blocker `receiver method selection` 271 -> 270.
- `TestStoredLetDecisionSiteCounterfactual`: the decision-site census gains
  `ProgressiveImmersionStyle.aspectRatio.getter`, because
  `ownedValuePropertyBinding` calls `propertyBindingVisit` too. It is NOT in
  the counterfactual's gains: the owned-value path is getter-only by
  construction, so `measureStoredLetAsSettable` cannot move it, and the
  corrected-vs-broken delta stays 14/0/0.
- `TestInitializerCensus`: CryptoKit `[617 81 536]` population 7, blocker
  `receiver method is ambiguous or unsupported` 4; Foundation
  `[6645 418 6227]`, population and blockers unchanged; SwiftUI
  `[6151 409 5742]` population 255, blocker 189.
- `TestF1ClosureAdmission` / `testdata/f1/f1-closure-admission.json`:
  CK-F0-1 `module_accepted` 63 -> 73 (config=census) and 71 -> 81
  (config=binding). No closure row moved: the per-identity rows and the
  closure accepted/denominator counts are unchanged.
- `TestCryptoKitValueChainMovesExactlyTheMeasuredDeclarations`: chain-off
  accepted unchanged at 24 — `ownedValuePropertyBinding` refuses unless the
  receiver is a value chain, so nothing leaks into the baseline — and
  chain-on 71 -> 81. The ten are pinned by mangled symbol: six `publicKey`
  getters added to `nistPrivateKeyValueChainGains`, and a new
  `curve25519PrivateKeyValueChainGains` carrying the two Curve25519
  `publicKey` getters and their two `init()`s.
- `internal/fixture` ledger (`swiftgen/testdata/swiftfixture.ledger.json`):
  729 -> 731 declarations, both new (`swiftfixture.AccS2.point.getter`,
  `swiftfixture.AccS2.swapped.getter`), both accepted; refused unchanged at
  369, accepted 360 -> 362; no verdict changed. Provenance re-recorded at the
  parent: `verified_at_commit` 4fbc0c9 -> 7655588, `source_sha256`
  65bb4fae… -> e528e9e1…, `interface_sha256` 9b396560….
  `TestB0LedgerGate`, `TestB0LedgerProvenanceTeeth`,
  `TestC6ReplayFromRecordedInputs`, `TestC6ReplayMutationTeeth` green.

[PROVED] `internal/cryptokit` regenerated with the command
`TestCommittedOutputIsCurrent` prints:

	GOWORK=off go run ./cmd/swiftgo gen -macos 26.0 -arch arm64e \
	  -verify-samples internal/cryptokit/verify_samples.json \
	  $(xcrun --show-sdk-path)/System/Library/Frameworks/CryptoKit.framework/Versions/A/Modules/CryptoKit.swiftmodule/arm64e-apple-macos.swiftinterface \
	  CryptoKit /System/Library/Frameworks/CryptoKit.framework/CryptoKit \
	  -o internal/cryptokit

reporting "81 accepted, 536 refused". Four files changed:
`cryptokit.gen.go` (+1176 lines: ten new bindings, the `Curve25519*PublicKey`
owned-value wrappers and their metadata plans), `conformance.json`,
`swiftgen.json`, and `cryptokit.gen_test.go`, whose two generated lifetime
tests now name `NewCurve25519KeyAgreementPrivateKey()`/`PublicKey()` instead
of `NewInsecureMD5()`/`Finalize()` because the emitter picks the first
receiver in order. `swiftui` regenerates byte-identical
(`go generate ./...` in `swiftui/`, no file changed): its generated sources
come from the swiftuiprobe manifests, not from swiftgen.

## Gate

Run one package at a time in this worktree at 7655588 plus this slice, with
`GOWORK=off SWIFTUI_SIBLING_REPO=/Volumes/tmc/go/src/github.com/tmc/swiftui
go test -count=1 -timeout 90m -v <pkg>`. Logs: scratchpad
`~/tmp/claude-tmp/wf-propchain/logs/`.

| package | RUN | PASS | FAIL (top level) | SKIP | wall |
|---|---|---|---|---|---|
| ./swiftgen | 1484 | 1470 | 1 | 7 | 984.0s |
| ./internal/cryptokit | 67 | 67 | 0 | 0 | 8.0s |
| ./swiftui | 77 | 66 | 4 | 3 | 27.7s |
| ./swiftruntime | 131 | 131 | 0 | 0 | 0.7s |
| ./swiftcall | 156 | 156 | 0 | 0 | 2.7s |

(The 35 `--- FAIL` lines in the swiftgen log and the 9 in the swiftui log
include nested reds that oracles and teeth REPORT as evidence; the column
above counts the top-level ones.)

`./swiftgen`'s one FAIL is `TestSwiftgenMutationSuite`. Its tagged child run
is 897 RUN / 298 top-level PASS with exactly one top-level red of its own,
`TestS1GeneratedCallPlanTeeth`, which refuses to score because its null
control `TestS1ModifierSymbolsGate` is red:

	swiftui oracle tracked tree at a21543ac750e2ebf9ffd6562845f84efccb6d118
	is dirty and cannot be attributed to that commit:
	    M example_test.go
	     M examples/accessibility/main.go
	     M lib_test.go

`./swiftui`'s four are `TestSwiftuiOracleSuite`, `TestS1ModifierSymbolsGate`,
`TestS1GenericOrderGate` and `TestS1DestroyGate`, every one of them naming the
same three modified files in the same sibling tree. That tree is
`/Volumes/tmc/go/src/github.com/tmc/swiftui`, a repository this slice does not
touch; `git -C … status --porcelain` shows the same three `M` entries. The
condition is environmental and predates this slice — the value-chain record of
2026-09-02 reports the same `TestS1GeneratedCallPlanTeeth` red for the same
reason.

`TestB0LedgerGate`, `TestB0LedgerProvenanceTeeth`,
`TestC6ReplayFromRecordedInputs` and `TestC6ReplayMutationTeeth` are green in
the run above, and `TestCommittedOutputIsCurrent` now abstains as a foreign-host
partition ("1 of 2 generated packages are assigned to the other host") rather
than reporting `internal/cryptokit` stale, which is what the regeneration
above fixed.

## What this does not claim

- Nothing about SETTING an owned-value property. Every accessor other than
  `get` refuses, and a stored `var` refuses. A setter's parameter convention
  (does the callee take the new value at +0 or +1, in a register or through
  memory?) was not measured.
- Nothing about `_read`/`_modify`. A coroutine accessor's yield-once
  convention is a separate measurement and is still refused by name.
- Nothing about a property of an extension, a class receiver, a frozen or
  generic parent, or a static property. All four refuse before
  `ownedValueFor` is consulted.
- Nothing new about which TYPES can be owned: `ownedValueFor` is unchanged,
  so a property is admitted exactly where a method returning the same type
  already was.
- The three initializers that reached accepted are not a measurement of
  initializers. They are the receiver-wrapper coupling that
  `let_decision_sole` and `initializer_kind_sole` already describe: a type
  with no bound member gets no wrapper.
- Arm D of the SDK oracle is a green measurement, not a tooth. It says only
  that an alias between a receiver and its own `absoluteURL` is invisible to
  a string comparison; it is not evidence that the alias is correct.
- `TestS1GeneratedCallPlanTeeth` and the four `./swiftui` reds depend on the
  sibling swiftui oracle tree being clean. They are not witnesses for or
  against this slice.

## Next work, in the order the census ranks it

1. Setters on a value-chain receiver. `unsupported property type` still holds
   96 SDK declarations after this slice, and `property accessor is unresolved
   or unsupported` holds 497 in SwiftUI alone; the settable ones need the
   parameter convention measured.
2. Coroutine accessors (`_read`/`_modify`): 3 in the SwiftUI
   receiver-property population, refused by name.
3. Owned-value properties of an EXTENSION of a same-module type. The refusal
   is `swiftmangle.Property` carrying one module, the same blocker the scalar
   path has; it is a mangling change, not an ABI measurement.
4. The `Foundation.IndexSet.rangeView(of:)` name collision this slice
   created: an overload on a value-chain receiver needs the label-suffixed
   names the initializers already get.

## Corrections 2026-09-03

Recorded after adversarial review of the landed slice at efdfe8e. Earlier
sections are left as written.

1. "`unsupported property type` still holds 96 SDK declarations after this
   slice" (Next work, item 1) is wrong. 96 is the number of declarations that
   LEFT that reason for accepted; the residual is 6236 (6332 before, 6236
   after, unique keys). The ranking of item 1 rests on the residual, not on
   the departure count.
2. `swiftgen/valuechain.go` said every owned-value property the generator had
   bound was differentiated. Measured on this host's SDK: 96 admitted, 7
   differentiated (Foundation 13/7, Symbols 68/0, CryptoKit 8/0,
   RealityFoundation 4/0, SwiftData 2/0, SwiftUI 1/0). The comment is
   corrected and `TestOwnedValuePropertyDifferentiationIsDisclosed` pins the
   pair per framework. The 89 undifferentiated getters rest on the fixture
   (AccS2.point/.swapped) and Foundation.URL measurements only.
3. The slice's join tool (join.py) keyed on (framework, identity) last-wins
   and dropped 13 duplicate rows, so the accepted totals it printed (2411 ->
   2510) are 13 low; the census rows say 2424 -> 2523. The three movement
   numbers (99 reached accepted, 1 entered another bucket, 0 lost) were
   re-derived with duplicate-safe joins by three independent reviewers and
   hold. Totals are to be read from census rows, never from the join.
4. The ledger recorded verified_at_commit 7655588 while describing the
   fixture committed at efdfe8e (source_sha256 e528e9e1...; 7655588's fixture
   hashes to 65bb4fae...). Nothing checked the pair. verified_at_commit now
   names efdfe8e, and `TestB0LedgerProvenanceNamesItsSource` requires the
   fixture at the named commit to hash to source_sha256, with a planted arm
   that must find an earlier commit carrying a different fixture.
5. The eight CryptoKit `publicKey` getters this slice admitted had no
   differential row and no caller. That is fixed on the integration branch,
   not here: the six NIST identities are listed in verify_samples.json
   external_properties and witnessed by K7 (x509 parse of the derived public
   PEM, PublicKey.Equal against Go's derivation); the two Curve25519 getters
   remain undifferentiated and are counted in item 2.
6. `internal/cryptokit/family_gate_darwin_test.go` said "71 accepted ... which
   seventy-one" beside k1Accepted = 81; corrected to 81.

## Errata — 2026-09-11, swiftgen.go split

[CORRECTED] Citations above name line positions in `swiftgen/swiftgen.go`
that the 2026-09-11 split of that file moved into other files of the same
package. See `docs/specs/swiftgen-split-errata-2026-09-11.md` for the complete mapping
and the status of each cited line range. The original record is preserved
above.
