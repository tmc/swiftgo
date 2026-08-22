# Plan 009: Reconcile the evidence record with what actually landed

> **Executor instructions**: This plan is part repo hygiene, part record
> writing, and it contains ONE policy question that only the operator can
> answer (Step 1). Ask it first; everything after follows from the answer.
> On a STOP condition, stop and report. Update `plans/README.md` when done.
>
> **Drift check (run first)**: `git status --short` — the untracked files and
> five modified spec files listed below are the subject of this plan; if they
> have been committed already, mark the corresponding steps done and continue.

## Status

- **Priority**: P2
- **Effort**: M
- **Risk**: LOW (docs + git adds; no behavior change)
- **Depends on**: none
- **Category**: docs / direction
- **Planned at**: commit `70bc4df`, 2026-08-21

## Why this matters

Three of the most consequential facts in this project currently exist only in
places a clean checkout cannot see:

1. The roadmap's biggest scope amendment — authorization to construct Swift
   nominal types/conformances — cites probe files that are **untracked**
   (`internal/swiftuiprobe/t33_*.go`, `t34_conformance_darwin_test.go`,
   `t35_protocol_darwin_test.go`), and simultaneously claims "static emission
   into an object file remains UNEVIDENCED" when the committed record
   `docs/specs/static-conformance-emission-2026-08-19.md` + commit `7418cf7`
   prove it (with explicit registration; only automatic `__swift5_proto`
   discovery is open).
2. The last 18 commits (`093993c..70bc4df`) answered roadmap open question Q5
   (non-final class dispatch) and moved the central denominator from 271 to
   **332 accepted of 687** — with no dated record anywhere, including on disk.
   The cause is structural: a prior session was instructed not to commit
   `docs/specs`, so record-writing decoupled from landing. That rule's cost is
   now visible and needs an owner decision.
3. The F-track IDs drifted: `f1-*`/`f2-*` records are about CoreAI, while the
   roadmap's F1/F2 are defined over the F0-frozen CryptoKit and **CoreML**
   scenarios (`f0-apple-selection-2026-08-14.md:15-17`; roadmap §5.4). No
   CoreML implementation exists. By filename Cut D looks two-thirds done; by
   content it is not.

`docs/binding-a-framework.md` (421 lines) is also untracked while two
committed specs cite it by line number
(`effort-model-2026-08-20.md:265` → its line 74; `:306` → lines 83-85).

## Current state

- `git status` at planning time:
  modified: `docs/specs/README.md`, `docs/specs/b3-over-release-2026-08-19.md`,
  `docs/specs/block-lifetime-2026-08-07.md`, `docs/specs/callbacks.md`,
  `docs/specs/generic-interop-roadmap-2026-08-14.md`;
  untracked: `docs/binding-a-framework.md`,
  `internal/swiftuiprobe/t33_control_darwin_test.go`,
  `t33_dispatch_darwin_test.go`, `t33_scratch_darwin_test.go`,
  `t34_conformance_darwin_test.go`, `t35_protocol_darwin_test.go`.
