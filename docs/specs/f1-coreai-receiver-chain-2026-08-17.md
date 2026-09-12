# F1: the CoreAI receiver chain, as far as the host allows

2026-08-17. Evidence tags: `[PROVED]` = a command in this document produces it
on the named host; `[READ]`; `[INFERRED]`; `[UNRESOLVED]`.

Hosts. **DEV** = macOS 26.6.1 (`25G76`), arm64, `go1.26.3 darwin/arm64`,
`swiftc` 6.3.3 (`swiftlang-6.3.3.1.3`), **no CoreAI**. **H27** =
`tmc2@10.0.76.103`, macOS 27.0 (`26A5406e`), arm64, `swiftc` 6.4
(`swiftlang-6.4.0.30.4`), CoreAI present, **no Go toolchain** (`which go` →
nothing).

Policy: measure remote, land local. Nothing was checked out or edited on H27.
What crossed to it: two `swiftgo` generator binaries (one built from this tree,
one from a worktree at `81ce30c`), the generated package's test binary, five
separately built mutated copies of it, the teeth runner's own per-case binaries,
and one Swift source file compiled on the host. Every Go binary was built on DEV
with `CGO_ENABLED=0 GOOS=darwin GOARCH=arm64`. Only generated output and test
output came back.

`[READ]` **Cleanup is incomplete and this says so rather than claiming
otherwise.** Every scratch file this slice made on H27 is under `~/tmp/f1`
(the `swiftgo` and `swiftgo-head` binaries, `coreai.test`, five mutated test
binaries, `chaindetail.swift` and its build, and the `out`, `outhead` and `outx`
generation directories) plus the empty `~/tmp/swiftgo-f0-teeth` the teeth runner
creates. The host stopped accepting ssh before they could be removed — it
answers ICMP at ~400 ms and times out on port 22 — so `rm -rf ~/tmp/f1
~/tmp/swiftgo-f0-teeth` is still owed. Nothing outside `~/tmp` was written and
no repository was checked out there.

## The result, and what it is not

`[PROVED]` **A second CoreAI function is called from Go by a binding swiftgo
generated from CoreAI's own `.swiftinterface`, and it is the first one whose
result this package owns.** `CoreAIDelegates.AIModelCache.default` is the getter
of a `public static let` of a `final public class`. F0 refused every class
static by name; F1 measured the class case and admits exactly the
non-overridable shape.

`[UNRESOLVED]` **No model was loaded and `loadFunction(named:)` was not
reached — by any route, Swift's included.** This is a first-hand result of this
session, not a citation: a Swift program compiled and run on H27 drove **301**
compiled-model directories found on that machine through
`AIModelCache.default.model(for:options:)` and **0** loaded. `modelLoaded` is
false and `functionLookedUp` is false.

H27, `./coreai.test -test.v`, verbatim (the whole generated package plus both
gates):

```
=== RUN   TestDifferential
--- PASS: TestDifferential (0.55s)
=== RUN   TestStringOwnershipBalance
--- PASS: TestStringOwnershipBalance (0.07s)
=== RUN   TestImportOpensNothing
--- PASS: TestImportOpensNothing (0.00s)
=== RUN   TestOpenMissingImage
--- PASS: TestOpenMissingImage (0.00s)
=== RUN   TestOpenMissingSymbol
--- PASS: TestOpenMissingSymbol (0.00s)
=== RUN   TestHandlesAreIndependent
--- PASS: TestHandlesAreIndependent (0.00s)
=== RUN   TestCallAfterClose
--- PASS: TestCallAfterClose (0.00s)
=== RUN   TestDoubleClose
--- PASS: TestDoubleClose (0.00s)
=== RUN   TestF0CoreAIFirstCall
    firstcall_gate_darwin_test.go:104: Go    coreaidelegates.Handle.AIModelDeviceArchitectureName() = "h16s"
    firstcall_gate_darwin_test.go:105: Swift print(CoreAIRuntime.AIModel.deviceArchitectureName) = "h16s"
--- PASS: TestF0CoreAIFirstCall (0.43s)
=== RUN   TestF0ResultStorageFormIsRecorded
    firstcall_gate_darwin_test.go:185: metadata = 0x2ee56b920, result registers = 0x73363168 0xe400000000000000, text = "h16s" (4 bytes)
    firstcall_gate_darwin_test.go:192: the result is a small-form String, so its release is a no-op and no ownership mistake on this call is observable here
--- PASS: TestF0ResultStorageFormIsRecorded (0.00s)
=== RUN   TestF0SkipIsGatedByTheFrameworkItNames
    firstcall_gate_darwin_test.go:208: /System/Library/SubFrameworks/CoreAIDelegates.framework/CoreAIDelegates is present on this host, so nothing skipped
--- PASS: TestF0SkipIsGatedByTheFrameworkItNames (0.00s)
=== RUN   TestF1CoreAIClassStatic
    classstatic_gate_darwin_test.go:92: Go    coreaidelegates.Handle.AIModelCacheDefault() = instance 0x6000004fc000 of type "CoreAIDelegates.AIModelCache"
    classstatic_gate_darwin_test.go:93: Swift print(String(reflecting: type(of: CoreAIDelegates.AIModelCache.default))) = "CoreAIDelegates.AIModelCache"
    classstatic_gate_darwin_test.go:125: Swift print(AIModelCache.default === AIModelCache.default) = "true", and Go read the same instance twice
--- PASS: TestF1CoreAIClassStatic (0.98s)
=== RUN   TestF1ClassStaticOwnershipIsObservable
    classstatic_gate_darwin_test.go:177: retain count 3 -> 11 over 8 results whose release was not run
    classstatic_gate_darwin_test.go:194: retain count 11 -> 3 over the same 8 results closed
    classstatic_gate_darwin_test.go:225: a second Close left the count at 3
--- PASS: TestF1ClassStaticOwnershipIsObservable (0.00s)
=== RUN   TestF1SkipIsGatedByTheFrameworkItNames
    classstatic_gate_darwin_test.go:264: /System/Library/SubFrameworks/CoreAIDelegates.framework/CoreAIDelegates is present on this host, so nothing skipped
--- PASS: TestF1SkipIsGatedByTheFrameworkItNames (0.00s)
=== RUN   TestF1GeneratedFilesMatchTheirManifest
    classstatic_gate_darwin_test.go:316: SKIP, which is not a pass: swiftgen.json is not beside this test binary, so the generated output cannot be hashed against its manifest here: stat swiftgen.json: no such file or directory
--- SKIP: TestF1GeneratedFilesMatchTheirManifest (0.00s)
=== RUN   TestF1ModelChainReachability
    classstatic_gate_darwin_test.go:382: model chain probe:
        TRIED 301
        LOADED 0
        OUTCOME 93 AIModelCacheError
        OUTCOME 208 AssetError
    classstatic_gate_darwin_test.go:400: UNRESOLVED, which is not a pass: 301 candidate model directories were driven through AIModelCache.default.model(for:options:) in Swift on this host and none loaded, so loadFunction(named:) was not reached by any route, Swift's included
--- SKIP: TestF1ModelChainReachability (4.50s)
PASS
```

