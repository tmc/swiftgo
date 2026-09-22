# swiftgo consumer API: design decisions

2026-09-21. Session FCF3C337. For review.

REVISED TWICE, after two rounds of external review
(`swiftgo-consumer-api-guidance-2026-09-21.md`, then
`swiftgo-consumer-api-review-2026-09-21.md`). Every correction either round
raised was re-derived from source here rather than accepted on report; all of
them held, and two of my own claims were withdrawn as a result. See "Review
corrections" at the end.

Ownership -- decisions 2 and 8 -- is specified separately and in full in
`swiftgo-ownership-contract-2026-09-21.md`. This document carries the
consumer-facing decisions; that one carries the lifetime contract they rest on.
`swiftgo-consumer-api-open-questions-2026-09-21.md` is the review index.

These are decisions about the shape of the **generated** Go package a consumer
imports -- not about the generator or the runtime. The worked example throughout
is the Foundation URL binding in
`example/localefacts/internal/foundation/foundation.gen.go`, which is the
largest generated surface that exists today (57 `*URL` methods, less `Close`).

Every count below was re-derived at HEAD on the day this was written, by parsing
the generated file with `go/ast`. An earlier pass at the same counts using a
regex reported 14 of 57 and was wrong; the repository's own rule is to parse Go
with `go/ast`, and it applies to measurement scripts too.

---

## Summary

| # | decision | status |
| --- | --- | --- |
| 1 | The generated package **is** the consumer API | settled |
| 2 | `Close` stays. Ownership specified in the contract; cleanup admitted only against its V1-V12 | specified, **not implemented** |
| 3 | Unlabeled parameters: omit the position; disambiguate only on collision. Loud break on an SDK collision while internal; no silent alias redirect ever | settled |
| 4 | Handle hidden where the *package* owns image selection; exported `Open` where the caller does. Generator picks from config. Init failure cached, as policy | settled |
| 5 | Uniform `(T, error)` on all 57 methods | settled |
| 6 | `OptionalT` struct, no accessor method | settled |
| 7 | Keep both halves of the mutating / value-result pairs | settled |
| 8 | `noCopy` marker on generated wrapper structs -- a vet aid, carrying no safety | settled; safety lives in the contract |
| 9 | Stays `internal` for now | settled |

Decision 2 was first listed as settled-pending-a-measurement, then downgraded
when the first review found the design question underneath it and showed my
motivating example was wrong. It is now *specified* -- the ownership contract
exists -- but nothing is implemented, and cleanup is gated on demonstrating
V1-V12 there.

---

## 1. The generated package is the consumer API

There is no hand-written facade over the generated code. What `swiftgo` emits is
what a consumer imports and calls. Consequence: every decision below is a
decision about **generator output**, so each one has to be expressible as a rule
the generator can apply uniformly across frameworks, not a judgement made per
type.

---

## 2. Lifetime: `Close` stays; a cleanup backstop is **not yet decided**

`Close` remains the API. Whether a `runtime.AddCleanup` backstop joins it is
open, and is now the central design question rather than a single measurement.

### The motivation, corrected

The original version of this document argued from a scenario that does not
exist. It claimed `Handle.Close` orphans outstanding values into a guaranteed
pinned-pointer panic, and offered `defer lib.Close()` before `defer u.Close()`
as ordinary Go that triggers it. Both halves are wrong, re-derived from source:

    func (v *URL) Close() error {
        if v == nil || v.lib == nil || v.value == nil { return nil }
        err := v.value.Destroy()
        v.value = nil
        return err
    }

`Close` never calls `check`, so it consults neither `lib.gen` nor `v.gen`. It
destroys the value whether or not the handle was closed. And `defer` is LIFO:
the `lib.Close()` registered first runs *last*, so `u.Close()` runs while the
handle is still open regardless. There is no leak on that path.

What survives is the plain case, which is real and unchanged: a value that is
never `Close`d at all is a process kill at the next GC
(`runtime.Pinner: found leaking pinned pointer`). That is the whole motivation,
and it is weaker than what was originally written.

