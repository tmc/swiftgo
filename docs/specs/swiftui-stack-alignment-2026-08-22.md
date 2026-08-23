# SwiftUI parameterized stack alignment, 2026-08-22

## Result

The public leaves path now exposes one measured non-default alignment for each
shipping stack:

- `App.VStackAligned(HorizontalAlignmentLeading, children...)`; and
- `App.HStackAligned(VerticalAlignmentTop, children...)`.

This tranche was selected because it serves two measured consumer families,
`HorizontalAlignment` and `VerticalAlignment`, carrying 10 package-vocabulary
rows in the family graph. Every other remaining measured capability serves one
family; the two families without product consumers remain **UNMEASURED**. The
10 rows are selection evidence, not a claim that this tranche serves all 10.

The Go alignment values are selectors for measured Swift static getters. They
are not Swift ABI tags. Values without an admitted getter fail explicitly.

## Before and conservation

The clean worktree began at `ded6e62` with 32 S1 calls, 18 S1 lookups, and 32
Supported operations. Two consecutive uncached `go test -count=1 -timeout 90m
./...` runs were green before implementation. An earlier run from a worktree
under `~/tmp` is **VOID**: tests resolved `../swiftui` to a nonexistent sibling.
The valid worktree was placed beside the real sibling repository before either
green was counted.

| Artifact | Before | After | Gained | Lost | Changed |
| --- | ---: | ---: | ---: | ---: | ---: |
| S1 calls | 32 | 32 | 0 | 0 | 0 |
| S1 lookups | 18 | 18 | 0 | 0 | 0 |
| Supported operations | 32 | 34 | 2 | 0 | 0 |

The two gained operations are exactly `VStackAligned` and `HStackAligned`.
They carry explicit non-S1 exemptions because they extend the measured
stack-fold implementation that predates S1. Removing only those exemptions
made `TestGeneratedSupported` red on exactly those two names. Restoring them
and regenerating restored the gate to green.

## ABI evidence

Fresh caller IR at both `-Onone` and `-O`, targeting
`arm64-apple-macos26.0`, was emitted from
`swiftui-stack-alignment-probe-2026-08-22.swift`. At `-Onone`:

- `.leading` calls `$s7SwiftUI19HorizontalAlignmentV7leadingACvgZ`, returns an
  `i64`, and passes it to the shipping VStack initializer; and
- `.top` calls `$s7SwiftUI17VerticalAlignmentV3topACvgZ`, returns an `i64`, and
  passes it to the shipping HStack initializer.

Both calls pass nil spacing as `i64 0, i8 1`. `dyld_info -exports` over the
loaded SwiftUICore image produced 46,111 lines and resolved both getters and
both initializer symbols. A fabricated HorizontalAlignment getter did not
resolve. Exact commands and excerpts are retained in
`swiftui-stack-alignment-evidence-2026-08-22.txt`.

## Oracles and teeth

`TestStackAlignmentOracle` renders each direct stack and compares it byte for
byte with the sibling Swift bridge using the same alignment. Before accepting
that equality, it requires the bridge's requested alignment to differ from its
center-aligned control. The VStack case uses unequal child widths; the HStack
case uses unequal child heights.

`TestStackAlignmentMutation` has four independent subtests: horizontal getter,
horizontal consumer, vertical getter, and vertical consumer. Each runs an
unmodified null control first, replaces only its target symbol with a
fabricated one, and requires the resulting error to name that mutation. Thus a
getter path cannot protect its consumer, or vice versa. Unknown Go selector
values are also asserted to fail.

The focused tagged `swiftui` oracle and teeth passed. The final untagged full
tree passed once after implementation, following the two consecutive valid
BEFORE greens. The full tagged `internal/swiftuiprobe` suite was **NOT RUN**
while AE0DCC58 held that package.

## Cost boundary

The retained interval from the first alignment source-file timestamp at
18:35:52-0700 through the final full-tree green at 18:46:05-0700 was 613
seconds. This datapoint is **NON-COMPARABLE** with ToolbarRole's 476 seconds or
PointerStyle's 100 seconds. Alignment extends shipping machinery:
`App.stack` already owned the builder callback, variadic balanced fold, generic
metadata and witness acquisition, nil Optional spacing, result storage, and
erasure. This was not construction or reuse of a new value capability and must
not enter the amortization series unqualified.

Non-nil spacing remains deliberately excluded. It is the open cross-shape
Optional datapoint and is scheduled as the next separate measured interval,
not folded into this tranche.

## Commands

```sh
go test -count=1 -timeout 90m ./...
go test -count=1 -timeout 90m ./...
go test -count=1 -timeout 90m -tags swiftuioracle ./swiftui \
  -run '^TestStackAlignment(Oracle|Mutation|RejectsUnknownValues)$' -v
go test -count=1 -timeout 90m ./...
```
