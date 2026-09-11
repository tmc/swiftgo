# T1a generic signature parsing — 2026-08-16

Status: T1a complete, on branch `main-pi-session`, parent commit `ba07e52`.
[INFERRED: milestone split from `docs/specs/generic-interop-roadmap-2026-08-14.md`;
T1 is cut into T1a parse and classify, T1b metadata instantiation, T1c witness
acquisition]

T1a reads a declaration's generic signature and names the requirement kind that
stops a caller. It executes nothing, instantiates no metadata, and acquires no
witness table: those are T1b and T1c.

## What the tree did before

Generic syntax was a substring sniff. One detection site,
`swiftinterface/swiftinterface.go`, appended the magic attribute `generic_sig`
and threw the `<T ...>` text away; a where clause was found by `parseResult` as
a literal `" where "` after the arrow and cut off. Nothing about depth, index,
requirement kind, substitution or dependent member survived into `Decl`.
Classify collapsed every one of them into `VerdictGeneric` /
`"generic signature"`. [READ: `swiftinterface/swiftinterface.go` at `ba07e52`]

Exactly two generic refusal strings reached the ledger, three declarations each:

```
$ python3 -c "import json;d=json.load(open('swiftgen/testdata/swiftfixture.ledger.json'));print({k:v for k,v in d['reason_histogram'].items() if 'generic' in k})"
{'generic receiver parent': 3, 'generic: generic signature': 3}
```

[PROVED: run on the shipped tree]

## What T1a adds

`swiftinterface/generic.go` is new and holds the whole reader.

| Fact retained | Where |
| --- | --- |
| type parameters, with depth, index and inherited | `Decl.GenericParams` |
| a list present but not enumerated | `Decl.GenericParamsUnread` |
| an enclosing context whose parameters are unreadable | `Decl.GenericContextUnread` |
| the declaration's own requirements, in source order | `Decl.GenericRequirements` |
| the enclosing extension's requirements | `Decl.ExtensionRequirements` |
| generic arguments applied at each use site | `Decl.Substitutions` |
| types written as members of a type parameter | `Decl.DependentMembers` |

Four requirement kinds, each with its own verdict and its own refusal:

| kind | spelling | exact refusal reason, as `Decl.Reason` |
| --- | --- | --- |
| conformance | `T : P` | `conformance requirement T : Swift.Error; no witness table is acquired` |
| same-type | `T == U` | `same-type requirement Output == S.Element; no substitution map is formed` |
| layout | `T : AnyObject` | `layout requirement T : AnyObject; no layout constraint is read` |
| superclass | `T : C` | `superclass requirement T : RealityFoundation.__RKEntityTrigger; no class metadata is resolved` |

All four take `VerdictGenericRuntime` (`"generic-runtime"`), which was declared
and never assigned in any non-test file before this slice. In the ledger the
reason is verdict-prefixed, because `swiftgen` composes
`string(d.Verdict) + ": " + d.Reason`:

```
$ go test -count=1 -v -run TestT1aRequirementRefusalReachesTheLedger ./swiftgen/
=== RUN   TestT1aRequirementRefusalReachesTheLedger
=== RUN   TestT1aRequirementRefusalReachesTheLedger/conformance
=== RUN   TestT1aRequirementRefusalReachesTheLedger/sameType
=== RUN   TestT1aRequirementRefusalReachesTheLedger/layout
=== RUN   TestT1aRequirementRefusalReachesTheLedger/superclass
=== RUN   TestT1aRequirementRefusalReachesTheLedger/unconstrained
--- PASS: TestT1aRequirementRefusalReachesTheLedger (0.00s)
    --- PASS: TestT1aRequirementRefusalReachesTheLedger/conformance (0.00s)
    --- PASS: TestT1aRequirementRefusalReachesTheLedger/sameType (0.00s)
    --- PASS: TestT1aRequirementRefusalReachesTheLedger/layout (0.00s)
    --- PASS: TestT1aRequirementRefusalReachesTheLedger/superclass (0.00s)
    --- PASS: TestT1aRequirementRefusalReachesTheLedger/unconstrained (0.00s)
PASS
ok  	github.com/tmc/swiftgo/swiftgen	5.660s
```

[PROVED] The five strings that test asserts whole are the five the ledger would
carry:

```
generic-runtime: conformance requirement T : Swift.Error; no witness table is acquired
generic-runtime: same-type requirement Output == S.Element; no substitution map is formed
generic-runtime: layout requirement T : AnyObject; no layout constraint is read
generic-runtime: superclass requirement T : RealityFoundation.__RKEntityTrigger; no class metadata is resolved
generic: generic signature
```

The last is the control: an **unconstrained** signature keeps the exact string
the frozen ledger already carries three times. That is deliberate — see
"Changed expectations".

`swiftgen` composes that prefix in three places: `Generator.bind`, the receiver
selection branch of `Generate`, and `receiverRefusal`, which returns its own
generic refusal — the bare, unprefixed `"generic receiver parent"` — without
going through Classify at all. This gate covers `Generator.bind`, which is the
path a top-level generic func takes and therefore the path all three of the
ledger's `generic: generic signature` entries take (indices 49, 50 and 235,
`genericIdentity`, `genericUnspecialized` and `swiftclosurexGenericCall`). The
other two sites are neither exercised by this gate nor changed by T1a. Mutating
the wrong one of the three leaves this gate green — measured, and the reason
mutation F below names `Generator.bind` rather than the composition line the
survey pointed at.

## Where the refusal sits

Exactly where `generic_sig` sat: inside `Classify`'s attribute loop, at the
`generic_sig` branch, after `@_alwaysEmitIntoClient`, `@inlinable`, `async_sig`
and the actor check. A refusal placed above `@_alwaysEmitIntoClient` would take
`corpus_test.go`'s `genericWithWhereClause` row, whose checked-in verdict is
`VerdictEmitIntoClient` and whose declaration carries two requirements. That row
is unchanged and green, and `generic_test.go` states the same rule again as
`emitIntoClientOutranksTheRequirement`. [PROVED: `go test -count=1
./swiftinterface/` → ok]

One correction to the record: the loop's answer is decided by **attribute
order**, not by the order of the `if` statements inside it, and `generic_sig` is
appended to `Decl.Attributes` before `async_sig`. A generic async declaration
therefore reports the generic answer, not the async one. [PROVED: a scratch
program importing the shipped package printed
`attrs=[generic_sig async_sig] verdict=generic reason=generic signature` for
`public func f<T>(_ v: T) async -> T`, and
`attrs=[generic_sig async_sig] verdict=generic-runtime reason=conformance
requirement T : Swift.Sendable; no witness table is acquired` for the same line
with `where T : Swift.Sendable`]

## What T1a deliberately did not change

Which declarations are marked generic is unchanged. The func trigger is still
"the parsed name contains `<`" and the non-func trigger is still "the line
contains `<` and `>`".

This is a decision, not an oversight. Making the detector precise reclassifies
declarations outside the fixture, where no release command can see it, and in at
least two shapes it would turn a refusal into an **admission**:

- An operator named `<` parses to the name `<`. Under the existing trigger the
  name truncates to empty and Classify answers `no-symbol` /
  `"no declaration name"`. A precise parser that declined to call `<` a generic
  parameter list would leave the name as `<`, and an operator whose name does
  not contain an angle bracket is admitted today: a scratch program importing
  the shipped package printed `verdict=direct reason=direct call` for
  `public func == (a: Swift.Int, b: Swift.Int) -> Swift.Bool`, so `<` would land
  there too. [PROVED: the same probe printed
  `attrs=[generic_sig] verdict=no-symbol reason=no declaration name` for
  `public func < (a: Swift.Int, b: Swift.Int) -> Swift.Bool`; the row
  `operatorNamedAngleBracket` in `swiftinterface/generic_test.go` quotes the
  Synchronization line verbatim and pins `no-symbol`. The Synchronization line
  is `static` and `@_alwaysEmitIntoClient`, so untruncated it would reach
  `emit-into-client` rather than `direct`; the free-function form above is the
  one that reaches `direct`.]
- `public init(s: Swift.Set<Swift.Int>)` is marked generic today by the coarse
  line test. A precise parser would find no signature, and `Swift.Set<Swift.Int>`
  is an accepted parameter type in twelve of the fixture's 157 accepted
  identities, so the initializer would become bindable with nothing measured
  behind it. [INFERRED from the accepted identity list; no such initializer is in
  the fixture, which is exactly why the release commands could not see it]

The over-refusal that remains is checked in rather than left implicit: the row
`varWithBoundGenericTypeIsStillMarked` quotes a verbatim PermissionKit property
that applies generic arguments, declares no type parameters, and is still
answered `generic`/`"generic signature"`. Reading the signature and deciding
which declarations are refused are two changes; T1b is where the second one
belongs, because that is where a substitution is actually formed.

