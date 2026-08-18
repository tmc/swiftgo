# K1 — CryptoKit called from Go, on DEV, with no second machine

2026-08-18. Everything below was produced on DEV. H27 was not used, not probed,
and is not a blocker for anything here.

K1 is the first framework call in this repository whose target is present on
the machine the tests run on. F0 and F1 call CoreAI, which exists on macOS 27
and nowhere else, so their gates skip here and a skip is not evidence. CryptoKit
ships with macOS. The consequence is written into the gate: presence is decided
by `dlopen`, and when `dlopen` succeeds nothing in the package may skip.

## Host

    $ sw_vers
    ProductName:		macOS
    ProductVersion:		26.6.1
    BuildVersion:		25G76
    $ uname -m
    arm64
    $ xcrun swiftc --version
    swift-driver version: 1.148.6 Apple Swift version 6.3.3 (swiftlang-6.3.3.1.3 clang-2100.1.1.101)
    Target: arm64-apple-macosx26.0
    $ go version
    go version go1.26.3 darwin/arm64

## Build identity of the thing that was called

The image is not on disk. Only `_CodeSignature` and `Resources` exist under
`Versions/A`, so the binary lives in the dyld shared cache, and the gate logs
that fact rather than assuming it:

    /System/Library/Frameworks/CryptoKit.framework/CryptoKit is not a file on disk
    (stat ...: no such file or directory) and dlopen still resolved it, so the
    image is in the dyld shared cache

    $ dyld_info -uuid /System/Library/Frameworks/CryptoKit.framework/CryptoKit
    /System/Library/Frameworks/CryptoKit.framework/CryptoKit [arm64e]:
        -uuid:
            8A415D0E-18E7-3C99-B89D-14805F500FB0

There is no arm64 slice to have loaded instead:

    $ ls /System/Volumes/Preboot/Cryptexes/OS/System/Library/dyld/
    ... dyld_shared_cache_arm64e ... dyld_shared_cache_x86_64 ...

and no `dyld_shared_cache_arm64`. The `.tbd` agrees:

    tbd-version:     4
    targets:         [ x86_64-macos, x86_64-maccatalyst, arm64e-macos, arm64e-maccatalyst ]
    install-name:    '/System/Library/Frameworks/CryptoKit.framework/Versions/A/CryptoKit'
    swift-abi-version: 7

sha256 of the `.tbd`: `596519486bd9ef9b47d067c242c347f6be7b0e149045d2c88ae12d43ba30177d`.

The interface the bindings were generated from:

    /Library/Developer/CommandLineTools/SDKs/MacOSX26.5.sdk/System/Library/Frameworks/
      CryptoKit.framework/Versions/A/Modules/CryptoKit.swiftmodule/arm64e-apple-macos.swiftinterface
    88087 bytes, sha256 aa317d8eec67bcc2963b89c28e2af4fc8682904be8c86e91c143075bd5ecb447
    // swift-compiler-version: Apple Swift version 6.3.2 (swiftlang-6.3.2.1.2 clang-2100.0.123.2)
    // swift-module-flags: -target arm64e-apple-macos26.5 ... -user-module-version 324.100.35
                           -module-name CryptoKit -package-name com.apple.security.CryptoKit

The copy `xcrun` selects out of Xcode's MacOSX26.5.sdk is byte-identical to it,
so no SDK-selection question arises the way it did for CoreAI in F0. The
manifest records the CommandLineTools path and the sha, and
`TestK1GeneratedFilesMatchTheirManifest` re-reads both off disk.

**arm64 caller, arm64e callee.** The test binary is arm64; the `-arch arm64e`
flag is a header gate (`Header.Validate`) and changes no lowering. The nineteen
calls below crossed arm64 → arm64e through a `dlsym` address. As in F0, that
settles a direct call to an exported function returning a value in registers,
and nothing about a signed function pointer handed across the boundary.

