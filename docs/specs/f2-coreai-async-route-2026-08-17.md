# F2 — the async route to a CoreAI model: what it needed, what landed, and what it still needs

2026-08-17/18, DEV only.

A1 landed an async call whose every value is one integer word. F1 established
that the synchronous CoreAI route reads an **already-specialized** asset — 301
candidate directories driven on H27, none loadable, 93 failing "Missing hash
file" — and that the two routes which BUILD one are both `async throws`:

    AIModel.init(contentsOf:options:) async throws
    AIModel.specialize(contentsOf:options:cache:cachePolicy:) async throws -> AIModel

A1 refused, by name, exactly what those two need: the async indirect result, an
async member of a type, and `self` across a suspension. **This slice is those
refusals.** Three are lifted, each for the shape it measured; the rest stay
refused with a reason that says what was not measured. And the two routes are
run through swiftgo's own parser, classifier and generator, and their remaining
blockers are named one by one.

## Host and scope

`[PROVED]` Everything below is DEV: macOS 26.6.1 (`sw_vers -productVersion`),
arm64 — plain arm64, not arm64e (`uname -m`) — `swiftc` 6.3.3
(swiftlang-6.3.3.1.3 clang-2100.1.1.101), go1.26.3 darwin/arm64, SDK 26.5.

`[PROVED]` **H27 answered exactly one probe and nothing ran on it.**
`timeout ... ssh -o BatchMode=yes -o ConnectTimeout=… tmc2@10.0.76.103 'sw_vers
-productVersion'` returned `ssh: connect to host 10.0.76.103 port 22: Operation
timed out`, rc=255, at 23:32 PDT 2026-08-17 and at 01:36 PDT 2026-08-18. At
**01:53:22 PDT 2026-08-18 it answered**: rc=0, `27.0`. Every attempt after that
timed out again — three immediate retries, then a bounded retry loop of 45
attempts at 20s intervals ending 02:17:39 PDT, all rc=255.

So the CoreAI package tests were **cross-compiled and staged but never ran**:
`CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go test -c -o ~/tmp/f2-coreai.test
./internal/coreaidelegates/` produced a 5.2MB binary, and the `scp` of it into
`~/tmp/swiftgo-f2` on that host failed with the same timeout. **No CoreAI gate
ran, none passed, and none is claimed.** No symbol of either route was resolved,
neither route was called, and `coreaiRouteReached` is false. The
`rm -rf ~/tmp/f1 ~/tmp/swiftgo-f0-teeth` cleanup F1 records as owed on that host
is still owed, and this slice adds `~/tmp/swiftgo-f2` to that list only if the
`mkdir` landed during the one reachable moment — which cannot be checked from
here.

## 1. The async indirect result is in x0, leading

