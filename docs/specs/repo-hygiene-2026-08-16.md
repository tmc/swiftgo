# Repository hygiene: machine-local config, historical scope, ledger headline

Date: 2026-08-16. Branch: `main-pi-session`. Tip read: `b36f200`.

Bookkeeping only. No capability was added or changed while writing this record.
No history was rewritten; other work is based on `08389c2`.

## 1. `.mcp.json` was tracked despite being excluded

`.mcp.json` was tracked in the working tree. [PROVED: `git ls-files | grep mcp`
printed `.mcp.json`.] It is also listed in `.git/info/exclude`.
[PROVED: `git check-ignore -v .mcp.json` printed
`.git/info/exclude:11:.mcp.json`.]

Its whole content is one local MCP server invocation carrying three absolute
`/Users/tmc/...` paths — a `mcpspy` executable, a log file under `~/tmp`, and
an `axmcp` executable. [READ: `.mcp.json`.]

**Decision: untrack it rather than generalize it.** Generalizing would mean
inventing relative or `$HOME`-based paths for two binaries that are not built
by this module and are not part of the product; the file would then be a
tracked configuration that no build, test, or gate reads, and that no
contributor other than this machine's owner can satisfy. The recorded intent —
the `.git/info/exclude` entry — already says the file is machine-local. Honour
it.

Applied: `git rm --cached .mcp.json`. The file stays on disk and, because of
the exclude entry, does not reappear as untracked. [PROVED: after the command,
`git status --short` shows `D  .mcp.json` and no untracked `.mcp.json`, and
`ls -l .mcp.json` still lists the file.]

## 2. Historical scope in `08389c2`

Commit `08389c2` ("swiftclosure: call Swift closure parameters") also carried
files unrelated to that subject:

| path | lines added |
| --- | --- |
| `.claude/workflows/roadmap-b0.js` | 204 |
| `.claude/workflows/roadmap-complete.js` | 1000 |
| `.mcp.json` | 14 |
| `internal/nlmaudit/nlmaudit.sh` | 362 |
| `internal/nlmaudit/questions/code-execution.txt@08389c297fab` | 22 |
| `internal/nlmaudit/questions/code-vs-spec.txt@08389c297fab` | 26 |
| `internal/nlmaudit/questions/spec-vs-swift.txt@08389c297fab` | 23 |

[PROVED: `git show --stat --oneline 08389c2`.]

Every one of these is matched by `.git/info/exclude` (`.claude/`,
`internal/nlmaudit/`, `.mcp.json`), so the commit was produced by a staging
command that overrode the exclude list — `git add -A` or `git add -f` over a
wide path. **This was not intended by the commit's subject.** It is recorded
here as a scope defect, not retroactively justified.

The `.claude/workflows/*.js` and nlmaudit files remain tracked, but nlmaudit is no longer at the path the table above records: it moved to `attic/packages/nlmaudit/**` at `cd064d2`+`287efa6`, so the `internal/nlmaudit/` line in `.git/info/exclude` now excludes nothing. [CORRECTED 2026-09-10: the table is a record of `08389c2` and is still exact there; only this present-tense sentence had rotted.]
They are left in place deliberately: removing them is a separate decision about
whether agent tooling belongs in the product tree, they carry no absolute
home paths of the kind `.mcp.json` did, and untracking them now would touch
files outside this slice. This paragraph is the disclosure that they entered
the tree by accident and are tolerated, not endorsed.

## 3. Ledger headline

`swiftgen/testdata/swiftfixture.ledger.json`, decoded out of each commit rather
than retyped:

| at | total | accepted | refused | distinct refusal reasons |
| --- | --- | --- | --- | --- |
| `c34e274` (B3e) | 332 | 146 | 186 | 53 |
| `08389c2` (C1a) | 337 | 149 | 188 | 54 |
| `b36f200` (tip) | **337** | **149** | **188** | **54** |

[PROVED: `git show <rev>:swiftgen/testdata/swiftfixture.ledger.json` piped to a
`json.load` that counts `declarations[].verdict` and reads `total` and
`len(reason_histogram)`, this session. The tip figure is read from `b36f200`.]

Handoffs quoting **332/146** are quoting `c34e274`, three commits stale. The
current committed figure is **337/149/188/54 at `b36f200`**.

Survey of `docs/specs/*.md` for prose stating a terminal denominator:

- `b3-status-2026-08-15.md:29-47` is the only file that names a "terminal
  figure". Its numbers (300/114 at `6ffae6c`, 317/130/187/49 at `515146a`,
  326/141/185/52 at `3411e88`) are each correct **for the commit they name**,
  and the record is explicitly scoped to the B3 tip `3411e88`. Its unqualified
  phrasing is what later handoffs cribbed, so a superseding pointer was added
  there; see "Changed expectations".
- `b3e-variadic-2026-08-15.md:202-203` (326→332, 141→146) and
  `c1a-outbound-closure-2026-08-15.md:162` (332→337) are per-slice before/after
  pairs, correct for their own slices. Unchanged.
- `compat-carryover-2026-08-14.md:219`, `b0-fixture-ledger-2026-08-14.md:86`,
  `b2-aggregate-lowering-2026-08-15.md:26`, `g0-census-2026-08-13.md:63-65` are
  frozen historical censuses, each naming its own freeze. Unchanged.

[READ: those files.] No other prose in `docs/specs/*.md` states a terminal
denominator.

## Changed expectations

- `docs/specs/b3-status-2026-08-15.md` §2: no line was deleted and no existing
  number was altered. A superseding note was appended stating that the section
  is terminal **for B3 only** and that the current committed figure is
  337/149/188/54 at `b36f200`. The B3 table and the 326/141/185/52 sentence
  stand as written.
- `docs/specs/b3-status-2026-08-15.md:49` asserted "No prose in
  `docs/specs/*.md` states a stale terminal denominator." That assertion was
  true when written and is still true of the files themselves (§3 above
  re-verified it at this tip); it is left unchanged.
