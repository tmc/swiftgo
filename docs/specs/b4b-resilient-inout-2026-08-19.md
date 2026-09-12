# B4b: the generator binds a resilient-struct inout

Date: 2026-08-19. Branch: main-pi-session. Host: DEV.

B4 measured the inout convention at the swiftcall level and bound only a
whole-word integer pointee. This slice binds the second pointee through the
generator: `updatePointInout(_ p: inout ResilientPoint, dx:dy:)`.

**B4 IS NOT CLOSED BY THIS SLICE.** The row asks for one trivial and one
NON-trivial inout, and `ResilientPoint` is a resilient TRIVIAL struct --
measured, not assumed, below. The non-trivial pointee stays refused, for a
reason that changed. See "What is not landed".

`[LIMIT]` DEV only, on every claim below. Nothing here has run on H27.

## Baseline, established before anything was changed

`[FOUND]` `go test -count=1 ./...` green at `4fe5255`: 26 packages ok, 5 with no
test files.

The first attempt at this baseline reported exit 0 and wrote a ZERO-BYTE file.
It was not credited and the run was repeated to a file that could be read. An
exit status with no output is not a pass; a harness that fails silently is the
same defect class as a gate that passes silently, and this one is recorded
because nobody writes those down.

`[FOUND]` The full tagged suite's wall-clock cost is a RANGE, and the range is
wide enough that the 60-minute timeout is sometimes too small and usually is
not. Three runs, same tree, same host, same command shape:

| run | condition | result |
|---|---|---|
| 1 | `-timeout 60m`, another session running its own suites | `panic: test timed out after 1h0m0s` at 3600s, inside `TestD1DispatchMutationTeeth` |
| 2 | `-timeout 240m -v`, same contention | 5668.787s (94.5 min), 189 PASS, 1 FAIL |
| 3 | `-timeout 240m -v`, host otherwise idle | **901.367s (15.0 min)**, 191 PASS, 0 FAIL |

`[REFUTED]` This record first said the suite "does not fit in 60 minutes" and
gave 94.5 min as its cost. Run 3 refutes that: uncontended it is 15 minutes, and
every slow test came back roughly 15x faster -- `TestB3aEnumMutationTeeth` 821s
-> 54s, `TestC2cCallbackMutationTeeth` 659s -> 51s, `TestB3dHashedMutationTeeth`
652s -> 29s, `TestC1aClosureMutationTeeth` 483s -> 32s. A uniform factor across
independent tests is the machine, not the tests. The 60m wall was hit under
contention from a second session working in the same tree, which is a property
of how the run was scheduled rather than of the suite.

So the honest claim is narrower than the memorable one: the suite costs ~15
minutes alone and can exceed 60 under load, and the contention was mutual --
the other session's package blew its own default timeout against this suite the
same night.

`d2a-objc-selector-2026-08-18.md:103` records that the full tagged suite has not
been re-run end to end. That limit is now discharged rather than explained: it
has been run end to end, twice, and the second was green.

## The red the wall was hiding, and the inference it refuted

`[PROVED]` The second baseline run was RED: `TestT1bHiddenValidationTeeth`
reported **its own null control red** -- `TestPlanValidateRejectsHiddenPlacements
does not pass in an unmutated copy, so the mutations prove nothing` -- and
refused to credit its teeth. The cause is a link-time collision:
`swiftcall_trampoline` was defined as `TEXT swiftcall_trampoline(SB)`, an
unmangled name global to the binary, and the tooth copies the whole `swiftcall`
tree and builds it, so the copy's test binary linked two definitions.

`[REFUTED]` The obvious story was that this had never worked: the raw name
landed 2026-08-11 in `669700e`, the tooth 2026-08-16 in `bf4f9e7`, the collision
is deterministic, therefore the tooth's control had been red since the day it
was written. Every fact in that chain is true and the conclusion is false. Run
in a detached worktree at `bf4f9e7`, the tooth **PASSES** (28.75s, all three
mutations caught) with the unmangled name present at `:18`.

