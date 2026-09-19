# swiftgo completion specification — 2026-08-14

Status: proposed v1 completion contract, reviewed at
`42b157797aa8cd3c042ae32013c483a9aee9da13`. [PROVED: `git rev-parse HEAD`]

This document specifies the work remaining after the generator, the MLX U1a
slice, and the local SwiftUI product gates landed. It does not widen the ABI
surface. Dated reports remain evidence; `docs/specs/completion.md` was the living status
page when this was written and is now SUPERSEDED, its counts a 2026-08-13
snapshot. [READ: `docs/specs/completion.md:1-8`; INFERRED: document ownership]

Evidence tags are **[PROVED]**, **[READ]**, and **[INFERRED]**. A technical or
state claim without one of those tags is unsupported. [INFERRED: project
evidence rule]

## 1. Verdict

The measured call surface is locally green, but v1 is not complete. [PROVED:
baseline in section 2; INFERRED: v1 verdict] The remaining code work is
compatibility and release work, not another declaration-shape widening.
[INFERRED: ordered scope]

Five compatibility gates named by the existing policy are not closed by the
current generator: architecture refusal, availability, regeneration stability,
library-evolution refusal, and recording the generation matrix. [READ:
`docs/specs/compatibility.md:143-163`; current implementation evidence in
section 3] The policy's cache-key gate is not applicable because generation
does not use a persistent discovery cache. [READ: `cmd/swiftgo/main.go:102-129`;
`swiftgen/swiftgen.go:18-51`; INFERRED: no-cache disposition]

SwiftUI still needs a second macOS runtime. The current interactive evidence is
one physical machine running macOS 26.6.1 arm64; the configured second machines
were unreachable when last probed. [READ:
`docs/specs/s5-local-reverify-2026-08-14.md:10-39,166-181`]

## 2. Current baseline

The commands in this table were run from the reviewed checkout on macOS 26.6.1
arm64 with Go 1.25.0 and Apple Swift 6.4. [PROVED: `go version`, `sw_vers`,
`uname -m`, and the census readback]

| Gate | Observed result |
| --- | --- |
| `go build ./...` | exit 0. [PROVED] |
| `CGO_ENABLED=0 go build ./...` | exit 0. [PROVED] |
| `go test -count=1 ./...` | exit 0 for every package. [PROVED] |
| `go test -count=1 -tags swiftuioracle ./swiftui/` | exit 0 in 71.302 seconds. [PROVED] |
| `go test -count=1 -tags swiftuioracle ./example/swiftuicounter` | exit 0 in 42.241 seconds. [PROVED] |
| S3 execution manifest | 23 operations, 23 oracle passes, 23 mutation passes. [PROVED: `~/tmp/swiftgo-s3-execution-20260814.json`] |
| G0 fixture census | 58 accepted, 169 refused, 227 total. [PROVED: `~/tmp/swiftgo-completion-census-report-20260814.json`] |
| G0 CryptoKit census | 0 accepted, 527 refused, SDK-27 declarations against the host-26.6.1 image. [PROVED: same report] |
| G0 CoreML census | 0 accepted, 383 refused, SDK-27 declarations against the host-26.6.1 image. [PROVED: same report] |
| G5 MLX U1a | 3 accepted and 1080 refused; the accepted identities are `MLX.MLXArray.init(_: Swift.Int)`, `MLX.MLXArray.size.getter`, and `MLX.MLXArray.ndim.getter`. The differential passed, the cgo-disabled consumer printed `size=1 ndim=0`, and `otool -L` listed only `libSystem` and `libresolv`. [PROVED: replay of `~/tmp/swiftgo-g5-mlx-20260813-run2`; READ: `docs/specs/g5-mlx-u1a-2026-08-13.md:8-34`] |
| deterministic generation probe | Two fresh fixture generations were byte-identical. [PROVED: recursive diff returned no differences] |
| stale-output probe | A file left in the output directory survived regeneration. [PROVED: `stale-file-survived=yes`] |
| `go vet -unsafeptr=false ./...` | exit 0. [PROVED] |
| `go vet ./...` | exit 1 with 22 `unsafe.Pointer` diagnostics in `internal/objcblock` and `internal/swiftuiprobe`. [PROVED] |
| Darwin amd64 cross-build | failed with undefined `swiftcall` declarations, not with a deliberate platform refusal. [PROVED: `GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build ./...`] |