## What is bound: the accounting

    $ go run ./cmd/swiftgo gen -macos 26.0 -arch arm64e \
        /Library/Developer/CommandLineTools/SDKs/MacOSX26.5.sdk/.../arm64e-apple-macos.swiftinterface \
        CryptoKit /System/Library/Frameworks/CryptoKit.framework/CryptoKit -o internal/cryptokit
    19 accepted, 503 refused

Before the generator change in this slice the same command printed
`18 accepted, 504 refused`. The one declaration that moved is
`CryptoKit.ext:SecureEnclave.isAvailable.getter`; no accepted declaration was
lost, and forty refusals changed their REASON without changing their verdict
(see "Changed expectations").

`internal/cryptokit/swiftgen.json` carries the accounting the generator wrote:

    swiftgen.json: 522 declarations, 19 accepted, 503 refused,
      target arm64e-apple-macos26.5,
      interface aa317d8eec67bcc2963b89c28e2af4fc8682904be8c86e91c143075bd5ecb447

`TestK1ConformanceAccounting` freezes what that means, reading
`conformance.json` back off disk:

    522 declarations: 19 accepted, 503 refused over 64 distinct reasons;
      the 16 frozen reasons cover 421 of the refusals

The nineteen accepted identities are named individually in
`k1AcceptedIdentities`, so "19 accepted" is a statement about WHICH nineteen.
The sixteen frozen refusal reasons are every reason accounting for five or more
declarations, with its exact count, and a seventeenth reason growing past five
without being frozen is a failure. The head of the histogram:

    248  not a function; only functions are bound
     25  receiver parent has inheritance or conformance
     24  generic-runtime: conformance requirement D : Foundation.DataProtocol; no witness table is acquired
     16  unsupported-shape: member of extension CryptoKit.HPKE; nested extension
     15  generic receiver parent
     13  generic: generic signature
     12  property accessor is unresolved or unsupported
     12  unsupported-shape: member of extension CryptoKit.Insecure; nested extension
     11  unsupported property type
      8  member of extension HPKE; no receiver wrapper is built for that type
      7  receiver parent is not a resilient struct
      7  protocol requirement; witness dispatch is unmeasured — the entry point is a witness table slot, not a symbol
      7  generic-runtime: conformance requirement D : CryptoKit.Digest; no witness table is acquired
      6  unsupported-shape: inout parameter of type Swift.Hasher; only a whole-word integer pointee's storage is measured
      5  generic-runtime: conformance requirement S : Foundation.DataProtocol; no witness table is acquired
      5  member of extension SecureEnclave; no receiver wrapper is built for that type

The 248 largest bucket is type declarations, not callables: the callable
denominator is 274, of which 19 are bound.

