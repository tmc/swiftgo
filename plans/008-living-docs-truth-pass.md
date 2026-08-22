# Plan 008: Make the living docs tell the truth (citations, banners, README)

> **Executor instructions**: Follow step by step; run every verification; on a
> STOP condition, stop and report. Update `plans/README.md` when done.
> This plan edits documentation only — no Go code.
>
> **Drift check (run first)**: `git diff --stat 70bc4df..HEAD -- README.md docs/`
> The five spec files listed under "Working-tree state" below are EXPECTED to
> be locally modified already; other drift = compare excerpts before editing.

## Status

- **Priority**: P2
- **Effort**: S
- **Risk**: LOW
- **Depends on**: none
- **Category**: docs
- **Planned at**: commit `70bc4df`, 2026-08-21

## Why this matters

The dated records under `docs/specs/` are intentionally frozen; the LIVING
documents are supposed to be current — and several are not. The governing
roadmap cites a deleted package as present-tense evidence; four historical
docs redirect readers to a roadmap that is itself marked SUPERSEDED; the
README documents a `gen` invocation that fails immediately (it omits the
required `-macos` flag) and lists 3 of the 5 subcommands; and the recorded
`go vet` decision names a package that no longer exists while the actual
diagnostic surface has spread to the ABI core. Agents and humans onboarding
from these documents are routed to wrong contracts and broken commands.

## Working-tree state (expected, do not revert)

`git status` at planning time already shows uncommitted edits to:
`docs/specs/README.md`, `docs/specs/b3-over-release-2026-08-19.md`,
`docs/specs/block-lifetime-2026-08-07.md`, `docs/specs/callbacks.md`,
`docs/specs/generic-interop-roadmap-2026-08-14.md` — in-flight corrections by
the owner's other session. Preserve them; your edits are additive.

## Current state (each item = one fix)