The fixture and framework census denominators remain honest even where the
accepted count is zero. [PROVED: census table] A zero accepted count is not
converted into a percentage or omitted. [INFERRED: reporting rule]

## 3. What is missing in the implementation

| Boundary | Current implementation | Missing contract |
| --- | --- | --- |
| interface provenance | `Decl` stores declaration facts but no interface format, compiler version, target triple, minimum OS, or library-evolution bit. Parser comment lines are skipped before declaration parsing. [READ: `swiftinterface/swiftinterface.go:105-158,200-228`] | Parse and retain the interface header; refuse generation when its provenance is absent or contradicts the requested target. [INFERRED] |
| library evolution | The parser does not read `-enable-library-evolution`. A live two-arm compile showed that the flag is present only in the evolution-enabled interface's `swift-module-flags` line. [PROVED: `~/tmp/swiftgo-completion-20260814-evolution`; READ: `swiftinterface/swiftinterface.go:200-228`] | External generation requires the retained flag; its absence is a named refusal before symbol probing. [INFERRED] |
| availability | Attribute collection keeps only whitespace-delimited tokens beginning with `@`; `Classify` handles emit-into-client, inlinable, async, actor, generic, and ObjC cases but has no macOS availability decision. [READ: `swiftinterface/swiftinterface.go:245-269,922-997`] | Parse complete `@available` clauses and apply a declared minimum-macOS target. [INFERRED] |
| generated matrix | `Generator` has module, package, library, declarations, probe flags, environment, and selection, but no compatibility input. `conformance.json` contains only module, total, accepted, and refused. [READ: `swiftgen/swiftgen.go:18-51,286-295`] | Record interface hash, compiler identity, target triple, minimum macOS, architecture, library-evolution status, and generator revision in both generated source and conformance JSON. [INFERRED] |
| load failure | Generated code opens the image and resolves every symbol from `init`; either failure panics. [READ: `swiftgen/swiftgen.go@786da74b1f5e:958-1042`] | Missing image, unsupported runtime, and missing symbol are expected compatibility errors returned by an explicit generated open operation. [INFERRED: API rule] |
| output ownership | The CLI creates the output directory and writes the current file map; it has no previous-output manifest or deletion pass. [READ: `cmd/swiftgo/main.go:129-141`; PROVED: stale-output probe] | Regeneration deletes only files owned by the previous generation and preserves unrelated files. [INFERRED] |
| architecture | The low-level implementation exists only for Darwin arm64, while common `swiftcall` files remain visible to other targets. [READ: `swiftcall/swiftcall_darwin_arm64.go:1`; `swiftcall/swiftcall_darwin_arm64.s:1`; `swiftcall/call.go:1`] | Unsupported targets fail at build time with a deliberate message naming Darwin arm64. [INFERRED] |
| vet | The scoped SwiftUI vet gate is green; repository-wide vet is red on the pointer analyzer. [PROVED: baseline table] | Run all other analyzers repository-wide and pin the reviewed pointer diagnostics so a new one cannot hide in an unrestricted exclusion. [INFERRED] |
| runtime range | The 23-operation and interactive counter gates ran on one macOS runtime. [READ: `docs/specs/s5-local-reverify-2026-08-14.md:166-216`] | Execute the same automated and interactive gates on a named second arm64 macOS runtime. [INFERRED] |

The physical counter pass found two defects not represented in the earlier
headless gate: a callee-saved `R27` clobber in inbound trampolines and an
incorrect scalar call to an Objective-C method taking `NSSize`. Both are now
fixed and pinned locally. [READ:
`docs/specs/s5-local-reverify-2026-08-14.md:40-164`;
`swiftui/trampoline_registers_darwin_arm64_test.go:15-49`;
`example/swiftuicounter/main_darwin_arm64.go:142-184`] This is evidence that the
second-runtime interactive gate is not interchangeable with another headless
test repetition. [INFERRED]

