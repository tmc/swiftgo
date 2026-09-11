# T1b generic execution — 2026-08-16

Status: T1b complete, on branch `main-pi-session`, parent commit `407fade`.
Host: macOS 26.6.1 build 25G76, arm64; Apple Swift 6.3.3 (swiftlang-6.3.3.1.3);
frozen SDK `MacOSX26.5.sdk`.

T1a read a generic signature and named the requirement kind that stopped a
caller. It admitted nothing. T1b makes the first generic call actually execute:
it passes the hidden type-metadata arguments a generic Swift function requires,
in the order and the registers the Swift ABI specifies, and it binds one generic
declaration at two substitutions whose layouts differ.

It acquires no witness table. Every requirement kind T1a named is still refused,
with T1a's exact strings.

## What the tree did before

`Plan.Hidden` was declared, validated per entry, serialized, and completely
inert. Five references, all in one file, no producer, and the executor did not
read it:

```
$ git grep -n Hidden 407fade -- '*.go'
407fade:swiftcall/plan.go:139:	// Hidden is the metadata, witness and context arguments in ABI order.
407fade:swiftcall/plan.go:142:	Hidden []ArgSpec
407fade:swiftcall/plan.go:176:	for i, h := range p.Hidden {
407fade:swiftcall/plan.go:299:		Hidden         []ArgSpec  `json:"hidden"`
407fade:swiftcall/plan.go:307:		Hidden:         p.Hidden,
```

[PROVED: run on the parent commit]

Consequence: a plan that populated `Hidden` validated, serialized with a correct
`"hidden"` array, and then made its call with those registers left at zero. Not
a refusal — a silent wrong answer, which is the specification's section 3.2
already sitting in the tree. `Validate` also accepted a `Hidden` placement that
collided with an `Args` placement, which is the mechanical form of what
`docs/specs/generics.md` section 4 calls "getting the count wrong shifts every
argument".

`swiftmangle` could not spell a generic signature at all. It models a bound
generic *type*; there was no encoding for a type-parameter reference, no
signature suffix, and no `l` marker, so a generic binding died at the mangler
before it could reach a plan. [READ: `swiftmangle/symbol.go`, `function.go` at
`407fade`; the same is recorded at
`docs/specs/t1a-generic-signature-2026-08-16.md:165`]

## The ABI rule, measured here

Hidden generic arguments are **strictly trailing**. They follow every formal
argument and continue the same integer-register counter. All type-metadata
pointers come first, in generic-parameter order; witness tables would follow
them. An unspecialized generic parameter is passed **indirectly** whatever its
size, Int included.

[PROVED] The rule is executed, not merely read. `swiftcall`'s own gate calls the
fixture's two-parameter generic function four times through the shipped carrier
and pins every answer:

```
$ go test -count=1 -run TestExecuteHiddenMetadataOrder -v ./swiftcall/
=== RUN   TestExecuteHiddenMetadataOrder
=== RUN   TestExecuteHiddenMetadataOrder/<Swift.Int,_T1bxWide>
=== RUN   TestExecuteHiddenMetadataOrder/<Swift.Int,_T1bxWide>_metadata_exchanged
=== RUN   TestExecuteHiddenMetadataOrder/<T1bxWide,_Swift.Int>
=== RUN   TestExecuteHiddenMetadataOrder/<T1bxWide,_Swift.Int>_metadata_exchanged
--- PASS: TestExecuteHiddenMetadataOrder (0.38s)
    --- PASS: TestExecuteHiddenMetadataOrder/<Swift.Int,_T1bxWide> (0.00s)
    --- PASS: TestExecuteHiddenMetadataOrder/<Swift.Int,_T1bxWide>_metadata_exchanged (0.00s)
    --- PASS: TestExecuteHiddenMetadataOrder/<T1bxWide,_Swift.Int> (0.00s)
    --- PASS: TestExecuteHiddenMetadataOrder/<T1bxWide,_Swift.Int>_metadata_exchanged (0.00s)
PASS
ok  	github.com/tmc/swiftgo/swiftcall	5.477s
```

The four values that test pins, with `a = 7`, `b = T1bxWide(9, 11, 13)`, are

| substitution | metadata order | result |
| --- | --- | --- |
| `<Swift.Int, T1bxWide>` | `x2 = md(Int), x3 = md(Wide)` | `8024007009` |
| `<Swift.Int, T1bxWide>` | exchanged | `24008007009` |
| `<T1bxWide, Swift.Int>` | `x2 = md(Wide), x3 = md(Int)` | `24008009007` |
| `<T1bxWide, Swift.Int>` | exchanged | `8024009007` |

**Exchanging the two words does not fault.** It returns the other
substitution's plausible integer. That is section 3.2 verbatim, and it is why
the swap is this slice's gate of record and a non-crashing call is not evidence.

[READ, prior art, not the same convention]
`docs/specs/witness-convention-2026-08-07.md` measured "trailing" for the
`witness_method` convention — a protocol witness thunk's `Self` metadata and
`SelfWitnessTable`. That is strong prior art for the shape; it is not the
generic-function convention. T1b supplies the latter.

[INFERRED, not measured here] Arities past three type parameters, a hidden word
that spills to the stack once x0–x7 are exhausted, and the interaction with x21
on a throwing generic call. All three are refused rather than guessed at: see
Disclosed limits.

