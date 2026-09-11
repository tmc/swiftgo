# Release-gate topology: the mutation suite gets its own command

Before this change `swiftgen`'s test binary consumed most of a ten-minute
whole-binary default, so the ordinary release command passed or failed according
to how fast the host was. Raising the timeout would have hidden that. This
record says what was measured, on which host, what the new topology is, and what
gates it.

Every duration below is a single reading on one machine under one load. Wall
times, package times, and `--- PASS`/`--- SKIP` counts are all host-dependent —
none of them is a property of the commit, and none is tagged [PROVED]. What is
[PROVED] is structural: which files carry the tag, that both commands exit 0,
and that the untagged manifest gate holds.

## The failure, observed

[MEASURED, one host, one reading] `go test -count=1 ./...` in a clean archive of
`b36f200`:

```text
$ git archive b36f2005c4c4f9278cf566582289c47b9ca8f203 | tar -x -C <scratch>
$ cd <scratch> && go test -count=1 ./...
...
panic: test timed out after 10m0s
	running tests:
		TestB2vVectorMutationTeeth (4s)
...
FAIL	github.com/tmc/swiftgo/swiftgen	610.632s
FAIL

real	10m10.908s
exit=1
```

That reading is not reproducible on demand, and the split does not rest on it.
Two later readings of the same archive on an idle host exited 0 at 555.138s and
560.535s, and a third at 550.851s; the authoring host recorded 610.632s. The
honest statement is that the unsplit binary lands somewhere around 550-611s
against a 600s default — a margin of a few percent — so it is FLAKY-RED: green
on a fast or idle host, red on a slower or busier one. A gate whose colour
depends on the machine is the defect, whichever side any single run falls on.

[PROVED] It is a cumulative serial timeout, not a hung case: the test named at
the deadline had been running four seconds, and on another host it was a
different one (`TestDifferentialCatchesAWrongBinding/class_release`, one
second). Nothing hangs. `swiftgen`'s test binary is given a whole-binary budget of ten minutes
by default, and its mutation suite spends that budget serially — every case
regenerates the fixture package and runs a child `go test -count=1 -v .` over
it. Which case is on the clock when the alarm fires is an accident of ordering
and machine load; the package as a whole is what exceeds the budget.

## The topology

[PROVED] Every `swiftgen` test that regenerates the fixture package and runs a
child `go test` over it — the shape whose cost caused the timeout — builds only
under the `swiftgenmutation` tag, the way the SwiftUI oracles build only under
`swiftuioracle`. This document does not enumerate them and cannot go stale
against them: the untagged gate `TestChildTestingTeethAreTagged` in
`swiftgen/mutationmanifest_test.go` scans every test file in the package, finds
every test that reaches a child `go test`, and fails unless each is tagged or
named with a reason in `untaggedTeethAllowlist`. Read the current set from the
package, not from here. Two commands are required by the release workflow, and both
are recorded in `docs/specs/generic-interop-roadmap-2026-08-14.md` section 11
and in `swiftgen/doc.go`:

```text
go test -count=1 ./...
go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/
```

Tagged files at the time of writing: `b1_teeth`, `b3a_teeth`, `b3b_teeth`,
`b3c_teeth`, `b3d_teeth`, `b3e_teeth`, `c1a_teeth`, `drift_teeth`, `g2h_teeth`,
and `mutationteeth`, all `_darwin_test.go`. That list is a snapshot for the
reader; the gate, not the list, is what holds.

### What stayed untagged, and what it costs

Six tests whose names or comments call them teeth do not run a child `go test`,
so they are not the shape that blew the budget and they stay in the ordinary
command, where a cheap tooth belongs. Each cost below is a single reading from
one `go test -count=1 -v -run ...` on host C (`--- PASS` line of the test):

