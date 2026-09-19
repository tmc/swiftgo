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

There is a known mechanism for this, not just a tendency. The same generator
names a parameter refusal or does not, depending on where the member was
written: `extensionInitializerRefusal` (`swiftgen/refuse.go:303`) loops
`paramShapeOf` over the parameters first and reports the one that fails, while
`receiverRefusalKind` never asks. Measured 2026-09-18: 12 of 14 URL rows
labelled "method of extension URL is ambiguous or unsupported" had a nameable
parameter refusal already available at the moment the default string was
chosen. Two labels, "ambiguous" and "mutating-self", cover 16 URL rows and
describe the cause of close to none of them.

### A lift needs a null control, and the control must fit the row

A forcing mechanism that does not drive a field the decider reads **for that
row's shape** prints a clean zero, and that zero is indistinguishable from the
zero a dead lever prints. Measured 2026-09-18 in a three-arm run, predictions
written first:

| arm | victim | force | accepted |
| --- | --- | --- | --- |
| 1 | a function | set `Verdict` directly | 96 -> 95, victim lost |
| 2 | `URL.path.getter`, a property | set `Verdict` directly | 96 -> 96, nothing lost |
| 3 | a function | append `generic_sig`, re-`Classify` | 96 -> 95, victim lost |

One cause, not two: the verdict gates are on the function path. `Verdict`
(`swiftgen/bind.go:34`) is the first thing `bindFunction` checks, but a
property of a non-class parent is admitted by `KindVar`
(`swiftgen/bind_receiver.go:263`) without consulting `Verdict` at all. A
property accessor never reaches the gate being lifted.

So the rule is not "force an input `Classify` consumes" -- arm 3 did exactly
that and would have been just as inert on the property. Choose the victim and
the field **together**, and prove that pair moves the number before trusting
the lift's zero. Poisoning `d.Params[0].Type` works because both paths consume
it; it will do nothing on a row that takes no parameters.

And a passing control is still not enough, measured the same day: a control
proves the clause is live on the **accepted** path; it says nothing about
whether the clause was already closed for the rows being lifted. A
shape-matched control moved 96 -> 95 and named its victim while the lift it
vouched for had removed only conjuncts that were already true, and so decided
nothing.

The cheap general form, and the one to run every time: **a lift with zero
acceptance delta and zero reason delta has not been shown to have been
applied.** Diff the reason histogram as well as the identity set. One lift that
day moved 0 identities and 14 reasons -- applied, and the lever is dead. The
other moved 0 and 0 -- which is not a result.

An earlier version of this section blamed `Classify` for overwriting a pre-set
`Verdict` and claimed `Attributes` was not an input to the generic verdict.
Both were wrong. `generic_sig` (`swiftinterface/swiftinterface.go:3013`) is
tested inside a loop over `d.Attributes`, so `Attributes` is precisely the
input; line 3031 is the fall-through underneath that test, not a separate
signature check. Every pointer in that paragraph resolved and the gate stayed
green while the prose was false -- this project's own listed bug class,
happening inside the document that lists it. Prose is not gated here. Carry
the run that measured a claim, so the next reader re-runs instead of trusting.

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

## The URL differential only ever builds file URLs

Measured 2026-09-18 across the tracked `example/localefacts/internal/foundation`
package: 644 occurrences of `URL(fileURLWithPath:`, 2 of
`URL(resolvingBookmarkData:`, and **zero** of any string constructor.
`NewURLWithString` is emitted into
`example/localefacts/internal/foundation/foundation.gen.go` and called by no test in
the repo.

The input corpus is `receiverSampleText` (`swiftgen/sample.go:116`), four POSIX
paths -- chosen deliberately, and the doc comment says why: the receiver it was
added for is `Foundation.URL`, and a URL built from a path is what path
composition compares. That was right for path composition and is wrong for
everything else URL does. On four POSIX paths, `baseURL`, `host`, `port`,
`query`, `fragment`, `user` and `password` are nil on every input and `scheme`
is the constant `"file"`, so 46 of 92 distinct `URL.*` case names compare
against a value no binding change can move. The 18 `baseURL.*` names take the
nil branch before the named leaf getter is ever called.

The cause is one index. `primaryConstructor`
(`swiftgen/swiftgen.go:700`) returns `initializers()[0].GoName`, and every
differential emitter builds its receiver with it -- `swiftgen/emit_verify.go:145` and
`:655`, `swiftgen/valuechain.go:1499` (the 552 URL cases), `swiftgen/equality.go:69`,
`swiftgen/sample.go:836`, `swiftgen/urlqueryarray.go:121`. What makes one initializer first is
`sort` (`swiftgen/bind_receiver.go:738`), alphabetical on the Go name. URL's
seven constructors sort with `NewURLWithFileURLWithPath` at [0] and
`NewURLWithString` at [4]: not a policy about failable inits, not a policy at
all. F sorts before S. `URLComponents` confirms it independently -- its [0] is
the empty init, which is the `URLComponents()` in every one of its cases. A
control that reverses the slice and re-emits changes the emitted line and
nothing else.

Picking a different primary only moves the blindness. `InitParams`,
`InitLabels`, `InitIdentity`, `Initializer`, `InitThrows` and
`InitCallerDestroys` all come from the primary (`swiftgen/bind_receiver.go:780`), and
the helper's parameter list is generated from `receiver.InitParams`, so the
reversed arm emitted a one-argument call to a two-argument constructor. Giving
the differential a second constructor means carrying each initializer's
parameters through the emitters. That is the shape of the work, and it is not
one line.

Changing the sample table does not fix this either, and that was measured
rather than assumed: `URL(fileURLWithPath:)` handed a URL-shaped string still answers
`scheme` `Optional("file")` with host, port, query, fragment and user nil, and
it starts depending on the process working directory, so it trades a blind
corpus for a non-deterministic one. The constructor is the limit, not the
strings fed to it. `init?(string:)` is not reachable from the differential
today at all.

The honest denominator, from a run rather than a grep: 42 of 92 `URL.*` case
names move and 50 are constant, and at member level **20 of 55 bound URL
members are compared against an oracle that can disagree**; 35 appear in no
case at all. A reader given 1198 concludes four figures of coverage and learns
nothing about those 35. A coverage figure counted off case names is the
container again. Before quoting one, ask how many of those cases could fail.

The same question applies to a probe's own numbers. "114 readings, 0
disagreements" turned out to rest on 17 accessors with power, not 19: two were
constant across every input and three were carried by a single one. Count the
arms that could have failed, not the readings.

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
