# swiftgo completion specification

> **Historical specification.** This file preserves the baseline, decisions,
> corrections, and experiments recorded on 2026-08-13. Its state tables were
> superseded as G1-G3 work landed. The current governing roadmap is
> [`generic-interop-roadmap-2026-08-14.md`](generic-interop-roadmap-2026-08-14.md); `completion.md` was superseded in turn on
> 2026-08-18. Do not use the counts or “next” statements below as current
> state.

Status: draft. Written against `8b3c2b5dfc35b32f29c1e73975c9c4e19f0cd4ba`.
[PROVED: `git rev-parse HEAD`]
Target: macOS 26.6.1 arm64, Xcode macOS 27.0 beta SDK, Apple Swift 6.4.
[PROVED: commands in §1.1]

Evidence tags: **[PROVED]**, **[READ]**, and **[INFERRED]**.
`docs/NEXT.md` is evidence of prior intent, not current state. [READ:
`docs/NEXT.md:1-5`]

## VERDICT

The project is not complete on either track. [PROVED: the required untagged
suite and tagged SwiftUI suite both failed]

The generator is a correct narrow vertical slice for ten fixture declarations,
not yet a useful system-framework binding generator: it binds 10 of 223 fixture
declarations, 0 of 527 CryptoKit declarations, and 0 of 383 CoreML declarations.
[PROVED: live generation in §1]

The `swiftui` package is a product, not merely a proving ground. It exports a
23-operation inventory, documents an ownership boundary, and has a working
counter example. [READ: `swiftui/supported.gen.go:14-39`;
`swiftui/doc.go:1-6`; `example/swiftuicounter/main_darwin_arm64.go:3-8`]
Its build-mode fork in `Close` is a correctness defect in the test strategy:
oracle builds defer native destruction, production builds do not, so the tests
do not run the production lifetime policy. [READ:
`swiftui/swiftui_darwin_arm64_test.go:26-30`;
`swiftui/host_darwin_arm64.go:409-429`;
`swiftui/swiftui_darwin_arm64.go:553-565`]

CORRECTION (2026-08-13, after independent review): an earlier revision of this
section called that fork a release blocker on the strength of the three tagged
failures. That inference was wrong and is withdrawn. The two post-`PASS`
SIGSEGVs occur with `deferHostClose` and `deferViewClose` *true*, so they cannot
demonstrate an eager-close hazard. [READ:
`swiftui/swiftui_darwin_arm64_test.go:26-30`] `TestVisibleHostOracle` is
tautological rather than corroborating: deferred `Close` deliberately skips
`delete(h.app.hosts, h)` while the test asserts immediate emptiness. [READ:
`swiftui/host_darwin_arm64.go:414-416`;
`swiftui/swiftui_darwin_arm64_test.go:1127-1140`] The harness itself runs every
test inside `NSApplication.run` and calls `os.Exit` from within its own pump
callback, so the crash site is harness shutdown. [READ:
`swiftui/swiftui_darwin_arm64_test.go:100-116`] Whether any production lifetime
hazard exists is unproven and is what S0 must decide.

The next month should go to `swiftui`, with scope limited to lifetime,
threading, teardown, and release gates. [INFERRED: a public package with a known
use-after-close or teardown hazard has higher immediate cost than adding a new
generator shape]
The argument against this choice is that hand-written SwiftUI ABI work does not
advance `swiftinterface -> swiftmangle -> swiftcall -> swiftgen`, and another
month can leave the project's defining generator at zero declarations for both
named system frameworks. [INFERRED from the live census and the hand-written
symbol calls in `swiftui/swiftui_darwin_arm64.go:91-115`]

## 1. Baseline of record

### 1.1 Host and toolchain

The measurements below ran on macOS 26.6.1 build 25G76, arm64, with Apple Swift
6.4 and the macOS 27.0 beta SDK. [PROVED]

```text
$ sw_vers
ProductName:            macOS
ProductVersion:         26.6.1
BuildVersion:           25G76

$ xcrun swiftc --version
swift-driver version: 1.168.6 Apple Swift version 6.4
(swiftlang-6.4.0.30.4 clang-2100.3.30.1)
Target: arm64-apple-macosx26.0

$ xcrun --sdk macosx --show-sdk-path
/Applications/Xcode-beta.app/Contents/Developer/Platforms/MacOSX.platform/Developer/SDKs/MacOSX27.0.sdk
```

### 1.2 Required build and test gates

