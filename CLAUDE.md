# Orientation

Read this before measuring anything. Two sessions on 2026-09-18 independently
re-derived the URL denominator by hand and both got it wrong, because nothing
pointed them here.

## Where the work is

The plan exists and is ordered. `docs/specs/generic-interop-roadmap-2026-08-14.md`
section 6 is the milestone table (B0..R1, each with its passing gate and its
mutation tooth), section 7 is the dependency graph and the four cut lines, and
section 9 is the terminal-refusal list -- the shapes that are closed by policy,
not by effort. Read those three before proposing work. No cut is project
completion before Cut D.

Section 3, "What exists today", is dated 2026-08-14 and is the one part of that
file that has rotted: four amendments below it (2026-08-22, two on 2026-08-25,
2026-09-11) change scope and status, and one of them withdraws the word "full"
for SwiftUI root parity. Read the amendments before trusting section 3.

The method that has worked here is lift-and-diff, not read-and-reason. Two
levers were argued from source and measured dead on one day; see "Levers
already measured to be worth zero" below, and run a null control before
believing a third.

## The numbers are pinned; do not re-derive them

`swiftgen/testdata/url-family.json` is the URL-family baseline, gated by
`TestURLFamilyCensus` in `swiftgen/url_family_darwin_test.go`. It carries
`accepted_identities`, a per-identity list -- so a join against it is a real
join, not a count beside a count.

**`urlFamilyDecl` (`swiftgen/url_family_darwin_test.go:63`) is the authoritative
scoping rule.** It is what "the URL family" means here. Read it before writing
a filter of your own; if you need a different scope, say which rule you used.

The governing roadmap is `docs/specs/generic-interop-roadmap-2026-08-14.md`.
When another document disagrees with it, it wins. Dated specifications are
measurement records, not the living status.

### There are two URL numbers, and they answer different questions

`swiftgen/testdata/url-family.json` measures the generator under **default
policy**: 96 accepted, 82 of 169 real API. The shipped package measures higher
because `example/localefacts/internal/foundation/swiftgen.json` opts five
identities in through `failableinits`, three of them `Foundation.URL.init?`.
`blockerGenerator` sets no `FailableInits`, so the pinned baseline never sees
them. Both numbers are correct; they are not the same question.

Say which one you mean. `TestURLFamilyCensus` re-derives its baseline and
compares it to itself, so it stays green while the figure its doc comment calls
"the number to quote" drifts from what the shipped package actually binds.
Measured 2026-09-18: 96 vs 99 accepted, and the gap is exactly the opt-in set.

## Identities: the trap that has caught every session so far

Census identities prefix extension members `Foundation.ext:`, so
`Foundation.ext:URL.appending:queryItems=...`. Any filter keyed on
`Foundation.URL` silently drops them -- and most of the modern URL API was
added to Swift as extensions, so the rows it drops are the ones a Go user is
most likely to call. Measured on 2026-09-18: a `Foundation\.URL[A-Za-z]*`
filter dropped 254 URL-family rows, 233 of them real API.

A filter that returns zero rows is far more often the wrong prefix than an
empty population. Widen before concluding a population does not exist.

## Refusal reasons are first-reported, not causes

The census prints the first refusal a declaration hit, which is frequently not
the decision that actually blocks it. Measured on 2026-09-18: the
URL.FormatStyle/ParseStrategy group was sized at 17 rows off a reason string
that has **zero** rows; the real gate is in the parser
(`swiftinterface/swiftinterface.go:1680` refuses any extension nominal
containing a dot), three levels upstream. Lifting it moved accepted 767 -> 767,
gained and lost both empty.

Before sizing a lever off a reason string: lift the gate, re-run, and diff the
accepted identity set in **both** directions. Predicting the second blocker
from source has been wrong for 44% of a population that was then measured.

### A lift needs a null control, proven to move the number

A forcing mechanism that does not drive a field the decider actually reads
prints a clean zero, and a clean zero from an inert force is indistinguishable
from a clean zero from a dead lever. Two mechanisms were measured inert on
2026-09-18, both after printing a convincing `gained [] lost []`:

- Setting `d.Verdict` before generation. `bindFunction` does read it --
  `Verdict` (`swiftgen/bind.go:34`) is the first thing it checks -- but
  `Classify` (`cmd/swiftgo/main.go:117`) and `Classify`
  (`cmd/sdkcensus/main.go:298`) run over every declaration first and
  overwrite it. Force after `Classify`, or force an input `Classify` reads.
- Appending to `d.Attributes` to force a generic verdict. The generic verdict is set by
  `VerdictGeneric` (`swiftinterface/swiftinterface.go:3031`) off a signature
  check; `Classify` never reads `Attributes` for that decision.

The control that worked was poisoning `d.Params[0].Type`: accepted moved
96 -> 95 and named the victim. Run a control of that shape, see the number
move, and only then trust the lift's zero.

## Levers already measured to be worth zero

Both measured 2026-09-18, by lifting the gate and diffing accepted identities
in both directions. Neither is a prediction.

- **URL.FormatStyle / ParseStrategy**, sized at 17 rows off a reason string
  with zero rows: accepted 767 -> 767, gained `[]`, lost `[]`.
- **The generic signature in front of the modern URL path/append API**, a
  9-row population (not the 6 first named): accepted 96 -> 96 under both a
  requirements-cleared lift and a metadata-and-witness lift, gained `[]`,
  lost `[]`. 8 of the 9 fall through to "generic: generic signature" four
  lines later in `Classify`, so acquiring the witness frees nothing. The
  second blockers are elsewhere: mutating-self, variadic-through-Array,
  "method of extension URL is ambiguous", and `T.ParseInput` lowering.

Neither result says the modern path API is unreachable. Each says the thing
that was assumed to stand in front of it does not. Append to this list rather
than re-mining an entry.

## Greens that mean nothing

- `go test -run TestThatDoesNotExist` exits 0 and prints PASS. Grep the name
  in the file first.
- `(cached)` replays someone else's run. Use `-count=1`.
- `grep -c` exits 1 on zero matches, which can fail a script silently.
- An aggregate that proves nothing per entry is this project's most common bug:
  a gate has shipped green while checking that a name is present rather than
  that the sentence beside it is true. Check contents, not containers.

## Environment and git

- `export SWIFTUI_SIBLING_REPO=/Volumes/tmc/go/src/github.com/tmc/swiftui` and
  `TMPDIR=$HOME/tmp`. Without the first, census gates skip silently.
- The checkout is shared with other agents. Commit with
  `git commit -o <paths>`, never a bare `git commit`, or you sweep up their
  staged files.
- `docs/specs` is in `.git/info/exclude`. `git add` skips a new spec silently;
  use `git add -f` and verify with `git show --stat`.
- Editing a spec's line count breaks WITHDRAWN banners that pin line numbers.
  Corrections in `docs/specs` are line-preserving.
- Calibrate a new gate in a throwaway worktree: prove it red before trusting
  its green.