The oracle is Swift's, never a literal, on both F1 rows: the type name is read
by Go through `swift_getObjectType` and by Swift through its own reflection, and
the singleton identity Go asserts is the identity Swift reports for the same two
reads.

## The build identity

`[PROVED]` H27, `sw_vers`: macOS 27.0, build `26A5406e`. `xcrun swiftc
--version`: `Apple Swift version 6.4 (swiftlang-6.4.0.30.4 clang-2100.3.30.1)`,
target `arm64-apple-macosx27.0.0`. `which go` prints nothing.

`[PROVED]` The image called, `dyld_info -uuid`:

```
/System/Library/SubFrameworks/CoreAIDelegates.framework/CoreAIDelegates [arm64e]:
    -uuid:
        A682309A-CA7D-35C4-9EE1-6F29306B633D
```

`[PROVED]` `plutil -extract CFBundleVersion raw
/System/Library/SubFrameworks/CoreAIDelegates.framework/Resources/Info.plist` →
`3600.83.2.14.1`.

`[PROVED]` The interfaces generated from, `shasum -a 256`, both under
`/Library/Developer/CommandLineTools/SDKs/MacOSX27.0.sdk/System/Library/SubFrameworks/`:

| file | sha256 |
|---|---|
| `CoreAIDelegates.framework/…/arm64e-apple-macos.swiftinterface` | `431ecb7736a25fecd87f7083bad60bae52e9ddfd39573ea0b2324b1c31df823a` |
| `CoreAIRuntime.framework/…/arm64e-apple-macos.swiftinterface`   | `3faecadaacf4205a06d918a4ef23ab8d1cb60557014b0629e31318829db9d634` |

Both are the values F0 recorded, so the input did not move under this slice.

`[PROVED]` DEV: macOS 26.6.1 (`25G76`), `go version go1.26.3 darwin/arm64`,
`swiftc` `Apple Swift version 6.3.3 (swiftlang-6.3.3.1.3 clang-2100.1.1.101)`.

## Generation, verbatim

`[PROVED]` H27, from a `swiftgo` binary cross-built on DEV:

```
$ SDK=/Library/Developer/CommandLineTools/SDKs/MacOSX27.0.sdk
$ ./swiftgo.bin gen -macos 27.0 -arch arm64e \
    -imports "CoreAIRuntime=$SDK/System/Library/SubFrameworks/CoreAIRuntime.framework/Versions/A/Modules/CoreAIRuntime.swiftmodule/arm64e-apple-macos.swiftinterface" \
    -swiftimports CoreAI \
    "$SDK/System/Library/SubFrameworks/CoreAIDelegates.framework/Versions/A/Modules/CoreAIDelegates.swiftmodule/arm64e-apple-macos.swiftinterface" \
    CoreAIDelegates /System/Library/SubFrameworks/CoreAIDelegates.framework/CoreAIDelegates -o out
2 accepted, 41 refused
```

