# speclint errata — 2026-08-25 (instruments 98711CB8)

First full speclint run at HEAD (569bf97-lineage): 155 citations in
docs/specs/*.md, 122 resolved, 7 hard failures. Every failure verified
by reading before listing here. Append-only: the superseded lines below
remain in their files; this record names them.

## Dead paths (6)

1. `docs/specs/beeline-2026-08-15.md:77,86` — cites
   `bridge_views.gen.swift` at a flat path; the file now lives only under
   per-product subdirs of the sibling (`quicklook/internal/swift/Sources/`,
   `translation/...`). The flat path no longer exists anywhere.
2. `docs/specs/beeline-2026-08-15.md:803` — `../swiftui/webview.go:11`;
   webview.go exists but line 11 is not the cited content (file rewritten).
3. `docs/specs/concurrency.md:194` — `ExecutorImpl.swift:48`; file deleted.
4. `docs/specs/executor-donation-2026-08-07.md:92,95` —
   `CFExecutor.swift:68`, `DispatchExecutor.swift:28`; both deleted with
   the executor-donation probe family.

## Past EOF (3)

5. `docs/specs/effort-model-2026-08-20.md:432,509` — cites
   `swiftcall/shape.go:115` and `:802`; the file is now 108 lines. Both
   citations predate a truncation/refactor of shape.go.
6. `docs/specs/swiftui-empty-leaf-footprint-2026-08-23.md:71` — cites
   `swiftui/hstack_darwin_arm64.go:71` for "Spacer size = 9"; file is now
   69 lines and the claim lives at :43 (analyzer independently found this
   same rot).

## Advisory (2, not failures)

- `c1a-outbound-closure-2026-08-15.md:159` quote drift ±5 lines
  (`swiftinterface/corpus_test.go:820`)
- `u1-zstack-preregistration-2026-08-23.md:43` quote drift
  (`swiftui_darwin_arm64.go:502`)

## Note on counts vs analyzer's spike

Analyzer reported 1786 citations / 226 specs / 39 dead + 4 past-EOF from
their worktree run; my run reports 155 / ~40 specs / 6 dead + 3 past-EOF.
The gap is scope: my regex requires backticked `path:line` citations and
my corpus is docs/specs/*.md at today's HEAD (specs have landed/pruned
since the spike). Directionally identical; per-citation lists above are
the authoritative output of THIS tool version.

---

## BAND — 2026-08-25, on landing to fin/speclint. Findings VERBATIM above, unedited.

This record is landed from rescued commit `764b5c5` (tag
`rescued/speclint-764b5c5`). Its seven per-citation findings are preserved
above exactly as written and are NOT superseded — they were produced by hand
verification and re-confirm today. One claim in its closing section is.

**SUPERSEDED: the closing "Note on counts vs analyzer's spike", specifically
"Directionally identical" (line 44, re-derived with `grep -n 'Directionally
identical'`).** The two populations are not directionally identical. Measured
on the same corpus at the same moment, this tool saw 155 citations and 9
problems where the canonical tool saw 1787 and 464 — 8.7% of the population
and 1.9% of the problems. The classes this tool's regex could not express
(bare-name, external) are not a smaller sample of the same thing; they are
absent. See `docs/specs/speclint-reconciliation-2026-08-25.md`, which is the
author's own retraction, and `docs/specs/speclint-landing-2026-08-25.md`.

**CONFIRMED and newly significant.** Five of the seven hard failures above are
invisible to the canonical tool's graded classes. Re-run today, they land in
the UNGRADED `bare-name` bucket, because each is cited without a directory:

    docs/specs/concurrency.md:194            bare-name: ExecutorImpl.swift:48
    docs/specs/effort-model-2026-08-20.md:432 bare-name: shape.go:115
    docs/specs/effort-model-2026-08-20.md:509 bare-name: shape.go:802
    docs/specs/executor-donation-2026-08-07.md:92 bare-name: CFExecutor.swift:68
    docs/specs/executor-donation-2026-08-07.md:95 bare-name: DispatchExecutor.swift:28

`swiftcall/shape.go` is 107 lines today, so `:115` and `:802` are real past-EOF
rot. This record is therefore the WITNESS that the bare-name class is not
merely ungradeable — it CONTAINS CONFIRMED ROT that no graded class reports.
Any future statement that "the bare-name class is unadjudicated" must carry
that: unadjudicated is not the same as clean, and here it is known not to be.