## 4. Definition of done

### 4.1 Generator and runtime

The generator/runtime track is done for v1 when every row is true. [INFERRED]

| Gate | Required result |
| --- | --- |
| declaration accounting | Fixture 58/227, CryptoKit 0/527, CoreML 0/383, and MLX U1a 3/1083, unless an intentional parser correction changes a denominator in its own reviewed milestone. Every input index occurs exactly once and every refusal has a non-empty stable reason. [INFERRED from the proved baseline] |
| differential | Every accepted fixture and selected MLX declaration has a generated Swift differential and at least one semantic or ABI mutation that makes it fail. [INFERRED] |
| V1 architecture | A generated package and the carrier reject every target except Darwin arm64 at build time with a message naming the supported target. [INFERRED] |
| V2 availability | Generation requires a minimum macOS target; declarations unavailable, introduced later, or obsoleted by that target are refused with a named reason. Every emitted symbol is probed again by the consumer's explicit open operation. [INFERRED] |
| V3 regeneration | Two generations from the same recorded inputs are byte-identical. Removing a binding removes its previously generated owned files; unrelated files survive. [INFERRED] |
| V4 cache key | Not applicable while there is no persistent discovery cache. Introducing one reopens V4 before that cache may ship. [READ: current no-cache implementation cited above; INFERRED: reopen rule] |
| V5 library evolution | An interface without `-enable-library-evolution` is refused before generation with that exact reason. [INFERRED from the proved header discriminator] |
| V6 matrix | Generated source and `conformance.json` record the interface and toolchain matrix, and the generated open operation enforces architecture and symbol presence. Swift compiler identity is provenance, not an equality check against the runtime. [INFERRED: selected policy] |
| load errors | Importing a generated package performs no `dlopen`, symbol lookup, or panic. Its explicit open operation returns contextual errors. After a successful open, emitted scalar calls and owning receivers use only the resolved handle. [INFERRED: selected API contract] |
| no shim | The separate cgo-disabled consumer runs and its linkage contains no compiled Swift shim. [INFERRED from the proved G5 gate] |

The generated public API is an explicit owning handle: `Open` returns a
`Library` and an error; top-level Swift functions and receiver constructors are
methods of that handle. The handle keeps its image loaded for process lifetime,
matching `swiftcall.Image`, which deliberately has no close operation because
resolved addresses would otherwise dangle. [INFERRED: selected generated API;
READ: `swiftcall/image.go:9-32`]

### 4.2 SwiftUI

The SwiftUI track is done for v1 when the selected compatibility denominator is
`K=2` arm64 macOS runtimes and every row passes on both. [INFERRED: selected
release denominator]

| Gate | Required result per runtime |
| --- | --- |
| automated inventory | 23 operations, 23 oracle passes, and 23 mutation passes in the S3 JSON artifact. [INFERRED from the current 23-operation inventory at `swiftui/supported.gen.go:14-39`] |
| package gates | Untagged repository tests, tagged `swiftui`, and tagged `swiftuicounter` all exit 0. [INFERRED] |
| interactive counter | Run the ordinary, non-smoke counter; use accessibility actions and readback to observe Add, a second Add, Reset, Add after Reset, Quit, and process teardown. No focus activation or key-window assumption is added for the gate. [INFERRED from the current physical protocol] |
| lifetime | Production and oracle builds retain eager, idempotent `Host.Close` and `View.Close`; S1 remains withdrawn unless a new production-topology failure is captured. [READ: `swiftui/host_darwin_arm64.go:417-433`; `swiftui/swiftui_darwin_arm64.go:548-556`; INFERRED: reopen rule] |
| inbound registers | `TestTrampolinePreservesX27` passes and the interactive run completes without a Swift runtime crash. [READ: `swiftui/trampoline_registers_darwin_arm64_test.go:15-49`; INFERRED: release gate] |
| no shim/no cgo | `CGO_ENABLED=0` build and consumer-artifact gates pass. [INFERRED from the current product contract] |

