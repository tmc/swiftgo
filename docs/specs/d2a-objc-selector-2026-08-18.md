# D2a — the Objective-C selector plan

Date: 2026-08-18. Host: DEV (macOS 26.6.1, arm64, Swift 6.3.3/6.4, go1.26.3,
SDK 26.5). H27 not used and not needed.

## What this slice claims

A Swift declaration marked `@objc` can be reached from Go through a typed
Objective-C message send — receiver in x0, selector in x1, arguments from x2 —
and the answer agrees with a Swift program compiled against the same library.
The new package is `swiftobjc`.

This is the roadmap's D2 row's first half, and it is the "Objective-C adjunct"
component of section 4: *execute selector calls … separate from SwiftCC
lowering and using no custom compiled bridge*.

**No generator code changed.** `swiftgen` still refuses
`swiftfixture.ObjCBox.objcPing` by name, with its existing reason. This slice
builds the thing the generator will call and measures it on its own, because a
generated selector plan whose adjunct was never measured would be a claim about
two layers at once.

## The measurement, and why a result comparison cannot make it

`objcPing` is exported twice. The Swift entry point is the dispatch thunk
`$s12swiftfixture7ObjCBoxC8objcPingyS2iFTj`, which takes its receiver in x20.
The Objective-C entry point is a method in the class's method list, reached
through `objc_msgSend`.

Measured: **both routes return 42 for `objcPing(41)` on the same receiver.**
They are different addresses and the same answer. So no comparison of returned
values can tell a binding that reached the wrong entry point from one that
reached the right one. What distinguishes them is placement, and the gate for
placement is a fault.

Measured: **a Swift class's Objective-C class object and its Swift type
metadata are the same pointer.** `objc_getClass("_TtC12swiftfixture7ObjCBox")`
and `$s12swiftfixture7ObjCBoxCMa` both answer `0x12e5bcea8`, and the linker
agrees — `_OBJC_CLASS_$__TtC12swiftfixture7ObjCBox` and
`$s12swiftfixture7ObjCBoxCN` are one address in `nm`. A receiver built by a
Swift allocating initializer is therefore a valid message receiver with no
conversion.

The name that reaches the class is neither the mangled Swift symbol nor the
source name. It is `_TtC<len><module><len><class>`, which `SwiftClassName`
spells and which a tooth below proves is measured rather than decorative.

## The refusal that matters

`objc_msgSend` answers a nil receiver with zero. A method that returned 0 and a
message sent to nothing are the same observable, which is RULE 6, so
`Plan.Send` refuses a zero receiver rather than sending it. This is a
prevention, not a gate — and it is exactly why the x20 tooth below is caught by
an assertion on the VALUE and not by an error.

## Gates

`swiftobjc/d2a_gate_darwin_test.go`:

- `TestD2aSelectorCallAgreesWithSwift` — seven inputs sent through the plan and
  computed again by a Swift program compiled against the fixture module, not by
  arithmetic written down twice. `Int.max` is included because `objcPing` uses
  `&+`, so the answer there is `Int.min`; a binding that carried the argument
  through anything narrower than a word disagrees there and nowhere else.
- `TestD2aTheObjCClassIsTheSwiftMetadata` — the identity above, stated in the
  direction that fails.
- `TestD2aBothEntryPointsAnswerAndAreDistinct` — the fact that makes the fault
  gate necessary rather than pedantic.
- `TestD2aPlanRefusesWhatItCannotCheckLater` — five preventions, labelled as
  preventions.
- `TestD2aSwiftEntryUnderMessagePlacementFaults` — the discriminating control,
  in a child process because it ends it. The child completes a correct selector
  call and prints `CONTROL-OK` first, so a death before that is rejected. Then
  it hands the Swift thunk the message send's registers and dies with a signal.

## Teeth

`swiftgen/d2a_teeth_darwin_test.go`, four cases against `./swiftobjc/`, all
four caught, 82s:

| mutation | gate | caught by |
|---|---|---|
| the receiver sent in x20 as if the message were a Swift call | `TestD2aSelectorCallAgreesWithSwift` | assertion |
| the receiver and the selector exchanged | `TestD2aSelectorCallAgreesWithSwift` | fault |
| the explicit arguments placed from x1, over the selector | `TestD2aSelectorCallAgreesWithSwift` | fault |
| the Swift class's Objective-C name given the wrong prefix | `TestD2aTheObjCClassIsTheSwiftMetadata` | assertion |

The first is the roadmap's named D2 mutation, "put self in x20". It is the one
that does not announce itself: the send returns 0 rather than crashing, because
x20 is ignored by a C function and a nil receiver is answered with zero. All
four are in `swiftgen/mutationmanifest_test.go`.

## Commands

```
go test -count=1 ./...                                   # green
go test -count=1 -v ./swiftobjc/                         # 25.3s, 5 gates
go test -count=1 -tags swiftgenmutation -timeout 30m \
  -run TestD2aObjCSelectorMutationTeeth ./swiftgen/      # 98.5s, 4/4
go test -count=1 -run 'TestMutationManifestIsTheTaggedSuite|TestMutationNullControlsExist|TestChildTestingTeethAreTagged' ./swiftgen/
```

The full tagged suite has not been re-run end to end. No existing tooth's
mutated span moved, which is a reason to expect the rest unaffected and not a
substitute for running it.

## What this does not claim

- **Nothing is generated.** `swiftgen` emits no selector plan and `objcPing` is
  still a refusal. D2b is the generator half.
- Nothing about blocks. `internal/objcblock` measures the layout and
  `callObjCBlock` is in the fixture waiting; no block has crossed the boundary
  through a plan.
- Nothing about Go-owned Objective-C class or protocol realization, which is
  what delegate callbacks need and what the D2 row's third clause asks for.
- Only integer-class arguments, at most six of them. A float argument, a
  struct argument, a stack argument, and a `objc_msgSend_stret`-class return
  are all unmeasured and refused or absent.
- Nothing about exceptions, autorelease pools, or retain/release of the
  receiver. The fixture receiver is allocated and leaked for the length of a
  test.