1. **Roadmap cites deleted package.**
   `docs/specs/generic-interop-roadmap-2026-08-14.md:78` (the §3 "Objective-C
   entries and blocks" row) cites `internal/objcblock/synth_darwin.go:16-113`
   with a `[READ]` tag. `internal/objcblock` was deleted in commit `cd064d2`
   ("internal: remove three unimported packages"); the code now lives at
   `swiftgen/objcblock.go`. `docs/specs/callbacks.md:89` carries the same
   stale path (verify with `grep -n 'internal/objcblock' docs/specs/*.md`).

2. **Historical docs redirect to a superseded doc.**
   `docs/NEXT.md:5`, `docs/NEXT-swiftui.md:4`, `docs/NEXT-swiftui-v2.md:5`,
   `docs/NEXT-swiftui-v2-goal.md` (~line 13) all say current status is
   tracked in `docs/specs/completion.md` — which is SUPERSEDED
   (`completion.md:3`). The governing document is
   `docs/specs/generic-interop-roadmap-2026-08-14.md`
   (`docs/specs/README.md:16-20`).

3. **README command block is wrong.**
   `README.md:25-29` lists `inspect`, `gen`, `verify` and gives gen as
   `swiftgo gen [-swiftflags list] [-swiftenv list] <interface> <Module>
   <library> -o <dir>`. Reality (`cmd/swiftgo/main.go:49,155`): five
   subcommands `inspect|gen|census|ledger|verify`, and gen REQUIRES
   `-macos <version>` and accepts
   `-arch -imports -select -substitutions -swiftflags -swiftenv -swiftimports -valuechains`.

4. **Vet decision is stale.**
   `docs/specs/completion.md:100-105` records the open `go vet ./...`
   decision naming `internal/objcblock` and `internal/swiftuiprobe`. Measured
   at planning time: 77 `possible misuse of unsafe.Pointer` diagnostics across
   `internal/swiftuiprobe` (majority), `swiftobjc`, `swiftclosure`, and
   `swiftcall` (5, including `swiftcall/async_darwin_arm64.go`) — the ABI
   core is now in scope, which the recorded decision never contemplated.

5. **`docs/binding-a-framework.md` overstates the ledger corpus.**
   Its lines ~60-62 say totals are checked in at
   `swiftgen/testdata/*.ledger.json` (plural); exactly one exists:
   `swiftgen/testdata/swiftfixture.ledger.json`. (The file is currently
   untracked; plan 009 handles committing it — this plan only fixes the
   prose if the file is still present in the tree.)

## Hard constraints

- **Line-count preservation**: `docs/specs/README.md:11-15` records that spec
  files are cited BY LINE RANGE elsewhere; corrections to any file under
  `docs/specs/` must not change its total line count. Edit in place, same
  number of lines. Verify with `wc -l` before and after each spec edit.
- Dated records are corrected only with dated withdrawal/correction text, in
  the style already present (e.g. "SUPERSEDED", "WITHDRAWN 2026-08-18", or
  the CLOSED banner in `b3-over-release-2026-08-19.md`). Match that voice.
- Files OUTSIDE `docs/specs/` (README.md, docs/NEXT*.md,
  docs/binding-a-framework.md) have no line-count rule.

## Commands you will need

| Purpose | Command | Expected |
|---------|---------|----------|
| Line count check | `wc -l docs/specs/<file>` | identical before/after |
| Stale path sweep | `grep -rn 'internal/objcblock/' docs/specs/generic-interop-roadmap-2026-08-14.md docs/specs/callbacks.md docs/specs/completion.md` | 0 PATH citations after |
| Vet measurement | `go vet ./... 2>&1 \| grep -c 'possible misuse'` | record the number you observe |

## Scope

**In scope**: `README.md`, `docs/NEXT.md`, `docs/NEXT-swiftui.md`,
`docs/NEXT-swiftui-v2.md`, `docs/NEXT-swiftui-v2-goal.md`,
`docs/binding-a-framework.md`,
`docs/specs/generic-interop-roadmap-2026-08-14.md` (line-preserving),
`docs/specs/callbacks.md` (line-preserving),
`docs/specs/completion.md` (line-preserving).

**Out of scope**: all other `docs/specs/*.md`; all Go code; deleting any doc.

## Git workflow

Current branch; stage and stop. NOTE: a prior session operated under a
"do not commit docs/specs" rule — surface this to the operator before any
commit that includes `docs/specs/` paths (plan 009 resolves that policy).

## Steps

### Step 1: Fix the deleted-package citations (line-preserving)

In roadmap line 78 and callbacks.md line 89 (re-derive exact lines with
`grep -n` — the roadmap has uncommitted local edits, so cited numbers may
have shifted): replace `internal/objcblock/synth_darwin.go:16-113` with the
current location. First verify the replacement target:
`grep -n 'measured\|Layout\|block' swiftgen/objcblock.go | head` and cite a
real line range that supports the sentence's claim. Keep each edited line's
content on one line so the file's line count is unchanged.

**Verify**: no living doc cites `internal/objcblock` as present-tense evidence —
the READ-tag path `internal/objcblock/synth_darwin.go:16-113` is gone from the
roadmap. CORRECTED 2026-08-21: the original criterion was `grep -rn
'internal/objcblock' docs/` → 0, which is unachievable and wrong to attempt —
31 of the 34 matches are in out-of-scope dated records, mostly frozen test
output (`ok github.com/tmc/swiftgo/internal/objcblock 4.678s`) that was TRUE
when recorded; the other 3 are inside dated CORRECTED banners naming what was
corrected, which is the required correction style. Satisfying the old
criterion would mean falsifying dated records to make a checklist pass;
`wc -l` unchanged for both files.

### Step 2: Re-point the four NEXT banners

In each `docs/NEXT*.md` banner, replace the `docs/specs/completion.md`
reference with `docs/specs/generic-interop-roadmap-2026-08-14.md`, keeping
the sentence shape ("current status and the ordered completion path are in
…"). These files have no line-count rule but keep edits minimal.

**Verify**: `grep -ln 'specs/completion.md' docs/NEXT*.md` → no files.

### Step 3: Regenerate README's Commands section

Rewrite `README.md`'s command block from `cmd/swiftgo/main.go`'s actual usage
strings: five subcommands; gen shown with required `-macos` and bracketed
optional flags exactly as `main.go:155` spells them. Add one line naming
`census` and `ledger`'s purpose (see their subcommand implementations for a
one-line description each).

**Verify**: every flag named in README's gen line appears in
`cmd/swiftgo/main.go`'s gen usage string (manual cross-check), and
`grep -c 'census' README.md` ≥ 1.

### Step 4: Refresh the vet decision (line-preserving)

In `docs/specs/completion.md:100-105`, correct in place with a dated note in
the existing correction style: the measured current state (package list +
count from YOUR run of the vet command — measure, don't copy this plan's
number), that `internal/objcblock` no longer exists, and that `swiftcall` is
now in the diagnostic set, which makes the "audited suppressions vs scoped
gate" decision more urgent, not less. Do not DECIDE the question — record the
current facts and leave the decision to the owner. Same line count.

**Verify**: `wc -l docs/specs/completion.md` unchanged; the text names the
number you measured.

### Step 5: Fix the ledger-glob overstatement

In `docs/binding-a-framework.md` (~:60-62): state there is one ledger today
(`swiftgen/testdata/swiftfixture.ledger.json`), that the per-module pattern
is one ledger per selected module, and name the command that produces one
(see `swiftgo ledger` usage via `go run ./cmd/swiftgo ledger`).

**Verify**: `grep -n 'swiftfixture.ledger.json' docs/binding-a-framework.md` → ≥1.

## Test plan

Documentation-only; the verifications above are the tests. Additionally run
`go build ./...` once to prove no code was touched accidentally.

## Done criteria

- [x] No living doc cites `internal/objcblock` as present-tense evidence (the
      READ-tag path is gone from roadmap:78 and callbacks.md:89). CORRECTED
      2026-08-21 from `grep -rn 'internal/objcblock' docs/` → 0, which is
      self-defeating — see Step 1's Verify note.
- [ ] `grep -ln 'specs/completion.md' docs/NEXT*.md` → empty
- [ ] README lists all five subcommands and gen shows `-macos` as required
- [ ] `wc -l` unchanged for every edited file under `docs/specs/`
- [ ] `git status` shows only in-scope files (plus the pre-existing five)
- [ ] `plans/README.md` updated

## STOP conditions

- A cited replacement line range in `swiftgen/objcblock.go` doesn't actually
  support the sentence — report; never cite a range you haven't read
  (repo rule: verify cited offsets, not content).
- Preserving line count would force deleting information from a spec line —
  report the specific line; do not truncate meaning to fit.
- You cannot tell whether a `docs/specs` local modification is the owner's
  in-flight work or your own — stop and diff before touching that file.

## Maintenance notes

- Consider (deferred, not this plan) a lint that fails when a living doc
  cites a path absent from `git ls-files` — it would have caught items 1 & 5.
- The README command block will drift again (`cmd/swiftgo/main.go` changes
  often); plan 002's owner may want a usage-string test later.