## What T1b adds

| Change | Where |
| --- | --- |
| generic-signature mangling: `x`, `q_`, `q0_`, and the `l` / `r0_l` suffix | `swiftmangle/function.go`, `swiftmangle/symbol.go` |
| `Hidden` refusals: shape, register collision, combined arity | `swiftcall/plan.go` |
| `Execute` writes the hidden words, and refuses a mismatched count | `swiftcall/plan_execute_darwin_arm64.go` |
| substitution-driven generic binding, default-empty | `swiftgen/generic.go` (new) |
| `Hidden` block in the emitted plan literal | `swiftgen/swiftgen.go` `emitPlan` |
| metadata acquisition and indirect arguments in the emitted call | `swiftgen/emit_shape.go` |
| the fixture declarations the slice executes | `internal/fixture/fixture.swift` |
| `-substitutions` so the ledger is reproducible from the CLI | `cmd/swiftgo/main.go` |

**No assembly changed.** A metadata pointer is an ordinary integer argument
word, and `swiftcall_darwin_arm64.s` already loads x0–x7 on every call. T1b adds
no callback and no new Go-assembly entry point, so the x27 trampoline hazard
(`docs/specs/c2a-escaping-closure-2026-08-15.md:173`) does not apply: that
hazard belongs to inbound trampolines that materialise a Go global through R27,
and the outbound carrier names none.

### The mangling

The encoding is gated byte-for-byte against the compiler's export table, in the
gate that already covers every other function shape:

```
$ go test -count=1 -run 'TestMangleFuncAgainstCompiler/(oneParam|twoParams|threeParams|genericResult|genericMixedFormal|genericLabelled)' -v ./swiftmangle/
=== RUN   TestMangleFuncAgainstCompiler
=== RUN   TestMangleFuncAgainstCompiler/oneParam
=== RUN   TestMangleFuncAgainstCompiler/twoParams
=== RUN   TestMangleFuncAgainstCompiler/threeParams
=== RUN   TestMangleFuncAgainstCompiler/genericResult
=== RUN   TestMangleFuncAgainstCompiler/genericMixedFormal
=== RUN   TestMangleFuncAgainstCompiler/genericLabelled
--- PASS: TestMangleFuncAgainstCompiler (0.15s)
    --- PASS: TestMangleFuncAgainstCompiler/oneParam (0.00s)
    --- PASS: TestMangleFuncAgainstCompiler/twoParams (0.00s)
    --- PASS: TestMangleFuncAgainstCompiler/threeParams (0.00s)
    --- PASS: TestMangleFuncAgainstCompiler/genericResult (0.00s)
    --- PASS: TestMangleFuncAgainstCompiler/genericMixedFormal (0.00s)
    --- PASS: TestMangleFuncAgainstCompiler/genericLabelled (0.00s)
PASS
```

[PROVED] The rule the goldens pin: a type parameter at depth zero is `x` at
index 0 and `q` followed by Swift's INDEX of `i-1` otherwise; the signature that
follows the argument tuple is `l` for one parameter and `r` + INDEX(n-1) + `l`
for more. A type parameter takes **no entity index** — `identity<T>(_: T) -> T`
is `$s2mp8identityyxxlF`, `x` written twice rather than back-referenced.

### Where the substitution comes from

A `.swiftinterface` has no call site, so nothing in it says which types a
generic declaration should be instantiated at. The substitution is therefore an
input:

```go
type Substitution struct {
	Name  string   `json:"name"`
	Types []string `json:"types"`
}
```

`Generator.Substitutions` is empty by default and an empty one admits **no
generic declaration at all**. Each entry becomes one Go method whose name spells
the types it was bound at, so the admitted set is readable from the generated
package and from the ledger rather than inferred from the generator's code. A
substitution naming no declaration is an error from `Generate`, not a
substitution silently dropped.

The fixture's opt-in is two lines, in `swiftgen/swiftgen_darwin_test.go`:

```go
var fixtureSubstitutions = []Substitution{
	{Name: "t1bxLayoutCode", Types: []string{"Swift.Int", "swiftfixture.T1bxWide"}},
	{Name: "t1bxLayoutCode", Types: []string{"swiftfixture.T1bxWide", "Swift.Int"}},
}
```

### The two substitutions, and why their layouts differ observably

Appended at the **end** of `internal/fixture/fixture.swift`, so no existing
declaration index moves:

```swift
public struct T1bxWide {
    public var a: Int
    public var b: Int
    public var c: Int
    public init(a: Int, b: Int, c: Int) { self.a = a; self.b = b; self.c = c }
}

@inline(never)
public func t1bxLayoutCode<A, B>(_ a: A, _ b: B) -> Int {
    var code = MemoryLayout<A>.size * 1000 + MemoryLayout<B>.size
    withUnsafeBytes(of: a) { code = code * 1000 + Int($0[0]) }
    withUnsafeBytes(of: b) { code = code * 1000 + Int($0[0]) }
    return code
}
```

`Swift.Int` is 8 bytes and one word; `swiftfixture.T1bxWide` is 24 bytes and
three. Three to one, and the difference is not incidental to the answer:
`MemoryLayout<A>.size` is read out of the value witness table hanging off the
metadata pointer, so exchanging the two metadata words makes the callee read the
other type's table. Two substitutions of the same layout would return the same
number swapped or not, which is precisely the worthless gate this slice must not
ship.