`swiftmangle` is untouched. It models a bound generic **type** and has no notion
of a generic **signature**; the spelling T1a needs is a swiftinterface-side
rendering, not a mangling. [READ: `swiftmangle/function.go` doc comment,
`swiftmangle/symbol.go` `stdlibGenerics`]

## Disclosed limits

Each is a field on `Decl` rather than a guess:

- An extension of a generic type does not spell its parameters, so a member's
  own parameters cannot be given their Swift depth.
  `Decl.GenericContextUnread` records it and the recorded depth is a lower
  bound. [PROVED: row `memberOfGenericExtension`]
- `T : C` and `T : P` are the same syntax. `resolveSuperclassRequirements`
  answers it for a class the same file declares; a class in another module is on
  no line of the file and the constraint stays read as a conformance. Both
  refuse. [PROVED: rows `superclassRequirement` and
  `superclassOfAnotherModuleReadsAsConformance`]
- A parameter pack, `<each T>`, is not enumerated.
  `Decl.GenericParamsUnread` records that the list is present and unread, which
  is a different answer from having none. [PROVED: row `parameterPack`]

## Corpus measurements

Over the 888 `.swiftinterface` files under
`/Library/Developer/CommandLineTools/SDKs/MacOSX26.5.sdk`:

| measurement | command | result |
| --- | --- | --- |
| each of the 11 verbatim lines quoted in `generic_test.go` | `grep -rlF -- "<input>" $F` | 4 files each |
| a constraint inside the parameter list | `grep -hE 'func [A-Za-z_][A-Za-z0-9_]*<[A-Za-z_][A-Za-z0-9_]* : [A-Za-z_.]+>\('` | 0 |
| `@_specialize` on a declaration's own line | `grep -hE '@_specialize\([^)]*where[^)]*\).*func '` | 0 |

[PROVED: all three run against `F=$(find $SDK -name '*.swiftinterface')` on this
host] The second is why swiftc prints every constraint into the where clause and
why the inline form's test row is synthesized; the third is why the
`@_specialize` confound is tested in both the fixture's two-line form and a
synthesized one-line form.

The fixture cannot exercise a requirement of any kind: 4 generic parameter
lists, all unconstrained, and the one `where` spelling in it lives inside
`@_specialize`. [READ: `internal/fixture/fixture.swift` as built by
`buildFixture`; the built interface is 460 lines and parses to 344 declarations
with 4 carrying `generic_sig`, printed by a scratch program importing the
shipped package] That is why the per-kind gate lives in
`swiftinterface/generic_test.go` over quoted SDK lines and the ledger-string
gate drives `Generate` over a parsed SDK line, rather than growing the fixture:
inserting a declaration shifts every later index and rewrites all 344 entries.

## Changed expectations

**None.** No checked-in expectation's value moved, and no expectation was
deleted. What was checked, and how:

1. **The frozen ledger is unmoved.** `git diff --numstat -- swiftgen/testdata/`
   produced 0 lines. Read from the file:
   `total 344, accepted 157, refused 187, 54 reason buckets summing to 187`,
   with `'generic receiver parent': 3` and `'generic: generic signature': 3`.
   [PROVED]

2. **Zero removals, and zero additions, in the accepted-identity set.** A
   conformance was generated on the shipped tree and its accepted identities
   compared against the `ba07e52` ledger's:

   ```
   $ go run ./cmd/swiftgo gen -macos 26.0 $D/swiftfixture.swiftinterface swiftfixture $D/libswiftfixture.dylib -o $OUT
   157 accepted, 187 refused
   $ git show ba07e52:swiftgen/testdata/swiftfixture.ledger.json > before.json
   $ comm -23 before-accepted.txt after-accepted.txt     # removals
   $ comm -13 before-accepted.txt after-accepted.txt     # additions
   ```

   Both printed nothing. The refusal histogram diff is empty and the refused
   identity list is equal. [PROVED]

3. **No fixture declaration changed verdict or reason.** A scratch program
   importing the shipped package printed one line per declaration —
   index, kind, name, `generic_sig`, `ParentGeneric`, `ExtensionGeneric`, scope,
   verdict, reason — before and after the change; `diff` of the two 344-line
   dumps is empty. [PROVED]

