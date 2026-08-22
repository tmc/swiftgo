# The finishing prompt

Hand this to a fresh session. It assumes nothing except the repo and `docs/specs/`.

---

You are finishing swiftgo. Read `docs/specs/generic-interop-roadmap-2026-08-14.md`
first — it is the contract, and where it and any slice record disagree, it wins.
Then read `docs/specs/queue-2026-08-19.md`, which is the previous session's
handoff and states what each remaining item costs and what it would close.

HEAD is `4d4fdc3` on `main-pi-session`. The full tagged suite is green end to
end: 901.367s, 191 PASS, 0 FAIL. 270 of 683 fixture declarations are admitted.
Cut A is 13 of 14.

## The four invariants. These are not negotiable and no result may quietly widen them.

No cgo. No generated Swift source in the binding path. No project-owned dylib.
No `_cdecl` bridge. A module-specific exception in the ABI engine is the same
violation wearing a different hat.

## What to do, in this order

**1. Two corrections you owe before any new work.** These are the only places a
published document in this repo currently says something false, and they cost
nothing but the writing.

- `docs/specs/swiftui-t33-synthetic-view-2026-08-09.md` — its verdict reads
  REFUSED and claims a Go-registered conformance record is "neither reliably
  representable ... nor discoverable after registration." Both are falsified.
  Swift discovers it and dispatches into Go. The record **traps** on a malformed
  descriptor; it does not **reject**. There is no rejection branch in the runtime —
  do not reintroduce the word. Correct in place, with the withdrawal date, stating
  the refuted claim in the words it was believed in. Name the two deleted marker
  tests and why an either/or verdict was unsound. Preserve the line count: spec
  files are cited by line range.
- `roadmap:135` — one row conflates generation-time and Open-time enforcement of
  the minimum OS. Split it so the runtime half survives as an unmet requirement.
  `RequireMacOS` now exists and is called first in `cryptokit.Open`; it is not
  called in `coreaidelegates`. Re-derive every cited line number with `grep -n`
  before editing. A banner at the top of a spec shifts every line below it.

**2. The static-emission question. This is the one that matters.**

Everything proved from scratch so far — witness table `cb9dc9c`, struct metadata
`b7915ee`, protocol descriptor `77377d1` — is **runtime construction into
anonymous memory**. That is diagnosis, not product, and the roadmap:250
amendment says so explicitly: static emission is UNEVIDENCED and must be
measured before it is claimed.

The first honest milestone is not a generated view. It is **one constructed
record, statically emitted into a Mach-O section, that the Swift runtime finds
and uses** — with the relative pointers relocating correctly and the symbol
scoped so a second image cannot collide with it. Take it in that order:
placement, relocation, scope. Report at each, and if it works, say precisely
which field the answer travelled through.

If this fails, it fails informatively and the project is still whole — the
runtime results stand on their own. Do not convert a failure here into a
weakening of the four invariants. A refusal removed reveals the next refusal,
not a binding.

**3. B4, the only queued item that closes a row.** The row asks for a
*non-trivial* inout. Known already, and do not re-derive it: loosening
`structLayout` for the non-frozen case is necessary and NOT sufficient, and on
its own is inert — 269 before, 269 after, nothing gained, nothing lost. The work
is a differential that constructs through the bound initializer and observes
through the accessors, for a type whose fields the generator cannot enumerate.
The observable is the destroy count. Do not substitute the hand-written
swiftcall-level measurement; it already exists and the row was written knowing it
exists, which is why it asks for the GENERATED admission.

**4. Then, and only then, S1.** The SwiftUI parity program is scored against the
frozen M0 census. It should not start while item 2 is unanswered, because the
answer changes what S1 is allowed to emit.

**Standing, unranked:** the 252-vs-683 denominator disagreement between
`b0-fixture-ledger-2026-08-14.md:11-17` and `swiftfixture.ledger.json:3` is an
owner statement, not a reconciliation — ask, do not settle it from the numbers.
The `swiftgen/testdata/gen*` race under concurrent `go test ./...` is still
unfixed.

## The discipline that produced every result above

Tag every technical claim `[PROVED]`, `[READ]`, `[INFERRED]`, or `[LIMIT]`. An
untagged claim is unsupported and will be treated as false.

- A skip is not a pass. A build error is not a caught mutation. An abort-only
  control is passed by a runtime that rejects everything — give it an in-bounds
  negative twin.
- Verdicts are **conjunctions, never disjunctions.** A gate that accepts either
  of two markers fires a different one each run and proves nothing. This has
  already happened once here.
- Compare accepted sets as **element-wise identity lists**, never counts. A count
  passes when one identity is gained and another is silently lost.
- Every gate needs teeth: an on-disk mutation that must redden it, and a null
  control that must stay green.
- A deleted expectation is a refutation. Keep the wrong prediction and its
  refutation; never swap the `want` to match the observation.
- Age plus determinism is not a mechanism. Before dating a regression from
  history, find the co-factor and settle it by running the old commit in a
  `git worktree add` scratch dir — never `checkout` or `stash` in this tree.
- Re-derive every relayed file:line. Finding the text nearby proves nothing.
- "Landed" requires a commit hash that is an ancestor of HEAD.

**Harness facts that cost a session if met cold.** The tagged suite is ~15
minutes idle and can exceed 60 under a second session in the same tree — budget
from the range and use `-timeout 90m`. The runner rewrites files under
`swiftgen/` in place, so nothing else may touch that tree while it runs.
`Ledger.Check` returns the FIRST difference and stops, so it cannot measure a
blast radius; a conformance dump behind a private build tag can.

**Commits.** Stage atomic changes and use `~/bin/git-auto-commit-message --auto`,
at most twice, then fall back to a hand-written golang-style message. Never
annotate a commit with tool authorship. Attach a git note after each. Commit code;
do not commit the owner's four dirty spec files.

## When to stop and ask rather than proceed

Ask if static emission starts to need something the four invariants forbid. Ask
before any change to the frozen fixture denominator. Ask if closing a row would
require rewording the row. Otherwise keep going: finish each item fully, and when
you report, say plainly what you did not claim. That section is where the next
slice comes from.