The four files it wrote are checked in unmodified under
`internal/coreaidelegates/`, beside two hand-written ones: F0's gate and F1's.

`[PROVED]` DEV, `go test -run TestF1GeneratedFilesMatchTheirManifest -v
./internal/coreaidelegates/`, which reads `swiftgen.json` back off disk and
hashes every file it owns:

```
    classstatic_gate_darwin_test.go:334: swiftgen.json: 43 declarations, 2 accepted, 41 refused, interface 431ecb7736a25fecd87f7083bad60bae52e9ddfd39573ea0b2324b1c31df823a
--- PASS: TestF1GeneratedFilesMatchTheirManifest (0.00s)
```

That test is the only check on the *output* that runs on DEV — every test that
calls CoreAI skips there, and the two that gate the skip assert about the skip
rather than about the bindings. Its own refusal is the transport and nothing
else: on H27 the cross-built binary does not stand beside its source, so it
skips there naming `swiftgen.json`, which is visible in the transcript above.

The binding, from the checked-in
`internal/coreaidelegates/coreaidelegates.go@b06c46b7605f`:

```go
func (lib *Handle) AIModelCacheDefault() (*AIModelCache, error) {
	if err := lib.check(); err != nil { ... }
	m0, err := planMetadataCoreAIDelegatesAIModelCache.Execute(lib.symMetadataCoreAIDelegatesAIModelCache, 0, 0, nil)
	...
	result, err := planAIModelCacheDefault.Execute(lib.symAIModelCacheDefault, m0.R1, 0, args)
	...
	return &AIModelCache{lib: lib, gen: lib.gen, object: result.R1}, nil
}
```

## Why the class static is admitted, and what stays refused

`[PROVED]` H27, this session: two of the four self-register variations are run
as **measurements** in this slice's teeth and stay green — a zero metatype and
`SpecializationOptions`' metatype in place of `AIModelCache`'s — and the gate
still gets the right singleton and the right type name in both. `[READ]` A prior
session ran the other two on the same host (the instance itself in the register,
and a disassembly of the getter's body reassembled out of the mapped image,
which never reads x20) and found the same. So the register is declared live by
the ABI and is dead in this body; what this session re-established is the
half that a mutation of the shipped tree can keep re-establishing.

`[PROVED]` DEV, `go test -run TestF1ClassStaticAgainstCompiler -v
./swiftmangle/`. This is the finding that changed the shape of the admission,
and it contradicts what F0's refusal string asserted. F1 set out to assert that
a `class var` exports only a dispatch thunk — which is what D1 measured — and
found that the statement is about **overridability**, not about the keyword:

```
    manglingmodule_darwin_test.go:552: a class var of a non-final class exports $s15CoreAIDelegates9OpenCacheC11overridableSivgZTj, a dispatch thunk, and no concrete getter; the same declaration in a final class exports a concrete getter and no thunk
--- PASS: TestF1ClassStaticAgainstCompiler (0.16s)
    --- PASS: TestF1ClassStaticAgainstCompiler/static_CoreAIDelegates.AIModelCache.default.getter_:_CoreAIDelegates.AIModelCache (0.00s)
    --- PASS: TestF1ClassStaticAgainstCompiler/static_CoreAIDelegates.AIModelCache.alternate.getter_:_CoreAIDelegates.AIModelCache (0.00s)
```

The reproduction is compiled on DEV, which has no CoreAI, and the first want is
byte for byte the symbol that resolves in the shipped CoreAIDelegates on H27:
`$s15CoreAIDelegates12AIModelCacheC7defaultACvgZ`. A host without CoreAI can
therefore hold the mangling to the compiler's own answer for the declaration the
gate calls.

`[READ]` So the admitted shape is: the getter of a get-only `static` property
(`let` or computed `var`) of a non-generic **struct or final class**. The
neighbours each keep a refusal naming their own mechanism:

| neighbour | verdict | why |
|---|---|---|
| static property of a **non-final** class | `metatype-self` | an overridable type's static member is not measured |
| `class var` of a **non-final** class | `class-dispatch` | exports a thunk that selects its override out of the register, and no concrete getter |
| `class var` of a **final** class | `metatype-self` | it *does* export a concrete getter and no thunk, and whether that getter reads the self register was not measured |
| static property of an enum | `metatype-self` | neither a struct nor a final class |
| static property of a generic type | `metatype-self` | metadata is a hidden argument, not the self register |
| settable/stored `static var` | `unmeasured` | exports a setter and a modify coroutine this does not call |

## What was built

`[READ]` **swiftinterface** — four changes.

1. **`let` is parsed.** Before this, `let` named no keyword the declaration
   scan read, so `public static let \`default\`` — the declaration this slice
   calls — was swallowed whole: neither accepted nor refused but *invisible*,
   and therefore uncountable and undisclosable. `Decl.IsLet` records which
   absence an empty accessor list is: a `let` prints no block because it has
   none, where a stored `var` prints `{ get set }`.