| Command | Observed result |
| --- | --- |
| `go build ./...` | exit 0, no output. [PROVED] |
| `CGO_ENABLED=0 go build ./...` | exit 0, no output. [PROVED] |
| `go test -count=1 ./...` | exit 1: `TestLargeStringBalance` measured 4992 KB RSS growth over 500000 cycles, limit 4096 KB; all other reported packages passed. [PROVED] |
| `go test -count=1 -run '^TestLargeStringBalance$' -v ./swiftstring` | exit 0 on an immediate focused rerun. [PROVED] |
| `go test -count=1 -tags swiftuioracle ./swiftui/` | exit 1 after 106.058 s: `TestLifecycleOracle` and `TestHostOracle` printed their success marker and then crashed in `TestMain`'s AppKit pump; `TestVisibleHostOracle` failed because one host remained registered after `Close`. [PROVED] |
| `go test -count=1 -tags swiftuioracle ./example/swiftuicounter` | exit 0, package passed in 4.880 s. [PROVED] |

The untagged suite failure is nondeterministic on the evidence collected here,
not waived: the same focused test passed once after failing in the suite.
[PROVED: the two observed results] A release gate is green only when the exact
required command is green; a focused rerun does not replace it. [INFERRED from
the purpose of a whole-suite gate]

The three tagged failures were:

```text
--- FAIL: TestLifecycleOracle (0.18s)
    lifecycle child: exit status 2: swiftgo v2 lifecycle oracle active
        PASS
        SIGSEGV: segmentation violation
        ...
        github.com/tmc/swiftgo/swiftui.TestMain
            swiftui/swiftui_darwin_arm64_test.go:116

--- FAIL: TestHostOracle (0.45s)
    Host child: exit status 2: swiftgo v2 Host oracle active
        PASS
        SIGSEGV: segmentation violation
        ...
        github.com/tmc/swiftgo/swiftui.TestMain
            swiftui/swiftui_darwin_arm64_test.go:116

--- FAIL: TestVisibleHostOracle (0.30s)
    visible Host child: exit status 1:
        visible host remains registered after Close: got 1, want 0

FAIL github.com/tmc/swiftgo/swiftui 106.058s
```

The first two failures occur after the child test prints `PASS`; the evidence
locates the crash in the still-running AppKit pump, not in the semantic oracle.
[PROVED: output above] The evidence does not identify which native object is
invalid. [PROVED: no native object identity was captured]

### 1.3 Live generator census

The fixture was compiled with `-language-mode 5 -emit-library
-enable-library-evolution -emit-module-interface`, matching the generator's
own fixture setup. [READ: `swiftgen/swiftgen_darwin_test.go:50-78`]
The system inputs were the SDK's `arm64e-apple-macos.swiftinterface` files and
the installed framework binaries. [PROVED]

```text
$ go run ./cmd/swiftgo gen .../swiftfixture.swiftinterface \
    swiftfixture .../libswiftfixture.dylib -o .../generated-fixture
10 bound, 213 refused

$ go run ./cmd/swiftgo gen \
    $SDK/.../CryptoKit.swiftmodule/arm64e-apple-macos.swiftinterface \
    CryptoKit /System/Library/Frameworks/CryptoKit.framework/CryptoKit \
    -o .../generated-cryptokit
0 bound, 527 refused

$ go run ./cmd/swiftgo gen \
    $SDK/.../CoreML.swiftmodule/arm64e-apple-macos.swiftinterface \
    CoreML /System/Library/Frameworks/CoreML.framework/CoreML \
    -o .../generated-coreml
0 bound, 383 refused
```

The refusal totals and dominant reasons were: [PROVED]

| Input | Bound/total | Refusal census |
| --- | ---: | --- |
| fixture | 10/223 | 116 non-functions; 30 instance members with unmeasured self; 9 float/vector; 8 stack arguments; 5 throws; 3 generic; 3 Array; remaining 39 across named lower-frequency reasons. [PROVED] |
| CryptoKit | 0/527 | 344 non-functions; 80 generic; 59 extension members; 10 throws; 8 instance methods; 8 mutating methods; 8 inout parameters; 7 static methods; 3 inlinable. [PROVED] |
| CoreML | 0/383 | 167 non-functions; 158 extension members; 27 generic; 10 async; 5 Swift extension members; 4 static methods; 4 `MLTensor` parameters; 4 instance methods; 2 opaque numeric parameters; 2 inout parameters. [PROVED] |