| test | what it does | cost |
| ---- | ------------ | ---- |
| `TestB3dOrderFreeGateHasTeeth` (`hashed_orderfree_darwin_test.go`) | asserts the order-free and repeated-element predicates reject what they exist to reject; nothing on disk to rewrite | 0.00s |
| `TestF0SelectionMutationTeeth` (`selection_gate_test.go`) | rewrites scratch copies of SDK interfaces, headers, hashes and identities and requires the frozen-manifest readback to go RED; pure hash and text predicates | 0.03s |
| `TestF0SDKPinMutationTeeth` (`selection_gate_test.go`) | mutates the pinned SDK on a scratch manifest and requires the resolver to refuse or the readback to go RED | 0.01s |
| `TestB0LedgerMutationTeeth` (`ledger_gate_test.go`) | one `generate`, then deletes a declaration and duplicates an index in memory and requires `Ledger.Check` to go RED | 0.04s |
| `TestC6ReplayMutationTeeth` (`replay_darwin_test.go`) | one `generate`, then alters a recorded input and a recorded expectation on scratch copies and requires the replay check to go RED | 0.06s |

Two of those five (`TestB0LedgerMutationTeeth`, `TestC6ReplayMutationTeeth`) do
call `generate`, but they read `conformance.json` back in process; they never
compile or run the generated package, which is where the seconds are. Their
combined cost is a tenth of a second against a ten-minute budget.

`TestGenerateFixture` (`swiftgen_darwin_test.go`) does run the child `go test`,
once, on the unmutated package — it is the green path the teeth are read
against, applies no mutation, and iterates no case table. It is the sole entry
in `untaggedTeethAllowlist`, by name and with that reason.

`TestB1PlanMutationTeeth` did NOT belong untagged and is the defect this slice
repairs: it regenerated the package and ran the child `go test` for every case,
and an adversarial verifier measured it at 21.49s in the ordinary command (20.52s
on host C, under the tag). It moved from `typedcall_plan_darwin_test.go` to the tagged
`typedcall_teeth_darwin_test.go`, was rewritten to hand its cases to `runMutationTeeth`
so it gets that runner's null control and build-error discrimination, and its
cases are recorded in `mutationManifest`. Three of its four cases moved. The
fourth, "swap F[0][0] with R1", was byte-identical in both `old` and `new` to
the already-tagged, already-recorded case "Double result read from integer
register" in `TestDifferentialCatchesAWrongBinding`; two copies of one rewrite
are one tooth, and the manifest's anchor-uniqueness check cannot tell them
apart. It is not carried twice, the duplication is recorded in the doc comment
of `typedcall_teeth_darwin_test.go`, and no coverage is lost — the surviving copy
still runs, under the tag.

## Measured

[MEASURED, host A] A fresh scratch copy of the tree under test (`tar` of the
working tree, `.git` and the git-ignored `swiftgen/testdata/gen*` scratch
directories excluded), each command run twice in that one tree. A second host
(B) read the same quantities 13-16% faster; both sets appear below so the spread
is visible rather than averaged away.

| command | run 1 | run 2 | exit |
| ------- | ----- | ----- | ---- |
| `go test -count=1 ./...` | 1m54.261s (swiftgen 52.211s) | 1m57.631s (swiftgen 56.048s) | 0, 0 |
| `go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/` | 10m39.100s (593-638s package) | 9m54.185s | 0, 0 |

Host B read the ordinary command at 1m38.4s/1m42.7s (swiftgen 36.6-40.9s) and
the tagged command at 9m34.4s/10m15.8s.

Those two rows were read before `TestB1PlanMutationTeeth` moved under the tag;
host C read swiftgen at 19.821s in the ordinary command afterwards.

Margin on the ordinary command: across these hosts swiftgen's test binary spends
roughly 20-56s of its ten-minute budget — better than a factor of ten — so the
ordinary command no longer depends on host speed. That is the whole point of the
split.

A caution about the tagged number, because an earlier draft of this document got
it wrong twice. **A Go build tag adds files; it does not exclude the untagged
ones.** `go test -tags swiftgenmutation ./swiftgen/` therefore runs the ENTIRE
package — every ordinary test plus the mutation cases — so its duration is a
superset that already contains the ordinary command's swiftgen time.

The superset is why the tagged number cannot be read as the cost of the
mutations. What the mutations cost has to be measured, not subtracted: this
document's own figures give anywhere from 518s to 601s depending on which pair
of readings is differenced, which is a range wide enough to sit on both sides of
the 600s default.

