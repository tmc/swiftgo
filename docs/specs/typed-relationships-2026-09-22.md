# A record declares what it follows up on, and the parent gains the link

2026-09-22, session FCF3C337. Measured at HEAD `c1a53065`. Every number here
was produced on the day it was written.

## The failure this answers

On 2026-09-21 a session spent about an hour re-deriving the fifth FormatStyle
mangler gate and committed `6576564f`, which asserted that
`docs/specs/formatstyle-three-gates-2026-09-21.md` "does not name an edit".
That was false. `docs/specs/formatstyle-mangler-typekinds-2026-09-21.md` had
named the edit the day before, measured it -- `URL.FormatStyle` refusals
10 -> 2, all eight builders accepted -- and landed it as `1ba5baa7`. `c1a53065`
withdrew the claim.

The proximate cause is structural, not a lapse of care. **Citations point
backward.** The newer record cites the older one; the older one accumulates
nothing. A reader who starts at the parent -- which is what happens, because
the parent is the record that poses the question -- has no edge to follow.

A count of incoming citations does not detect this. Measured 2026-09-22:
`formatstyle-three-gates-2026-09-21.md` is cited by **four** other records --
`formatstyle-mangler-typekinds-2026-09-21.md`,
`url-family-remaining-2026-09-21.md`, `url-family-live-blockers-2026-09-21.md`
and `formatstyle-result-lowering-2026-09-21.md`, this record excluded -- and
would pass any "is this record cited" census while still being the record that
sent a session down an hour of solved work. Four citations, zero navigation.

## The declaration

The newer record declares the edge, in its own body:

    <!-- relationship:begin (example) -->
    follows-up-on: <older record>
    question: <the specific question it answers>
    <!-- relationship:end (example) -->

The markers in a real declaration carry no `(example)`; they are exactly
`relationship:begin` and `relationship:end` inside an HTML comment. This record
had to spell them otherwise, because the gate read its own documentation as a
declaration and reported `follows-up-on <older record>, which does not exist`.
That is the correct verdict -- an example of the syntax is the syntax -- and it
is one more instance of a check firing on the document that describes it.

Three fields, no more: the relationship type, the target record, and the
question. A declaration with no question is rejected
(`cmd/specfollow/followups.go`) -- a relationship that does not say what it
answers is not navigation, it is a link.

**Why a declaration and not inference.** A linter cannot read prose and
discover which later record answers an earlier question. Anything that tried
would be guessing, and a wrong forward link is worse than none: it would send
the next reader to a record that does not answer what they came for. So the
tool only inverts what was declared. It detects missing navigation; it does
**not** claim to detect undeclared supersession, and nothing here should be
read as evidence that a record without a forward link has no follow-up.

**Why `follows-up-on` and not `supersedes`.** Answering one open question does
not retire a record. `formatstyle-three-gates-2026-09-21.md` remains correct
about the first four gates and about the two sites of the nominal-kind message;
marking it superseded because its closing question was answered would be a
stronger claim than the evidence supports, and would wrongly discourage reading
it. `supersedes` is a rejected key, with the error naming the right device: a
dated WITHDRAWN banner on the individual claim, which is what `c1a53065` did.

## The generated half

`cmd/specfollow` inverts every declaration and writes a block into the parent,
between `<!-- generated:followups:begin -->` and its `end` marker. Properties
the gate pins:

- **Line-preserving.** The block is appended, never inserted. Citations
  elsewhere pin line numbers in these files, so an inserted block would break
  every citation below it silently. Verified: line 275 of
  `formatstyle-three-gates-2026-09-21.md`, its last line before this change,
  is still its line 275.
- **Idempotent.** A second run reports `0 file(s) would change`.
- **Not census evidence.** `GeneratedSpan` reports the block's byte range so a
  census can subtract it before counting a record's evidence. A census that
  counted generated backlinks would find every parent cited -- by the tool that
  exists to cite them. That is the observer problem
  `cmd/speclint/payload_census_test.go` already names, arriving through a new
  door.

## The gate, and its calibration

`TestDeclaredFollowupsAreGenerated` (`cmd/specfollow/followups_test.go`) checks
that every declared target exists and carries the current generated block.

It was red before the declaration was written, which is the only reason its
green is worth anything: the first run reported `no declarations found at all`.
`TestCorpusCheckReportsPlantedFaults` then plants one fault at a time in a
scratch corpus -- missing block, stale block, orphan block, no declarations at
all, dangling target, question omitted, `supersedes` used -- and requires the
check to name each. A gate that has only ever run against a clean tree has not
been shown to be able to fail.

The vacuity guard is deliberately not an early return. A corpus with zero
declarations can still carry an orphaned generated block, which is exactly what
deleting a declaration leaves behind, so the scan continues past the guard.

## What this is not

It is navigation. It does not read either record's prose, and it says nothing
about whether the newer record's answer is correct or still current. That is
semantic review, and no linter in this repository performs it -- see
`docs/specs/citation-ratchet-red-2026-09-22.md` for what `-strict` actually
checks, which is less than its own summary line claims.

## The falsifier

If a session again re-derives work that a sibling record settled, and the
parent carried a generated forward link to that sibling at the time, then the
missing edge was not the mechanism and this record is wrong about the cause.
