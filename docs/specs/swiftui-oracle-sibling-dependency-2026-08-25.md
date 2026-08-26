# The swiftui render oracle lives in another repository

2026-08-25. Branch `fin/swiftui-env`, commits `5dfb6fa` and `a0e5f12`.
Authored on `ebbe131`; the session lead verified all three directions independently and
rebased them onto the integration branch, which is where those two hashes come
from — the as-authored hashes `b5af16d` and `2849336` are orphaned and should
not be cited.

## The problem

`ebbe131` passed `./swiftui` in the PRIMARY worktree
(`/Volumes/tmc/go/src/github.com/tmc/swiftgo`) and failed in a fresh git
worktree with

    --- FAIL: TestS1ModifierSymbolsGate/TestBoldOracle
        swift build: chdir /Users/tmc/tmp/swiftui/internal/swift:
        no such file or directory

which reads as a code regression and is an environment gap. A prior
integration run reported this class as real failures. "The suite is green" was
true only on one machine in one directory.

## The five dependency sites

Enumerated at `ebbe131`, line numbers derived with `grep -n`. The reported
`swiftui_darwin_arm64_test.go:522` was the frame the failure surfaced in, not
the resolution site; the resolution site was `:283-315`.

| # | Site at ebbe131 | Mechanism | Read $SWIFTUI_SIBLING_REPO? |
|---|---|---|---|
| 1 | `swiftui/swiftui_darwin_arm64_test.go:287` `oraclePath` | `<module>/../swiftui/internal/swift`, `swift build`, `cmd.Dir` | yes, at `:288` |
| 2 | `swiftui/s1_gate_darwin_test.go:25` `runS1TaggedGate` | nests `go test -tags=swiftuioracle`, reaching #1 | inherited only |
| 3 | `swiftui/generate_test.go:135` `TestGeneratedSupportedExecution` | nests `go test -json -tags swiftuioracle` | inherited only |
| 4 | `internal/swiftuiprobe/e1_oracle_darwin_test.go:420` `buildOracleBridge` | `<pkg>/../../../swiftui/internal/swift`, same build | **NO — no env var at all** |
| 5 | `internal/census/census_gate_test.go:19` `siblingRepo` | `census.SiblingRepo()` | yes; **already skipped correctly**, left unchanged |

Checked and excluded: `swiftui/artifact_darwin_arm64_test.go:34` and
`swiftui/swiftui_darwin_arm64_test.go:37` spawn child processes but never
touch the oracle.

Site #4 is the reason for the enumeration rule. Fixing site #1 and assuming it
was the only one would have left a second package resolving the sibling by a
hardcoded relative path that no environment variable could redirect.

## The child-spawn shape

Behind site #1 sit 23 in-package call sites: 21 helper functions that spawn an
oracle child with `os.Args[0]` under a 15-25s `-test.timeout`, plus
`TestTextOracle` and `TestTextMutation`.

A child-side skip is NOT sufficient and is actively misleading. Every parent
asserts `err == nil && bytes.Contains(out, marker)`. A skipped child exits 0
WITHOUT printing its marker, so the parent still fails — with a message about
a missing marker rather than a missing repository. The precondition must be
decided in the PARENT, before the child is spawned. All 23 do that now.

## What was built

`swiftui/oracle_sibling_darwin_arm64_test.go` (new, tag `darwin && arm64` so
the untagged gates can reach it) holds one resolver, one skip, one build:

- `oracleSourceDir` at `:38` — `$SWIFTUI_SIBLING_REPO` when set, otherwise the
  `swiftui` directory beside this module's directory; either way the oracle
  source is `<root>/internal/swift` and must contain `Package.swift`.
- `requireOracleSource` at `:71` — the ONLY skip.
- `oracleBridge` at `:100` — builds the bridge once per process, `t.Fatal` on
  build failure. 24 call sites, including `oraclePath`, now reduced to a
  delegate at `swiftui/swiftui_darwin_arm64_test.go:282`.