### The claim to disprove, and why it now looks disprovable

`swiftruntime/managed.go:24-30` argues against a backstop:

> There is deliberately no cleanup that unpins on the caller's behalf.
> Unpinning is the lesser half of Destroy; the other half runs the type's
> destroy witness [...] A cleanup could only do the first, so it would trade a
> loud, located crash for a silent leak inside the Swift runtime, with no caller
> left to return the witness's error to.

Reading `Destroy` (`swiftruntime/managed.go:155`) suggests the "could only do
the first" premise turns entirely on **what the cleanup is attached to**:

    func (mv *ManagedValue) Destroy() error {
        if mv.ptr == nil { return nil }
        var err error
        if mv.initialized { err = mv.typ.Destroy(mv.ptr); mv.initialized = false }
        mv.pinner.Unpin()
        mv.ptr = nil; mv.buf = nil
        return err
    }

Witness-then-unpin is already one idempotent method. A cleanup attached to the
`ManagedValue` itself indeed could not call it -- a cleanup may not retain its
own target. But a cleanup attached to the **outer wrapper** (`*URL`), holding
the `*ManagedValue` as its argument, can call the whole thing. The wrapper and
the value are separate allocations, which is what makes this expressible.

That is a hypothesis from reading, not a result. It has not been run.

### Why it is still not settled: the copy hazard

The review named the blocker, and it is independent of the measurement above.
`URL.value` is a **pointer**:

    type URL struct {
        lib   *Handle
        gen   uint64
        value *swiftruntime.ManagedValue
    }

So `u2 := *u` does not duplicate the managed allocation or the pinner -- both
wrappers share one `ManagedValue`. A cleanup attached to `u` alone would
therefore destroy storage `u2` is still using.

Going further than the review: this hazard **already exists today, without any
cleanup**, and it is worse than a leak. After `u.Close()`, `u.value` is nil but
`u2.value` still points at the destroyed `ManagedValue`, whose `ptr` is now nil.
`u2.check()` tests `v.value == nil` and passes. The call then proceeds:

    result, err := planURLIsFileURLGetter.Execute(
        v.lib.symURLIsFileURLGetter, uintptr(v.value.Pointer()), 0, nil)

`Pointer()` returns `mv.ptr`, which is nil, so this enters Swift with a null
receiver address. That is an **invalid foreign call, with a possible crash** --
source inspection establishes the invalid address, not what happens next -- and
`check` is blind to it by construction: it validates the wrapper's pointer,
never the pointee's state.

So ownership has to be resolved before cleanup is admitted, which is the
review's central point and is accepted. The likely shape is its recommendation:
a shared owner referenced by the generated wrappers, retaining destruction state
separately, with explicit `Close` and the cleanup using the same path, and
wrapper checks that can see the shared owner is closed.

### Preconditions before admitting a cleanup

Adopted from the review, which is a stronger bar than the single measurement
this document originally proposed. Demonstrate, not argue:

- the Swift reference is released exactly once;
- explicit-close-then-GC does not double-destroy;
- uninitialized storage is handled;
- continued use is safe while GC runs;
- the cleanup retains buffer, pinner, metadata and initialized state **without**
  retaining the cleanup target;
- `KeepAlive` placement is audited, and any thread or executor requirement of
  the destroy witness is known;
- cleanup failure has a defined report path.

Go's contract: https://go.dev/src/runtime/mcleanup.go

A cleanup is a best-effort backstop, never a replacement for explicit `Close`.

## 3. Unlabeled parameters: omit the position

Swift's unlabeled parameter positions currently generate `Arg0`-style filler.
Omit them; disambiguate only when two members would otherwise collide.

    AppendPathComponentArg0IsDirectory   ->   AppendPathComponentIsDirectory

The rule is mechanical and the collision case is detectable at generation time,
so this is expressible as a generator rule rather than a per-type judgement.

### Name stability on an SDK bump

Required by the review, and settled here as a **policy that changes when the
package goes public**.