`T1bxWide` is resilient (not `@frozen`), deliberately. A `@frozen` struct of
`BitwiseCopyable` members makes swiftc print two extra conformance extensions
into the interface, which would have added declarations and moved indices.
Resilient also means its metadata comes from an accessor call rather than a
link-time constant, which is the acquisition path the generated code uses.

The body also folds in the first byte of each value, so the answer depends on
the two indirect **value** pointers as well as on the two **metadata** words.

## The admission set, exactly

A generic declaration is bound only when all of this holds. Everything else is
refused by its own name; the table under Gates points at the test that produces
each string.

- a top-level function — a member's mangled signature also carries its
  enclosing type's parameters, which nothing here encodes;
- verdict `generic`, i.e. an unconstrained signature — every requirement kind
  keeps T1a's `generic-runtime` answer;
- its generic parameter list was enumerated, and it names no dependent member;
- every formal parameter is spelled as one of its own type parameters, and every
  type parameter is some parameter's type;
- exactly one result, concrete, and returned in registers;
- a substitution naming one concrete type per type parameter;
- each substituted type is module-qualified, not nested, of `Swift` or of the
  module being generated, and is either a whole-word integer (`Swift.Int`,
  `Swift.Int64`) or a resilient struct whose receiver wrapper is bound;
- the formal arguments and the metadata words together fit the eight integer
  argument registers;
- the mangled entry point and every metadata accessor resolve in the image —
  the symbol probe is still the gate of record.

## Ledger

Read from `swiftgen/testdata/swiftfixture.ledger.json` on the shipped tree:

```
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
module swiftfixture total 350 declarations 350
accepted 162 refused 188
reason buckets 54 sum 188
generic buckets {'generic receiver parent': 3, 'generic: generic signature': 3}
```

Against `407fade` (total 344, accepted 157, refused 187):

```
accepted REMOVED: []
accepted ADDED: ['swiftfixture..t1bxLayoutCode:=A#false:=B#false->Swift.Int',
                 'swiftfixture.T1bxWide.a.getter',
                 'swiftfixture.T1bxWide.b.getter',
                 'swiftfixture.T1bxWide.c.getter',
                 'swiftfixture.T1bxWide.init(a: Swift.Int, b: Swift.Int, c: Swift.Int)']
refused REMOVED: []
refused ADDED: ['swiftfixture..T1bxWide']
indices 0..343 that changed: []
histogram buckets old 54 new 54
  bucket 'not a function; only functions are bound' 34 -> 35
```

[PROVED: `git show 407fade:swiftgen/testdata/swiftfixture.ledger.json` compared
to the shipped file] **Zero removals** on both sides, and every index below 344
keeps its identity, its verdict and its reason. The three
`generic: generic signature` refusals T1a recorded are still three: T1b's
declaration is new, not converted from one of them.

The ledger is regenerated from the CLI, not edited:

```
$ D=~/tmp/t1b-impl/ledger
$ swiftc -language-mode 5 -emit-library -enable-library-evolution \
    -module-name swiftfixture \
    -emit-module -emit-module-path $D/swiftfixture.swiftmodule \
    -emit-module-interface -emit-module-interface-path $D/swiftfixture.swiftinterface \
    -o $D/libswiftfixture.dylib internal/fixture/fixture.swift
$ cat $D/substitutions.json
[
  {"name": "t1bxLayoutCode", "types": ["Swift.Int", "swiftfixture.T1bxWide"]},
  {"name": "t1bxLayoutCode", "types": ["swiftfixture.T1bxWide", "Swift.Int"]}
]
$ go run ./cmd/swiftgo gen -macos 26.0 -substitutions $D/substitutions.json \
    -swiftflags "-I,$D,-L,$D,-lswiftfixture" -swiftenv "DYLD_LIBRARY_PATH=$D" \
    $D/swiftfixture.swiftinterface swiftfixture $D/libswiftfixture.dylib -o $D/out
162 accepted, 188 refused
$ go run ./cmd/swiftgo ledger write -conformance $D/out/conformance.json \
    -o swiftgen/testdata/swiftfixture.ledger.json
ledger swiftgen/testdata/swiftfixture.ledger.json: 350 declarations, 188 refused
```

Regenerating a second time and checking the result against the file that is
shipped reports no divergence:

```
$ go run ./cmd/swiftgo ledger check -conformance $D/out/conformance.json \
    -ledger swiftgen/testdata/swiftfixture.ledger.json
ledger check passed: 350 declarations, 162 accepted, 188 refused
```

### The honest numerator

T1b binds **one** corpus declaration, `swiftfixture.t1bxLayoutCode<A, B>`, at
**two** substitutions, emitting two Go methods. Four more accepted declarations
are `T1bxWide`'s own members, which the existing receiver machinery picked up
because a resilient struct with one initializer and three properties is a
receiver; they are T1bxWide's initializer and three getters, not generic
bindings. Accepted 157 → 162; the generic numerator is 1.

**T1b moves zero SDK declarations.** Two reasons, and the second is the one that
matters. First, `Substitutions` is empty by default, so no generic declaration
in any SDK module is admitted unless a caller names it. Second, even if one did,
almost nothing in the SDK has the shape:

```
$ go run ~/tmp/t1b-impl/sweep/main.go /Library/Developer/CommandLineTools/SDKs/MacOSX26.5.sdk
interfaces 888 declarations 262098 generic 11472 generic-runtime 12452
T1b-shaped 20 byTypeParams map[1:20]
Swift._bridgeAnythingNonVerbatimToObjectiveC
Swift._bridgeAnythingNonVerbatimToObjectiveC
Swift._bridgeAnythingNonVerbatimToObjectiveC
Swift._bridgeAnythingNonVerbatimToObjectiveC
Swift._getDescription
Swift._getDescription
Swift._getDescription
Swift._getDescription
Swift._isUnique
Swift._isUnique
Swift._isUnique
Swift._isUnique
Swift._isUnique_native
Swift._isUnique_native
Swift._isUnique_native
Swift._isUnique_native
Swift._reinterpretCastToAnyObject
Swift._reinterpretCastToAnyObject
Swift._reinterpretCastToAnyObject
Swift._reinterpretCastToAnyObject
```

[PROVED, by a scratch program, not by a repository gate] The sweep is a
throwaway `main.go` importing the shipped `swiftinterface` package and
reproducing `swiftgen`'s own `genericSignature` predicate: a top-level func, its
type parameters enumerated, no dependent member, every formal parameter spelled
as one of them, every one used, and one concrete result. The twenty hits are
five distinct underscored stdlib internals, each appearing four times across the
SDK's `Swift.swiftmodule` copies. Every one has a single type parameter, so **no
SDK declaration has the two-parameter shape the swap gate requires**. The gate
exists because of the fixture, and the fixture is where it is exercised.

The claim that carries weight is the first one, and it is gated rather than
swept: `TestT1bAdmitsNothingWithoutASubstitution` requires an empty
`Substitutions` to bind nothing and to leave T1a's string in place. The sweep is
a second, weaker check that the admission could not have widened far even if
someone did supply substitutions carelessly. It is host- and SDK-dependent and
is not a release gate.

## Changed expectations

No checked-in expectation was deleted. Seven moved, each by name.

1. `swiftgen/swiftgen_darwin_test.go`, `TestGenerateFixture`'s bound list:
   **added** `T1bxLayoutCodeOfIntT1bxWide` and `T1bxLayoutCodeOfT1bxWideInt`.
   Nothing removed.
2. `swiftgen/swiftgen_darwin_test.go`, `wantAccepted`: the receiver-member
   string gained the trailing `;T1bxWide:property=a,property=b,property=c`.
   Nothing removed.
3. `swiftgen/swiftgen_darwin_test.go`, `wantIdentities`: **added** the four
   `swiftfixture.T1bxWide.*` identities after
   `swiftfixture.SwiftwitnessyNonConformer.init(base: Swift.Int)`, and
   `swiftfixture..t1bxLayoutCode:=A#false:=B#false->Swift.Int` at the end.
   Nothing removed, nothing reordered.
4. `swiftgen/testdata/swiftfixture.ledger.json`: total 344 → 350, accepted
   157 → 162, refused 187 → 188, and the bucket
   `not a function; only functions are bound` 34 → 35. Regenerated by
   `swiftgo ledger write`, not edited. Indices 0–343 are byte-stable.

One error string moved, and it is disclosed even though no checked-in
expectation quoted it:

5. `swiftcall.Plan.Validate`'s arity refusal was
   `plan %s: %d arguments exceeds the carrier's %d` and is now
   `plan %s: %d arguments and %d hidden arguments exceed the carrier's %d`,
   because the bound is on the two together. `grep -rn "exceeds the carrier"`
   over the tree at `407fade` finds only the one production site; nothing
   asserted it.

Two prose expectations in `docs/specs/generics.md` moved, both because they said
the runtime path was unbuilt and it is now partly built:

6. Section 6 gained **G4, hidden-argument order**, and the sentence "The runtime
   path has no gate until it is scheduled." was replaced by that gate's
   description, which states in the same place that a constrained signature
   still has none.
7. Section 7 question 3's status changed from
   *"Swift ABI Spec / Unimplemented. … Direct dynamic runtime instantiation
   remains unbuilt."* to a measured statement of the trailing order for the
   requirement-free case, which still says the witness-table half is unbuilt.

One mutation-manifest anchor did **not** move, and this is worth recording
because the obvious fix would have moved it. T1b's "substituted Int passed by
value" tooth was first written to rewrite
`args = append(args, swiftcall.Int(uintptr(a)))`, which is B1's
`"swapped Int arguments"` anchor; the manifest's one-case-per-anchor rule went
red. The tooth was rewritten to produce `swiftcall.Int(g0box[0])` instead, so
B1's recorded anchor is untouched.

`swiftcall.Plan.Execute` gained a variadic `hidden ...uintptr` parameter rather
than a fifth positional one, so every existing call site and every checked-in
test compiles unchanged.

## Gates