`[READ]` `xcrun objdump -d --disassemble-symbols='_$s12swiftfixture8f2xPointyAA03F2xC0VSi_SitYaF'`
over the fixture built with `-enable-library-evolution`. The entry funclet of a
declaration with **two** Int parameters stores **three** incoming registers:

    str x2, [x22, #0x38]
    str x1, [x22, #0x30]
    str x0, [x22, #0x28]

x0 is the extra one. It is the result buffer, and every declared argument has
shifted up one register. Not the x8 of the synchronous path.

`[PROVED]` `go test -count=1 -run TestF2Async ./swiftcall/`, on
`TestF2AsyncIndirectResultWritten`: a poisoned (0xAA) buffer passed as the
leading register comes back holding exactly what the callee computed, for
(7,11), (100,200) across a real suspension, and (-3,0); a **decoy** buffer, also
poisoned, passed in the register after the last declared argument, is untouched
every time, so the write went through x0 and not through some other register the
harness set; and 64 guard bytes past the value witness `Size` survive, so the
callee wrote nothing past what it declared. The value is read back by **Swift**,
through `F2xPoint.code`'s own getter over the buffer — Go decodes nothing,
because a resilient struct's field offsets are not part of its ABI.

`[PROVED]` The buffer is sized from the type's own value witness table, reached
through its metadata accessor: `$s12swiftfixture8F2xPointVMa` with
MetadataRequest 0, then `*(metadata-8)` and `Size` at `+0x40` = 16. Nothing
hardcodes it.

## 2. On the thrown path the callee writes nothing into the result area

`[PROVED]` `TestF2AsyncIndirectResultThrownPathWritesNothing`. The **success**
direction runs first on the same callee, so the buffer is known to be written at
all before anything is concluded from it not being written:
`f2xPointThrows(6,8)` fills it and Swift reads back code 12016.
`f2xPointThrows(-1,8)` returns a non-zero error box in x20 and **every byte of
the buffer is still 0xAA**.

That is why the generated binding reads x20 **first** and discards the buffer
without running the type's destroy witness over it. The compiler's own resume
funclet does the same: on the thrown path it deallocates the buffer without
reading it.

## 3. A receiver travels in x20 at entry — and that is the register the error
comes back in

`[READ]` `xcrun objdump -d --disassemble-symbols='_$s12swiftfixture6F2xBoxC4stepyS2iYaF'`:

    mov x8, x20
    str x8, [x22, #0x48]

The receiver arrives in x20 and is spilled into the callee's own async context
before the first suspension.

`[PROVED by run]` `TestF2AsyncSelfInX20` drives that member to completion from
Go with the receiver in x20 and compares against **Swift's own awaited answer**:
the fixture's `f2xBoxStepBySwift` creates a receiver, awaits the member itself
and returns what it got. Both sides answer 53 for `F2xBox(v: 5).step(3)`, and
the test also requires that 53 be `5*10+3`, so the two agreeing on something
wrong is a failure rather than a pass.

`[PROVED by controlled variation]` The x20 write is load-bearing. Removing the
single instruction `MOVD 112(R22), R20` from
`swiftcall/async_darwin_arm64.s` and re-running
`go test -count=1 -run TestF2AsyncSelfInX20 ./swiftcall/` gives
`signal: segmentation fault`; restoring it gives `ok`. (Done on a saved copy at
`~/tmp/f2-asm-backup.s` and restored by `cp`, with `diff` confirming the
restore — never by `git checkout --`.)

x20 is also the error register on resume. They are different phases of one call:
the binding writes x20 before the branch and reads x20 after the resume, and
never treats one as the other. It is written on **every** call, zero where the
plan declares no receiver, because x20 is callee-saved and a funclet that left
the previous call's value there would hand the next callee a stale receiver.

## 4. Nobody on the path retains the receiver, so the binding does

`[PROVED]` The generated method takes a `swift_retain` before the task is
created and releases it after the completion is delivered — not at the enqueue.
The gate is `TestF2AsyncReceiverKeepaliveBalances`, in both directions: sixteen
async calls on an open value deinitialize nothing, and closing it afterwards
deinitializes exactly once. Zero would be a reference the binding took and never
gave back.

`[PROVED]` `TestF2AsyncReceiverSurvivesCloseDuringCall` is the case that can
**show the mistake**. It is a handshake, not a duration: the gated member
announces that it has entered and waits to be let go; the test waits for the
announcement, closes the Go value — dropping the only reference outside the
binding — and reads the deinitializer count while the callee is still suspended.
With the +1 held, nothing has died; without it, the count has moved. Nothing in
the test asserts a duration; the bounded poll exists so that a fixture which
never entered fails as a fixture instead of hanging.

The assertion is on the **count**, deliberately. A Swift probe of the same
mistake in the prior art presented two different ways on one binary — one
segfault in three runs and two wrong answers, and the wrong answer was a zero
read out of a reused allocator slot rather than the poison the deinitializer
wrote. A gate keyed on the crash, or on the poison, would be flaky in both
directions.

## 5. A static member of a struct needs no self register, and mangles with a
trailing Z

`[PROVED]` `TestF2StaticMethodAgainstTheCompiler` (`swiftmangle`) builds a
two-module fixture — `F2Model` in one module, an extension declaring
`static func spec(contentsOf:options:cache:) async throws -> F2Model` in another
— and reads `nm -gU`. The compiler's symbol ends **`YaKFZ`**, with the Z after
the F, and its async function pointer is that symbol with `Tu` appended after
the Z.

`[PROVED]` The negative half is the reason this is a defect fix and not a
feature: before this slice `swiftmangle.MangleFunc` had no `Static` field for a
function at all, so the same declaration mangled to the **instance** method's
spelling — well-formed, no error, and not exported by the compiler. That is the
same silent-wrong-symbol hazard the missing `Ya` produced before A1. The
accessor path's existing `Static` could not be reused: a static property's Z
closes the accessor (`vgZ`) and a static method's closes the function (`FZ`).

`[PROVED]` `TestF2AsyncStaticMemberNeedsNoSelf` (`swiftcall`) runs
`F2xModel.specialize(seed:scale:) async throws -> F2xModel` — specialize's shape
— from Go with **no metatype and no self register at all**, and gets code 42 for
(6,7); the thrown direction leaves the result buffer as poison.

## 6. What the generator now admits, and what it still refuses

Admission is still opt-in through `Generator.AsyncFuncs`; the classifier's
verdict for an async declaration is unchanged, so the SDK-wide accounting does
not move on account of a shape.

Lifted, by name and no wider:

* an **indirect result**: a result that is a resilient struct of the module
  being generated, for which a receiver wrapper exists. It is delivered as that
  wrapper, over a buffer this package allocates from the type's own value
  witness `Size` and destroys through the type's own witness.
* an indirect result **composed with a throw**: x20 first, then the buffer.
* a **static** async member of a struct or an enum — specialize's shape.
* an **instance** async member of a **final** class — the receiver in x20, held
  at +1 across the completion.

Still refused, each with what was not measured:

* an **Optional of a resilient struct**. Both polarities are measured — the tag
  of `Optional<T>` lives past the payload when the payload has no extra
  inhabitants and inside it when it does, so the same all-zero bytes read
  `.some` for a struct payload and `.none` for a class one — and neither decode
  is landed. `f2xPointOpt` is in the fixture and in the admission list precisely
  so that the refusal is exercised over a real declaration.
* a **non-final class method, a protocol requirement, an actor method**. The
  thunk allocates the real callee's frame itself, at a size it reads at run time
  out of the receiver's dynamic type, so no symbol can tell a caller the
  overridden body's size.
* a **static member of a class**, whose metatype goes in x20 — measured for the
  synchronous path, not for the async one.
* a **typed throw**. Measured in a probe (x20 is the literal 1, the error value
  is written into a trailing buffer) and not landed. Neither CoreAI route needs
  it: both are plain `async throws`, which §7 re-verifies against the real
  interface.
* any **parameter that is not a single integer word**, and any inout, escaping
  or closure parameter.
* a **defaulted argument's value**. The default-argument generator is a local
  symbol of the declaring library and `dlsym` does not resolve it, so there is
  nothing in a shipped framework to call; swiftc re-emits a generator into every
  calling image from the literal printed in the interface. swiftgo requires
  every argument explicitly rather than synthesising one.
* a **ninth argument**. An indirect result consumes x0, so eight arguments plus
  one already needs the outgoing stack slot this project refuses; `AsyncPlan`
  says so with a number.

The fixture ledger goes 647 → 680 declarations. **Nothing was removed and no
existing declaration changed verdict** — checked declaration by declaration
against the previous ledger before it was replaced.

## 7. The two CoreAI routes, classified on DEV

`swiftgen/f2_coreai_route_darwin_test.go` runs the parser, the classifier and
the generator over the real interface, at
`~/tmp/coreai-interfaces/CoreAIDelegates.arm64e-apple-macos.swiftinterface`,
sha256 `1ed23997e8f172e154c86babffda66446e07060c3af21c4ab4ebc5336ccfd9ca`. That
copy is from an Xcode-beta SDK on DEV; it is **not** byte-identical to the H27
SDK copy `internal/coreaidelegates/swiftgen.json` records, and no claim here is
about the shipped H27 framework.

`[PROVED]` Both routes classify `async` / "async signature", both are
`async throws` with **no** typed-throws type, and **both are refused**. The
refusal the generator prints names only the first blocker, so the test walks the
chain by controlled variation:

| | `init(contentsOf:options:)` | `specialize(contentsOf:options:cache:cachePolicy:)` |
|---|---|---|
| verdict | `async` | `async` |
| static | no (an initializer) | yes |
| throws | plain `async throws` | plain `async throws` |
| blocker 1 | extension of another module's type: `ExtensionResolved=false`, target module `CoreAIRuntime`, declaration written in `CoreAIDelegates`. Neither member path owns it, so it falls to the top-level path and is refused for not being top-level. | the same |
| blocker 2 | it is an **initializer**, which is neither of the two member shapes F2 landed | with the extension marked resolved: *"static async member of AIModel, whose nominal kind was not read"* — AIModel is declared in CoreAIRuntime and swiftgo generates one module at a time |
| blocker 3 | — | with CoreAIRuntime's declarations in hand as well: *"async result type \"CoreAIRuntime.AIModel\" is not a type of this module; its metadata accessor was not read and its buffer cannot be sized"* |
| blocker 4 | **two** resilient aggregate arguments (`Foundation.URL`, `SpecializationOptions`) — the caller allocates each from the task allocator and frees it in a resume funclet, which is read from the compiler's own caller and never run | **four** (`Foundation.URL`, `SpecializationOptions`, `AIModelCache`, `AIModelCache.Policy`), same reason |
| blocker 5 | **one** default, `options: … = .default`. It **is** a static property with its own exported getter, so the value is reachable — but nothing in swiftgo parses a default expression out of an interface, and the generator symbol itself is local and unresolvable | **three** defaults, `options`, `cache`, `cachePolicy`, same reason |

**Updated 2026-08-18 by V1, to what is true now, for blockers 1, 4 and 5 only.**
Blocker 1: swiftgo can now SPELL `specialize`'s symbol, extension context and
all — `$s13CoreAIRuntime7AIModelV0A11AIDelegatesE10specialize…YaKFZ` — so the
foreign-module blocker is a classifier limitation and not a mangler one for the
static method; for the INITIALIZER it is still a mangler one, and a narrower one
than F2 knew, because `swiftmangle.Init` has no `NominalModule`.
Blocker 4: the aggregates are all read as `@in_guaranteed` — V1 records the
ownership modifier the parser used to discard — and the SYNCHRONOUS
caller-allocate / borrow / destroy is now run end to end on `Foundation.URL`.
The ASYNC task-allocator variant is still read and never run.
Blocker 5: swiftgo now parses the default expression and names the
default-argument generator that does not resolve. What is left is that
`.default` does not say WHICH exported symbol to call. See
`docs/specs/v1-values-across-modules-2026-08-18.md`.
| blocker 6 | arm64e | the same |
| blocker 7 | a host with CoreAI | the same |

**So the async ABI is no longer the blocker on either route.** What is left is
the values — a foreign module's types, two or four resilient aggregates, one
or three defaults — plus arm64e and a machine. That is the whole of the slice's answer to
"what does each still need", and it is a DEV-measurable answer that did not need
H27.

## 8. Mutation teeth

`go test -count=1 -tags swiftgenmutation -run TestF2AsyncMutationTeeth ./swiftgen/`
— four cases on B4's runner: null control first, generation into a fresh
throwaway directory, the artifact re-read off disk, `[build failed]` and
`--- SKIP` rejected, `"=== RUN <gate>"` required, and the live tree digested
before and after.

| case | gate | caught by |
|---|---|---|
| the async indirect result read before the error register | `TestF2AsyncThrownPathDeliversNoValue` | an assertion: a value delivered where the callee wrote nothing |
| the async frame **sized** from another declaration's async function pointer (96 where 160 is declared) | `TestDifferential` | a named fault: the task allocator's *"freed pointer was not the last allocation"* |
| the receiver's keepalive dropped across the suspension | `TestF2AsyncReceiverSurvivesCloseDuringCall` | an assertion: *"the receiver was deinitialized while the call was still suspended (1 deinitializations)"* |
| the defaulted argument omitted from the outgoing arguments | `TestDifferential` | an assertion with a number: *"got 1 arguments, plan says 2"* |

`[PROVED]` The roadmap's wording for the second case — *"the wrong async
function pointer of a declaration that has both"* — names a case that **does not
exist**, and saying so is part of the result. A declaration exports either the
direct pair, whose `Tu` `dlsym` resolves, or the dispatch-thunk pair `Tj` and
`TjTu`, whose direct `Tu` is present but local. So the case here takes the size
from a **neighbouring** declaration's pointer and keeps the right entry, which
isolates the frame size from "the wrong function was called": an earlier
revision that swapped the whole pointer was rejected for exactly that, because
the afp carries both the entry and the size.

The fourth case names `TestDifferential` rather than the F2 gate for the reason
A1's double-enqueue case does: run, the differential reaches the binding first
and its generated helper panics on an error that is not a Swift throw, ending
the test binary before the later gate executes. Naming the later gate would be
naming a test that never ran.

All four are registered in `swiftgen/mutationmanifest_test.go`.

## 9. A methodological finding: a bound declaration is a differential row

`[PROVED by controlled variation]` The first revision of the fixture's gated
member waited on a shared flag on **every** call. Every bound declaration is
also six differential rows, and the differential runs before the gate that
opens the flag, so `go test ./swiftgen/` went from 18s to **483s** — measured
twice, and localised to the compiled Swift expectation program by a `-timeout`
stack dump showing the parent blocked in `wait4`, then by timing that program
directly at 3m59s against 5.8s to compile it.

The fix is that only a call passing `F2xBox.hold` waits; every other call
proceeds at once. `go test -count=1 -run TestGenerateFixture ./swiftgen/` is
back to 12.5s. The rule this leaves behind: **a fixture declaration with a side
effect on a shared handshake is hostile to a differential that binds it, and the
handshake must be selected by the argument.**

## 10. The two release commands, on the tree this ships

Both were run on DEV on the frozen tree, after the last edit to any Go or Swift
source:

    go test -count=1 ./...
      -> every package ok, exit 0. swiftgen 29.8s, swiftcall 37.4s,
         swiftmangle 36.6s, swiftarray 112.5s, internal/coreaidelegates 5.6s.

    go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/
      -> ok, 1739s.

The first tagged run of the second command went **RED**, and that is worth
recording rather than smoothing over: A1's second tooth mutates a span of the
generated call, and F2 changed the text of that span from
`planA1xWrap.Start(lib.async, fn, args)` to
`planA1xWrap.StartWith(lib.async, fn, 0, 0, args)`. The runner's own guard
caught it — *"the generated package contains the mutated span 0 times, want
exactly 1"* — rather than the tooth quietly passing over a span it no longer
matched. The span was updated, the case was not, and the suite is green.

## Changed expectations

Nothing was deleted. Every value below was changed and is disclosed here.

* `swiftgen/testdata/swiftfixture.ledger.json`: total **647 → 680**. Checked
  identity by identity before replacing: no identity lost, no verdict changed,
  no reason changed; 33 declarations added, of which 14 are refused with reasons
  that already existed and one — `f2xPointOpt` — with the new Optional-buffer
  refusal.
* `swiftgen/swiftgen_darwin_test.go`, `TestGenerateFixture`:
  * the bound-name list gains 12 entries (`F2xPoint`, `F2xPointYield`,
    `F2xPointThrows`, `F2xModelSpecialize`, `F2xDefaults`, and the seven
    `F2xBox…` oracles and gate operations). None removed. Counted off the
    diff: `git diff swiftgen/swiftgen_darwin_test.go | grep '^+' | grep -oE
    '"F2x[A-Za-z]+"' | sort -u | wc -l` gives 12.
  * `wantAccepted` gains three receivers — `F2xBox`, `F2xModel`, `F2xPoint` —
    and no existing entry changes.
  * `wantIdentities` gains 23 entries in generated order. None removed, and the
    relative order of every existing entry is preserved (checked).
  * three receiver-refusal counts move because the fixture grew:
    `deinitializer is not callable from Go` **18 → 19**,
    `receiver parent is not a resilient struct` **22 → 24**,
    `static receiver property is unsupported` **7 → 9**.
* `swiftgen/async.go`: the refusal text for an async member changed. It named
  only the dispatch thunk; it now says which two member shapes are bound and
  refuses the rest for the same thunk reason. `TestA1AsyncAdmissionRefusesByName`
  still requires the substring *"dispatch thunk"* and still passes.
* `swiftcall`: `AsyncPlan` gains `Self`, `AsyncResultKind` gains
  `AsyncResultIndirect`, and `AsyncPlan.Start` is now a wrapper over
  `AsyncPlan.StartWith(rt, fn, self, result, args)`. Every existing caller keeps
  `Start` and its behaviour.
* `swiftcall/async_darwin_arm64.s`: the entry trampoline now writes **x20 on
  every call**, zero where no receiver is declared. Before this slice it left
  whatever was in the register; A1's shapes never read it, so no A1 result
  changes, but the register's value at entry is now defined rather than
  inherited.
* `swiftmangle.Func` gains `Static`. A static function mangled without it
  produced the instance spelling silently; it is now an error for a top-level
  function and a trailing `Z` for a member.
* `swiftgen/a1_teeth_darwin_test.go`: A1's second tooth mutates a span of the
  generated call, and that span now spells `StartWith(lib.async, fn, 0, 0,
  args)` where it spelled `Start(lib.async, fn, args)`. The case is unchanged —
  it still calls the async entry through the synchronous convention and still
  reddens the differential — and the tooth's own runner is what caught the
  staleness: the first tagged run of this slice went red with *"the generated
  package contains the mutated span 0 times, want exactly 1"*, before anything
  about F2 was believed.
* `internal/fixture/fixture.swift` gains the `f2x` section. The gate operations
  return `Int` rather than `Void` because a Void call is refused by this
  generator and a gate that cannot be operated from Go could not drive the
  ownership case.

## What this does not do

* **It does not reach a CoreAI model, and it does not call either route.** H27
  was unreachable at both ends of the slice. No CoreAI symbol was resolved, no
  CoreAI test was cross-compiled or run, and the classification in §7 is a read
  of an interface **file**, not of a running framework. `coreaiRouteReached` is
  false.
* **It does not touch arm64e.** Everything here is plain arm64 where ptrauth
  signing is a no-op. The `AsyncContextParent` (0xbda2) and
  `AsyncContextResume` (0xd707) discriminators and the async function pointer's
  own signing are unexercised, and a caller-allocated result buffer is not known
  to survive on an arm64e slice. CoreAI ships only arm64e.
* **It does not pass an aggregate to an async callee.** Every argument in this
  slice is one integer word. The compiler's own caller allocates a resilient
  aggregate argument from the task allocator before the callee's frame and frees
  it after, in a resume funclet, after running the destroy witness; that is read
  and never run, and it is the next thing both CoreAI routes need.
  *(Updated 2026-08-18: V1 runs the SYNCHRONOUS half end to end on
  `Foundation.URL` — caller allocates, callee borrows, caller destroys, balanced
  in both directions as a block count. The ASYNC task-allocator variant is still
  read and never run, and it is still the next thing both routes need.)*
* **It does not synthesise a default argument.** A defaulted parameter is
  required explicitly. For `specialize` the three defaults are static properties
  with exported getters, so a later slice can materialise them by calling — but
  it would first have to parse the default expression out of the interface,
  which nothing here does. *(Updated 2026-08-18: V1 does parse it, and names the
  unresolvable generator symbol in a refusal. Nothing yet materialises a value.)*
* **It does not bind an async initializer**, an async member of a struct, an
  async member of a non-final class, a protocol requirement, an actor member, a
  typed throw, an Optional buffer result, a generic async declaration, or a
  ninth argument. Each is refused by name.
* **It does not put a Go-heap buffer beyond a POD payload.** The result buffer
  is a pinned `swiftruntime.ManagedValue`, which is Go memory; the prior art
  measured the same ABI with `malloc` and left the Go-heap question open for a
  payload containing a class reference the Go collector cannot see. The
  generator only admits a receiver-bound resilient struct, and the two in this
  fixture are POD.
* **It claims no balance for the result buffer itself.** The buffer is a
  pinned Go allocation the wrapper destroys through the type's own witness on
  `Close`, and both resilient structs in this fixture are POD, so the destroy
  witness is a no-op and no counter anywhere can tell a run that ran it from one
  that did not. What is balanced is the error box and the receiver, each with a
  Swift deinitializer counter that moves in both directions.
* **Its three waits are liveness budgets, not measurements.** The gate's
  announcement poll is bounded at 600×10ms, its completion wait at 30s, and the
  fixture's own spin at 20000×1ms; on an unloaded DEV host the whole ownership
  test runs in 0.01s. Nothing asserts a duration, and each expiry is a named
  failure rather than a wrong answer.
* **It does not cancel mid-flight**, does not own the global executor, and does
  not install any hook. A1's refusals there stand unchanged.
* **No committed `cmd/swiftgo` output includes an async binding.** The async
  admission is opt-in and the committed generated packages do not use it, so the
  drift gate's inputs are unchanged.