4. **The mutation manifest grew and nothing in it was rewritten.**
   `grep -c '{name: "'` reads 83 at `ba07e52` and 88 on the shipped tree; the
   five added entries are the T1a teeth. No existing entry's name, test, gate,
   null control or anchor was edited. [PROVED]

`VerdictGenericRuntime` was declared and never assigned before this slice, so
claiming it removes a dead name rather than changing a live one. Its doc comment
and `VerdictGeneric`'s are new; neither constant's value moved.

## Gates

| Gate | File | What it states | Proved to discriminate by |
| --- | --- | --- | --- |
| `TestT1aGenericSignatureParse` | `swiftinterface/generic_test.go` | 20 rows, positive and negative, each asserting every parsed field and the verdict and reason | mutation E |
| `TestT1aEveryRequirementKindHasItsOwnRefusal` | `swiftinterface/generic_test.go` | every declared requirement kind reaches Classify with its own whole string, the four are distinct, none is the unconstrained message | mutations A, B, D |
| `TestT1aAttributeWhereIsNotARequirement` | `swiftinterface/generic_test.go` | `@_specialize`'s parenthesised where clause is not a requirement, in both spellings | mutation C |
| `TestT1aRequirementRefusalReachesTheLedger` | `swiftgen/genericrefusal_ledger_test.go` | the verdict-prefixed string a ledger bucket carries, per kind, through `Generate` and `Generator.bind` | mutation F |
| `TestT1aGenericMutationTeeth` | `swiftgen/generic_teeth_darwin_test.go` | the five mutations above, run against a scratch copy with a null control first | it is the tooth |
| `TestMutationManifestIsTheTaggedSuite`, `TestChildTestingTeethAreTagged`, `TestMutationNullControlsExist` | `swiftgen/mutationmanifest_test.go` | the five new teeth are tagged, recorded, uniquely anchored and null-controlled | pre-existing, proved in G2m |
| `TestB0LedgerGate` | `swiftgen/ledger_gate_test.go` | the frozen 344-entry ledger against a freshly generated conformance | pre-existing, proved in B0 |

### Gate proofs

Each mutation was applied to a **fresh tar copy** of the tree
(`tar cf - --exclude='.git' . | (cd $SCRATCH && tar xf -)`), never by
`git checkout --`, and the check was read back from the copy.

Null control, on the unmutated copy:

```
$ cd $SCRATCH/swiftinterface && go test -count=1 -v \
    -run 'TestT1aEveryRequirementKindHasItsOwnRefusal|TestT1aAttributeWhereIsNotARequirement|TestT1aGenericSignatureParse' .
--- PASS: TestT1aGenericSignatureParse (0.00s)
--- PASS: TestT1aEveryRequirementKindHasItsOwnRefusal (0.00s)
--- PASS: TestT1aAttributeWhereIsNotARequirement (0.00s)
PASS
ok  	github.com/tmc/swiftgo/swiftinterface	0.237s
```

**A — the requirement refusal falls back to the generic message.** In
`swiftinterface.go`, the `if r, ok := unhonouredRequirement(d); ok { … }` block
inside the `generic_sig` branch replaced by `_ = unhonouredRequirement`.

```
    generic_test.go:521: Reason = "generic signature", want "conformance requirement T : Swift.Error; no witness table is acquired"
--- FAIL: TestT1aEveryRequirementKindHasItsOwnRefusal (0.00s)
    --- FAIL: TestT1aEveryRequirementKindHasItsOwnRefusal/conformance (0.00s)
    --- FAIL: TestT1aEveryRequirementKindHasItsOwnRefusal/same-type (0.00s)
    --- FAIL: TestT1aEveryRequirementKindHasItsOwnRefusal/layout (0.00s)
    --- FAIL: TestT1aEveryRequirementKindHasItsOwnRefusal/superclass (0.00s)
FAIL
FAIL	github.com/tmc/swiftgo/swiftinterface	0.238s
```

**B — two requirement kinds share one message.** In `generic.go`, the same-type
arm of `requirementReason` returns the conformance wording.

```
    generic_test.go:521: Reason = "conformance requirement Output == S.Element; no witness table is acquired", want "same-type requirement Output == S.Element; no substitution map is formed"
--- FAIL: TestT1aEveryRequirementKindHasItsOwnRefusal (0.00s)
    --- PASS: TestT1aEveryRequirementKindHasItsOwnRefusal/conformance (0.00s)
    --- FAIL: TestT1aEveryRequirementKindHasItsOwnRefusal/same-type (0.00s)
```

