# The URL family's remaining 81 real-API rows, with a verdict per group

2026-09-21, session FCF3C337, at HEAD `5c7d7cb4`. This supersedes the partial
view in `url-family-remaining-2026-09-21.md`, which sized three groups off a
second-blocker table. This covers all of them and says, for each, whether it
has been measured and what the measurement said.

Baseline: `go run ./cmd/sdkcensus -only Foundation -family URL` reports 220
declarations, 96 accepted, 124 refused; real API 82 accepted of 163, excluding
57 boilerplate. So 81 real-API rows remain. The first-blocker histogram's
real-API column sums to exactly 81, so the table below is the whole population
and not a selection from it.

The histogram's own header is worth repeating: these are "first-blocker
refusals, real API of all (investigation size, not unlockable count)". A group's
size is how much is worth looking at, never how much would bind.

## Measured groups

| rows | group | verdict |
| --- | --- | --- |
| 12 | not a function; only functions are bound | **unreachable by construction.** All 12 are type declarations. Measured, `987179e3`. |
| 9 | failable-initializer | **worth 3, and all 3 ship.** Opted in per identity: 3 bind, 6 do not, each gaining only itself. The 3 are the shipped `failableinits` entries, which is the whole 96-vs-99 gap. Measured, `5c7d7cb4`. |
| 8 | `ext URL.FormatStyle`; extension target missing or ambiguous | **sized, blocked.** All 8 bind under a four-way arm (dot gate, option parameters, owned result, TypeKinds), scoring 96 -> 106 and 82 -> 91 real API. Three of the four arms are scaffolding. Measured, `b6cdf22e`, `41e46e23`. |
| 6 | conformance requirement `S : Swift.StringProtocol` | **measured dead, do not re-mine.** These are the "6 first named" of the 9-row modern path/append population in CLAUDE.md's "Levers already measured to be worth zero": 96 -> 96 under two separate lifts, gained `[]`, lost `[]`. |

That is 35 of the 81, and none of them is available work: 12 cannot be reached,
9 are worth 3 that already ship, 6 are a dead lever, and 8 are sized but gated
on a mechanism that does not exist yet.

## The gating mechanism, named once

The 8 FormatStyle rows are not blocked on admission. They are blocked on
CONSTRUCTION. Both option types are built only by fallible static getters --
`lib.URLFormatStyleComponentDisplayOptionAlways()` returns `(*T, error)` -- and
two independent parts of the generator have no representation for that:

- `valueChainStructParam` requires a constructible resilient struct and neither
  option type satisfies it (reported by session 670602E5).
- the sample grammar renders one Go expression per argument
  (`receiverSampleGo`), with no room for an error.

An unscoped admission lift panicked the sample path on `*LocaleComponents`,
which is the over-binding guard working. So the FormatStyle slice is a sample
and verification problem wearing a binding problem's clothes.

## Unmeasured groups, largest first

Named so the next session does not re-derive the list. No verdict is offered
for any of these; none has been lifted.

| rows | group |
| --- | --- |
| 8 | `ext URL.ParseStrategy`; extension target missing or ambiguous |
| 5 | parameter of type `URL.FormatStyle.Component` (4 at position 0, 1 at position 2) |
| 3 | initializer is ambiguous or unsupported (of 7 rows; 4 are not real API) |
| 3 | receiver method is ambiguous or unsupported (of 7) |
| 3 | `ext URL.Template.Value`; extension has conformance |
| 2 | generic: generic signature |
| 2 | mutating-self; self is inout and its storage is unmeasured |
| 2 | `ext URL.FormatStyle`; extension has conformance |
| 2 | `ext URL.ParseStrategy`; extension has conformance |
| 2 | `ext URL.Template.Value`; extension target missing or ambiguous |
| 1 | property accessor is unresolved or unsupported (of 6) |
| 1 | receiver parent is not a resilient struct (of 2) |

Plus a tail of eleven groups of exactly one row each: emit-into-client, frozen
receiver, two more missing witness tables (`F : Foundation.FormatStyle` and
`T : Foundation.ParseStrategy`), `FileManager.SearchPathDirectory`,
`Set<URLResourceKey>`, `URL.DirectoryHint`, an unmeasured String parameter, two
unsupported property types (one `URL.AsyncBytes`), and an inout `Swift.Bool`.

## What this says about "finishing the URL family"

Sixteen of the 81 are URL.FormatStyle rows once the Component-parameter and
extension-conformance rows are counted with the eight builders. That is the
largest cluster, and eight of the sixteen are measured to bind behind one
mechanism. Nothing else in the table exceeds eight rows, and the tail is long:
twenty-three groups of three rows or fewer account for 30 of the 81.

So the family does not end with one more lever. The honest shape is one
mechanism worth up to sixteen, one already-dead lever, twelve rows that are not
API at all, and a long tail that has to be worked row-shape by row-shape.

## The falsifier

If the histogram's real-API column stops summing to 81 at some later commit,
this table has gone stale and the groups must be re-derived rather than
patched. Re-run the census command at the top and check the sum before quoting
any row here.
