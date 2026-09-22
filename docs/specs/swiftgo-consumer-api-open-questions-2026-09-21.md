# swiftgo consumer API: decisions and open questions

2026-09-21. Session FCF3C337.

Companion to `swiftgo-consumer-api-decisions-2026-09-21.md` (the decisions, with
their full rationale) and `swiftgo-consumer-api-guidance-2026-09-21.md` (a second
agent's review of the first version of that document).

This file is the **current state**: what is settled, what is open, and for each
open question the evidence gathered so far and where it points. It exists
because the review rounds moved several things and the decisions document is
organised by decision rather than by what still needs an answer.

STATUS, after the second review round: **all four questions below are
resolved.** Q1 -> the shared-lifetime architecture, specified in
`swiftgo-ownership-contract-2026-09-21.md`. Q2 -> two shapes selected explicitly
in generator config, initialization failure cached as policy. Q3 -> loud break
while internal, never a silent alias redirect, persisted map required before any
public guarantee. Q4 -> deferred by decision; the essential regression is
`ErrClosed` before foreign execution, not a crash demonstration. The Part 3
edits are applied. Each section below keeps its evidence and records how it
landed.

Everything marked *measured* was re-derived from source in this session.
Everything marked *inferred* was reasoned from source and has not been run.

---

## Part 1: settled

| # | decision |
| --- | --- |
| 1 | The generated package **is** the consumer API. No hand-written facade. |
| 3 | Unlabeled parameters: omit the position, disambiguate only on collision. Names derive deterministically from the Swift signature. (Alias handling is open -- see Q3.) |
| 5 | Uniform `(T, error)` on all 57 URL methods. Justified by the closed-receiver failure alone. |
| 6 | `OptionalT{Value, Some}` struct. No `Get()` accessor until a call site wants one. |
| 7 | Keep both halves of the mutating / value-result pairs. |
| 8 | `noCopy` marker on generated wrapper structs -- as a linter aid, **not** as safety. |
| 9 | The generated package stays `internal` for now. swiftgo is runtime plus generator. |

Also settled, from the review round:

- **Shared ownership must be resolved before any cleanup is added.** Agreed by
  all parties. The implementation is Q1.
- **`noCopy` sufficiency is closed, not open.** `go vet` is a linter; it cannot
  provide runtime safety. The remaining choice is only the ownership
  implementation.
- **The C bridge boundary.** `/Volumes/tmc/go/src/github.com/tmc/appledocs/swift-bridge/foundationurl`
  may be borrowed for *test scenario ideas*. Expected results are derived
  independently. Its results never become swiftgo evidence. Specifically, its
  cleanup releases a Swift-owned object through `FRelease`, which says nothing
  about destroying a value in pinned Go storage, so it is not evidence for Q1.
- **No further API redesign is needed before writing the shared-owner contract.**

---

## Part 2: open questions

### Q1. Ownership implementation

**The hazard** (*measured*). `URL.value` is a pointer, so `u2 := *u` shares one
`ManagedValue`. After `u.Close()`, `u.value` is nil but `u2.value` still points
at the destroyed `ManagedValue`, whose `ptr` is nil. `u2.check()` tests
`v.value == nil` and passes. The call then proceeds:

    planURLIsFileURLGetter.Execute(v.lib.symURLIsFileURLGetter,
        uintptr(v.value.Pointer()), 0, nil)

`Pointer()` returns `mv.ptr`, which is nil. So the call enters Swift with a
**null receiver address**. Source inspection establishes the invalid address; it
does not establish what happens next. See Q4.

`check` validates the wrapper's pointer and never the pointee's state, so it is
blind to this by construction.

**The constraint that decides this** (*measured*). `runtime.AddCleanup` panics
if the cleanup function closes over its own target:

    mcleanup.go:167  panic("runtime.AddCleanup: cleanup function closes over ptr,
                            cleanup will never run")

Every field a cleanup needs -- `ptr`, `typ`, `pinner` -- is a field **of**
`ManagedValue`. So a cleanup cannot be attached to `ManagedValue`: lifting those
fields into a separate struct so it could is simply the separate owner under
another name.

A cleanup attached to the `*URL` wrapper fails for a second, independent reason:
the cleanup target must be the object **all copies share**. On the wrapper,
collecting one copy destroys storage another copy is still using, and `noCopy`
cannot prevent that (it is a linter).

That leaves one working combination: **target = a shared owner, arg = the
`*ManagedValue` it points at.** Two allocations, neither closing over the other.

**A second wrinkle** (*measured*). `Discard()` (`swiftruntime/managed.go:195`)
also nulls `ptr`, without running the destroy witness. So `ptr == nil` conflates
"destroyed properly" with "discarded". An owner's own flag can distinguish those
two states; `ManagedValue`'s pointer state cannot.

**Options.**

| option | closes the copy hazard | can carry cleanup | cost |
| --- | --- | --- | --- |
| A. separate owner struct | yes | **yes** | a new type per wrapped value, one extra allocation |
| B. `ManagedValue` is the owner, expose `Live()` | yes | **no** (structurally) | smallest diff; withdraws decision 2 permanently |
| C. B now, A later if cleanup is wanted | yes | later | does the ownership work twice |

    // A
    type urlOwner struct {
        value  *swiftruntime.ManagedValue
        closed bool
    }
    type URL struct {
        _   noCopy
        lib *handle
        own *urlOwner
    }
    func (v *URL) check() error {
        if v == nil || v.own == nil || v.own.closed { return errClosed }
        ...
    }
    // later: runtime.AddCleanup(own, destroy, own.value)

    // B
    func (mv *ManagedValue) Live() bool { return mv.ptr != nil }
    func (v *URL) check() error {
        if v == nil || v.value == nil || !v.value.Live() { return errClosed }
        ...
    }

**RESOLVED: the architecture behind A**, specified in
`swiftgo-ownership-contract-2026-09-21.md`.

Two corrections to this section, both from the second review and both accepted:

1. **"One working combination" was too strong.** That conclusion silently
   assumed today's `ManagedValue` field layout, which is an implementation
   detail and may change. `ManagedValue` refactored to reference separate
   destruction state is the same architecture in a different place, so option B
   was never a permanent rejection of cleanup. The *constraint* survives; the
   conclusion drawn from it does not. Contract §1 leaves the placement open
   deliberately.
2. **A per-type owner is unnecessary.** The `urlOwner` sketch above implies one
   generated owner per Swift type. Lifetime ownership is a runtime
   responsibility implemented once. Contract §1.

A third correction lands on the reachability direction, which this section did
not state but the first contract draft got backwards: the owner **does** retain
its release state; what is forbidden is any path from the cleanup argument or
function back to the owner. Contract §4.

---

### Q2. Handle shape and load-failure policy

Decision 4 hides the handle for Foundation: unexported type, no `Open`, no path
argument, package-level constructors, lazy init. The review raised two things
that are really one question.

**Not every generated package can take this shape** (*measured*). The four
generated packages resolve their image four different ways:

| package | how the image path is obtained | knowable at generation time? |
| --- | --- | --- |
| `foundation` | absolute system framework path, a const | **yes** |
| `localtextservice` | a const, but a *relative* path | depends on cwd |
| `coremlservice` | `resolvePath` probes several candidate locations at runtime, with a fallback | **no** |
| `bindingbridge` | computed from `os.Executable()`; differs between a `.app` bundle and a dev build | **no** |

So the distinguishing property is not "system framework versus custom" but
**whether the image path is fixed and knowable at generation time**. Only
`foundation` clearly is.

**This also bears on the caching question.** For a fixed absolute system
framework, caching the failure with `sync.Once` is a reasonable policy -- see
the resolution below, which withdraws the stronger claim this paragraph
originally made (that such a failure "cannot be transient"). For a
path that is probed at runtime or derived from the executable's location, a
failure *can* be transient in exactly the ways the table above describes, and
caching it would poison the process for the rest of its life.

**Options.**

- **A. Two shapes, one policy each.** Fixed image: hidden handle, `sync.Once`,
  cached failure, documented. Non-fixed image: exported handle and `Open`, the
  caller owns the path and the error. Selected from the generator config.
- **B. One shape, path via a package-level setter.** Uniform API; adds ordering
  rules and a new failure mode when the setter runs after first use.
- **C. Withdraw decision 4.** Exported handle everywhere; Foundation keeps a
  path argument it cannot validate.

**RESOLVED: A**, with one correction accepted from the second review.

The axis is **whether the package or the caller owns image selection**, not how
the path is computed -- a runtime-derived path does not by itself require a
public handle. The generator selects the policy explicitly from its
configuration rather than inferring it from whether a path looks absolute.

Initialization failure is cached for the hidden shape, **as policy**. This
document's claim that a fixed system-framework load failure "cannot be
transient" overstates the evidence and is withdrawn: `dlopen` can fail for
reasons unrelated to the path. Caching is defensible because a missing system
framework will not appear mid-run, not because the path proves anything.

Loader tests use a fresh private loader instance through an internal seam,
rather than resetting the production singleton. No public path setter.

---

### Q3. Overload name stability

Decision 3 omits unlabeled parameter positions. The review requires that a later
SDK adding an overload must not rename an existing method, and that requirement
is not yet written into decision 3.

A deterministic rule from the signature is chosen for generating names. The open
part is what happens to the **incumbent** name on a collision. Emitting the bare
name as a deprecated alias was proposed.

**The problem with a stateless alias** (*inferred*). The alias must point at some
overload, which needs a tie-break. Every stateless tie-break I could construct --
fewest parameters, signature sort order -- can be stolen by a newly-arriving
overload. When that happens the bare name still compiles and means something
else, which is worse than the compile break it was meant to prevent.

**The trilemma.** Never renames / never silently changes meaning / no committed
state: pick two.

- deterministic rule alone -> renames the incumbent. Loud, immediate.
- deterministic rule + stateless alias -> silent meaning change.
- deterministic rule + pinned alias map -> both properties, one committed file.

**Options.**

- **A. Deterministic names plus a pinned alias map.** A small committed file
  records only what each bare alias resolves to, and only grows when a real
  collision occurs. Gets both properties.
- **B. Alias with a stateless tie-break.** No committed file; accepts the silent
  meaning change.
- **C. Deterministic rule, no alias.** A collision renames the incumbent and
  breaks the build. No state to maintain; consumers fix call sites on an SDK
  bump.

**RESOLVED: C while the package is internal.**

And **option A as written above is broken, not merely costly** -- a correction
from the second review that I accept. It proposes a map "created only when a
collision first appears". At that moment the current overload set cannot say
which name was the incumbent: that is history, and the interface does not carry
it. A lazily-created map has nothing to be the authority on. If public name
stability is ever promised, the signature-to-name map must be persisted **from
the start** and validated during generation.

So: while internal, deterministic names and a loud collision break, with a
generation diagnostic naming the collision and both new names. Never a silent
alias redirect, under any tie-break. The trade is stated rather than papered
over -- stateless generation and unconditional name stability are not both
available.

---

### Q4. Evidence for the null-receiver path

*Deferred by decision, to be revisited after the ownership fix lands.*

Source inspection establishes that a copied wrapper passes a null receiver
address into Swift. It does **not** establish a guaranteed segfault; that needs
runtime evidence. The decisions document has been asked to describe this as "an
invalid call, with a possible crash" until measured.

The planned measurement is a subprocess test: a child copies a wrapper, closes
the original, calls a method, and the parent records the exit status or signal.
After the Q1 fix it converts into a regression tooth asserting `ErrClosed`
instead. Sequencing it after the fix means the pre-fix behaviour is never
recorded, which is a known and accepted cost.

---

## Part 3: edits owed to the decisions document -- APPLIED

All five are now applied to `swiftgo-consumer-api-decisions-2026-09-21.md`,
together with the Q1-Q4 resolutions above. Retained here as the record of what
was owed:

1. Decision 4 currently calls `sync.Once` settled while listing failure caching
   as undecided -- internally inconsistent. Resolve with Q2.
2. Decision 3 lacks the overload-name stability requirement that the "Review
   corrections" section says was adopted. Resolve with Q3.
3. "Whether `noCopy` is sufficient" must move out of the open list: it cannot
   provide runtime safety, so it is not a live question.
4. The copied-wrapper path must be described as passing a null receiver into
   Swift with a *possible* crash, not as a segfault.
5. The closing falsification section still frames decisions as resting on counts.
   Decisions 5 and 7 now rest on semantic arguments, and their entries should say
   so rather than offering a count to re-derive.

---

## Part 4: still not decided, and not yet worked

- Async / `AsyncSequence` surface.
- Whether a public binding package, if ever surfaced, is per-framework or
  unified.
- Semantic adapters (Go-shaped models that do not mirror the Swift type
  structure; the review's examples were `URLFormatOptions` / `URLParseOptions`).
  Compatible with decision 1, since a generated adapter is still generated
  output. Deferred: the 28 FormatStyle/ParseStrategy rows are still refused, so
  there is nothing bound to adapt yet, and designing the rules against unbound
  members would be guessing.

### Consumer contracts still to specify

Raised by the second review, for the current **synchronous** surface, and not
yet written anywhere:

- concurrency restrictions documented at the wrapper level, aliases included
  (contract §6 states the boundary; the per-package documentation does not exist);
- closed-value and unavailable-member failures matchable with `errors.Is`, with
  native error identity retained where available and nothing depending on
  localized text;
- when loading fails, and whether an unavailable member prevents package
  initialization or fails only when called;
- loader failure demonstrated without depending on the process-global singleton.

Async cancellation and context behaviour belong to the later async contract and
are deliberately not pulled into the ownership change.
