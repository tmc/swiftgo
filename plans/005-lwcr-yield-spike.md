# Plan 005: Measure the refusal-chain depth of one real declaration (yield spike)

> **Executor instructions**: This is a MEASUREMENT plan, not an implementation
> plan. Its deliverable is a dated record under `docs/specs/` plus a re-ranked
> work queue — not code changes to the generator. Follow the steps; if a STOP
> condition occurs, stop and report. When done, update `plans/README.md`.
>
> **Drift check (run first)**: `git diff --stat 70bc4df..HEAD -- swiftgen/ swiftinterface/ cmd/swiftgo/`
> Drift here does not stop the plan (the measurement is against whatever is
> current) but must be noted in the record's header.

## Status

- **Priority**: P1
- **Effort**: M
- **Risk**: LOW (read-mostly; writes one new spec record and possibly a fixture)
- **Depends on**: none (may run in parallel with 001–004)
- **Category**: direction
- **Planned at**: commit `70bc4df`, 2026-08-21

## Why this matters

The project's operating thesis is "raise the generator's floor and bindings
fall out" (`docs/binding-a-framework.md:7-11`). That thesis has been measured
twice on real frameworks and did not compound either time:

- `docs/specs/rung0-census-lwcr-2026-08-20.md:6-9` — LightweightCodeRequirements
  (LWCR): 199 declarations, **0 accepted**.
- `docs/specs/effort-model-2026-08-20.md:190-205` `[PROVED]` — after
  implementing exactly the two widenings designed to clear 115/199 of those
  refusals: "LWCR is still 0 accepted, 199 refused… CryptoKit: accepted
  28 → 28, zero gained, zero lost." The cleared refusal bucket redistributed
  into the next refusals behind it.

Clearing a refusal reveals the next refusal. Ranking work by refusal-histogram
bucket size therefore does not predict yield; what would predict it is the
**depth of the whole refusal chain** in front of a declaration someone
actually wants to call. Nothing in the repo currently measures that number.
This spike measures it for a handful of declarations and re-ranks the rung
ladder by chain-depth-to-first-binding. Its outcome decides whether the next
engineering goes into another rung or into per-framework selection manifests
(which the roadmap already permits — `generic-interop-roadmap-2026-08-14.md:134`).

## Current state

- The census/ledger machinery already exists: `swiftgo census` and
  `swiftgo ledger` (see `cmd/swiftgo/main.go:49` for the subcommand list), and
  the fixture ledger at `swiftgen/testdata/swiftfixture.ledger.json` (687
  declarations, 332 accepted, one verdict + reason per declaration).
- The designed-but-unbuilt machinery this spike feeds:
  `docs/specs/effort-model-2026-08-20.md:250-290` — typed refusal codes, a
  `swiftgo next` command, and `frontier.json` red-by-design manifests. Do NOT
  build these in this plan; the spike decides whether they are worth building.
- LWCR interface location: find it with the SDK globs
  (`/Library/Developer/CommandLineTools/SDKs/*.sdk` /
  `/Applications/Xcode*.app/.../SDKs/*.sdk`, then
  `System/Library/Frameworks/LightweightCodeRequirements.framework/...`
  or `SubFrameworks/`). The rung0 record names the exact input it used.
- Evidence-tag convention for the record: `[PROVED]` = a command in the record
  produces it; `[READ]` = a cited file states it; `[INFERRED]` = judgment.
  Untagged claims are unsupported. Match the style of
  `docs/specs/rung0-census-lwcr-2026-08-20.md`.
- Repo rule: dated records are immutable once written; new facts get new
  files. Do not edit existing records except to add a dated correction banner,
  and preserve line counts if you must (they are cited by line elsewhere).

## Commands you will need

