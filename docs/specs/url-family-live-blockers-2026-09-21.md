# The URL family's live first blockers, ranked

2026-09-21, session FCF3C337, measured at HEAD 00a15906 in a throwaway
worktree. This is the LIVE first-blocker histogram: what each refused row
actually reports today, not what a counterfactual says it would hit next.

The distinction is the point. `url-family-remaining-2026-09-21.md` sizes the
remaining surface off a *second*-blocker table, correctly labelled as such. That
table is a good answer to "what is behind this gate" and a bad input to "what
should be worked next", and it has been read as the latter twice, once by me.

## Ranked by real API, refused rows only

124 refused, 34 distinct reasons, 81 of them real API under the family's own
boilerplate exclusion. The head:

| real | total | reason |
| --- | --- | --- |
| 12 | 12 | not a function; only functions are bound |
| 9 | 9 | failable-initializer; admission is per identity |
| 8 | 8 | member of extension URL.FormatStyle; extension target is missing or ambiguous |
| 8 | 8 | member of extension URL.ParseStrategy; extension target is missing or ambiguous |
| 6 | 6 | conformance requirement S : Swift.StringProtocol; no witness table |
| 4 | 4 | parameter 0 has type URL.FormatStyle.Component; no measured Go lowering |
| 3 | 7 | receiver method is ambiguous or unsupported |
| 3 | 7 | initializer is ambiguous or unsupported |
| 3 | 3 | member of extension URL.Template.Value; extension has conformance |

## The largest group is not API, and that is a denominator question

All twelve "not a function" rows are type declarations:

    URL.ParseStrategy, URL.ParseStrategy.ComponentParseStrategy<Component>,
    URL.DirectoryHint, URL.Template, URL.Template.Value,
    URL.Template.VariableName, URL.FormatStyle, URL.FormatStyle.Component,
    URL.FormatStyle.ComponentDisplayOption, URL.FormatStyle.HostDisplayOption,
    URL.AsyncBytes, URL.AsyncBytes.AsyncIterator

Every one is a `struct` or `enum` declaration, eleven of them type-scoped and
one extension-scoped. No Go caller calls a type declaration, so no binding
change can ever move these rows out of the refused column. They are the same
shape as the six rows `a95030c3` already widened the axis by, which CLAUDE.md
records as "six rows no Go caller can call".

They are 12 of the 81 real-API refusals. Excluding them would read 82 of 151
rather than 82 of 163 -- 54.3% against the quoted 50.31% -- without a single
binding changing.

**This record does not make that change.** The exclusion set and which figure
the project quotes are decisions owned by the user, not by a measuring session.
What is recorded here is that the current denominator counts twelve rows that
are unreachable by construction, so the quoted rate understates by a known
amount and the largest apparent "blocker group" in the family is not work.

## A lever that is worth zero live rows

`url-family-remaining`'s table lists "7 rows, unmeasured: String parameter, all
on URL.ParseStrategy component setters". Measured live at HEAD:

- rows in the whole URL family whose refusal mentions a setter: **0**
- rows carrying "unmeasured: String parameter": **1**

So `urlSetter` (`swiftgen/bind_member.go:213`), the hardcoded three-nominal
allowlist that decides String setters, gates nothing in this family today.
Extending it is worth zero rows. I had chosen that as the next slice off the
second-blocker table and it did not survive its first measurement; recorded so
it is not chosen again.

## What ParseStrategy actually is

24 rows, and 16 of them are extension resolution, not parameters:

    8  extension target is missing or ambiguous
    6  nested extension
    2  extension has conformance

"nested extension" is a reason no earlier URL record names. ParseStrategy is
therefore not a parameter-lowering slice in the way FormatStyle is, and the two
should not be estimated together.

## Reading this alongside the four-arm result

`formatstyle-three-gates-2026-09-21.md` measured the dot gate worth zero
accepted identities, alone and jointly. The 19 rows above that report
"extension target is missing or ambiguous" across FormatStyle, ParseStrategy,
Template and Template.Value are therefore all held by at least one further gate
each. A lever sized at 19 from this histogram would be wrong for exactly the
reason this file exists.

## How to redo it

Run the default-policy `blockerGenerator` over Foundation, select with
`urlFamilyDecl`, and histogram `Refused[i].Reason` with a second count for rows
where `urlFamilyBoilerplateEntry(d) == ""`. Print the per-reason identities for
any group before sizing it: three of the groups above change meaning entirely
once their rows are named.