`[PROVED]` The real cause is from the same day: `copyTree` copies `_test.go`
files, and `swiftcall/twoimage_darwin_arm64_test.go` -- `package
swiftcall_test`, importing `swiftcall` by module path -- arrived in `5cbfe73` on
2026-08-19. That file makes the copy's test binary link the copied package AND
the real one. The tooth broke this morning, not five days ago.

Fixed in `7fe03b8` by scoping the symbol (`·swiftcall_trampoline`), which
removes a latent fragility rather than repairing a tooth that never worked.

**The rule this produced:** dates plus determinism establish that a condition
was PRESENT. They never establish that it was SUFFICIENT. The question skipped
was "what ELSE has to be true for this to fire, and when did that arrive".

## The measurement that decided the lowering

`[PROVED]` Taken through a throwaway probe (`scratch/b4layout`, git-ignored, not
committed), fixture loaded, types resolved by mangled name:

| type | size | stride | align | trivial |
|---|---|---|---|---|
| `swiftfixture.ResilientPoint` | 16 | 16 | 8 | **true** |
| `swiftfixture.NonTrivialValue` | 16 | 16 | 8 | **false** |

Identical in size, stride and alignment; different in triviality. That is the
whole argument for the lowering, and the number is not the evidence -- a static
layout computation would get all three numbers right. POD-ness is not derivable
from a size, and it is read off the value witness table of the LOADED IMAGE:
`swiftruntime.go:570-576` takes Size, Stride and the flags from the VWT, and
`managed.go:50-68` sizes the handle's buffer from that. The generator emits no
size constant on this path.

It is also what says `ResilientPoint` cannot close B4's row: `trivial=true` means
there is nothing to destroy, so the destroy-on-assign property the row exists to
measure is the one property this pointee does not have.

`[FOUND]` The handle's storage is **Go memory**, `make([]byte, ...)` at
`managed.go:68`, pinned at `:77` by the ManagedValue's own pinner. An earlier
draft of this slice claimed the storage was Swift's and therefore needed no pin.
The conclusion survived and the reason did not, and the correct reason carries a
requirement the wrong one hid: the emitted binding must keep the handle alive
across the call, because the pin belongs to the handle rather than to the frame.

## The lowering

The old inout lowering is copy-in/copy-out: `emit_shape.go` copies the caller's
word into a `[1]uintptr` this frame owns, pins it, hands Swift its address, and
copies the result back. For a resilient struct that is wrong three ways, and
only the third is invisible for a word:

1. `uintptr(*p0)` needs a one-word Go value, and the Go type is a handle;
2. copy-IN duplicates the bits of a value that OWNS a reference -- two owners,
   one destroy;
3. copy-OUT writes the new value over the old WITHOUT destroying the old -- a
   dropped destroy.

`[PROVED]` So the answer is not a wider buffer, it is **no buffer**. The handle
already owns storage Swift initialized, so that address is handed over in place:
no copy in, no writeback, no new pin. The callee destroys the old value and
leaves a new initialized one at the same address, which the handle's existing
`Close` destroys exactly once.

`[FOUND]` At the call site the inout argument and the by-value argument are the
SAME WORD -- `uintptr(v.value.Pointer())`, which `emitArg` already emitted for
the value case. The two differ only in what the callee may do to what the word
addresses. That is why the emit change is a skip rather than a new emission
(`bindingInOutCopied`), and it is also why the mutation section below has one
tooth instead of two.

## Four refusals, in the order they were hit

Each was reached only after the previous one stopped answering, and each was
found by measuring the generated conformance rather than by reading the code:

1. `swiftinterface.go` refused any inout pointee outside a four-name integer
   allowlist. Widened to admit a nominal type of the module, which this package
   cannot judge anyway: whether the type is resilient, and whether its
   initializer is bound, are facts about the built image that a printed
   interface line does not carry.
