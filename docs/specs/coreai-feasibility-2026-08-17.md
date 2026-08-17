# CoreAI feasibility, and a correction to the first census

2026-08-17. Evidence tags: `[PROVED]` = a command in this document produces it
on a named host; `[READ]` = read from a file or a third party; `[INFERRED]` =
reasoned from the two.

Hosts. **DEV** = macOS 26.6.1, Swift 6.3.3, no CoreAI. **H27** =
`10.0.76.103`, macOS 27.0 (26A5406e), Swift 6.4, arm64 M4 Pro, CoreAI present.
Every CoreAI measurement below is from H27.

## 1. The first census measured the wrong file

An earlier census of CoreAI counted 254 declarations in
`CoreAIRuntime.swiftinterface` and reported 140 of them as extension members.
That instrument was correct and its scope was wrong. `8737DC77`, the author of
`appledocs/docs/design-coreai-bindings.md`, raised this; the items below are
independently reproduced here rather than accepted on report.

`[PROVED]` `CoreAI.swiftinterface` is 9 lines and its only content is
`@_exported public import CoreAIDelegates`. A user who writes `import CoreAI`
gets a re-export closure, not that file.

`[PROVED]` The closure resolves through `/System/Library/SubFrameworks/`, not
`Frameworks/` or `PrivateFrameworks/` — which is why an earlier scan of the
usual two directories found nothing:

    dyld_info -dependents /System/Library/Frameworks/CoreAI.framework/CoreAI
    # re-export  /System/Library/SubFrameworks/CoreAIDelegates.framework/...

`[PROVED]` Seven modules exist. Four carry declarations and three are empty
stubs, measured on the MacOSX27.0.sdk `arm64e-apple-macos` interfaces:

| module | lines | extension blocks | public decls |
|---|---|---|---|
| CoreAI | 9 | 0 | 0 (re-export only) |
| CoreAIDelegates | 122 | 8 | 33 |
| CoreAIRuntime | 1430 | 54 | 191 |
| CoreAIAsset | 247 | 15 | 76 |
| CoreAICommon | 9 | 0 | 0 |
| CoreAICache | 9 | 0 | 0 |
| CoreAICompiler | 10 | 0 | 0 |

`[INFERRED]` The denominator for a CoreAI frozen scenario is this union, ~300
public declarations, not the 254 of one file. The count is a grep over `public
<keyword>` and is a bound, not the attributer's verdict; E1 must re-run the
real instrument over the union.

`[PROVED]` The earlier "two methods named in the design document do not exist
in this build" warning was wrong, and the cause was the scope. `loadFunction`
and `init(contentsOf:)` exist; they are declared in `CoreAIDelegates`. Nothing
churned and the design document's signatures were accurate. That warning is
withdrawn.

## 2. `@_originallyDefinedIn` splits declaring, mangling and shipping

This is the finding that changes E1 before it is built.

`[PROVED]` `AIModel.loadFunction(named:)` is **declared in** CoreAIDelegates,
**mangles as** `13CoreAIRuntime`, and **ships in** CoreAIDelegates. The cause
is on the extension block, which carries five `@_originallyDefinedIn(module:
"CoreAIRuntime", ...)` attributes, one per platform:

    @_originallyDefinedIn(module: "CoreAIRuntime", macOS 27.0)
    extension CoreAIRuntime::AIModel { ... }

`[PROVED]` The consequence, measured by `dlsym` against the umbrella on H27:

    correct  _$s13CoreAIRuntime7AIModelV12loadFunction5namedAA09InferenceE0VSgSS_tKF -> 0x2c3c27c54
    naive    _$s19CoreAIDelegates7AIModelV12loadFunction5namedAA09InferenceE0VSgSS_tKF -> 0x0

An attributer that infers the mangling module from the interface file it parsed
emits the second form and gets a null back with no error. This is the same
silent-null failure mode as the earlier hand-counted `14CoreAIRuntime` slip, one
level up: not a miscount but a wrong rule.

**E1 requirement.** `@_originallyDefinedIn` is a mangling override and must be
honored as one. Declaring module, mangling module and shipping library are three
independent facts and E1 must carry all three. A gate must exist that would go
red if the mangling module were taken from the parsed file.

`[PROVED]` Overload count is a second E1 requirement. `loadFunction` has at
least five exported symbols across two libraries — three in CoreAIDelegates,
two more in CoreAIRuntime differing in `ownedResolver:` vs `resolver:` and in
`dependencies:`/`profiler:`/`intermediateLogger:`. Resolution by name alone
picks an arbitrary one. `[READ]` Per `8737DC77`, two of these appear in no
`.swiftinterface`, so the interface is a complete public-API inventory but not
a complete symbol inventory.

`[PROVED]` A third, smaller E1 requirement: extension subjects appear in the
qualified form `extension CoreAIRuntime::AIModel`, which the parser must accept.

## 3. The compiler is not closed

`[READ]` From `8737DC77`, who retired this risk from the design document after
evidence: `coreai-core` 1.0.0b2, `coreai-torch` 0.4.1 and `coreai-opt` 0.2.1
are published on PyPI; `coreai._compiler.dialects` exposes the MLIR layer to
Python; `coreai-build` is a documented AOT CLI; `github.com/apple/coreai-models`
is BSD-3 with export recipes for ~24 model families. Not independently verified
here — this document's own instruments do not reach PyPI.

`[INFERRED]` The division is author-and-compile in Python, run in Swift. The
Swift `CoreAICompiler` gate is a language-surface decision, not platform
closure. Any earlier claim that users must bring Apple-built artifacts is
withdrawn.

`[READ]` The artifact format is `.aimodel`, sometimes a bundle directory with a
JSON manifest plus side resources, not `.mlpackage`. `[INFERRED]` The first
call gate should therefore run against a model exported from `coreai-models`
rather than a borrowed file, so a failure is unambiguously the engine's.

## 4. What is still not proved

No CoreAI function has been called. Resolving `loadFunction` to `0x2c3c27c54`
is symbol resolution, not a call: it proves the address exists, not that the
engine can build the frame, pass the hidden arguments, or unwind the `KF`
throw. The gate remains one real `InferenceFunction` returned on H27.

`[PROVED]` Swift 6.4 classifies at least one fixture differently from 6.3.3
(`swiftfixture.T1cxBox`, `count = 0, want 3`). This is a lead, not a diagnosis.
E1 must resolve it, or E1 will be correct on one compiler and silently wrong on
the other.

## Changed expectations

None. This document adds a record; it changes no checked-in expectation.

## Withdrawn claims

1. "254 declarations" as the CoreAI denominator — wrong scope, superseded by
   the ~300-declaration union in §1.
2. "Two methods in the design document do not exist in this build" — wrong,
   they are in a sibling module (§1).
3. "The compiler half stays closed" — retired at its source (§3).