## THE RUN

    $ go test -count=1 -v -run TestK1 ./internal/cryptokit/

    === RUN   TestK1NothingMaySkipOnAHostThatHasCryptoKit
        dlopen(/System/Library/Frameworks/CryptoKit.framework/CryptoKit) succeeded, so from here nothing in this package may skip
        /System/Library/Frameworks/CryptoKit.framework/CryptoKit is not a file on disk (stat /System/Library/Frameworks/CryptoKit.framework/CryptoKit: no such file or directory) and dlopen still resolved it, so the image is in the dyld shared cache
    --- PASS: TestK1NothingMaySkipOnAHostThatHasCryptoKit (0.00s)
    === RUN   TestK1CryptoKitFamilyAgreesWithSwift
        Go SHA256.byteCount           = 32    Swift print(CryptoKit.SHA256.byteCount) = 32
        Go SHA384.byteCount           = 48    Swift print(CryptoKit.SHA384.byteCount) = 48
        Go SHA512.byteCount           = 64    Swift print(CryptoKit.SHA512.byteCount) = 64
        Go SHA3_256.byteCount         = 32    Swift print(CryptoKit.SHA3_256.byteCount) = 32
        Go SHA3_384.byteCount         = 48    Swift print(CryptoKit.SHA3_384.byteCount) = 48
        Go SHA3_512.byteCount         = 64    Swift print(CryptoKit.SHA3_512.byteCount) = 64
        Go SHA256.blockByteCount      = 64    Swift print(CryptoKit.SHA256.blockByteCount) = 64
        Go SHA384.blockByteCount      = 128   Swift print(CryptoKit.SHA384.blockByteCount) = 128
        Go SHA512.blockByteCount      = 128   Swift print(CryptoKit.SHA512.blockByteCount) = 128
        Go SHA3_256.blockByteCount    = 136   Swift print(CryptoKit.SHA3_256.blockByteCount) = 136
        Go SHA3_384.blockByteCount    = 104   Swift print(CryptoKit.SHA3_384.blockByteCount) = 104
        Go SHA3_512.blockByteCount    = 72    Swift print(CryptoKit.SHA3_512.blockByteCount) = 72
        Go SHA256Digest.byteCount     = 32    Swift print(CryptoKit.SHA256Digest.byteCount) = 32
        Go SHA384Digest.byteCount     = 48    Swift print(CryptoKit.SHA384Digest.byteCount) = 48
        Go SHA512Digest.byteCount     = 64    Swift print(CryptoKit.SHA512Digest.byteCount) = 64
        Go SHA3_256Digest.byteCount   = 32    Swift print(CryptoKit.SHA3_256Digest.byteCount) = 32
        Go SHA3_384Digest.byteCount   = 48    Swift print(CryptoKit.SHA3_384Digest.byteCount) = 48
        Go SHA3_512Digest.byteCount   = 64    Swift print(CryptoKit.SHA3_512Digest.byteCount) = 64
        Go SecureEnclave.isAvailable  = true  Swift print(CryptoKit.SecureEnclave.isAvailable) = true
    --- PASS: TestK1CryptoKitFamilyAgreesWithSwift (0.52s)
    === RUN   TestK1FamilyValuesAreDistinct
        18 declarations, 7 distinct values: [32 48 64 72 104 128 136]
        the most popular value covers 5 of 18 declarations, so any single constant fails at least 13
    --- PASS: TestK1FamilyValuesAreDistinct (0.00s)
    PASS
    ok  	github.com/tmc/swiftgo/internal/cryptokit	0.929s

The generated differential runs the same nineteen comparisons through
`swiftgen.Verify`:

    $ go test -count=1 -v ./internal/cryptokit/
    === RUN   TestDifferential
    --- PASS: TestDifferential (0.51s)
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
    PASS
    ok  	github.com/tmc/swiftgo/internal/cryptokit	0.796s

**Why the family and not one target.** `byteCount` is a compile-time constant,
so one target is a weak oracle: a binding that hardcoded 32 would agree with
Swift about `SHA256Digest`. Eighteen declarations of one shape take seven
distinct values, and the most popular of those covers five, so any single
constant is wrong for at least thirteen. `TestK1FamilyValuesAreDistinct` states
that as three separate assertions: the SHA-2 digest triple is pairwise
distinct, the family takes at least three distinct values, and no one value
covers half of it.

**Why the Swift oracle even so.** The expectation is Swift's own answer,
produced by a program compiled and run on this host inside the same test, never
a literal in the test file. The oracle is a hard failure and never a skip when
`swiftc` is absent, because without it the only expectation left is a literal.

## The enum, and what it cost

`SecureEnclave.isAvailable` is a static getter of an ENUM returning Bool,
declared in a same-module `extension CryptoKit.SecureEnclave` (interface line
1085). Its symbol differs from `SHA256Digest.byteCount`'s in exactly two
letters — the nominal letter `O` against `V`, and the result letter `Sb`
against `Si` — and in nothing else.

    $s9CryptoKit13SecureEnclaveO11isAvailableSbvgZ
    $s9CryptoKit12SHA256DigestV9byteCountSivgZ