2. **A keyword name is unquoted.** swiftc prints `` `default` `` because
   `default` is a Swift keyword. The quoting is source syntax; the identifier is
   seven characters. A name kept with its quotes mangles
   `…C9\`default\`ACvgZ`, which no image exports — and that is one of the teeth
   below.
3. **`class var` is parsed as a property.** It contains `class `, so the nominal
   scan took it for a class declaration named `var` — a phantom declaration that
   was neither the property nor a refusal of it. `Decl.IsOverridableTypeMember`
   records it, and the admission rests on that fact rather than on the parser
   accident that used to keep class vars away from the static path.
4. **An extension header's availability reaches its members.** This is F0's
   first recorded defect. A framework states a whole block's availability once,
   on the header: every member of CoreAIDelegates is inside an
   `@available(macOS 27.0, …)` extension and only one repeats the clause, so
   reading the members' own lines alone reported all of them as available
   everywhere. `scopeFrame.availability` carries it and `Decl.Availability` is
   now every clause that governs the declaration, outermost first.

`[PROVED]` The carry is gated end to end, and the gate has a control so that a
blanket refusal of every extension member would not pass it. DEV, `go test -run
TestF1ExtensionHeaderAvailabilityGatesItsMembers ./swiftgen/`: a module is
compiled by `swiftc` with one static getter under an `@available(macOS 26.0, *)`
extension header and one under an unclaused extension, the test first requires
that swiftc printed the clause on the header **and nowhere else**, then
generates twice. At macOS 15.0 the accepted set is
`[availfixture.ext:Host.ungated.getter]` and the other is refused with
*"unavailable: introduced in macOS 26.0; the target is macOS 15.0"*; at macOS
26.0 both are accepted. `TestF1EnclosingAvailabilityIsInherited` in
`swiftinterface` is the parser half, and adds the case neither half derives from
the other: a member with its own stricter clause inside a gated block is
governed by both.

`[PROVED]` `TestF1LetDeclarationsAreVisible` in `swiftinterface` gates the first
two changes together: it asserts the declaration count, because the failure it
exists for is a declaration that is not there at all, and it asserts that the
instance `let` beside the static one is **visible and refused** rather than
absent.

`[READ]` **swiftgen** — `swiftgen/emit_classref.go` is new: `shapeClassRef`, one
integer word holding an instance address, arriving at +1. `classRefShape`
refuses a generic class and a non-final one by name and is consulted only on the
static-getter path, so no other lowering widened. The wrapper it emits owns the
one reference, exposes `Pointer`, `TypeName` and `RetainCount`, and releases
exactly once in `Close`.

`[READ]` **swiftgen** — F0's second recorded defect, the `unmeasured:
unmeasured:` double prefix, is fixed in `verdictReason`, and the two other sites
that duplicated its logic now call it. The duplicate is stripped where the
prefix is joined rather than at the six sites that write it, because a reason is
also read on its own, where the prefix is the only thing naming the verdict.

`[READ]` **swiftruntime** — `Type.SinglePayloadTag` and
`Type.StoreSinglePayloadTag` (the `getEnumTagSinglePayload` /
`storeEnumTagSinglePayload` witnesses), `Runtime.RetainCount`
(`swift_retainCount`) and `Runtime.ObjectType` (`swift_getObjectType`). The last
two are the instruments the ownership gate and the differential need; the first
two land the Optional measurement described below.

## The Optional measurement, landed as a runtime capability and not as a binding

`[PROVED]` DEV, `go test -run TestF1SinglePayload -v ./swiftruntime/`:

```
=== RUN   TestF1SinglePayloadWitnessesOverTwoPayloadShapes/swiftfixture.ResilientPoint_(two_Ints,_no_extra_inhabitants)
    optional_singlepayload_darwin_test.go:83: swiftfixture.ResilientPoint: size 16 stride 16 xi 0; Optional: size 17 stride 24 xi 0
    optional_singlepayload_darwin_test.go:131: .none written over poison reads tag 1, bytes 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 01 aa aa aa aa aa aa aa
    optional_singlepayload_darwin_test.go:174: an all-zero buffer reads tag 0 (.some)
=== RUN   TestF1SinglePayloadWitnessesOverTwoPayloadShapes/swiftfixture.T2bxOwnedValue_(one_class_reference)
    optional_singlepayload_darwin_test.go:83: swiftfixture.T2bxOwnedValue: size 8 stride 8 xi 2147483647; Optional: size 8 stride 8 xi 2147483646
    optional_singlepayload_darwin_test.go:131: .none written over poison reads tag 1, bytes 00 00 00 00 00 00 00 00
    optional_singlepayload_darwin_test.go:174: an all-zero buffer reads tag 1 (.none)
