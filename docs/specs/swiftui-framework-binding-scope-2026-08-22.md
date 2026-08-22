# SwiftUI framework binding scope decision — 2026-08-22

## Decision

Generator-direct binding of declarations from the SwiftUI framework interface
is **OUT OF SCOPE** for the current one-image generator architecture. The
SwiftUI product surface comes from the hand-written `swiftui` package plus its
generated leaves.

Do not start, prototype, or leave a partial hook for either of the following in
service of direct SwiftUI framework binding:

- a multi-module declaration closure; or
- a multi-image runtime.

This is a scope decision, not a claim that the generator cannot bind SwiftUI in
principle. It follows from the measured dependency structure below.

## Evidence

All measurements use the same 5,495-declaration SwiftUI framework population:
343 accepted and 5,152 refused. Commit `5c96e58` subsequently corrected
protocol and generic refusal labels without changing that accounting.

| Evidence | Commit | Population and result |
| --- | --- | --- |
| B3 framework sole blockers | `136edca` | Non-empty direct-gate populations were enum 1, String 2, and Array 10. Each produced 0 gained, 0 lost, and 0 changed symbols. Empty Optional, Dictionary, Set, and variadic direct-gate populations remained UNMEASURED. |
| Receiver-property refusal label | `1b9e062` | The 567-row `unsupported property type` family produced 0 gained, 0 lost, and 0 changed symbols. The site was a post-hoc label after receiver construction had already failed, not an admission gate. |
| Top-level callable-kind gate | `08166fe` | The live gate contained 769 callable rows: 600 initializers, 164 properties, and 5 subscripts. Lifting it produced 0 gained, 0 lost, and 0 changed symbols; all 769 conserved into 15 downstream families. |
| Compound all-gap request | `fffcc26` | **UNMEASURED.** The mechanism gaps are inputs to one another and cannot be composed as independent switches. Gained, lost, and changed are undefined, not 0/0/0. |

The arithmetic envelope retained by `fffcc26` is:

```text
343 <= accepted <= 343 + 3,048 = 3,391
```

This is **NOT A CEILING** and must not be cited as achievable yield. Its upper
term adds first-blocker rows without accounting for their downstream blockers.
Constructing synthetic accepted rows would suppress refusal accounting without
constructing real bindings or symbols.

The detailed records are:

- `b3-framework-sole-2026-08-22.md`
- `receiver-property-type-sole-2026-08-22.md`
- `top-level-callable-kind-sole-2026-08-22.md`
- `swiftui-all-gap-upper-bound-2026-08-22.md`

## Imported-extension provenance

Commit `3983015` established that the proposed provenance mechanism already
existed and was already wired. `swiftinterface.ResolveImportedExtensions`
consumes nominal facts from imported interfaces
(`swiftinterface/swiftinterface.go:1627`), and `swiftgo gen -imports` supplies
those interfaces before classification (`cmd/swiftgo/main.go:96-111`; flag at
line 150). No new mechanism was built.

The existing path was exercised against real installed SDK interfaces from:

- AppKit
- Foundation
- Swift
- SwiftUICore

Across the 468 SwiftUI declarations whose first blocker was a foreign extension
target, the result was:

```text
foreign-extension first blockers  468 -> 0
accepted / refused                 343 / 5,152 -> 343 / 5,152
gained / lost / changed            0 / 0 / 0
```

Seventeen declarations resolved to nominal kinds the imported resolver admits,
and all seventeen conserved into named downstream blockers:

| Downstream blocker | Rows |
| --- | ---: |
| No receiver wrapper for imported `Text` | 8 |
| No receiver wrapper for imported `_TestApp` | 1 |
| Mutating-self storage | 2 |
| `SwiftUICore.Animation` result lowering | 3 |
| `Foundation.TimeInterval` result lowering | 1 |
| Array parameter lowering | 2 |
| **Total** | **17** |

The nine receiver-wrapper rows are the architectural boundary. Image routing
alone does not supply the imported type's initializer and member declarations.
Building an owned receiver therefore requires both a multi-module declaration
closure and runtime routing between the nominal's owning image and the image
that exports the extension member. The raw target census and run transcript are
retained as:

- `swiftui-imported-extension-targets-2026-08-22.txt`
- `swiftui-imported-extension-run-2026-08-22.txt`

## What this decision does not conclude

This decision is only about direct binding of **SwiftUI framework declarations
through the current one-image architecture**.

It does not conclude that:

- generator support for single-module frameworks is unhealthy; the current
  CryptoKit manifest records 71 accepted and 451 refused declarations;
- the generated-leaves path is blocked; S1 already emits and executes the
  admitted SwiftUI leaf call plans; or
- the framework-general generator work used by single-module frameworks and
  generated leaves should stop.

The supported direction is therefore explicit: continue the generator where a
single module supplies the declaration closure, and use generated leaves to
serve the hand-written `swiftui` product surface.

## Reversibility and falsifier

This decision is **REVERSIBLE**. Its falsifier is the existence of a verified
multi-module declaration closure built for another reason, with the owning
module's initializer and member declarations available to receiver formation
and correct multi-image symbol routing.

If that capability later exists, re-run all measurements in this record against
the then-current SwiftUI interface. Do not assume the 5,495-declaration
population, the 343/5,152 baseline, the family sizes, or the zero-yield results
still hold. A later non-zero accepted-index delta with no lost or changed
previously accepted bindings would reopen this scope decision.