The first member is fixed as macOS 26.6.1 build 25G76 arm64. [READ:
`docs/specs/s5-local-reverify-2026-08-14.md:10-24`] The second member is **not
specified yet** because no second runner has been supplied. [PROVED: current
runner inventory; INFERRED: status] It must be an exact macOS version, build,
machine identity, and arm64 architecture before S5 execution begins. [INFERRED]

### 4.3 Repository and release

The repository track is done when one recorded candidate run satisfies all
local gates, both runtime records exist, generated documentation matches the
new API, and a versioned release can be reproduced from the recorded inputs.
[INFERRED]

The v1 Go baseline is Go 1.25.0 because `go.mod` requires it and the current
candidate gates pass with that toolchain. [READ: `go.mod:1-5`; PROVED: baseline]
The earlier Go 1.26.3 run remains historical evidence, not the minimum-version
gate. [READ: `docs/specs/s5-local-reverify-2026-08-14.md:191-219`]

## 5. Ordered milestones

Each milestone is independently landable. No milestone changes an accepted
declaration shape unless its gate explicitly changes a census. [INFERRED]

| ID | Mutation | Passing gate | Tooth |
| --- | --- | --- | --- |
| C1 interface envelope | Parse one interface header into format version, compiler identity, target triple, architecture, minimum OS, module name, and library-evolution status; pass this envelope with declarations instead of discarding it. [INFERRED] | The parsed envelopes from evolution-enabled and plain interfaces compiled from the same fixture differ in the expected retained evolution flag; malformed or missing mandatory header fields fail closed. [INFERRED from the live two-arm probe] | Remove `-enable-library-evolution` from the on-disk header after parsing tests are arranged; generation must go RED before `ProbeImage`. Corrupt the target triple; the architecture gate must go RED. [INFERRED] |
| C2 availability and target | Add a required minimum-macOS target to generation. Parse complete macOS `@available` clauses, including unavailable and obsoleted forms, rather than whitespace tokens. [INFERRED] | A real SDK declaration introduced after the selected target is refused with its declaration identity, required version, and selected target; a declaration available at the target remains eligible. Census accounting remains exact. [INFERRED] | Change the parsed introduction version across the selected target and read the report back from disk; accepted/refused accounting must change or the test fails. Delete an availability clause from the on-disk input; the pinned identity/reason must go RED. [INFERRED] |
| C3 explicit generated open | Replace generated `init` loading with an explicit `Library` handle and contextual errors. Move emitted functions and receiver construction onto that handle. Record and expose the compatibility matrix without adding an unload operation. [INFERRED] | Importing the package with a missing library does not panic. `Open` against a missing library, an image missing one required symbol, and an unsupported recorded matrix returns a named error; the valid fixture opens and its full differential passes. [INFERRED] | Restore one `init` panic and run the missing-library child: the parent must observe process failure and mark the mutation RED. Resolve one symbol into a package global instead of the handle; the two-library isolation test must go RED. [INFERRED] |
| C4 deterministic owned output | Generate in a temporary directory, write a deterministic ownership manifest, and replace only generator-owned files in the destination. Preserve unrelated files. [INFERRED] | Two fresh runs are byte-identical; a third run with a reduced binding set deletes only obsolete manifest-owned files; interruption before replacement leaves the prior generation intact. [INFERRED] | Seed one obsolete owned Go file and one unrelated file. Regenerate: retaining the first or deleting the second makes the test RED. Randomize declaration input order where order is semantically irrelevant; output bytes must remain unchanged. [INFERRED] |
| C5 named platform refusal | Make the carrier and generated packages fail deliberately outside Darwin arm64. The error must name the required platform instead of surfacing undefined carrier symbols. [INFERRED] | Native Darwin arm64 build stays green; Darwin amd64 and Linux arm64 fixture-consumer builds fail before link or execution and their output contains `requires darwin/arm64`. [INFERRED] | Broaden or remove one build constraint; an unsupported cross-build must unexpectedly proceed past the refusal and make the gate RED. [INFERRED] |
| C6 compatibility replay | Re-run G0 and G5 after C1-C5. Update their evidence records only if the recorded inputs and results are reproduced. [INFERRED] | Fixture 58/227, CryptoKit 0/527, CoreML 0/383, and MLX 3/1083; exact MLX identities unchanged; differential and cgo-disabled consumer green; no shim in linkage. [INFERRED from current baselines] | Retain the existing wrong-constructor-context, swapped-getter, closed-guard, missing-symbol, selection-mismatch, and malformed-manifest teeth. Each must still reach its intended anchor and go RED. [READ: `docs/specs/g5-mlx-u1a-2026-08-13.md:36-46`; INFERRED: replay rule] |
| Q1 repository vet | Run every vet analyzer except `unsafeptr` over `./...`; separately check the exact reviewed `unsafeptr` diagnostic allowlist. Do not suppress the entire package set. [INFERRED] | `go vet -unsafeptr=false ./...` exits 0 and the pointer-only report contains exactly the reviewed entries, currently 22 across two packages. [PROVED current counts; INFERRED future gate] | Add one new unsafe round trip outside the allowlist; the gate must go RED. Delete one allowlisted source site; stale allowlist membership must also go RED. [INFERRED] |
| S5.0 select the second runtime | Name one supplied arm64 macOS runner by exact product version, build, and machine identity. Do not infer a runtime from an installed SDK. [INFERRED] | The compatibility matrix is two named rows; both are reachable before any new code work starts. [INFERRED] | Substitute an SDK version or simulator for the runtime identity; validation must reject the row. [INFERRED] |
| S5.1 execute the matrix | Run the release commands, S3 manifest, artifact check, and interactive counter protocol on both selected runtimes. [INFERRED] | `K=2`, both rows green, both rows report 23/23 oracle and mutation passes, and both interactive records contain all six observations. [INFERRED] | Remove or rename one resolved Swift symbol in a fixture image; open must fail before a call. Skip one interactive observation; the result record must be incomplete rather than green. [INFERRED] |
| R1 public release contract | Update README, package docs, CLI help, and the living roadmap for the explicit generated open API, selection manifest, census command, support matrix, refusal accounting, and no-shim boundary. Compile and run every complete example. [INFERRED] | Documentation examples execute against the release candidate; no page claims support outside the two measured runtimes or outside the recorded accepted declarations. [INFERRED] | Change one documented flag, accepted identity, or expected output; the documentation example/readback gate must go RED. [INFERRED] |
| R2 final candidate | Run the complete command set in section 7 from a clean tree, retain outputs, verify the two runtime records, and prepare the first version tag. [INFERRED] | Every command has exit status and output, all denominators match, `git status --short` is empty, and no binary artifact is staged. [INFERRED] | Alter any pinned denominator or omit any command result; the audit parser must reject the candidate. [INFERRED] |

