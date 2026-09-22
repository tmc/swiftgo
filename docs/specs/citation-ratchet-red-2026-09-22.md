# The citation ratchet is red, and this record does not repair it

2026-09-22, session FCF3C337. Measured at HEAD `c1a53065`. This is a record of
a failing gate, deliberately written instead of a fix: the budgets are not
raised and the offending citations are not guessed at.

## The four breached budgets

`go test ./cmd/speclint/ -count=1` at HEAD:

    missing-file           = 12, budget 11
    ambiguous              = 84, budget 82
    unresolved citations   = 331, budget 328
    problems               = 328, budget 325

and in the raw population, which the default run does not see:

    raw unresolved         = 517, budget 514
    raw problems           = 518, budget 515

The corpus line is `2554 citations, 2223 resolved, 331 unresolved, 328
problems`. Four tests are red: `TestSpecCorpusDoesNotDriftFurther`,
`TestRawSpecCorpusDoesNotDriftFurther`, `TestUnrepairableCitationsAreNamed`,
and the sibling check.

## The three citations, each named

The deltas are 1 missing-file and 2 ambiguous, which is exactly 3 new problems
and 3 new unresolved citations. All three are in records from 2026-09-21:

| record | line | class |
| --- | --- | --- |
| `docs/specs/receiverpath-typekinds-2026-09-21.md` | 99 | missing-file: a `swiftgen` test file that does not exist |
| `docs/specs/formatstyle-three-gates-2026-09-21.md` | 160 | ambiguous: a bare generator file name, three candidates |
| `docs/specs/selection-blind-receiver-bindings-2026-09-21.md` | 29 | ambiguous: the same bare name, same three candidates |

`TestUnrepairableCitationsAreNamed` names only the first, because identity
tracking covers `missing-file` and `line-range`; `ambiguous`, `bare-name` and
`external` are counted, not named. So two of the three are visible in this
record and in no test's output.

## They predate this session's commits

Verified rather than assumed. `6576564f` and `c1a53065` touched exactly one
file, `formatstyle-three-gates-2026-09-21.md`, and both were appends. Line 160
of that file at `e62ac6b1`, before either commit, is already the line that
carries the ambiguous citation. The other two records were last written by
`32fbaa1a` and `9966371e`. Running `speclint` with `-specs` pointed at a
pristine copy of the specs from `HEAD` gives `2554 citations, 2223 resolved,
331 unresolved, 328 problems` -- byte-identical to the working tree. The gate
was red before this session touched the corpus.

## Why nothing is repaired here

**Qualifying a path resolves ambiguity, not correctness.** The two ambiguous
citations name a generator file that exists three times in this tree, in
`internal/census`, `swiftgen` and `swiftui`. Picking one turns a visible
ambiguity into an invisible citation that may be false, and the surrounding
prose is about a reason delta, which does not by itself say which of the three
was read. Each repair needs the intended file and revision identified from
evidence -- the run that produced the claim, or the commit it measured -- and
that evidence is not in hand. The same holds for the missing-file: the right
repair is to pin the commit that held the test file, and which commit that was
has not been established.

**Budgets may only go down.** The ratchet's whole value is that it cannot be
satisfied by editing it. `cmd/speclint/corpus_ratchet_test.go:148` says so in
the failure message itself: "Fix them, do not raise the budget."

So the state is recorded and left red. A red gate that names its three
offenders is a smaller problem than a green gate whose budget was moved to
cover them.

## What `-strict` checks, and what it does not

This is separate from the ratchet and it is why the paragraph above says
"visible" rather than "verified".

`cmd/speclint/main.go:13-24` is accurate: the third layer checks that "a quoted
identifier next to the citation does not appear within -quote lines of the
cited line". Reading the implementation, the live verdict is slightly stronger
than that -- `cmd/speclint/main.go:1023` requires the identifier to be
*declared in the cited file*, and either to appear in the cited text or to have
its declaration site fall inside the cited range -- but it is still a check on
where a symbol is written. **It never reads the record's sentence.** A
citation can pass every layer while the prose beside it is false; CLAUDE.md
records exactly that happening, inside the document that lists the bug class.

The measured coverage, `-strict` on, at HEAD:

    119 of 2554 citations adjudicated (4.7%)
    546 spans skipped for want of a resolvable fragment
    quote 51, unparseable 1; 380 problems
    29 spans where the declaration verdict and the proximity verdict DIFFER

**The instrument overstates itself.** `cmd/speclint/main.go:1180` prints those
119 as "ADJUDICATED against the content they claim". They are not: they are
adjudicated against where a symbol is declared. The honest reading is that
4.7% of the corpus has had a lexical check applied to it and **0%** has had its
claims reviewed. That line is left unedited here for the same reason the
budgets are -- other records quote it, and changing a message is a separate,
reviewed change -- but no record should cite it as evidence that a claim was
checked.

Keep the three apart when reporting: path resolution, quote matching, and
semantic review. Only the first two have an instrument.

## The falsifier

If the three citations above are repaired with evidence and the four budgets
still fail by the same margins, then the deltas were not these three rows and
the attribution in this record is wrong.