--- PASS: TestF1SinglePayloadWitnessesOverTwoPayloadShapes (0.34s)
```

`[PROVED]` Two resilient structs of the same fixture, same resilience, and the
nil encoding is decided by the payload's extra inhabitants: one grows by a tag
byte past the payload and the other does not grow at all. **Over the same
all-zero bytes the two answer oppositely.** A caller that hard-coded "all zero
means nil" reports a fabricated `ResilientPoint(0, 0)` as nil; one that
hard-coded "the tag byte lives past the payload" reads whatever follows an
eight-byte class reference. The test asserts both polarities and asserts that
they differ, so an edit that made both rows agree cannot leave it green.

## Teeth

`[PROVED]` DEV + H27,
`SWIFTGO_COREAI_HOST=tmc2@10.0.76.103 go test -count=1 -tags swiftgenmutation
-run 'TestF1CoreAIMutationTeeth|TestF1CoreAIOwnershipMutationTeeth' -v
-timeout 60m ./swiftgen/`. Each case tar-copies the working tree — never a
checkout — mutates one file in the copy, **re-reads the file off disk** to
confirm the mutation landed, builds that copy into a test binary on DEV, ships
it to H27 and runs the gate there. A run without `=== RUN   <gate>`, or with
`[build failed]` or `--- SKIP`, is rejected as a transport or build failure
rather than credited. The null control runs first, twice, once per gate.

```
    coreaiownership_teeth_darwin_test.go:38: null control GREEN on tmc2@10.0.76.103
--- PASS: TestF1CoreAIMutationTeeth (23.90s)
    --- PASS: .../tooth/the_class_nominal_letter_written_as_a_struct's (2.39s)
    --- PASS: .../tooth/the_static_Z_dropped_from_the_class-static_name (3.13s)
    --- PASS: .../tooth/the_keyword_name_mangled_with_its_backquotes (2.35s)
    --- PASS: .../tooth/the_metadata_accessor's_nominal_letter_written_as_a_struct's (2.43s)
    --- PASS: .../tooth/the_class-static_call_declared_to_write_no_self_register (2.28s)
    --- PASS: .../tooth/the_instance's_type_named_from_the_wrong_metadata (2.36s)
    --- PASS: .../measurement/a_zero_metatype_in_the_class's_self_register (2.94s)
    --- PASS: .../measurement/another_type's_metatype_in_the_class's_self_register (2.87s)
    coreaiownership_teeth_darwin_test.go:153: null control GREEN on tmc2@10.0.76.103
--- PASS: TestF1CoreAIOwnershipMutationTeeth (9.83s)
    --- PASS: .../tooth/the_release_of_the_+1_class_reference_dropped (2.35s)
    --- PASS: .../tooth/the_+1_result_retained_again_as_though_it_were_+0 (2.40s)
    --- PASS: .../tooth/Close_left_repeatable,_so_a_second_one_releases_again (2.32s)
```

**Nine teeth, all caught, and every ownership one caught by an assertion
carrying two numbers rather than by a fault.** The three ownership cases,
verbatim from H27 against separately built mutated binaries:

```
===== the release of the +1 class reference dropped =====
=== RUN   TestF1ClassStaticOwnershipIsObservable
    classstatic_gate_darwin_test.go:177: retain count 2 -> 10 over 8 results whose release was not run
    classstatic_gate_darwin_test.go:194: retain count 10 -> 10 over the same 8 results closed
    classstatic_gate_darwin_test.go:196: the count came back to 10, want 2: Close released 0 references for 8 values
--- FAIL: TestF1ClassStaticOwnershipIsObservable (0.00s)
===== the +1 result retained again as though it were +0 =====
    classstatic_gate_darwin_test.go:177: retain count 3 -> 19 over 8 results whose release was not run
    classstatic_gate_darwin_test.go:179: the count went 3 -> 19 over 8 dropped results, want +8: the getter's result is not +1, or the instrument does not see it, and either way the balance below proves nothing
--- FAIL: TestF1ClassStaticOwnershipIsObservable (0.00s)
===== Close left repeatable, so a second one releases again =====
    classstatic_gate_darwin_test.go:194: retain count 10 -> 2 over the same 8 results closed
    classstatic_gate_darwin_test.go:208: value 0 still reports a pointer after Close, so Close released a reference without ending the value and a second Close would release it again
--- FAIL: TestF1ClassStaticOwnershipIsObservable (0.00s)
```

`[READ]` **The ownership case was chosen so it can show the mistake, which F0's
could not.** F0's result was a small-form String with no object at all, so its
release was a no-op and the dropped-release case there is a measurement, and F0
said so. Here the gate proves the instrument moves before it credits anything:
it drops eight results, requires the count to climb by exactly eight, and only
then closes them and requires the count back. The third tooth is caught by the
post-Close pointer check placed *before* the second-Close loop, deliberately: by
the time the count went below where it started the singleton would have been
over-released and the process would fault instead of reporting a number.

A symbol tooth, verbatim:

```
=== RUN   TestF1CoreAIClassStatic
    classstatic_gate_darwin_test.go:62: /System/Library/SubFrameworks/CoreAIDelegates.framework/CoreAIDelegates is present on this host and the generated package did not open against it: coreaidelegates: resolve $s15CoreAIDelegates12AIModelCacheV7defaultACvgZ: dlsym $s15CoreAIDelegates12AIModelCacheV7defaultACvgZ: dlsym(0x36cbcca18, $s15CoreAIDelegates12AIModelCacheV7defaultACvgZ): symbol not found