## 6. Out of scope for v1

| Shape or project | Disposition |
| --- | --- |
| CryptoKit and CoreML widening | Out. Their v1 result is the honest `0/527` and `0/383` census. Usefulness is supplied by the selected MLX U1a slice, not by changing a system-framework number. [INFERRED from the current user decision and proved censuses] |
| G4 protocol witness generation | Out. No MLX U1a declaration requires it. A future selected user that does reopens G4 with its own denominator and differential. [READ: `docs/specs/completion.md:71-73`; INFERRED: reopen rule] |
| general generics, async/actors, coroutine accessors, addressors, mutating methods, non-final class dispatch, arbitrary callbacks, and unsupported value types | Out. They retain named refusal reasons; a refusal is the finished v1 result. [READ: verdicts at `swiftinterface/swiftinterface.go:23-69`; INFERRED: v1 scope] |
| additional SwiftUI operations or generated SwiftUI | Out. The product denominator stays 23. [READ: `swiftui/supported.gen.go:14-39`; INFERRED: frozen surface] |
| Intel, Linux, arm64e, iOS, and pointer-authenticated targets | Out. V1 refuses them rather than attempting the arm64 convention. [READ: `docs/specs/compatibility.md:82-93`; INFERRED: architecture scope] |
| a compatibility matrix wider than two macOS runtimes | Out. More rows add evidence after v1; they do not block the two-row release. [INFERRED] |
| persistent discovery cache | Out. There is no cache to invalidate; adding one reopens V4. [READ: current generator/CLI paths cited in section 1; INFERRED] |
| moving generation to another repository | Out. Compatibility C1-C6 still require atomic parser, generator, runtime, and differential changes. [READ: `docs/specs/completion.md:13-45`; INFERRED] |

