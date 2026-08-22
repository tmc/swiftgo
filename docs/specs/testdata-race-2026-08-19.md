# The testdata race: the disease is the reader's breadth, not gen*

Date: 2026-08-19. Branch: main-pi-session.

The item was recorded as "swiftgen/testdata/gen* concurrency race -- shared
mutable dir, one package writes while another reads under `go test ./...`,
intermittent unattributable reds". The mechanism is real. The naming was wrong,
and the correction is the useful part of this record.

`gen*` is not the disease. It is the busiest writer in a region that two readers
had no way to exclude.

## What the readers actually were

`[PROVED]` Every module-root reader in this repository prunes `testdata` by base
name: `swiftgen/drift_darwin_test.go:68`, `swiftgen/manifest_roundtrip_test.go:256`,
`internal/census/scan.go:76`, `swiftgen/b4_teeth_darwin_test.go:259`.

`[PROVED]` The only two that did not are the only two that shelled out to
`cp -R`, a tool with no exclusion vocabulary and no tolerance for an entry that
disappears between readdir and open:

    swiftarray/b3c_teeth_darwin_arm64_test.go:222   cp -R <module root>/. <tmp>, t.Fatalf on error
    swiftmangle/g1m_teeth_darwin_test.go:108        the same

`[PROVED]` Both are live in the untagged gate of record: b3c is
`//go:build darwin && arm64`, g1m is `//go:build darwin`. Between them they made
twelve full copies of the module root per run, each including the 19M `.git`
they delete on the next line.

## Why the reds could never have been attributed

`[PROVED]` The region `cp -R` copied contains five writers that produce an
identical observable — `swiftgen/testdata/gen*`, `testdata/v1urlgen*`, `.git`,
`scratch/`, and `.claude/worktrees/`. The last three are written by processes
outside any test binary, which no test can serialize against.

`[PROVED]` The failure mode reproduces in isolation: `cp -R src/. dst` against
300 `testdata/genN` directories with a concurrent `rm -rf` of 101 of them exits
1 in six trials of six.

`[LIMIT]` And yet **no captured failure text naming a vanished path exists
anywhere in the record**. The mechanism is proved in halves and reproduced
synthetically; the conjunction is not observed. `cp`'s error names the path that
vanished, so such a transcript would have been dispositive and none was ever
taken. This record does not claim `gen*` caused any specific red.

`[READ]` The one red in the record WITH an established mechanism is a different
writer: `6624808` records the drift gate finding "eight instead of two --
reporting another agent's half-finished copy as this tree's drift", fixed by
skipping `.claude` and `scratch`. That fix shipped without a tooth.

## The shape

Replace both `cp -R` calls with one exclusion-aware Go copier,
`internal/treecopy`, that prunes the volatile regions by base name using the
list the other four readers already use, treats a vanished entry as a skip, and
returns what it pruned and what vanished so the caller can log it. The readers
stop depending on the volatile region rather than racing it more narrowly.

Retry-on-failure and a lock serializing `swiftgen` against `swiftarray` were
both rejected: neither touches `.git`, `.claude` or `scratch`, which are written
by processes the test binaries cannot see. Moving `gen*` out of the module was
rejected too — `swiftgen/swiftgen_darwin_test.go:153-156` documents that the
generated package must be inside the module for its import to resolve. The
writer's location is load-bearing and documented; the reader's breadth was not.

## The false green found on the way, which mattered more

`[PROVED]` `swiftmangle/g1m_teeth_darwin_test.go` had no null control, and its
entire verdict was `if err == nil { t.Fatalf("the gate passed") }`. Any non-zero
child exit read as a caught mutation: a copy that would not build, a missing
fixture dylib, an unrelated panic. Removing the race would have removed a red
and left a green that meant nothing.

`[PROVED]` Demonstrated by replacing one mutation with text that does not
compile. The old verdict credited it as a caught mutation; the new one rejects
it: "the mutated copy did not build, which is a compile error and not a caught
mutation".

`[PROVED]` `swiftarray`'s null control had the dual hole: it read only the exit
code, and a child in which every selected test SKIPS also exits zero, so the
control could be satisfied by a run that measured nothing.

Both now require a `--- PASS` line from a named gate, and both treat a gate that
SKIPS in the unmutated copy as a skip of the case rather than a pass.

## Teeth

`internal/treecopy/treecopy_test.go`:

- `TestCopyPrunesVolatileDirs` — the prune list, with a control asserting the
  source under test survived, so a copier that copies nothing fails naming a
  broken copy instead of passing the prune assertions.
- `TestCopyToleratesVanishedEntry` and `TestCopyToleratesVanishedDir` — the two
  ENOENT branches, through an injected `readDir` seam rather than a real race.
