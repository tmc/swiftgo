# swiftgo generic interop roadmap — 2026-08-14

Status: proposed project-completion contract. Reviewed against
`42b157797aa8cd3c042ae32013c483a9aee9da13` and the live worktree. Pre-existing
and concurrent changes in `cmd/swiftgo`, `swiftgen`, and `swiftinterface` were
left untouched. [PROVED: `git rev-parse HEAD` and `git status --short`]

This document changes the endpoint, not the existing evidence. The current
living roadmap defines completion as a narrow generator plus 23 direct SwiftUI
operations. This document defines completion as a generic Go-to-Swift system
capable of supporting framework-specific, idiomatic Go APIs without custom
Swift code. [READ: `docs/specs/completion.md:47-58,81-90`; INFERRED: new project
scope]

The enduring specification already requires direct calls with no Swift source,
shim, C wrapper, bridge library, cgo, or runtime toolchain. It currently lists
SwiftUI and Swift concurrency as non-goals. This roadmap removes those two
non-goals while retaining the no-shim rule. [READ: `docs/specs/spec.md:11-29`;
INFERRED: scope amendment]

Evidence tags are **[PROVED]**, **[READ]**, and **[INFERRED]**. An untagged
technical or state claim is unsupported. [INFERRED: project evidence rule]

## 1. Objective

Swiftgo is complete when it can generate and execute direct bindings for every
declaration inside a published Swift language and ABI envelope, against a
selected public Swift framework, using only Go code, Apple framework images,
Swift runtime metadata, purego, and checked-in Go assembly. The consumer build
and process contain no generated Swift source, project-owned Swift object,
project-owned dylib, `_cdecl` bridge entry point, or cgo dependency. [INFERRED:
project objective]

The generator is framework-neutral. Module-specific selection and Go API
policy may be supplied as data, but the parser, mangler, ABI planner, carrier,
runtime, and ownership engine contain no declaration-name exception that makes
one framework callable. [INFERRED: genericity contract]

The primary end-to-end workload is an idiomatic Go SwiftUI API with the breadth
of `github.com/tmc/swiftui`. Exact implementation parity is not required:
result-builder syntax may become explicit Go composition, custom Swift state
objects may become Go-owned state plus `Binding` closures, and Swift `App`
conformance may become Go-owned AppKit lifecycle. Observable behavior and the
selected public Go capabilities are the parity boundary. [INFERRED: SwiftUI
product contract]

“Any Apple Swift framework” does not mean that a declaration without a public
ABI entry point becomes callable. It means that every public declaration in an
input interface is accounted for exactly once, every declaration inside the
supported envelope is eligible without framework-specific code, and every
other declaration is refused with a stable reason. [READ:
`swiftinterface/swiftinterface.go:23-69`; INFERRED: universal accounting rule]

## 2. Non-negotiable boundaries

| Boundary | Contract |
| --- | --- |
| production artifact | A consumer is built with `CGO_ENABLED=0`; `go build -x` invokes no Swift compiler; recursive Mach-O dependency inspection finds only the consumer, Go/runtime dependencies, and Apple-provided images; the package tree contains no generated `.swift`, `.o`, `.a`, or bridge `.dylib`. [INFERRED] |
| development oracle | Tests may compile Swift fixtures and oracle executables. Those artifacts prove ABI behavior and must not be linked, loaded, embedded, or copied into the production consumer. [INFERRED] |
| declaration accounting | Each parsed input declaration has one original index and exactly one accepted or refused outcome. Zero accepted declarations is published. [READ: `swiftgen/swiftgen.go:126-153`; `docs/specs/completion.md:55-58`; INFERRED: retained rule] |
| differential | Every new accepted shape is called once through generated Go and once from compiled Swift with semantically comparable inputs and outputs. Symbol resolution or a non-crashing call is not sufficient. [READ: `docs/specs/spec.md:86-99`; INFERRED: retained gate] |
| mutation | Every accepted shape has an on-disk mutation that reaches its intended anchor and makes the differential fail. A mutation against an unbound declaration is not a gate. [INFERRED: test-teeth rule] |
| ownership | Every non-trivial value has a declared borrow, copy, take, destroy, retain, or release operation. Generated zero values and post-close calls fail before entering Swift. [READ: `swiftruntime/managed.go:14-45,95-151`; INFERRED: generated API rule] |
| threading | Every generated operation states whether it may run on any goroutine, a locked OS thread, the main thread, or a Swift executor. The implementation enforces the stated boundary. [INFERRED] |
| compatibility | The generated output records interface provenance, target architecture, minimum OS, library-evolution status, generator revision, selected declarations, and refusal reasons. [READ: `docs/specs/compatibility.md:22-64,131-163`; INFERRED: output contract] |

## 3. What exists today