## 7. Final command set

The commands already implemented must all exit zero in one candidate run.
[INFERRED]

```text
go build ./...
CGO_ENABLED=0 go build ./...
go test -count=1 ./...
go test -count=1 -tags swiftuioracle ./swiftui/
go test -count=1 -tags swiftuioracle ./example/swiftuicounter
go vet -unsafeptr=false ./...
```

These six commands were executed successfully against the reviewed checkout;
the two tagged commands were run separately rather than concurrently because
both own AppKit process state. [PROVED]

The candidate run also executes the existing G0 census, G5 replay, S3 execution
manifest, deterministic regeneration test, pointer-diagnostic allowlist test,
and unsupported-platform negative builds. [INFERRED] C1-C5 must first make the
last three named compatibility gates executable; they are not claimed green by
this snapshot. [READ: section 3; INFERRED: release ordering]

Each of the two S5 runtime records contains host identity, toolchain identity,
all command outputs and statuses, the 23-operation artifact, the consumer
linkage readback, and the interactive counter observations. [INFERRED]

## 8. Open question and stop condition

The only external input not specified is the exact second macOS runtime. It is
settled by supplying a reachable arm64 machine and recording `sw_vers`, build,
and machine identity; an SDK, simulator, or second Xcode on the current host
does not settle it. [PROVED current absence; INFERRED experiment]

Stop before S5.1 if no second runtime is named. Continue C1-C6, Q1, and R1
because they are locally testable and do not depend on that machine. [INFERRED]

Stop and revise this plan if any of the following occurs: interface headers do
not reliably distinguish library evolution; availability cannot be retained
without changing the declaration denominator ambiguously; the explicit open API
cannot isolate two images; the MLX slice no longer closes at 3/1083; an owned
output cannot be distinguished from an unrelated file; or either selected
runtime changes the 23-operation SwiftUI result. [INFERRED: plan falsifiers]

The plan is complete only when the falsifiers are absent by evidence, not when
the milestones have code with their names. [INFERRED]

## Errata — 2026-08-22, generated-file names

[CORRECTED] Generated-file citations above use names changed by `9da3690`.
See `generated-file-rename-errata-2026-08-22.md` for the complete mapping and
the status of each cited line range. The original record is preserved above.

<!-- WITHDRAWN 2026-08-28: lines 71 — the row asserts that `Generator` carries
"module, package, library, declarations, probe flags, environment, and
selection" and that `conformance.json` "contains only module, total, accepted,
and refused". Re-checked at 9c213c3: `Generator` declares Module, Package,
Library, Header, MinimumMacOS, and `conformance.json` carries twelve keys, not
four. Both referents moved after the row was written, so the row describes a
tree that no longer exists and cannot be re-derived into one that does. The
citing commit 6c9fc874 carries a note reading model=claude-opus-5[1m]: it is
agent-authored, so no author can be asked what it meant. Retracted rather than
corrected, because correcting it would be writing a new claim under an old date. -->

## Errata — 2026-09-11, swiftgen.go split

[CORRECTED] Citations above name line positions in `swiftgen/swiftgen.go`
that the 2026-09-11 split of that file moved into other files of the same
package. See `docs/specs/swiftgen-split-errata-2026-09-11.md` for the complete mapping
and the status of each cited line range. The original record is preserved
above.