[PROVED, controlled variation against the compiler]
`swiftmangle.TestK1EnumStaticAgainstCompiler` builds a module named CryptoKit
holding an enum with the same static in its BODY and in a same-module
EXTENSION, plus the struct control, and compares `MangleAccessor` against
`nm -gU` + `swift demangle`:

    --- PASS: TestK1EnumStaticAgainstCompiler (0.16s)
        --- PASS: .../static_CryptoKit.SecureEnclave.isAvailable.getter_:_Swift.Bool
        --- PASS: .../static_CryptoKit.SecureEnclave.inBody.getter_:_Swift.Bool
        --- PASS: .../static_CryptoKit.SHA256Digest.byteCount.getter_:_Swift.Int

The same test asserts the mechanism rather than the spelling: neither enum
static exports a dispatch thunk, and both forms begin with the bare nominal
context `$s9CryptoKit13SecureEnclaveO`, so a same-module extension writes no
extension-context component and the body form and the extension form differ
only in the property's own name. That is why the extension form is admitted on
the same evidence as the body form.

Three one-condition changes admit it:

- `swiftinterface.ResolveExtensionProvenance` indexes local enums as well as
  structs and final classes. `ResolveImportedExtensions` still refuses an enum,
  because a FOREIGN extension does write an extension-context component and the
  letter inside that component was not measured.
- `swiftinterface.staticGetterRefusal` admits `KindEnum`.
- `swiftgen.staticGetterReceiver` maps `KindEnum` to `swiftmangle.Enum` on both
  the body and the extension routes.

The reason is the same one that admits a struct: an enum cannot be subclassed,
so a static member of one exports a concrete getter and no thunk, and the
direct symbol is the only entry point there is.

[PRIOR SLICE, NOT RE-RUN HERE] The self register of this getter was reported
dead by a hand-written probe in the preceding measurement slice — the call
answered `true` with a zero metatype as well as with the enum's own. That was
not reproduced in K1 and no gate here asserts it, so it is not evidence this
record stands on. The binding acquires and places the metatype anyway, exactly
as the struct and class static getters do, and nothing here rests on the
register being dead. F0 and F1 carry their equivalent as a MEASUREMENT case in
the tagged suite that must still pass; K1 does not, and that is a gap.

## TEETH

Seven mutation cases, all registered in `swiftgen/mutationmanifest_test.go`.
Each tar-copies the working tree (never `git checkout --`), runs the NULL
CONTROL on an unmutated copy first, applies one rewrite, re-reads the artifact
off disk to prove the rewrite landed, and fails if the gate still passed. A
copy that fails to build, or whose gate reports `--- SKIP`, or in whose output
`=== RUN <gate>` does not appear, is rejected rather than credited.

**All seven were caught by an assertion, none by a fault.** They run locally —
unlike F0's and F1's, which build here and run on H27 over ssh.

    $ go test -count=1 -tags swiftgenmutation -timeout 60m -v \
        -run 'TestK1CryptoKitMutationTeeth|TestK1AntiSkipMutationTeeth' ./swiftgen/

    --- PASS: TestK1CryptoKitMutationTeeth (8.47s)
        --- PASS: .../a_hardcoded_byteCount_that_ignores_the_callee (1.55s)
        --- PASS: .../the_wrong_digest's_symbol_resolved_under_the_right_name (1.39s)
        --- PASS: .../the_resolution_failure_dropped,_so_a_null_symbol_is_called_anyway (1.40s)
        --- PASS: .../the_enum_nominal_letter_written_as_a_struct's (1.02s)
        --- PASS: .../the_enum_metadata_accessor's_nominal_letter_written_as_a_struct's (1.06s)
    --- PASS: TestK1AntiSkipMutationTeeth (4.15s)
        --- PASS: .../the_handle_left_unopened_on_a_host_whose_image_opens (1.19s)
        --- PASS: .../the_oracle's_toolchain_reported_absent (1.10s)
    ok  	github.com/tmc/swiftgo/swiftgen	18.421s

Each was also reproduced by hand in a scratch copy under `~/tmp/k1/`, with the
null control first, so the exact disagreement can be quoted.

### 1. A hardcoded byteCount that ignores the callee — assertion, with a number