2. `swiftgen.go` refused any pointee that is not one whole integer word. Now a
   two-case switch, because the two pointees are lowered differently for a
   reason about ownership rather than width.
3. `[FOUND]` **The mangler refused: "needs a nominal kind".** `swiftgen/swiftgen.go@76a567803885:1346`
   builds the mangler's spelling as `"inout " + p.Type` and `typeNames` never
   stripped the modifier, so the kind lookup skipped the pointee and handed the
   mangler a map without it. Dead code until this slice: no inout of a module
   type had ever been admitted, so nothing could reach it.
4. `[FOUND]` `ownedBinding` picked the first binding with a resilient-struct
   parameter for `TestCrossHandleValue`, whose template spells one argument and
   one result. That constraint had been incidental -- every such binding took
   only that parameter and returned a value -- and this inout is the first that
   does not. Made explicit.

Four things in one slice were reachable only once something else was admitted.
That is a property of a generator with staged refusals: a refusal removed does
not reveal a binding, it reveals the next refusal.

## The differential

`[PROVED]` `TestGenerateFixture` green, which is the measurement: the generated
binding's answer equals Swift's own inout call, field by field, on six rows.

The comparison is field-wise on both sides rather than value-wise, and that is
deliberate. The Swift side interpolates `\(a0.x)` and `\(a0.y)`; the Go side
reads the value back through `X()` and `Y()` after the call. Rendering the whole
value would compare Go's output against Swift's `description` for a resilient
struct, which is not part of its ABI and is not what this row measures.

The Go side of a row cannot write a literal for a value whose layout is not
public, so the effect helper takes the struct's FIELDS as parameters and builds
the value through the type's own initializer -- the same shape the by-value
helper already used, extended to the mixed case where the binding also takes
scalars.

## The tooth, and the one that is not admissible

`swiftgen/resilientinout_teeth_darwin_test.go`, `TestB4bResilientInOutTeeth`, in the
manifest, `[PROVED]` green with a green null control.

**One tooth, and the count is a finding.**

`[REFUTED]` The mutation specific to this lowering -- restoring copy-in/copy-out
for the new shape -- was written, run, and **refused by the runner**: "the
mutated tree failed before TestGenerateFixture ran, so this is a build error
rather than a caught mutation". The wrong lowering emits `uintptr(*p0)` over a
handle, which is not a Go expression, so the mutated generator cannot produce a
package that builds and there is no assertion to redden. The draft comment for
that tooth argued it still proved the gate notices. The runner rejected the
argument, and it is right: a build error is a gate that did not run, so it
caught nothing.

`[FOUND]` The tooth carried is behavioural and **shared**, not B4's own:
offsetting the handed-over address by one word reddens every binding that passes
a resilient struct, by value as well as by inout. The inout axis was searched
for a tooth and none exists, because the two cases emit the identical argument
word. What gates that axis instead is the differential's field-by-field
comparison after the call.

## The blast radius, measured element-wise

`[FOUND]` **`Ledger.Check` returns the FIRST difference and stops.** That is
correct for a gate -- a gate wants one failure -- but it means the frozen ledger
cannot be used to measure a change's blast radius, and the next person to try
will find that out the same way. The delta below came from a throwaway
conformance dump behind its own build tag, deleted before this commit.

`[REFUTED]` Prediction recorded in advance, before the measurement: widening
shape admission for non-frozen structs would admit MORE than one declaration,
because the fixture has many -- `SwifterrorxNativeError`, `SwiftwitnessxImpl`,
`ConcreteCustomValue`, `G1mHolder`, `SwiftwitnessyBox`. The measurement: 683
identities, 269 accepted before and 269 after, ZERO added, ZERO lost, ZERO
verdict changes, and one reason string moved. The widening is INERT. That is not
what the argument said and it is what the tree says.

`[PROVED]` The slice as landed: **269 -> 270 accepted, 683 total unchanged.**
Exactly one identity gained, named, none lost, compared element-wise rather than
by count -- a count of 269 -> 270 would pass if one were gained and an unrelated
one silently lost.

