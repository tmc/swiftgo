# CLAUDE.md narratives, moved 2026-09-26

The text below was CLAUDE.md at 477f515b, verbatim. It moved here so it is
not loaded on every agent turn; CLAUDE.md now links to its sections. Counts in
it are as of the dates they carry; the live numbers come from the commands in
CLAUDE.md, "Numbers".

## Orientation (former CLAUDE.md)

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

**`urlFamilyDecl` (`swiftgen/url_family_darwin_test.go:64`) is the authoritative
scoping rule.** It is what "the URL family" means here. Read it before writing
a filter of your own; if you need a different scope, say which rule you used.

The governing roadmap is `docs/specs/generic-interop-roadmap-2026-08-14.md`.
When another document disagrees with it, it wins. Dated specifications are
measurement records, not the living status.

### There are two URL numbers, and they answer different questions

`swiftgen/testdata/url-family.json` measures the generator under **default
policy**: 111 accepted, 93 of 163 real API as pinned on 2026-09-24 (96 and
82 when this was written on 2026-09-18). The shipped package measures higher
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
(`swiftinterface/swiftinterface.go:1715` refuses any extension nominal
containing a dot), three levels upstream. Lifting it moved accepted 767 -> 767,
gained and lost both empty.

Before sizing a lever off a reason string: lift the gate, re-run, and diff the
accepted identity set in **both** directions. Predicting the second blocker
from source has been wrong for 44% of a population that was then measured.

There was a known mechanism for this, not just a tendency. The same generator
named a parameter refusal or did not, depending on where the member was
written: `extensionInitializerRefusal` (`swiftgen/refuse.go:322`) loops
`paramShapeOf` over the parameters first and reports the one that fails, while
`receiverRefusalKind` never asked. Measured 2026-09-18: 12 of 14 URL rows
labelled "method of extension URL is ambiguous or unsupported" had a nameable
parameter refusal already available at the moment the default string was
chosen. Two labels, "ambiguous" and "mutating-self", covered 16 URL rows and
described the cause of close to none of them.

Fixed 2026-09-24, as a label change only. The receiver pass now records the
clause that turned each member down -- `decline`
(`swiftgen/bind_receiver.go:46`), `declineAll`
(`swiftgen/bind_receiver.go:60`), `initNotFiledReason`
(`swiftgen/bind_receiver.go:319`), `methodNotFiledReason`
(`swiftgen/bind_receiver.go:333`), `methodBindingWhy`
(`swiftgen/bind_receiver.go:933`) -- into the Generator field `declined`
(`swiftgen/swiftgen.go:262`), and every default in `extensionMemberRefusal`
(`swiftgen/refuse.go:254`), `extensionInitializerRefusal` and
`receiverRefusalKind` (`swiftgen/refuse.go:407`) reads that record first, as
does the mutating-self verdict arm. Accepted identities were byte-identical
before and after for Foundation, SwiftUI, CryptoKit and url-family.json; under
`blockerGenerator` no Foundation or SwiftUI row is left on an "ambiguous"
label. SDK-wide (`cmd/sdkcensus`, target 26.0): 3240 -> 3240 accepted, gained
and lost both empty, and 2032 of 2086 default-labelled rows now carry a
recorded cause; 50 mutating-self, 3 extension-method and 1 initializer row
keep a default because the pass recorded nothing for them. `TestDefaultRefusalNamesDeclinedCause`
(`swiftgen/default_refusal_label_darwin_test.go`) fails per identity if a row
with a recorded cause gets a default label again. A reason string is still the
first-reported refusal, not proof of the only one.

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
(`swiftgen/bind_receiver.go:305`) without consulting `Verdict` at all. A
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
Both were wrong. `generic_sig` (`swiftinterface/swiftinterface.go:3048`) is
tested inside a loop over `d.Attributes`, so `Attributes` is precisely the
input; line 3066 is the fall-through underneath that test, not a separate
signature check. Every pointer in that paragraph resolved and the gate stayed
green while the prose was false -- this project's own listed bug class,
happening inside the document that lists it. Prose is not gated here. Carry
the run that measured a claim, so the next reader re-runs instead of trusting.

## Levers already measured to be worth zero

The first two measured 2026-09-18, all by lifting the gate and diffing
accepted identities in both directions. None is a prediction.