**While the package is internal: take the loud break.** A newly-arriving
overload disambiguates both names, the incumbent included, and the build fails
at the call sites. Generation emits a diagnostic naming the collision and both
new names. There is no committed state, and no consumer outside this repository
to protect.

**Never silently redirect an alias.** A bare name that still compiles while
meaning a different overload is worse than the break it prevents. So the
tempting middle option -- emit the old name as a deprecated alias chosen by a
stateless tie-break -- is refused outright.

**Before any public compatibility guarantee: persist a signature-to-name map
first, and validate it during generation.** Not at the first collision. At the
first collision the current overload set cannot say which name was the
incumbent, because that is history and the interface does not carry it. A map
created lazily has nothing to be the authority on. This is a correction to an
earlier proposal in `swiftgo-consumer-api-open-questions-2026-09-21.md` §Q3,
which suggested pinning only on collision; that would not work.

So the trade is stated rather than papered over: stateless generation and
unconditional name stability are not both available, and while the package is
internal we take stateless generation and loud breaks.

---

## 4. The handle is hidden entirely

Make `Handle` unexported. Remove `Open` and `Close` from the public surface.
Back package-level constructors with a `sync.Once` singleton. Surface load
failure on the first constructor call, which already returns an error.

    // before
    lib, err := foundation.Open(foundationPath)
    u, err := lib.NewURLWithFileURLWithPath("/etc")

    // after
    u, err := foundation.NewURLWithFileURLWithPath("/etc")
    defer u.Close()

### The path argument is ceremony the package cannot validate

`Open` takes a `path`, but the package already holds the answer as a constant,
documented at `foundation.gen.go:1114` as "the image every symbol was resolved
against at generation time". The package cannot check that the caller's path
matches the one its symbols were resolved against. Passing a different image is
an undetectable error.

Measured: every real call passes exactly that constant. The one real consumer,
`example/localefacts/main_darwin_arm64.go:22`, redeclares the same string
locally -- duplicating a value the package already has. The only calls with a
different path are two in-package negative tests
(`libnotthere.dylib`, `libSystem.B.dylib`), which stay in-package and keep
working against the unexported type.

### The multi-handle capability exists only to be tested

`foreignHandle` / `foreignLib` / `other` appear across six test files, all
exercising `ErrForeignHandle`. No consumer opens twice. Since those tests are
`package foundation`, they retain the unexported handle and lose nothing.

### What this removes from the error surface

`(*URL).check` at `foundation.gen.go:8730` has four failure paths:

| path | trigger | reachable after this change? |
| --- | --- | --- |
| `v.value == nil` | the value's own `Close()` ran | **yes** |
| `v.lib.gen == 0` | `Handle.Close()` ran | no -- nothing closes the image |
| `v.gen != v.lib.gen` | value from an earlier `Open` | no -- one generation |
| `v.lib != lib` | value from a different handle | no -- one handle |

Never `dlclose`-ing a system framework is the correct behaviour anyway.

Note that `Close` itself does not go through `check` -- it destroys regardless
of handle state -- so none of the removed rows was ever a leak, only a
methods-stop-working condition.

### It does not generalize, and the generator picks explicitly

*Measured.* The four generated packages obtain their image path four different
ways:

| package | how the path is obtained | fixed at generation time? |
| --- | --- | --- |
| `foundation` | absolute system framework path, a const | **yes** |
| `localtextservice` | a const, but a *relative* path | depends on cwd |
| `coremlservice` | `resolvePath` probes candidate locations at runtime, with a fallback | no |
| `bindingbridge` | computed from `os.Executable()`; differs between a `.app` bundle and a dev build | no |

So the split is not "system framework versus custom". **The generator selects
the loading policy explicitly from its configuration**, rather than inferring it
from whether a path looks absolute. The relevant question is whether the
*package* owns image selection or the *caller* must select images or hold
independent instances.

- **Package owns selection** (today, only `foundation`): hidden handle, lazy
  singleton, no path argument.
- **Caller owns selection**: exported handle and `Open`, the caller supplies the
  path and handles the error. A runtime-derived path does not by itself force
  this -- the config does.