The `result` is kept named and multiplied by zero, because a mutant that fails
to build is REJECTED and `declared and not used: result` is exactly that.

    === NULL CONTROL ===
    ok  	github.com/tmc/swiftgo/internal/cryptokit	1.153s
    --- FAIL: TestK1CryptoKitFamilyAgreesWithSwift (0.40s)
        Go SHA384Digest.byteCount     = 32    Swift print(CryptoKit.SHA384Digest.byteCount) = 48
        SHA384Digest.byteCount: Go = 32, Swift = 48

### 2. The wrong digest's symbol under the right name — assertion, with a number

`SHA384`'s getter bound to `SHA256`'s name in the resolution table. Both symbols
exist, both resolve, the call returns a plausible integer, and the plan's own
`Symbol` field is untouched so the symbol assertion in the gate does not see it
either. Only the differential separates them.

    === NULL CONTROL ===
    ok  	github.com/tmc/swiftgo/internal/cryptokit	1.180s
    --- FAIL: TestK1CryptoKitFamilyAgreesWithSwift (0.37s)
        Go SHA256Digest.byteCount     = 48    Swift print(CryptoKit.SHA256Digest.byteCount) = 32
        SHA256Digest.byteCount: Go = 48, Swift = 32
        Go SHA384Digest.byteCount     = 48    Swift print(CryptoKit.SHA384Digest.byteCount) = 48

### 3. A dropped resolution, so a null symbol is called anyway — assertion

`Open` still `dlopen`s the image and still succeeds, so the handle is live and
`check()` passes; every symbol is left null and called. Caught by
`swiftcall.Plan.Execute`'s own refusal, which the generated binding turns into a
panic naming the declaration. It is an assertion and not a fault: the call never
reaches address zero.

    === NULL CONTROL ===
    ok  	github.com/tmc/swiftgo/internal/cryptokit	1.097s
    --- FAIL: TestK1CryptoKitFamilyAgreesWithSwift (0.37s)
    panic: cryptokit: SHA256ByteCount: metadata for CryptoKit.SHA256: nil Swift target [recovered, repanicked]

### 4. The enum-vs-struct nominal kind swapped — assertion

`O` written as `V` in the getter's mangled name. The length prefix is unchanged,
so the name is well formed and simply names nothing.

    --- FAIL: TestK1CryptoKitFamilyAgreesWithSwift (0.00s)
        /System/Library/Frameworks/CryptoKit.framework/CryptoKit is present on this host and
        the generated package did not open against it: cryptokit: resolve
        $s9CryptoKit13SecureEnclaveV11isAvailableSbvgZ: dlsym
        $s9CryptoKit13SecureEnclaveV11isAvailableSbvgZ: dlsym(0x36399e728,
        $s9CryptoKit13SecureEnclaveV11isAvailableSbvgZ): symbol not found

This run also demonstrates the anti-skip design paying for itself. The same
mutated tree printed, from the generated test's `TestMain`:

    swiftgen: the image this package binds is not on this host, so every test that
    calls it is skipped: /System/Library/Frameworks/CryptoKit.framework/CryptoKit:
    cryptokit: resolve $s9CryptoKit13SecureEnclaveV11isAvailableSbvgZ: ... symbol not found

— that is, `TestDifferential` would have SKIPPED and the package would have
reported `ok`. The K1 gate FAILED instead. This is F0's skip hazard, reproduced
on DEV against a framework every Mac has.

### 5. The enum metadata accessor's nominal letter swapped — assertion

`$s9CryptoKit13SecureEnclaveOMa` → `...VMa`. The static path needs two symbols
and this is the second place the nominal letter is written; a generator that got
the getter right and the accessor wrong would otherwise be caught by nothing.

### 6. The handle left unopened on a host whose image opens — assertion

The state the anti-skip gate exists for. Without that assertion this is a SKIP
at every differential case and an `ok` at the package line.

### 7. The oracle's toolchain reported absent — assertion