- **URL.FormatStyle / ParseStrategy**, sized at 17 rows off a reason string
  with zero rows: accepted 767 -> 767, gained `[]`, lost `[]`.
- **The generic signature in front of the modern URL path/append API**, a
  9-row population (not the 6 first named): accepted 96 -> 96 under both a
  requirements-cleared lift and a metadata-and-witness lift, gained `[]`,
  lost `[]`. 8 of the 9 fall through to "generic: generic signature" four
  lines later in `Classify`, so acquiring the witness frees nothing. The
  second blockers are elsewhere: mutating-self, variadic-through-Array,
  "method of extension URL is ambiguous", and `T.ParseInput` lowering.
- **The "unmeasured: String parameter" refusal in front of
  `URL.ParseStrategy.init(scheme:user:password:host:port:path:query:fragment:)`**,
  measured 2026-09-23. `unmeasuredStdlibType` scans identifiers, so
  `ComponentParseStrategy<Swift.String>` reads as a String. Lifted for
  `ComponentParseStrategy<` spellings in the parameter loop of `Classify`, and
  Foundation regenerated from one scratch copy of HEAD, where the baseline was
  byte-identical to the committed output.
  `example/localefacts/internal/foundation/conformance.json` accepted
  805 -> 805, gained `[]`,
  lost `[]`. One reason moved, and it was this row: `unmeasured: String
  parameter` 13 -> 12, and `initializer is ambiguous or unsupported`
  120 -> 121. So the lift was applied, and the lever is dead. The new label
  is the constructor path's default (`receiverRefusalKind`, reached with
  verdict `direct`). It names none of the three things measured behind it,
  and all three are closed: `paramShapeOf` answers "has no measured Go
  lowering" for all eight `ComponentParseStrategy<T>` parameters,
  `receiverBound("URL.ParseStrategy")` is false because the type is an owned
  value and not a receiver, and `receiverParamShapesOf` refuses. Admitting
  the conformance does not change that answer. Since 2026-09-24 that
  default reads what the receiver pass recorded before it falls back, so
  the same lift would print a different label; it has not been re-run.

Neither result says the modern path API is unreachable. Each says the thing
that was assumed to stand in front of it does not. Append to this list rather
than re-mining an entry.

## The URL differential builds every constructor, and what it still misses

Landed 2026-09-19. Until then the differential built every URL receiver from
one constructor, and the reason was one index: `primaryConstructor`
(`swiftgen/swiftgen.go:728`) returned `initializers()[0].GoName`. What makes an
initializer first is `sort` (`swiftgen/bind_receiver.go:841`), alphabetical on
the Go name. URL's seven constructors sort with `NewURLWithFileURLWithPath` at
[0] and `NewURLWithString` at [4]: not a policy about failable inits, not a
policy at all. F sorts before S. On four POSIX paths `host`, `port`, `query`,
`fragment`, `user`, `password` and `baseURL` are nil on every input and
`scheme` is the constant `"file"`, so half the URL cases compared against a
value no binding change could move.

`differentialArms` (`swiftgen/swiftgen.go:769`) now answers one view of the
receiver per constructor, and both the property and the method emitters loop
over it. A view is not a second binding: `withInitializer`
(`swiftgen/swiftgen.go:742`) copies the fields that come from the primary --
`InitParams`, `InitLabels`, `InitIdentity`, `Initializer`, `InitThrows`,
`InitCallerDestroys` -- so the helper's parameter list, its failable shape and
its Swift expression all follow the constructor the arm names. Case names and helper names carry the arm
(`URL[WithString].host`), so a reader can tell which URL each row measured.
`example/localefacts/internal/foundation/verify_samples.json` supplies four RFC
3986 rows for `init?(string:)`; a string constructor handed POSIX paths would
have been the old blindness again.

### The measurement, and how to redo it

Case names are a container. Count the members whose oracle could have
disagreed, by running the Swift side and grouping values per member: extract
every `{Name:, Swift:}` case from the generated test with `go/ast`, emit one
`print(swiftgoVerifyFrame(<Swift>))` per case into a program, compile it the
way `oracleBinary` does (**no `-O`** -- with `-O` the same program did not
finish in five minutes), run it, and count the members with more than one
distinct value.

