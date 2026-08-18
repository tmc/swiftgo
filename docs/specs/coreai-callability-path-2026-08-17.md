# The shortest path to a CoreAI call

2026-08-17. Evidence tags: `[PROVED]` = a command in this document produces it
on the named host; `[READ]`; `[INFERRED]`.

Hosts. **DEV** = macOS 26.6.1, arm64, Swift 6.3.3 and 6.4, **no CoreAI**.
**H27** = `tmc2@10.0.76.103`, macOS 27.0, arm64, Swift 6.4, CoreAI present.
Every CoreAI claim below is H27.

## The result

`[PROVED]` **A CoreAI entry point exists that needs no receiver instance, no
model asset, no async and no throws, and it resolves.** H27:

    $s13CoreAIRuntime7AIModelV0A11AIDelegatesE22deviceArchitectureNameSSvgZ
      -> 0x2c3c12520   RESOLVES
    $s13CoreAIRuntime7AIModelVMa
      -> 0x2c3c4dbd8   RESOLVES

From `dlopen("/System/Library/SubFrameworks/CoreAIDelegates.framework/CoreAIDelegates",
RTLD_NOW|RTLD_GLOBAL)` then `dlsym(RTLD_DEFAULT, …)`. The framework binary is
**not on disk** — `ls` of `Versions/A` shows only `_CodeSignature` and
`Resources` — so it lives in the dyld shared cache and `nm` against the path
returns nothing. The symbol inventory comes from the SDK `.tbd`; resolution
comes from `dlsym`. Those are two different instruments and this document does
not mix them.