| Purpose | Command | Expected on success |
|---------|---------|---------------------|
| Census of a module | `go run ./cmd/swiftgo census <interface> <Module>` (confirm exact args via `go run ./cmd/swiftgo census` usage error) | per-reason histogram |
| Inspect declarations | `go run ./cmd/swiftgo inspect <interface> <Module>` | declaration listing |
| Generate (to observe refusals) | `go run ./cmd/swiftgo gen -macos <ver> <interface> <Module> <library> -o <tmpdir>` | conformance.json with refusal reasons |
| Tests still green | `go test -count=1 -timeout 90m ./swiftgen/ ./swiftinterface/` | ok |

## Scope

**In scope**:
- Creating `docs/specs/yield-chain-2026-MM-DD.md` (dated for the day it runs)
- Read-only use of the census/gen tooling against LWCR and CryptoKit
- OPTIONALLY: additions to `internal/fixture/fixture.swift` if a chain step
  needs a fixture referent to be measured — additions only, never deletions
- Scratch output under the repo's `scratch/` directory or the session tmp dir

**Out of scope**:
- Any change to `swiftinterface` classification or `swiftgen` lowering — the
  spike measures the frontier; it does not move it.
- Building `swiftgo next`, typed refusal codes, or `frontier.json`.
- Editing any existing `docs/specs/*.md`.

## Git workflow

- Current branch; stage the new record and any fixture addition; stop — no
  commits or pushes unless instructed. NOTE the repo has previously operated
  under a "do not commit docs/specs" session rule; whether that rule is active
  is an operator decision — ask before staging if any instruction you were
  given conflicts.

## Steps

### Step 1: Pick the declarations

From LWCR's census output, select 3 declarations spanning difficulty:
(a) the declaration with the shortest apparent path to acceptance (fewest
distinct refusal reasons among its parts), (b) a median one, (c) one that a
real user would plausibly want (e.g. the entry point for building a code
requirement — judgment call, name your reasoning in the record). Record each
declaration's identity string exactly as the ledger spells it.

**Verify**: the three identities appear verbatim in the module's census/
conformance output.

### Step 2: Drive each chain to exhaustion on paper

For each selected declaration, iterate: run `gen`, read its refusal reason,
then determine — by reading `swiftinterface`/`swiftgen` code and the
declaration's interface text, NOT by implementing — what capability would
clear that reason, and what the NEXT refusal would be once cleared (the
declaration's other parts: its parameter types, result type, receiver kind,
generic context, availability). Continue until you reach either (i) a chain
end where every link is an already-implemented capability class, or (ii) a
terminal refusal (no public ABI symbol, coroutine accessor, noncopyable —
see `generic-interop-roadmap-2026-08-14.md` section 9).

Record each chain as an ordered list: reason → capability class that clears
it → estimated size class (S/M/L, calibrated against landed slices: e.g.
"B3b String ownership was an M"). Where a link's clearing cost is already
known because a landed slice did the same class of work, cite that slice's
record.

**AMENDED 2026-08-21 (peer review): MEASURE the next link, do not infer it.**
"Determine what the next refusal would be by reading code" is a counterfactual
guess, and counterfactual guesses about this exact question have been wrong
repeatedly in recent sessions (a predicted +5 came in at +7; a prediction that
subscripts would stay at 0 was refuted when one bound). Tagging the result
`[INFERRED]` is honest but unnecessary, because the generator ALREADY measures
lifted-gate counterfactuals:

- `Generator.measureOnly` runs a full generation pass without emitting.
- `resilientResultSoleRefusal` / `classDispatchSoleRefusal` in
  `swiftgen/swiftgen.go` build `alt := *g`, set one `measure*` field, re-run
  `alt.Generate()`, and diff the ACCEPTED INDEX SETS against the current run.

Chain depth is exactly that, iterated: lift link 1's gate in a scratch copy,
re-run, read the declaration's NEW refusal reason from the output — that is a
measured next link, not a predicted one. Repeat per link.

Method for each link, on a SCRATCH COPY of the tree (`git worktree add`, never
edits to the DEV tree — and never `git checkout --` to revert a mutation, which
also destroys uncommitted work beside it):