| corpus | URL cases | members seen | moving | constant |
| --- | --- | --- | --- | --- |
| committed, one constructor | 636 | 37 | 22 | 15 |
| properties armed + RFC 3986 rows | 3764 | 37 | 31 | 6 |
| properties and methods armed | 4172 | 37 | **37** | **0** |

Separate the streams when you run that program, and note that `Verify` had
to be fixed to do the same. CoreFoundation logs
`CFURLResourceIsReachable failed because it was passed a URL which has no
scheme` to stderr, and a `2>&1` spliced 26 of those lines into the frame
stream -- one of them mid-frame, so the names shifted against the values and
every member after it was measured against the wrong row. The instrument
caught it only because it asserts `len(names) == len(values)`, and
`swiftgen.Verify` caught it only because it counts lines against cases --
`cmd.CombinedOutput()` had been merging the oracle's stderr into the frame
stream all along. A splice that leaves the count intact would have shifted
every expectation after it onto the wrong case and reported nothing.
`TestVerifyIgnoresOracleStderr` is the tooth.

### Arming every constructor reaches constructors that read the clock

`Date(timeIntervalSinceNow:)` takes an argument, so the ambient-state
predicate -- which matched nullary calls, `Date()`, `UUID()`,
`DateInterval()` -- did not recognise it. It had never had to: Date's primary
IS the nullary `Date()`, so the whole receiver was routed out before any arm
existed. With the arm and without the fix, `Date[WithTimeIntervalSinceNow]`
disagreed with the oracle by about 0.15s on every row -- the gap between the
two processes, measuring the clock rather than the binding. The offset a caller
supplies is not a value a caller supplied. A predicate that has only ever been
asked about one shape has not been shown to be right about the others.

### The honest denominator

The 55 bound URL members are `func (v *URL) X(` in
`example/localefacts/internal/foundation/foundation.gen.go`, less `Close`.
**36 of 55 are now compared against an oracle that can disagree, up from 20.**
The remaining 19 appear in no case at all, and arming did not touch them:
`Append`, `Appending`, `AppendPathComponent*`, `AppendingPathComponent*`,
`AppendPathExtension`, `AppendingPathExtension`, `DeleteLastPathComponent`,
`DeletingLastPathComponent`, `DeletePathExtension`, `DeletingPathExtension`,
`ResolveSymlinksInPath`, `ResolvingSymlinksInPath`, `Standardize`,
`ResourceValues`, `SetResourceValues`, `RemoveCachedResourceValue`,
`RemoveAllCachedResourceValues`. They are the mutating and value-chain shapes;
that is the next slice, and it is not this one.

CORRECTED 2026-09-21. "Appear in no case at all" is true of the generated
differential and false of the repository, and the two sentences above read
together imply the second. Measured by running each gate and reading its own
output rather than the suite's exit code: 17 of the 19 are compared against an
oracle that can disagree -- Swift on this host, `path/filepath`, or the
filesystem -- and six carry a mutation arm measured to kill. `URL.Append` and
`URL.Appending`, the pair taking `[]*URLQueryItem`, were the last two with no
caller in any test here; `963cfacf` closed them, so the repository now compares
all 19.

The covering gates are
`example/localefacts/internal/foundation/pathcomposition_gate_darwin_test.go`,
`example/localefacts/internal/foundation/queryappend_gate_darwin_test.go`,
`example/localefacts/internal/foundation/removeall_cached_resource_values_darwin_test.go`,
and `urlchain_oracle`, `foundationurl_mutating_direct`,
`foundationurlresourcevalues_teeth` and `foundationurlresourcekey_single_teeth`
in `swiftgen/`. Four of the seven are behind `-tags swiftgenmutation`, which a
default `go test` does not build, so a default run exercises three of the seven.

`example/localefacts/internal/foundation/queryappend_gate_darwin_test.go`
compares both members against live Swift and
against `net/url`, with Foundation's own encoding of the mixed value pinned as
a literal (`space%20%26+%3D%C3%A9`) because `net/url` disagrees with it. Its
teeth were re-measured independently on 2026-09-21, not taken on report: a
`return nil` at the top of `Append` and an `a0 = nil` at the top of `Appending`
each redden it by name against both oracles. A third mutant, `Appending`
returning its own receiver, reds with `foundation: URL: handle closed` -- an
aliasing diagnostic, not a semantic kill, and the reason the argument-dropping
form is the one to use.