- `reportOracleSkips` at `:128`, called from `TestMain` at
  `swiftui/mainthread_darwin_arm64_test.go:69`.
- `TestOracleSourceGate` at `:144`.

### The skip-vs-Fatal discrimination

The skip fires on exactly one condition: `stat <root>/internal/swift/Package.swift`
fails. Everything else keeps its old disposition.

| Condition | Disposition |
|---|---|
| checkout absent | SKIP, naming the resolved path and the layout |
| checkout absent, `SWIFTUI_ORACLE_REQUIRED=1` | FAIL |
| checkout present, `swift build` nonzero | FAIL (unchanged) |
| checkout present, render disagrees | FAIL (unchanged) |
| nested tagged run under gate #2 or #3 | cannot skip: the parent passes `SWIFTUI_ORACLE_REQUIRED=1` in |

Site #4 needed a second variable to make the same distinction:
`oracleBridgeAbsent` at `internal/swiftuiprobe/e1_oracle_darwin_test.go:416`
is set only on absence and is consulted at `:399` before the existing
`oracleBridgeErr` Fatal at `:402`. A checkout that is present and does not
build still fails there.

### The demand path

`SWIFTUI_ORACLE_REQUIRED=1` turns absence into a failure. A skip guard with no
way to demand execution is indistinguishable from a suite that has quietly
stopped testing anything. `swiftui/s1_gate_darwin_test.go:32` and
`swiftui/generate_test.go:141` set it on their nested runs, so a nested exit 0
now means the tests actually ran. `runS1TaggedGate` additionally rejects a
nested run whose output contains `no tests to run`.

### The skip-count banner

`oracleSkips` (`:61`) counts only the absence skip. `TestMain` writes the
tally to STDERR, so it is visible without `-v`:

    swiftui: SKIPPED 4 test(s): swiftui render oracle unavailable: no
    Package.swift under .../swiftui/internal/swift (from the default location
    beside this module): ... These tests compared nothing; set
    SWIFTUI_ORACLE_REQUIRED=1 to make their absence a failure.

This is the standing "0 tests and a clean run look identical" hazard. Nothing
is printed when nothing skipped.

## Verification, sibling ABSENT

Worktree `/Users/tmc/tmp/env-verify/swiftgo`, detached on `fin/swiftui-env`.
The parent directory deliberately contains no `swiftui` — see the symlink
caveat below for why the location was chosen.

    $ env -u SWIFTUI_SIBLING_REPO GOWORK=off \
        go test -count=1 -timeout 90m -v ./swiftui/
    --- SKIP: TestOracleSourceGate (0.00s)
    --- SKIP: TestS1ModifierSymbolsGate (0.00s)
    --- SKIP: TestS1GenericOrderGate (0.00s)
    --- SKIP: TestS1DestroyGate (0.00s)
    PASS
    swiftui: SKIPPED 4 test(s): swiftui render oracle unavailable: no
    Package.swift under /Users/tmc/tmp/env-verify/swiftui/internal/swift (from
    the default location beside this module): stat
    /Users/tmc/tmp/env-verify/swiftui/internal/swift/Package.swift: no such
    file or directory; the oracle is the SwiftUIBridge product of
    github.com/tmc/swiftui, which is a separate repository: clone it and run
    with SWIFTUI_SIBLING_REPO=<checkout>, where
    <checkout>/internal/swift/Package.swift exists. These tests compared
    nothing; set SWIFTUI_ORACLE_REQUIRED=1 to make their absence a failure.
    ok  	github.com/tmc/swiftgo/swiftui	5.795s

exit 0, `--- FAIL` count 0. The demand path in the same tree:

    $ env -u SWIFTUI_SIBLING_REPO SWIFTUI_ORACLE_REQUIRED=1 GOWORK=off \
        go test -count=1 -timeout 90m -run '^TestS1ModifierSymbolsGate$' ./swiftui/
    --- FAIL: TestS1ModifierSymbolsGate (0.00s)
        s1_gate_darwin_test.go:13: SWIFTUI_ORACLE_REQUIRED=1: swiftui render
        oracle unavailable: no Package.swift under
        /Users/tmc/tmp/env-verify/swiftui/internal/swift ...
    FAIL	github.com/tmc/swiftgo/swiftui	0.424s