| Gate | Where | What it proves | Tag |
| --- | --- | --- | --- |
| `TestExecuteHiddenMetadataOrder` | `swiftcall/plan_hidden_darwin_arm64_test.go` | the generic call executes, and each of the four metadata orders returns its exact integer | untagged |
| `TestExecuteRefusesAMismatchedHiddenCount` | same | a hidden value count that does not match the plan is refused, in both directions | untagged |
| `TestPlanValidateRejectsHiddenPlacements` | `swiftcall/plan_test.go` | eight hidden placements the carrier cannot deliver, including the register collision the survey measured accepted | untagged |
| `TestPlanValidateAcceptsTrailingHidden` | same | the shape T1b builds validates | untagged |
| `TestMangleFuncAgainstCompiler` | `swiftmangle/function_darwin_test.go` | six generic signatures byte-for-byte against `nm` | untagged |
| `TestMangleGenericRefusals` | `swiftmangle/generic_test.go` | five signatures that must be an error rather than a plausible symbol | untagged |
| `TestGenericSignatureSuffix` | same | `l` / `r0_l` / `r1_l` and `x` / `q_` / `q0_` as rules, not only as strings | untagged |
| `TestT1bAdmitsNothingWithoutASubstitution` | `swiftgen/substitution_admission_test.go` | an empty `Substitutions` binds nothing and keeps T1a's string; with one, the plan places the metadata trailing in x2 and x3 | untagged |
| `TestT1bTwoSubstitutionsShareOneDeclaration` | same | two methods, one accepted declaration, one accessor per type | untagged |
| `TestT1bUnmatchedSubstitutionIsAnError` | same | a substitution that binds nothing stops generation | untagged |
| `TestT1bRefusals` | same | twenty-one refusals, each produced by the machinery that produces it | untagged |
| `TestT1bOperatorNameIsRefused` | same | a declaration whose name is not a Go identifier | untagged |
| `TestDifferential` (generated) | `swiftgen/testdata/gen*/swiftfixture_verify_test.go` | twelve rows, both substitutions, against the values Swift itself computes | untagged, via `TestGenerateFixture` |
| `TestB0LedgerGate` | `swiftgen/ledger_gate_test.go` | the regenerated conformance matches the frozen ledger exactly | untagged |
| **`TestT1bMetadataOrderSwapGate`** | `swiftgen/substitution_teeth_darwin_test.go` | **the gate of record**: exchanging the two metadata words makes the differential disagree by the exact wrong integer, for each substitution separately | `swiftgenmutation` |
| `TestT1bGenerationMutationTeeth` | same | hidden words placed before the formal arguments; a substituted value passed by value; one type's metadata passed twice | `swiftgenmutation` |
| `TestT1bHiddenValidationTeeth` | same | the two `Validate` refusals and the `Execute` count check each go red when removed | `swiftgenmutation` |
| `TestMutationManifestIsTheTaggedSuite` | `swiftgen/mutationmanifest_test.go` | the eight new tagged cases are recorded with their gate, null control and a unique anchor | untagged |

### The swap gate, proved

RULE 3, applied to the gate the plan named. Null control first, then the swap
itself, on a scratch tree: `generate(t)` writes a fresh generated package under
`swiftgen/testdata/genNNNN`, the mutation rewrites that file on disk, the file is
read back before any survivor is believed, and the child `go test` must fail.
Nothing under the repository's own source is written, and nothing is restored
with `git checkout --`. `[build failed]`, `[setup failed]`,
`build constraints exclude` and `typecheck` are all rejected as non-evidence, and
`=== RUN   TestDifferential` must appear in the failure. The validation teeth use
the same discipline over a file-by-file copy of the whole `swiftcall` package.

```
$ go test -count=1 -tags swiftgenmutation -timeout 60m -v ./swiftgen/
...
=== RUN   TestT1bMetadataOrderSwapGate
=== RUN   TestT1bMetadataOrderSwapGate/metadata_order_swapped_for_<Swift.Int,_T1bxWide>
=== RUN   TestT1bMetadataOrderSwapGate/metadata_order_swapped_for_<T1bxWide,_Swift.Int>
--- PASS: TestT1bMetadataOrderSwapGate (26.06s)
    --- PASS: TestT1bMetadataOrderSwapGate/metadata_order_swapped_for_<Swift.Int,_T1bxWide> (8.70s)
    --- PASS: TestT1bMetadataOrderSwapGate/metadata_order_swapped_for_<T1bxWide,_Swift.Int> (8.67s)
=== RUN   TestT1bGenerationMutationTeeth
=== RUN   TestT1bGenerationMutationTeeth/hidden_words_placed_before_the_formal_arguments
=== RUN   TestT1bGenerationMutationTeeth/substituted_Int_passed_by_value
=== RUN   TestT1bGenerationMutationTeeth/one_type's_metadata_passed_twice
--- PASS: TestT1bGenerationMutationTeeth (21.12s)
    --- PASS: TestT1bGenerationMutationTeeth/hidden_words_placed_before_the_formal_arguments (1.86s)
    --- PASS: TestT1bGenerationMutationTeeth/substituted_Int_passed_by_value (1.88s)
    --- PASS: TestT1bGenerationMutationTeeth/one_type's_metadata_passed_twice (8.74s)
=== RUN   TestT1bHiddenValidationTeeth
=== RUN   TestT1bHiddenValidationTeeth/hidden_and_explicit_arguments_may_claim_one_register
=== RUN   TestT1bHiddenValidationTeeth/a_hidden_word_may_be_placed_anywhere_an_argument_may
=== RUN   TestT1bHiddenValidationTeeth/Execute_accepts_a_hidden_value_count_the_plan_does_not_place
--- PASS: TestT1bHiddenValidationTeeth (26.79s)
    --- PASS: TestT1bHiddenValidationTeeth/hidden_and_explicit_arguments_may_claim_one_register (5.28s)
    --- PASS: TestT1bHiddenValidationTeeth/a_hidden_word_may_be_placed_anywhere_an_argument_may (5.43s)
    --- PASS: TestT1bHiddenValidationTeeth/Execute_accepts_a_hidden_value_count_the_plan_does_not_place (5.62s)
PASS
ok  	github.com/tmc/swiftgo/swiftgen	777.703s
```

