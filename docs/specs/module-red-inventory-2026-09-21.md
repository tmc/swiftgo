# The module-wide red set at clean HEAD, 2026-09-21

Measured because every red claim in this arc had been package-scoped, and this
project has already been burned by `./swiftgen` reporting `0 FAIL` while three
other packages were red. Nobody held a current module-wide inventory.

## How it was measured

In a throwaway worktree detached at `362b1e7b`, so the ~20 files another lane
holds dirty in the shared checkout could not contribute:

	git worktree add --detach ~/tmp/wt-head-FCF3C337 HEAD
	cd ~/tmp/wt-head-FCF3C337
	export SWIFTUI_SIBLING_REPO=/Volumes/tmc/go/src/github.com/tmc/swiftui
	export TMPDIR=$HOME/tmp GOWORK=off
	go test ./... -count=1 -timeout 3600s

58 package result lines; 4 packages RED; 8 failing tests.

## The eight, and what each one is

| test | package | class |
| --- | --- | --- |
| `TestOrientationPointersResolve` | `cmd/speclint` | **repo defect, fixed at `834bfff4`** |
| `TestB3FrameworkSoleCounterfactual/resilient_enum` | `swiftgen` | owned, in flight in another lane |
| `TestDifferential` | localefacts foundation | known carried failure |
| `TestHashIntoDifferential` | localefacts foundation | environment, and see the note below |
| `TestSwiftuiOracleSuite` | `swiftui` | **this run's own harness error** |
| `TestS1ModifierSymbolsGate` | `swiftui` | dirty sibling repo |
| `TestS1GenericOrderGate` | `swiftui` | dirty sibling repo |
| `TestS1DestroyGate` | `swiftui` | dirty sibling repo |

So the standing red set attributable to this repository's code is **one** test,
and it is already being fixed by someone else. Four of the eight are
environment or operator error, and one of those four was mine.

### `TestOrientationPointersResolve` — fixed, and one instance was new

`orientation_test.go` resolves a file named in `CLAUDE.md` from the repository
root. Three localefacts gate names were written bare:

	CLAUDE.md names pathcomposition_gate_darwin_test.go, which does not
	resolve: open ../../pathcomposition_gate_darwin_test.go: no such file

Two of the four failing lines came from `queryappend_gate_darwin_test.go`,
which `362b1e7b` — a commit of mine, earlier the same day — added bare. The
gate was already red, and I widened it. `834bfff4` gives all three their
repo-root paths; `checked 36 paths` is unchanged, so the names resolve rather
than having dropped out of the count.

The general shape is already in memory as "renames break spec citations". This
is the same failure without a rename: a path written as a bare basename has no
root to resolve against, and prose is not gated here except by this one test.

### `TestSwiftuiOracleSuite` — the run was wrong, not the test

	swiftuioracle suite requires a 90-minute parent timeout; run
	go test -count=1 -timeout=90m ./swiftui/ (parent had 1h0m0s)

`-timeout 3600s` is one hour. The budget is per-binary, and this package
refuses to start below 90m. Already recorded in memory as "swiftuiprobe needs
-timeout 90m"; a module-wide `./...` run inherits one timeout for every
package, so the correct module sweep cannot use the foundation package's 3600s.
Sweep with `-timeout 90m` or split the run.

### The three S1 gates — the sibling repo is dirty, and the guard is working

	swiftui oracle tracked tree at f4bde6d8eb8517b6aa67e147c3debaf407b27303
	is dirty and cannot be attributed to that commit:
	    M internal/embeddedbridge/libSwiftUIBridge.dylib

Confirmed in the sibling: the tracked dylib is modified, 2898264 -> 2743344
bytes, a rebuild. These three gates are not failing; they are refusing to
report, which is the correct behaviour and is the exact scenario memory records
as "a dirty sibling stamps as a commit". Do not answer these by loosening the
attribution check. They go green when the sibling is clean at `f4bde6d8`.

### `TestDifferential` — the known carried failure

	URLResourceValues.tagNames: Go = [], Swift = nil

Six rows, already documented in `CLAUDE.md` as the carried failure the URL
arming work measured around. Empty-vs-absent, not a value disagreement.

### `TestHashIntoDifferential` — environment, with a question underneath

	SWIFT_DETERMINISTIC_HASHING is not set: Go and Swift must disagree on
	every row
	homeDirectory.hashValue: Go = nil equals Swift = nil in two processes
	that were not given one Hasher seed

The assertion is inverted on purpose: without a shared seed the two processes
must NOT agree, so agreement is the red. That is a sound instrument.

But the rows it reds on are `nil == nil`. Two absent values are not a hash
agreement, and no seed could ever separate them, so this assertion is
unsatisfiable for any member whose value is absent — it is red for a reason the
seed cannot fix. Whether the fix is to skip absent rows or to treat an absent
value as evidence of a different defect is UNMEASURED and is not decided here.
Do not silence it by setting the variable; that hides the satisfiable rows too.

## What this does not say

It does not say the repository is one red away from green. `./...` runs what is
built by default, and this project's second suite is behind
`-tags swiftgenmutation` (105 files), which this sweep never compiled. A
tagged module sweep has not been run and is the obvious next measurement.

## MEASURED 2026-09-21 — the `TestHashIntoDifferential` question above is answered

The section on `TestHashIntoDifferential` left it UNMEASURED whether the fix is
to skip absent rows or to treat an absent value as evidence of a different
defect. Measured from the same run, and from the tagged run, which agree:

| population | count |
| --- | --- |
| `hashValue` references in `foundation.gen_test.go` | 430 |
| rows red | 3 |
| of those, `Go = nil equals Swift = nil` | 3 |
| of those, a genuine agreement on a present value | **0** |
| distinct members red | 1, `homeDirectory.hashValue` |

So the assertion is satisfied by 427 rows, which disagree as it requires, and
the entire red is the one absent-valued member. No real defect is hiding under
it.

The member is not broken. `homeDirectory` appears in 133 rows of the generated
test and only 3 reach the failure log, so its other 130 rows agree with Swift.
Swift answers nil for `homeDirectory.hashValue` too, so Go is agreeing with the
oracle; the binding is right and the instrument cannot express that.

The fix is therefore to skip rows where BOTH sides are absent, and only those:
two absences are not a hash agreement, and no seed can separate them, so the
assertion is unsatisfiable for that shape rather than failing on it. Skipping
absent rows costs nothing here because zero present-valued rows agree.

Two cautions for whoever lands it. Do not widen the skip to "Go is absent" or
"Swift is absent" alone -- a one-sided absence IS a real disagreement and must
stay red. And the emitter for this assertion is in `swiftgen/emit_verify.go`,
which another lane holds dirty; this was measured, not fixed, for that reason.