Site #4 in the same tree:

    --- SKIP: TestT33SwiftRegistrationSections (0.00s)
    ok  	github.com/tmc/swiftgo/internal/swiftuiprobe	0.268s

## Verification, sibling PRESENT

    $ SWIFTUI_SIBLING_REPO=/Volumes/tmc/go/src/github.com/tmc/swiftui \
        GOWORK=off go test -count=1 -timeout 90m -v ./swiftui/
    --- PASS: TestOracleSourceGate (0.00s)
    --- PASS: TestS1ModifierSymbolsGate (6.40s)
    --- PASS: TestS1GenericOrderGate (3.29s)
    --- PASS: TestS1DestroyGate (0.69s)
    PASS
    ok  	github.com/tmc/swiftgo/swiftui	16.402s

exit 0, 41 PASS, 0 FAIL, no skip banner — the tests RAN. Tagged, after
`rm -rf ~/tmp/claude-tmp/swiftui-oracle-bridge`:

    --- PASS: TestOracleSourceGate (0.00s)
    --- PASS: TestTextOracle (19.97s)
    --- PASS: TestTextMutation (1.17s)
    --- PASS: TestBoldOracle (1.22s)
    --- PASS: TestBoldMutation (1.70s)
    --- PASS: TestVStackOracle (2.44s)
    --- PASS: TestHostOracle (0.44s)
    ok  	github.com/tmc/swiftgo/swiftui	27.341s

Site #4 present: `--- PASS: TestT33SwiftRegistrationSections (1.49s)`.

The lead re-ran all three directions independently before integrating.

## The deliberate disagreement

A skip that hides an oracle disagreement is worse than the noisy failure it
replaces, so the guard was falsified. With the real sibling present and
`SWIFTUI_V2_MODIFIER_WRONG=1` inherited by the child, swiftgo renders Bold
wrongly while `TestBoldOracle` still expects agreement:

    $ SWIFTUI_SIBLING_REPO=/Volumes/tmc/go/src/github.com/tmc/swiftui \
      SWIFTUI_V2_MODIFIER_WRONG=1 GOWORK=off \
      go test -count=1 -timeout 90m -tags swiftuioracle -run '^TestBoldOracle$' -v ./swiftui/
    === RUN   TestBoldOracle
        swiftui_darwin_arm64_test.go:602: Bold child: exit status 1:
        swiftgo v2 Bold wrong mutation active: direct and bridge Bold differ
    --- FAIL: TestBoldOracle (2.10s)

FAIL, not SKIP, naming the disagreement. Environment-only; no project file was
mutated and nothing needed restoring.

### RULE: a red probe must go red for the reason claimed

The FIRST disagreement probe was discarded. It mutated a scratch COPY of the
sibling (`SUIViewBold: bold() -> italic()`, under `~/tmp/claude-tmp`, never the
real repo) and did produce `--- FAIL: TestBoldOracle`. But the failure was
`panic: test timed out after 15s`, not a differ message: the child was
spending its whole timeout budget rebuilding the mutated bridge. That result
would have been recorded as "the guard does not hide a disagreement" while
proving only that a slow build fails. "It went red" and "it went red for the
reason I claimed" are different findings, and only the second one is evidence.

Chasing that difference is what surfaced the cold-build finding below.

## CAVEAT: /Users/tmc/tmp/swiftui is a symlink to the real repo

    lrwxr-xr-x  /Users/tmc/tmp/swiftui -> /Volumes/tmc/go/src/github.com/tmc/swiftui