This plants the PRECONDITION of the second skip rather than a defect: on a host
with no Swift compiler, `swiftgen.Verify` skips `TestDifferential` and the
package reports `ok` having compared nothing. It is the only way to reach that
state on a host that has a compiler.

## Every existing tooth's span

Requirement, from F2: a tooth whose span drifted reports green for a defect it
no longer reaches, and the runner catches that only when the span is actually
applied. The full tagged suite was run on the tree being shipped —
`go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/` — which
applies every recorded case's `old` span and fails with "does not contain %q, so
this mutation never applied" for any that drifted. The result is recorded under
"Release commands" below.

`swiftgen.TestMutationManifestIsTheTaggedSuite` additionally requires every
recorded anchor to appear in exactly one case, and every tagged case to be
recorded. It passes with the seven K1 entries added.

Sixteen cases are NOT covered by that run: F0's eight and F1's eight, which
build here and run their gate on a macOS 27 host over ssh and therefore skip
without `SWIFTGO_COREAI_HOST`. Their spans were checked separately and
statically, by parsing every tagged source in `swiftgen/` and requiring each
case's `old` string to be present in the file it names (tool at
`~/tmp/k1/spancheck`):

    cases=288  span-present=57  span-gone=0  no-file-span=227

plus four T1a cases whose `file` is package-relative rather than repo-relative
and which the tool could not resolve; each was checked by hand and found
present exactly once in `swiftinterface/generic.go`. So **61 of 61 spans that
name a file on disk are present, and none has drifted.** The remaining 227
literals are refusal tables and `mutation`/`gateMutation` cases whose target is
freshly GENERATED output, so their span exists only during a run — those are
covered by the tagged run and by nothing else.

## Changed expectations

Nothing was deleted. Three expectations changed VALUE.