The generator emits no differential test when zero declarations are bound,
specifically to avoid an empty passing test. [READ: `swiftgen/swiftgen.go:144-153`]
Therefore CryptoKit and CoreML have census evidence, not call-correctness
evidence. [INFERRED from zero emitted calls]

## 2. Meaning of complete

Completion is two independent verdicts. [INFERRED from the different code paths
and gates]

| Track | v1 definition of done |
| --- | --- |
| generator | The frozen fixture census is 12 of 223 named declarations bound, which is what G1 landed with no fixture declaration added; every other declaration has one stable named refusal; every bound declaration passes the generated Swift differential; milestones G0-G5 below pass their named gates and mutations; one external user-owned Swift module passes `swiftgo gen` and `swiftgo verify`; both system-framework censuses are published even if still zero. [INFERRED: proposed acceptance contract] |
| `swiftui` | All 23 entries in `swiftui.Supported` have their named oracle and mutation present; `go test -count=1 -tags swiftuioracle ./swiftui/` exits 0 with zero `FAIL`; `go test -count=1 -tags swiftuioracle ./example/swiftuicounter` exits 0 with its oracle and wrong-action mutation; production and oracle builds use the same `Host.Close` and `View.Close` lifetime policy; the consumer artifact gate observes stock SwiftUI and no compiled Swift bridge; the lifetime/thread contract in S2 is documented and tested. [READ: inventory count and names at `swiftui/supported.gen.go:14-39`; artifact checks at `swiftui/artifact_darwin_arm64_test.go:44-99`; INFERRED: proposed acceptance contract] |

The denominator stays at 223 through G1 and G1b, neither of which adds a
fixture declaration; G2 is the first milestone that moves it, to 225. [PROVED:
G1 landed at 12/223 in `4b16bb2`; INFERRED for G1b and G2]
The denominators after later milestones are not specified yet because the
fixture declarations needed to cover receiver, accessor, and witness shapes
have not been frozen. [READ: the current fixture has probes for these shapes at
`internal/fixture/fixture.swift:320-560`, but no completion fixture manifest]
Writing a later `N of M` now would invent both numbers. [INFERRED]

## 3. Track 1: generator

### 3.1 Assessment of the old next three

| Candidate | Current verdict |
| --- | --- |
| resilient struct instance methods, address in `x20` | Still the right first receiver widening, but not the next generator change. The mangler accepts a nominal context, while `swiftgen.bind` rejects every member and emits `self=0`. [READ: `swiftmangle/function.go:20-24`; `swiftgen/swiftgen.go:174-180,367-405`] The fixture census contains 30 such refusals. [PROVED] |
| property get/set | Still the right accessor boundary, with `_read` and `_modify` refused. [READ: `swiftmangle/accessor.go:13-23`] It is not ready to wire directly: parsed property declarations currently have an empty name in the live fixture output, and classification says no accessor symbol is mangled or called. [PROVED: `swiftgo inspect`; READ: `swiftinterface/swiftinterface.go:845-861`] Parser retention of property name and type is therefore part of the milestone. [INFERRED] |
| protocol requirements through witness tables | Still the right resilient dispatch widening, but it is the least generator-ready of the three. Witness index arithmetic and calls exist in Darwin tests, while the public runtime only returns a conformance table and calls its contents ABI-private. [READ: `swiftruntime/witness_index_darwin_test.go:112-242`; `swiftruntime/witness_call_darwin_test.go:99-343`; `swiftruntime/swiftruntime.go:413-435`] `swiftinterface` has no protocol declaration kind. [READ: `swiftinterface/swiftinterface.go:11-21`] |

The old ordering omitted a smaller connected slice: `swiftcall.Invoke` already
has independent integer and floating-point register files and reads `v0-v3`,
but classification refuses floats and emission uses only the seven-word integer
`Call` path. [READ: `swiftcall/swiftcall_darwin_arm64.go:132-186`;
`swiftinterface/swiftinterface.go:1018-1035`;
`swiftgen/swiftgen.go:380-405`] Scalar `Double` therefore precedes the three old
widenings. [INFERRED: it changes fewer layers and already has differential
lower-layer coverage]

### 3.2 Ordered milestones