[MEASURED, host C, one reading] `go test -count=1 -tags swiftgenmutation
-timeout 60m -v -run '<the twelve tagged teeth>' ./swiftgen/`: `ok
github.com/tmc/swiftgo/swiftgen 562.916s`, exit 0, 12 `--- PASS`, 71 subtests,
0 `--- SKIP`, 0 `--- FAIL`. The twelve top-level `--- PASS` durations sum to
557.5s. An earlier direct `-run` measurement on a third host read 550.993s over
the eleven tests that predate `TestB1PlanMutationTeeth`.

So mutation-specific work measures roughly 550-600s across the hosts on record:
the SAME ORDER as the 600s default, which is exactly why the tag and the
`-timeout 60m` exist. This document asserts neither that the mutation cases
alone exceed the default nor that they do not. That is the indeterminate band
described at the top of this record — a few percent either way, decided by host
speed and load — and it is a property of a machine and a run, not of the commit.

Skip accounting, same tree, `-v`. Pass and skip counts are HOST-DEPENDENT and
are quoted here as observations, not as properties — several of the skips are
environment gates that pass on a machine where the environment is present. Host
A saw 993 `--- PASS` / 7 `--- SKIP`; host B saw 999 / 5, the difference being
`TestM0CensusGate` and `TestM0CensusMutationTeeth` (plus four subtests) running
rather than skipping. Do not treat either pair of numbers as a target.

- `go test -count=1 -v ./...`: 0 `--- FAIL`, exit 0, on both hosts. Every skip
  observed was outside `swiftgen`, and each one also skips in the clean
  `b36f200` archive on the same host, so the skips are pre-existing environment
  gates and not a consequence of this change. That property, unlike the counts,
  is what matters and is what the release workflow checks.
- `go test -count=1 -v -tags swiftgenmutation -timeout 60m ./swiftgen/`: 0
  `--- SKIP`, 0 `--- FAIL`, exit 0.
- [PROVED] Every mutation case recorded in `mutationManifest` ran, and no
  unrecorded case exists. This is not asserted from a count in this document —
  a literal here would go stale the moment a slice adds a case, as one did. It
  is enforced by the untagged manifest gate below, which fails unless the set on
  disk and the set in the manifest are equal. Read the current number from
  `mutationManifest` itself.
- `go vet ./... | wc -l` is 37 on this tree, three readings, the same count C2b
  measured before this slice: the new files add no diagnostic.
  `go vet -unsafeptr=false ./...` and `go vet -tags swiftgenmutation ./swiftgen/`
  are both empty. `git ls-files '*.go' | xargs gofmt -l | wc -l` is 0.

## The untagged manifest

A tagged suite the ordinary command does not build can rot silently. The
untagged gate is `swiftgen/mutationmanifest_test.go`. It parses the tagged
sources with `go/parser` — parsing ignores build tags, so it reads them whether
or not they are built — and requires the set of mutation cases on disk to be
exactly the set recorded in `mutationManifest`, each present exactly once, with:

- the tagged `Test` function it belongs to,
- the gate that must go red for it (`gate:` when the case names one, otherwise
  the runner that reads the failure),
- the function that provides its null control, and
- an anchor: a substring of the case, required to appear in exactly one case in
  the whole suite.

`TestMutationNullControlsExist` additionally requires every function the
manifest names as a null control to contain one.

### The gate that sees the untagged build

The manifest gate above reads only files whose `//go:build` line names
`swiftgenmutation`, so it was blind to precisely the failure that occurred:
`TestB1PlanMutationTeeth` was a child-testing tooth that never got the tag, and
nothing noticed. `TestChildTestingTeethAreTagged` closes that. It parses every
`*_test.go` in the package, marks as a child-test runner any function that calls
`exec.Command("go", "test", ...)` — matched on the call itself through the AST,
not on file text, so this document's and the gate's own descriptions of the
shape are not the shape — propagates that mark to every caller transitively, and
then requires each `Test` function so marked to live in a tagged file or to be
named in `untaggedTeethAllowlist` with a reason. It also fails if the allowlist
names something that is no longer child-testing, and if no tagged child-testing
test is found at all (a gate that would pass with the tagged suite deleted is
not a gate).

[PROVED] It discriminates. Null control: on the unmutated tree,
`go test -count=1 -run TestChildTestingTeethAreTagged ./swiftgen/` is `ok ...
5.293s`, exit 0.

