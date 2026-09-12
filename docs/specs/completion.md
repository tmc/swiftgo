# swiftgo completion roadmap

Status: SUPERSEDED 2026-08-18 by `generic-interop-roadmap-2026-08-14.md`, which
redefines completion. This file is a snapshot taken 2026-08-13 at `bb1119d`;
every count, milestone ID and definition of done below is that day's state and
is NOT current. It is kept, not deleted, because the roadmap cites it by line
and because its narrow definition of completion — a small generator plus 23
SwiftUI operations — is the premise the roadmap argues against. [READ: roadmap]

Evidence tags are **[PROVED]**, **[READ]**, and **[INFERRED]**. An untagged
technical or state claim is unsupported. [INFERRED: project evidence rule]

## Project boundary

`swiftgo` owns the complete no-shim direct-call stack: interface parsing,
mangling, ABI calls, runtime ownership, generation, and differential tests.
These layers remain together because the G2 and G3 slices required coordinated
changes across them.
[READ: package imports in `swiftgen/swiftgen.go:12-14`; G2/G3 changes recorded
in `docs/specs/completion-audit-2026-08-13.md:143-212`]

`appledocs` has a separate shim-based generator that builds and loads Swift
bridge dylibs. It may supply framework inventories or declaration discovery,
but it does not decide direct-call ABI eligibility. A future neutral declaration
IR is acceptable only if it retains every fact used by `swiftinterface` to fail
closed, including parent kind, resilience/finality, generics, conformances,
scope, and accessor shape.
[READ: shim build/load path in
`../appledocs/internal/swiftbridge/overlay_templates.go:157-175,272-290`;
fail-closed declaration facts in `swiftinterface/swiftinterface.go:103-139`;
INFERRED: repository ownership decision]

Move generation to a separate repository only after all four gates pass:

1. Generated code targets a versioned public `swiftgo` runtime API.
2. Generator/runtime compatibility is machine-checked.
3. Differential fixture changes no longer require atomic generator and runtime
   edits.
4. G5 proves the boundary with a real external Swift module.

[INFERRED: extraction gates]

Generated framework packages may live in downstream repositories; that does
not move ABI policy out of `swiftgo`.
[INFERRED: repository ownership decision]

## Definitions of done

| Track | Done when |
| --- | --- |
| Generator | G0, G3, the selected-user decision, every milestone required by that user, and G5 are green; every fixture declaration is either bound or refused with a non-empty stable reason; every binding has a Swift differential and a mutation that makes it fail; current CryptoKit and CoreML censuses are published even when the bound count is zero. [INFERRED: v1 acceptance contract] |
| SwiftUI | The 23-operation inventory and its tagged oracles/mutations execute; the counter example passes; production and oracle builds share one lifetime policy; the documented threading/lifetime matrix is tested; the selected macOS compatibility set is green. [INFERRED: v1 acceptance contract] |
| Repository | All locally executable release commands pass in one recorded run and the `swiftstring` ownership measurement is deterministic; full release remains blocked by S5's external physical/version evidence. [READ: `docs/specs/final-audit-2026-08-13.md`; INFERRED: release contract] |

Do not publish one combined “percent complete.” Generator declaration coverage,
milestone gates, SwiftUI operations, and OS compatibility have different
denominators. Publish each denominator separately; if a denominator cannot be
reproduced, mark it unspecified. [INFERRED: reporting rule]

## Current status

### Generator