| Layer | Current measured or implemented surface | Missing product capability |
| --- | --- | --- |
| call carrier | `Invoke` assigns integer and floating-point arguments independently, provides eight integer registers, eight vector registers, eight word stack slots, four integer result registers, four vector result registers, `x20` self/context, `x8` indirect result, and `x21` error. The implementation is Darwin arm64. [READ: `swiftcall/swiftcall_darwin_arm64.go:11-35,49-97,132-187`] | The carrier has no typed layout plan for packed sub-word spills, arbitrary aggregate chunks, coroutine frames, async continuation entry, or reverse Swift-call trampolines. [READ: `swiftcall/swiftcall_darwin_arm64.go:161-177`; `docs/specs/callbacks.md:136-190`; `docs/specs/concurrency.md:50-116`] |
| call description | `Shape` records self, indirect inputs/result, throws, closure context, stack use, inout, tuple result count, existential inputs, and SIMD use. [READ: `swiftcall/shape.go:3-76`] | The shape does not describe byte layout, ownership for each parameter/result, generic hidden arguments, witness arguments, async context, or result/error cleanup. [READ: same file; INFERRED: missing fields] |
| runtime | `Runtime` loads images and resolves symbols and types; `Type` exposes opaque-result lookup, runtime conformance, value-witness layout, copy, take, and destroy. [READ: `swiftruntime/swiftruntime.go:18-43,83-107,185-240,413-440,501-624`] | These mechanisms are not one public call-plan executor and are not generally emitted by `swiftgen`. [READ: `swiftgen/swiftgen.go:78-124`; INFERRED] |
| owned values | `ManagedValue` owns aligned, pinned stride storage and has explicit initialized, destroy, and discard states. Class retain/release and thrown-error extraction also exist. [READ: `swiftruntime/managed.go:14-45,83-178,192-216`] | There is no uniform generated representation for optionals, enums, tuples, collections, existentials, closures, async tasks, and borrowed values. [READ: `swiftgen/swiftgen.go:78-124`; INFERRED] |
| witnesses | Runtime conformance lookup is implemented; focused tests call fixture protocol requirements, including throwing, mutating, stack-spilling, and witness-table-sensitive cases. [READ: `swiftruntime/swiftruntime.go:413-440`; `swiftruntime/witness_call_darwin_test.go:99-212,290-352`] | The interface model has no protocol declaration kind, and the generator does not emit protocol requirement wrappers. [READ: `swiftinterface/swiftinterface.go:11-21`; `swiftgen/swiftgen.go:78-124`] (CORRECTED 2026-09-11, T1c lineage: the interface model does have a protocol declaration kind, `swiftinterface.KindProtocol` at `swiftinterface/swiftinterface.go:28-34`; it produces no Decl because a protocol declares no entry point to call. Requirement-dispatch wrappers are still not emitted, but a witness table is now acquired as a hidden call argument from the module's own extension facts, `swiftgen/conformance.go:24-29,257-288,318-366`.) |
| opaque and generic types | `TypeByMangledName` can instantiate known mangled generic types, and `OpaqueType` accepts a descriptor plus explicitly ordered metadata/witness arguments. The direct SwiftUI package already uses metadata, conformance, opaque results, and type erasure by hand. [READ: `swiftruntime/swiftruntime.go:99-130,213-240`; `swiftui/swiftui_darwin_arm64.go:244-317,479-548`] | The parser, mangler, planner, and generator do not derive a general substitution environment or opaque descriptor argument order. Generic declarations are refused. [READ: `swiftinterface/swiftinterface.go:974-978`; `swiftruntime/swiftruntime.go:213-219`] (CORRECTED 2026-09-11, T1b/T2b lineage: generic declarations are no longer refused as a class. Each is admitted one substitution at a time through the explicit `Generator.Substitutions` input, which is empty by default and so admits nothing on its own; the envelope and every refusal reason are named in `swiftgen/generic.go:171-278,328-551`. An opaque result is bound from the runtime opaque type descriptor rather than from its protocol, `swiftgen/emit_opaque.go:74-104`, with the admission envelope at `swiftgen/shape.go:567-598`.) |
| callbacks | The direct SwiftUI package has hand-written Go-to-Swift callback paths for Button and `ForEach`. [READ: `swiftui/button_darwin_arm64.go@9beda62ea839:101-208`; `swiftui/foreach_darwin_arm64.go:238-443`] | Native Swift closure parameters and returns do not have a generator-level representation, reverse trampoline catalogue, or general escaping-lifetime registry. [READ: `swiftinterface/swiftinterface.go:58-62`; `docs/specs/callbacks.md:136-236`] (CORRECTED 2026-09-11, C1a/C2c lineage: closures do have a generator-level representation. One nonescaping and four escaping function shapes are admitted by exact measured spelling, `swiftgen/shape.go:200-253`, and an escaping context is surfaced as an owned Go `*Callback` with `Close`, `swiftgen/emit_shape.go:631-757`. There is still no general catalogue: an unmeasured shape is refused by name, `swiftgen/shape.go:164,172-176`.) |
| Objective-C entries and blocks | The direct SwiftUI package calls AppKit through `objc_msgSend`, and `swiftobjc` measures and constructs Objective-C block layouts (CORRECTED 2026-08-21: cited `internal/objcblock`, removed in `cd064d2` as unimported; the layout is measured and fabricated in `swiftobjc`, and `swiftgen/objcblock.go` decides only which declarations take the route). The classifier gives `@objc` declarations a distinct refusal because selector dispatch uses `x0`, not Swift self in `x20`. [READ: `swiftui/host_darwin_arm64.go:57-70`; `swiftobjc/block_darwin.go:58-78,230-241`; `swiftinterface/swiftinterface.go:981-1010`] | There is no generator-level selector or block call plan. Treating an Objective-C entry as SwiftCC remains forbidden. [READ: `swiftinterface/swiftinterface.go:1003-1010`; INFERRED] (CORRECTED 2026-09-11, D2b lineage: a generator-level selector plan and a block plan both exist — `swiftgen/objcselector.go:83-168` derives a `swiftobjc.Plan` and `swiftgen/objcblock.go:51-61` selects the one measured block shape. The prohibition on treating an Objective-C entry as SwiftCC still holds and is now enforced by measurement rather than by convention: the mutation that routes the receiver through the Swift self register turns the gate red, `swiftgen/msgsend_teeth_darwin_test.go:19-35`.) |
| concurrency | A native Swift async entry was reached from non-Swift code in a recorded probe, and relevant task/runtime symbols resolved. [READ: `docs/specs/concurrency.md:50-99,165-180`] | Completion delivery to Go, actor entry, main-actor enforcement, reentrancy, and cancellation remain open product gates. [READ: `docs/specs/concurrency.md:76-116`] (CORRECTED 2026-09-11, A1/A2/F2 lineage: four of these five gates are implemented and gated — completion delivery at `swiftgen/async.go:552-663`, and actor entry, main-actor enforcement and reentrancy in `swiftmainloop/actor_darwin_arm64_test.go` and `swiftmainloop/mainactor_darwin_arm64_test.go`, recorded in `docs/specs/a2-actors-and-main-actor-2026-08-25.md`. Cancellation is honored only before enqueue; cancelling concurrently with completion was measured nondeterministic and removed, `swiftgen/async.go:540-551`.) |
| generator | The generator emits top-level bindings, owning final-class or resilient-struct receivers, scalar properties, exact accepted/refused identities, and selection-based external-module slices. [READ: `swiftgen/swiftgen.go:18-153`; `docs/specs/completion.md:62-79`] | General dispatch, generics, witnesses, closures, throws, async, actors, collection values, and many aggregate shapes remain refusals. [READ: `swiftinterface/swiftinterface.go:23-69,936-1040,1060-1260`] (CORRECTED 2026-09-11: generics, witness acquisition, closures, throws and async are no longer blanket refusals. Each is admitted for a named measured shape and refused by name outside it — generics `swiftgen/generic.go:171-278`, closures `swiftgen/shape.go:200-253`, throws `swiftgen/swiftgen.go@27dfeed4d60d:2624-2625`, inout `swiftgen/swiftgen.go@e65816bbe33e:2419-2449`, async and actor isolation `swiftgen/async.go:123-317`. General dispatch through a non-final class thunk, collection values and most aggregate shapes do remain refusals.) |
| direct SwiftUI | The checked-in direct package names 23 supported operations, each with an oracle and mutation. [READ: `swiftui/supported.gen.go:5-39`] | Twenty-three operations are a bootstrap corpus, not the SwiftUI product denominator in this roadmap. [INFERRED] |
| sibling SwiftUI target | The sibling checkout contains ten embedded bridge dylibs and 392 `_cdecl` declarations across 29 Swift files. It defines project-owned generic boxes, callback globals, observable state classes, views, and application delegates. [PROVED: `find ../swiftui -path '*/internal/embeddedbridge/*.dylib' -type f`; `rg -n '@_cdecl' ../swiftui --glob '*.swift'`; READ: `../swiftui/internal/swift/Sources/bridge_helpers.gen.swift:7-103`; `../swiftui/internal/swift/Sources/bridge_state.gen.swift:50-110`; `../swiftui/internal/swift/Sources/bridge_app.gen.swift:7-105`] | The no-bridge replacement must express the same selected behavior using Apple types, metadata, witnesses, closures, and Go/AppKit lifecycle; it may not recreate these project-owned Swift types in another artifact. [INFERRED] |

The sibling API denominator is **not specified yet**. Counting exported Go
identifiers does not identify aliases, platform variants, generated duplicates,
or behavioral capabilities. Milestone M0 creates and freezes the denominator
before a parity percentage may be published. [INFERRED: census requirement]

## 4. Architecture at completion

| Component | Responsibility |
| --- | --- |
| `swiftinterface` | Parse public declarations, lexical and extension provenance, generic signatures, attributes, availability, ownership, isolation, accessors, and interface provenance into a lossless declaration model. [INFERRED] |
| `swiftmangle` | Produce or discover every ABI symbol, descriptor, accessor, thunk, conformance, and metadata accessor required by an accepted plan; refuse when the name cannot be derived. [INFERRED] |
| ABI planner | Lower one declaration plus substitutions into a closed call plan: argument byte layout, register/stack placement, hidden metadata and witness arguments, self/context/task/result/error registers, ownership actions, and cleanup. It must not inspect the framework name. [INFERRED] |
| `swiftcall` | Execute a validated call plan and the finite reverse-trampoline catalogue on Darwin arm64 without allocating executable memory. [READ: `docs/specs/spec.md:101-113`; INFERRED: completed role] |
| `swiftruntime` | Resolve metadata, instantiate generic and opaque types, obtain conformances, allocate and manage values and existentials, bridge errors, retain/release references, and operate tasks/executors. [INFERRED] |
| Objective-C adjunct | Execute selector calls and construct/copy/release block objects for declarations whose retained interface facts select Objective-C convention. This path is separate from SwiftCC lowering and uses no custom compiled bridge. [READ: distinct convention in `swiftinterface/swiftinterface.go:981-1010`; INFERRED: completed role] |
| `swiftgen` | Convert eligible declarations into explicit owning or borrowing Go APIs, generated verification programs, refusal reports, and compatibility manifests. [INFERRED] |
| framework API layer | Apply module-specific naming, grouping, convenience types, and semantic composition outside the generic engine. `tmc/swiftui` is one consumer; generated low-level packages may be separate repositories. [INFERRED] |

The parser, mangler, ABI planner, carrier, runtime, generator, and differential
fixtures remain in this repository until their versioned boundary is proved.
Generated framework packages and hand-written idiomatic API layers may live in
downstream repositories. [READ: `docs/specs/spec.md:101-113`;
`docs/specs/completion.md:13-45`; INFERRED: repository boundary]

## 5. Definition of done

### 5.1 Generic call system

| Gate | Required result |
| --- | --- |
| typed lowering | Every accepted fixture signature lowers to a serializable call plan containing every explicit and hidden argument, exact byte width/alignment, register or stack location, result convention, ownership convention, and cleanup action. Unknown information is a refusal. [INFERRED] |
| carrier differential | Every plan class in the fixture catalogue matches compiled Swift and has a placement mutation that fails: integer, float, vector, packed stack, aggregate, indirect, self/metatype, context, witness, error, task, and return cutovers. [INFERRED] |
| runtime values | Trivial and non-trivial structs, tuples, enums, `Optional`, `String`, `Array`, `Dictionary`, class references, existentials, and opaque values survive copy/take/destroy balance tests with deliberate leak, double-destroy, and wrong-tag controls. [INFERRED] |
| generics | A generated wrapper calls generic functions and constructs generic nominal values from runtime metadata and conditional conformances. Substitution and witness order are recorded in the plan and mutated independently. [INFERRED] |
| dispatch | Generated direct, final-class, static/metatype, dispatch-thunk, and protocol-witness calls match Swift. Non-final dynamic dispatch is either implemented through measured metadata/vtable rules or retained as a named refusal. [INFERRED] |
| selectors and blocks | An `@objc` declaration is either emitted through a typed Objective-C selector plan or refused; it is never called as SwiftCC. Generated block parameters cover copy, dispose, capture, callback, and post-close behavior. [INFERRED] |
| closures | Generated native Swift closures support nonescaping and escaping parameters, returns, captures, reentry, callbacks from foreign threads, and deterministic release. Panics do not unwind through Swift. [INFERRED] |
| errors | Generated throwing calls return Go errors and release the Swift error object exactly once on success, failure, and conversion-error paths. [INFERRED] |
| concurrency | Generated async and actor-isolated calls support completion, cancellation, main-actor entry, reentrancy, and shutdown without taking unannounced ownership of the process-global Swift executor. [INFERRED] |
| artifact | A separate consumer passes the production-artifact boundary in section 2. [INFERRED] |

The fixture denominator for this expanded catalogue is **not specified yet**.
It becomes a number in B0, before any new declaration is admitted. [INFERRED]

### 5.2 Generator

| Gate | Required result |
| --- | --- |
| complete accounting | Every declaration in each selected `.swiftinterface` occurs exactly once in `conformance.json`, accepted or refused, with stable identity and non-empty reason. [INFERRED] |
| no module exceptions | Renaming an isomorphic fixture module changes symbols and identities but not eligibility or lowering. A module-name branch in the ABI engine fails the gate. [INFERRED] |
| explicit selection | Large frameworks may use a checked-in selection manifest for generated public surface. Unselected declarations remain counted and refused as `not selected`; selection never removes them from the denominator. [READ: `swiftgen/swiftgen.go:59-76,126-153`; INFERRED: generalized policy] |
| generation compatibility | Interface target, library evolution, minimum OS, declaration availability, symbol presence, and regeneration inputs are checked or recorded while generating. [READ: `docs/specs/compatibility.md:22-64,95-124`; `swiftgen/swiftgen.go@786da74b1f5e:620-634,1542-1551`] |
| runtime compatibility | Architecture, recorded generator/runtime compatibility, the running host's minimum OS, and symbol presence are enforced before a call. `RequireMacOS` exists and generated `Open` calls it before loading the image; `cryptokit.Open` also calls it first, but `coreaidelegates.Open` does not call it, so this gate remains unmet. [PROVED: `swiftcall/minimumos_darwin.go:36-56`; `swiftgen/swiftgen.go@27dfeed4d60d:3066-3082`; `internal/cryptokit/cryptokit.gen.go:182-196`; `internal/coreaidelegates/coreaidelegates.go@b06c46b7605f:53-64`; LIMIT: partial generated-package coverage] | (CORRECTED 2026-08-25, path-b `490a182` lineage: an executable population gate now derives every Open member from the go toolchain and requires `swiftcall.RequireMacOS` before `swiftcall.Open` in each — `swiftgen/runtimecompat_gate_test.go`, with a compiling-mutation tooth and a staleness tooth on exemptions. The LIMIT narrows but does not close: `internal/coreaidelegates` is exempted by name as a stale generation artifact — it was produced by a swiftgen predating the emission, and regenerating it needs the MacOSX27.0.sdk interface and CoreAIDelegates framework image, which no reachable host holds. The exemption errors loudly the moment coreaidelegates passes. Architecture enforcement remains transitive via swiftcall off-arm64 build refusal.) |
| runtime matrix | The first release names at least two arm64 macOS runtime rows (`K=2`) by product version, build, hardware, SDK, Swift runtime, and Go version. Every generated scenario and SwiftUI production gate passes on both. The exact second row is not specified until a runner is supplied. [READ: current external gap in `docs/specs/completion.md:81-90`; INFERRED: retained minimum] | (CORRECTED 2026-08-25, path-b `17def5b` lineage: the row is now externally blocked with self-announcing resolution — `internal/runtimematrix` validates runner records against the exact schema in `docs/specs/s5-compatibility-handoff-2026-08-13.md`, and `swiftgo runtime-matrix` captures host identity mechanically. Row 1 (macOS 26.6.2 / 25G83 / Mac16,6) is checked in as a skeleton awaiting its runner evidence; a second distinct complete record raises K and must pass validation or the gate names its defects. Duplicate measurements of one host cannot manufacture K=2.) |
| generated API | Import performs no image load or panic. An explicit open operation returns errors; owned values have idempotent `Close`; borrowed values cannot outlive their owner; concurrency safety is documented and tested. [INFERRED] |
| replay | The complete generation matrix is reproducible from recorded inputs. A denominator change requires a reviewed parser or input change, not an adjusted expected number. [INFERRED] |

### 5.3 SwiftUI product

| Gate | Required result |
| --- | --- |
| frozen target | M0 records the sibling commit, root-package public API inventory, example inventory, feature taxonomy, and overlay-package inventory. The root denominator and each overlay denominator are published separately. [INFERRED] |
| root parity | Every selected root capability is implemented without a custom Swift artifact, or the project explicitly withdraws the word “full.” No row is silently removed. [INFERRED] |
| behavior | Representative examples cover text and layout, controls and two-way state, dynamic collections, navigation, presentation, environment, animation, drawing, accessibility, application lifecycle, windows, menus, commands, and teardown. Each example has a semantic oracle and one mutation. [INFERRED] |
| physical UI | Controls are exercised by macOS accessibility or physical input against an ordinary production build. Programmatic callback invocation alone is not sufficient. [READ: `docs/specs/s5-local-reverify-2026-08-14.md`; INFERRED: retained gate] |
| lifecycle | Main-thread entry, callbacks, replacement, close during and after the pump, multiple windows, app termination, and callback teardown have production-topology tests. [INFERRED] |
| bridge absence | The sibling bridge directory may be absent; the build and all selected examples still pass. The resulting artifacts satisfy section 2. [INFERRED] |

The word “full” is therefore binary against the M0 manifest, not an estimate.
Until M0 lands, SwiftUI completion percentage is **unspecified**. [INFERRED]

### 5.4 Cross-framework generality

| Workload | Required proof |
| --- | --- |
| SwiftUI | Generic and opaque composition, existentials, closures, state, main-thread lifecycle, and high-level API parity. [INFERRED] |
| CryptoKit | A value-heavy public scenario using non-trivial or resilient values, static/generic operations, collection or buffer conversion, and deterministic output. The accepted count may no longer be zero for the selected scenario. [READ: `docs/specs/completion.md:75-79`; INFERRED: usefulness gate] |
| CoreML | A class-heavy scenario that loads a model, constructs typed inputs, performs prediction, reads typed output, and closes all owned values. If the selected public API is async, the async gate applies. [INFERRED] |
| external library | The existing selected MLX slice continues to generate and run without a shim; a larger MLX slice is optional evidence and does not substitute for Apple frameworks. [READ: `docs/specs/completion.md:71-73`; INFERRED] |
| SDK census | Every public Swift interface discoverable in the selected macOS SDK parses without loss of declaration accounting. Per-module accepted/refused numbers and reason histograms are published even when accepted is zero. [INFERRED] |

“Capable of powering an idiomatic API” is proved by an executable user
scenario, not by one scalar getter. The exact CryptoKit and CoreML declaration
identities and denominators are **not specified yet**; F0 selects them from the
live SDK and freezes their differentials before implementation. [INFERRED]

## 6. Ordered milestones

Each milestone is independently landable and runs through declaration parsing,
symbol discovery, lowering, execution, ownership, generation, differential,
and refusal accounting where those layers apply. Horizontal runtime work that
has no selected declaration and no differential is evidence work, not a
completed milestone. [INFERRED: delivery rule]

| ID | Independently landable slice | Passing gate | Mutation tooth |
| --- | --- | --- | --- |
| B0 expanded fixture and plan ledger | Add one fixture declaration for every currently claimed and planned call-plan class. Generate a machine-readable ledger before changing eligibility. Freeze total declarations and expected verdicts. [INFERRED] | The new exact denominator, identity list, and reason histogram are read back from disk; every declaration is indexed once. The number is unspecified until this lands. [INFERRED] | Delete one declaration after recording the ledger and duplicate another index; both make exact accounting RED. [INFERRED] |
| B1 typed call plan | Introduce one framework-neutral call-plan representation and route the already accepted scalar, receiver, property, float, stack-`Double`, indirect-result, and SIMD fixtures through it without widening eligibility. [INFERRED] | Existing accepted identities and differentials are unchanged; plan serialization is deterministic; the executor rejects incomplete plans. [INFERRED] | Drop `x20`, change `x8`, swap `F[0][0]` with `R1`, and shift one stack slot in separate mutations; each reaches its anchor and fails. [INFERRED] |
| B2 aggregate and packed lowering | Admit explicit frozen/resilient struct, tuple, homogeneous-float aggregate, sub-word stack, and register/indirect return cutover fixtures one shape at a time. [INFERRED] | Each selected declaration matches Swift on both sides of every cutover; non-selected aggregate shapes retain named reasons. The post-land census pins exact names and counts. [INFERRED] | Move each cutover by one word, misalign one stack value, and classify one non-trivial value by size instead of VWT flags; each differential fails. [INFERRED] |
| B3 enum, optional, and standard values | Add generated owned representations for `Optional`, payload/no-payload enums, `String`, `Array`, `Dictionary`, and `Set`; lower Swift variadics through their array representation. Use metadata and witnesses, not assumed Go layouts. [INFERRED] | Some/none, every enum case, Unicode string round trip, empty/non-empty collections, duplicate keys/elements, variadic calls, copy/take/destroy, and return/parameter paths match Swift with zero ownership imbalance. [INFERRED] | Corrupt the enum tag, skip one destroy, double-destroy a copy, pass an array buffer as the value, and reverse variadic order; semantic and balance controls fail. [INFERRED] |
| B4 inout and throws | Admit one trivial and one non-trivial `inout` call plus one value-returning and one void throwing call. Emit Go error handling and writeback. [INFERRED] | Successful and thrown paths match Swift; writeback happens once; errors and temporaries are released once. [INFERRED] | Pass the value instead of its address, suppress `x21`, skip writeback, and release the error twice; each control fails or is caught in an isolated child. [INFERRED] |
| D1 dispatch closure | Generate final-class/direct, static-metatype, measured dispatch-thunk, and protocol-witness calls. Parse protocol declarations and requirement order. Leave non-final dispatch refused until separately measured. [INFERRED] | Named fixture requirements cover nullary, arguments, mutation, throwing, stack spill, and associated metadata/witness inputs; direct Swift agrees. [READ: current low-level cases in `swiftruntime/witness_call_darwin_test.go`; INFERRED: generated gate] | Select the adjacent witness word, omit the self witness, swap metadata with witness, and call a static member with zero `x20`; each fails. [INFERRED] |
| D2 selectors, blocks, and delegates | Lower one `@objc` method through a typed selector plan and one capturing Objective-C block through the measured block layout. Add Go-owned Objective-C class/protocol realization for delegate callbacks needed by framework lifecycle. Keep every plan distinct from SwiftCC. [READ: measured block premise in `docs/specs/callbacks.md:83-134`; INFERRED: slice] | Receiver, selector, scalar/value arguments, return convention, block copy/dispose, capture routing, dynamic delegate method routing, foreign-thread callback, and close all match the Objective-C/Swift oracle. [INFERRED] | Put self in `x20`, omit the selector, use a global-block ISA for a capturing block, drop copy/dispose helpers, register the wrong method encoding, and call after close; each fails. [INFERRED] |
| T1 generic substitution | Parse generic signatures into requirements and substitutions. Instantiate one generic nominal and call one generic function using explicit metadata and conformance arguments. [INFERRED] | Two concrete substitutions with different layouts produce correct results from the same generated wrapper; conditional conformance presence and absence are both tested. [INFERRED] | Swap generic metadata order, reuse the first substitution's witness for the second, and admit an unsatisfied requirement; each goes RED. [INFERRED] |
| T2 existential and opaque values | Build, pass, return, open, copy, and destroy one existential; derive one opaque result from its descriptor and recorded argument order; erase a concrete `View` to `AnyView`. [INFERRED] | Type identity, witness dispatch, payload behavior, copy, and destruction match Swift for inline and boxed payloads. [INFERRED] | Corrupt the existential metadata word, witness word, opaque index, and descriptor argument order separately; each fails. [INFERRED] |
| T3 key paths and subscripts | Construct and own the key-path forms required by selected public APIs, and generate ordinary subscript getter/setter calls. Coroutine-only subscripts remain refused. [INFERRED] | Identity and writable key paths work for two root/value type pairs; indexed and keyed subscript get/set match Swift; copy/destroy balances. [INFERRED] | Swap root/value metadata, change a key-path component, call the setter entry as a getter, and route a coroutine accessor as an ordinary call; each fails. [INFERRED] |
| C1 nonescaping closures | Represent native thick closures as function/context pairs, add checked-in reverse trampolines for the finite signature catalogue, and generate one synchronous closure parameter and return. [INFERRED] | Capture, nested reentry, zero captures, scalar/value arguments, scalar/value results, and panic containment match Swift. [INFERRED] | Zero the context, swap function/context, return through the wrong trampoline, and allow a panic to escape; each fails in an isolated child. [INFERRED] |
| C2 escaping callbacks | Add a bounded, generation-safe callback registry and Swift copy/destroy hooks for escaping closure contexts. Generate Button-like and repeated asynchronous callbacks. [INFERRED] | A callback survives the initiating call, may arrive on a foreign thread, reenters Go safely, releases exactly once after cancellation/close, and is rejected after close. [INFERRED] | Remove the registry retain, reuse a generation number, omit destroy, and invoke after close; each fails its intended lifetime or routing assertion. [INFERRED] |
| A1 async completion | Execute one non-actor async fixture from Go and deliver success/error completion without a custom Swift adapter or global-executor takeover. [READ: reachability premise in `docs/specs/concurrency.md:50-99`; INFERRED: slice] | Completion reaches Go from the runtime-selected thread, result/error ownership balances, cancellation completes, and shutdown leaves no task or callback entry. [INFERRED] | Omit `x22`/async context setup as measured, drop the completion wake, complete twice, and cancel without releasing; each fails. [INFERRED] |
| A2 actors and main actor | Generate one actor-isolated call and one `@MainActor` call. Integrate main-thread execution with the existing SwiftUI pump without focus activation. [INFERRED] | Concurrent actor calls preserve Swift ordering; a suspending call admits reentry as Swift does; main-actor work executes on the main thread; cancellation and shutdown pass. [INFERRED] | Run the main-actor call on a worker, bypass actor enqueue, prohibit valid reentry, and stop the pump without its wake event; each fails. [INFERRED] |
| G1 complete interface and symbol model | Retain protocol, associated type, generic requirement, ownership, isolation, availability, opaque-result, extension, accessor, and interface-header facts. Add symbol forms only when a compiled fixture and demangler pin them. [INFERRED] | The complete expanded fixture and selected SDK inputs parse deterministically; every accepted call plan traces each symbol and hidden argument to retained source facts. [INFERRED] | Delete each retained fact from on-disk input in separate tests; acceptance must change to a named refusal, never a guessed default. [INFERRED] |
| G2 generated library contract | Emit an explicit library/runtime handle, typed owned/borrowed wrappers, explicit close, compatibility manifest, deterministic owned-output manifest, and generated differentials for B1–A2. [INFERRED] | Import has no side effects; missing image/symbol/version returns an error; two handles do not share symbols or values; regeneration removes only owned stale files. [INFERRED] | Restore init-time loading, resolve a symbol globally, use a value after handle close, and seed owned/unowned stale files; each negative gate fails. [INFERRED] |
| M0 SwiftUI migration census | Freeze one `tmc/swiftui` commit. Generate a manifest of root exported APIs, build-tag variants, examples, feature groups, bridge dependencies, and overlay packages. Map every row to direct-now, new generic capability, Go/AppKit implementation, or unresolved experiment. [INFERRED] | Root and per-overlay denominators are non-zero, exact, deterministic, and read from disk; every example references accounted capabilities. No percentage is published before this gate. [INFERRED] | Remove an exported declaration, duplicate an alias, hide a tagged file, and delete an example reference; census validation fails. [INFERRED] |
| S1 generated leaves and erasure | Replace hand-written symbol constants for text, images, shapes, basic controls, simple modifiers, and `AnyView` erasure with generated call plans. [INFERRED] | Named root examples render the same semantic/accessibility tree and snapshots; the old custom bridge is absent. Accepted SwiftUI identities are pinned. [INFERRED] | Swap two modifier symbols, wrong-order generic metadata, and omit one value destroy; each oracle fails. [INFERRED] |
| S2 generic composition | Generate stacks, groups, conditionals, tuples, dynamic collections, builders expressed as Go composition, and identity/key-path inputs using existing SwiftUI generic types. [INFERRED] | Empty, one, many, mixed, growing, shrinking, duplicate-key, and replacement trees match the Swift oracle and survive repeated teardown. [INFERRED] | Use the wrong tuple metadata, reuse a child after consume, corrupt collection identity, and skip a growth element; each fails. [INFERRED] |
| S3 state and controls | Implement Go-owned typed state and generated `Binding<Value>` closures for all M0 state value classes. Add text editing, toggle, picker, slider, stepper, focus, and validation callbacks. [INFERRED] | Programmatic set, physical user edit, Swift-to-Go callback, Go-to-Swift replacement, selection, focus, close, and post-close rejection pass for every selected value class. [INFERRED] | Bypass invalidation, swap get/set contexts, suppress a callback, reuse a closed registry entry, and mutate without generation change; each fails. [INFERRED] |
| S4 navigation, presentation, environment, and animation | Add navigation paths, sheets, alerts, popovers, menus, environment values, preferences, transactions, and animations required by M0. [INFERRED] | Representative multi-step examples observe presentation, dismissal, environment propagation, navigation mutation, animation completion, and restoration through accessibility/state readback. [INFERRED] | Route a dismissal to the wrong presentation, drop an environment value, reverse a navigation update, and remove animation completion; each fails. [INFERRED] |
| S5 app, scene, window, commands, and accessibility | Replace project-owned Swift app delegates with Go/AppKit lifecycle plus direct SwiftUI hosting. Implement selected windows, settings, menu-bar, commands, document or scene behavior, and accessibility modifiers. [INFERRED] | Ordinary production applications cover launch, multiple windows, menu commands, activation-independent automated lifecycle gates, accessibility actions/readback, quit, and teardown on the selected OS matrix. [INFERRED] | Wrong command routing, wrong window ownership, lost wake event, early host release, and missing accessibility attribute each make the intended gate fail. [INFERRED] |
| S6 root parity close | Port every remaining M0 root row and every root example; remove root bridge loading and Swift build fallback. [INFERRED] | Root manifest is 100% implemented, all examples pass, the bridge directory is absent, and artifact inspection passes. If any row remains unresolved, the gate is RED and “full” is not claimed. [INFERRED] | Restore one bridge symbol dependency, skip one example, or remove one manifest row; parity/artifact validation fails. [INFERRED] |
| F0 Apple scenario selection | From the live SDK, select and freeze one useful CryptoKit scenario and one useful CoreML scenario with exact declaration closure, assets, interface provenance, output semantics, and baseline Swift programs. [INFERRED] | Each scenario has a numbered declaration denominator, deterministic Swift oracle, and no unresolved input asset or runtime mismatch. [INFERRED] | Change an input declaration, SDK interface hash, model/hash vector, or expected identity; selection readback fails before generation. [INFERRED] |
| F1 Apple framework closure | Generate and run the F0 CryptoKit and CoreML scenarios through the same planner/runtime with no module-specific ABI code. [INFERRED] | Both cgo-disabled consumers match Swift, balance ownership, publish complete censuses, and have no custom Swift artifact. [INFERRED] | Rename each fixture-isomorphic module, corrupt one value witness, remove one symbol, and swap one selected type; each fails without adding a module exception. [INFERRED] |
| F2 SDK-wide accounting | Discover every public `.swiftinterface` in the selected SDK, parse it, classify it, and emit per-module and aggregate reports. Generation of every accepted declaration is not required for this accounting gate. [INFERRED] | Every discovered input has provenance, exact indexed accounting, stable reason histogram, and deterministic replay. Parser failure is reported as module failure, not zero declarations. [INFERRED] | Truncate one interface, remove one header, duplicate one declaration index, and change discovery order; the first three fail and the last preserves output bytes. [INFERRED] |
| R1 generic release candidate | Run all generic, SwiftUI, Apple-framework, compatibility, artifact, mutation, and OS-matrix gates from a clean candidate and publish the support envelope and refusal ledger. [INFERRED] | Section 5 is green; M0 root parity is 100%; F1 is green; F2 accounting is complete; no binary is staged; all evidence paths and inputs are reproducible. [INFERRED] | Delete one result, alter one denominator, insert one custom dylib, or omit one OS row; candidate validation fails. [INFERRED] |

## 7. Dependency order and cut lines

The dependency graph is: B0 → B1 → {B2, B3} → B4; B1 → {D1, D2}; B3 and
D1 → T1 → T2 → T3; B1 → C1 → C2 → A1 → A2 ("and D2" WITHDRAWN 2026-08-18: C1, C2 and A1 landed while D2 was still evidence work, and D2's own gate text at :185 demands the capture routing and foreign-thread callback C2 builds, so the edge pointed backwards; whether C2's closure-context lifetime registry generalizes to _Block_copy/_Block_release on a fabricated _NSConcreteMallocBlock was unmeasured; D2b-2 measured it on 2026-08-18 and the answer is that the SHAPE generalizes and the mechanism does not — a block is one word, not two, and the runtime does its own counting, so the registry is the same and the context object is not); all capability slices feed G1 and G2;
M0 may land after B0 and drives S1 → S2 → S3 → S4 → S5 → S6; F0 may land
after B0 and drives F1; G1 drives F2; G2, S6, F1, and F2 drive R1.
[INFERRED: dependency graph]

| Cut | Meaning |
| --- | --- |
| Cut A: generic synchronous core | B0–B4, D1–D2, T1–T3, C1–C2, G1–G2. It can generate substantial synchronous framework bindings but does not claim async or SwiftUI parity. [INFERRED] |
| Cut B: SwiftUI application core | Cut A plus A1–A2 and S1–S3. It can support ordinary reactive controls and dynamic view composition but does not claim full sibling parity. [INFERRED] |
| Cut C: full root SwiftUI | S4–S6. The root M0 manifest is 100% implemented with no custom Swift artifact. [INFERRED] |
| Cut D: generic Apple-framework release | F0–F2 and R1. SwiftUI, CryptoKit, and CoreML prove UI/generic, value-heavy, and class-heavy workloads through one engine. [INFERRED] |

No cut is called project completion before Cut D. [INFERRED]

## 8. Public API and policy contracts

The low-level generated API owns Swift values explicitly. Constructors return
an owned value and error; `Close` is idempotent; methods on zero or closed
values return an error without entering Swift; borrowed views name their owner
and cannot be retained beyond it. Values are not safe for concurrent use unless
the generated type says otherwise. [READ: current precedent in
`swiftgen/swiftgen.go:96-124`; INFERRED: generalized API]

High-level framework APIs may hide low-level ownership where one Go object can
own the complete Swift graph. They still expose deterministic `Close` at graph
or application boundaries and document main-thread and callback behavior.
[INFERRED]

Framework-specific API generation is a second pass over the accepted low-level
manifest. It may rename, group, wrap, and compose declarations; it may not alter
their ABI plans or turn a refusal into a call. A requested convenience whose
declaration closure is refused remains unavailable until the generic slice
lands. [INFERRED]

## 9. Terminal refusals and deferred targets

| Shape | Disposition |
| --- | --- |
| no public ABI symbol | Terminal under the no-custom-Swift rule. This includes bodies emitted only into Swift clients. A high-level API may reproduce behavior from other public primitives, but the declaration itself remains refused. [READ: `swiftinterface/swiftinterface.go:936-960`; INFERRED] |
| private, underscored SPI, or interface-absent declaration | Terminal for public generated packages. Reverse engineering may record evidence but does not change public support. [INFERRED] |
| new user-defined Swift nominal type or conformance | **Authorized 2026-08-19, amending "not emitted".** Runtime probes built a witness table (`cb9dc9c`) and struct metadata (`b7915ee`) from the ABI definitions; Swift read both and dispatched into Go, so the former constraint was a policy choice and not a measured limit. Construction and emission of Swift nominal types and conformances are now in scope, under four invariants this amendment does not touch: no cgo, no generated Swift source in the binding path, no project-owned dylib, no `_cdecl` bridge. Static emission into an object file remains UNEVIDENCED — every result to date is runtime construction into anonymous memory — and must be measured before it is claimed. Composing Apple-provided generic types, type erasure, closures, and existing runtime conformances remains the preferred route wherever it suffices. [PROVED: `internal/swiftuiprobe/scratch_darwin_test.go`, `metadata_darwin_test.go`; LIMIT: one host, DEV only, the protocol descriptor is still borrowed] |
| `_read` and `_modify` coroutine accessors | Deferred until an independently measured coroutine-frame and resume/destroy lifecycle exists. Ordinary get/set accessors continue independently. [READ: `swiftinterface/swiftinterface.go:904-933`] |
| noncopyable and move-only values | Deferred until the interface retains ownership modifiers and the planner proves borrow/consume operations. They are refused, never copied. [READ: `docs/specs/lowering.md:128-166`; INFERRED] |
| variadic generics and parameter packs | Deferred until their metadata and pack-expansion ABI is measured. Fixed-arity generated overloads may provide high-level behavior without claiming the original declaration. [INFERRED] |
| arm64e, Intel, iOS, watchOS, tvOS, visionOS, and Linux | Separate architecture/platform programs. This roadmap's first completion target remains macOS arm64; unsupported targets fail deliberately. [READ: `docs/specs/spec.md:8-9`; `docs/specs/compatibility.md:82-93`; INFERRED] |

Refusal is complete accounting, but it is not SwiftUI parity if an M0-required
behavior depends on the refused shape. The high-level denominator and the
language-envelope denominator remain separate. [INFERRED]

## 10. Open questions and settling experiments

| Question | Experiment | Stop condition |
| --- | --- | --- |
| Can every M0-required view composition be expressed using existing SwiftUI nominal/generic types plus `AnyView` and closures? [INFERRED] | For each bridge-defined `View`, record its public SwiftUI declaration closure and build a no-bridge Swift baseline using only those public types. Then reproduce it through direct calls. [INFERRED] | If no public declaration closure exists and behavior requires a new Swift `View` conformance, mark that M0 row unresolved and stop the full-parity claim. [INFERRED] |
| Can Go-owned state cover the sibling observable-state behavior without compiler-emitted `@Observable` metadata? [INFERRED] | Implement one `Binding<String>` and one selection-bearing text editor using Go storage plus generated closure contexts; test invalidation, editing, selection, replacement, and teardown. [INFERRED] | If SwiftUI does not observe updates without compiler-generated observation artifacts and no public `Binding`/registrar route works, stop S3 and revise the API or no-bridge rule. [INFERRED] |
| Can native escaping closures safely return from arbitrary Swift threads into Go? [INFERRED] | C2 calls the same registry/trampoline from the main thread, a Swift executor thread, and a foreign pthread; force GC and close races. [INFERRED] | Any path requires an unregistered thread to execute unsupported Go entry code, loses a callback, or cannot bound lifetime. [INFERRED] |
| Can async completion reach Go without owning the process-global executor? [READ: alternatives in `docs/specs/concurrency.md:76-99`] | A1 uses the default executor and C2 reverse entry; compare with compiled Swift across suspend, error, and cancellation. [INFERRED] | If completion requires installing a process-global executor hook, stop for an owner decision; do not take global scheduler ownership implicitly. [INFERRED] |
| Is non-final Swift class dispatch stable enough for generated bindings? [INFERRED] | Compile a library-evolution hierarchy with an override in a separately built module; compare direct symbol, dispatch thunk, and metadata/vtable routes across rebuilds. [INFERRED] | If the only successful route depends on undocumented offsets that change across the compatibility matrix, retain the named refusal. [INFERRED] |
| Does “full SwiftUI” include sibling overlay packages? [INFERRED] | M0 publishes root and each overlay as separate denominators and identifies which overlays bind Swift frameworks versus Objective-C frameworks. [INFERRED] | Do not combine them into one percentage until the owner selects the release denominator. [INFERRED] |
| What is the second macOS runtime row? [READ: `docs/specs/completion.md:81-90`] | Supply a reachable arm64 Mac, record exact host/toolchain identity, and run the complete generated and physical gate without focus activation. [INFERRED] | R1 remains blocked while only one runtime row exists; an additional SDK on the same host is not a second runtime. [INFERRED] |

## 11. Release evidence

The final candidate records, at minimum, these commands and generated evidence.
Commands for milestones not implemented yet are requirements, not claims of a
current pass. [INFERRED]

```text
go build ./...
CGO_ENABLED=0 go build ./...
go test -count=1 ./...
go test -count=1 -tags swiftuioracle ./swiftui/
go test -count=1 -tags swiftuioracle ./example/swiftuicounter
go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/
go vet -unsafeptr=false ./...
```

The candidate additionally runs the expanded fixture census, SDK-wide census,
SwiftUI M0 parity manifest, generated Swift differentials, mutation manifest,
CryptoKit scenario, CoreML scenario, cgo-disabled consumers, recursive Mach-O
dependency inspection, no-Swift-build trace, ownership balance tests, async and
callback race tests, physical SwiftUI checklist, and selected macOS runtime
matrix. [INFERRED]

Every generated report contains its schema version, input hashes, toolchain,
SDK, host runtime, target, generator revision, accepted/refused identities,
command status, and artifact paths. Missing evidence is a failed gate, not a
warning. [INFERRED]

## 12. What falsifies this roadmap

This plan is wrong if any required SwiftUI behavior needs a new compiler-emitted
Swift nominal type or conformance and cannot be expressed with public Apple
types, metadata, witnesses, closures, type erasure, or Go/AppKit lifecycle.
[INFERRED]

This plan is wrong if generic metadata, witness, closure, or async conventions
needed by the selected public APIs cannot be derived from retained interface
facts plus stable runtime entry points across the declared compatibility
matrix. [INFERRED]

This plan is wrong if entering Go from a Swift-created thread cannot be made
safe without cgo or a compiled adapter, or if async completion requires
unannounced process-global executor ownership. [INFERRED]

This plan is wrong if the same isomorphic declaration requires a module-name
special case in the ABI engine, if a mutation cannot reach an accepted call, or
if any production consumer loads a project-owned Swift artifact. [INFERRED]

At the first falsifier, stop and publish the exact failed declaration,
experiment, command, and output. Do not reduce a denominator, add a hidden
bridge, or rename a partial cut “complete.” [INFERRED]

## Errata — 2026-08-22, generated-file names

[CORRECTED] Generated-file citations above use names changed by `9da3690`.
See `generated-file-rename-errata-2026-08-22.md` for the complete mapping and
the status of each cited line range. The original record is preserved above.

## Amendment — 2026-08-25, withdrawal of the word "full" for SwiftUI root parity

Derived at HEAD `31c867d` (worktree `finish/rescope`). This banner exercises the
escape clause written into this document's own root-parity gate at
**:146** ("...or the project explicitly withdraws the word 'full.' No row is
silently removed."). Before this banner that clause had never been exercised:
`grep -rn` over `docs/specs` returns the clause itself and nothing else.

It supersedes, for the SwiftUI root product only:

- **:146** (root parity gate) — the "or" branch is now taken;
- **:202** (S6 root parity close) — "Root manifest is 100% implemented ...
  If any row remains unresolved, the gate is RED and 'full' is not claimed";
- **:220** (Cut C: "The root M0 manifest is 100% implemented");
- **:206 / :213** insofar as R1 and Cut D require "M0 root parity is 100%".

The original text above is preserved unedited.

### 1. What is withdrawn, and on what evidence

The project **withdraws the word "full"** for SwiftUI root parity. swiftgo no
longer claims, and no longer holds open as a pending obligation, that all 452
rows of the frozen M0 root census will be implemented.

The reason is the scope decision recorded in
`docs/specs/swiftui-framework-binding-scope-2026-08-22.md` (landed `9ecbeac`
per `swiftui-leaves-handoff-2026-08-22.md:10`): generator-direct binding of
SwiftUI **framework interface** declarations is out of scope for the current
one-image architecture, and neither a multi-module declaration closure nor a
multi-image runtime is being built. Its measurements, re-read at this HEAD:

| Measurement | Commit | Population | Result |
| --- | --- | --- | --- |
| B3 framework sole blockers | `136edca` | enum 1, String 2, Array 10 (direct-gate) | 0 gained / 0 lost / 0 changed |
| Receiver-property refusal label | `1b9e062` | 567 rows | 0 gained / 0 lost / 0 changed |
| Top-level callable-kind gate | `08166fe` | 769 callable rows (600 init, 164 property, 5 subscript) | 0 gained / 0 lost / 0 changed; all 769 conserved into 15 downstream families |
| Imported-extension provenance | `3983015` | 468 foreign-extension first blockers | 468 -> 0 first blockers; 343/5,152 accounting unchanged; 0 gained / 0 lost / 0 changed; 17 conserved into named downstream blockers, 9 of them receiver-wrapper |
| Compound all-gap request | `fffcc26` | — | **UNMEASURED.** Gaps are inputs to one another; gained/lost/changed are undefined, not 0/0/0 |

**Correction to the framing that reached this office:** these are not "five
zero-yield measurements." They are **four** zero-yield measurements plus **one
explicitly UNMEASURED** compound request. The `343 <= accepted <= 3,391`
envelope in that record is **not a ceiling** and must not be cited as
achievable yield. Anyone re-using this amendment must carry that distinction;
counting `fffcc26` as a zero is the exact overreach its own record refuses.

All five operate on the **5,495-declaration SwiftUI framework interface**
population (343 accepted / 5,152 refused; labels corrected by `5c96e58`
without changing the accounting). They do **not** operate on the 452-row M0
root census. That distinction is load-bearing below.

### 2. S6 restated as a reachable gate — S6-R

S6 as written at :202 is an absolute gate over a denominator the project has
stopped pursuing; it is unsatisfiable and was graded UNREACHABLE-PENDING at
`docs/specs/section5-gate-ledger-2026-08-25.md:310`. It is replaced, for
grading purposes, by **S6-R: product-surface parity**, a gate over the actual
shipped surface — the hand-written `swiftui` Go package plus its generated
leaves, i.e. the M0 -> S1 path the probe oracle already validates.

**Denominator sources (named, tracked, re-derived at `31c867d`):**

| Denominator | Source of record | Value at `31c867d` |
| --- | --- | ---: |
| Supported operations | `swiftui/supported.gen.go` (generated; DO NOT EDIT) and `internal/swiftuiprobe/testdata/v2/operations.json` | 48 |
| S1 call plans | `internal/swiftuiprobe/testdata/s1/callplans.json` `.calls` | 57 |
| S1 lookups | same file, `.lookups` | 25 |
| Direct-resolution identities | `internal/swiftuiprobe/testdata/v2/direct_resolution.json` (ledger_version 2, derived_at_commit `a722440`) | per-file, `rule` requires every Swift call the tree makes to be accounted by exactly one of the two ledgers |

These are numbers today, but they are **not frozen**: this surface grows (the
ledger's Amendment 8 ruling, `section5-gate-ledger-2026-08-25.md:355-372`,
deliberately makes the runtime-matrix runner track the *current* denominator
rather than a pinned historical one, precisely so a gate cannot go green over
a shrinking question). S6-R therefore has a moving denominator by design.

**What would make S6-R a fixed number:** an S6-R freeze commit that pins these
four manifests the way M0 pinned `frozenCommit`
(`internal/census/testdata/swiftui-census-manifest.json` `.frozenCommit` =
`9360e261810c94a3fe196b27a26644eb4de00db5`), together with the closing of U5
(`u5-generator-migration-scoping-2026-08-25.md`, ForEach plumbing outstanding),
which is still adding call plans. **No such freeze exists and this banner does
not invent one.** Until it does, S6-R is gradable as a ratio against the live
manifests but must not be reported as "N of a fixed M."

### 3. Which M0 root rows move out of scope — NOT ENUMERABLE; this is a finding

The :146 clause says **"No row is silently removed."** Honoring it requires
naming every M0 root row this withdrawal moves out. **That enumeration cannot
be produced today**, and rather than paper over it:

**Finding A — the census carries no refusal mechanism.** Every element of
`internal/census/testdata/swiftui-census-manifest.json` `.root.decls[]` has
exactly six fields, re-derived at this HEAD:
`disposition, file, group, kind, milestone, name`. There is no field naming
why a row is unreachable, so no per-row exclusion can be read off the census.

**Finding B — the two populations have never been joined.** The census's 452
rows are the sibling `swiftui` **package's public API**. The scope decision's
5,495 rows are **SwiftUI framework interface declarations**. Nothing in
`docs/specs` maps one onto the other. A zero-yield result on a framework-decl
family therefore does *not* mechanically exclude any named census row.

**Finding C — the premise that would have supplied the enumeration is
withdrawn.** `docs/specs/s6-redenomination-2026-08-25.md` proposed excluding
the 390 generic rows, then withdrew that premise in its own second banner
("Correction 1"): the census maps generic rows to **capability** milestones
(re-derived here from the manifest, exactly matching: B3 153, B2 79, C2 76,
T2 41, T1 26, D2 11, C1 4 = 390), and several of those capabilities are live
work, not refusals — `b3-framework-sole-2026-08-22.md:97` declines B3's
framework yield as *acceptance yield* while keeping the capability. Excluding
those rows to make S6 reachable "risks DISCARDING REACHABLE WORK ... the
inverse of silent removal and just as wrong."

**Consequence, stated plainly: this amendment removes ZERO rows from the M0
root census.** The census stays at 452 with its published distribution
(direct-now 15, generic 390, go-appkit 46, unresolved-experiment 1 — re-derived
from the manifest at this HEAD). What is withdrawn is the *claim* and the
*obligation*, not any row. The `s6-redenomination` per-row enumeration join
remains the open work item that would let rows be moved out legitimately; it
is a prerequisite for any future narrowing, not for this withdrawal.

### 4. What swiftgo will and will not claim after this amendment

**Will claim:**

- A cgo-free, no-generated-Swift, no-project-dylib SwiftUI product surface of
  48 operations / 57 call plans / 25 lookups at `31c867d`, each with the
  oracle and mutation named in `swiftui/supported.gen.go`.
- That every Swift call the shipped tree makes is accounted by exactly one of
  the two ledgers (planner + direct-resolution).
- Generator health where a single module supplies the declaration closure
  (e.g. the CryptoKit manifest's 71 accepted / 451 refused).

**Will not claim:**

- "Full SwiftUI support," "full root parity," "100% of the M0 root manifest,"
  or any percentage against the 452-row census. The census's own
  `noPercentagePublished` flag already refuses published percentages; this
  banner extends that refusal to the parity claim itself.
- High-level SwiftUI API parity (`section5-gate-ledger-2026-08-25.md:56`
  already records "not claimed anywhere"; that stays true).
- That the 390 generic rows are refused. They are **not adjudicated**. Their
  status is unknown-pending-enumeration, and saying otherwise is a defect.
- Any yield figure derived from the `3,391` envelope.

**Effect on R1 and Cut D:** R1's ":206" precondition "M0 root parity is 100%"
is replaced by "S6-R is green and this withdrawal banner is in force." Cut D
(:221) is thereby reachable. Cut C (:220) as originally worded is **not**
reachable and is not being pursued; it is superseded by S6-R, not achieved.

### 5. Reversibility and falsifier

This withdrawal is **REVERSIBLE**, and inherits the falsifier of the decision
it rests on. If a **verified multi-module declaration closure** ever exists
(built for any other reason), with the owning module's initializer and member
declarations available to receiver formation plus correct multi-image symbol
routing, then:

1. **Re-run all five measurements** against the then-current SwiftUI
   interface. Do **not** assume the 5,495 population, the 343/5,152 baseline,
   the family sizes (1/2/10, 567, 769, 468/17/9), or the zero-yield results
   still hold. Populations drift.
2. A later non-zero accepted-index delta with **no lost and no changed**
   previously accepted bindings reopens the scope decision, and reopening it
   reopens this withdrawal.
3. `fffcc26` must be re-attempted as a measurement, not re-cited as a zero.

Reversal restores the :146 gate's first branch; it does not automatically
restore the word "full," which would require the enumeration join of section 3
to exist so that parity can be stated per-row.

---

## 2026-08-25 — G2's join is now MEASURED, and G2 stays PARTIAL

**Applies to:** the `G2 generated library contract` row, re-derived with
`grep -n "G2 generated library contract"` as **:195** at the time of writing.
The row's text is **unchanged** by this banner. Full record:
`docs/specs/g2-join-measured-2026-08-25.md`.

The consolidation gate `TestG2ContractIsConsolidated` mapped each of this row's
14 requirements to a test and checked only that the test's NAME existed. Its
author disclosed that the mapping was asserted rather than measured; a later
review found that the gate's "planted positive 2" never called the checker at
all, so the gate's PASS rested on two `t.Log` lines.

Both are closed. Each of the 14 requirements now names a MUTATION — 11 joined
by name to `mutationManifest` (whose entries are pinned to the tagged suite by
`TestMutationManifestIsTheTaggedSuite`, and whose runners refuse any red that is
not the named gate), and one carried by an untagged in-package tooth that must
call the same checker function as its gate. Three tagged mutation cases were
added to `TestG2mManifestMutationTeeth` for the three requirements that had no
mutation anywhere in the tree. The planted positive now runs the extracted
checker `g2Violations` on four planted defects and requires the specific message
each must yield.

**G2 remains PARTIAL, not PROVED**, and the residue is named:

1. Two mutations are narrower than their requirement's words — the differential
   span "B1–A2" and two of the three thirds of "missing image/symbol/version".
   Both are recorded per-entry and printed on every run.
2. **The join is by record, not by execution.** G1's gate holds its teeth
   in-process; G2's mutations fork a child `go test` and live behind the
   `swiftgenmutation` tag, so the untagged gate verifies the join while the
   measurement happens in the tagged run. G2's join is still weaker than G1's,
   in exactly this respect.

## Errata — 2026-09-11, swiftgen.go split

[CORRECTED] Citations above name line positions in `swiftgen/swiftgen.go`
that the 2026-09-11 split of that file moved into other files of the same
package. See `docs/specs/swiftgen-split-errata-2026-09-11.md` for the complete mapping
and the status of each cited line range. The original record is preserved
above.