Created 2026-08-25 20:36, by neither the worker nor the lead. Consequence:
**any worktree under `~/tmp` resolves the oracle by default and CANNOT
reproduce the failure this record is about.** The first absent-half run of
this work was performed in `/Users/tmc/tmp/swiftgo-fin-env`, came back green
with the oracle tests genuinely executing, and was discarded as a measurement
of the wrong environment.

The absent half was therefore re-run under `/Users/tmc/tmp/env-verify/`, whose
parent has no `swiftui` entry. That is why the transcript above cites
`/Users/tmc/tmp/env-verify/swiftui/...` and not `/Users/tmc/tmp/swiftui/...`.

Anyone re-verifying the ABSENT half in `~/tmp` will get a pass that proves
nothing. Either choose a parent directory with no `swiftui` sibling, or point
`SWIFTUI_SIBLING_REPO` at a path that does not exist. This is the
"valid measurement, wrong question" shape: the instrument was fine and the
environment could not exhibit the fault.

The symlink is deliberately NOT removed here. It is not this repository's
file, other sessions may depend on it, and its removal is now safe anyway —
with this change a `~/tmp` worktree without it skips cleanly instead of
erroring.

## CAVEAT: a cold bridge build exceeds every child timeout

A second, independent "fresh checkout looks like a regression" mode, found
while investigating the discarded probe.

The child processes run under `-test.timeout` budgets of 15-25s. A cold
`swift build` of the bridge takes ~33s measured on DEV 2026-08-25:

    $ time swift build -c release --quiet --product SwiftUIBridge \
        --scratch-path ~/tmp/claude-tmp/swiftui-oracle-bridge \
        -Xswiftc -D -Xswiftc SWIFTUI_ORACLE
    real	0m33.040s

Before this change the build happened inside the child, so the FIRST run after
a fresh checkout — or after anyone cleared the scratch directory — failed with
`panic: test timed out after 15s` rather than building. `oracleBridge`
(`:100`) now performs the build in the parent, once per process, before any
child is spawned. Proven by the cold-scratch tagged run above: `TestTextOracle`
absorbs the 19.97s build and the rest pass in 1-3s.

## Documentation

`swiftui/doc.go:8`, section `# Testing: the render oracle`: what the oracle
is, the two lookup rules, the required `<checkout>/internal/swift/Package.swift`
layout, a `git clone` plus `SWIFTUI_SIBLING_REPO=... go test` recipe, the skip
and `SWIFTUI_ORACLE_REQUIRED` semantics, and the statement that only absence
skips.

Commit `a0e5f12` exists because the first wording named the bridge product in
this package's non-test source, which the consumer-artifact gate forbids:

    --- FAIL: TestConsumerArtifact (0.76s)
        artifact_darwin_arm64_test.go:24: doc.go contains forbidden "SwiftUIBridge"

That gate is a real tooth enforcing the no-project-owned-Swift-bridge
constraint, and it fired on documentation exactly as designed. The wording was
changed; the gate was not.

## Open items — recorded, NOT fixed

1. **`TestLifecycleOracle` fails at `ebbe131` with the sibling PRESENT in the
   PRIMARY worktree.** Not introduced here. Confirmed by running the single
   test against unmodified `ebbe131` in
   `/Volumes/tmc/go/src/github.com/tmc/swiftgo`:

       --- FAIL: TestLifecycleOracle (0.19s)
           lifecycle_darwin_arm64_test.go:152: lifecycle child: exit status 2:
           panic: runtime error: makeslice: len out of range [recovered, repanicked]
       FAIL	github.com/tmc/swiftgo/swiftui	1.377s

   The full tagged suite on this branch is 188 PASS / 1 FAIL, that one. So the
   earlier session claim that the tagged `swiftui` suite is green in the
   primary worktree was already untrue at `ebbe131`, independent of any
   environment gap. Named, not chased.

2. **The bridge scratch path is hardcoded and shared:**
   `~/tmp/claude-tmp/swiftui-oracle-bridge`, pre-existing, unchanged here. Two
   concurrent runs pointing at different checkouts will fight over one
   directory and can serve each other a bridge built from the wrong source.
   That is a live hazard in a multi-session fleet, and it is the mechanism that
   made the discarded mutation probe rebuild on every invocation.