So arming the value-result half buys uniformity, not coverage: it moves seven
members from bespoke gates into the differential. That is worth doing and it is
not worth 19 members. `TestURLDifferentialMemberCoverage`
(`swiftgen/url_differential_coverage_darwin_test.go`) derives 55/36/19 from the
tree with `go/ast` and carries the per-member table, so this paragraph is
checkable rather than remembered.

They are excluded by one predicate with two disjuncts.
`valueChainUndifferentiated` (`swiftgen/valuechain.go:1139`) is
`method.Mutating || method.ValueResult != ""`, and the method-case loop in
`swiftgen/emit_verify.go` skips on it before any arm or row is considered. So the 19
are not 19 decisions; they are two, and the members divide along them:
`Appending`, `AppendingPathComponent*`, `AppendingPathExtension`,
`DeletingLastPathComponent`, `DeletingPathExtension`,
`ResolvingSymlinksInPath` and `ResourceValues` answer a value, and the rest
mutate.

The value-result half already has a working precedent on the property side,
which is why it is the cheaper of the two: a value-result PROPERTY is chased
into the witnesses of the value it answers, which is where the case names
`absoluteURL.host` and `standardizedFileURL.host` come from
(`ownedPropertyWitnesses`, `swiftgen/valuechain.go:1499`). A value-result
METHOD has no such path. Arming it means giving methods the witness
treatment properties already get, not inventing a comparison.

Do not size that half by grepping the generated test for a helper name. The
helpers are spelled by three different rules -- `arm.verifyPrefix()`,
`ownedPropertyVerifyName`, and a plain `verify<Receiver><arm><Method>` -- so
one pattern reports members as uncovered that the committed differential
does compare, `Host` and `AbsoluteURL` among them. Measured 2026-09-19: such
a filter called 45 of 57 members uncovered against the 19 of 55 the
documented method finds. The honest count comes from that method: run the
Swift side and count the members with more than one distinct value.

### What it cost

`example/localefacts/internal/foundation/foundation.gen_test.go` went from
27209 to 59942 lines and from 3710 to 7558 cases; the oracle program went from
about 3900 prints to 8183. Compiling it
cold is the whole added wall time: `TestDifferential` alone took 325s on the
first run and 1.2s on the next, because `oracleBinary` caches the result under
`os.TempDir()` keyed on the SHA-256 of the program text. The package already
takes about 1225s and already needs `-timeout 3600s`; a cold runner pays the
compile once and stays inside that.

### The mutation that settles it

Insert `return OptionalString{}, nil` at the top of `func (v *URL) Host()` in
the generated `example/localefacts/internal/foundation/foundation.gen.go` --
host is always absent -- and run
`TestDifferential` on a scratch copy of the package. Measured 2026-09-19:

- **unarmed**: output byte-identical to the unmutated run but for the package
  name and the duration. Six `URLResourceValues.tagNames` lines, the known
  carried failure, and nothing about host. The mutant survives.
- **armed**: ten further rows red across six case names, every one of them on
  the `URL[WithString]` arm -- `host`, `absoluteURL.host`, `standardized.host`,
  `standardizedFileURL.host`, and both rows of
  `stopAccessingSecurityScopedResource()`, whose state readback names it.

That is the slice, stated as something that can fail: the binding that was
previously indistinguishable from a constant is now compared against an oracle
that disagrees with it.

### Two claims about this that were measured and are false

Changing the sample table alone does not fix the blindness:
`URL(fileURLWithPath:)` handed a URL-shaped string still answers `scheme`
`Optional("file")` with host, port, query, fragment and user nil, and it starts
depending on the process working directory -- a blind corpus traded for a
non-deterministic one. And "114 readings, 0 disagreements" turned out to rest
on 17 accessors with power, not 19: two were constant across every input and
three were carried by a single one. Count the arms that could have failed, not
the readings.

## Greens that mean nothing

- `go test -run TestThatDoesNotExist` exits 0 and prints PASS. Grep the name
  in the file first.
- `(cached)` replays someone else's run. Use `-count=1`.
- `grep -c` exits 1 on zero matches, which can fail a script silently.
- A framed line protocol read with `cmd.CombinedOutput()` carries whatever the
  subprocess's libraries log to stderr. A splice that changes the line count
  trips a count guard; one that merges into an existing line does not, and
  every record after it is then compared against the wrong case. Read stdout
  alone. Measured 2026-09-19 in `swiftgen.Verify` and, separately, in the
  throwaway instrument built to check it.
