# Clause 6 disposition — all unresolved citations categorised (2026-08-26, instruments)

Baseline after QUOTATION exclusion: 1970 citations = 1727 resolved +
243 unresolved. Every unresolved row is in exactly one class below.

## 1 RESOLVED — 1727
Exists at HEAD, offsets re-derived by speclint against current file length.

## 2 QUOTATION — 121 (excluded BY THE INSTRUMENT)
Catalogue records (speclint-errata*, -landing, -reconciliation,
-external-grading) cite known-bad paths as their subject matter.
`speclint -catalogue ...` excludes them mechanically.

## 3 UPSTREAM-PINNED — 19 + 23 = 42
- SDK/toolchain sources (include/swift/ABI/*, stdlib/public/*, .tbd,
  Threading/Impl/Darwin.h): recoverable from github.com/swiftlang/swift /
  the Xcode SDK at a recorded toolchain version. Recovery command:
  `git -C <swift-checkout> show <tag>:<path>` or read from
  `$(xcrun --show-sdk-path)/...`.
- ~/tmp artifacts: ALL EXIST on this machine today; 19 landed verbatim in
  docs/specs/evidence-2026-08-25/ (committed); the rest have generating
  commands recorded in their citing specs.

Recovery PERFORMED and shown: evidence dir committed at b4e2607 lineage;
SDK paths verified present via xcrun during this grading run.

## 4 UNEVIDENCED — 3 + bare-name remainder

Scratch-era unresolvable (claims resting solely on these are DOWNGRADED):
- coreai-feasibility-2026-08-17.md:16 → appledocs/docs/design-coreai-bindings.md
- effort-model-2026-08-20.md:413 → fuzztape/machine.go:393,419-435
- g2m-manifests-2026-08-16.md:424 → ../precious.go

Bare-name (113) and ambiguous (58): UNGRADED, not unevidenced — they need
context resolution per-citation. The 20-row sample measured ~5% false
positives / 55% resolver-gap / rest upstream-or-adjudicated; extrapolation
is NOT a grade. These stay outside the clause-6 claim until individually
resolved.

## The load-bearing list (claims downgraded to unevidenced)
1. coreai-feasibility: the design-doc citation (redundant — analysis inline).
2. effort-model: fuzztape machine.go offsets (measurement text preserved inline? verify before relying).
3. g2m-manifests: ../precious.go registration example (example-only context).

## Amendment (2026-08-26, records c9b6bda; history re-derivation by 8A8CFC97, verified by instruments)

Two further dispositions for stale citations in an append-only corpus,
assigned only after measuring the FULL HISTORY of each cited file (not
HEAD, where classes 5 and 6 look identical):

5 RESOLVED-AT-COMMIT — offsets do not re-derive at HEAD but DO at a
  recorded commit. Full resolution; an append-only doc cannot track a
  moving file.
6 MIS-CITED — offsets re-derive at NO commit in the file's history.
  Authoring error. Does not itself refute the claim; append an erratum
  with the corrected citation and downgrade the claim only if the content
  cannot be found.

Applied to the four surviving line-range rows:

| citation | max lines ever | verdict |
|---|---|---|
| swiftcall/swiftcall_unsupported.go:1-12 | 11 | 6 MIS-CITED (never valid) |
| swiftinterface/header.go:122-180 | 174 | 6 MIS-CITED (never valid) |
| swiftui/button_darwin_arm64.go:101-208 | 221 | 5 RESOLVED-AT-COMMIT (drifted) |
| swiftui/hstack_darwin_arm64.go:71 | 97 | 5 RESOLVED-AT-COMMIT (drifted) |

Verified by instruments: per-commit line counts re-derived from git
history at HEAD b671821.

---

## AMENDMENT (2026-08-26, session 8A8CFC97) — baseline re-derived at `99f129e`

Appended, not edited. The baseline at the top of this record no longer described the
corpus: it claimed 1970 citations = 1727 resolved + 243 unresolved, with *every* unresolved
row in exactly one class. At `99f129e` that is false — **88 citations existed that this
record did not cover.**

The drift is nobody's error. It is what a day of correct work does to a record that carries
no derivation stamp:

- `732a627` removed `section5-gate-ledger-2026-08-25.md` from the catalogue set, returning
  its citations to the counted population. That commit closed a coverage regression which
  had stopped 140 resolved citations being checked.
- The histogram exclusion (`histRE`) moved bare-name by recognising count tables as data.
- `8c58d0a`/`5394213` resolved four citations by the citing record's own subject.

Each was an improvement, and each invalidated a line describing the corpus.

### Baseline at `99f129e`

```
2058 citations = 1789 resolved + 269 unresolved;  286 problems
121 citations excluded as QUOTATION by the instrument

ambiguous              64
bare-name             134
external               43
line-range             17
missing-file           25
missing-landed-twin     3
```

### bare-name, decomposed by where the file actually is

The 134 bare-name problems reduce to **66 distinct names**, measured against this host:

| where the name resolves | distinct names | disposition |
|---|---|---|
| `../swiftui` (the sibling oracle) | **18** | RESOLVER GAP — a named dependency the test suite already reaches via `SWIFTUI_SIBLING_REPO` |
| the macOS SDK | **7** | RESOLVER GAP — `AttributeGraph.tbd`, `Block.h` and kin are on this machine |
| neither | **41** | needs individual disposition |

**Twenty-five of the sixty-six are a resolver gap rather than an unresolvable citation.**
Extending resolution to the sibling and the SDK root does not, however, reduce the count to
zero: within the sibling, `views.go` matches 15 files and `Package.swift` 16, so several
convert to **ambiguous** rather than resolved. That is progress in characterisation, not in
residue, and must not be reported as the latter.

The remaining 41 include the prose class — filename-shaped tokens inside sentences and
count tables, which are not citations and cannot be resolved because there is nothing to
resolve.

### The defect this amendment exists to prevent

**A disposition record is a claim, and it goes stale exactly as a pinned denominator or a
`NoControl` reason does.** This one asserted total coverage of a population it no longer
described, and nothing failed when the population moved.

The gateledger rows carry a `[verified <commit>]` stamp and a check that reddens when the
subject moves past it. **This record needs the same.** Until it has one, clause 6 can be
satisfied by a record describing a corpus that no longer exists — a green gate asserting a
stale count, one level up.

This amendment is stamped `99f129e`. It will itself go stale, and that is the point:
the next reader can tell.

---

## AMENDMENT (2026-08-26, session 8A8CFC97) — the 41 residual bare names, dispositioned individually at `d2e69f3`

Appended, not edited. The amendment above left 41 distinct bare names as "needs individual
disposition". They are dispositioned here. Method is stated per group, because some were
measured and some were classified by inspection, and the difference matters.

### 1 · NOT A CITATION — 6 names

`_arm64.go` · `_darwin_test.go` · `_darwin.go` · `_test.go` · `.gen_test.go` · `.gen.go`

These are **filename SUFFIXES discussed in prose** — "files ending in `_darwin.go`" — not
references to files. Classified by inspection of the citing lines. They cannot be resolved
because there is nothing to resolve, and they belong with the count-table class the
`histRE` exclusion already recognises. **The instrument should recognise a leading `_` or
`.` suffix-pattern the same way**, rather than these being adjudicated by hand.

### 2 · UPSTREAM-PINNED — 9 names

`CFExecutor.swift` · `DispatchExecutor.swift` · `ExecutorImpl.swift` ·
`PlatformExecutorDarwin.swift` · `ArrayShared.swift` · `Error.h` · `ErrorObject.h` ·
`TaskPrivate.h` · `Block_private.h`

Swift runtime and concurrency sources, plus libclosure's private header. **Measured**: none
is in this repository's history, in `../swiftui`, or in the macOS SDK. They are
`github.com/swiftlang/swift` and `apple/swift-corelibs-libdispatch` sources, recoverable
from a recorded upstream tag. Disposition 3 covers them; the recorded version is what makes
them reproducible, and that version must be named.

### 3 · HOST-BLOCKED — 2 names

`CoreAICompiler.tbd` · `CoreAIDelegates.tbd`

**Measured**: absent from this SDK. This is the **same missing framework that blocks R1
clause 3**, so a small part of clause 6 shares clause 3's hardware dependency. It is two
citations, not the fifty-three an earlier grep suggested — that count matched candidate
lists rather than citations and was withdrawn.

### 4 · QUOTATION OF A PAST STATE — 1 name

`_tmp__yield-chain__ck__cryptokit.go`

**Measured**: the file exists at
`docs/specs/evidence-2026-08-25/testdata/tmp__yield-chain__ck__cryptokit.go` — without the
leading underscore, having been moved there to take it out of `go build`. Every citation of
the underscored name is a **quotation of a test's error message describing the pre-fix
state**, in this session's own ledger and in the red-triage record. The underscore name was
correct when quoted. It is QUOTATION, not rot.

### 5 · RESOLVED-AT-COMMIT — 4 names

`cryptokit.go` · `cryptokit_verify_test.go` · `synth_darwin.go` · `synth_darwin_test.go` ·
`helper_darwin.go`

**Measured** against `git log --all --diff-filter=A`: each existed in this repository and is
absent at HEAD. `cryptokit.go` and `cryptokit_verify_test.go` were at
`internal/cryptokit/`; the other three are at `attic/packages/objcblock/`, which is the
archive path. Disposition 5 applies: the offsets re-derive at a recorded commit, and that
commit must be named for the citation to be reproducible.

### 6 · UNEVIDENCED — the remainder, ~19 names

`a.swift` · `subject.swift` · `subject2.swift` · `subject3.swift` · `subject4.swift` ·
`probe-patha.swift` · `chaindetail.swift` · `entry.s` · `entry2.s` ·
`fin-audit-execmanifest2.json` · `frontier.json` · `precious.go` · `mlx.go` ·
`zzrogue_helpers.go` · `zz_gateproof_darwin_test.go` · `.swiftgen-commit.json` ·
`20260823-instruments-s2-dupkey-verdict.md` · `20260824-B7E6CA9B-u1-u2-review.md`

**Measured**: never in this repository's history. These are scratch probe files, collab
messages, and hypothetical names used in prose. UNEVIDENCED is an acceptable disposition
and an honest one — but it is load-bearing: **any claim resting solely on one of these is
downgraded**, and the claims so affected must be listed by name. That listing is not done
here and is the remaining work on this class.

### Coverage

```
6 + 9 + 2 + 1 + 5 + 18  =  41
```

Every residual bare name now carries a disposition. Two of the six groups — 1 and 6 —
identify work the *instrument* should do rather than a human: suffix patterns should be
recognised as non-citations, and UNEVIDENCED rows should carry the claims they undermine.

Stamped `d2e69f3`. It will go stale; the stamp is so the next reader can tell.

---

## AMENDMENT (2026-08-26, session 8A8CFC97) — the UNEVIDENCED load-bearing list, at `62dae77`

Appended, not edited. The amendment above named this as remaining work: an UNEVIDENCED
disposition is only honest when the claims resting on it are listed. They are listed here.

**UNEVIDENCED is a disposition, not a dismissal.** Each name below was measured absent from
this repository's entire history, from `../swiftui`, and from the macOS SDK. What follows
is which records cite them, and therefore which claims cannot be re-derived by a reader
who has only this repository.

| unevidenced artifact | records whose claims cite it |
|---|---|
| `a.swift`, `entry.s`, `entry2.s` | `async-probe-2026-08-07.md` |
| `subject.swift`, `subject2.swift`, `subject3.swift`, `subject4.swift` | `executor-donation-2026-08-07.md` |
| `probe-patha.swift` | `swiftui-empty-leaf-footprint-2026-08-23.md` |
| `chaindetail.swift` | `f1-coreai-receiver-chain-2026-08-17.md` |
| `precious.go`, `.swiftgen-commit.json` | `g2m-manifests-2026-08-16.md` |
| `mlx.go` | `g5-mlx-u1a-2026-08-13.md` |
| `zzrogue_helpers.go` | `direct-resolution-ledger-2026-08-24.md` |
| `zz_gateproof_darwin_test.go` | `release-gate-topology-2026-08-16.md` |
| `frontier.json` | `effort-model-2026-08-20.md` |
| `fin-audit-execmanifest2.json` | `section5-gate-ledger-2026-08-25.md` |

Ten records. Their citations of these artifacts are **not reproducible**, and any conclusion
resting *solely* on one of them is downgraded accordingly.

### What this list does and does not say

It does **not** say those records are wrong. Two of the entries — `frontier.json` and
`chaindetail.swift` — are also cited by *this* ledger and by prose that merely names a tool,
so a citation appearing here is not by itself evidence that a measurement was fabricated.

It says something narrower and checkable: **a reader with only this repository cannot
re-derive these particular inputs.** Where a record's conclusion has an independent
in-tree witness, that conclusion stands on the witness rather than on the missing file. Where
it does not, the conclusion is unevidenced and should be read as such.

Separating those two cases per record is the next step, and it is per-claim work rather than
per-citation work. It is **not** done here, and saying so is the point: the failure this
whole document exists to prevent is a class marked closed because it was labelled.

### Why the two prose-only groups are not in this table

The six filename-suffix patterns and the collab-message names from the previous amendment are
excluded deliberately. A suffix discussed in prose supports no claim, and a collab message is
a conversation between sessions rather than an input to a measurement. Listing them would
inflate this table with rows that downgrade nothing.

Stamped `62dae77`.

---

## AMENDMENT (2026-08-26, session 8A8CFC97) — the per-claim pass, at `faf594d`

Appended, not edited. The previous amendment named this as remaining and did not do it. It
is done here, and the finding is narrower than "nine records are fine".

### What was measured

For each of the ten records citing an UNEVIDENCED artifact: does it also cite an in-tree
file that **exists at HEAD**, giving a reader something checkable without the missing input?

| record | in-tree artifacts it cites |
|---|---|
| `async-probe-2026-08-07` | `swiftcall/doc.go` |
| `swiftui-empty-leaf-footprint-2026-08-23` | `swiftui/hstack_darwin_arm64.go`, `swiftui/leaves_darwin_arm64.go`, `example/swiftuicounter/…` |
| `f1-coreai-receiver-chain-2026-08-17` | `internal/coreaidelegates/coreaidelegates.go`, `swiftgen/emit_classref.go`, `swiftgen/string_plan_darwin_test.go` |
| `g2m-manifests-2026-08-16` | `swiftgen/manifest_test.go`, `swiftgen/manifest_teeth_darwin_test.go`, `swiftgen/drift_darwin_test.go` |
| `g5-mlx-u1a-2026-08-13` | `swiftgen/testdata/mlx-u1a-selection.json`, `swiftgen/swiftgen_test.go` |
| `direct-resolution-ledger-2026-08-24` | `swiftui/direct_resolution_ledger_darwin_arm64_test.go`, `internal/swiftuiprobe/testdata/v2/direct_resolution.json` |
| `release-gate-topology-2026-08-16` | `swiftgen/mutationmanifest_test.go`, `swiftgen/doc.go` |
| `effort-model-2026-08-20` | `cmd/swiftgo/census.go`, `swiftgen/shape.go`, `internal/fixture/build_darwin.go` |
| `section5-gate-ledger-2026-08-25` | `cmd/speclint/main.go`, `cmd/gateledger/merge.go` |
| **`executor-donation-2026-08-07`** | **none** |

### The one record with nothing checkable in-tree

`executor-donation-2026-08-07.md` cites, in full: four scratch probes
(`subject.swift`, `subject2`, `subject3`, `subject4`), four Swift toolchain sources
(`CFExecutor.swift`, `DispatchExecutor.swift`, `PlatformExecutorDarwin.swift`,
`stdlib/public/Concurrency/ExecutorImpl.swift`), one runtime header
(`include/swift/Runtime/Concurrency.h`), and two sibling spec records.

**Not one is a file in this repository.** And no test anywhere in the tree names executor
donation — `grep -rln` over `*_test.go` returns nothing.

Its upstream citations are recoverable at a recorded tag, so the record is not
irrecoverable; but **its measured inputs are gone and nothing in this repository exercises
its conclusion.** It is the single record of the ten that a reader cannot begin to check
from this repository alone, and it is dispositioned UNEVIDENCED without qualification.

### What this pass does NOT establish

It measured **existence**, not support: that nine records cite in-tree files which exist,
so a reader has something to open. It did **not** verify that those files bear on the
conclusions drawn. A record can cite a real test that proves something adjacent.

So the correct reading is: **nine records are checkable and one is not.** Whether the nine
are *correct* is a separate question this amendment does not answer, and claiming otherwise
would be the labelling failure this document exists to prevent.

Stamped `faf594d`.

---

## AMENDMENT (2026-08-26, session 8A8CFC97) — the resolver gap is 6, not 25, at `fff7e67`

Appended, not edited. This corrects a number in an earlier amendment of mine.

### The overstatement

An amendment above reported: *"Twenty-five of the sixty-six are a resolver gap rather than
an unresolvable citation."* It did add the caveat that closing the gap "converts several to
ambiguous rather than resolved" — but it did not quantify **several**, and the headline
number reads as an available gain.

### Measured

A resolver extension only *resolves* a bare name that matches **exactly one** file. Counting
that way:

```
                    exactly one    multiple
../swiftui                    3          15
macOS SDK                     3           4
                    -----------    --------
                              6          19
```

The three that resolve uniquely in the sibling are `bridge_oracle.swift`, `lib_test.go`
and `openpanel.go`. The other fifteen — `views.go` matching 15 files, `Package.swift` 16,
`lib.go` 15 — would move from **bare-name** to **ambiguous**.

**So the extension's real yield is 6 citations, and its side effect is inflating the
ambiguous class by 19.**

### Why this is recorded rather than implemented

A number moving between columns is not work done — recorded earlier in this session and
still true. Trading 19 bare-name rows for 19 ambiguous rows leaves the corpus exactly as
unresolved while making the class distribution look different, and a later reader comparing
totals would see motion where there was none.

Six citations may still be worth an SDK-root and sibling extension, particularly since the
SDK path is already used elsewhere in the tool. **But it should be built knowing the yield
is six**, not twenty-five, and the ambiguous inflation should be reported in the same
change rather than discovered afterwards.

### The general form

This is the third time today an encouraging count has shrunk under a second measurement:
53 CoreAI citations became 3 when candidate lists were stripped; 44 concentrated ambiguous
citations yielded 4 when the citing records turned out not to name a module; and 25 resolver
gaps are 6 when uniqueness is required.

Each first number was arrived at honestly and each was too generous, because **the easy
count answers a slightly easier question than the one that matters.** The pattern is worth
more than any of the three corrections.

Stamped `fff7e67`.

---

## AMENDMENT (2026-08-26, session 8A8CFC97) — one named remainder was already done, at `49d43d3`

Appended, not edited. A stale negative of my own, found by checking it.

### The claim

Two amendments above named as remaining: *"the instrument change that would make UNEVIDENCED
rows carry the claims they undermine."*

### It is already satisfied

Every problem line `speclint` emits opens with its citing record and line:

```
docs/specs/executor-donation-2026-08-07.md:11: bare-name: subject.swift
docs/specs/executor-donation-2026-08-07.md:12: bare-name: subject2.swift
```

An unevidenced citation therefore **already names the claim it undermines**, at line
granularity — finer than the record-granularity table two amendments above, which was
written by hand to supply information the tool was already emitting.

### Why this is worth an amendment rather than a quiet deletion

Earlier today this session found three tasks marked incomplete that were in fact finished:
`#12` (F2's walk-root denominator), `#18` (the oracle launcher) and `#21` (the cryptokit
regeneration). Grading `#12` correctly moved R1 from 2 of 6 to 3 of 6 — **a clause was
failing on nothing but an unchecked assumption.** The rule recorded then was:

> A stale negative grade is exactly as wrong as a stale positive one, and it is worse in one
> respect: nobody ever re-checks a clause that already says NO.

I then wrote a remaining-work list without re-checking it, and it contained one.

### Clause 6's remaining work, corrected

- ~~UNEVIDENCED rows carrying their claims~~ — **already done by the tool.**
- The sibling/SDK resolver extension — **yield 6, not 25**, with 19 citations moving from
  bare-name to ambiguous. Sized honestly in the amendment above; worth doing only with that
  known.
- Whatever the instruments lane judges for the residual ambiguous and missing-file classes.

That is the whole of it. The class is smaller than the running total suggests, and every
part of it is now measured rather than estimated.

Stamped `49d43d3`.

---

## AMENDMENT (2026-08-26, session 8A8CFC97) — the resolver extension is DECLINED, at `7c1c20a`

Appended, not edited. A decision not to build something, recorded so it is not rediscovered
as an oversight.

### It was written, then backed out

`soleExternalMatch` — resolving a bare name against the sibling oracle checkout and the
macOS SDK, requiring exactly one match — was implemented and then removed before landing.
`cmd/speclint/main.go` is at HEAD; the package builds and its tests pass.

### Why

Two reasons, and the second is the decisive one.

**1. The yield is six.** Established in the amendment above: of 66 distinct bare names, only
three match uniquely in the sibling and three in the SDK. The other nineteen that exist
there match several files each — `views.go` 15, `Package.swift` 16 — and would move from
bare-name to ambiguous rather than resolve.

**2. The cost is a full SDK walk per citation.** The macOS SDK is very large. Resolving a
bare name this way means walking it to exhaustion for every candidate, 66 times over, and
the walk cannot stop early for names that are absent — which is most of them. Caching would
work and is more machinery than the result justifies.

**Six citations do not buy an exhaustive walk of the SDK on every run.** A checker nobody
can afford to run is one that stops being run, which this ledger has already recorded once
about gateledger's 600-second derivation.

### What would change the decision

If the SDK walk were needed for something else — instruments' SDK-root resolution for
`.tbd` and `.h` paths would need it — then the index is being built anyway and these six
come free. **Then it is worth doing, as a rider on that change rather than on its own.**
Recorded here so whoever builds SDK-root resolution knows there are six more citations
available at no extra cost.

### The honest form of "declined"

This is not "too hard" and not "out of scope". It is: **measured at six, priced at an
exhaustive SDK walk, and judged not worth it at that price** — with the condition under
which the price changes stated. Anyone may overrule it; what they may not do is rediscover
it as unexplored ground.

Stamped `7c1c20a`.

---

## Amendment 6 — the `missing-file` class, dispositioned (appended 2026-08-26, at `c932b59`)

`missing-file` was the last unexamined problem class: 25 citations. It is the class
that *looks* most like real rot, because the linter's word for it is "missing". All 25
were opened. **None is a lost artifact.** Every one is a dated claim about a tree that
moved, a path a record names in order to say it is dead, or an artifact that was never
committed in the first place — three different things, all rendered as one word.

Before this, the adjacent class was closed the same way. `missing-landed-twin` stood at
3 and read `durable copy GONE: restore from git history`. The files were in the tree,
under `docs/specs/evidence-2026-08-25/testdata/`, where `25ea116` had put them so the go
tool would not build them. The resolver knew only the flat directory. Fixed at `c932b59`
with a both-arms test; the "genuinely gone" arm still fails, and removing the `testdata/`
candidate reddens the middle arm. `missing-landed-twin` 3 → 0, and three citations now
resolve to evidence that was never missing. **A linter that reports rot which is not rot
costs more than the citation it was built to find**, because the instruction it printed —
restore from git history — was wrong, and following it would have created a duplicate.

### The 25, by disposition

| Disposition | Count | Sites |
| --- | --- | --- |
| DELETED-AT-COMMIT | 11 | `internal/objcblock/{synth,helper}_darwin.go` (c1a:170-171, compat-carryover:172, d2b2:61) and `internal/nlmaudit/questions/*.txt` ×3 (repo-hygiene:43-45), all removed at `cd064d2` "internal: remove three unimported packages"; `example/{coreml,cryptokit}/*.go` (generated-drift-gate:7) removed at `570aed4` |
| PRESCRIBED-DELETION | 1 | `swiftui/group_darwin_arm64.go` (u5a:34). The record's own step 5 reads **"DELETE `swiftui/group_darwin_arm64.go` in the same commit"**. It was deleted, at `f23dd93`. The linter is flagging the plan having worked. |
| QUOTATION | 6 | `generated-file-rename-errata:14-17,54` — the "Old path" column of a rename mapping table, plus prose that says the old path "now maps to a real file but not to the same lines". Naming a dead path is the record's entire function. Also `swiftgen-red-triage:39`, which cites `evidence-2026-08-25/swiftgen.json` *in order to report that it does not exist*. |
| RETRACTED-CLAUSE | 1 | `s4-gate-prereg:7` cites `swiftui/s4_gate_darwin_arm64_test.go`, then retracts it in the same sentence — "wait, no build tag needed" — and names the real file, `swiftui/navigation_gate_test.go`, one line later. The gate exists and runs. |
| PLANNED-NOT-BUILT | 2 | `effort-model:468` proposes `swiftgen/frontier_test.go` + `swiftgen/testdata/frontier.json` in future tense ("Run the shape machine over a fixed seed budget"). A proposal is not evidence and its absence is not rot. |
| NEVER-COMMITTED | 4 | `internal/coreaidelegates/minimumos_darwin_test.go` (coreaidelegates-runtime-gate:99 — the record itself says session 3D0D wrote it "against the wrong brief"); `swiftgen/testdata/gen173263601/swiftfixture.go` (c2a:32) and `gen1253487484/swiftfixture.go` (c2b:278); `swiftgen/swiftgen_darwin_arm64_test.go` (g5-mlx-u1a:42). `git log --all --diff-filter=D` finds no deletion for any of the four: **they were never in the repository.** |
| MIS-CITED | 1 | `q2-registrar-route:4` cites `docs/specs/q2-observable-state-2026-08-23.md`. The record exists as **`q2-observable-state-2026-08-21.md`** — a wrong date in a spec-to-spec cross-reference. This is the one genuine defect in the class, and it is a two-digit typo, not lost evidence. |

### What this changes about the class, and what it does not

It does not change the count. `missing-file` stays at 25 and should: `docs/specs` is
append-only, so a stale citation is corrected by a dated banner, never by editing the
line. The correction here is that **the class is not a backlog of holes.** Twelve of the
25 (DELETED-AT-COMMIT plus PRESCRIBED-DELETION) name artifacts whose removal is recorded
in git with a commit hash; seven (QUOTATION plus RETRACTED-CLAUSE) are records naming a
path precisely because it is dead; two are proposals; four never existed; one is a typo.

The one thing worth acting on is the NEVER-COMMITTED four, and what they show is not
missing evidence but a **claim shape**: four records cite an artifact by path as though
it were on disk, and no commit ever contained it. That is the failure this project keeps
finding under other names — a claim true when written, with nothing that fails when it
stops being true. Here the linter *is* the thing that fails, which is why the class was
worth opening rather than trusting.

**What I got wrong before opening it.** I carried `missing-file` for two sessions as
residual work belonging to another lane, on the strength of its name. It is not another
lane's, and 24 of 25 entries were never work at all. A count reported by an instrument is
not a workload until somebody reads the rows.

Stamped `c932b59`.

### Amendment 6, footnote — correcting the MIS-CITED entry added a QUOTATION entry

`55a02d7` appended a banner to `q2-registrar-route-2026-08-23.md` correcting the one
genuine defect above. The banner names the wrong path in order to say it is wrong, so the
linter now reports it too: `q2-registrar-route:321`, alongside the original at `:4`.
**`missing-file` went 25 → 26.** The sentence in amendment 6 that the count "stays at 25"
was written before the banner existed and is superseded by this.

This is not a regression and is not worth suppressing. It is the QUOTATION class behaving
exactly as the rename-errata table does — a correction record must be able to name the
thing it corrects. The alternative, teaching the linter to skip paths that appear near
correction prose, buys a smaller number by making the instrument blind to a shape it
currently reads correctly. **A smaller number bought with coverage is not progress**, and
one extra reported citation that a reader can resolve in a sentence is the cheaper side of
that trade.

Stamped `55a02d7`.

---

## Amendment 7 — the instrument was measuring the wrong tree (appended 2026-08-26, at `0194125`)

Opening the remaining classes started with `line-range` (17) and `ambiguous` (64), on the
assumption both were backlogs. Neither is.

**`line-range` was already closed.** Its 17 problems are **four** distinct citations; the
other 13 are the section-5 ledger quoting those four while dispositioning them. The ledger
did it with a stronger method than a HEAD comparison: it walked every commit touching each
file and took the maximum line count ever. Two are DRIFTED (accurate when written, file
later shrank: `button_darwin_arm64.go` 221→197, `hstack_darwin_arm64.go` 97→68) and two are
NEVER-VALID (`swiftcall_unsupported.go:1-12` and `header.go:122-180` cite past the end of a
file that has never in its history been that long). No further work exists here.

**`ambiguous` was not a backlog either — it was an instrument defect.** 64 problems, 13
distinct names, and 45 of the 64 are two names: `conformance.json` and `swiftgen.json`.
Both are ambiguous because `swiftgen/testdata` holds ten `gen<hash>/` directories, each
carrying a copy.

**Exactly one of those ten directories has any git-tracked file.** The other nine are test
output. `git ls-files swiftgen/testdata | grep -c conformance.json` returns **0**: not one
of the twelve candidates the linter offered for that name is in the repository at all.

The defect was visible in the record before it was understood. Mid-session, while a
`go test ./...` run was in flight, a candidate list in the linter's output grew a new
entry — `gen3806501734` — between two runs minutes apart. **This tool's count depended on
which tests had last been run on this machine.** Reproducibility of evidence paths is the
clause it exists to measure.

Fixed at `0194125`: the basename index takes only git-tracked files. Outside a checkout
there is no tracked set and it falls back to walking everything, because a linter that
grades an exported tarball as entirely unresolved is not stricter, it is broken. Both
modes are tested; both fail under a mutation that still compiles. (The first mutation
attempted did not compile, which is not a red and proved nothing — it was redone.)

### The number gets worse, and that is the point

| | before | after |
|---|---|---|
| problems | 275 | **287** |
| bare-name | 125 | **139** |
| ambiguous | 64 | 62 |
| resolved | 1799 | **1787** |
| candidates for `conformance.json` | 12 | **2** |

Three distinct names — `.mcp.json`, `swiftfixture.go`, `swiftfixture_verify_test.go` —
were resolving **only** through untracked files. They had been counted as resolved
evidence on the strength of output no other checkout has, which is the precise failure
clause 6 names. Twelve citations moved from "resolved" to "cannot be graded", correctly.

The standing rule here has been that a smaller number bought with coverage is not
progress. This is its converse and it has to be honoured the same way: **a larger number
bought with correctness is not a regression.** Had the tracked-only index been written to
report the same 275, that would have required keeping the untracked candidates — and the
count would have kept drifting with the test suite.

### A method error inside this amendment

The first attempt to measure the before/after ran the HEAD linter from a copy under
`~/tmp`, which has no `go.mod`. It printed a module error and **zero** citations. The
comparison was `comm` against an empty file, so it reported ~90 names as newly bare; the
real answer is 3. That list was very nearly published.

An empty control is not a control. It is the same shape as `go test -run` with a typo —
the failure produces output that looks like a result. The re-run was done in place against
`git show HEAD:cmd/speclint/main.go` with the working copy restored from a backup
afterwards, and the corrected diff is the three names above.

Stamped `0194125`.

---

## Amendment 8 — `bare-name` closed: the class is `external` minus a directory (appended 2026-08-26, at `367ac2a`)

`bare-name` was the largest unopened class, 139 problems. It is **63 distinct names**, and
the single measurement that settles it is this:

    for each name: git ls-files | grep -c "/<name>$"
    → 0, for all 63

**Not one of the 63 names a file in this repository.** The class is not "a repo file cited
ambiguously"; it is "a file outside the repository, cited without the directory that would
have let the linter say so". `external` is detected from a path prefix, and these have no
prefix, so they fall through to `bare-name` by construction rather than by defect.

**46 of the 63 were already dispositioned** in this record's earlier amendments. The
remaining **17** are dispositioned here, each verified by locating the file rather than by
inferring from the name:

| disposition | count | names | verified by |
|---|---|---|---|
| SIBLING-REPO (generated Swift) | 7 | `bridge_{app,glass,helpers,modifiers,render,state,views}.gen.swift` | present in `../swiftui/internal/swift/Sources/` |
| SIBLING-REPO (Go) | 5 | `app.go`, `view.go`, `state.go`, `render.go`, `payload.go` | `../swiftui/{app,view,state,render}.go`; `../swiftui/avkit/internal/embeddedbridge/payload.go` |
| SDK ARTIFACT | 5 | `libswiftCore.tbd`, `SwiftUI.tbd`, `SwiftUICore.tbd`, `MLModel.h`, `SDKSettings.json` | SDK stubs and headers; upstream, not carried here |

The Go five are not loose citations at all: `beeline-2026-08-15.md:166` is a **declaring-file
histogram over the sibling** — `app.go 23, view.go 15, views.go 12, state.go 4,
openpanel.go 4, lib.go 3, render.go 1`. Those are counts of a corpus, not references to
files this tree is expected to hold. A linter that resolved them would be wrong.

### What that means for the class

`bare-name` is **not a work queue and cannot be driven to zero by fixing citations**, because
there is nothing broken to fix. Driving it down would require either adding directories to
139 citation sites in an append-only corpus, or teaching the linter to guess — and a guess
that resolves an external name to a same-named local file would convert an honest
"ungradeable" into a false "resolved", which is the worst outcome available here.

The one change that *would* be principled is to let a citation be marked external inline at
its site, so future records can say so at authoring time. That is a change to how records are
written, not a defect in the ones already written, and it is recorded as an option rather
than taken.

### Where the six classes now stand

| class | count | state |
|---|---|---|
| `missing-landed-twin` | **0** | resolver bug fixed at `c932b59`; the files were never gone |
| `missing-file` | 26 | all opened; 1 genuine defect, fixed; the +1 is the fix quoting itself |
| `line-range` | 17 | 4 distinct citations, dispositioned by a max-ever-lines walk; 13 are the ledger quoting them |
| `ambiguous` | 62 | instrument defect fixed at `0194125`; the residue is names with two *real* tracked copies |
| `bare-name` | 139 | **closed here** — 63 distinct, all external, none in the repository |
| `external` | 43 | external by definition |

**Every class is now accounted for.** That is not the same as clause 6 passing, and this
record does not claim it is. What it removes is the belief — carried for two sessions,
including by me — that 287 problems represent 287 pieces of outstanding work. The residue
that is genuinely actionable is the `ambiguous` names with two real candidates, and the
option above.

Stamped `367ac2a`.

---

## Amendment 9 — `ambiguous` dispositioned; two disambiguators measured and declined (appended 2026-08-26, at `0520067`)

With untracked files out of the index, every ambiguous name has exactly **two** real
candidates:

| name | candidates |
|---|---|
| `conformance.json` (25) | `internal/coreaidelegates/`, `internal/cryptokit/` |
| `swiftgen.json` (20) | `internal/coreaidelegates/`, `internal/cryptokit/` |
| `shape.go` (8) | `swiftcall/`, `swiftgen/` |
| `generic.go` (4) | `swiftgen/`, `swiftinterface/` |
| `generic_test.go` (2) | `swiftinterface/`, `swiftmangle/` |

### The 45 JSON citations mostly refer to neither candidate

A ±8-line context window around each of the 45 was scanned for `cryptokit` / `coreai`:
**7 decided, 1 names both, 37 name neither.** Opening the 37 explains why:

> `b0-fixture-ledger-2026-08-14.md:24` — `swiftgo ledger write -conformance
> conformance.json -o swiftgen/testdata/swiftfixture.ledger.json`
>
> `b2-aggregate-lowering-2026-08-15.md:87` — "set comparison of the two **generated**
> `conformance.json` files"

These name a **file the generator produces at runtime** — a command-line argument, an
ephemeral artifact — not a checked-in file. **Resolving them to
`internal/cryptokit/conformance.json` would be flatly wrong**, and it would convert an
honest "ungradeable" into a false "resolved" that nobody ever looks at again.

This is the same finding as amendment 8's, arrived at from the other direction: the class
is dominated by citations whose referent is not in the repository. There it was external
files; here it is transient generator output.

**EPHEMERAL** is therefore a disposition in its own right: a citation naming an artifact
that exists only while a command runs. It is correct as written, unresolvable by
construction, and must never be resolved.

### Disambiguator 1 — record context: declined at yield 7 of 45

A context-window rule would decide 7. It would also be a **loaded gun pointed at the 37**:
the obvious next step, once 7 works, is to widen the window or fall back to the record's
subject, and every widening resolves ephemeral citations to a tracked file. The mechanism's
yield is small and its failure mode is silent and wrong. **Declined.**

### Disambiguator 2 — cited line number: measured at yield 3 of 62

This one is principled — the citation's own line number is evidence, and it fails safe.
`swiftcall/shape.go` has 107 lines, so `shape.go:802` cannot be that file:

    DECIDED shape.go:115     -> swiftgen/shape.go
    DECIDED shape.go:384-397 -> swiftgen/shape.go
    DECIDED shape.go:802     -> swiftgen/shape.go
    decidable: 3   still ambiguous: 1   carry no span at all: 58

**58 of 62 carry no line span**, so the method cannot apply to them. A yield of **3** is
below the yield of **6** already declined in this record for the SDK-root extension, and it
costs a new code path plus its tests. **Declined, at a lower yield than a prior decline** —
consistency requires it.

**The condition that reverses both:** if a future change makes records cite these files with
line spans as a matter of course, the second disambiguator's yield rises and it should be
revisited. The first should not be revisited at all; its problem is not yield.

### Clause 6, complete accounting

| class | count | disposition |
|---|---|---|
| `missing-landed-twin` | **0** | resolver bug fixed; the files were never gone |
| `missing-file` | 26 | 12 deleted-at-commit · 7 quotation · 2 proposals · 4 never-committed · 1 real defect (fixed) |
| `line-range` | 17 | 4 distinct: 2 DRIFTED, 2 NEVER-VALID; 13 are the ledger quoting them |
| `ambiguous` | 62 | ~37 EPHEMERAL · 7 context-decidable · 3 line-decidable · rest genuinely undecidable |
| `bare-name` | 139 | 63 distinct, **none in the repository** — external minus a directory |
| `external` | 43 | external by definition |

**287 problems, and no class contains outstanding citation work.** What the number measures
is the distance between how these records were written — naming SDK stubs, sibling files,
scratch probes and generator output by bare name — and what a path-resolving linter can
verify. That distance is real and worth reporting; it is not a backlog, and driving it to
zero would require either rewriting an append-only corpus or making the instrument guess.

This is an accounting, **not a pass**. Clause 6 asks whether evidence paths are
*reproducible*. A citation correctly classified EPHEMERAL is still a citation nobody else
can re-derive, and this record does not claim otherwise.

Stamped `0520067`.

---

## Amendment 10 — EPHEMERAL splits, and clause 6's failure finally has names (appended 2026-08-26, at `fde95cd`)

Amendment 9 recorded EPHEMERAL as one disposition: a citation naming an artifact that
exists only while a command runs. That collapsed two things that clause 6 distinguishes.

Clause 6 asks whether **evidence paths and inputs are reproducible**. An ephemeral artifact
is reproducible if the record carries the means to regenerate it, and is not if it does not.
So:

* **EPHEMERAL-REPRODUCIBLE** — the record names the command, or the gate, that produces the
  artifact. `b0-fixture-ledger:24` is the model: `swiftgo gen -macos 26.0`, then
  `[PROVED: swiftgo ledger write -conformance conformance.json -o …]`. Anyone can re-derive
  it. **This satisfies the clause.**
* **EPHEMERAL-BARE** — the record names a runtime artifact and nothing that reproduces it.
  **This is what the clause fails on.**

Measured over the 45 JSON citations: **28 reproducible, 17 not.**

### The residue, by example

    yield-chain-2026-08-21.md:108
      [PROVED: `refused[].reason` histogram of TODAY'S `conformance.json`]

    b2-aggregate-lowering-2026-08-15.md:87
      [PROVED: set comparison of the two GENERATED `conformance.json` files]

    rung0-census-lwcr-2026-08-20.md:36
      [READ: `conformance.json`]   — which one, produced how, is not stated

"Today's" is the whole problem in one word. The claim was true, the file existed, the
histogram was real — and the artifact was a run on one machine on one day, named by a word
that stops meaning anything the next morning. No amount of dispositioning makes that
re-derivable; only the record's author could have, by writing the command down.

**This is the first time clause 6's failure has names and line numbers instead of a
category.** That is what it was missing: not more adjudication, but a list.

### The count is soft, and the method was wrong twice

The classifier scans ±10 lines for a regeneration command or a named gate. It was corrected
twice, both times because it **over-counted the failures**:

1. First pass looked only for `swiftgo gen|ledger`. It put `b0-fixture-ledger:137` in the
   residue — a record that names `TestB0LedgerGate`, which regenerates the artifact. **A
   named gate is a recipe.** Widening for that moved 11 citations out of the residue.
2. The residue still contains five citations in `section5-gate-ledger` that are **this
   project's own addenda discussing the ambiguous class**. They name `conformance.json` as
   the *topic*, not as evidence. That is QUOTATION, and the classifier cannot see the
   difference between a citation used as evidence and one named as a subject.
3. `g2m-manifests:37` carries `[READ: swiftgen/drift_darwin_test.go]` — a real path the
   regex missed because the filename does not match `Test[A-Z]`.

So the true figure is **below 17, somewhere near 11**, and this record does not pretend to
a precise number it did not earn. What is established is that the class is **real,
non-empty, small, and enumerable** — and that every refinement of the instrument made the
failure list *shorter*, never longer, which is the direction that should raise suspicion and
did.

### What would actually close this

Not a linter change. Each residue citation needs its author's command written into the
record as a dated banner — the same shape `b0-fixture-ledger:24` already uses. That is
bounded work against a named list, and it is the first clause-6 task in this project that is
neither adjudication nor instrument repair.

**Not attempted here.** Reconstructing which `conformance.json` a record meant, months
later, from a machine whose SDK has since moved, would be inventing evidence — and the
`666`/`617` split recorded in the section-5 ledger is direct proof that a regenerated
artifact today would not match the one the claim was made against.

Stamped `fde95cd`.

## Amendment 11 — the 18 frozen sites, dispositioned individually (2026-08-26)

Amendment 10 froze 18 citations at 17 sites and called them all one thing: records
owing their author's regeneration command. Reading all 18 individually refutes that.
They are not one class, and most of them are not what the check says they are.

`git blame` on each site returns a single identity for all 17 — every commit in this
repository is authored by the operator, because agents commit under it. So "ask the
citing author" does not name anybody. What distinguishes the sites is not who wrote
them but what they were doing.

| Site | Disposition |
| --- | --- |
| `section5-gate-ledger:3706` | COMMIT-PROVENANCE. Says "`swiftgen.json`, regenerated at `34860c5`, records 617/71/546". |
| `section5-gate-ledger:3809` | NAMED-AS-TOPIC. Discusses an `ambiguous: conformance.json` line of linter output. |
| `section5-gate-ledger:3834` | NAMED-AS-TOPIC. Same, quoting the candidate set. |
| `section5-gate-ledger:3882` | NAMED-AS-TOPIC. Counts the class: "`conformance.json` 25 and `swiftgen.json` 19 of 66". |
| `coreaidelegates-runtime-gate:52` | SELF-RECORDING. "`internal/coreaidelegates/swiftgen.json:5-6` records the inputs". |
| `k2-cryptokit-incremental:328` | REGENERATION-ASSERTED, no command. |
| `k3-cryptokit-family:13` | REGENERATION-ASSERTED, no command. |
| `k3-cryptokit-family:19`, `g5-mlx-u1a:12`, `rung0-census-lwcr:36,135`, `b2-aggregate-lowering:87,122`, `completion-2026-08-14:71,103`, `yield-chain:147,456` | BARE. The original residue: an artifact cited as evidence with nothing saying what produced it. |

**A commit hash is a better recipe than a command line.** `regenerated at 34860c5`
names the exact tree; `go run ./cmd/swiftgo gen` names a program whose output depends
on the host SDK, and the `666`/`617` split recorded in the section-5 ledger is proof
that the same command on two hosts produces two corpora. The check accepts the weaker
form and rejects the stronger one.

**Three sites are not citations at all.** They are this ledger describing the linter's
own output. The instrument cannot see the difference between a path used as evidence
and a path named as the subject of a sentence, and it counted my own prose about the
residue as part of the residue.

**Nothing is unfrozen here, and the count stays 18.** Recognising commit-provenance and
self-recording inputs is a defensible narrowing, and NAMED-AS-TOPIC is a real category —
but "is this path evidence or subject" is a distinction that would be guessed, not
computed, and a check that guesses creates a blind spot exactly where prose discusses
gaps. Moving the number before the rule is proved would buy a smaller residue with
coverage. The genuine bare residue is **eleven**, at nine sites; the other seven are
instrument false positives of three named kinds.

Recorded so the next attempt starts from eleven sites of one kind rather than eighteen
of five, and does not re-derive this by reading all of them again.

## Amendment 12 — commit-provenance proved and accepted (2026-08-26)

Amendment 11, above, ends "Nothing is unfrozen here, and the count stays 18."
**That sentence is superseded, not by a change of mind but by doing the work it
deferred.** It called recognising commit-provenance "a defensible narrowing" and
declined to act until the rule was proved rather than guessed. The rule is now
proved, so the narrowing landed and the residue is **17 at 16 sites**.

`provenanceRE` accepts a regeneration verb followed within 40 characters by a
backtick-quoted 7-40 hex hash. Three arms, one run:

- `swiftgen.json`, regenerated at `34860c5` → accepted.
- `swiftgen.json` — regenerated. → still RED. The verb alone asserts that
  regeneration happened and leaves nobody able to reproduce it.
- Introduced by `34860c5`, with no regeneration verb → still RED. A hash that
  is not a production claim is not provenance.

The second and third arms are why this is a narrowing rather than a hole. A
check satisfied by the word "regenerated" would be satisfied by accident.

Exactly one real site moved — `section5-gate-ledger:3706`, the one amendment 11
classified COMMIT-PROVENANCE — and it was predicted before the run. Its key was
REMOVED from `ephemeralExempt`, because a key that suppresses nothing still
reads as a known gap somebody owes.

**What did NOT move, and why.** The other four kinds amendment 11 named are all
still frozen. SELF-RECORDING and REGENERATION-ASSERTED could each be mechanised,
and NAMED-AS-TOPIC cannot be — "is this path evidence or subject" is guessed, not
computed. The genuine bare residue is unchanged at **eleven, at nine sites**;
what shrank is the count of citations the instrument is wrong about, from seven
to six.

Nothing here brings clause 6 closer to holding. It removes one false accusation
and stops the check from penalising the better form of provenance.

## Amendment 13 — proximity was the wrong model (2026-08-26)

Amendments 10-12 measured the residue with a ±10-line window and never asked
whether the window was the right instrument. It was not. **A record states the
command that produced its evidence once, near the top, and then discusses the
results for hundreds of lines.** `ephemeralWindow` could not see that far, so
six citations were called bare while their exact, authored invocation sat in
the same immutable file.

`k3-cryptokit-family` cites `internal/cryptokit/swiftgen.json` at :13 and runs
`swiftgo gen … -o internal/cryptokit` at :134. That is 121 lines away.

`recordGenerates` now scans the whole record and links a recipe to an artifact
by **output path**, not distance: the invocation's `-o` directory must be the
directory the citation names. Two details were load-bearing:

- **Shell continuations.** These commands wrap. `k3` opens `swiftgo gen … \` at
  :134 and does not reach `-o` until :138, so a per-line match sees the marker
  or the path but never both. Joining backslash continuations found all six;
  without it the rule fired zero times and looked correct.
- **The output path is what discriminates.** A record containing *some*
  generator command does not excuse an artifact that command never writes.

That second point was not theoretical. Seven citations were proposed for this
treatment; **six qualified**. `yield-chain:456` cites
`internal/cryptokit/swiftgen.json` inside a record whose generator writes
`-o ~/tmp/yield-chain/lwcr` — a different module — and the rule **refused it**.
The refusal on real data is the evidence that this is a narrowing and not a
hole. Had the rule been "any command anywhere in the record", that citation
would have been silently excused and clause 6 made unfalsifiable.

The freeze is **17 → 11**, and the six dead keys are REMOVED. The residue now
stands at eleven citations across ten sites:

| owner | citations | sites |
| --- | --- | --- |
| mine to fix | 5 | `coreaidelegates-runtime-gate:52`, `section5-gate-ledger:3809, :3834, :3882` (two artifacts on one line) |
| owed a command | 6 | `b2-aggregate-lowering:87, :122`, `completion-2026-08-14:71, :103`, `k2-cryptokit-incremental:328`, `yield-chain:456` |

**Amendment 11's "eleven bare at nine sites" is withdrawn as arithmetic.** It
counted `b2:87`'s prose about two files semantically where the instrument sees
one path token, and it predated the removal of commit-provenance. One
denominator, and it follows the instrument.

Nothing here was inferred. Every command credited above is authored text
already present in the record that cites it.

## Amendment 14 — clause 6 as specified cannot reach zero (2026-08-26)

Amendment 13 left eleven citations at ten sites and split them "5 mine, 6 owed a
command". Reading the last of them dissolves that split, and the result is a
finding about the CLAUSE rather than about the residue.

**Clause 6 asks whether evidence paths are reproducible. The check measures path
MENTIONS. Some mentions are not evidence, and no safe rule separates them.**

Three kinds are now identified, none of which is owed a command:

- **Not an artifact claim at all.** `completion-2026-08-14:71` describes the
  JSON *schema* — "`conformance.json` contains only module, total, accepted, and
  refused" — and backs it with `[READ: swiftgen/swiftgen.go:18-51,286-295]`, the
  source that defines the schema. `:103` is tagged `[INFERRED: selected policy]`
  and selects a *future* V6 schema. There is no artifact instance behind either
  line. Demanding a regeneration command would convert a source-backed
  structural statement into a different claim than its author made.

- **Blocked on a named input, and it is clause 3's.**
  `coreaidelegates-runtime-gate:52` sits under the heading **"Why regeneration
  is blocked"**. It quotes the artifact's own recorded inputs to show that the
  MacOSX27.0 SDK is absent. The record's subject IS the irreproducibility. This
  citation cannot carry a regeneration command on this host by construction, and
  the input that would close it is the same one clause 3 waits on. **Two of the
  six clauses are gated on one missing thing**, which no reading of the clause
  list reveals.

- **Named as topic.** `section5-gate-ledger:3809, :3834, :3882` are this
  project's own prose about the linter's output, counted as the thing they
  describe.

**Why this is not fixed by a cleverer rule.** The obvious candidate — exempt a
citation whose line also carries a source citation with a line span — was
proposed and REFUSED. It would let anyone launder a genuinely missing recipe by
writing `[READ: some.go:1-2]` beside a real measurement. A rule that can be
satisfied by adding unrelated text is not a check. The distinction between "this
path is my evidence" and "this path is my subject" is authorial intent, and
intent is not computable from the token.

**Consequence, stated plainly.** Clause 6 cannot reach zero as written, and no
amount of operator-supplied commands will close it: at least five of the eleven
are not requests for commands. The clause needs its criterion refined by whoever
owns the roadmap — either to measure evidence citations rather than path
mentions, or to accept a documented, per-site frozen set as satisfying it.

**That decision is not taken here.** Recording it is the honest act; deciding it
unilaterally would be choosing the criterion that makes the number reachable,
which is the failure this whole disposition exists to prevent.

Execution-log provenance recovered for `b2-aggregate-lowering:87, :122`,
`k2-cryptokit-incremental:328` and `yield-chain:456` is a SEPARATE proposal and
is not accepted here: a command recovered from a session transcript is not
author-attested text, and if it enters a record it must be labelled as
execution-log provenance and cite the transcript.