--- FAIL: TestF1CoreAIClassStatic (0.00s)
```

**Two measurements, not teeth.** Each rewrites a word the callee provably does
not read on this shape, so each must still PASS and the runner fails if one goes
red — a measurement that started failing would mean the register had become live
and the admission needed revisiting.

`[READ]` **Four teeth the brief asked for have no artifact to bite.** Reading
the Optional's discriminator the wrong way round, dropping the throws check
before reading the Optional, and dropping the destroy on the URL or the model
each require a generated binding that returns an `Optional` of a resilient type
or constructs a `Foundation.URL`, and this slice lands neither (see "What this
does not do"). Writing them against a hand-rolled probe would be a tooth over
code that ships to nobody. What is landed instead is the runtime half, with both
polarities of the discriminator asserted on DEV in the section above; the wrong
way round there is a two-line edit that reddens
`TestF1SinglePayloadWitnessesOverTwoPayloadShapes` on the row whose polarity it
contradicts.

## The skip, and the gate over the skip

`[PROVED]` DEV, `go test -count=1 -v -run TestF1 ./internal/coreaidelegates/`:

```
=== RUN   TestF1CoreAIClassStatic
    classstatic_gate_darwin_test.go:57: SKIP, which is not a pass: /System/Library/SubFrameworks/CoreAIDelegates.framework/CoreAIDelegates is not on this host, so no CoreAI function can be called here: open image: dlopen ... (no such file, not in dyld cache)
--- SKIP: TestF1CoreAIClassStatic (0.00s)
=== RUN   TestF1ClassStaticOwnershipIsObservable
--- SKIP: TestF1ClassStaticOwnershipIsObservable (0.00s)
=== RUN   TestF1SkipIsGatedByTheFrameworkItNames
    classstatic_gate_darwin_test.go:294: the gate skipped, naming /System/Library/SubFrameworks/CoreAIDelegates.framework/CoreAIDelegates
--- PASS: TestF1SkipIsGatedByTheFrameworkItNames (0.32s)
=== RUN   TestF1GeneratedFilesMatchTheirManifest
    classstatic_gate_darwin_test.go:334: swiftgen.json: 43 declarations, 2 accepted, 41 refused, interface 431ecb7736a25fecd87f7083bad60bae52e9ddfd39573ea0b2324b1c31df823a
--- PASS: TestF1GeneratedFilesMatchTheirManifest (0.00s)
=== RUN   TestF1ModelChainReachability
--- SKIP: TestF1ModelChainReachability (0.00s)
```

`[READ]` Presence is decided by `dlopen` of the framework path, never by the
generated handle. `Open` resolves the image *and every symbol*, so a handle that
fails to open means either "no CoreAI here" or "CoreAI is here and a symbol this
package names is not in it" — a skip and a failure. That distinction is what
gives the symbol teeth anything to bite; the transcript above shows the symbol
tooth reaching `Fatalf`, not `Skipf`.

`[READ]` `TestF1SkipIsGatedByTheFrameworkItNames` gates the skip in both
directions and, on a host without the framework, runs the gate as a subprocess
and requires both `=== RUN   TestF1CoreAIClassStatic` and `--- SKIP:
TestF1CoreAIClassStatic` in its output. Requiring the RUN line is what tells a
skipped gate from a gate that never compiled.

## The model chain: what was tried, and what each attempt did

`[PROVED]` H27, a Swift program compiled and run there in this session
(`xcrun swiftc -O -o chaindetail chaindetail.swift; ./chaindetail`). The
candidate list is read off the machine — six roots walked with
`FileManager.enumerator`, every `.mlmodelc`, `.mlpackage`, `.mlmodel` and
`.aimodel` directory taken — so no path in it is a literal:

```
candidates 301
by extension [(key: "mlmodel", value: 15), (key: "mlmodelc", value: 278), (key: "mlpackage", value: 8)]
loaded 0
208x  AssetError: AssetError(kind: CoreAIAsset.AssetError.Kind.corruptedMetadata, debugMessage: nil)
      first: /System/Library/PrivateFrameworks/SiriSignals.framework/Versions/A/Resources/AudioMegamodelHA.mlmodelc
93x  AIModelCacheError: failedToSpecialize("Asset at <URL> is malformed: Missing hash file")
      first: /System/Library/PrivateFrameworks/MCCKitCategorization_macOS.framework/Versions/A/Resources/BlackPearlAssets/assets_BLACKPEARL_SPARROW/BlackPearlModelPackage/BlackPearl.mlpackage
