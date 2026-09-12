# Deinitializer tractability correction

This record corrects the deinitializer IMPOSSIBLE basis in
`cmd/sdkcensus/classify.go` at
`2dde02b1f696074a9bd94f44160770e89a679652`. It does not revise the retained
census verdict or certify safe Go destructor bindings. The repair was developed
in a scratch git archive, not measured as the integrated program.

## Verdict and contract

The existing `Class` contract says IMPOSSIBLE requires a fact that prevents
**any project change** from binding a declaration. ADDRESSABLE is explicitly
the evidence default when no such fact or scope decision establishes another
class. It is not a guarantee that a binding exists. `Classify` still rejects
unmatched and conflicting reasons; this evidentiary default is not a catch-all
rule for unknown strings.

The two known deinitializer reasons therefore become ADDRESSABLE with an
UNMEASURED ownership-aware callability basis. Keeping IMPOSSIBLE would retain
an unsupported universal claim. OUT-OF-SCOPE would require a decision this
lane has not been authorized to make. An additional UNKNOWN class would
change the existing three-class contract rather than apply it. The report
now explicitly prints the UNMEASURED limit for these rows.

This is a classification correction only. It neither supplies an owned
receiver nor proves that calling a destroying or deallocating entry is safe.
Native destructor entities do not establish exported symbols for all rows,
the shipping runtime's exact implementation, or correct Go/ARC ownership.

## Source mechanism

The retained Swift source at
`0b01a01b4eac3d56c2c29d4686fb191762d0d2b7` was independently inspected; each
listed local file equalled its Git object at that pin:

- `stdlib/public/runtime/HeapObject.cpp:881-883` implements
  `_swift_release_dealloc` by calling
  `asFullMetadata(object->metadata)->destroy(object)`.
- `include/swift/ABI/Metadata.h:531-538` puts `destroy` in the heap metadata
  header prefix. This native class path is not the claimed value witness
  table dispatch.
- `lib/SIL/IR/SILDeclRef.cpp:1500-1507` separately mangles deallocating and
  non-deallocating destructor entities.

Their SHA-256 hashes, respectively:

```
1ddf46496fb05d49ca0cca9c55df402bd371d51aca24e2c89c22692f38431d60
f333bd1deeb5c794b084c4f9ef1717add8d4a4c65c0c3908d015bbf5f62cec78
743b67154fbd5df0f1226b1950e27e545ce1952ad9b440865c818a76c09e9be9
```

At the SwiftGo pin, `swiftinterface/swiftinterface.go:2763-2779` records two
entry points and the absence of ownership tracking. Its historical compiled
fixture claim is corroboration, not a runtime experiment rerun here.
`swiftgen/swiftgen.go@b6bc5fb79112:1764-1767` directly refuses `KindDeinit`. These are
implementation refusals, not a proof of permanent impossibility.

## Population and rule lineage

Input is the retained modified-accd4ef measurement
`~/tmp/claude-p0/census-detail-accd4ef.jsonl`, SHA-256
`70e6cc4112e4553afe81735b22b9674b49f6d0fa0a903b0eb57e78242dcbc15c`.
The regression reads 50,694 rows, 47,824 refused, 3,626 distinct reasons.
All 1,696 foreign-extension rows are opaque exclusions before classifier
input. Their scope is neither decided nor evaluated here.

There are 452 `kind=deinit` rows. Exact reason selection touches 445:
404 `deinitializer is not callable from Go`, and 41
`deinitializer: deinitializer; the runtime calls it when the last reference drops`.
The other seven have earlier availability refusals and are excluded. Both
selected reasons are checked to occur only on `kind=deinit` rows. The
445-row classification delta is IMPOSSIBLE -445 / ADDRESSABLE +445; this
lane does not revalidate any other class total.

Original rule `All=["deinitializer"]` becomes two complete-clause rules:

| Successor clause | Positive reason | Negative control |
| --- | --- | --- |
| `deinitializer is not callable from Go` | same text | `deinitializer is callable from Go` |
| `deinitializer; the runtime calls it when the last reference drops` | same text prefixed by `deinitializer: ` | `deinitializer: deinitializer; the runtime calls it under a future convention` |

Two additional novel strings containing the bare word are refused. The
lineage changes 89 total rules to 90 and 88 non-foreign rules to 89. These
controls cover only this repair; remaining rule controls are unadjudicated.
The rules retain the existing substring-of-complete-clause semantics; this
record does not claim arbitrary appended text rejection.

## Validation

From the candidate scratch source, each invocation used:

```sh
GOMAXPROCS=4 GOWORK=off \
SWIFTGO_DEINITIALIZER_CORPUS="$HOME/tmp/claude-p0/census-detail-accd4ef.jsonl" \
go test -json -count=1 -timeout 90m ./cmd/sdkcensus -run '^TestDeinitializer'
```

Only one Go test process ran at a time. No SDK walk ran.
`TestDeinitializerIsNotProofOfImpossibility` checks two known reasons, four
novel reasons, a 445-row weighted partition, the report limit, and two
unchanged `reachabilityFor` verdicts. `TestDeinitializerRetainedCorpus`
checks the hash and positive population counts before classifying only the
two selected reasons. It skips unless the explicit retained input is set;
a default skip is not retained-corpus validation.

| Run | Named run/pass/fail/skip events | Result |
| --- | --- | --- |
| Initial candidate | 2/2/0/0 | PASS |
| Revert class to IMPOSSIBLE | 2/0/2/0 | RED observed |
| Restore bare-word rule | 2/1/1/0 | RED observed |
| Suppress UNMEASURED report note | 2/1/1/0 | RED observed |
| Final restored candidate | 2/2/0/0 | PASS |

Each production mutation was restored by `cp` from a backup and verified by
`diff -q`. The class mutation preceded the added report check; the later
rule/report mutations and final run used the strengthened unit controls.
The existing live-census parity gate was updated to account for this third
explicit correction. That gate compiled but was **NOT RUN**; no full census
or remaining-mechanism audit is claimed. `reachabilityFor`, its input table,
and the frozen fixture are unchanged. The old unreachable explanation remains
historical census behavior; its wording is not evidence for this partition.

Artifacts are retained in
`~/tmp/agent-collab/swiftgo/deinit-repair-20260907/`: JSON event logs,
source evidence, backups, patch, receipt, and hashes. No shared checkout
edits, commits, SDK walks, generated Swift binding path, runtime probes,
consumer dylibs, cgo, or assembly were used.

## Errata — 2026-09-11, swiftgen.go split

[CORRECTED] Citations above name line positions in `swiftgen/swiftgen.go`
that the 2026-09-11 split of that file moved into other files of the same
package. See `docs/specs/swiftgen-split-errata-2026-09-11.md` for the complete mapping
and the status of each cited line range. The original record is preserved
above.
