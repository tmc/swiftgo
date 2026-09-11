# SwiftUI aligned-stack S1 migration, 2026-08-22

## Result

The already-landed `VStackAligned` and `HStackAligned` routes now consume four
generated S1 call plans instead of handwritten symbols:

- `static SwiftUI.HorizontalAlignment.leading.getter`;
- `SwiftUI.VStack.init<Content where Content: SwiftUI.View>(alignment:
  SwiftUI.HorizontalAlignment, spacing: CoreGraphics.CGFloat?, content: () ->
  Content)`;
- `static SwiftUI.VerticalAlignment.top.getter`; and
- the corresponding generic `SwiftUI.HStack.init`.

The getter plans return one integer word. The initializer plans place alignment
in `x0`, the Optional spacing payload and tag in `x1` and `x2`, the builder
function and context in `x3` and `x4`, content metadata and its `View` witness
in `x5` and `x6`, and the result buffer in `x8`. These placements are the fresh
caller-IR declarations retained by the preceding alignment record.

## Conservation

| Artifact | Before | After | Gained | Lost | Changed |
| --- | ---: | ---: | ---: | ---: | ---: |
| S1 calls | 32 | 36 | 4 | 0 | 0 |
| S1 lookups | 18 | 18 | 0 | 0 | 0 |
| Supported operations | 34 | 34 | 0 | 0 | 0 |

This is the preregistered interval-1 correction. Both alignment operations now
name their exact getter and initializer identities. Their two non-S1
exemptions were removed, reducing `nonPlannedSupportedExemptions` from 11 entries to
9. The original unaligned `VStack` and `HStack` exemptions remain known holes:
their stack-fold implementation still predates S1. This migration does not
silently claim those two operations.

The generated-symbol gate caught two remaining handwritten initializer
symbols during the first full-tree run. Production `VStack`, `HStack`, and the
VStack copy canary now refer to the generated initializer constants. The next
full-tree run passed. No expectation was removed or weakened.

## Teeth and gates

The four alignment teeth still mutate four distinct generated plans after
running their null controls: horizontal getter, VStack initializer, vertical
getter, and HStack initializer. The focused tagged rendering oracle still
matches both direct calls with Swift and distinguishes each requested
alignment from center.

`TestGeneratedS1CallPlans` freezes 36 plans, validates every plan, rejects
duplicate identities, and keeps the lookup count at 18. The Supported
conservation gate remains strict and unchanged in this interval: no identity
sharing was introduced yet.

The final untagged `go test -count=1 -timeout 90m ./...` passed. The full tagged
`internal/swiftuiprobe` suite was **NOT RUN** while AE0DCC58 held that package.

## Refuted spacing preregistration

Before inspecting the operation-to-identity relation, the spacing interval was
preregistered as `32 calls / 18 lookups / 34 Supported -> 32 / 18 / 36`. That
prediction is **REFUTED**, not revised: real S1 identities exist, so adding two
more exemptions would be wrong. The aligned and aligned-spaced APIs share the
same four declarations, which the old one-identity-to-one-operation gate cannot
express.

The owner-approved split preserves the refutation:

1. this migration establishes `36 / 18 / 34`; then
2. spacing is re-preregistered independently as `36 / 18 / 34 -> 36 / 18 /
   36`, subject to an exact declared-sharing gate.

Migration time is not part of the spacing capability interval.

## Commands

```sh
go generate ./swiftui
go test -count=1 -timeout 90m ./swiftui \
  -run '^TestStackAlignment|^TestGenerated(Supported|S1CallPlans)$'
go test -count=1 -timeout 90m -tags swiftuioracle ./swiftui \
  -run '^TestStackAlignment(Oracle|Mutation|RejectsUnknownValues)$'
go test -count=1 -timeout 90m ./...
```
