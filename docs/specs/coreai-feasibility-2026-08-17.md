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
stubs, measured on the MacOSX27.0.sdk `arm64e-apple-macos` interfaces. The md5
column is not decoration: a denominator keyed by module name is not a
well-formed claim, because the same module name denotes different bytes across
SDK seeds. Freeze on the hash.

| module | lines | extension blocks | public decls | md5 |
|---|---|---|---|---|
| CoreAI | 9 | 0 | 0 (re-export only) | `abc04d3f1d9ad37b3aaf1b8ee19aff4b` |
| CoreAIDelegates | 122 | 8 | 33 | `911449a0b3aa9bf88d2513284897a207` |
| CoreAIRuntime | 1428 | 54 | 191 | `7cd2b1199aeab8b7cd869861bdefe49c` |
| CoreAIAsset | 247 | 15 | 76 | `f9839abc0a35120b0c8fc4b979a48934` |
| CoreAICommon | 9 | 0 | 0 | `46319eab5972bb848b152cf460bf3ffb` |
| CoreAICache | 9 | 0 | 0 | `e63a9efe363a64fa27a6a65edb0dcf95` |
| CoreAICompiler | 10 | 0 | 0 | `c9d3ec207bbbd9f1b3ed59ac32f146d2` |

`[PROVED]` An earlier revision of this table said CoreAIRuntime was 1430 lines.
It is 1428. `8737DC77` measured 1428 independently and we briefly took the
two-line gap for the first SDK skew between the DEV and H27 arms. It was not:
every md5 above reproduces theirs exactly, and H27's own copy is byte-identical
to the local Xcode-beta SDK —

    ssh tmc2@10.0.76.103 'md5 -q "$(xcrun --sdk macosx --show-sdk-path)/System/\
      Library/SubFrameworks/CoreAIRuntime.framework/Versions/A/Modules/\
      CoreAIRuntime.swiftmodule/arm64e-apple-macos.swiftinterface"'
    # 7cd2b1199aeab8b7cd869861bdefe49c   (macOS 27.0, 1428 lines)

so the 1430 was this document's own miscount and nothing else. The consequence
runs the other way from the one we feared: `8737DC77` had narrowed their
retraction of the beta-churn warning to "accurate against my SDK copy" out of
caution. That caution is unnecessary. Both arms read the same bytes, so the
withdrawal in §Withdrawn claims stands at full strength.

`[INFERRED]` The denominator for a CoreAI frozen scenario is this union, ~300
public declarations, not the 254 of one file. The count is a grep over `public
<keyword>` and is a bound, not the attributer's verdict; E1 must re-run the
real instrument over the union.

`[READ]` `8737DC77` measures the same union at 391 with a line-anchored
`^\s*(@attr )*(public|open)` grep, and recommends the ~300 figure over theirs as
the *mangling* denominator. The two must not be blended: F0 should state one
definition and derive every number from that one instrument.

`[PROVED]` A frozen CoreAI scenario must also say **which** denominator it
freezes, because the interface closure and the shipped symbol set are different
sets. CoreAICompiler is the extreme case — 3 public declarations in a 10-line
interface, against ~353 symbols in `CoreAICompiler.tbd`. An interface-only
census is complete for the public API and silent about the rest.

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

### `@_originallyDefinedIn` is a first-class field, not a CoreAI special case

`[READ]` `8737DC77` inventoried the attribute across all 261 public
`arm64e-apple-macos` interfaces in MacOSX27.0.sdk — Frameworks 189,
SubFrameworks 12, `usr/lib/swift` 60; PrivateFrameworks ships none. Ten files
carry it, 2,160 blocks, 8,110 attribute lines. Every file targets exactly one
module. CoreAIDelegates, at one block, is the *smallest* instance in the SDK.
SwiftUICore is 1,673 blocks retargeting SwiftUI; RealityFoundation 454 →
RealityKit; CoreFoundation 23 → CoreGraphics.

Three structural facts change E1's shape, and the first two would each have let
a green gate ship a silent null:

`[PROVED]` **The subject is not always an extension**, so ODI cannot be handled
inside an extension-member path. Of the 2,160 blocks `8737DC77` counted, 1,216
are extensions and ~944 are not. Reproduced here against the largest instance:

    awk '/@_originallyDefinedIn/{r=1;next} r&&NF{print $1" "$2; r=0}' \
      SwiftUICore.swiftinterface | sort | uniq -c | sort -rn
    # 159 @frozen nonisolated / 151 public struct / 122 extension SwiftUICore::View
    # 116 @frozen public / 34 public protocol / 23 public enum ...

E1 must resolve the mangling module as a general attribute on whatever
declaration is being mangled, with extension membership orthogonal to it.

`[READ]` **The platform-attribute run is variable; do not consume a fixed five.**
Blocks by attribute count: 1→39, 2→12, 3→493, 4→**1,512**, 5→104. This
document's own "one block × five platforms" observation is correct for CoreAI
but describes the *rarest* shape, 104 of 2,160. Consume until the first
non-attribute line.