- `TestCopySurfacesRealErrors` — the control without which "swallow every error"
  passes the two above.

`swiftarray/b3c_teeth_darwin_arm64_test.go` — `TestCopyWorkTreePrunesVolatileDirs`,
a top-level test rather than a case inside `TestB3cMutationTeeth`, which skips
without `swiftc` and under `-short`.

`swiftgen/drift_skiplist_darwin_test.go` — `TestFindGeneratedPackagesSkipsVolatileDirs`,
the tooth `6624808` shipped without.

`[PROVED]` Seven mutations, each on a scratch copy held outside the tree, each
restored byte-identical, each reddening the case that names it:

    drop testdata from PruneDirs              prune tooth RED
    dir ErrNotExist -> return err             vanished-dir tooth RED
    swallow ALL readDir errors                surfaces-real-errors tooth RED
    prune never fires                         prune tooth RED
    copyWorkTree reverted to cp -R            caller tooth RED, naming all three regions
    delete the .claude/scratch skip case      drift tooth RED, found 3 want 1
    drop testdata from the drift skip list    drift tooth RED, found 2 want 1

### A tooth that would have passed its own mutation

`[PROVED]` The prune tooth first ranged over `PruneDirs` to decide what to
assert. Deleting an entry from `PruneDirs` therefore also deleted the assertion
that would have caught the deletion, and the mutation passed. The sites are now
listed in the test independently of the code under test. This is the same defect
as the F0 skip decision that called the resolver its own teeth mutate: a tooth
whose oracle is the thing under test cannot fail.

`[PROVED]` A second gap the mutations found: the ENOENT tolerance had two
branches, one for a vanished file and one for a vanished directory, and a single
tooth over the file branch left the directory branch free to regress. The
directory mutation survived until its own case was added.

## Release commands

`[PROVED]` DEV `go test -count=1 ./...`: green, exit 0, 7m45.8s.
`[PROVED]` DEV `go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/`:
`ok github.com/tmc/swiftgo/swiftgen 1059.462s`, exit 0 (real 17m48.2s). The
previous recorded run was 1257.262s; the difference is NOT attributed to this
change, because neither copier this slice touched is in `./swiftgen/`.
`[PROVED]` DEV `go test -count=1 -run TestG1mMutationTeeth ./swiftmangle/`: 4/4
PASS, none skipped, 27.9s.
`[PROVED]` DEV `go test -count=1 -run TestB3cMutationTeeth ./swiftarray/`: 8/8
PASS, none skipped, 21.3s.

## Changed expectations

`swiftarray/b3c_teeth_darwin_arm64_test.go` — the null control's condition
changes from "the child exited zero" to "the child exited zero AND a named gate
reported `--- PASS`". No case was deleted and no mutation changed. The old
condition was strictly weaker and was satisfiable by a run that measured
nothing.

`swiftmangle/g1m_teeth_darwin_test.go` — the verdict changes from "the child
exited non-zero" to "the child exited non-zero, did not fail to build, and a
named gate reported `--- FAIL`", and gains a null control it never had. Both
mutations and all four cases are unchanged and all four still pass.

Neither copier deletes `.git` after copying any more, because neither copies it.

## Limits

`[LIMIT]` No red in this repository's record has been attributed to this
mechanism. What is fixed is a reader that could not tolerate a live checkout,
not a diagnosed failure.

`[LIMIT]` The three stale `gen*` directories on disk prove only that `t.Cleanup`
did not run. Whether they came from a timeout, a SIGKILL or an interrupt is not
established. They are invisible to `git status` because `.git/info/exclude:13`
carries `swiftgen/testdata/gen*/` — a local-only exclude, so a fresh clone and
every other host see them bare.

`[LIMIT]` One host. Everything here was measured on DEV; none of it has been run
on H27.

`[LIMIT]` A third reader was left alone deliberately. `copySwiftgen` at
`swiftgen/g2m_teeth_darwin_test.go:155` creates its scratch at the MODULE ROOT
and walks `.` skipping only directories whose base name contains `copy`, so it
descends into `swiftgen/testdata` and copies the stale `gen*` dirs into every
scratch copy. It is not a race participant: no test in this repository calls
`t.Parallel` `[PROVED]`, so within the `swiftgen` binary the walk and the
generator's `MkdirTemp`/`RemoveAll` cannot overlap. What it does cost is copying
3.0M of stale `gen*` per scratch copy, and it would still be exposed to a writer
outside the test binary. Changing it was not necessary to this slice and would
have required another 18-minute tagged run to credit; it is recorded here rather
than left unmentioned.

`[LIMIT]` 27 of the 37 candidate mechanisms the diagnosis produced were not
adversarially verified, only the first 10. The unverified remainder is not
evidence of anything.