| mutation | result |
| -------- | ------ |
| strip `&& swiftgenmutation` from `mutationteeth_darwin_test.go`'s build line (the file is self-contained: it carries `runMutationTeeth` and three teeth) | RED, exit 1: `TestDifferentialCatchesAWrongBinding (mutationteeth_darwin_test.go) regenerates the package and runs a child go test but is in the untagged build`, plus the same for `TestB2AggregateMutationTeeth` and `TestB2vVectorMutationTeeth` |
| add an untagged `zz_gateproof_darwin_test.go` calling `generate` and `exec.Command("go", "test", ...)` — the shape of the defect itself | RED, exit 1: `TestGateProofUntaggedTeeth (zz_gateproof_darwin_test.go) regenerates the package and runs a child go test but is in the untagged build` |

Both mutations were made on the working tree and reverted; `git diff --stat` for
`mutationteeth_darwin_test.go` is empty afterwards and the scratch file was
deleted. Stripping the tag from a teeth file that does NOT define its own runner
(for example `enum_teeth_darwin_test.go`) produces a build failure rather than a
gate failure — `undefined: runMutationTeeth` — which is why the proof above uses
the self-contained file and the scratch file instead.

## Teeth on the manifest itself

A manifest gate that cannot detect an unlisted test is decoration. Driver:
`~/tmp/relgate/manifest_teeth.sh`. Each case mutates a scratch copy of the tree
on disk, requires `=== RUN <gate>` in the output, and rejects `[build failed]`,
`[setup failed]`, `typecheck`, `undefined:` and `--- SKIP` before crediting a
non-zero exit.

Null control first: unmutated, `TestMutationManifestIsTheTaggedSuite` PASSES,
exit 0, no SKIP.

| # | mutation on the scratch copy | result |
| - | ---------------------------- | ------ |
| 1 | delete the `class release` mutation/gate pair from `mutationteeth_darwin_test.go` | RED: `the manifest records mutation "class release" in TestDifferentialCatchesAWrongBinding, but no such case is in the tagged source: it was deleted or renamed` |
| 2 | add an unlisted tagged test `TestUnlistedMutationTeeth` with one case | RED: `mutation "an unlisted mutation nobody recorded" in TestUnlistedMutationTeeth (zz_unlisted_darwin_test.go) is not in the manifest` |
| 3 | retarget `loan never returned` from `TestClosureLoansAreReturned` to `TestClosureAfterHandleClosed` | RED: `names gate "TestClosureAfterHandleClosed", manifest says "TestClosureLoansAreReturned"` |
| 4 | delete the null control from `runMutationTeeth` | RED in `TestMutationNullControlsExist`: `"runMutationTeeth" is recorded as a null control but does not perform one` |

[PROVED] All four RED, exit 1, `=== RUN` present, no build marker, no SKIP.

## Changed expectations

No checked-in expectation was deleted and no test was removed or weakened.

- `go test -count=1 ./...` for `swiftgen`: was FAIL at the 10-minute default
  (610.632s) -> passes with margin. The mutation cases it used to run are not
  deleted; they run under the second command.
- Build tag of the nine teeth files listed above: `darwin` -> `darwin &&
  swiftgenmutation`.
- `TestB1PlanMutationTeeth` moved from `typedcall_plan_darwin_test.go` to the new
  tagged `typedcall_teeth_darwin_test.go` and now runs through `runMutationTeeth`. Its
  three surviving cases keep their names, `old` and `new` strings unchanged and
  are recorded in `mutationManifest`; its fourth case, "swap F[0][0] with R1",
  is not carried, because it is byte-identical to the tagged case "Double result
  read from integer register" that continues to run. Nothing else in
  `typedcall_plan_darwin_test.go` changed.
- `swiftgen` under the ordinary command on host C: 19.821s, exit 0 (`go test
  -count=1 ./...`, whole run `real 99.44`), with `TestB1PlanMutationTeeth`'s
  ~21s moved to the tagged command. Host-dependent, one reading.
- `TestB3dOrderFreeGateHasTeeth` moved file, unchanged in content, and stays
  untagged.
- `docs/specs/generic-interop-roadmap-2026-08-14.md` section 11 gains one
  required command; none was removed.