```

`[PROVED]` **"The call did not happen" and "the call returned nil" are told
apart, and the answer is neither.** Every one of the 301 attempts *threw*, in
two distinct CoreAI error types; not one returned `nil` and not one succeeded.
So `loadFunction(named:)` was never reached and no function name was ever tried:
the question "was the name wrong" does not arise, because there was no model to
ask.

`[READ]` The probe is Swift's rather than Go's on purpose.
`model(for:options:)` takes two resilient struct arguments this generator
refuses by name — one of them a `Foundation.URL`, whose module was not read — so
no generated binding calls it, and the question of whether an asset exists must
not be confused with the question of whether swiftgo can call the function.
Swift can call it. Swift also cannot load a model. The blocker is the asset.

`[READ]` `TestF1ModelChainReachability` is checked in and **fails** if a model
ever loads on the host it runs on, because the refusals this slice ships were
written on the premise that none does. It reports UNRESOLVED as a skip, never as
a pass, and it fails hard if the probe does not build or run — so "no model
loaded" and "nothing was tried" can never read the same.

`[INFERRED]` The premise in this slice's brief — that H27 has 166 compiled
models one of which will load — is false in its second half and approximately
right in its first. This instrument finds 301 candidate directories, not 166 and
not the 141 an earlier session's instrument found; the three counts differ
because the roots and the extension set differ, and none of them is a count of
*CoreAI* assets, which is zero on every instrument tried.

## Changed expectations

Nothing was deleted. Ten checked-in expectations changed value, and one
checked-in artifact turned out to have already been stale.

`[PROVED]` 1. `swiftgen/testdata/swiftfixture.ledger.json`: **620 → 629**
declarations, 233 accepted (unchanged), **387 → 396** refused. The nine are the
fixture's nine `public let` declarations, which were invisible to the parser
before. Regenerated with `swiftgo ledger write` and re-checked with `ledger
check`, which reports *629 declarations, 233 accepted, 396 refused*. **No
declaration changed verdict and no accepted count moved.**

`[PROVED]` 2. The same file's `reason_histogram`, the only two entries that
moved: `property accessor is unresolved or unsupported` 42 → **50**, and
`unsupported property type` 19 → **20**. Eight of the nine new declarations are
stored properties of a wrapped receiver; the ninth is `T2bxOwnedValue.storage`,
whose type is a class.

`[PROVED]` 3. `swiftgen/swiftgen_darwin_test.go`, the receiver refusal
histogram: the same two counts, 42 → **50** and 19 → **20**.

`[PROVED]` 4. `swiftgen/testdata/f0/f0-selection.json`: `module_total` for
CryptoKit 527 → **570** and for CoreML 406 → **433**, and every frozen closure
index shifted with them (CryptoKit `HMAC<H>` 37 → 53 … `SHA256Digest` 329 → 364;
CoreML `MLMultiArray.init` 266 → 269, `MLModel.prediction` 401 → 428). **Every
identity is unchanged**; the manifest was rewritten by re-deriving each frozen
identity's index from the pinned SDK and failing if any identity was absent or
ambiguous.

`[PROVED]` 5. Ten refusal strings in `swiftgen/string_plan_darwin_test.go` (3),
`array_plan_darwin_test.go` (5) and `hashed_plan_darwin_test.go` (2) lose their
duplicated verdict prefix: `unmeasured: unmeasured: String parameter` →
`unmeasured: String parameter`, and so on. This is F0's second recorded defect
being fixed; the reasons themselves are unchanged.

`[PROVED]` 6. `swiftinterface/staticgetter_test.go`,
`TestF0StaticGetterAdmission`: `onAClass` keeps `metatype-self` and its reason
changes from *"a class var selects its override out of that register"* to
*"static property of non-final class"*, and `onAnEnum` likewise. Three cases are
**added**: a final class's static var and static let (now `direct`), and a class
var of each of a final and a non-final class.

`[PROVED]` 7. The same file, `TestF0ImportedExtensionResolution`: a static
property of a **final class reached through an extension** goes from
`metatype-self` to **`direct`**. F0 refused it and recorded that the refusal was
about the kind rather than the provenance, which was the honest answer while the
class case was unmeasured. The open class in the same test is the control and is
still refused, by the provenance.

`[PROVED]` 8. `internal/coreaidelegates/`, all four generated files and their
manifest: **35 → 43** declarations, **1 → 2** accepted, **34 → 41** refused. The
eight new declarations are CoreAIDelegates' eight `let`s; one of them is the new
binding and seven are refused, `SpecializationOptions.default` and `.cpuOnly`
with *"result type SpecializationOptions is a resilient struct; its size is not
part of its ABI"* and five with the nested-extension refusal.

`[PROVED]` 9. **One refusal reason in the committed F0 output was already not
reproducible from the committed generator, and F1's regeneration corrects it.**
`CoreAIDelegates.ext:ComputeUnitKind.availableKinds.getter` is recorded at HEAD
as *"not a function; only functions are bound"* and regenerates as *"generic:
generic signature"*. This was checked rather than assumed: a `swiftgo` built
from a worktree at `81ce30c` and run on H27 against both the CommandLineTools
and the Xcode-beta copies of the interface prints `generic: generic signature`
for that declaration in each case, so the committed artifact predates a commit
in the F0 series rather than describing a different input. F0's own record
warned that the drift gate cannot regenerate this package on DEV and that its
skip is not evidence the committed output is current; this is that warning
coming true, and it is the reason F1 regenerates the whole package on H27 rather
than editing it.

`[PROVED]` 10. `swiftgen/mutationmanifest_test.go`, which is the untagged gate
over the tagged mutation suite, gains eleven entries and **three recorded
anchors change value**. An anchor must appear in exactly one case, and F1's
cases collide with three older ones: `Self:   swiftcall.SelfNone,` (B1's *drop
x20*) now appears in three cases, `v.lib.runtime.Release(v.object)` (*class
release*) in three, and `m0.R1*0` and
`$s15CoreAIDelegates21SpecializationOptionsVMa` (two of F0's) in two each. Each
is replaced by a longer substring naming its own plan, field or replacement.
Nothing was removed, and the gate caught this itself — it is the reason the
first tagged run of this slice went red, before any of it was believed.

`[READ]` The CoreAI count sentence in
`docs/specs/coreai-callability-path-2026-08-17.md` and the two in
`docs/specs/f0-coreai-first-call-2026-08-17.md` are updated to the post-F1
numbers, with the F0 numbers kept beside them.

## What this does not do

`[READ]` **It does not load a model and it does not reach `loadFunction`.** The
numerator says so: 2 accepted against 41 refused, and the 301-candidate Swift
probe above says the blocker is the asset and not the ABI. Every route to an
`AIModel` receiver is still refused — two are `async`, one needs a bookmark of a
model that already exists, and the fourth is `model(for:options:)`, which needs
a model file this host does not have.

`[READ, added after F2]` The count is unchanged by F2 — still 2 accepted against
41 refused over 43, because F2 neither regenerated this package nor reached a
host with CoreAI. The two `async` routes named above are still refused, but no
longer for being `async`: F2 landed the async indirect result, the static async
member of a struct and the async member of a final class, and classified both
routes on DEV against the interface file. Their remaining blockers are the
foreign extension target, the foreign resilient result, four resilient aggregate
arguments, three defaults with no fetchable generator, arm64e, and a machine.
See `f2-coreai-async-route-2026-08-17.md` §7.

`[READ]` **It does not land Optional-of-resilient returns as a binding.** The
ABI is measured — this document's own runtime test proves both discriminator
polarities on DEV — and the generator still refuses the shape by name. The
reason is that no CoreAI declaration this slice can reach would use it: the only
one that returns an `Optional` of a resilient type without needing a model is
`SpecializationOptions.preferredComputeUnitKind`, and reaching it needs two
further admissions this slice did not measure — an indirect result buffer for a
static getter returning a resilient struct, and a receiver wrapper for a struct
that states a conformance. Landing the lowering with only a synthetic fixture
witness would ship generator surface no CoreAI declaration reaches, so the
measurement is landed in `swiftruntime`, where it is exercised, and the
generator's refusal stands.

`[READ]` **It does not construct a `Foundation.URL`.** The initializer is
`$s10Foundation3URLV15fileURLWithPathACSSh_tcfC` and its convention is measured
in a prior session, but binding it means generating against Foundation's own
interface, and passing the result to `model(for:options:)` means a resilient
struct parameter crossing a package boundary. Both are refused by name and
neither was attempted.

`[READ]` **It does not admit a `class var`, in either finality.** The final case
is now known to export a concrete getter, which removes the mechanical reason
for refusing it, and leaves the honest one: nothing has looked at whether that
getter reads the self register, and nothing generated calls one.

`[READ]` **It does not settle arm64e.** The same sentence as F0's: one direct
call through a `dlsym` address is settled and every signed-pointer path is not.
F1 adds two value-witness-table entry points to `swiftruntime`
(`getEnumTagSinglePayload`, `storeEnumTagSinglePayload`) reached by loading a
raw function pointer out of a VWT and branching to it from an arm64 process.
They work on DEV. Whether those entries are signed on arm64e was not checked,
and a run that did not fault is not a check.

`[READ]` **The drift gate still cannot regenerate `internal/coreaidelegates` on
DEV**, because the library it names is not there, and it still reports that as a
loud skip. What F1 adds is the hash check that does not skip:
`TestF1GeneratedFilesMatchTheirManifest` proves the four checked-in files are
byte for byte what the generator wrote, which is a weaker statement than "they
are current" and a much stronger one than nothing.

## The release commands

`[PROVED]` DEV, on the tree this document describes:

```
$ go test -count=1 ./...
(22 packages ok, 2 with no test files, exit 0)

$ go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/
ok  	github.com/tmc/swiftgo/swiftgen	1225.345s
(exit 0)
```

`[PROVED]` H27 has no Go toolchain, so neither command runs there. What runs
there is the generated package's own test binary, cross-compiled on DEV with
`CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go test -c
./internal/coreaidelegates/`, copied over and run: that is the transcript at the
top of this document, and it ends in `PASS`.

`[READ]` The tagged run **skips** `TestF0CoreAIMutationTeeth`,
`TestF1CoreAIMutationTeeth` and `TestF1CoreAIOwnershipMutationTeeth`, because
`SWIFTGO_COREAI_HOST` is unset and nothing below CoreAI can be established on a
host without it. The skip says so in those words. The F1 teeth above were run
separately with that variable set, which is the only way they can run at all.
