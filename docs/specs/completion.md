# swiftgo completion roadmap

Status: living roadmap. Reviewed 2026-08-13 at `46fe7c7`. [PROVED: `git
rev-parse HEAD` and `git log -1 --oneline`]

This document answers two questions: what “complete” means, and what work is
next. Dated completion reports remain evidence but do not override this file.
[INFERRED: documentation ownership rule]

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
| Repository | The release commands below pass in one recorded run, the `swiftstring` ownership measurement is deterministic, and the documentation points to this file as the only current roadmap. [INFERRED: release contract] |

Do not publish one combined “percent complete.” Generator declaration coverage,
milestone gates, SwiftUI operations, and OS compatibility have different
denominators. Publish each denominator separately; if a denominator cannot be
reproduced, mark it unspecified. [INFERRED: reporting rule]

## Current status

### Generator

| ID | Status | Evidence and remaining gate |
| --- | --- | --- |
| G0 conformance report | TODO | No command currently regenerates the fixture, CryptoKit, and CoreML censuses with SDK identity, bound names, refusal counts, and `bound + refused = total`. [READ: `cmd/swiftgo/main.go:31-46,125-151`] |
| G1 scalar `Double` | COMPLETE | `4b16bb2`; fixture census became 12/223 and the integer-register/result-register mutations fail. [READ: `docs/specs/completion-audit-2026-08-13.md:77-103`] |
| G1b spilled `Double` | COMPLETE | `6234240`; `AbiSumTenDoubles` makes the census 13/223 and ninth/tenth stack-slot mutations fail. [READ: `docs/specs/completion-audit-2026-08-13.md:123-141`] |
| G2 resilient struct methods | COMPLETE | `24a91fb`; one- and five-word owned receivers make the census 17/225 and self/result-pointer/post-close mutations fail. [READ: `docs/specs/completion-audit-2026-08-13.md:143-166`] |
| G3 properties | PARTIAL | Parser prerequisite `2618a66`, accessor slice `d0d1d27`, and class lifetime tooth `4cce929` landed. The live accounting reports 14 top-level bindings + 45 receiver declarations + 168 refusals = 227 declarations, but it incorrectly counts the nameless `AccClass.deinit` as an accepted member when a receiver has no method. Pin the complete accepted member set and every excluded property reason, fix the empty-method match, and rerun the census before calling G3 complete. [READ: `docs/specs/completion-audit-2026-08-13.md:214-240`] |
| U1 select a real user | TODO, BLOCKS G4 | Name one external Swift module and freeze its required declaration closure and `N of M` denominator. No current document names that user. [READ: `docs/specs/completion-2026-08-13.md:385-388`; INFERRED: ordering gate] |
| G4 witness requirements | CONDITIONAL | Implement only if U1 requires witness dispatch. The gate remains runtime-computed requirement indexes plus trailing `Self` metadata/witness arguments and their mutations. [READ: `docs/specs/completion-2026-08-13.md:222`; INFERRED: user-driven ordering] |
| G5 external module | TODO | From a clean directory: build the user-owned dylib, generate, verify, build a `CGO_ENABLED=0` consumer, and run it with no compiled Swift shim on the call path. [INFERRED: release gate] |

The last frozen census is 17/225 at G2. Do not publish a post-G3 percentage
until G3 accounts for every receiver declaration exactly once and pins the
accepted member set. The last recorded system-framework census was CryptoKit
0/527 and CoreML 0/383 before G2/G3; it is historical, not a current result. G0
must refresh it.
[READ: G2 census in `docs/specs/completion-audit-2026-08-13.md:154-160`;
historical framework census in `docs/specs/completion-2026-08-13.md:134-170`; INFERRED: publication
rule]

### SwiftUI

| ID | Status | Evidence and remaining gate |
| --- | --- | --- |
| S0 lifetime discriminator | COMPLETE | `46fe7c7`; five production-topology arms pass 20/20, including a true unhosted target view and 200 turns after visible-host close. Exact ordered markers and the missing-marker mutation pass. A nested outer pump survives, narrowing the historical crash to the old test-exit shutdown path. [READ: `docs/specs/s0-lifetime-discriminator-2026-08-13.md:84-110`] |
| S1 deferred teardown redesign | WITHDRAWN | S0 did not establish the hazard that would justify this redesign. Production and oracle builds now share eager `Close`. [READ: `swiftui/host_darwin_arm64.go:409-433`; `swiftui/swiftui_darwin_arm64.go:545-554`; INFERRED: redesign verdict] |
| S2 lifetime/thread contract | PARTIAL | Package documentation states the main-thread and non-escaping view boundary. Audit the full wrong-thread, cross-App, post-Run, callback-reentry, and double-close matrix before release. [READ: `swiftui/doc.go:1-6`; INFERRED: remaining gate] |
| S3 23-operation gate | PARTIAL | The last recorded tagged suite passed and includes the generated inventory. A machine-readable execution manifest must still prove that every named oracle and mutation ran. [READ: `docs/specs/completion-audit-2026-08-13.md:21-36`; INFERRED: stronger gate] |
| S4 example | PARTIAL | The last recorded tagged counter test passed. Wrong-reset/no-stop mutations and the selected-OS physical session remain. [READ: `docs/specs/completion-audit-2026-08-13.md:25`; `docs/specs/completion-2026-08-13.md:310`; INFERRED: remaining gate] |
| S5 compatibility set | TODO | Evidence exists for macOS 26.6.1 only. Select `K` versions and pass the same 23-operation gate on all `K`. [READ: `docs/specs/completion-audit-2026-08-13.md:44`; INFERRED: compatibility gate] |

### Cross-cutting release issue

`swiftstring` RSS balance tests have failed intermittently under the 4096 KB
limit and then passed on immediate rerun. Do not raise the limit. Replace the
RSS measurement with a deterministic ownership counter and a demonstrated leak
mutation, or prove the existing measurement stable in the complete release
sequence.
[READ: `docs/specs/completion-2026-08-13.md:355-366`; INFERRED: replacement gate]

The narrower recorded vet gate, `go vet ./swiftui/`, passes. `go vet ./...`
is not a current release command and reports `unsafe.Pointer` diagnostics in
`internal/objcblock` and `internal/swiftuiprobe`. Decide whether those packages
need audited suppressions or whether the release contract intentionally keeps a
scoped vet gate before adding repository-wide vet to the command set.
[PROVED: both vet commands run on 2026-08-13; INFERRED: decision required]

## Ordered path

1. Repair G3 receiver accounting, pin its complete accepted/refused sets, and
   freeze the post-G3 census.
2. Land G0 so conformance is visible from one command and stale census numbers
   stop entering prose.
3. Select U1 and freeze its declaration closure before widening the ABI again.
4. Implement G4 only if U1 needs it; otherwise implement the smallest measured
   shape that closes U1.
5. Run G5 and the complete release command set.
6. In parallel, close SwiftUI S2-S5 and replace the `swiftstring` RSS gate. S1
   remains withdrawn unless a later experiment captures a production failure.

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
# G0 current census command: not implemented
# G5 external-module command: not specified until U1 is selected
```

No release is claimed while either commented placeholder remains.
[INFERRED: release rule]