3. **`./example/swiftuicounter` is UNAUDITED.** It is also built with
   `-tags swiftuioracle` and is likely the same class of dependency. It was not
   examined, not fixed, and not confirmed to be fine. Stated as unaudited, not
   as clean.

## Reproduction

    # runs the oracle tests
    SWIFTUI_SIBLING_REPO=/Volumes/tmc/go/src/github.com/tmc/swiftui \
      GOWORK=off go test -count=1 -timeout 90m -tags swiftuioracle ./swiftui/

    # skips them, and says why (NOT from a ~/tmp worktree — see the symlink caveat)
    env -u SWIFTUI_SIBLING_REPO GOWORK=off \
      go test -count=1 -timeout 90m ./swiftui/

    # demands them; absence is a failure
    SWIFTUI_ORACLE_REQUIRED=1 GOWORK=off \
      go test -count=1 -timeout 90m ./swiftui/

---

## Appended 2026-08-25: the DEMAND path was wired into some sites and not others

Commit `cee06c5` on `fin/swiftui-env`, rebased onto `740abda`. Found by the
auditor, reproduced by the session lead, swept here.

### Superseding the site #5 row

Re-derived with `grep -n` at this commit before appending:

    35:| 5 | `internal/census/census_gate_test.go:19` `siblingRepo` | `census.SiblingRepo()` | yes; **already skipped correctly**, left unchanged |

That row is not withdrawn, because it is true for the property the original
sweep was checking. Site #5 does skip correctly on absence, it does name what
is missing, and leaving it unchanged did not introduce a failure.

It is incomplete for a property the original sweep never checked. The table
above enumerates the FAILURE path — which sites turn an absent checkout into a
skip rather than a chdir error. It says nothing about the DEMAND path, and
site #5 did not honour it:

    $ SWIFTUI_ORACLE_REQUIRED=1 SWIFTUI_SIBLING_REPO=/nonexistent \
        GOWORK=off go test -count=1 -v -run TestM0 ./internal/census/
    --- SKIP: TestM0CensusGate (0.01s)
    --- SKIP: TestM0CensusMutationTeeth (0.01s)
    ok   github.com/tmc/swiftgo/internal/census  0.390s

A release-candidate run could set the variable, read `ok`, and have executed
neither M0's census gate nor its four mutation teeth.

### RULE: a demand path must be swept separately from the skip it guards

`SWIFTUI_ORACLE_REQUIRED` exists so a run can assert that what it is reading
actually executed. That makes it load-bearing in a way the skip is not: a
missing skip is a noisy failure, a missing demand is a quiet green that
certifies less than it appears to. Wiring it into some sites and not others is
worse than not having it, because it invites reliance it cannot bear — the
same "reliance beyond advertisement" shape already recorded in this project.

Enumerating the skip sites did not enumerate the demand sites. They are
different questions over an overlapping set, and the second one has to be
asked out loud. This is the second time on this task that the complete
enumeration found something the first-site fix would have missed; the first
was site #4.

### The demand-path sweep

Line numbers derived with `grep -n` at `cee06c5`.

| Site | Honours SWIFTUI_ORACLE_REQUIRED? |
|---|---|
| `swiftui/oracle_sibling_darwin_arm64_test.go:77` `requireOracleSource` | YES — Fatal |
| `swiftui/oracle_sibling_darwin_arm64_test.go:147` `TestOracleSourceGate` | YES — Fatal |
| `internal/swiftuiprobe/e1_oracle_darwin_test.go:399` `bridgePath` | YES — Fatal |
| `internal/census/census_gate_test.go:49` `skipUnlessRequired` | YES — **as of `cee06c5`, was the hole** |
| `swiftui/s1_gate_darwin_test.go:32` `runS1TaggedGate` | YES — propagates into the nested run |
| `swiftui/generate_test.go:141` `TestGeneratedSupportedExecution` | YES — propagates into the nested run |
| `swiftgen/treemutation_darwin_test.go:98` `treeGateNeverRan` | N/A — skip-hostile by a stronger mechanism, see below |
| `swiftgen/swiftui_darwin_test.go:19` `TestSwiftUICensusResolves` | **NO — open hole, recorded not fixed** |
| `internal/census/correspondence_test.go:31` | out of scope — `testing.Short()`, not an environment gap |
| ~40 `t.Skip("run by TestXOracle...")` guards | out of scope — child-process addressing, not an environment gap |