Gained: `swiftfixture..updatePointInout:=swiftfixture.ResilientPoint#true:dx=Swift.Int#false:dy=Swift.Int#false`

## What B4b left

`[READ]` This section records the boundary at B4b's commit. B4c later closes it
in [b4c-nontrivial-inout-2026-08-19.md](b4c-nontrivial-inout-2026-08-19.md);
the failed prediction is retained here rather than rewritten as if B4b had
proved the later result.

`[LIMIT]` The non-trivial pointee. `swiftinoutxReplaceTracker` keeps a refusal
and **its reason changed**: it is no longer refused for being an inout, it is
refused because `NonTrivialValue` has no shape at all. `shape.go` fails
`structLayout` unless every stored property is scalar, and its `tracker` field is
a class reference -- which is why the tree already refused
`makeNonTrivialValue`'s RESULT for "no measured Go lowering", a refusal sitting
in the same generated file as B4's without either pointing at the other.

`[FOUND]` Two admission gates with different criteria for the same type: the
receiver machinery admits on a bound initializer, `shapeOf` admits on layable
fields. So a type can have a handle and no shape -- `NonTrivialValue` has had a
working handle, constructor and accessors all along. That is a structural
property of the generator and it will produce this surprise again elsewhere.

`[PROVED]` Loosening `structLayout` for the non-frozen case is necessary and not
sufficient: with it, `NonTrivialValue` reaches the mangler and then breaks
GENERATION ENTIRELY -- not a refusal, a hard failure with no output at all --
because `sampleShape` renders a resilient struct's differential from its fields,
and the widening leaves those nil for exactly the type whose fields cannot be
laid out. Admitting it needs a differential that constructs a resilient struct
through its bound initializer and observes it through its accessors. That is
machinery, and it is its own slice rather than a guard removed here.

## Changed expectations

Four, all changed in place, none deleted.

1. `swiftgen/testdata/swiftfixture.ledger.json` index 32: verdict `refused` ->
   `accepted`, its reason removed with it. Index 550's reason changed as above.
   Reason histogram follows. Total 683 unchanged; refused 414 -> 413.
2. `swiftgen_darwin_test.go` accepted-identity list: `updatePointInout` added at
   its declaration index, between `incrementScalarInout` and `wrapOptionalInt`.
3. `swiftgen_darwin_test.go` refusal list: the `updatePointInout` row is
   SATISFIED and its text is preserved in the comment above the line that
   replaced it; the `swiftinoutxReplaceTracker` row keeps its refusal with a new
   reason. `swiftgen_darwin_test.go` bound-name list gains `UpdatePointInout`.
4. `swiftinterface/scope_test.go` "inout parameter of a nominal type" wanted
   `VerdictUnsupportedShape` and now wants `VerdictDirect`. The reasoning behind
   the old expectation -- the destroy must happen exactly once -- was right, and
   it is why the refusal had to go: the destroy happens exactly once BECAUSE
   nothing is copied.

## Release

`[PROVED]` `go build ./...` green. `go test -count=1 ./...` green, whole tree.
`[PROVED]` The FULL tagged suite green over this tree, end to end:
`go test -count=1 -tags swiftgenmutation -timeout 240m -v ./swiftgen/` --
901.367s, **191 PASS, 0 FAIL**, which is 189 + this slice's tooth and its one
case. `TestT1bHiddenValidationTeeth` is among them at 3.28s, green, which is the
`7fe03b8` fix holding in the suite rather than only in isolation.

## Errata — 2026-09-11, swiftgen.go split

[CORRECTED] Citations above name line positions in `swiftgen/swiftgen.go`
that the 2026-09-11 split of that file moved into other files of the same
package. See `docs/specs/swiftgen-split-errata-2026-09-11.md` for the complete mapping
and the status of each cited line range. The original record is preserved
above.