The `...` elides everything the package runs before these three: the untagged
tests and the other slices' teeth, none of which this slice changed. The whole
run, without `-v`, is quoted under Release commands.

What each case requires, beyond "the differential failed":

- the exact disagreement. Case 1 must produce
  `t1bxLayoutCode<Swift.Int, swiftfixture.T1bxWide>/0: Go = 24008003024, Swift = 8024003024`;
  case 2 must produce
  `t1bxLayoutCode<swiftfixture.T1bxWide, Swift.Int>/0: Go = 8024003010, Swift = 24008003010`.
  This is not decoration. The swapped answer for one substitution is the *shape*
  of the correct answer for the other — 8024 against 24008 — so a gate asserting
  only "swapped differs from correct", or comparing the set of results, could be
  satisfied by a wrong implementation. The exact integer per substitution cannot.
- the other substitution stays green. Each case scans every `Go = ` line of the
  failure and fails if the other substitution appears in one, which is what says
  the mutation landed on the plan it names rather than on generic calls in
  general.

Both substitutions are mutated, in separate subtests. A gate red for one and
green for the other would be a gate over one metadata word, not over the order
of two.

#### The RED itself

The gate above asserts the failure text rather than printing it, so here it is,
reproduced by hand outside the repository. A generated package was copied to
`~/tmp/t1b-impl/redproof` with a `go.mod` that `replace`s the module back at the
working tree, and nothing under the repository was written.

Null control first — the copy passes untouched:

```
$ cd ~/tmp/t1b-impl/redproof && go test -count=1 -run TestDifferential ./...
ok  	redproof	1.708s
```

Then `planT1bxLayoutCodeOfIntT1bxWide`'s two `Hidden` placements exchanged,
x2 with x3, and nothing else:

```
$ go test -count=1 -run TestDifferential ./...
--- FAIL: TestDifferential (1.27s)
    swiftfixture_verify_test.go:546: t1bxLayoutCode<Swift.Int, swiftfixture.T1bxWide>/0: Go = 24008003024, Swift = 8024003024
    swiftfixture_verify_test.go:546: t1bxLayoutCode<Swift.Int, swiftfixture.T1bxWide>/1: Go = 24008162141, Swift = 8024162141
    swiftfixture_verify_test.go:546: t1bxLayoutCode<Swift.Int, swiftfixture.T1bxWide>/2: Go = 24008185206, Swift = 8024185206
    swiftfixture_verify_test.go:546: t1bxLayoutCode<Swift.Int, swiftfixture.T1bxWide>/3: Go = 24008020041, Swift = 8024020041
    swiftfixture_verify_test.go:546: t1bxLayoutCode<Swift.Int, swiftfixture.T1bxWide>/4: Go = 24008111132, Swift = 8024111132
    swiftfixture_verify_test.go:546: t1bxLayoutCode<Swift.Int, swiftfixture.T1bxWide>/5: Go = 24008202223, Swift = 8024202223
FAIL
FAIL	redproof	1.547s
FAIL
```

Then the same swap on the other plan, `planT1bxLayoutCodeOfT1bxWideInt`, from a
fresh copy:

```
$ go test -count=1 -run TestDifferential ./...
--- FAIL: TestDifferential (1.32s)
    swiftfixture_verify_test.go:546: t1bxLayoutCode<swiftfixture.T1bxWide, Swift.Int>/0: Go = 8024003010, Swift = 24008003010
    swiftfixture_verify_test.go:546: t1bxLayoutCode<swiftfixture.T1bxWide, Swift.Int>/1: Go = 8024162155, Swift = 24008162155
    swiftfixture_verify_test.go:546: t1bxLayoutCode<swiftfixture.T1bxWide, Swift.Int>/2: Go = 8024185192, Swift = 24008185192
    swiftfixture_verify_test.go:546: t1bxLayoutCode<swiftfixture.T1bxWide, Swift.Int>/3: Go = 8024020027, Swift = 24008020027
    swiftfixture_verify_test.go:546: t1bxLayoutCode<swiftfixture.T1bxWide, Swift.Int>/4: Go = 8024111118, Swift = 24008111118
    swiftfixture_verify_test.go:546: t1bxLayoutCode<swiftfixture.T1bxWide, Swift.Int>/5: Go = 8024202209, Swift = 24008202209
FAIL
FAIL	redproof	1.567s
FAIL
```