An exported handle does not imply that unloading is supported. Path discovery,
retry and unloading stay distinct concerns.

### Initialization failure is cached, as policy

*Specified.* For the hidden shape, `sync.Once`: the first failure is permanent
for the process and every later constructor call returns it. Documented on the
package.

This is accepted **as a policy**, not as something the path proves. An earlier
version of this document claimed a fixed absolute system-framework load failure
"cannot be transient"; that overstates the evidence, since `dlopen` can fail
under conditions unrelated to the path. The policy is defensible because a
missing system framework will not appear mid-run, and it is cheap to revisit.

Loader tests exercise a **fresh private loader instance** through an internal
seam. They do not reset the production singleton between tests, and there is no
public path setter with its attendant ordering rules.

---

## 5. Uniform `(T, error)` on all 57

Every generated method returns an error, including the ones that cannot fail on
the Swift side.

### The measurement

Of 57 `*URL` methods (less `Close`), **6 could drop the error**:

    HasDirectoryPath                       bool
    Hash                                   int
    HashValue                              int
    IsFileURL                              bool
    Port                                   OptionalInt
    StartAccessingSecurityScopedResource   bool

Everything else either returns owned storage, crosses a string bridge with real
failure paths, or throws in Swift. Two that looked infallible by shape --
`CheckResourceIsReachable` and `CheckPromisedItemIsReachable` -- actually throw;
reading the emitted bodies for `result.Err != 0` is what caught that. A first
grep with a guessed pattern reported "no throw" for all of them, a false negative
that a known-positive sanity check would have caught and did, on the second pass.

Distribution by first result type:

    error                13     (void / mutating)
    OptionalString       11
    string               11
    *URL                 11
    bool                  5
    int                   2
    OptionalInt           1
    *Data                 1
    []string              1
    *URLResourceValues    1

### Why uniform anyway

The closed-receiver failure is the whole justification, and it is sufficient.
All 6 open with `v.check(nil)`. Dropping the error there does not remove a
failure; it converts a located error into a panic or a silent zero. After
decision 4 the only reachable path is genuine use-after-`Close` on that value --
real, and a Go programmer's mistake, not an impossible one. Weigh that against
saving a `, _` at 6 call sites of 57.

CORRECTED. An earlier version also argued from this method-value table in the
one real consumer:

    facts := []struct {
        name string
        get  func() (foundation.OptionalString, error)
    }{
        {"language code", locale.LanguageCode},
        // ... 9 entries
    }

That table is `func() (OptionalString, error)`. The 6 methods in question return
`bool`, `int` and `OptionalInt`; none of them is in it, and none could be.
Dropping the error on those 6 would not have broken it. The uniformity argument
was aimed at the wrong population and is withdrawn. The table remains a real
constraint on decision 6, where the types do match.

---

## 6. Optionals: `OptionalT` struct, no accessor

Keep the shipped shape:

    type OptionalString struct {
        Value string
        Some  bool
    }

No `Get() (T, bool)` accessor, for now.

### Why a wrapper at all

The closest stdlib precedent to this exact problem is `net/url.URL`, and it does
**not** use a wrapper: `Scheme`, `Host`, `RawQuery`, `Fragment` are plain
`string` with `""` meaning absent. Only `User` is a pointer, and only because
`Userinfo` is a struct. We cannot take that move: Foundation genuinely
distinguishes `nil` from `""` on `host` and `fragment`, and collapsing them
discards the information the binding exists to carry. The wrapper is forced by
the source language, not chosen.

`sql.NullString{String string; Valid bool}` is the stdlib's answer for an
optional carried alongside an error, and is structurally identical to
`OptionalString` down to the field order. It is good evidence that this is
acceptable Go.

### Why not comma-ok in the signature

`(T, bool)` comma-ok is idiomatic in its native form -- map index, type assertion
-- where there is no error. `(T, bool, error)` is rare: 39 sites in all of
GOROOT, and every exported one is inside `cmd/go`'s internal packages. It also
breaks the method-value table from decision 5.