1. `swiftinterface/f0_staticgetter_test.go`, case `onAnEnum`:

       was: {"onAnEnum", VerdictMetatypeSelf, "static property of enum"}
       now: {"onAnEnum", VerdictDirect, ""}

   The old refusal said the enum static was not measured. It is now measured:
   against the compiler in `TestK1EnumStaticAgainstCompiler`, and against Swift
   on the shipped CryptoKit in `TestK1CryptoKitFamilyAgreesWithSwift`. Two
   neighbours were ADDED beside it, not substituted for it: `onAnEnumExtension`
   (the extension route, `VerdictDirect`) and `onAProtocolExtension` (the
   control, still `VerdictUnsupportedShape`, "extension target is missing or
   ambiguous"), so the change cannot read as "any nominal now".

   The controlled variation, run against the unmodified classifier with the new
   expectations in place:

       --- FAIL: TestF0StaticGetterAdmission/onAnEnum
           verdict "metatype-self" (static property of enum E; ...), want "direct"
       --- FAIL: TestF0StaticGetterAdmission/onAnEnumExtension
           verdict "unsupported-shape" (member of extension M.E; extension target is
           missing or ambiguous), want "direct"

   `onAProtocolExtension` is stable both ways, which is what makes it a control.

2. The refusal text for a static property of a kind that is still refused:

       was: "; the self register is measured for a non-generic struct and for a
             non-generic final class, and a <kind> is neither"
       now: "; the self register is measured for a non-generic struct, a
             non-generic enum and a non-generic final class, and a <kind> is none
             of them"

   The sentence had to change because it was no longer true. The refusal itself
   is unchanged for every kind that still has one.

3. The drift gate's presence rule for a library, and its regeneration
   arguments. Both were wrong and both were invisible until a committed package
   named a shared-cache image on a host that has it.

   `firstMissing(iface, man.Library)` decided a library's presence by `os.Stat`.
   CryptoKit's binary is not a file, so the gate reported:

       SKIPPED, which is not evidence: ../internal/cryptokit not regenerated:
       /System/Library/Frameworks/CryptoKit.framework/CryptoKit is absent on this
       host, so this package was not checked for drift

   on the very machine the package was generated on. The library is now decided
   by `swiftcall.Open` — the same dlopen the generator resolves symbols through
   — with the stat kept as a fallback so that a file that exists and will not
   load stays a failure rather than an absence.

   That exposed the second: `genArgs` never passed `-arch`, so the regeneration
   of an arm64e package failed at the header gate:

       ../internal/cryptokit cannot be regenerated by the current generator: exit status 1
       swiftgo: .../arm64e-apple-macos.swiftinterface: interface header: target
       "arm64e-apple-macos26.5" is arm64e; swiftgo generates for arm64 only

   `genArgs` now reads the architecture out of the target the manifest recorded.
   Both were invisible before because the only committed arm64e package,
   internal/coreaidelegates, names an SDK this host does not have and was
   skipped before the regeneration was ever attempted. After the change the gate
   regenerates internal/cryptokit and compares the bytes:

       generated packages outside testdata: 2
       SKIPPED, which is not evidence: ../internal/coreaidelegates not regenerated: ...
       --- PASS: TestCommittedOutputIsCurrent (0.56s)

   with internal/cryptokit no longer in the skip list. The five existing drift
   teeth still pass unchanged.

4. The CryptoKit refusal-reason histogram. Forty declarations changed their
   REASON without changing their verdict, all of them type declarations nested
   in extensions of enums:

       was: not a function; only functions are bound
       now: member of extension <Enum>; no receiver wrapper is built for that type

   The new reason is the accurate one — the extension target now resolves, so
   the refusal names the real blocker instead of the first one reached. No
   declaration moved from refused to accepted except
   `CryptoKit.ext:SecureEnclave.isAvailable.getter`, and none moved from
   accepted to refused.

## What this does not do

- **It does not hash anything.** No CryptoKit function that computes is called.
  Every bound declaration is a nullary static getter of a constant.
  `SHA256.hash(data:)` is `@inlinable` and has NO SYMBOL to call at all; the
  route to a digest is `init` / `update(bufferPointer:)` / `finalize()`, and all
  three are refused today — `receiver parent has inheritance or conformance`
  (SHA256 conforms to Sendable, a marker protocol that emits no runtime
  artifact), and behind that a resilient-struct initializer, a mutating method
  with `inout` self, and a resilient-struct result. Four named capabilities, of
  which the aggregate work unlocks one.
- **It does not bind the Insecure family.** Six static getters of the same shape
  as the bound eighteen are refused for `nested extension`
  (`extension CryptoKit.Insecure { public enum SHA1 ... }`). Their symbols were
  shown to mangle correctly in a previous slice, but a symbol-level proof is not
  a call, and `swiftmangle.Property` still has no `TypeKinds` field, so a static
  property of a NESTED type is refused outright. Nothing in this slice changed
  that.
- **It does not admit a foreign-module enum extension.**
  `ResolveImportedExtensions` still refuses one. A same-module extension writes
  no extension-context component; a foreign one does, and the enum's letter
  inside that component was not measured.
- **It does not admit anything but a static getter of an enum.** An instance
  method of an enum, an enum's initializer, and an enum static returning
  anything but a measured scalar remain refused. The extension resolver now
  RESOLVES enum extensions, which moved forty refusal reasons, but every one of
  those forty is still refused.
- **It does not measure an arm64e process.** Every call is an arm64 caller
  reaching arm64e code through a `dlsym` address. A signed function pointer
  crossing the boundary — a closure context, a vtable word, a witness table
  entry — remains unmeasured.
- **It does not freeze a full ledger for CryptoKit** the way B0 freezes one for
  the fixture. The denominator, the nineteen accepted identities and the head of
  the refusal histogram are frozen; the tail of 48 reasons accounting for fewer
  than five declarations each is not, and a change inside that tail is invisible
  to the gate unless it pushes a reason past five.
- **It does not give the drift gate's new presence rule a tooth of its own.**
  Reverting `libraryMissing` to a stat puts internal/cryptokit back in the skip
  list, and the drift gate LOGS a skip rather than failing on one — because
  internal/coreaidelegates legitimately skips on this host. So the evidence for
  that change is the before/after quoted under "Changed expectations", not a
  mutation case. Making a skip fail would need the gate to know which packages
  are expected to be checkable here, which this slice did not build.
- **It does not carry a self-register MEASUREMENT case.** F0 and F1 each keep
  cases in the tagged suite that rewrite the self register and must still PASS,
  so a measurement that started failing would be as loud as a tooth that stopped
  catching. K1 has none: the enum getter's self register was reported dead by a
  hand-written probe in the preceding slice and was not reproduced here.
- **It does not claim a timing.** Nothing here is a timing result.

## Release commands

Both were run on the tree being shipped, after every change in this record.

    $ go test -count=1 ./...
    ?   	github.com/tmc/swiftgo/cmd/swiftcensus	[no test files]
    ok  	github.com/tmc/swiftgo/cmd/swiftgo	0.756s
    ?   	github.com/tmc/swiftgo/example/swiftuicounter	[no test files]
    ok  	github.com/tmc/swiftgo/internal/census	0.952s
    ok  	github.com/tmc/swiftgo/internal/cgofreeprobe	4.821s
    ok  	github.com/tmc/swiftgo/internal/coreaidelegates	4.621s
    ok  	github.com/tmc/swiftgo/internal/cryptokit	5.010s
    ok  	github.com/tmc/swiftgo/internal/dl	0.992s
    ok  	github.com/tmc/swiftgo/internal/objcblock	5.177s
    ok  	github.com/tmc/swiftgo/internal/swiftuiprobe	1.251s
    ok  	github.com/tmc/swiftgo/internal/swiftuiprobe/v2gen	1.384s
    ok  	github.com/tmc/swiftgo/swiftarray	117.312s
    ok  	github.com/tmc/swiftgo/swiftcall	38.201s
    ok  	github.com/tmc/swiftgo/swiftclosure	13.228s
    ok  	github.com/tmc/swiftgo/swiftdispatch	8.812s
    ok  	github.com/tmc/swiftgo/swiftexistential	9.026s
    ok  	github.com/tmc/swiftgo/swiftgen	30.406s
    ok  	github.com/tmc/swiftgo/swifthashed	9.564s
    ok  	github.com/tmc/swiftgo/swiftinterface	4.457s
    ok  	github.com/tmc/swiftgo/swiftkeypath	8.982s
    ok  	github.com/tmc/swiftgo/swiftmangle	37.487s
    ok  	github.com/tmc/swiftgo/swiftopaque	9.670s
    ok  	github.com/tmc/swiftgo/swiftruntime	22.220s
    ok  	github.com/tmc/swiftgo/swiftstring	7.921s
    ok  	github.com/tmc/swiftgo/swiftui	3.703s
    EXIT=0

    $ go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/
    ok  	github.com/tmc/swiftgo/swiftgen	1839.458s
    EXIT=0

The second is the span check of record: every recorded case's `old` span was
applied against the tree being shipped, and a span that no longer matched would
have been `%s does not contain %q, so this mutation never applied and proves
nothing`. Sixteen cases were SKIPPED rather than applied, all of them the remote
CoreAI ones, and the skip names its own reason:

    --- SKIP: TestF0CoreAIMutationTeeth (0.00s)
        SKIPPED, which is not evidence: set SWIFTGO_COREAI_HOST=user@host to a
        macOS 27 host with CoreAI on it, and re-run.
    --- SKIP: TestF1CoreAIMutationTeeth (0.00s)
    --- SKIP: TestF1CoreAIOwnershipMutationTeeth (0.00s)

Those sixteen are the ones covered by the static span check above instead.

The tree was dirty from a concurrent workflow at two points during this slice.
At 03:41 the whole working tree was reverted by something outside this session —
that workflow's `internal/fixture/fixture.swift` and `swiftmangle/function.go`
edits went with it, as did every tracked-file edit of this slice, which had to
be reapplied from a copy under `~/tmp/k1/`. Both release runs above were made
after that, on a tree carrying only this slice's changes, and both are green, so
no failure in this record belongs to another workflow.