| ID | Status | Evidence and remaining gate |
| --- | --- | --- |
| G0 conformance report | COMPLETE | `20e49eb`; `cmd/swiftgo census` records toolchain identity, accepted names, refusal-reason counts, expected totals, and exact indexed accounting. The current run is fixture 58/227, CryptoKit 0/527, and CoreML 0/383; the SDK-27/host-26.6.1 mismatch is explicit. [READ: `docs/specs/g0-census-2026-08-13.md`] |
| G1 scalar `Double` | COMPLETE | `4b16bb2`; fixture census became 12/223 and the integer-register/result-register mutations fail. [READ: `docs/specs/completion-audit-2026-08-13.md:77-103`] |
| G1b spilled `Double` | COMPLETE | `6234240`; `AbiSumTenDoubles` makes the census 13/223 and ninth/tenth stack-slot mutations fail. [READ: `docs/specs/completion-audit-2026-08-13.md:123-141`] |
| G2 resilient struct methods | COMPLETE | `24a91fb`; one- and five-word owned receivers make the census 17/225 and self/result-pointer/post-close mutations fail. [READ: `docs/specs/completion-audit-2026-08-13.md:143-166`] |
| G3 properties | COMPLETE | `b2e76bf` pins every accepted declaration identity from the indexed generator result and fixes the empty-method accounting hazard. The current census is 58/227 with 169 named refusals; the full refusal-reason map and mutation evidence are recorded in `docs/specs/g0-census-2026-08-13.md`. [READ: report and `swiftgen/swiftgen_darwin_test.go`] |
| U1 select a real user | COMPLETE for U1a | The selected user is Apple MLX Swift, with U1a frozen to `MLXArray.init(_: Int)`, `size.getter`, and `ndim.getter`; the generated gate is 3/1083 and is recorded in `docs/specs/g5-mlx-u1a-2026-08-13.md`. [READ: report] |
| G4 witness requirements | NOT REQUIRED for U1a | U1a uses direct final-class metadata, allocating initialization, and getter calls; no witness-table declaration is in its required closure. [READ: `docs/specs/g5-mlx-u1a-2026-08-13.md`; INFERRED: closure ABI] |
| G5 external module | COMPLETE for U1a | The clean MLX build, export-preserving dylib link, generated differential, no-cgo consumer, linkage inspection, and symbol/mutation gates are recorded in `docs/specs/g5-mlx-u1a-2026-08-13.md`. [READ: report] |

The current fixture census is 58/227 after G3 accounting, with every index
accepted or refused exactly once. The current system-framework census is
CryptoKit 0/527 and CoreML 0/383, explicitly labeled as SDK-27 declarations
probed against host-26.6.1 runtime images. [READ:
`docs/specs/g0-census-2026-08-13.md`; INFERRED: publication rule]

### SwiftUI

| ID | Status | Evidence and remaining gate |
| --- | --- | --- |
| S0 lifetime discriminator | COMPLETE | `46fe7c7`; five production-topology arms pass 20/20, including a true unhosted target view and 200 turns after visible-host close. Exact ordered markers and the missing-marker mutation pass. A nested outer pump survives, narrowing the historical crash to the old test-exit shutdown path. [READ: `docs/specs/s0-lifetime-discriminator-2026-08-13.md:84-110`] |
| S1 deferred teardown redesign | WITHDRAWN | S0 did not establish the hazard that would justify this redesign. Production and oracle builds now share eager `Close`. [READ: `swiftui/host_darwin_arm64.go:409-433`; `swiftui/swiftui_darwin_arm64.go:545-554`; INFERRED: redesign verdict] |
| S2 lifetime/thread contract | COMPLETE | `f8ba0ff` and `37a7948`; wrong-thread Run, non-recursive callback entry, cross-App ownership, double-close, closed-object, and post-Run misuse all have focused oracle coverage. Both new ownership guards went RED when mutated on disk. [READ: `docs/specs/s2-lifecycle-2026-08-13.md`] |
| S3 23-operation gate | COMPLETE | `c82ed67`; the opt-in tagged execution gate read back 23/23 oracle and 23/23 mutation passes in a machine-readable report. [READ: `docs/specs/s3-execution-2026-08-13.md`] |
| S4 example | COMPLETE locally | `d6496d9`; the tagged counter gate covers Add, Reset, Add-after-Reset, pump unwind, host close/idempotent close, wrong-action, wrong-reset, and marker-backed no-stop mutations. [READ: `docs/specs/s4-string-2026-08-13.md`] |
| S5 compatibility set | BLOCKED externally | The v1 checkpoint explicitly limits support to macOS 26.6.1 arm64. Re-verified 2026-08-14: the physical Add/Reset/Quit/teardown checklist was performed against the real interactive example, driven and read back through the accessibility API, and passes. It caught a defect no gate here could see — the trampolines in `swiftui_trampolines_darwin_arm64.s` tail jumped to their callbacks after the Go assembler materialised a global through `R27`, returning to Swift with a Go address in a callee-saved register and corrupting the Swift runtime wherever it held a live value there (observed as a segfault in SwiftUI accessibility teardown after `Host.Replace`). Fixed by saving and restoring `R27`, pinned by `TestTrampolinePreservesX27` in the default suite. The full runner gate and the S3 23-operation artifact are green after the fix under go1.26.3. Still blocked on one item only: the three machine-name SSH hosts in `~/.ssh/config` (`mac2`, `mac2-rdma`, `vm1`) are all unreachable, so no second macOS runner exists to measure. [READ: `docs/specs/s5-compatibility-handoff-2026-08-13.md`, `docs/specs/s5-local-reverify-2026-08-14.md`; INFERRED: external dependency] |