`treeGateNeverRan` needs no variable and is the stronger construction. It
treats `--- SKIP: <gate>` as "never ran" in BOTH the null control and the
mutated run, so a tooth cannot be satisfied by a gate that declined to
execute. Where a harness can reject a skip structurally, that beats asking the
environment to opt in.

### The fix

`internal/census/census_gate_test.go:28` `siblingRepo` routes its three
preconditions — absent checkout, absent git, absent frozen commit — through
`skipUnlessRequired` at `:49`, which fails instead of skipping when the demand
is set. Only preconditions reach it. A census that disagrees with the frozen
manifest, or a tree that fails to materialize, still fails through the normal
path and never touches this helper.

### Verification

Both directions in `/Users/tmc/tmp/env-verify/swiftgo`, whose parent has no
`swiftui` entry — see the symlink caveat above for why no `~/tmp` worktree
will do.

Absent, demand UNSET — skip, exit 0, naming the path:

    $ env -u SWIFTUI_SIBLING_REPO GOWORK=off \
        go test -count=1 -timeout 90m -v -run TestM0 ./internal/census/
    === RUN   TestM0CensusGate
        census_gate_test.go:91: sibling repo unavailable: sibling repo
        /Users/tmc/tmp/env-verify/swiftui not found (set SWIFTUI_SIBLING_REPO):
        stat /Users/tmc/tmp/env-verify/swiftui: no such file or directory
    --- SKIP: TestM0CensusGate (0.00s)
    --- SKIP: TestM0CensusMutationTeeth (0.00s)
    ok  	github.com/tmc/swiftgo/internal/census	0.396s

Absent, demand SET — fail, naming the same path:

    $ env -u SWIFTUI_SIBLING_REPO SWIFTUI_ORACLE_REQUIRED=1 GOWORK=off \
        go test -count=1 -timeout 90m -v -run TestM0 ./internal/census/
    === RUN   TestM0CensusGate
        census_gate_test.go:91: SWIFTUI_ORACLE_REQUIRED=1: sibling repo
        unavailable: sibling repo /Users/tmc/tmp/env-verify/swiftui not found
        (set SWIFTUI_SIBLING_REPO): stat /Users/tmc/tmp/env-verify/swiftui: no
        such file or directory
    --- FAIL: TestM0CensusGate (0.00s)
    --- FAIL: TestM0CensusMutationTeeth (0.00s)
    FAIL	github.com/tmc/swiftgo/internal/census	0.262s

The lead's exact reproduction, now red:

    $ SWIFTUI_ORACLE_REQUIRED=1 SWIFTUI_SIBLING_REPO=/nonexistent \
        GOWORK=off go test -count=1 -v -run TestM0 ./internal/census/
    --- FAIL: TestM0CensusGate (0.01s)
    --- FAIL: TestM0CensusMutationTeeth (0.01s)
    FAIL	github.com/tmc/swiftgo/internal/census	0.324s

PRESENT with the demand set — the gates RUN, all four teeth execute, nothing
weakened:

    $ SWIFTUI_ORACLE_REQUIRED=1 \
      SWIFTUI_SIBLING_REPO=/Volumes/tmc/go/src/github.com/tmc/swiftui \
      GOWORK=off go test -count=1 -timeout 90m -v -run TestM0 ./internal/census/
    --- PASS: TestM0CensusGate (0.28s)
    --- PASS: TestM0CensusMutationTeeth (1.43s)
        --- PASS: TestM0CensusMutationTeeth/remove_exported_declaration
        --- PASS: TestM0CensusMutationTeeth/duplicate_an_alias
        --- PASS: TestM0CensusMutationTeeth/hide_a_tagged_file
        --- PASS: TestM0CensusMutationTeeth/delete_an_example_reference
    ok  	github.com/tmc/swiftgo/internal/census	2.058s