| ID | Independently landable mutation | Passing gate | Tooth mutation |
| --- | --- | --- | --- |
| G0 census gate | Add one reproducible command or test that compiles the fixture, generates all three censuses, records bound names and refusal-reason counts, and fails on an unnamed refusal. Do not change binding policy. [INFERRED] | Exact current baseline: fixture 10/223, CryptoKit 0/527, CoreML 0/383 on the recorded SDK; every total equals bound plus refused. [PROVED baseline; INFERRED gate] | Delete one parsed declaration from the census input, and separately replace one refusal reason with empty text; each mutation must make the gate red. [INFERRED] |
| G1 scalar `Double` (revised 2026-08-13) | Eligibility is defined by ABI shape, not fixture naming, and no fixture declaration is added. Contract: a declaration may use `Double` when every floating-point occurrence is an exact top-level `Swift.Double` parameter or the sole `Swift.Double` result; all other direct-call predicates still apply; `Float`, SIMD, nested or aggregate `Double`, and tuple results remain refused. G1 is register-only: the existing refusal of declarations with more than seven parameters stands unchanged, and is the stated reason `abiSumTenDoubles` is not bound. [READ: `swiftinterface/swiftinterface.go:904-907`] Spilled `Double` support is deliberately not part of this milestone; it is G1b below. Source change: accept exact scalar `Double` in `Classify`, add `Double` to `goType`, carry argument kind in `Binding`, emit `swiftcall.Float(math.Float64bits(x))`, read `math.Float64frombits(uint64(res.F[0][0]))`. [INFERRED] | RESOLVED (2026-08-13, owner chose register-only): census is exactly 12/223, the existing 10 plus `ReturnDouble` and `AbiReturnDouble`. This matches what landed in `4b16bb2`. [PROVED: `swiftgen/swiftgen_darwin_test.go:157-170` pins exactly these 12 names; `internal/fixture/fixture.swift:134,286`] Both agree differentially with Swift at finite positive and negative products, signed zero, infinity, and NaN under a stated bitwise-or-both-NaN policy; every other float/vector declaration retains its named refusal; full suite passes. [INFERRED] | Rewrite each generated `Double` argument from `swiftcall.Float` to `swiftcall.Int`; separately read `res.R1` instead of `res.F[0][0]`. Both must go red, each rewrite must assert its anchor exists, and the mutation must be read back from disk before running. Anti-vacuity: drop `ReturnDouble` from the expected bound-name set, or restore its old refusal expectation; the census/name gate must fail. [INFERRED] |

