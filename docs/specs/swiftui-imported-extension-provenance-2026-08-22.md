# SwiftUI imported-extension provenance — 2026-08-22

## Result

The proposed extension-provenance mechanism already existed and was already
wired into generation. `swiftinterface.ResolveImportedExtensions` consumes
nominal facts read from imported interfaces, and `swiftgo -imports` supplies
those interfaces before classification. No new admission mechanism was built.

The existing mechanism was exercised against the exact 468 SwiftUI declarations
whose first blocker was a foreign extension target. Provenance came from the
installed SDK interfaces for four named modules:

- AppKit
- Foundation
- Swift
- SwiftUICore

The result against the 5,495-declaration baseline was:

```
foreign-extension first blockers  468 -> 0
accepted / refused                 343 / 5,152 -> 343 / 5,152
gained / lost / changed            0 / 0 / 0
```

Only 17 declarations resolved to nominal kinds the existing imported resolver
admits. They conserved into the following downstream blockers:

| Downstream blocker | Rows |
| --- | ---: |
| No receiver wrapper for imported `Text` | 8 |
| No receiver wrapper for imported `_TestApp` | 1 |
| Mutating-self storage | 2 |
| `SwiftUICore.Animation` result lowering | 3 |
| `Foundation.TimeInterval` result lowering | 1 |
| Array parameter lowering | 2 |
| **Total** | **17** |

The other 451 rows remained refused because the target is a protocol, generic
or constrained, carries conformance, or is otherwise outside the imported
nominal shapes whose mangling and dispatch have been measured. Dominant
examples are `SwiftUICore.View` (323) and constrained
`SwiftUICore.ModifiedContent` extensions (66).

## Scope consequence

The nine receiver-wrapper rows cannot be opened by image routing alone. The
imported-provenance input records kind, visibility, finality, and genericity;
it does not import the owning module's initializer and member declarations.
`receiverBindings` therefore has no imported initializer from which to build
owned storage. Supporting those rows requires both:

1. a multi-module declaration closure carrying verified initializer/member
   declarations; and
2. a multi-image runtime routing metadata and initializer symbols to the
   nominal's owning framework while routing extension-member symbols to the
   extending framework.

That is a receiver-system redesign, not an extension-provenance slice. The
go/no-go result for generator-direct SwiftUI binding is therefore negative
unless the owner licenses that redesign. No such redesign or admission change
was started.

## Controls and limits

All nominal facts came from real interfaces, never from the extension header.
The existing no-import negative control proves a foreign target remains
unresolved when its own module's interface is not supplied. A fabricated or
absent target therefore remains refused.

The current refusal wording is coarse for protocol targets: it says the own
module interface was not read even when it was read and deliberately produced
no supported nominal record. The same class of label defect affects local
protocol and generic targets reported as missing or ambiguous. Those are
label-correctness defects with zero measured acceptance effect and are handled
separately from this result.

The raw transcripts beside this record retain the complete target census and
the imported-interface run:

- `swiftui-imported-extension-targets-2026-08-22.txt`
- `swiftui-imported-extension-run-2026-08-22.txt`