### Open item — the second demand-path hole, recorded NOT fixed

`swiftgen/swiftui_darwin_test.go:19` `TestSwiftUICensusResolves` skips when

    ~/tmp/claude-tmp/swiftui-e4-census/swiftuicore-exports.csv

is missing, and does not honour the demand path. That file is a hand-made
scratch artifact dated 2026-08-07. It is not in the repository, is not
reproducible from it, and is not the sibling checkout. On this machine it
exists, so the test passes and the hole is invisible:

    $ SWIFTUI_ORACLE_REQUIRED=1 GOWORK=off \
        go test -count=1 -v -run TestSwiftUICensusResolves ./swiftgen/
    --- PASS: TestSwiftUICensusResolves (0.00s)

Forced absent by pointing HOME at an empty directory, the demand is ignored:

    $ T=$(mktemp -d); HOME=$T SWIFTUI_ORACLE_REQUIRED=1 GOWORK=off \
        go test -count=1 -v -run TestSwiftUICensusResolves ./swiftgen/
        swiftui_darwin_test.go:19: SwiftUI census unavailable: open SwiftUI
        census: open .../tmp/claude-tmp/swiftui-e4-census/swiftuicore-exports.csv:
        no such file or directory
    --- SKIP: TestSwiftUICensusResolves (0.00s)
    ok  	github.com/tmc/swiftgo/swiftgen	0.604s

Not fixed, deliberately. `SWIFTUI_ORACLE_REQUIRED` currently means "the
tmc/swiftui checkout must be present". This skip is about a different
artifact, and wiring it in would silently widen the variable to "no external
input may be missing" — a semantic change nobody asked for, made in passing,
in the one variable a release run is supposed to be able to trust. The right
fix is a decision about scope, not an edit: either widen the variable
deliberately and say so where it is documented, or give this artifact its own
demand, or make the CSV reproducible from the repository so the skip cannot
arise. That is the same "green on one machine" shape this whole record is
about, in a second artifact.

### Context from the auditor

The isolated tree measures 2097 RUN / 20 SKIP against 2101 RUN / 14 SKIP under
the symlink: six more skips in the honest environment. An integrated tree is
green partly BECAUSE gates decline to run. The demand path is the mechanism
that tells those two situations apart, which is why a hole in it mattered
enough for another round.

---

## Appended 2026-08-25: ruling on the CSV, the class it belongs to, and the pattern to build instead

Merged at `94509a1`, both directions re-run by the session lead before merging.
This banner records a ruling, names a class with two instances, and states the
construction that should replace the demand variable going forward.

### RULING: `swiftgen/swiftui_darwin_test.go:19` is NOT wired, and none of the three options was taken

Re-derived with `grep -n` at this commit:

    377:| `swiftgen/swiftui_darwin_test.go:19` `TestSwiftUICensusResolves` | **NO — open hole, recorded not fixed** |
    451:`swiftgen/swiftui_darwin_test.go:19` `TestSwiftUICensusResolves` skips when

Ruled by the session lead. The three options offered above are resolved as:

1. **Widen `SWIFTUI_ORACLE_REQUIRED` — REJECTED.** The variable means "the
   tmc/swiftui checkout is present". Promoting it to "no external input may be
   missing" changes the meaning of the one variable a release run is supposed
   to trust, in passing, with no record. That is the drift class this whole
   record exists to kill.
2. **Give the artifact its own demand variable — REJECTED.** It would make the
   green look MORE controlled while the underlying artifact remains a
   three-week-old `~/tmp` file nobody can regenerate. A second variable buys
   the appearance of coverage over an input that cannot be obtained, which is
   worse than the hole, because the hole is at least visible.