WITHDRAWN (2026-08-13): the original G1 row targeted `12 of 225` by adding `swiftgenxDoubleProduct` and `swiftgenxMixedIntDouble`. Both the declarations and the denominator were invented; the fixture already covers the shape. A third identical shape would add no evidence. Superseded text: add exactly `swiftgenxDoubleProduct` and `swiftgenxMixedIntDouble` to the fixture; teach mangling, Go typing, emission, and verification only for scalar `Double` parameters/results. Do not include `Float`, SIMD, tuples, or stack-spilled sub-word values. [INFERRED] | Frozen fixture becomes 12/225; both new names are bound; generated Swift differential passes at finite, negative, signed-zero, infinity, and NaN cases with comparison policy stated; the other float/vector declarations retain named refusals. [INFERRED] | Route the `Double` bits through `x0` instead of `v0`, and separately read `R1` instead of `F[0][0]`; both mutations must make the differential red and the mutation must be read back from disk before running. [INFERRED] |
| G1b spilled `Double` | Lift the more-than-seven-parameter refusal only when every argument that actually spills, after independent `x`/`v` allocation, is a `Double`. The claim under test is that a spilled `Double` is word-exact, which is why the exemption extends to no other type: the spill area is word-oriented and a narrower type would be packed to its own width on Darwin. [READ: `swiftcall/swiftcall_darwin_arm64.go:156-170`; register counts at `:15-23`] Stating the predicate on what spills rather than on argument count is deliberate; the count formulation reads as a limit when the real property is word-exactness. [INFERRED] | Census becomes 13/223 by admitting `AbiSumTenDoubles`, whose two spilled arguments are `Double`. `abiSpillIntsWithDoubles` stays refused because its ninth and tenth spilled values are `Int`; `sumEightArgs` and `abiNinthInt` stay out. [READ: `internal/fixture/fixture.swift:290-297,306-309,125,277`] The weighted-sum differential agrees with Swift, so a permuted or dropped slot cannot pass. [INFERRED] | Corrupt, and separately drop, the ninth and tenth `Double` stack slots; the weighted-sum differential must go red for each. Assert the anchor exists and read the mutation back from disk before running. [INFERRED] |
| G2 resilient instance method | Extend the declaration model enough to distinguish a non-`@frozen` struct method, mangle its nominal context, represent an addressable receiver, and emit its address in `x20`. Refuse `@frozen`, class, enum, mutating, static, extension, and unknown-parent cases. [INFERRED] | A new named resilient-struct method agrees with Swift for one-word and five-word receivers; all excluded receiver shapes have fixture cases and named refusals; full fixture differential passes. [INFERRED] | Pass the first receiver word as the `self` value instead of its address; both receiver sizes must go red. [INFERRED] |
| G3 property get/set | First retain property name, type, parent kind, finality, and explicit accessor set in `swiftinterface.Decl`; then emit only getter and setter calls for resilient structs and final classes. Keep `_read`, `_modify`, addressors, non-final class dispatch, static properties, extension properties, and unsupported value types refused. [INFERRED] | Named stored and computed properties of the same type both round-trip through generated get/set; getter-only input emits no setter; every excluded accessor has a named refusal; full differential passes. [INFERRED] | Resolve the getter for a different same-typed property, and separately swap setter self/value placement; both mutations must go red. [INFERRED] |
| G4 protocol witness requirement | Model protocols and their requirements; resolve type metadata and protocol descriptor; obtain the conformance at run time; compute the requirement index from `TL` and `Tq` symbols at run time; append `Self` metadata and witness table after formal arguments; emit no literal slot. Limit v1 to non-generic, non-throwing, non-mutating requirements on a concrete resilient struct with supported scalar arguments/results. [INFERRED] | Generated nullary and two-argument requirements agree with direct Swift; a source-order permutation changes the computed slot without a generator source change; all excluded protocol shapes have named refusals. [INFERRED] | Replace the computed slot with a literal, and separately prepend the two trailing words; the permutation and two-argument cases must respectively go red. [INFERRED] |
| G5 real-user release slice | Publish and continuously verify one external, user-owned Swift dylib exposing the v1 scalar surface; generation must start from its emitted interface and installed dylib, not `internal/fixture`. [INFERRED] | From a clean directory: compile the callee dylib, run `swiftgo gen`, run `swiftgo verify`, then build and run a Go consumer with `CGO_ENABLED=0`; no compiled Swift shim exists between Go and the dylib. [INFERRED] | Change the Swift implementation without regenerating expected Go values; the differential must go red. Delete an exported symbol; generation must refuse it rather than emit a call. [INFERRED] |

G1 comes before G2 because it connects code already present in `swiftcall` and
has a two-declaration denominator. [READ: `swiftcall/swiftcall_darwin_arm64.go:49-97,132-186`;
INFERRED] G2 precedes G3 because instance properties need the same receiver
representation. [INFERRED] G4 follows because it needs new declaration kinds,
runtime symbol/index APIs, and generated trailing generic arguments. [READ:
`swiftinterface/swiftinterface.go:11-21`; INFERRED]

### 3.3 Generator v1 scope

| In v1 | Explicitly out of v1 |
| --- | --- |
| top-level `Int`, `Bool`, and G1 scalar `Double`; G2 resilient-struct instance methods; G3 narrow get/set; G4 narrow concrete witness dispatch; direct and symbol-resolved calls only. [INFERRED] | `@frozen` receiver explosion, classes and vtables, enums, static/metatype calls, extension-context mangling, generics, async/actors, callbacks, `throws`, inout/mutating methods, indirect and mixed aggregate results, SIMD, sub-word stack spills, arm64e pointer authentication, Linux and amd64. Each remains a named refusal because no v1 milestone supplies its complete ABI and ownership gate. [READ: representative refusal branches at `swiftinterface/swiftinterface.go:740-900,904-1035`; INFERRED scope decision] |
| String and Array remain refused by the generator in v1. [INFERRED scope decision] | This is a wiring decision, not a claim that their lower layers are absent: direct String construction/extraction and Array construction have measured implementations and tests. [READ: `docs/specs/stdlib-types.md:135-177,205-235`] |

A named refusal is a completed outcome only when it is stable, appears in the
census, emits no callable Go API, and has a test that turns red if the shape is
silently bound. [READ: existing refusal gate at
`swiftgen/swiftgen_darwin_test.go:188-240`; INFERRED v1 rule]

### 3.4 Is zero CryptoKit and CoreML shippable?

Yes, but only as a v1 for owners of Swift dylibs and only if the README states
the two zeroes adjacent to the supported shape. [INFERRED] It is not shippable
as a claim that swiftgo provides useful CryptoKit or CoreML bindings. [INFERRED
from 0/527 and 0/383]

