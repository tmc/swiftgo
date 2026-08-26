Verdict: G1 is an external contract blocker as currently specified. I found no
evidence-backed rule that selects only the two proposed `swiftgenx` Double
declarations while retaining the existing scalar-Double refusals.

[PROVED] The collision is semantic, not merely numerical. The existing fixture
contains two plain public functions with exactly the proposed product shape:

```
returnDouble(Double, Double) -> Double
abiReturnDouble(Double, Double) -> Double
```

They are at `internal/fixture/fixture.swift:134-136,286-288`. A fresh resilient
Swift interface emitted both with no distinguishing attribute:

```
public func returnDouble(_ a: Swift::Double, _ b: Swift::Double) -> Swift::Double
public func abiReturnDouble(_ a: Swift::Double, _ b: Swift::Double) -> Swift::Double
```

[READ] `swiftgenx` is documented only as “declarations swiftgen's tests own,”
not as a call-eligibility annotation (`internal/fixture/fixture.swift:445-453`).
[READ] The end-to-end fixture deliberately compiles and classifies the whole
source with “nothing about the declarations ... written down here”
(`swiftgen/swiftgen_darwin_test.go:50-65`). [READ] The generator iterates every
declaration and has no allow/include/filter field (`swiftgen/swiftgen.go:20-49,
101-136`); its eligibility predicates are declaration kind/verdict, top-level
scope, Go-spellable name, supported parameter/result lowering, mangling, and
symbol resolution (`swiftgen/swiftgen.go:159-230`). No predicate recognizes
the `swiftgenx` prefix.

[PROVED] A fresh `swiftgo inspect` over the emitted interface classified both
existing product functions identically:

```
returnDouble     unsupported-type  float or vector argument needs v0-v7 lowering
abiReturnDouble  unsupported-type  float or vector argument needs v0-v7 lowering
```

[READ] That is the single global float branch: any mention of `Double` reaches
the same refusal (`swiftinterface/swiftinterface.go:1018-1035,1048-1077`). There
is no source-owner bit in that decision. [READ] `swiftgen.go` likewise has no
Double Go lowering yet, and makes no name exception (`swiftgen/swiftgen.go:
185-214`).

[PROVED] The local artifact/history search found no hidden contract:

- `git stash list` was empty.
- `git log --all -S swiftgenxDoubleProduct -- .` returned no commit.
- Every local branch/ref was searched for `swiftgenxDouble`, scalar Double, and
  eligibility; no prior rule appeared.
- Unreachable/WIP commits and unreachable blobs were searched. No blob matched
  `swiftgenxDouble`, scalar Double, or eligibility.
- No `.rej`, `.orig`, `*WIP*`, `.patch`, or `.diff` artifact exists under the
  checkout.

[INFERRED] A `swiftgenx` name-prefix exception would satisfy the frozen count
but would not be a generator eligibility rule: it encodes fixture ownership in
product classification and gives a real user no type-based reason why one
identical ABI shape is callable and another is refused.

The contract owner must choose one of these before implementation:

1. Shape-based eligibility (recommended): support every otherwise-eligible
   top-level scalar `Double` declaration. In the current fixture that admits
   `returnDouble` and `abiReturnDouble` as well as the two proposed declarations,
   so G1 becomes 14/225, with four named Double bindings. Float, SIMD, tuples,
   and stack-argument cases remain refused for their existing reasons.
2. Explicit selection: add a real public include/manifest/annotation contract.
   Then the two old functions must be refused as “not selected,” not as an ABI
   limitation. This is a new product/API decision and needs its own gate.
3. Corpus separation: move lower-level ABI probes to a different emitted module
   and freeze this fixture around generator-owned declarations. This changes the
   census provenance and must be specified as such.

[INFERRED] Until one is chosen, do not implement G1 and do not preserve 12/225
by a name special case. The minimum stop condition is an approved sentence that
defines eligibility independently of the expected fixture count, followed by a
recomputed named bound set. The count must follow the rule, not define it.