- An aggregate that proves nothing per entry is this project's most common bug:
  a gate has shipped green while checking that a name is present rather than
  that the sentence beside it is true. Check contents, not containers.
- A gate written into a generated child package is invisible to the parent's
  `-run`. Seven ownership gates here live at column 0 inside a Go raw-string
  const -- `urlQueryMethodsBalanceGate`
  (`swiftgen/urlquerymethods_darwin_test.go:125`) holds
  `TestURLQueryMethodsOwnership` at its line 134 -- and are written out as
  `zz_*_test.go` for a parent test to run with a `-run` of its own. `go test
  ./swiftgen/ -list` cannot see them, so
  `-run '^TestURLQueryMethodsOwnership$'` prints
  `ok ... [no tests to run]` and exits 0. The weaker form of the same trap:
  a non-verbose parent run cannot distinguish a child gate that passed from
  one that never ran, because the child's output is swallowed either way.
  Judge these by grepping the child's own line -- the eight-window floor it
  prints -- out of a `-v` run, not by the suite's exit code. Measured
  2026-09-19 against all seven.

## A footprint gate measures the host unless it measures a floor

Every gate here that weighs malloc blocks is asking whether a binding dropped a
release. The process allocates for its own reasons while the loop runs, and
that ambient growth arrives in chunks of 512 or 1536 blocks, flat on both
sides, at offsets that move from run to run -- measured at up to 5634 blocks in
a single window. So a bound on one window is a bound on the machine. Seven
gates carried one, and `TestURLQueryMethodsOwnership` reddened with
`balanced windows=[512 1301 512]` against a bound of 300: three chunk
quanta, reported as a semantic mismatch.

What separates ambient growth from a leak is shape, not size. A leak is paid
for by the cycles, so it is in every window; a chunk is in a few. `Balance`
(`swiftgen/verify.go:365`) and `Footprint` (`swiftgen/verify.go:416`) both
measure eight windows and judge the smallest, against `footprintBound`
(`swiftgen/verify.go:446`), which is the one place the bound is written.
`Footprint` is the one to call when the gate already builds a leak control of
its own; `Balance` when it does not and needs one.

Do not answer a red from one of these by raising the bound. Raising it is how
the shape got lost the first time, and a fixed floor has no number that is
immune -- the residual is unbounded above by anything the cycle count knows.
`docs/specs/footprint-discriminator-scope-2026-09-19.md` carries the
population, the measurements and the mutation that does *not* work: dropping a
`Close()` trips `runtime.Pinner: found leaking pinned pointer` and kills the
process before the footprint is read, so a calibration has to leak an
allocation rather than a pinned Go pointer.

## A stale pin hides every check below it

`TestSwiftUIFirstBlockerCensus` asserts an accepted-declaration baseline
first, then classifies every refusal, then compares two pinned histograms.
The baseline is a `t.Fatalf`, so while it is stale nothing under it runs.
Measured 2026-09-19: the baseline pinned 436 against a generated 437, and
repinning it exposed a second failure -- the census could not classify
`"property is not callable as a top-level function"`, which
`swiftgen/refuse.go:863` reports for a module-level var. At `7473db18` the
same test pins 435 and generates 436, so it had been red continuously, and
each repin had only moved the red one layer down.

The shape is general and it is not the same bug as a false green. Every
assertion above a `Fatalf` is a lid: the test is honestly red the whole
time, and the red it shows is the shallowest one, so a reader who fixes it
has no reason to expect another. `requireAcceptedBaseline`
(`swiftgen/framework_sole_darwin_test.go:593`) is the lid these censuses
share.

So after repinning anything that aborts, re-run and expect a new failure
rather than a pass, and budget for the chain rather than the line. And
repin by measuring: dump the population at the old commit and the new one
and diff it as a multiset, so each moved row is attributed to the commit
that moved it. `swiftUIFirstBlockerFamily`
(`swiftgen/swiftui_first_blocker_darwin_test.go:436`) turns a reason string
into a family, so a dump of identity, family and reason at two commits
names every mover and the leftover is the acceptance delta. Editing a want
to match the run destroys exactly the evidence that would have shown the
layer underneath.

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