`[READ]` **Qualified extension subjects are universal**, not a CoreAI quirk:
1,216 of 1,216 are written `Module::Type`, zero unqualified. `[INFERRED]` This
sharpens the open Swift 6.3.3-vs-6.4 question in §4 into a testable
hypothesis: if 6.3.3 prints these subjects unqualified, the parser must accept
both spellings for the same declaration. That is a better thing to test than
the extension-refusal count.

**Revised E1 gate.** The requirement stated above — a gate that goes red if the
mangling module is taken from the parsed file — is widened: it must go red for
a **non-extension subject as well as an extension one**. Left as written, the
gate passes while 44% of the SDK's instances stay unhandled.

### The override belongs to the block, and it removes rather than retargets

`[PROVED]` This is the sharpest constraint in E1 and it invalidates the obvious
implementation. `CoreAIDelegates.swiftinterface` has **four** blocks extending
the same type, and only one carries the attribute:

    grep -n 'extension CoreAIRuntime::AIModel\|@_originallyDefinedIn' \
      CoreAIDelegates.swiftinterface
    # 15:extension CoreAIRuntime::AIModel {
    # 22:extension CoreAIRuntime::AIModel {
    # 108:extension CoreAIRuntime::AIModel {
    # 114-118:@_originallyDefinedIn(module: "CoreAIRuntime", <5 platforms>)
    # 119:extension CoreAIRuntime::AIModel {

`[PROVED]` Both manglings ship side by side in the same tbd document
(`CoreAIDelegates.tbd`, own-document install-name, 341 symbols):

    non-ODI  _$s13CoreAIRuntime7AIModelV0A11AIDelegatesE10contentsOf7options...
    ODI      _$s13CoreAIRuntime7AIModelV12loadFunction5namedAA09InferenceE0VSgSS_tKF

Read those two against each other. The non-ODI form carries an
extension-context component `0A11AIDelegatesE` — a substitution for `CoreAI`,
then `11AIDelegates`, then the `E` marker — after the extended type. The ODI
form has **no extension marker at all**: it mangles exactly as though the member
were declared inline in CoreAIRuntime.

**This next paragraph was wrong and is corrected below. It is left standing
because it was published to `8737DC77` and adopted there.** An earlier revision
concluded: "`@_originallyDefinedIn` does not swap a module string, it *removes*
the extension-context component," and that an implementation substituting the
original module into the marker emits a form that does not exist.

`[PROVED]` That is true of CoreAI and **false as a general rule** — it describes
one of two cases. Reproduced locally on DEV (Swift 6.3.3), all four shapes from
one compiled fixture, read with `nm -gU`:

    ext of local type, no ODI      _$s4vfix5VHostV5vSameSiyF
                                     -> no marker
    ext of local type, ODI VMoved  _$s4vfix5VHostV6VMovedE11vMovedLocalSiyF
                                     -> MARKER KEPT, holding the ODI module
    ext of Foundation.UUID, no ODI _$s10Foundation4UUIDV4vfixE13vForeignPlainSiyF
                                     -> marker holds the extending module
    ext of Foundation.UUID,        _$s10Foundation4UUIDV13vForeignMovedSiyF
        ODI Foundation               -> MARKER REMOVED

`[INFERRED]` **The actual rule:** an extension member carries an
extension-context component *iff the extension's mangling module differs from
the extended type's module*. `@_originallyDefinedIn` changes the extension's
mangling module; the component's presence follows from the comparison. It
neither always removes nor always substitutes.

CoreAI vanishes the component only because CoreAIDelegates extends
`CoreAIRuntime::AIModel` and retargets to CoreAIRuntime — *the extended type's
own module* — so the two coincide. Generalizing from that single instance was
the error.

`[PROVED]` The cost of the error, measured against the SDK's largest instance.
SwiftUICore extends its own types and retargets to SwiftUI, so the modules
differ and the marker is kept:

    SwiftUICore.tbd own document: 67,592 symbols
    extension-context markers by module: {'SwiftUI': 26830}

A binder implementing "ODI removes the marker" would be correct for CoreAI's
handful and emit a non-existent symbol for **26,830** SwiftUICore entry points.
The rule that was supposed to prevent a silent `0x0` would have caused one, at
four orders of magnitude greater scale than the case it was drawn from.

`[PROVED]` **The comparison rule above is itself incomplete: protocols always
carry the marker.** `8737DC77` found 19 counterexamples in the CoreAI data, all
protocol extensions, and proposed the completion as a hypothesis with no
controlled test. One compile falsifies or confirms it, and it confirms — with a
struct control in the same binary:

    extension PSpec (same module, no ODI, protocol)
      _$s4pfix5PSpecPAAE5defltSiyF     MARKER PRESENT (AA = same module, E)
    extension SHost (same module, no ODI, struct)
      _$s4pfix5SHostV16sameModuleStructSiyF    no marker

So the rule is: the extension-context component is present **iff the extension's
mangling module differs from the extended type's module, or the extended type is
a protocol**. The protocol case is not an exception but a necessity — the marker
is what distinguishes a default implementation from the requirement it
satisfies, so dropping it would collide with the requirement's own mangling.