[PROVED] Every row of the swapped substitution disagrees, the leading layout
code flips 8024 against 24008 in both directions, and no row of the *other*
substitution appears in either failure — which is what says the swap landed on
the plan it names. Row 0 of each is the exact line the in-repo gate requires.

### The weaker swap, recorded separately

Placing the hidden words **before** the formal arguments — the error
`witness-convention-2026-08-07.md` was written to correct — is
`TestT1bGenerationMutationTeeth/hidden_words_placed_before_the_formal_arguments`.
It is red, and it is deliberately **not** the gate of record: a wrong placement
can fault, because this callee dereferences what it is handed as metadata, and
faulting is a property of this body rather than of the ABI. The order swap is
the one that lies, so the order swap is the gate.

## Disclosed limits

Every shape below is refused by name, and each string is produced by the test
that names it (`TestT1bRefusals` unless stated). A reason about the substituted
type rather than about the declaration is carried prefixed with
`substituted type "<T>": `; the prefix is elided in the table.

| Refused shape | The reason, as the ledger carries it |
| --- | --- |
| any requirement — conformance, same-type, layout, superclass | T1a's four strings, unchanged, e.g. `generic-runtime: conformance requirement A : Swift.Equatable; no witness table is acquired` |
| a parameter pack, `<each A>` | `generic parameter list was not read; a substitution cannot be matched to parameters that were not enumerated` |
| a dependent member, `A.Element` | `dependent member A.Element; no associated type is resolved, so no metadata for it can be passed` |
| a concrete formal parameter beside a substituted one | `parameter 0 has type "Swift.Int", which is not one of the declaration's type parameters; a call mixing concrete and substituted parameters is unmeasured` |
| a type parameter no parameter uses | `type parameter B is no parameter's type; its metadata would describe a value the call never receives` |
| a Void or tuple result | `returns Void or a tuple; a substituted call is compared against Swift by its single result` |
| a generic result | `result type A names a type parameter; a generic result is written into a buffer whose size comes from the value witness table, which nothing here reads` |
| a result returned indirectly | `result type mp.Wide is returned indirectly; an indirect result beside hidden arguments is unmeasured` |
| more values than the argument registers hold | `5 arguments and 5 metadata words need more than the 8 integer argument registers; spilling a hidden word is unmeasured` |
| a substitution of the wrong arity | `substitution names 1 types for 2 type parameters` |
| an unqualified substituted type | `a substituted type is written module-qualified, so that the metadata accessor names the type the caller meant` |
| a nested substituted type | `a nested type's metadata accessor is not mangled here` |
| a substituted type of a third module | `a type of another module has no nominal kind on any line of this interface` |
| a substituted type this module does not declare | `no top-level declaration of this module names it, so it has no nominal kind and no metadata accessor can be mangled` |
| a substituted class | `type "mp.Ref" has no measured Go lowering` |
| a substituted `Double`, `Float`, `Bool`, `String`, Array, Dictionary, Set, optional, enum, tuple, frozen struct | `no measured indirect form; a substituted value is passed as the address of storage holding it, and only a whole-word integer and a resilient struct have one` |
| a resilient struct whose initializer is not bound | `the storage a substituted value needs can only come from the type's own initializer, which is not bound` |
| an unresolvable metadata accessor | `metadata accessor $sSiMa does not resolve: …` |
| an unresolvable generic entry point | `symbol $s2mp6layoutySixlF does not resolve: …` |
| a name that is not a Go identifier | `name is not spellable as a Go identifier` (`TestT1bOperatorNameIsRefused`) |
| a generic member of a nominal type | refused in the mangler: `a generic member's signature also carries Box's type parameters, which are not encodable here` (`TestMangleGenericRefusals`) |
| a hidden word placed on the stack, in a float register, spanning two words, narrower than a register, or colliding with another placement | refused in `Plan.Validate` (`TestPlanValidateRejectsHiddenPlacements`) |

Not refused but not built either, and named here so nobody reads their absence
as coverage:

- **no witness table is acquired anywhere.** T1c.
- **no generic nominal metadata is instantiated.** `SwiftwitnessyBox<T>` and
  everything like it keeps `generic receiver parent`. T1c.
- **no conditional conformance, no dependent-member witness.** T1c.
- **no specialization is mangled.** `@_specialize(exported: true)` still has no
  encoding; `docs/specs/generics.md` section 7 question 2 is unchanged.
- **the substitution is not derived from anything.** It is a caller's input. A
  module pointed at without one binds no generic declaration, by construction.
- **arity beyond three type parameters is untested**, though the mangling rule
  is stated for any arity and the register budget refuses what will not fit.
  `TestMangleFuncAgainstCompiler` pins one, two and three against the compiler.
- **a throwing generic call is unmeasured**; `Throws` is still false everywhere
  and B4 owns it.

## Timings

Host-dependent, and stated as ranges with the condition, never as a property.
Measured on this host across the runs of this slice, an Apple-silicon laptop
with `swiftc` installed and the SDK warm, with other work sometimes running
beside them:

- `swiftarray`, the slowest untagged package, printed between 100 s and 137 s
  across four runs.
- `swiftgen` untagged printed between 15 s and 34 s across the same four.
- the tagged `swiftgen` run printed 778 s, 819 s and 893 s across observed
  runs, because each mutation case regenerates the fixture package and runs a
  child `go test`. These are observed samples on this host, not a bound; the
  893 s run had unrelated `swiftc` work running beside it.

