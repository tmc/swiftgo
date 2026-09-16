# Which property refusal clauses anything reaches

`cmd/sdkcensus/property_refusal_reach_test.go` measures, for each refusal
clause the property path can return, whether a declaration reaches it. The
question is not academic: `0fba6cd4` fixed a rule table written from the three
clauses this host's SDK prints and reported as a table for all sixteen, and
the same blindness reads the other way round. A clause with a rule and no
reachable input is a rule matching text nothing emits.

Reachability is derived from a live walk, not from reading the branch above a
return. The pass rides `censusRun.Detail`, which is an `io.Writer`, so it
shares `TestPartitionCoversTheCensus`'s walk and costs 0.03s rather than a
second three-minute census.

## Populations

| population | size |
| --- | ---: |
| SDK declarations walked | 50780 over 147 frameworks |
| distinct reasons in `swiftgen/testdata/swiftfixture.ledger.json` | 96 |
| fixture reasons joinable to a measured clause | 0 |
| clauses measured | 20 |

Two populations are read because they fail differently. The SDK census is this
host's; the swiftfixture corpus is built to exercise shapes the SDK happens not
to contain. A clause absent from the first and present in the second would be
demonstrably reachable and merely unreached here. As measured below, the second
population turns out not to be joinable to these clauses at all, which is a
finding about the pass and not about the corpus.

## Buckets

Reached by the SDK on this host: 5 pinned fragments, 4 distinct sentences.
The setter sentence is counted twice because two pinned fragments name it --
the relayed `"a setter on a "` and the composed return that spells it in full.

| rows | fragment |
| ---: | --- |
| 62 | `"unsupported property type "` |
| 38 | `extensionUnmeasuredShape` |
| 35 | `extensionTwoModules` |
| 4 | `"a setter on a "` (and the composed site spelling the same sentence) |

Unreached here, reached by the swiftfixture corpus: 0 -- and that zero means
nothing, because the join is vacuous. Across the whole cross product, 0 of the
96 fixture reasons match any of the 20 clauses. The ledger keys its reasons by
a classifier prefix of its own -- `accessor-coroutine: `, `actor-isolated: `
and the like -- and spells the clauses differently, so no clause CAN match it:
the corpus refuses a `_read` accessor as `accessor-coroutine: coroutine
accessor _read; the yield-once convention is unmeasured` where the property
path says `coroutine or addressor accessor _read`.

An empty middle bucket has two explanations that look identical from the
counts: a corpus that exercises none of these clauses, and a corpus that cannot
be joined to them. The overlap count is what tells them apart, so the gate
prints it and says VACUOUS when it is zero. Read this as TWO buckets, with the
second population unjoinable rather than merely silent. A third bucket here
would read as measured and would not be.

Unobserved in either population: 15. Unobserved is not unreachable. Absence
from two populations is absence from two populations, and nothing is deleted on
the strength of it.

## What the pass did not find

Rule 89 of `cmd/sdkcensus/classify.go` matched `owned value property: the
parent declares N initializer(s) the receiver path refused, and only an
init-less struct's getters are read on an owned value`. `2e7bb1f8` deleted the
branch that emitted it. The first version of this pass did not surface that,
and could not have: it measured the sixteen clauses
`swiftgen.Generator.propertyBindingRefusal` returns, and rule 89's sentence was
composed by `swiftgen.Generator.ownedValueRefusal` itself. Neither that pass
nor `TestPropertyRefusalClausesAreClassified` was reading that function's
return sites.

Both now do. The coverage gate pins the six composed return sites of
`swiftgen.Generator.ownedValueRefusal` and
`swiftgen.Generator.ownedValuePropertyRefusal` by their return EXPRESSION,
because those sentences are assembled at run time from a count, a type
spelling or a Go name and have no literal to resolve. A site that disappears
is reported as `no longer appears in the owned-value refusal path; retire its
rule and this entry together`, which is what rule 89's deletion would have
printed. The reach pass measures those sites too, deriving the text to look
for from the longest literal run of each expression.

Rule 89 is retired in `cmd/sdkcensus/testdata/classifier-retirement89-v1.json`.
It is post-freeze and not one of the `v1` predicates the frozen manifest
addresses by index, so it is not listed in `retiredLineages` and no control
index shifts; its control in
`cmd/sdkcensus/testdata/classifier-census-hygiene-v1.json` keeps its frozen
bytes and is inverted in place, required to classify as nothing.

## A corroboration, not a claim of this lane's

The row movement `2e7bb1f8` predicted is visible here independently:
`extensionUnmeasuredShape` went from 17 rows to 38 and `unsupported property
type` from 60 to 62, which is the 21 local-extension rows and 2
`Spatial.Angle2D` rows that commit said it moved off the blanket string.