- The amendment text (uncommitted, roadmap §9 "new user-defined Swift nominal
  type" row, ~line 251): "…Static emission into an object file remains
  UNEVIDENCED — every result to date is runtime construction into anonymous
  memory…" — contradicted by the committed T36 record, whose verdict reads:
  "PROVED 2026-08-19 on DEV. A Go assembly object emits one complete Swift
  protocol-conformance scene into the executable's `__DATA_CONST,__rodata`
  section under `CGO_ENABLED=0`" and whose LIMIT is "no automatic-section
  gate" (`static-conformance-emission-2026-08-19.md:1-24`).
- Ledger: `swiftgen/testdata/swiftfixture.ledger.json` — total 687, verdicts
  332 accepted / 355 refused; residual named refusal
  `"non-final class function; metatype dispatch is unmeasured"` × 2.
- Roadmap rows still stating the pre-dispatch world: §5.1 dispatch row
  ("Non-final dynamic dispatch is either implemented through measured
  metadata/vtable rules or retained as a named refusal") and §10 Q5 (open
  question, ~line 269).
- Evidence-tag and line-count conventions: as in plan 008 ("Hard
  constraints" section there applies verbatim to any `docs/specs` edit).

## Commands you will need

| Purpose | Command | Expected |
|---------|---------|----------|
| Probe tests compile | `go vet ./internal/swiftuiprobe/` | exit 0 (unsafe.Pointer diags acceptable — see completion.md note) |
| Probe subset runs | `go test -count=1 -timeout 90m -run 'T33\|T34\|T35' ./internal/swiftuiprobe/` | pass on this host |
| Ledger readback | `python3 -c "import json; d=json.load(open('swiftgen/testdata/swiftfixture.ledger.json')); print(d['total'])"` | 687 |
| Dispatch commit list | `git log --oneline 0c6e1b1..70bc4df` | 18 commits, swiftgen non-final work |

## Scope

**In scope**:
- `git add` of the six untracked files (after the Step 1 answer)
- New record: `docs/specs/d1b-nonfinal-dispatch-<date>.md`
- Line-preserving amendments to
  `docs/specs/generic-interop-roadmap-2026-08-14.md` (§9 row, §5.1 dispatch
  row, §10 Q5) — coordinate with the owner's uncommitted edits already in
  that file
- An F-track disposition note (Step 5)

**Out of scope**:
- Any Go behavior change; any new CoreML binding work (that is future
  milestone work, not this plan)
- Rewriting the CoreAI records — they are immutable evidence; only their
  NAMING/mapping is addressed
- The other roadmap sections

## Git workflow

Current branch. This plan's Step 1 explicitly resolves whether `docs/specs`
may be committed; do not commit anything before it is answered.

## Steps

### Step 1 (OPERATOR QUESTION — ask, then wait): the docs/specs commit policy

Ask the operator: "A prior session rule excluded docs/specs from commits;
that rule is why the dispatch work has no committed record and why the
roadmap amendment cites untracked files. For this plan: (a) may I stage and
commit docs/specs changes normally, (b) stage only, you commit, or (c) keep
the exclusion and write records to disk uncommitted?" Record the answer in
your report. Everything below assumes at least (b).

### Step 2: Track the probes and the guide

`git add internal/swiftuiprobe/t33_control_darwin_test.go
t33_dispatch_darwin_test.go t33_scratch_darwin_test.go
t34_conformance_darwin_test.go t35_protocol_darwin_test.go
docs/binding-a-framework.md`

Before adding `docs/binding-a-framework.md`, verify the two committed
citations still land: line 74 must contain the reason_histogram/work-queue
sentence and lines 83-85 the element-wise-identity-lists rule
(`sed -n '74p;83,85p' docs/binding-a-framework.md`). If they do not, STOP —
the citing specs (`effort-model-2026-08-20.md:265,306`) would break.

**Verify**: `git status --short internal/swiftuiprobe docs/binding-a-framework.md`
→ all `A ` (staged), none `??`. Probe subset test passes (command table).

### Step 3: Write the non-final dispatch record

Create `docs/specs/d1b-nonfinal-dispatch-<today>.md` in the house style
(host/toolchain header, evidence tags, commands). Contents:
- The 18-commit range and what each landed (from `git log 0c6e1b1..70bc4df`
  and reading the key commits: route through thunks `3155899`, subscripts
  `d31b50d`/`5591442`, members `70bc4df`, VWT-as-layout-oracle `0433c5a`).
- The denominator move 271 → 332 of 687, **element-wise**: extract the
  accepted-identity list from the ledger at `0c6e1b1`
  (`git show 0c6e1b1:swiftgen/testdata/swiftfixture.ledger.json`) and at
  `70bc4df`, and print gained/lost lists (repo rule: compare identity lists,
  never counts — `docs/binding-a-framework.md:83-85`). Expected: 61 gained,
  0 lost; if anything is LOST, that is a finding — record it prominently.
- The residual refusal: `non-final class function; metatype dispatch is
  unmeasured` × 2 — what is still open.
- What was NOT measured (per the repo's record conventions).

**Verify**: the record exists; the gained/lost lists are in it; every claim
tagged.

### Step 4: Amend the roadmap rows (line-preserving)

Coordinating with the uncommitted owner edits already in the file:
- §5.1 dispatch row: append a dated note that measured thunk-routed non-final
  instance dispatch landed (cite the new d1b record), metatype dispatch
  remains a named refusal.
- §10 Q5 row: mark ANSWERED with the record pointer, same line count.
- §9 nominal-type row: correct "Static emission… remains UNEVIDENCED" to
  cite `static-conformance-emission-2026-08-19.md` (PROVED, explicit
  registration) and name the actual open gap: automatic `__swift5_proto`
  section discovery. Keep the line count.

**Verify**: `wc -l docs/specs/generic-interop-roadmap-2026-08-14.md`
unchanged from before your edit; `grep -n 'd1b-nonfinal' docs/specs/generic-interop-roadmap-2026-08-14.md` ≥ 2.

### Step 5: F-track disposition

Do not rename the CoreAI record files (immutable). Instead add a short dated
note where the mapping is decided — either as a new record
`docs/specs/f-track-disposition-<date>.md` or, if the operator prefers, a
line-preserving banner in the two `f1-`/`f2-` CoreAI records — stating:
CoreAI evidence is its own exploratory track; roadmap F1/F2 remain defined
over CK-F0-1 (delivered via K1–K3, cite `k3-cryptokit-family-2026-08-18.md`)
and ML-F0-1 (CoreML — **no implementation exists**); Cut D is therefore not
two-thirds done by content. Offer the operator the alternative (formally
substituting CoreAI for CoreML in §5.4) but do not enact it — that is a
scope decision.

**Verify**: exactly one of the two artifacts exists and names both readings.

## Test plan

- `go test -count=1 -timeout 90m -run 'T33|T34|T35' ./internal/swiftuiprobe/`
  → the newly tracked probes pass where they ran before.
- `go build ./...` → exit 0 (nothing behavioral changed).

## Done criteria

- [ ] Six formerly-untracked files staged (or committed, per Step 1 answer)
- [ ] `docs/specs/d1b-nonfinal-dispatch-*.md` exists with element-wise
      gained/lost identity lists
- [ ] Roadmap §5.1/§10 Q5/§9 rows amended, line count preserved
- [ ] F-track disposition artifact exists
- [ ] Step 1's policy answer recorded in the report
- [ ] `plans/README.md` updated

## STOP conditions

- Step 1 unanswered — do not proceed past Step 2's verification on your own
  authority if the answer was (c).
- The element-wise diff in Step 3 shows ANY lost identity — report before
  writing the record's conclusion (a lost binding masked by 61 gains is the
  exact hazard the identity-list rule exists for).
- `git show 0c6e1b1:swiftgen/testdata/swiftfixture.ledger.json` fails (the
  ledger wasn't tracked at that commit) — find the nearest commit where it
  was and report the substitution.
- The probe tests fail on this host — they were written on it and should
  pass; a failure means the environment moved. Report, don't skip-and-add.

## Maintenance notes

- The deeper fix for fact #2 is a convention: a slice is DONE only when its
  record is committed in the same change (the repo's own "landed requires a
  commit hash" rule). Whether the docs/specs exclusion survives is the
  operator's call from Step 1 — put the answer in `docs/specs/README.md`'s
  header next time that file is edited.
- When CoreML work starts, it begins from ML-F0-1's frozen selection, not
  from the CoreAI records.