The spread between the low and high figures is contention on this host, not a
property of the code. On a host without `swiftc` most of this suite skips and
none of these numbers means anything — and a skip is not evidence of anything
either.

## Release commands

Both were run on the tree being shipped, after the last edit to it.

```
$ go test -count=1 ./...
?   	github.com/tmc/swiftgo/cmd/swiftcensus	[no test files]
ok  	github.com/tmc/swiftgo/cmd/swiftgo	0.704s
?   	github.com/tmc/swiftgo/example/swiftuicounter	[no test files]
ok  	github.com/tmc/swiftgo/internal/census	0.962s
ok  	github.com/tmc/swiftgo/internal/cgofreeprobe	4.256s
ok  	github.com/tmc/swiftgo/internal/dl	1.260s
ok  	github.com/tmc/swiftgo/internal/objcblock	3.774s
ok  	github.com/tmc/swiftgo/internal/swiftuiprobe	0.333s
ok  	github.com/tmc/swiftgo/internal/swiftuiprobe/v2gen	0.991s
ok  	github.com/tmc/swiftgo/swiftarray	110.113s
ok  	github.com/tmc/swiftgo/swiftcall	28.083s
ok  	github.com/tmc/swiftgo/swiftclosure	12.093s
ok  	github.com/tmc/swiftgo/swiftgen	24.785s
ok  	github.com/tmc/swiftgo/swifthashed	9.543s
ok  	github.com/tmc/swiftgo/swiftinterface	2.693s
ok  	github.com/tmc/swiftgo/swiftmangle	34.088s
ok  	github.com/tmc/swiftgo/swiftruntime	22.295s
ok  	github.com/tmc/swiftgo/swiftstring	10.900s
ok  	github.com/tmc/swiftgo/swiftui	5.248s
```

```
$ go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/
ok  	github.com/tmc/swiftgo/swiftgen	819.173s
```

The tagged run is a strict superset: the build tag adds files, it removes none.

```
$ gofmt -l .
$
```

[PROVED: the output is empty. `gofmt -l` exits zero while naming files, so the
assertion is on the output and not on the exit status.]

`go vet ./...` reports 37 lines, all `possible misuse of unsafe.Pointer` in
`internal/objcblock`, `internal/swiftuiprobe` and `swiftclosure`. The same 37
are reported at `407fade`; none is in a file this slice touched.

## Files

New:

- `swiftgen/generic.go`
- `swiftgen/substitution_admission_test.go`
- `swiftgen/substitution_teeth_darwin_test.go` (tagged `swiftgenmutation`)
- `swiftcall/plan_hidden_darwin_arm64_test.go`
- `swiftmangle/generic_test.go`
- `docs/specs/t1b-generic-execution-2026-08-16.md`

Changed:

- `swiftmangle/function.go`, `swiftmangle/symbol.go`,
  `swiftmangle/function_darwin_test.go`
- `swiftcall/plan.go`, `swiftcall/plan_execute_darwin_arm64.go`,
  `swiftcall/plan_test.go`
- `swiftgen/swiftgen.go`, `swiftgen/emit_shape.go`,
  `swiftgen/swiftgen_darwin_test.go`, `swiftgen/mutationmanifest_test.go`,
  `swiftgen/testdata/swiftfixture.ledger.json`
- `cmd/swiftgo/main.go`
- `internal/fixture/fixture.swift`
- `docs/specs/generics.md`

## Found and not fixed here

Both are T1a's disclosed nits, and both were left pending deliberately rather
than papered over. T1b admits only requirement-free signatures, so it never
touches `constraintKind` or `requirementReason`, and opening that front inside
this slice would have moved checked-in requirement expectations for a reason
unrelated to execution.

1. **Inverse and marker constraints are named as conformance requirements**
   (task 61). `swiftinterface/generic.go:252` `constraintKind` returns
   `RequirementConformance` for anything that is not `AnyObject`, so
   `T : ~Copyable` and `T : Swift.Sendable` both tell the caller to find a
   witness table that does not exist. [READ, from the T1b survey, not
   re-measured here] 108 inverse plus 168 marker = 276 of the `generic-runtime`
   refusals. The denominator is re-measured here — the sweep above counts 12 452
   `generic-runtime` over the same SDK — but the 108/168 split is not.
   A `RequirementInverse` kind with its own string is the clean fix;
   it will move checked-in expectation *values* and must be disclosed by name
   when it lands.
2. **`receiverRefusal` is a fourth, ungated composition site**
   (task 62). `swiftgen/swiftgen.go` `receiverRefusal` returns the bare,
   unprefixed `generic receiver parent`; T1a recorded that mutating the wrong
   one of the four sites left a gate green. T1b adds no fifth site — the
   substitution path composes its refusals in `swiftgen/generic.go` and routes
   them through the same `Refusal` record — but the fourth is still ungated.

## What T1b does not close

T1c: generic nominal metadata instantiation, witness-table acquisition,
conditional conformance, and dependent-member witnesses. Until those land, the
12 452 SDK declarations with a requirement stay refused with T1a's four strings,
and the three `generic receiver parent` fixture declarations stay refused too.

The runtime path now executes exactly one shape. That is the whole claim.