3. **Make the CSV reproducible from the repository — the only option that
   removes the class,** and a real slice rather than an edit. Deferred.

### `TestSwiftUICensusResolves` IS NOT A GATE

Stated plainly, because the table row above does not say it and a reader
counting green tests will otherwise count this one.

`swiftgen/swiftui_darwin_test.go:19` passes on this machine because someone
left `~/tmp/claude-tmp/swiftui-e4-census/swiftuicore-exports.csv` there on
2026-08-07 and nothing has swept it. It cannot be run by anyone else, cannot
be reproduced from this repository, and therefore **cannot be evidence for
anything**. It must not be counted toward coverage, toward a release gate, or
toward any claim that the SwiftUI census resolves.

The test is not weakened and not deleted. Recording what it is worth is the
correct handling — the same disposition as "unadjudicated is not clean". The
edit that would make it a gate is making the CSV reproducible from the repo,
not adding a variable to guard its absence.

### THE CLASS: undeclared machine-local inputs

Two instances, which is what makes this a class rather than an anecdote. Both
are inputs that live outside the repository, are not declared by it, and turn
a red into a green invisibly for anyone standing in the right directory:

| Instance | What it is | Effect |
|---|---|---|
| `/Users/tmc/tmp/swiftui` | symlink to the real checkout, created 2026-08-25 20:36 by the auditor | every `~/tmp` worktree resolves the render oracle by default and cannot exhibit the failure this record is about |
| `~/tmp/claude-tmp/swiftui-e4-census/swiftuicore-exports.csv` | hand-made CSV, 2026-08-07, unregenerable | `TestSwiftUICensusResolves` passes here and skips everywhere else, ignoring the demand path |

The cost is measured. The auditor's counts:

    isolated tree      2097 RUN / 20 SKIP
    under the symlink  2101 RUN / 14 SKIP

Six more skips in the honest environment. **An integrated tree is green partly
BECAUSE gates decline to run.** A green obtained on a machine carrying
undeclared local inputs is not the same result as a green obtained without
them, and nothing in the output distinguishes the two.

Anyone auditing this repository on a fresh machine needs to know this class
exists before trusting a green. The demand path is the mechanism that tells
the two situations apart, which is why holes in it are worth a round of their
own — and why the two instances above, which the demand path does NOT cover,
are recorded here rather than filed as trivia.

### THE PATTERN TO BUILD INSTEAD: a skip-hostile harness beats a demand variable

`swiftgen/treemutation_darwin_test.go:98` `treeGateNeverRan` is the
construction to copy, and it should be preferred over extending
`SWIFTUI_ORACLE_REQUIRED` any further.

It treats `--- SKIP: <gate>` as "never ran", in BOTH the null control
(`controlGatesAreGreen`, `:41`) and the mutated arm. A mutation tooth
therefore cannot be satisfied by a gate that declined to execute, in either
direction, and the harness says which of "did not build, was excluded, or does
not exist" it observed.

The difference is categorical:

- **A demand variable is a request that someone remember.** It can be
  forgotten, it can be half-wired — as it was in `internal/census` until
  `cee06c5` — and its absence is silent. Every site has to opt in, and the
  sweep that finds the sites that did not is a separate piece of work from the
  sweep that finds the sites that skip.
- **A skip-hostile harness is a property.** It cannot be forgotten because
  nothing has to be set, it cannot be half-wired because it lives in the
  runner rather than at each site, and a skip inside it is a failure by
  construction.

Recommendation: where a harness runs gates and can inspect their output,
reject a skip structurally there. Reach for `SWIFTUI_ORACLE_REQUIRED` only
where no such harness exists — a test that decides its own precondition
in-process, with nothing between it and the runner.

That inversion — from "assert that it ran" to "make declining to run
impossible" — is the durable output of this thread, and it generalises past
the render oracle to any gate with an environment precondition.