1. Lift exactly ONE gate for the declaration under study.
2. Re-run generation in measure mode; read the declaration's new verdict.
3. If it is still refused, the new reason IS the next link — tag `[PROVED]`.
   If it is accepted, the chain has ended — tag `[PROVED]`.
4. Discard the worktree. Never carry a lift back into the DEV tree.

Two cautions from prior measurement work in this repo:

- **Check the population is non-empty before believing a zero.** A counter can
  read 0 because the lever is dead OR because the gate lifted is not the gate
  that fires — twice the real refusal came from the PARSER
  (`swiftinterface/swiftinterface.go`) rather than the generator gate being
  lifted, and a second `d.Verdict != VerdictDirect` site re-applied it
  downstream. If a lift changes nothing, find the gate that actually fired
  before recording "depth 1".
- **A compound lift is the positive control.** If single lifts all read zero,
  lift two together; a nonzero compound proves the instrument is wired and a
  zero single-lift is a real independence result rather than a dead counter.

Only fall back to `[INFERRED]` for a link where lifting the gate is genuinely
impractical, and say in the record WHY that link resisted measurement.

### Step 3: Cross-check against the one success

CryptoKit's 28 accepted came through `-valuechains` selection
(`internal/cryptokit/swiftgen.json` names `SHA256, SHA384, SHA512`). In the
record, state what the chain-depth model says about WHY that worked: the
valuechain mechanism collapsed which links? This is the calibration that makes
the depth estimates credible.

### Step 4: Write the record and the verdict

`docs/specs/yield-chain-2026-MM-DD.md` must contain: host/toolchain identity,
the exact commands run, the three chains with depths, and a verdict section
answering: **"Is the next unit of generator work better spent on (a) the next
rung by histogram size, (b) the deepest common link across these chains, or
(c) per-framework selection manifests?"** — with the evidence tag discipline.
If the answer is (c), state explicitly what that changes about the meaning of
"generic" in the roadmap's §1 genericity contract, and flag that
`generic-interop-roadmap-2026-08-14.md` needs an owner-approved amendment
(do not amend it yourself).

**Verify**: the record exists; every technical claim carries a tag;
`go test -count=1 -timeout 90m ./swiftgen/ ./swiftinterface/` still green
(proving the spike changed no behavior).

## Test plan

No new code tests. The record IS the deliverable; its verification is the
tag discipline plus the unchanged test suite.

## Done criteria

- [ ] `docs/specs/yield-chain-2026-MM-DD.md` exists with 3 complete chains,
      each link naming reason + clearing capability + size class
- [ ] The record contains a single explicit verdict choosing (a)/(b)/(c)
- [ ] `git diff --stat -- swiftgen/ swiftinterface/ swiftcall/` is empty
      (no behavior change)
- [ ] `go test -count=1 -timeout 90m ./swiftgen/ ./swiftinterface/` exits 0
- [ ] `plans/README.md` status row updated with the verdict letter

## STOP conditions

- LWCR's interface is absent from every SDK on this host — report which SDKs
  were searched; substituting a different framework changes the experiment and
  needs operator sign-off.
- A chain exceeds 8 links without reaching an end — record it as "depth > 8,
  truncated" and move on; do not spend the whole budget on one declaration.
- You find yourself editing generator code to "just quickly clear" a link —
  that is the exact impulse this plan exists to check. Stop.

## Maintenance notes

- If the verdict is (b) or (c), the follow-up is a NEW plan (rung
  implementation or manifest design) — write nothing speculative here.
- The chains become stale when `swiftinterface` classification changes;
  the record's commit stamp is what future readers diff against.
- This plan operationalizes audit finding D1; the peer-review note that
  "today's +7 came from driving one mechanism end to end" is consistent with
  the chain model and worth citing in the record if the executor can verify
  it in `git log`.