The smallest addition that makes this useful to a real user is G5: an external
module, outside the internal fixture, with generation, differential verification,
and a cgo-disabled Go consumer. [INFERRED] Requiring one CryptoKit or CoreML
workflow instead would not be a small addition: their dominant refusal classes
are non-functions, generics, and extension members, not the two scalar cases in
G1. [PROVED: census]

If the project chooses to market v1 as system-framework bindings instead, the
minimum bar is one named end-to-end workflow in one shipping framework, not one
isolated declaration. [INFERRED] The workflow and its declaration denominator
are not specified today. [PROVED: no such workflow or denominator is present in
the tree] The experiment that settles the bar is to choose one user task,
enumerate every declaration and conversion on its call path, and refuse release
until that entire set passes differentially. [INFERRED]

### 3.5 Open questions, ranked now

| Rank | Question | Experiment that settles it |
| ---: | --- | --- |
| 1 | Which external Swift-library task is the v1 user task? No number can be specified until a task and its declaration closure are named. [INFERRED] | Interview or select one actual consumer; freeze its interface, call sequence, and `N of M` denominator; run G5. [INFERRED] |
| 2 | Does scalar `Double` remain correct through generated mangling, emission, and Swift differential? Lowering alone does not answer this. [READ: lower path at `swiftcall/swiftcall_darwin_arm64.go:139-186`; current refusal at `swiftinterface/swiftinterface.go:1018-1035`] | Run G1 and both register-file mutations. [INFERRED] |
| 3 | Should String and Array enter generator v1? The lower-level measurements now exist, so the old description of String/Array as primarily unmeasured is stale. [READ: `docs/specs/stdlib-types.md:135-177,205-235`] | Add a generator spike for one String-in/String-out and one `[Int]`-in call, including ownership mutations; compare added surface and failure modes with G2-G4. [INFERRED] |
| 4 | Can `throws` expose an ordinary Go `error` without leaking or retaining borrowed storage? The error box can be opened and released in tests, while the public `SwiftError` only prints an address and does not own a runtime release. [READ: `swiftruntime/error_value_darwin_test.go:142-332`; `swiftruntime/managed.go:191-220`] | Implement no binding; first design and mutation-test a scoped error owner that copies its description before exactly one release, including dropped-error and double-release cases. [INFERRED] |

The former direct-return question remains open but follows G1; mixed aggregate
returns are outside v1. [INFERRED] The former String/Array question has changed
from “can the lower layer do it?” to “should the generator own the conversion
and lifetime policy?” [READ: `docs/specs/stdlib-types.md:135-177,205-235`;
INFERRED]

## 4. Track 2: `swiftui`

### 4.1 Product decision and contract

`swiftui` is a product for v1. [INFERRED from its exported API, generated
supported inventory, package documentation, and example]
Calling it a proving ground would require moving or marking the API experimental,
stating that no lifetime or compatibility promise exists, and removing it from
the v1 release gate. [INFERRED] Merely adding “experimental” to prose while
shipping the same exported surface would not change the lifetime risk.
[INFERRED]

The v1 contract is:

| Area | Contract |
| --- | --- |
| thread | `Run` is called on the process main thread; all `App`, `View`, `Host`, `Binding`, and `BoolBinding` methods and callbacks execute during that `Run` on the same thread. Calls outside that domain return an error and do not enter Swift. [READ: current main-thread check at `swiftui/swiftui_darwin_arm64.go:47-65`; INFERRED contract extension] |
| ownership | Values belong to one `App`; consuming operations invalidate their inputs; `Close` is idempotent; values cannot be used after `Close` or after `Run` returns. [READ: package boundary at `swiftui/doc.go:3-6`; current invalidation at `swiftui/swiftui_darwin_arm64.go:549-565`; misuse matrix at `swiftui/lifecycle_darwin_arm64_test.go:17-110`] |
| teardown | Native destruction happens on the main thread at a quiescent point where no AppKit pump callback can still reference the destroyed host or view. `Close` may logically invalidate immediately, but its documented native-destruction point must be identical in production and oracle builds. [INFERRED from the observed post-PASS crashes and divergent flags] |
| support | v1 supports only macOS arm64 on the explicitly tested OS range. The current evidence proves macOS 26.6.1 only; a wider minimum version has no release matrix yet. [PROVED baseline; INFERRED support rule] |