**C — the where clause read out of an attribute.** In `generic.go`,
`whereClause`'s `i := findTop(line, " where ")` replaced by
`i := strings.Index(line, " where ")`.

```
    generic_test.go:558: read [T == Swift.Int64) public func genericIdentity<T>(_ val: T) -> T] out of an attribute; the declaration states no requirement
--- FAIL: TestT1aAttributeWhereIsNotARequirement (0.00s)
    --- PASS: TestT1aAttributeWhereIsNotARequirement/attributeOnItsOwnLine (0.00s)
    --- FAIL: TestT1aAttributeWhereIsNotARequirement/attributeOnTheDeclarationLine (0.00s)
```

**D — the superclass constraint left read as a conformance.** In `generic.go`,
`resolveSuperclassRequirements` tests `r.Kind == RequirementSuperclass`, which is
never true.

```
    generic_test.go:515: read requirement kind "conformance", want "superclass"
--- FAIL: TestT1aEveryRequirementKindHasItsOwnRefusal (0.00s)
    --- FAIL: TestT1aEveryRequirementKindHasItsOwnRefusal/superclass (0.00s)
```

**E — the metatype spelling recorded as a dependent member.** In `generic.go`,
`dependentMembersOf` drops a trailing `"Metatype"` instead of `"Type"` or
`"Protocol"`.

```
    generic_test.go:434: DependentMembers = ["T.Type"], want []
    generic_test.go:434: DependentMembers = ["C.Element.Type" "C.Element"], want ["C.Element"]
--- FAIL: TestT1aGenericSignatureParse (0.00s)
    --- FAIL: TestT1aGenericSignatureParse/layoutRequirementFunc (0.00s)
    --- FAIL: TestT1aGenericSignatureParse/superclassRequirement (0.00s)
```

**F — the ledger reason loses its verdict prefix.** In `swiftgen/swiftgen.go`,
`Generator.bind`'s non-direct branch returns `d.Reason` instead of
`string(d.Verdict) + ": " + d.Reason`. Run on its own tar copy, null control
first:

```
$ cd $SCRATCH/swiftgen && go test -count=1 -v -run TestT1aRequirementRefusalReachesTheLedger .
--- PASS: TestT1aRequirementRefusalReachesTheLedger (0.00s)
PASS
ok  	github.com/tmc/swiftgo/swiftgen	5.674s
```

```
    genericrefusal_ledger_test.go:93: ledger reason = "conformance requirement T : Swift.Error; no witness table is acquired", want "generic-runtime: conformance requirement T : Swift.Error; no witness table is acquired"
    genericrefusal_ledger_test.go:93: ledger reason = "generic signature", want "generic: generic signature"
--- FAIL: TestT1aRequirementRefusalReachesTheLedger (0.00s)
    --- FAIL: TestT1aRequirementRefusalReachesTheLedger/conformance (0.00s)
    --- FAIL: TestT1aRequirementRefusalReachesTheLedger/sameType (0.00s)
    --- FAIL: TestT1aRequirementRefusalReachesTheLedger/layout (0.00s)
    --- FAIL: TestT1aRequirementRefusalReachesTheLedger/superclass (0.00s)
```

The first attempt at this proof mutated the composition line in `Generate`'s
receiver selection branch and the gate **stayed green**, which is why the
paragraph above names the site. A mutation that leaves the check passing is not
evidence that the check has teeth; it is evidence that it covers a different
line.

F is a recorded manual proof, not a permanent tooth. The five permanent teeth
copy `swiftinterface`, which is a handful of files with no build requirements; a
tooth for F would have to copy `swiftgen` with its `testdata` and run a child
suite that needs swiftc, for a defect in a three-line composition that no other
slice is about. That trade is stated here rather than taken silently: if a later
slice moves the composition, this proof goes stale and nothing turns red.

Every mutated run reached `=== RUN` for its gate and reported
`--- FAIL: <gate>`; none produced `[build failed]`, `[setup failed]`,
`build constraints exclude`, a typecheck error, or `--- SKIP`. The tooth itself
asserts all of those conditions on every case, and fails if the check still
passed. Run as the tooth:

```
$ go test -count=1 -tags swiftgenmutation -run TestT1aGenericMutationTeeth -v -timeout 20m ./swiftgen/
--- PASS: TestT1aGenericMutationTeeth (3.82s)
    --- PASS: TestT1aGenericMutationTeeth/requirement_refusal_falls_back_to_the_generic_message (0.55s)
    --- PASS: TestT1aGenericMutationTeeth/two_requirement_kinds_share_one_message (0.52s)
    --- PASS: TestT1aGenericMutationTeeth/where_clause_read_out_of_an_attribute (0.53s)
    --- PASS: TestT1aGenericMutationTeeth/superclass_constraint_left_read_as_a_conformance (0.52s)
    --- PASS: TestT1aGenericMutationTeeth/metatype_spelling_recorded_as_a_dependent_member (0.52s)
PASS
ok  	github.com/tmc/swiftgo/swiftgen	9.496s
```

## Release commands

Both were run on the tree this record ships with.

```
$ gofmt -l .
$
```

Empty output, not merely a zero exit. [PROVED]

```
$ go test -count=1 ./...
?   	github.com/tmc/swiftgo/cmd/swiftcensus	[no test files]
ok  	github.com/tmc/swiftgo/cmd/swiftgo	0.421s
?   	github.com/tmc/swiftgo/example/swiftuicounter	[no test files]
ok  	github.com/tmc/swiftgo/internal/census	2.891s
ok  	github.com/tmc/swiftgo/internal/cgofreeprobe	4.823s
ok  	github.com/tmc/swiftgo/internal/dl	0.948s
ok  	github.com/tmc/swiftgo/internal/objcblock	4.678s
ok  	github.com/tmc/swiftgo/internal/swiftuiprobe	0.535s
ok  	github.com/tmc/swiftgo/internal/swiftuiprobe/v2gen	1.353s
ok  	github.com/tmc/swiftgo/swiftarray	101.461s
ok  	github.com/tmc/swiftgo/swiftcall	23.994s
ok  	github.com/tmc/swiftgo/swiftclosure	11.548s
ok  	github.com/tmc/swiftgo/swiftgen	20.605s
ok  	github.com/tmc/swiftgo/swifthashed	8.274s
ok  	github.com/tmc/swiftgo/swiftinterface	3.601s
ok  	github.com/tmc/swiftgo/swiftmangle	29.974s
ok  	github.com/tmc/swiftgo/swiftruntime	18.753s
ok  	github.com/tmc/swiftgo/swiftstring	9.614s
ok  	github.com/tmc/swiftgo/swiftui	5.443s
```

```
$ go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/
ok  	github.com/tmc/swiftgo/swiftgen	714.291s
```

[PROVED] Every timing above is host-dependent. The tagged suite was observed at
714.291s and 723.454s across two runs on this one idle Darwin 25.6.0 arm64 host
with swiftc installed — call it eleven to thirteen minutes *here*, not a bound
and not a property of the tree; on a loaded host, or one without swiftc, both
the figure and the skip count move. `ok` prints on a skipped test too, so the
per-test `--- PASS` lines quoted above are what says the T1a gates ran, not the
package line.

## Files

- `swiftinterface/generic.go` — new; the requirement, parameter, substitution
  and dependent-member reader.
- `swiftinterface/swiftinterface.go` — new `Decl` fields, the retention block in
  `Parse`, `scopeTracker.genericContext`, the requirement branch in `Classify`.
- `swiftinterface/generic_test.go` — new; the parse table, the per-kind refusal
  gate, the attribute-where gate.
- `swiftgen/genericrefusal_ledger_test.go` — new; the ledger-string gate.
- `swiftgen/generic_teeth_darwin_test.go` — new, tagged `darwin && swiftgenmutation`;
  five teeth.
- `swiftgen/mutationmanifest_test.go` — five entries appended.

## Found and not fixed here

A free operator whose name carries no angle bracket is admitted:
`public func == (a: Swift.Int, b: Swift.Int) -> Swift.Bool` reaches
`VerdictDirect`, and no mangler names a symbol for it. [PROVED by the probe
above] This predates T1a, is not about generic signatures, and is left alone
rather than fixed by a pass that did not measure it. It belongs with whichever
slice makes a func name's mangleability a checked precondition.

## What T1a does not close

T1b and T1c remain. Nothing here forms a substitution map, instantiates
metadata, or acquires a witness table, and no declaration that was refused
before T1a is bound after it. The detector's precision is still the coarse one,
which is the first thing T1b must move, and moving it needs the equivalence
argument spelled out under "What T1a deliberately did not change" rather than a
rewrite.