`[READ]` The declaration, from
`CoreAIDelegates.framework/…/arm64e-apple-macos.swiftinterface:107-109` on H27:

    @available(macOS 27.0, iOS 27.0, watchOS 27.0, tvOS 27.0, visionOS 27.0, *)
    extension CoreAIRuntime::AIModel {
      public static var deviceArchitectureName: Swift::String {

## Why this one and not `loadFunction`

`loadFunction(named:)` is the obvious target and it is the wrong first target.

`[READ]` Every route to an `AIModel` receiver, from the CoreAIDelegates
interface:

| route | line | blocker |
|---|---|---|
| `init?(resolvingBookmark: Data) throws` | 19 | needs a bookmark of a real model |
| `init(contentsOf: URL, options:) async throws` | 23 | **async** |
| `static specialize(contentsOf:…) async throws` | 25 | **async** |
| `AIModelCache.model(for: URL, options:) throws -> AIModel?` | 35 | needs a model file |

`[INFERRED]` So `loadFunction` is receiver-tier 4: it needs a model asset on
disk. That is a supply problem, not an ABI problem, and putting it first would
turn an ABI slice into an asset hunt. `deviceArchitectureName` is tier 1 — no
receiver value at all, only the metatype.

## What the target actually exercises

`[PROVED]` The mangled name is not incidental; it is four landed slices in one
symbol, which is why it is worth more as a first call than a simpler one would
be.

    $s 13CoreAIRuntime 7AIModelV 0A11AIDelegatesE 22deviceArchitectureName SS vgZ
       └ module        └ struct   └ extension ctx  └ name                  │  └ static getter
                                                                           └ Swift.String

* `0A11AIDelegates` is **word substitution**: `0A` back-references `Core` from
  `CoreAIRuntime`, then `11AIDelegates` completes `CoreAIDelegates`. This is the
  position-dependent rule recorded in `e1b-word-substitution-2026-08-17.md`. A
  mangler that spelled the module out in full would produce a symbol that does
  not exist.
* The `E` extension-context component is present because the extension's
  mangling module (`CoreAIDelegates`) differs from the extended type's
  (`CoreAIRuntime`) — the corrected rule in
  `coreai-feasibility-2026-08-17.md`, with its four `nm` witnesses.
* The interface is printed by Swift 6.4 and spells module separators `::`
  (`Swift::String`, `CoreAIRuntime::AIModel`). Parsing it needs the version-gated
  grammar from `v64-version-gated-grammar-2026-08-17.md`.
* `SS` is `Swift.String`, whose ownership is measured in
  `b3b-string-ownership-2026-08-15.md`.

`[INFERRED]` Four capabilities the project already has, composed on one
declaration it did not choose. That is a better first call than a synthetic one.

## The one thing missing

`[READ]` `swiftgen` refuses static members. `swiftinterface.go:1941-1942` sets
`VerdictMetatypeSelf` with *"static method; self is type metadata, which is not
obtained"*, and D1 made that reason reach the ledger instead of being
overwritten — it now holds 12 declarations.

`[READ]` D1 **measured** the static-metatype call and gated it, in
`swiftdispatch`: `CallStatic` places the metatype and refuses a zero self
register by name, and `TestD1StaticMetatypeCallSelectsTheOverride` proves the
metatype selects the body. But **nothing generated calls it**, which
`d1-dispatch-closure-2026-08-17.md` records as D1's largest gap.

`[INFERRED]` So the gap between here and a first CoreAI call is **one generator
capability: emit a static property getter call**, using the route
`swiftdispatch` already implements. Not async. Not actors. Not selectors or
blocks. Not non-final dispatch. Not the witness table.

## The plan

| step | what | where | status |
|---|---|---|---|
| 1 | Generate a static property getter call, metatype from `Ma` | swiftgen + swiftdispatch | the whole slice |
| 2 | Parse the CoreAIDelegates interface end to end | swiftinterface | V64/E1 landed; unverified on this file |
| 3 | Call `deviceArchitectureName` from Go on H27 | gate, H27-only | blocked on 1 |
| 4 | Oracle: the same value from a Swift program on H27 | gate | independent of 1 |
| 5 | Teeth: zero metatype, wrong extension-context spelling, dropped String release | swiftgen | blocked on 3 |

`[INFERRED]` Step 2 is the step most likely to surprise. The interface uses
`-enable-experimental-feature Span`, `LifetimeDependence`, `Lifetimes`,
`AddressableParameters`, `SuppressedAssociatedTypesWithDefaults`, and
`-enable-upcoming-feature ExistentialAny` / `InternalImportsByDefault` /
`MemberImportVisibility`. Whether swiftgo's parser survives those on
declarations it does not bind is **unmeasured**, and a parser that refuses the
whole file refuses the target with it.

## The alternatives are harder, not easier

`[READ]` A static getter on an extension of *another module's* type looks like
the hard case, because of the `E` component. It is not. The candidates with
simpler mangling are refused for worse reasons — their **types**, not their
dispatch:

| candidate | mangling | why it is worse |
|---|---|---|
| `AIModelAsset.isValid(at: URL)` | no `E` component | needs a constructed `Foundation.URL` |
| `ComputeUnitKind.availableKinds` | same-module extension | returns `Swift.Set` |
| `NDArray.ScalarType.allCases` | same-module extension | returns an Array of a foreign enum |

`[PROVED]` `Swift.Set` results are refused today, by name, and the reason is not
a shortfall to be fixed casually — DEV,
`jq '.reason_histogram' swiftgen/testdata/swiftfixture.ledger.json`:

    2  result type Swift.Set<Swift.Int> is a hashed collection; reading one back
       means decoding native storage whose bucket order comes from the
       per-process hash seed

`[INFERRED]` So the extension-context component is the *cheap* part of the
target — swiftgo already mangles it — while the alternatives trade it for a
type-lowering problem the project has deliberately refused.

`[PROVED]` The String return is covered even though CoreAI is a module swiftgo
did not compile: `swiftstring/stdlib_darwin_arm64.go:50` resolves ARC through
`/usr/lib/swift/libswiftCore.dylib` by `dlsym`, so the release path does not
depend on who compiled the producer.

## Open, and not to be guessed

* `[INFERRED]` **arm64e.** The only macOS interface slice shipped is
  `arm64e-apple-macos`; there is no `arm64` slice. swiftgo is arm64 and
  `d1-dispatch-closure-2026-08-17.md` discloses that nothing has been built or
  run on arm64e and that pointer authentication is untouched. Whether an arm64
  Go process calling into shared-cache CoreAI code hits signed pointers on this
  path is **UNRESOLVED**. It is the single largest risk to this plan and it is
  cheap to settle: step 3 either returns the string or it does not.
* `[PROVED]` The `arm64e` and `x86_64` interface files are the **same size and
  different content** (md5 `cc27aa68…` vs `6fef506f…` for CoreAIRuntime). I
  assumed identity from the byte count and was wrong; the difference is
  unexamined. It does not affect the plan, which reads the arm64e slice.
* `[READ]` Toolchain skew, third value observed: the interface header says
  `swiftlang-6.4.0.23.102`, while H27's `swiftc` reports `6.4.0.30.4`. Recorded,
  not chased.
* `[INFERRED]` `deviceArchitectureName` returns a device-dependent string, so
  the gate must compare against Swift's answer on the same host in the same run,
  never against a literal.

## What this does not do

`[INFERRED]` A first call to a static getter does not make CoreAI usable. It
does not load a model, run inference, or reach `loadFunction`. Reaching those
needs an async slice (A1) or a model asset, and this document deliberately does
not claim otherwise.

## How this document was produced, including where the instrument failed

`[READ]` A NotebookLM notebook was built holding swiftgo's `docs/specs`, its
core packages, the Swift upstream ABI documents, and CoreAI's own
`.swiftinterface` files pulled from H27. It was asked to attack the plan rather
than confirm it.

It earned two of the entries above: that no public free functions exist in
CoreAI at all, and that the simpler-mangling candidates are worse because of
their result types. **Both were then verified locally** — the `Swift.Set`
refusal out of the shipped ledger, the `dlsym` route out of
`swiftstring/stdlib_darwin_arm64.go` — and only the verified form is recorded.

`[READ]` Asked for *the most likely failure not already on the risk list*, it
named the static-member refusal at `swiftinterface.go:1941-1942` — which is the
central gap this document already states, and it cited **this document** as its
source at p=0.76. That is a circular answer wearing the shape of a finding: the
notebook had been given the plan, and returned the plan.

`[INFERRED]` Recorded because it is a property of the instrument and not of this
slice: a notebook holding your own reasoning will hand it back to you with a
citation attached, and a citation to yourself reads exactly like corroboration.
The standing rule holds — **a notebook suggests, it does not find; a finding
needs an independent local witness.** Every `[PROVED]` in this document is a
command run on DEV or H27, not a notebook answer.

**Superseded on the same day.** `CoreAIRuntime.AIModel.deviceArchitectureName`
has since been called from Go, by a binding swiftgo generated from the shipped
`CoreAIDelegates.swiftinterface`, on H27 (macOS 27.0 build `26A5406e`,
`CoreAIDelegates` UUID `A682309A-CA7D-35C4-9EE1-6F29306B633D`), and it agreed
with a Swift program run on the same host in the same test. It is gated by
`TestF0CoreAIFirstCall` in `internal/coreaidelegates`, which skips loudly by
name on a host without the framework, and by
`TestF0CoreAIMutationTeeth` in `swiftgen`, which runs the gate on that host
against a mutated copy of the tree. Step 5's zero-metatype and dropped-release
cases turned out to be measurements rather than teeth, for reasons this
document did not anticipate. See `f0-coreai-first-call-2026-08-17.md`.

At the time this was written no other CoreAI function had been called: the
count was one accepted declaration against thirty-four refused. **Superseded
again on the same day.** `CoreAIDelegates.AIModelCache.default` — the getter of
a `static let` of a final class — has since been called from Go by a generated
binding on the same host, its result's dynamic type agreed with Swift's
reflection, and its +1 class reference is gated by a retain-count balance that
moves in both directions. The count is now **two accepted declarations against
forty-one refused**, over forty-three rather than thirty-five, because F1's
parser reads `let` declarations that were previously invisible. Nothing past
`AIModelCache.default` is reachable: 301 compiled-model directories on that host
were driven through `model(for:options:)` in Swift and none loaded, so
`loadFunction(named:)` has still not been reached by any route. See
`f1-coreai-receiver-chain-2026-08-17.md`.

**Unchanged by F2, and the reason is worth stating.** F2 landed the async
indirect result, the async member of a final class and the static async member
of a struct, and lifted `swiftmangle`'s missing static `Z`; it did **not**
regenerate this package and did not run on a host with CoreAI, so the count is
still **two accepted against forty-one refused over forty-three**. What F2
changed is *why* the two async routes are refused. Classified on DEV against the
interface file, `AIModel.init(contentsOf:options:)` and `AIModel.specialize(...)`
are no longer refused for the async ABI: the blockers are now that the extension
extends another module's type, that the result and four arguments are foreign or
resilient aggregates, that three arguments are defaulted with no fetchable
generator, arm64e, and a machine. See `f2-coreai-async-route-2026-08-17.md` §7.