### 4.2 Ordered milestones

| ID | Independently landable mutation | Passing gate | Tooth mutation |
| --- | --- | --- | --- |
| S0 make the failure deterministic | Add a production-policy child harness that runs `Host.Close` and `View.Close` while the AppKit pump is active, records the teardown phase, and exits only after the pump is stopped. Remove no hazard yet. [INFERRED] | The harness reproduces the current eager-close crash or proves a narrower precondition in at least 20 consecutive child runs; if neither occurs, the milestone ends with an explicit “not reproduced” and no fix claim. [INFERRED] | Make the child print success before pump shutdown; the parent must reject that early marker as completion. [INFERRED] |
| S1 one lifetime policy | Replace the oracle globals with one production design: logical close immediately, native destruction queued to an App-owned main-thread quiescent teardown; stop the pump before destroying pump-reachable objects. Preserve prompt release only where a test proves it safe. [INFERRED] | `TestLifecycleOracle`, `TestHostOracle`, and `TestVisibleHostOracle` pass; the full tagged package exits 0 with zero `FAIL`; an external consumer child exercises the same policy without test initialization. [INFERRED] | Restore eager `hostClose` during the active pump, and separately destroy a closed view immediately; S0/S1 children must go red. Skip draining the native queue; a balance counter or leak gate must go red. [INFERRED] |
| S2 publish lifetime and threading contract | Put the contract in package documentation and examples; test wrong-thread calls, cross-App values, double close, use after close, use after `Run`, callback reentry, and teardown after callback. [INFERRED] | Every matrix row has a named test and expected error or success; `go test -count=20 -tags swiftuioracle ./swiftui/` is green. [INFERRED] | Remove one guard for wrong-thread, cross-App, or post-Run use; the corresponding row must go red. Make second `Close` destroy twice; the child must fail without taking down the parent. [INFERRED] |
| S3 restore the 23-operation release gate | Keep the generated inventory at 23 operations unless a separate API change intentionally changes the denominator; require each entry's named oracle and mutation to exist and execute under the tag. [READ: source-presence check currently only scans text at `swiftui/generate_test.go:42-59`; INFERRED stronger gate] | Full tagged test is green; a test-run manifest proves all 23 entries executed their oracle and mutation; `TestConsumerArtifact` observes stock SwiftUI and no bridge; both builds remain green with `CGO_ENABLED=0`. [INFERRED] | Rename one oracle to an existing but unrelated test; the manifest must reject the semantic mismatch. Exclude the tagged files; the release command must fail because zero operation oracles executed. [INFERRED] |
| S4 working example | Retain the counter as the v1 example; test Add, Reset, Quit, host replacement, and final teardown under the production policy. [INFERRED] | `go test -count=1 -tags swiftuioracle ./example/swiftuicounter` is green; a release checklist records one physical Add/Reset/Quit session on every supported OS version. The current automated gate covers two tests, smoke and wrong-action mutation. [READ: `example/swiftuicounter/main_darwin_arm64_test.go:14-31`; PROVED current command] | Keep the existing wrong-action mutation; add wrong-reset and no-stop mutations, each required to go red. [INFERRED] |
| S5 compatibility denominator | Choose and publish an exact macOS version set; run S1-S4 on every member. Until then the set is `{26.6.1}`. [PROVED current evidence; INFERRED gate] | `K of K` selected versions pass all release commands with the same 23-operation denominator; `K` is not specified until machines or CI runners are named. [INFERRED] | Remove or alter one resolved Swift symbol on a fixture image; availability/symbol gates must fail before a call. [INFERRED] |

S0 is a gate on S1, not a formality: if S0 does not reproduce a production
hazard, S1 must not land, and this section is rewritten around whatever S0
does show. [INFERRED, per the 2026-08-13 correction in the VERDICT] S0 as
specified above is superseded by the four-arm external-consumer protocol in
`~/tmp/agent-collab/swiftgo/20260813-56B8ED50-s0-s1-lifetime-discriminator.md`,
plus two arms: hold a closed visible `Host` through at least 200 further
run-loop turns, and run the harness exit path with no `Close` at all. The second
distinguishes a `swiftui` lifetime defect from a test-harness defect. [INFERRED]