### Why no accessor either

`Get()` has no call site today. Adding it means one extra method on every
generated `OptionalT`, in every framework, on a guess about what callers will
want. Adding a method later is non-breaking; removing one is not. It gets added
the first time a real call site is annoying enough to want it.

Field stays `Some` rather than `Valid`: it names the Swift concept the binding
mirrors, it is already shipped, and the churn buys nothing.

---

## 7. Keep both halves of the mutating / value-result pairs

`Append` and `Appending`, `DeletePathExtension` and `DeletingPathExtension`, and
the rest of the pairs all stay. Mirrors Swift 1:1; the mutating form avoids an
allocation, the value form leaves the receiver intact so a caller can derive
several values from one URL. Both halves are already bound and both are already
gated.

CORRECTED. An earlier version said "the value form chains". It does not. Each
value-returning method answers an **independent owned value** that returns an
error and needs its own `Close`, so there is no fluent chain -- every step is
three lines, not a `.`:

    v, err := u.AppendingPathComponent("x")
    if err != nil { return err }
    defer v.Close()

---

## 8. `noCopy` marker on generated wrapper structs

    type URL struct {
        _     noCopy
        lib   *handle
        gen   uint64
        value *swiftruntime.ManagedValue
    }

CORRECTED. An earlier version said `u2 := *u` "duplicates the pinner and the
`ManagedValue`". It does not: `value` is a pointer, so both wrappers share one
`ManagedValue`. The real hazard is not a double free, and it is worse.

After `u.Close()`, `u.value` is nil but `u2.value` still points at the destroyed
`ManagedValue`, whose `ptr` is nil. `u2.check()` tests `v.value == nil` and
passes, so the call proceeds into Swift with a null receiver address -- an
**invalid foreign call, with a possible crash**. Source inspection establishes
the invalid address; the severity is not established, and a crash demonstration
is deliberately not a prerequisite for fixing it. `check` validates the
wrapper's pointer and never the pointee's state, so it is blind to this by
construction.

`noCopy` makes `go vet` name the copy at compile time, and constructors only
ever return `*URL`, so it costs nothing otherwise. But vet is a linter, not
enforcement and not runtime safety: it does not make the shape safe, it makes
one route to it noisy.

RESOLVED. This is the same ownership question as decision 2, and both are now
specified together in `swiftgo-ownership-contract-2026-09-21.md`: all copies
alias one lifetime, `Close` through any alias invalidates every alias, and every
non-`live` state is rejected before entering Swift. `noCopy` survives as a vet
aid and carries none of the safety.

---

## 9. Stays `internal` for now

`swiftgo` is the runtime and the generator. It does not ship bindings. The
generated Foundation package stays at
`example/localefacts/internal/foundation`. Surfacing a public binding package is
a later, separate decision.

---

## What is not decided here

- **Decision 2 in full.** Ownership is now specified --
  `swiftgo-ownership-contract-2026-09-21.md` -- but not implemented, and cleanup
  is admitted only against that document's V1-V12.
- **Which placement the contract's §1 takes**: a common owner wrapping
  `ManagedValue`, or `ManagedValue` refactored to reference separate destruction
  state. Deliberately open; an implementation detail either way.
- **Storage disposition after a failed destruction.** The contract proposes a
  change from current behaviour -- unpin, then quarantine rather than release --
  which needs its own review. Contract §7.
- Async / `AsyncSequence` surface.

Closed since the previous version:

- ~~Whether `noCopy` is sufficient~~ -- it is not, and it is not a live
  question. `go vet` is a linter and cannot provide runtime safety. The copy
  hazard is closed structurally by the ownership contract; `noCopy` stays as a
  vet aid only.
- ~~Whether `sync.Once` caching an initialization failure is acceptable~~ --
  resolved in decision 4.
- ~~Whether decision 4 generalizes~~ -- resolved in decision 4: it does not, and
  the generator selects the shape explicitly.
- Whether the public package, if one is ever surfaced, is per-framework or
  unified.