### Cross-cutting release issue

`swiftstring` now has a deterministic malloc-zone live-block measurement with
deliberate leaking controls in both balance tests. The repeated local gate and
both leak-control mutations pass; no threshold was raised and no production
swiftstring code change was required. [READ:
`docs/specs/s4-string-2026-08-13.md`]

The narrower recorded vet gate, `go vet ./swiftui/`, passes. `go vet ./...` is not a current release command and reports `unsafe.Pointer` diagnostics. CORRECTED 2026-08-21: the packages named here were `internal/objcblock` and `internal/swiftuiprobe`; `internal/objcblock` was removed in `cd064d2` and no longer exists.
Re-measured 2026-08-21: 77 `possible misuse of unsafe.Pointer` diagnostics across four packages -- 39 `internal/swiftuiprobe`, 18 `swiftobjc`, 15 `swiftclosure`, and 5 `swiftcall` (`swiftcall/async_darwin_arm64.go:54,55,438` plus two in `asyncshape_darwin_arm64_test.go`).
`swiftcall` is the ABI core and the 2026-08-13 record did not contemplate it being in the set, which makes the decision below more urgent, not less. Decide whether those packages
need audited suppressions or whether the release contract intentionally keeps a
scoped vet gate before adding repository-wide vet to the command set. That decision is NOT made here.
[PROVED: both vet commands run on 2026-08-13; re-measured 2026-08-21; INFERRED: decision required]

## Ordered path

1. G3 accounting, G0 census, U1a selection, and G5 are landed for the current
   MLX slice. [READ: dated reports]
2. Close SwiftUI S2-S4 and replace the `swiftstring` RSS gate. S1
   remains withdrawn unless a later experiment captures a production failure.
3. Unblock S5 with the external runner/physical-session handoff in
   `docs/specs/s5-compatibility-handoff-2026-08-13.md`.

[INFERRED: ordered path]

This ordering is falsified if G0 cannot account for every fixture declaration,
if U1 cannot use the surface produced by G1-G3, or if G5 requires a compiled
Swift shim. Stop and revise the scope rather than adjusting a census target.
[INFERRED: plan falsifiers]

## Release commands

```text
go build ./...
CGO_ENABLED=0 go build ./...
go test -count=1 ./...
go test -count=1 -tags swiftuioracle ./swiftui/
go test -count=1 -tags swiftuioracle ./example/swiftuicounter
# G0 current census command: see docs/specs/g0-census-2026-08-13.md
# G5 U1a external-module command: see docs/specs/g5-mlx-u1a-2026-08-13.md
# S3 execution readback: see docs/specs/s3-execution-2026-08-13.md
```

The commented lines are evidence references, not unimplemented command
placeholders. No release is claimed while S5 remains externally blocked.
[INFERRED: release rule]

<!-- AMENDMENT 2026-09-11: the reporting rule below is still in force. This
file's counts are not.

The rule that no single combined percentage may be reported, and that a
declaration is counted in the denominator whether or not it is selected, is
unchanged and is restated in the superseding roadmap at
generic-interop-roadmap-2026-08-14.md:134,139: selection never removes a
declaration from the denominator, and a denominator change requires a reviewed
parser or input change, not an adjusted expected number.

The figures in this file are the 2026-08-13 snapshot and were NOT re-measured
for this amendment. The fixture census of 58/227 in particular is a recorded
observation of that day, not a current one; re-measuring it needs
`swiftgo census -config <path> -o report.json` naming a compiled fixture
interface and library.

The sharpest current measurement is the SwiftUI-wide first-blocker histogram in
swiftgen/swiftui_first_blocker_darwin_test.go, which reports its own baseline
totals rather than a percentage. Per-surface envelopes are corrected in place in
the layer table of the superseding roadmap, rows dated 2026-09-11. -->