The current deferral is not acceptable as a permanent state. [INFERRED] It is
enabled only by the tagged test file, leaves production eager, and makes
`TestVisibleHost`'s ownership-set assertion false because deferred hosts remain
registered.
[READ: `swiftui/swiftui_darwin_arm64_test.go:26-30`;
`swiftui/host_darwin_arm64.go:409-429`;
`swiftui/swiftui_darwin_arm64_test.go:1127-1140`; PROVED: observed failure]
It becomes acceptable only when deferral is the documented production policy,
the native queue is drained after the pump is quiescent, logical registration
semantics remain testable, and balance tests prove queued objects are destroyed
exactly once. [INFERRED]

### 4.3 SwiftUI v1 scope

| In v1 | Explicitly out of v1 |
| --- | --- |
| The 23 operations in `swiftui.Supported`, the counter example, one main-thread `Run` domain, offscreen snapshots, visible host operation, logical close, and deterministic teardown. [READ: `swiftui/supported.gen.go:14-39`; INFERRED scope decision] | Arbitrary goroutine access, multiple concurrent `Run` calls, values escaping `Run`, iOS, macOS on Intel, Linux, unlisted SwiftUI operations, generated SwiftUI bindings, public arbitrary `View`/modifier generics, and compatibility with an untested OS version. These remain absent rather than guessed. [INFERRED] |

## 5. Release commands

A v1 candidate is rejected unless every command below exits zero in one release
run. [INFERRED]

```text
go build ./...
CGO_ENABLED=0 go build ./...
go test -count=1 ./...
go test -count=1 -tags swiftuioracle ./swiftui/
go test -count=1 -tags swiftuioracle ./example/swiftuicounter
# G0 census command: exact SDK-stamped totals and no unnamed refusal
# G5 external-module command: gen, verify, CGO_ENABLED=0 consumer build/run
```

The `swiftstring` RSS gate is the only remaining red release command, and it is
confirmed flaky rather than a single observation: `TestLargeStringBalance`
failed once at 4992 KB, and `TestExtractionBalance` failed at 11728 KB against
the same 4096 KB limit and then passed twice on immediate reruns. [PROVED: four
observed runs] Two different tests in the package exhibit it, so it is a
package-level measurement defect, not one bad threshold. [INFERRED] It needs its
own milestone; it has none. [INFERRED]

The `swiftstring` RSS gate must either pass reliably in this sequence or be
replaced by a deterministic ownership counter with a demonstrated leak mutation;
raising its threshold after one failure is not a completion criterion.
[PROVED: one suite failure and one focused pass; INFERRED release rule]

## 6. What falsifies this plan

| Observation | Consequence |
| --- | --- |
| G1 requires a new ABI mechanism below `swiftcall.Invoke`, or its differential survives either register-file mutation. [INFERRED] | The “smallest next slice” ordering is false; stop G1 and re-rank from measured work. [INFERRED] |
| G2-G4 increase fixture coverage but no selected external-user task can use the resulting surface. [INFERRED] | Fixture coverage is the wrong optimization target; freeze widening and choose the real workflow before more ABI work. [INFERRED] |
| S0 cannot reproduce the production hazard in 20 child runs and captures no invalid native reference. [INFERRED] | The proposed quiescent-queue fix is not evidenced; do not land it as a fix. Instrument object identity and pump callbacks first. [INFERRED] |
| A single lifetime policy cannot pass both prompt-release balance tests and pump teardown tests. [INFERRED] | The public `Close` contract is underspecified; redesign it as asynchronous/deferred or remove `Close` from v1 rather than hiding a build-mode fork. [INFERRED] |
| A real consumer uses `swiftui` only as an ABI laboratory and rejects its public lifetime/API contract. [INFERRED] | Reclassify it as a proving ground, state that in the root README, remove it from product release gates, and spend the following month on the generator. [INFERRED] |

## 7. Still unmeasured

The native object invalid at the two post-`PASS` AppKit crashes is not identified.
[PROVED] The safe quiescent point relative to `NSApplication.run` and queued
selectors is not measured. [PROVED] The number and identity of native objects
retained by the current oracle-only deferral are not measured. [PROVED]

No external user task or external module has been selected for G5. [PROVED]
No declaration denominator exists for a useful CryptoKit or CoreML workflow.
[PROVED] No macOS compatibility set beyond the current host has been executed.
[PROVED]

These unknowns are release inputs, not permission to infer a favorable answer.
[INFERRED]

## Errata — 2026-08-22, generated-file names

[CORRECTED] Generated-file citations above use names changed by `9da3690`.
See `generated-file-rename-errata-2026-08-22.md` for the complete mapping and
the status of each cited line range. The original record is preserved above.