- **Semantic adapters.** The review proposes generated Go models that express
  Swift behaviour without reproducing its type structure (its examples are
  `URLFormatOptions` / `URLParseOptions`). That is compatible with decision 1 --
  such an adapter is still generated output, not a hand-written facade -- but
  the rules that generate one are not designed, and nothing here decides it.

## Review corrections

A second agent reviewed the first version of this document
(`swiftgo-consumer-api-guidance-2026-09-21.md`). It states that it did not
re-run the counts or the cleanup experiment, so its corrections are from source
inspection. I re-derived all three from source here. All three hold.

| # | correction | verdict |
| --- | --- | --- |
| 1 | `URL.Close` bypasses the generation check and destroys after handle closure, so the claimed handle-close leak is stale; also `defer lib.Close()` then `defer u.Close()` closes the value first | **confirmed**, both halves; decision 2's motivating example withdrawn |
| 2 | the optional-string method table does not justify retaining errors on six unrelated scalar methods | **confirmed**; wrong population, argument withdrawn, closed-receiver failure carries decision 5 alone |
| 3 | value-returning methods produce independent owned values and do not by themselves give fluent chaining | **confirmed**; "chains" withdrawn from decision 7 |

One correction is understated rather than overstated. On the copy hazard the
review says a cleanup "could therefore destroy storage while a copied wrapper
still references it" -- true, and additionally the hazard exists today with no
cleanup at all, and presents as a null call into Swift rather than a leak. That
is written up in decision 8.

Its other substantive points -- resolve ownership before admitting cleanup, the
`sync.Once` failure-caching question, not generalizing decision 4 from
Foundation, deterministic collision handling that does not rename existing
methods when an overload is added, and the expanded cleanup precondition list --
are adopted above.

Two of its points are recorded but not adopted as decisions. Its recommendation
to reuse the C bridge at
`/Volumes/tmc/go/src/github.com/tmc/appledocs/swift-bridge/foundationurl` as a
source of consumer requirements and behavioural tests is compatible with this
project's standing rule that the bridge is **inspiration, never a data source**:
its cases may suggest what to test, its numbers and vectors are not imported.
Its own caveat is the right one and is accepted -- that bridge's cleanup
releases a Swift-owned object through `FRelease`, which says nothing about
whether a value in pinned Go storage can be safely destroyed from a cleanup, so
it is not evidence for decision 2. And its observation that the bridge's mixed
error signatures deliberately panic on some closed-receiver calls is noted:
decision 5 keeps uniform errors, and compatibility with that bridge is not a
requirement here.

## What would falsify these

Not every decision here rests on a count, and an earlier version of this section
implied they all did. Separating the two kinds:

**Rest on a count, re-derivable:**

- **4**: the four generated packages obtain their image path four different ways,
  and only `foundation`'s is fixed and knowable at generation time. Re-derive by
  reading each `Open` call site. A second package with a fixed absolute image
  widens the hidden-handle branch; a `foundation` consumer needing a different
  image refutes it.
- **6**: 39 `(T, bool, error)` sites in GOROOT, none exported outside `cmd/go`.
  If a mainstream stdlib package adopts the shape, the precedent argument
  weakens. The count is evidence about Go idiom, not about this API.

**Rest on a semantic argument, not a count:**

- **5**: the count (6 of 57 could drop the error) sizes the trade but does not
  decide it. The decision rests on the closed-receiver failure being real and
  reachable, which is a property of the lifetime model rather than of a
  population. Refuted by showing a non-`live` wrapper cannot be reached in
  practice -- not by a different count.
- **7**: rests on both halves being independently useful, the mutating form to
  avoid an allocation and the value form to leave the receiver intact. Refuted
  by showing one half has no call pattern the other cannot serve.
- **1, 3, 8, 9**: policy. Refuted by a consumer requirement they cannot meet.

**Rests on a contract, not yet implemented:**

- **2**: see `swiftgo-ownership-contract-2026-09-21.md` §8. Cleanup is admitted
  only when V1-V12 are demonstrated; any one of them failing refutes it.