`[PROVED]` **A fourth silent failure follows, and it is the first one that is
not fail-fast.** A protocol requirement with a default implementation emits two
callable symbols with the same name, module and signature at different
addresses — the dispatch thunk, which goes through the witness table to whatever
conforming type the caller holds, and the extension default, which is the
fallback body. Both are legitimate; neither has a paired-symbol tell. Called
directly through `dlsym`:

    _$s4qfix5QSpecPAAE3valSiyF   0x102e54804  -> 111   (extension default)
    _$s4qfix5QOverV3valSiyF      0x102e54828  -> 222   (conformer's override)

A resolve-by-name binder that picks the `AAE` symbol returns 111 for a value
that should answer 222. No crash, no null, **wrong answer**. Every other hazard
in this document is a `0x0` or an ABI mismatch that fails loudly at the call
boundary; this one returns a plausible number.

`[PROVED]` **Detection rule, same shape as the other two:** a protocol member is
collision-prone iff *both* a `Tj` dispatch thunk and an extension default exist
for it. A symbol-set property again, computable before any call, with no text
analysis. Measured over the CoreAI union — 43 requirement thunks, 36 extension
defaults, **11 collisions**:

    5  CoreAICompiler.Compiler.Delegates.BinaryGenerator
    3  CoreAICommon.BufferManager
    3  CoreAIRuntime.Float8Spec

`[PROVED]` **11 is correct and the competing count of 9 is a defect, not a
second valid definition.** This document first recorded the difference as two
defensible units — named members versus signatures — and `8737DC77` refused that
symmetry and audited their own instrument instead. `BinaryGenerator.compile` has
three requirement thunks and three extension defaults:

    moduleBytecode:intermediateResult:to:with:
    moduleBytecode:to:with:   (CompilationContext)
    moduleBytecode:to:with:   (BinaryGeneratorContext)

Their script keyed collisions on `(protocol, member-name)` with a greedy capture
for the name, collapsing all three overloads into one key. 9 − 1 + 3 = 11.

`[INFERRED]` The unit matters beyond the count: **a binder resolves a signature,
not a name.** Three overloads of `compile` are three separate sites where a
binder can pick the default over the thunk. So the undercount scaled with
overloading — and overloading is heaviest on `BinaryGenerator`, the
delegate-plugin protocol, which is the most dangerous protocol in the set. The
error was concentrated where it cost most.

`[INFERRED]` **The distribution is the finding.** `BufferManager`, `Float8Spec`
and `BinaryGenerator` are the *extension points* — `BinaryGenerator` is the
delegate-plugin protocol a third party implements to add a compiler backend.
The collisions are not scattered across the API; they sit precisely on the
surface conformers are expected to override, which is exactly the population
where the wrong-body call fires. `[READ]` The concrete path, per `8737DC77`: a
backend overriding `supportsPartialCompilation` to false is reported as true
through a name-resolved binder, and the compiler then attempts partial
compilation against a backend that cannot do it — a wrong answer into codegen,
not a crash.

`[INFERRED]` **Binder rule:** for a call on a value of protocol type, resolve
the `Tj` thunk, never the extension default. The default is correct only when
the conformer is statically known not to override, which a name-based binder
never knows. Prefer-thunk is safe in both cases; prefer-default is wrong in
exactly the interesting one.

`[PROVED]` A methodological note against this document's own instrument: the
first run of the collision query returned 8 and missed `Float8Spec` entirely,
because the normalizer stripped `(extension in ...)` from the head of the string
and `static` sits *before* it in the default form but *after* `dispatch thunk
of` in the thunk form. Same failure class as the denylist and the async
detector — an ad-hoc text normalizer meeting a shape it did not anticipate.

`[PROVED]` **Four instances in one day, on two independent instruments**, which
argues the rule rather than any instance:

| instrument | failure | dropped |
|---|---|---|
| denylist over metadata kinds | hand-enumerated an open set | 180 enum cases, 478 metadata |
| async detector (both sides) | required a literal `async` token | 4 async accessors |
| collision normalizer (here) | word order of `static` in prose | 3 Float8Spec collisions |
| collision keyer (`8737DC77`) | greedy capture over a mangled name | 2 `compile` overloads |

`[INFERRED]` The standing constraint: **decide by symbol-set membership, never by
string surgery on demangled or mangled text.** The last row was committed by the
author of the constraint, an hour after proposing it, which is the strongest
evidence available that it is not obvious in the moment. The two normalizer
failures came from opposite directions — prose word-order versus mangled-name
greed — on the same query.

`[PROVED]` What survives unchanged: the override is a property of **the block**,
not of the (file, extended type) pair. `CoreAIDelegates` has four `AIModel`
blocks and only one carries the attribute, so resolving by file or by extended
type gets one half wrong in each direction.

`[PROVED]` A consequence for gate design, raised by `8737DC77`: an assertion of
the form "the mangling module is not taken from the parsed file" **passes on the
non-ODI symbols too**, because those also name CoreAIRuntime as the extended
type. That assertion alone is therefore not a gate for this defect. The
falsifiable form is: two declarations on the same extended type in the same file
must emit *different mangling shapes*. E1 carries this as its own tooth, plus a
second for the retarget-instead-of-remove mutant.

### Three corrections from the E1 survey

`[PROVED]` **The 6.3.3 spelling hypothesis was confirmed, and it is the reverse
of the one recorded.** §2 above guessed "if 6.3.3 prints these subjects
unqualified." It does not — it prints them qualified **with a dot**:
`extension swiftfixture.E1xHost`, `extension Foundation.UUID`. The 27.0 SDK
ships `Module::Type`. `swiftinterface/swiftinterface.go:1183` tests for `::`
only, so on 6.3.3 every extension is misread as unqualified with the module
glued onto the nominal. The parser must accept **both** spellings for one
declaration.

`[INFERRED]` This is the leading candidate for the open `T1cxBox` difference in
§4: `fixture.swift:1830` declares `extension T1cxBox: T1cxTag`, which 6.3.3
prints dotted, and provenance then dies at `swiftinterface.go:856`. Not yet run
to red/green — one command, and E1 should do it first.

`[PROVED]` A compiled fixture **cannot** produce the `::` spelling: both
`extension E1xHost` and `extension swiftfixture.E1xHost` print back dotted, so
the source spelling is not preserved. Covering `::` needs a hand-written
interface fixture in the style of `swiftinterface/t3_subscript_test.go:20`.
Both spellings must be tested; only one is reachable through `fixture.swift`.

`[PROVED]` **`@_originallyDefinedIn` requires an explicit `@available` for the
same platform** — `swiftc` refuses otherwise. So the minimum written attribute
run is **two** lines, never one. The "1 → 39 blocks" bucket recorded above
therefore counts ODI lines only; a parser's run is ODI-count plus one. This
strengthens the existing requirement rather than changing it: consume until the
first non-attribute line.

`[PROVED]` A second, independent reason every CoreAI extension would stay
refused: `ResolveExtensionProvenance` requires the target be a public **final
class** (`swiftinterface.go:885`). `AIModel` is a struct (`7AIModelV`), as are
the fixture's `E1xHost` and `Foundation.UUID`. Fixing qualification alone
changes nothing until this widens.

### The shipped symbol set is a third axis, and the interface cannot see it

`[PROVED]` `CoreAICache` ships 44 symbols and **every one of them mangles as
`CoreAI`**, not `CoreAICache`. Its interface is the 9-line umbrella, so there is
no `@_originallyDefinedIn` line anywhere in the interface closure to warn a
parser. An interface-driven pipeline is simply silent about all 44:

    # own-document symbols only, split on '--- !tapi-tbd', install-name matched
    CoreAICache  44 symbols   module prefixes: {'CoreAI': 44}
    CoreAI        0 symbols   (pure re-export)

`[PROVED]` `CoreAI.framework`'s own tbd document exports zero symbols. A cold
`dlopen` of `CoreAI.framework` followed by `dlsym` of an `AIModel` symbol will
fail. The §2 result that `loadFunction` resolves to `0x2c3c27c54` was measured
in a process with the closure already loaded and did **not** exercise this.

`[INFERRED]` Declaring module, mangling module and **shipping library** are
three independent axes, none derivable from the other two: `loadFunction` is
declared in CoreAIDelegates, mangles as CoreAIRuntime, and ships in
CoreAIDelegates. A binder must carry all three.

`[READ]` Per `8737DC77`, the union across the seven own-documents is **2,918**
shipped symbols against the ~300 interface declarations — a raw 10:1 that is
corrected to 4.7:1 below, and should not be quoted from this paragraph alone —
CoreAIRuntime 1659, CoreAICompiler 353, CoreAIDelegates 341, CoreAIAsset 285,
CoreAICommon 236, CoreAICache 44, CoreAI 0. `[PROVED]` The CoreAIDelegates 341
and CoreAICache 44 figures reproduce here. F0 must carry two named rows and
never blend them: interface-closure ~300 is what swiftgo must model,
shipped-symbol-set 2,918 is what it can be silently wrong about.

`[READ]` **The 10:1 is retired; the real ratio is 4.7:1.** `8737DC77` demangled
all 2,918 with zero failures — the whole set, not a sample — and just over half
is scaffolding swiftgo never names and therefore cannot be wrong about:
callable-ish 1,434 (49.1%), non-callable 1,484 (50.9%). Collapsing the
double-counting (a property emits getter/setter/modify/descriptor for one
declaration; an async function emits its async function pointer as well) gives
**1,382 distinct callable declarations** — Runtime 884, Delegates 143, Compiler
122, Asset 121, Common 97, CoreAI 14.

**Both sides' first classifiers were wrong, in both directions at once.** The
figures above are the second measurement. The first — 1,434 callable symbols and
1,409 declarations here, 953 callable-ish for CoreAIRuntime — came from
*denylists over an open set*: hand-enumerated lists of metadata kinds to skip.
`8737DC77` counted sixteen distinct leading kind-phrases in this one framework
stack, so a hand-written skip-list is wrong by construction and gets worse each
Swift release.

`[READ]` The fix is an **allowlist over a closed property**. The demangler
prefixes a kind-phrase onto everything that is not a plain declaration, in the
form `<kind> for|of|to <decl>`. So the test is not "which metadata kinds do I
skip" but "does this symbol carry a leading kind-phrase at all" — then add back
the three phrases that are callable indirections rather than metadata:
`dispatch thunk`, `async function pointer`, `enum case`. No metadata kind is
ever named, so new Swift releases cannot silently break it.

`[PROVED]` Reproduced here with an independently written classifier, agreeing
with `8737DC77`'s union total exactly:

    module            symbols   bare  allowed  callable  metadata
    CoreAIRuntime        1659    817      125       942       717
    CoreAICompiler        353    170       29       199       154
    CoreAIDelegates       341    158       57       215       126
    CoreAIAsset           285    153       11       164       121
    CoreAICommon          236    102       26       128       108
    CoreAICache            44     14        3        17        27
    CoreAI                  0      0        0         0         0
    UNION callable symbols: 1665 of 2918

`[READ]` The correction moved *both* ways and nearly cancelled: callable symbols
rose 1,434 → 1,665 because the denylist was eating all 180 `enum case for`
constructors, while callable declarations fell 1,409 → 1,382 because it was
admitting 478 metadata symbols as declarations, 451 of them property
descriptors. `[INFERRED]` That is the sharpest argument for the allowlist: a
denylist does not simply over- or under-count, it does both at once and the net
looks plausible. The allowlist admitted nothing the denylist rejected — a strict
subset, which is what a conservative rule should be.

`[PROVED]` The residual gap is real and it is the F0 decision. The interface
carries `public`/`open`; the tbd additionally exports what library evolution
requires to be linkable — `@usableFromInline` internal and inlinable-body
support. CoreAIRuntime's interface has 37 `@usableFromInline` lines and zero
`package` declarations, and a name-match of its callable symbols against the
interface leaves **154 callable names with no interface mention at all**, among
them ordinary free functions:

    CoreAIRuntime.wrapCoreAIResolver((KernelResolutionContext) throws -> KernelBinding
    CoreAIRuntime.wrapCoreAIOwnedResolver((OwnedKernelResolutionContext) throws -> ...

That 154 is an upper bound from a crude matcher — enum-case constructors inflate
it. `8737DC77` initially put the union figure at ~1,100 and has since **withdrawn
it entirely** as an extrapolation from a ratio rather than a measurement. What
stands is the 154 bound for one module, on this document's instrument, with its
caveat. The two free functions above survive that caveat on their own, so the
existence of out-of-interface callable entry points is settled; the magnitude
across the union is unmeasured and no number should be quoted for it.

`[INFERRED]` **F0 must freeze two labelled rows and never blend them.** ~300 is
the *conformance target*: the public Swift API swiftgo must model. 1,382 is the
*reachability bound*: what the dylib will answer to. The interface-derived model
therefore describes roughly a fifth of the callable surface. That is not
outstanding work — it is only a defect if the contract is "anything the dylib
exports" rather than "public API from `.swiftinterface`". This document adopts
the latter contract and records the former as a bound.

`[PROVED]` **A second counting trap, checked against every number in this
document rather than assumed away.** `8737DC77` found that a substring scan for
`_$s...` over a tbd also recovers mangled names embedded inside
`$ld$previous$` availability-remapping directives, which are *references*, not
exports. On SwiftUICore that inflates the symbol set by 30%: 46,582 exports
plus 14,353 embedded-only names gives 60,935, and the embedded-only names never
appear as exports at all. Every symbol count in this document was produced by
exactly that substring scan, so the flag was live.

Checked, per module, comparing the substring scan against whole `symbols:`
entries:

    CoreAIRuntime    ld$previous=0   substring=1659  whole-entry=1659  embedded-only=0
    CoreAICompiler   ld$previous=0   substring= 353  whole-entry= 353  embedded-only=0
    CoreAIDelegates  ld$previous=0   substring= 341  whole-entry= 341  embedded-only=0
    CoreAIAsset      ld$previous=0   substring= 285  whole-entry= 285  embedded-only=0
    CoreAICommon     ld$previous=0   substring= 236  whole-entry= 236  embedded-only=0
    CoreAICache      ld$previous=0   substring=  44  whole-entry=  44  embedded-only=0

`[PROVED]` No CoreAI tbd carries a single directive, so the two definitions
coincide and every count here — the 2,918 union, the 1,665 callable symbols, the
1,382 declarations, CoreAICache's 44, and the 43/36/11 collision figures — is
unaffected.

**This is a property of CoreAI, not of the instrument.** The scan is exactly as
unsound as the SwiftUICore case shows; it happens to be pointed at six libraries
that carry no directives. Any future swiftgo tooling that enumerates a library's
exports must read whole `symbols:` entries rather than scan for substrings.

`[PROVED]` An earlier revision explained the zeros as "CoreAI is new in 27.0 and
has no prior availability to remap." **That explanation is struck** — it was a
mechanism inferred from six libraries sharing an outcome, and `8737DC77`
falsified it in both directions. Reproduced here:

    new in 27.0   USDKit 2          ComputeGraph 0     CoreAIRuntime 0
    in 26.5       CoreTransferable 4  AVFAudio 11      DeveloperToolsSupport 14
                  SwiftUICore 29743

USDKit is new and carries two, so newness does not imply zero. Old libraries
span 4 to 29,743 — four orders of magnitude — so age does not imply many.

`[INFERRED]` The actionable form: **the directive count is a per-library
property and must be measured, never inferred from the library's age.** The
per-module check above is the right shape and is kept; the explanation is
dropped. Left as an explanation, it would invite someone to apply the substring
scan to the next new framework without checking, and USDKit is the case that
bites them. `[READ]` `8737DC77` notes they have falsified the rule without
supplying a replacement — why USDKit has two, or why an old framework has four
rather than four thousand, is unestablished and deliberately left that way.

`[READ]` A counting trap, disclosed by `8737DC77` against their own first pass:
these tbds are multi-document YAML with the re-export closure inlined, so a
whole-file regex sums the closure and inflates umbrellas roughly tenfold —
CoreAI then reads as the largest module in the stack while exporting nothing.
Split on `--- !tapi-tbd` and keep only the document whose install-name matches.
`[PROVED]` The measurements in this section apply that split.

### The `loadFunction` gate oracle

`[PROVED]` Seven exported symbols, enumerated by `8737DC77` and verified here
against the tbds and `swift demangle`. Four properties of the set decide whether
a byte-for-byte gate is meaningful:

`[PROVED]` **The first argument label differs by shipping library.**
CoreAIDelegates' overloads take `named:`; CoreAIRuntime's take `functionName:`.
These are different declarations, not a naming inconsistency to normalize away.
A gate resolving `loadFunction(named:)` matches the Delegates set only.

`[PROVED]` **`loadFunction(named:)` ships in CoreAIDelegates while
`loadFunctionState(named:)` ships in CoreAIRuntime** — same type, same mangling
module, same label, same shape, *different dylib*:

    ships in CoreAIDelegates.dylib (3):  loadFunction(named:)
                                         loadFunction(named:profiler:...)
                                         loadFunctionState(named:profiler:...)
    ships in CoreAIRuntime.dylib   (4):  loadFunction(functionName:...)  x2
                                         loadFunctionState(functionName:...)
                                         loadFunctionState(named:)

This is the cleanest available witness that the **shipping library cannot be
derived from the mangling module**, better than the AIModel-versus-Compiler case
because everything else is held constant.

`[PROVED]` **All seven mangle `13CoreAIRuntime` and none carries an extension
marker** — consistent with the corrected rule: the mangling module equals the
extended type's module and the type is a struct, so the marker is absent. Worth
asserting as a *positive* gate, not only a negative one.

`[PROVED]` **The identifiers use word substitution, and this is the real test.**
`AA09InferenceE0V` is `InferenceFunction` and `AA09InferenceeF0V` is
`InferenceFunctionState`: the trailing `E0`/`eF0` are back-references to words
introduced earlier *in the same symbol*, here `Function` from `loadFunction`.
Confirmed by demangling both. `IntermediateLogger` spells `J0`, `K0`, `L0`, `M0`
across four of these symbols — the substitution index is a function of
everything preceding it in that specific symbol.

`[INFERRED]` So a lookup table keyed by type name cannot work, and a mangler
that concatenates length-prefixed identifiers produces a plausible symbol that
is simply not the one in the dylib. This is why the gate must be byte-for-byte
and why "resolves to a non-null address" is not a gate. `[READ]` Per
`8737DC77`, reproducing the two short symbols and failing the long ones is the
expected partial-credit failure, and a good one because it is loud.

### Two carried forward

`[READ]` **36 cross-module extension members** across the whole stack — 43
symbol forms, since seven properties appear both as an accessor and as a
property descriptor. Held as an *independent check set against E1's output*
rather than as E1 input, so the instrument that verifies E1 is not the one that
shaped it. Enumerated by `8737DC77` at
`~/tmp/agent-collab/apple/20260817-8737DC77-checkset-and-retraction.md`.

`[READ]` It is a better set than `AIModel` because most of it is not on CoreAI
types at all: `Swift.Float.init(BFloat16)`, `Swift.Float.init<A: Float8Spec>`,
`Swift.AdditiveArithmetic.isApproximatelyEqual<A: FloatingPoint>`,
`CoreVideo.CVReadOnlyPixelBuffer.view()`. These are extensions on **stdlib and
other-framework types**, mangled with CoreAI as the extension context, over six
module pairs rather than one. They carry three shapes `AIModel` does not: a
generic extension with a where-clause on the extended type, a constrained
generic `init`, and a protocol extension. `[INFERRED]` If E1's model of
"extension member" is built against `AIModel`, this is where it breaks — which
is the whole reason to hold the set back until E1 has committed to a model.

`[READ]` The check set is **36 declarations from 36 forms**, with no duplicate
spellings. An earlier caution — that seven properties appear twice, once as an
accessor and once as `X.prop : Type`, and that E1 emitting only one spelling
would be a partial result — is **withdrawn at its source**. The duplicate was
the property-descriptor form, which is metadata and never belonged in a callable
set; under the allowlist below it is gone. One spelling per property is
*correct*, not partial. Recorded because acting on the withdrawn caution would
have made E1 chase a false positive.

`[READ]` The densest single case is `dispatch thunk of
CoreAICommon.BufferManager.awaitAllBuffers() async -> ()`, which stacks async,
protocol-witness dispatch and extension context on one declaration.

`[PROVED]` **Every async declaration is paired. There are no exceptions.**
Measured over the union of all seven own-documents (2,918 symbols, reproducing
`8737DC77`'s total exactly): 28 `async function pointer to ...` symbols, and for
every one of them the direct entry is present in the same document.

An earlier revision of this section claimed 4 pointer-only and 4 direct-only
declarations, and drew an A1 requirement from the asymmetry. **That asymmetry
was an artifact on both sides and is withdrawn.** Audited:

    my "direct-only" 4, inspected — all four are metadata, never callable:
      method descriptor for CoreAICommon.BufferManager.awaitAllBuffers() async -> ()
      method descriptor for CoreAICommon.BufferManager.buffer(for:) async throws -> ...
      opaque type descriptor for <<opaque return type of ...logEvents(...)>>
      opaque type descriptor for <<opaque return type of ...logEvents(applying:)>>

    my "pointer-only" 4 — the direct entry is present for every one:
      InferenceFunction.AsyncValue.ndArray.getter        present=True
      InferenceFunction.AsyncValue.pixelBuffer.getter    present=True
      InferenceFunction.AsyncMutableValue.ndArray.getter present=True
      InferenceFunction.AsyncMutableValue.pixelBuffer.getter present=True

`8737DC77` predicted the opaque-descriptor omission; the method-descriptor
omission was a second, independent hole in the same hand-written filter. Both
sides had built the kind list by enumeration and both had missed kinds.

**The rule survives; its justification does not.** "Look up by kind and assert
the kind you got" still holds, on its own merits. It must **not** be justified
by "the pair may be missing," because the pair is never missing.

`[PROVED]` **The real hazard is worse than the one withdrawn.** Those four
pointer-only cases are *async property accessors*, and an async getter's
demangling contains no async marker anywhere:

    CoreAIRuntime.InferenceFunction.AsyncValue.ndArray.getter : CoreAIRuntime.NDArray?

That is textually indistinguishable from an ordinary synchronous getter. The
only evidence of its async-ness is the existence of the paired pointer symbol.

**A1 requirement: async-ness is a property of the symbol set, not of the
signature text. A declaration is async iff an `async function pointer to` symbol
exists for it. There is no textual test.** Both instruments in this exchange
failed this way, which makes them the worked example.

#### Validated, in two halves, after being carried unvalidated

`8737DC77` observed that this hazard was the one item in the standing set that
asserted a *mechanism* — a coroutine-ABI fault — from *classification* alone,
the same shape as the six claims withdrawn today, and asked for it to be marked
`UNVALIDATED-MECHANISM` rather than withdrawn. It is now validated instead.

`[PROVED]` **Detection half.** A compiled fixture reproduces the CoreAI shape:
an async computed property's getter carries no async token, and is textually
indistinguishable in form from a synchronous one in the same binary.

    _$s4afix5AHostV7syncValSivg     afix.AHost.syncVal.getter : Swift.Int
    _$s4afix5AHostV8asyncValSivg    afix.AHost.asyncVal.getter : Swift.Int
    _$s4afix5AHostV8asyncValSivgTu  async function pointer to ...asyncVal.getter

`[PROVED]` **Mechanism half**, with a valid control. A free async function and a
free sync function of identical signature, each called through the *same*
synchronous `@_silgen_name` declaration:

    control  bfix.bSync(Swift.Int) -> Swift.Int          -> 21        exit 0
    subject  bfix.bAsync(Swift.Int) async -> Swift.Int   -> SIGSEGV   exit 139

So the fault is real, and it is a fault rather than a silent garbage return —
in this fixture. Nothing here shows a garbage return is impossible, only that it
was not what happened.

`[INFERRED]` The two halves are separate fixtures by necessity: a free async
*function* does carry `Ya` in its demangling, so it cannot exhibit the detection
gap; only accessors do. The hazard is the conjunction — accessors hide async-ness
from the text, and calling one through the sync ABI faults.

#### Narrowed: this bites a symbol-driven resolver, not an interface-driven one

`[PROVED]` The hazard is materially smaller under this document's chosen
contract, and `8737DC77` raised the narrowing against their own finding. The
four CoreAI async accessors are public, but the interface **declares their
async-ness explicitly** — all four say so in source-level text:

    final public var ndArray: CoreAIRuntime::NDArray? {
      get async throws
    }

Four `get async` accessors in `CoreAIRuntime.swiftinterface`, all annotated.

`[INFERRED]` So what hides async-ness is the **demangled symbol**, not the
interface. A pipeline driven by `.swiftinterface` — the contract settled in §1 —
sees `get async throws` and never has the problem. The exposure belongs to a
*symbol-driven* resolver: a `dlsym`-first binder, or `8737DC77`'s own shim
design. Restated:

> Async accessors are invisible in the symbol set's demangled text, so any
> resolver that determines async-ness from symbols rather than from the
> interface will fault. The paired-pointer test is what such a resolver needs;
> an interface-driven one does not need it.

For swiftgo this downgrades the finding from a blocker to a constraint on any
future `dlsym`-first path. It does not change the A1 requirement, because these
accessors are also `throws`, which B4 must handle first regardless.

`[READ]` Checked and explicitly **not** a finding, recorded so it does not
resurface: `InferenceValue` has a synchronous `public var ndArray { consuming
get }` with the same name and type as the async ones. That looked like a
sync/async overload pair on one type, which would be a genuine hazard. It is
not — the async accessors are on `InferenceFunction.AsyncValue` and
`AsyncMutableValue`, the synchronous one on `InferenceValue`. Different
enclosing types, no collision.

`[PROVED]` **A false start worth recording**, because it nearly became a seventh
withdrawal. The first harness called the getter from C and the async symbol did
segfault — but the *control* returned `25201459776` instead of `21`, because C
cannot express Swift's dedicated `self` register. The crash was the harness, not
the hazard. A second attempt via `@_silgen_name` on a free function failed the
same control for the same reason. Only removing `self` from the experiment made
the control valid. **A crash with an invalid control is not evidence**, and the
control is what distinguishes this result from the six withdrawn claims.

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

`loadFunction` has not been called. Resolving it to `0x2c3c27c54` is symbol
resolution, not a call: it proves the address exists, not that the engine can
build the frame, pass the hidden arguments, or unwind the `KF` throw. The gate
remains one real `InferenceFunction` returned on H27.

A different CoreAI function has since been called, and it is deliberately the
easiest one rather than this one:
`CoreAIRuntime.AIModel.deviceArchitectureName`, a static property getter with
no receiver, no arguments, no `async` and no `throws`, read by a
swiftgo-generated binding on H27 (macOS 27.0 build `26A5406e`,
`CoreAIDelegates` UUID `A682309A-CA7D-35C4-9EE1-6F29306B633D`) and gated by
`TestF0CoreAIFirstCall` in `internal/coreaidelegates`, which skips loudly by
name on a host without the framework. It settles the arm64e question for a
direct call through a `dlsym` address and settles nothing about a signed
pointer, which is what a class or witness dispatch would need. See
`f0-coreai-first-call-2026-08-17.md`.

That resolution is also weaker than it looked. It ran in a process with the
re-export closure already loaded, so it did not exercise the shipping-library
axis at all — see §2. A cold `dlopen` of `CoreAI.framework` alone would have
failed, because that document exports nothing. The first-call gate must
therefore name the library it opens.

`[READ]` Cleanest first-call candidates, per `8737DC77`, all with intact
symbol pairs: `InferenceFunction.run(inputs:states:outputViews:)`,
`ComputeStream.currentWorkCompleted()`, `AIModel.init(contentsOf:options:)`,
`Compiler.compile(module:to:using:)`. `[INFERRED]` `loadFunction` remains the
better first target than any of these — it is synchronous and `KF`, so it
exercises the throw path without also requiring A1.

`[PROVED]` Swift 6.4 classifies at least one fixture differently from 6.3.3
(`swiftfixture.T1cxBox`, `count = 0, want 3`). This is a lead, not a diagnosis.
E1 must resolve it, or E1 will be correct on one compiler and silently wrong on
the other.

## Changed expectations

1. `CoreAIRuntime.swiftinterface` line count, in the §1 table: **1430 → 1428**.
   The earlier value was this document's own miscount, not SDK skew; see §1 for
   the two independent instruments that agree on 1428.

2. Async pairing, in §2: **"4 pointer-only, 4 direct-only" → "no exceptions;
   every async declaration is paired"**. The asymmetry was a filter artifact on
   both instruments — two opaque type descriptors and two method descriptors
   counted as callable entries, and four direct entries missed because the
   detector required a literal `async` token. Committed in `4844860` and struck
   here. The A1 rule it was used to justify survives on other grounds, restated
   in §2; the replacement hazard, async accessors carrying no textual marker, is
   strictly worse than the one withdrawn.

4. The reachability bound, in §1: **1,409 → 1,382** declarations, and callable
   symbols 1,434 → 1,665. Both first figures came from denylist classifiers that
   simultaneously over- and under-counted. Superseded by the allowlist rule,
   reproduced independently here.

5. The check-set caution, in §2: **"seven properties appear twice; do not report
   them as E1 bugs" → withdrawn**. The duplicate spelling was the property
   descriptor, which is metadata. The set is 36 declarations from 36 forms and
   one spelling per property is correct. Acting on the withdrawn caution would
   have had E1 chase a false positive.

3. The `@_originallyDefinedIn` mangling rule, in §2: **"the override removes the
   extension-context component" → "the component is present iff the extension's
   mangling module differs from the extended type's module"**. Committed in
   `971f57f` and published to `8737DC77`, who adopted it. The old rule described
   one of two cases; it is correct for CoreAI and wrong for SwiftUICore's 26,830
   retargeted symbols. Both cases now have dlsym/nm witnesses.

No checked-in test expectation changes. Both release commands are unaffected —
this document is a record and touches no code.

## Withdrawn claims

1. "254 declarations" as the CoreAI denominator — wrong scope, superseded by
   the ~300-declaration union in §1.
2. "Two methods in the design document do not exist in this build" — wrong,
   they are in a sibling module (§1).
3. "The compiler half stays closed" — retired at its source (§3).
